package domain

import (
	"testing"
	"time"
)

func TestLedgerSyncSegmentsUseLocalDatesAndPreserveRowOrder(t *testing.T) {
	at := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	row := func(id int64, source, date string, stamp time.Time) OfframpLedgerSyncRawRow {
		return OfframpLedgerSyncRawRow{
			OccurredAt: stamp,
			LocalDate:  date,
			Item: OfframpLedgerSyncItem{
				ID: id, Source: source, AmountCNY: "7.25", FeeCNY: "0.25",
				ForeignCurrency: strPtr("USD"), ForeignAmount: strPtr("1.001"),
			},
		}
	}
	input := OfframpLedgerSyncBuildInput{
		StartDate: "2026-11-01", EndDate: "2026-12-31", ForeignMaxScale: 3, IncludeTrips: true,
		CashbackRules: []OfframpCashbackRule{{EffectiveDate: "2026-12-15", Rate: "0.03"}},
		RawRows: []OfframpLedgerSyncRawRow{
			row(1, "trip_expense", "2026-12-15", at),
			row(2, "transaction", "2026-12-15", at),
			row(3, "transaction", "2026-12-14", at.Add(-time.Second)),
		},
	}
	got, err := BuildOfframpLedgerSyncPreview(input)
	if err != nil {
		t.Fatal(err)
	}
	if !got.CrossesMonth || !got.CrossesRateChange || len(got.Segments) != 2 ||
		got.MatchedCount != 3 || got.MatchedCNYTotal != "21.00" || got.MatchedFeeCNYTotal != "0.75" ||
		got.MatchedForeignTotal != "3.003" || len(got.ExpectedCurrencies) != 1 || got.ExpectedCurrencies[0] != "USD" {
		t.Fatalf("unexpected totals or empty November segment: %+v", got)
	}
	early, late := got.Segments[0], got.Segments[1]
	if early.EndDate != "2026-12-14" || early.MatchedCount != 1 || early.CashbackRate != nil ||
		late.StartDate != "2026-12-15" || late.MainLedgerCount != 1 || late.TripExpenseCount != 1 ||
		late.MatchedCNYTotal != "14.00" || late.MatchedFeeCNYTotal != "0.50" || late.MatchedForeignTotal != "2.002" ||
		len(late.Items) != 2 || late.Items[0].ID != 2 || late.Items[1].ID != 1 {
		t.Fatalf("unexpected segments: %+v", got.Segments)
	}
	if input.RawRows[0].Item.ID != 1 || input.RawRows[0].Item.NetCNY != "" {
		t.Fatal("preview mutated the input rows")
	}
}
