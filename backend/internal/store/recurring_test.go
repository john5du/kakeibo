package store

import (
	"testing"
	"time"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/testdb"
)

func TestRecurringClaimRollbackAndStaleSchedule(t *testing.T) {
	dsn := testdb.DSN(t)
	st, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	categories, err := st.ListCategories(ctx, "expense", false)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := st.ListAccounts(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	r, err := st.SaveRecurringRule(ctx, domain.RecurringRule{
		MonthlySchedule: domain.MonthlySchedule{DayOfMonth: 1, TimeOfDay: "00:00"},
		CategoryID:      categories[0].ID, AccountID: accounts[0].ID,
		Direction: domain.DirectionExpense, AmountCNY: "15.00", IsActive: true,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	due, err := st.DueRecurringOccurrences(ctx, now)
	if err != nil || len(due) != 1 {
		t.Fatalf("due: %+v %v", due, err)
	}
	item := due[0]
	// Force the insert to fail after claiming the month. The same occurrence
	// must still be due, including after a separate database connection opens.
	if _, err := st.execContext(ctx, `ALTER TABLE transactions ADD CONSTRAINT fail_once CHECK (source_type != 'recurring')`); err != nil {
		t.Fatal(err)
	}
	if _, posted, err := st.PostRecurringOccurrence(ctx, item); err == nil || posted {
		t.Fatalf("expected a failed write, posted=%v err=%v", posted, err)
	}
	if _, err := st.execContext(ctx, `ALTER TABLE transactions DROP CONSTRAINT fail_once`); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	due, err = reopened.DueRecurringOccurrences(ctx, now)
	if err != nil || len(due) != 1 || due[0] != item {
		t.Fatalf("cursor advanced on rollback: %+v %v", due, err)
	}

	r.TimeOfDay = "00:05"
	if _, err := st.SaveRecurringRule(ctx, r, now); err != nil {
		t.Fatal(err)
	}
	if _, posted, err := st.PostRecurringOccurrence(ctx, item); err != nil || posted {
		t.Fatalf("stale worker: posted=%v err=%v", posted, err)
	}
	due, err = st.DueRecurringOccurrences(ctx, now.Add(5*time.Minute))
	if err != nil || len(due) != 1 {
		t.Fatalf("new schedule: %+v %v", due, err)
	}
	if _, posted, err := st.PostRecurringOccurrence(ctx, due[0]); err != nil || !posted {
		t.Fatalf("retry: posted=%v err=%v", posted, err)
	}
	if _, posted, err := st.PostRecurringOccurrence(ctx, due[0]); err != nil || posted {
		t.Fatalf("duplicate: posted=%v err=%v", posted, err)
	}
}
