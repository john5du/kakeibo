package store

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/testdb"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(testdb.DSN(t))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestMigrationsAndSeedDefaults(t *testing.T) {
	dsn := testdb.DSN(t)
	st, err := Open(dsn)
	if err != nil {
		t.Fatalf("first Open failed: %v", err)
	}
	defer func() { _ = st.Close() }()

	if err := st.Ping(t.Context()); err != nil {
		t.Fatalf("ping failed: %v", err)
	}

	// Re-running Open on the same schema must be idempotent.
	st2, err := Open(dsn)
	if err != nil {
		t.Fatalf("second Open failed: %v", err)
	}
	defer func() { _ = st2.Close() }()

	settings, err := st.GetSettings(t.Context(), time.UTC)
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	if settings.BookName != "我的账本" {
		t.Fatalf("expected default book name 我的账本, got %q", settings.BookName)
	}
	if settings.TrackingStartDate != nil {
		t.Fatalf("expected nil tracking start date on empty ledger, got %q", *settings.TrackingStartDate)
	}
	if settings.BaseCurrency != "CNY" {
		t.Fatalf("expected base currency CNY, got %q", settings.BaseCurrency)
	}
	if settings.DefaultTripCategoryID == nil {
		t.Fatalf("expected default_trip_category_id to be populated")
	}

	expenseCats, err := st.ListCategories(t.Context(), string(domain.DirectionExpense), false)
	if err != nil {
		t.Fatalf("list expense categories: %v", err)
	}
	if len(expenseCats) != 9 {
		t.Fatalf("expected 9 seeded expense categories, got %d", len(expenseCats))
	}

	foundTripCat := false
	for _, cat := range expenseCats {
		if cat.ID == *settings.DefaultTripCategoryID && cat.Name == "风景" && cat.Emoji == "⛰️" {
			foundTripCat = true
			break
		}
	}
	if !foundTripCat {
		t.Fatalf("expected default_trip_category_id (%d) to point to ⛰️风景", *settings.DefaultTripCategoryID)
	}

	incomeCats, err := st.ListCategories(t.Context(), string(domain.DirectionIncome), false)
	if err != nil {
		t.Fatalf("list income categories: %v", err)
	}
	if len(incomeCats) != 5 {
		t.Fatalf("expected 5 seeded income categories, got %d", len(incomeCats))
	}

	accounts, err := st.ListAccounts(t.Context(), false)
	if err != nil {
		t.Fatalf("list accounts: %v", err)
	}
	if len(accounts) != 3 {
		t.Fatalf("expected 3 seeded accounts, got %d", len(accounts))
	}
}

func TestAPITokenVerificationAndConstraints(t *testing.T) {
	st := openTestStore(t)

	rawToken := "kb_test_secret_token_123"
	sum := sha256.Sum256([]byte(rawToken))
	hash := hex.EncodeToString(sum[:])

	token, err := st.CreateAPIToken(t.Context(), "iOS Shortcut", "kb_test_", hash)
	if err != nil || token.ID <= 0 || !token.IsActive || token.LastUsedAt != nil {
		t.Fatalf("expected an unused active token, token=%+v err=%v", token, err)
	}

	verified, err := st.VerifyAndTouchAPITokenHash(t.Context(), hash)
	if err != nil || verified.ID != token.ID || verified.Name != "iOS Shortcut" || verified.TokenPrefix != "kb_test_" {
		t.Fatalf("expected active token to verify with metadata, verified=%+v err=%v", verified, err)
	}

	verified, err = st.VerifyAndTouchAPITokenHash(t.Context(), "0000")
	if err != nil || verified.ID != 0 {
		t.Fatalf("expected unknown token to fail, verified=%+v err=%v", verified, err)
	}

	// Revoke token and confirm it no longer verifies.
	revoked, err := st.RevokeAPIToken(t.Context(), token.ID)
	if err != nil || revoked.IsActive || revoked.LastUsedAt == nil {
		t.Fatalf("expected revoked token to retain its last use, token=%+v err=%v", revoked, err)
	}
	verified, err = st.VerifyAndTouchAPITokenHash(t.Context(), hash)
	if err != nil || verified.ID != 0 {
		t.Fatalf("expected revoked token to fail, verified=%+v err=%v", verified, err)
	}

	// Delete token directly and confirm it is removed.
	tok2, err := st.CreateAPIToken(t.Context(), "iPad 快捷指令", "kb_ipad_", "hash_ipad_123")
	if err != nil {
		t.Fatalf("create second api token: %v", err)
	}
	deleted, err := st.DeleteAPIToken(t.Context(), tok2.ID)
	if err != nil || deleted.ID != tok2.ID || deleted.Name != "iPad 快捷指令" || !deleted.IsActive {
		t.Fatalf("expected active token to delete cleanly, deleted=%+v err=%v", deleted, err)
	}
	verified, err = st.VerifyAndTouchAPITokenHash(t.Context(), "hash_ipad_123")
	if err != nil || verified.ID != 0 {
		t.Fatalf("expected deleted token to fail verification, verified=%+v err=%v", verified, err)
	}

	// Verify unique trip_id partial index on transactions.
	expenseCats, err := st.ListCategories(t.Context(), string(domain.DirectionExpense), false)
	if err != nil || len(expenseCats) == 0 {
		t.Fatalf("list expense categories: %v", err)
	}
	var tripID int64
	if err := st.queryRowContext(
		t.Context(),
		`INSERT INTO trips (name, status) VALUES ('云南行', 'ongoing') RETURNING id`,
	).Scan(&tripID); err != nil {
		t.Fatalf("insert trip: %v", err)
	}

	if _, err := st.execContext(
		t.Context(),
		`INSERT INTO transactions (occurred_at, direction, category_id, amount_cny, source_type, trip_id, note)
VALUES (NOW(), 'expense', ?, 1234.56, 'trip_settlement', ?, '云南行')`,
		expenseCats[0].ID,
		tripID,
	); err != nil {
		t.Fatalf("insert first settlement transaction: %v", err)
	}
	if _, err := st.execContext(
		t.Context(),
		`INSERT INTO transactions (occurred_at, direction, category_id, amount_cny, source_type, trip_id, note)
VALUES (NOW(), 'expense', ?, 100.00, 'trip_settlement', ?, '云南行重复')`,
		expenseCats[0].ID,
		tripID,
	); err == nil {
		t.Fatalf("expected duplicate trip_id settlement transaction to violate unique index")
	}

	// Verify single ongoing trip partial unique index on trips.
	if _, err := st.execContext(
		t.Context(),
		`INSERT INTO trips (name, status) VALUES ('北海道行', 'ongoing')`,
	); err == nil {
		t.Fatalf("expected second ongoing trip to violate uq_trips_single_ongoing")
	}

	// Settled trips can coexist alongside one ongoing trip.
	if _, err := st.execContext(
		t.Context(),
		`INSERT INTO trips (name, status) VALUES ('北海道行', 'settled')`,
	); err != nil {
		t.Fatalf("expected settled trip insert alongside ongoing trip to succeed: %v", err)
	}
}
