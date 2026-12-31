package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

// Each row fits NUMERIC(12,2) and NUMERIC(12,4), but neither sum fits one row.
func recordLargeTotal(t *testing.T, h *testHarness, trip bool) {
	t.Helper()
	for _, amount := range [][2]string{{"9999999999.99", "99999999.9999"}, {"0.02", "0.0001"}} {
		rec := h.doJSON(http.MethodPost, ingestPath, testAdminToken, map[string]any{
			"category": "餐饮", "account": "微信", "occurredAt": "2026-12-01 00:00:00",
			"amount": amount[0], "foreignAmount": amount[1], "foreignCurrency": "JPY", "isTrip": trip,
		})
		result := decodeResponse[app.IngestTransactionResult](t, rec, http.StatusCreated)
		if amount[0] == "0.02" && !strings.Contains(result.Summary, "¥10,000,000,000.01") {
			t.Errorf("missing cumulative amount in %q", result.Summary)
		}
	}
}

func TestLedgerTotalsCanExceedEntryLimit(t *testing.T) {
	h := newTestHarness(t)
	recordLargeTotal(t, h, false)
	const total = "10000000000.01"

	list := decodeResponse[domain.TransactionListResult](t, h.doJSON(http.MethodGet,
		"/api/v1/transactions?year=2026&pageSize=1", testAdminToken, nil), http.StatusOK)
	if list.Total != 2 || len(list.Items) != 1 || list.Summary.ExpenseCNY != total || list.Summary.NetCNY != "-"+total ||
		len(list.Summary.ForeignSummaries) != 1 || list.Summary.ForeignSummaries[0].Expense != "100000000.00" {
		t.Fatalf("unexpected summary: %+v", list)
	}
	monthly := decodeResponse[domain.MonthlyAnalytics](t, h.doJSON(http.MethodGet,
		"/api/v1/analytics/monthly?year=2026&month=12", testAdminToken, nil), http.StatusOK)
	if monthly.ExpenseCNY != total || monthly.Days[0].ExpenseCNY != total ||
		monthly.ExpenseCategories[0].AmountCNY != total || monthly.ExpenseAccounts[0].Percentage != "100.00" {
		t.Fatalf("unexpected month: %+v", monthly)
	}
	yearly := decodeResponse[domain.YearlyAnalytics](t, h.doJSON(http.MethodGet,
		"/api/v1/analytics/yearly?year=2026", testAdminToken, nil), http.StatusOK)
	if yearly.ExpenseCNY != total || yearly.Months[11].ExpenseCNY != total ||
		yearly.ExpenseAccounts[0].AmountCNY != total || yearly.ExpenseCategories[0].Percentage != "100.00" {
		t.Fatalf("unexpected year: %+v", yearly)
	}
	reconcile := decodeResponse[domain.ImportBundleResult](t, h.doJSON(http.MethodPost,
		"/api/v1/import/bundle", testAdminToken, map[string]any{}), http.StatusOK)
	if len(reconcile.MonthlyReconcile) != 1 || reconcile.MonthlyReconcile[0].ExpenseCNY != total {
		t.Fatalf("unexpected reconciliation: %+v", reconcile)
	}
}

func TestTripTotalsCanExceedEntryLimitButSettlementMustFit(t *testing.T) {
	h := newTestHarness(t)
	trip := decodeResponse[domain.TripSummary](t, h.doJSON(http.MethodPost,
		"/api/v1/trips", testAdminToken, map[string]string{"name": "大额合计"}), http.StatusCreated)
	recordLargeTotal(t, h, true)
	path := fmt.Sprintf("/api/v1/trips/%d", trip.ID)
	const total = "10000000000.01"
	trips := decodeResponse[struct {
		Items []domain.TripSummary `json:"items"`
	}](t,
		h.doJSON(http.MethodGet, "/api/v1/trips", testAdminToken, nil), http.StatusOK)
	if len(trips.Items) != 1 || trips.Items[0].TotalCNY != total ||
		len(trips.Items[0].ForeignTotals) != 1 || trips.Items[0].ForeignTotals[0].Amount != "100000000.00" {
		t.Fatalf("unexpected trip list: %+v", trips)
	}

	if rec := h.doJSON(http.MethodPost, path+"/settle", testAdminToken, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized settlement returned %d: %s", rec.Code, rec.Body)
	}
	detail := decodeResponse[domain.TripDetail](t, h.doJSON(http.MethodGet, path, testAdminToken, nil), http.StatusOK)
	if detail.Trip.Status != domain.TripStatusOngoing || detail.SettlementTransaction != nil ||
		detail.Trip.TotalCNY != total || detail.CategoryBreakdown[0].AmountCNY != total ||
		detail.AccountBreakdown[0].TotalCNY != total || detail.AccountBreakdown[0].ForeignTotals[0].Amount != "100000000.00" {
		t.Fatalf("unexpected trip after failed settlement: %+v", detail)
	}

	settled := decodeResponse[app.IngestTripResult](t, h.doJSON(http.MethodPost, "/api/v1/ingest/trip", testAdminToken,
		map[string]string{"action": "settle", "splitReimbursementCny": "0.02"}), http.StatusOK)
	if settled.Trip == nil || settled.Trip.NetCNY != "9999999999.99" || settled.Trip.NeedsResync ||
		!strings.Contains(settled.Summary, "¥10,000,000,000.01") {
		t.Fatalf("unexpected settlement: %+v", settled)
	}
}

func TestReimportRejectsInvalidSplitWithoutChangingSettlement(t *testing.T) {
	h := newTestHarness(t)
	settlement := &domain.ImportTripSettlementInput{SettlementAmountCNY: "9999999999.99"}
	bundle := domain.ImportBundleRequest{Trips: []domain.ImportTripInput{{
		Name: "合计核对", Settlement: settlement,
		Expenses: []domain.ImportTripExpenseInput{
			{Category: "餐饮", Account: "微信", AmountCNY: "9999999999.99", IdempotencyKey: "first"},
			{Category: "餐饮", Account: "微信", AmountCNY: "0.02", IdempotencyKey: "second"},
		},
	}}}
	const path = "/api/v1/import/bundle"
	for range 2 {
		result := decodeResponse[domain.ImportBundleResult](t, h.doJSON(http.MethodPost, path, testAdminToken, bundle), http.StatusOK)
		if len(result.TripReconcile) != 1 || result.TripReconcile[0].SplitReimbursementCNY != "0.02" ||
			result.TripReconcile[0].TotalCNY != "10000000000.01" {
			t.Fatalf("incorrect reimported split: %+v", result.TripReconcile)
		}
	}
	settlement.SplitReimbursementCNY = "-1"
	bundle.Trips[0].Expenses = append(bundle.Trips[0].Expenses, domain.ImportTripExpenseInput{
		Category: "餐饮", Account: "微信", AmountCNY: "0.11", IdempotencyKey: "third",
	})
	if rec := h.doJSON(http.MethodPost, path, testAdminToken, bundle); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid split to fail, got %d: %s", rec.Code, rec.Body)
	}
	trips, err := h.service.ListTrips(t.Context())
	if err != nil || len(trips) != 1 || trips[0].SplitReimbursementCNY != "0.02" || trips[0].ExpenseCount != 2 {
		t.Fatalf("failed import changed trip: %+v, %v", trips, err)
	}
}
