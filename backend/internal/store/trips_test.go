package store

import (
	"errors"
	"sync"
	"testing"
	"time"

	"kakeibo/backend/internal/domain"
)

func TestQuickAddAndSettlementSerializeOnTrip(t *testing.T) {
	st := openTestStore(t)
	ctx := t.Context()
	trip, err := st.CreateTrip(ctx, "并发测试", "")
	if err != nil {
		t.Fatal(err)
	}
	cats, err := st.ListCategories(ctx, "expense", false)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := st.ListAccounts(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	expense := TripExpenseInput{
		RequireOngoing: true, OccurredAt: time.Now(), CategoryID: cats[0].ID,
		AccountID: accounts[0].ID, AmountCNY: "12.34",
	}
	settle := SettleTripInput{RequireOngoing: true, Now: time.Now()}

	// Either the payment is included in the settlement, or it is rejected.
	// A stale quick-add must never leave the trip in need of resync.
	var addErr, settleErr error
	var detail domain.TripDetail
	var before domain.Trip
	var wg sync.WaitGroup
	wg.Go(func() {
		_, _, addErr = st.CreateTripExpense(ctx, trip.ID, expense, "")
	})
	wg.Go(func() {
		detail, before, settleErr = st.SettleTrip(ctx, trip.ID, settle)
	})
	wg.Wait()
	if settleErr != nil || before.Status != domain.TripStatusOngoing || detail.Trip.Status != domain.TripStatusSettled {
		t.Fatalf("unexpected settlement: %+v, %v", detail.Trip, settleErr)
	}
	want := "12.34"
	if errors.Is(addErr, domain.ErrConflict) {
		want = "0.00"
	} else if addErr != nil {
		t.Fatal(addErr)
	}
	if detail.SettlementTransaction == nil || detail.SettlementTransaction.AmountCNY != want {
		t.Fatalf("settlement should include exactly the accepted payments: %+v", detail)
	}
	if _, _, err := st.CreateTripExpense(ctx, trip.ID, expense, "late"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("quick-add accepted a settled trip: %v", err)
	}
	if _, _, err := st.SettleTrip(ctx, trip.ID, settle); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a delayed shortcut tried to re-settle the trip: %v", err)
	}
	final, err := st.GetTripSummary(ctx, trip.ID)
	if err != nil || final.TotalCNY != want || final.NeedsResync {
		t.Fatalf("trip changed after settlement: %+v, %v", final, err)
	}

	// Backfilling via the explicit trip endpoint still works.
	expense.RequireOngoing = false
	if _, duplicate, err := st.CreateTripExpense(ctx, trip.ID, expense, "late"); err != nil || duplicate {
		t.Fatalf("explicit backfill: duplicate=%v, err=%v", duplicate, err)
	}
	if _, duplicate, err := st.CreateTripExpense(ctx, trip.ID, expense, "late"); err != nil || !duplicate {
		t.Fatalf("backfill retry: duplicate=%v, err=%v", duplicate, err)
	}
	other, err := st.CreateTrip(ctx, "第二次旅行", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.CreateTripExpense(ctx, other.ID, expense, "late"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("same key on an unrelated trip: %v", err)
	}
}
