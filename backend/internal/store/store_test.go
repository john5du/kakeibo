package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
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

func TestOfframpChannelAccountUniqueIndexAndMigrationDedup(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()

	accounts, err := st.ListAccounts(ctx, false)
	if err != nil || len(accounts) == 0 {
		t.Fatalf("list accounts: %v (len=%d)", err, len(accounts))
	}
	accID := accounts[0].ID

	// Multiple channels with NULL account_id must be allowed.
	ch1, err := st.CreateOfframpChannel(ctx, OfframpChannelInput{
		Code: "UNBOUND-1", Name: "Unbound 1", UsageScope: domain.OfframpScopeHKD,
		Currency: "HKD", SyncCurrencies: "HKD", AccountID: nil, SortOrder: 10, IsActive: true,
	})
	if err != nil {
		t.Fatalf("create first unbound channel: %v", err)
	}
	ch2, err := st.CreateOfframpChannel(ctx, OfframpChannelInput{
		Code: "UNBOUND-2", Name: "Unbound 2", UsageScope: domain.OfframpScopeHKD,
		Currency: "HKD", SyncCurrencies: "HKD", AccountID: nil, SortOrder: 20, IsActive: true,
	})
	if err != nil {
		t.Fatalf("create second unbound channel: %v", err)
	}

	// Binding a second channel to the same non-null account_id must return ErrConflict.
	if _, err := st.UpdateOfframpChannel(ctx, ch1.ID, OfframpChannelInput{
		Code: ch1.Code, Name: ch1.Name, UsageScope: ch1.UsageScope,
		Currency: ch1.Currency, SyncCurrencies: ch1.SyncCurrencies, AccountID: &accID, SortOrder: 10, IsActive: true,
	}); err != nil {
		t.Fatalf("bind ch1 to account: %v", err)
	}
	if _, err := st.CreateOfframpChannel(ctx, OfframpChannelInput{
		Code: "DUP-ACC", Name: "Dup", UsageScope: domain.OfframpScopeHKD,
		Currency: "HKD", SyncCurrencies: "HKD", AccountID: &accID, SortOrder: 30, IsActive: true,
	}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate account binding, got %v", err)
	}

	// Simulate pre-v12 duplicate rows by dropping the unique index, assigning the same account to ch1 and ch2,
	// and re-running applyUniqueOfframpChannelAccountIndex.
	if _, err := st.execContext(ctx, `DROP INDEX IF EXISTS uq_offramp_channels_account_id`); err != nil {
		t.Fatalf("drop unique index: %v", err)
	}
	if _, err := st.execContext(ctx, `UPDATE offramp_channels SET account_id = ? WHERE id IN (?, ?)`, accID, ch1.ID, ch2.ID); err != nil {
		t.Fatalf("seed duplicate account_id: %v", err)
	}
	if err := st.withTx(ctx, func(tx *sql.Tx) error {
		return applyUniqueOfframpChannelAccountIndex(context.Background(), tx)
	}); err != nil {
		t.Fatalf("applyUniqueOfframpChannelAccountIndex: %v", err)
	}

	after1, err := st.GetOfframpChannelByID(ctx, ch1.ID)
	if err != nil {
		t.Fatalf("get ch1: %v", err)
	}
	after2, err := st.GetOfframpChannelByID(ctx, ch2.ID)
	if err != nil {
		t.Fatalf("get ch2: %v", err)
	}
	if after1.AccountID == nil || *after1.AccountID != accID {
		t.Fatalf("expected higher-priority ch1 (sortOrder=10) to retain account %d, got %v", accID, after1.AccountID)
	}
	if after2.AccountID != nil {
		t.Fatalf("expected duplicate ch2 (sortOrder=20) account_id to be cleared, got %v", *after2.AccountID)
	}

	// Unique index must exist again and reject duplicates.
	var idxExists bool
	if err := st.queryRowContext(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = current_schema() AND indexname = 'uq_offramp_channels_account_id')`,
	).Scan(&idxExists); err != nil {
		t.Fatalf("check unique index existence: %v", err)
	}
	if !idxExists {
		t.Fatalf("expected uq_offramp_channels_account_id index to exist after migration")
	}
}

func TestReportSnapshotExcludesLaterEntries(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()
	where, args := buildTransactionWhere(domain.TransactionFilter{}, time.UTC)
	items, err := readSnapshot(ctx, st, func(q querier) ([]domain.Transaction, error) {
		summary, err := transactionSummary(ctx, q, where, args)
		if err != nil {
			return nil, err
		}
		if summary.Count != 0 {
			t.Fatalf("expected empty ledger: %+v", summary)
		}

		// A second connection commits a payment between the summary and page reads.
		_, err = st.execContext(ctx, `INSERT INTO transactions (occurred_at, direction, category_id, amount_cny, account_id)
SELECT NOW(), 'expense', c.id, 12.34, a.id FROM categories c CROSS JOIN accounts a WHERE c.direction = 'expense' LIMIT 1`)
		if err != nil {
			return nil, err
		}
		return listTransactions(ctx, q, where, args, 50, 0)
	})
	if err != nil || len(items) != 0 {
		t.Fatalf("snapshot page should still be empty: %+v, %v", items, err)
	}
	page, err := st.ListTransactions(ctx, domain.TransactionFilter{}, time.UTC)
	if err != nil || len(page.Items) != 1 || page.Summary.ExpenseCNY != "12.34" {
		t.Fatalf("next request should see the new transaction: %+v, %v", page, err)
	}
}

func TestImportRollsBackWhenReconciliationFails(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()
	bundle := domain.ImportBundleRequest{Transactions: []domain.ImportTransactionInput{{
		OccurredAt: "2026-05-01 09:00", Category: "餐饮", Direction: "expense",
		Account: "微信", AmountCNY: "2.50", IdempotencyKey: "rollback",
	}}}
	// Go can construct this local time, but PostgreSQL cannot aggregate in this zone.
	_, err := st.ImportBundle(ctx, bundle, time.FixedZone("Invalid/Timezone", 0), time.Now())
	if err == nil {
		t.Fatal("expected reconciliation to fail")
	}
	if _, found, err := st.GetTransactionByIdempotencyKey(ctx, "rollback"); err != nil || found {
		t.Fatalf("failed import must not persist entries: found=%v, err=%v", found, err)
	}
}
