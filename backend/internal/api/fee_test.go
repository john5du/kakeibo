package api

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

func TestAccountFeeConfigAndLedgerLifecycle(t *testing.T) {
	h := newTestHarness(t)

	// 1. Validation: enabled fee requires rate > 0 and < 100%
	badCases := []map[string]any{
		{"name": "坏账户1", "defaultCurrency": "USD", "feeEnabled": true, "feeRate": "0", "feeThresholdCny": "200"},
		{"name": "坏账户2", "defaultCurrency": "USD", "feeEnabled": true, "feeRate": "100%", "feeThresholdCny": "200"},
		{"name": "坏账户3", "defaultCurrency": "USD", "feeEnabled": true, "feeRate": "3%", "feeThresholdCny": "-10"},
	}
	for _, body := range badCases {
		if rec := h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %v, got %d %s", body, rec.Code, rec.Body)
		}
	}

	// 2. Create account with 3% fee above ¥200
	uAccount := decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name":            "走U账户",
			"defaultCurrency": "USD",
			"feeEnabled":      true,
			"feeRate":         "3%",
			"feeThresholdCny": "200",
		}),
		http.StatusCreated,
	)
	if !uAccount.FeeEnabled || uAccount.FeeRate != "0.030000" || uAccount.FeeThresholdCNY != "200.00" {
		t.Fatalf("unexpected account fee config: %+v", uAccount)
	}

	// 3. Partial update preserves fee config; disabling fee preserves saved rate/threshold
	uAccount = decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/accounts/%d", uAccount.ID), testAdminToken, map[string]any{
			"feeEnabled": false,
		}),
		http.StatusOK,
	)
	if uAccount.FeeEnabled || uAccount.FeeRate != "0.030000" || uAccount.FeeThresholdCNY != "200.00" {
		t.Fatalf("disabling fee should preserve rate & threshold: %+v", uAccount)
	}
	uAccount = decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/accounts/%d", uAccount.ID), testAdminToken, map[string]any{
			"feeEnabled": true,
		}),
		http.StatusOK,
	)
	if !uAccount.FeeEnabled || uAccount.FeeRate != "0.030000" {
		t.Fatalf("re-enabling fee failed: %+v", uAccount)
	}

	// Lookup categories
	cats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories", testAdminToken, nil), http.StatusOK).Items
	var expenseCatID, incomeCatID int64
	for _, c := range cats {
		if c.Direction == domain.DirectionExpense && expenseCatID == 0 {
			expenseCatID = c.ID
		}
		if c.Direction == domain.DirectionIncome && incomeCatID == 0 {
			incomeCatID = c.ID
		}
	}

	// 4. Reject invalid fee on transaction (income or fee >= amount)
	if rec := h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt": "2026-12-10 12:00:00", "direction": "income", "categoryId": incomeCatID,
		"amountCny": "908.46", "feeCny": "26.46", "accountId": uAccount.ID,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("income with fee should fail: %d %s", rec.Code, rec.Body)
	}
	if rec := h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt": "2026-12-10 12:00:00", "direction": "expense", "categoryId": expenseCatID,
		"amountCny": "26.46", "feeCny": "26.46", "accountId": uAccount.ID,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("fee == amount should fail: %d %s", rec.Code, rec.Body)
	}

	// 5. Create transaction: 908.46 total (882.00 actual + 26.46 fee), 126.50 USDC
	tx := decodeResponse[domain.Transaction](
		t,
		h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt":      "2026-12-10 12:00:00",
			"direction":       "expense",
			"categoryId":      expenseCatID,
			"amountCny":       "908.46",
			"feeCny":          "26.46",
			"accountId":       uAccount.ID,
			"note":            "买装备",
			"foreignAmount":   "126.50",
			"foreignCurrency": "USDC",
		}),
		http.StatusCreated,
	)
	if tx.AmountCNY != "908.46" || tx.FeeCNY != "26.46" {
		t.Fatalf("unexpected created transaction: %+v", tx)
	}

	// Analytics must count total paid ¥908.46 in main ledger totals
	monthly := decodeResponse[domain.MonthlyAnalytics](
		t,
		h.doJSON(http.MethodGet, "/api/v1/analytics/monthly?year=2026&month=12", testAdminToken, nil),
		http.StatusOK,
	)
	if monthly.ExpenseCNY != "908.46" {
		t.Fatalf("expected monthly expense 908.46, got %s", monthly.ExpenseCNY)
	}

	// CSV export includes actual price (882.00) and fee (26.46)
	csvRec := h.doJSON(http.MethodGet, "/api/v1/export/csv?year=2026", testAdminToken, nil)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("csv export failed: %d", csvRec.Code)
	}
	records, err := csv.NewReader(bytes.NewReader(csvRec.Body.Bytes()[3:])).ReadAll()
	if err != nil || len(records) != 2 {
		t.Fatalf("unexpected csv rows: err=%v rows=%v", err, records)
	}
	if records[0][4] != "金额(CNY)" || records[0][5] != "实际交易价(CNY)" || records[0][6] != "手续费(CNY)" {
		t.Fatalf("unexpected csv header: %v", records[0])
	}
	if records[1][4] != "908.46" || records[1][5] != "882.00" || records[1][6] != "26.46" {
		t.Fatalf("unexpected csv data row: %v", records[1])
	}

	// 6. Create another below-threshold tx (100.00, no fee) + trip expense with fee
	decodeResponse[domain.Transaction](
		t,
		h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt":      "2026-12-11 12:00:00",
			"direction":       "expense",
			"categoryId":      expenseCatID,
			"amountCny":       "100.00",
			"accountId":       uAccount.ID,
			"note":            "午饭",
			"foreignAmount":   "14.00",
			"foreignCurrency": "USDC",
		}),
		http.StatusCreated,
	)

	trip := decodeResponse[domain.TripSummary](
		t,
		h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]string{"name": "跨年旅行"}),
		http.StatusCreated,
	)
	tripExp := decodeResponse[domain.TripExpense](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/expenses", trip.ID), testAdminToken, map[string]any{
			"occurredAt":      "2026-12-12 18:00:00",
			"categoryId":      expenseCatID,
			"amountCny":       "908.46",
			"feeCny":          "26.46",
			"accountId":       uAccount.ID,
			"note":            "酒店",
			"foreignAmount":   "126.50",
			"foreignCurrency": "USDC",
		}),
		http.StatusCreated,
	)
	if tripExp.FeeCNY != "26.46" {
		t.Fatalf("expected trip expense fee 26.46, got %+v", tripExp)
	}

	// 7. Offramp ledger sync excludes fees so spendCny reflects actual trade price (882 + 100 + 882 = 1864.00)
	ws := decodeResponse[domain.OfframpWorkspace](
		t,
		h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil),
		http.StatusOK,
	)
	var etherfiID int64
	for _, ch := range ws.Channels {
		if ch.Code == "ether.fi" {
			etherfiID = ch.ID
			break
		}
	}
	if etherfiID == 0 {
		t.Fatalf("expected default ether.fi channel")
	}
	decodeResponse[domain.OfframpChannel](
		t,
		h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", etherfiID), testAdminToken, map[string]any{
			"code":           "ether.fi",
			"name":           "ether.fi",
			"usageScope":     "usdt",
			"currency":       "USDC",
			"syncCurrencies": "USD,USDC,USDT",
			"accountId":      uAccount.ID,
		}),
		http.StatusOK,
	)

	syncPreview := decodeResponse[domain.OfframpLedgerSyncPreview](
		t,
		h.doJSON(http.MethodGet, "/api/v1/offramp/ledger-sync?channelCode=ether.fi&period=2026-12&includeTrips=true", testAdminToken, nil),
		http.StatusOK,
	)
	if syncPreview.MatchedCount != 3 || syncPreview.MatchedCNYTotal != "1864.00" || syncPreview.MatchedFeeCNYTotal != "52.92" || syncPreview.MatchedForeignTotal != "267.00" {
		t.Fatalf("unexpected offramp sync preview with fees: %+v", syncPreview)
	}
	if len(syncPreview.Segments) != 1 || syncPreview.Segments[0].MatchedCNYTotal != "1864.00" || syncPreview.Segments[0].MatchedFeeCNYTotal != "52.92" {
		t.Fatalf("unexpected offramp sync segment totals: %+v", syncPreview.Segments)
	}
	if syncPreview.Items[0].AmountCNY != "908.46" || syncPreview.Items[0].FeeCNY != "26.46" || syncPreview.Items[0].NetCNY != "882.00" {
		t.Fatalf("unexpected offramp sync item breakdown: %+v", syncPreview.Items[0])
	}

	// 8. Edit transaction to clear fee
	updated := decodeResponse[domain.Transaction](
		t,
		h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/transactions/%d", tx.ID), testAdminToken, map[string]any{
			"occurredAt":      "2026-12-10 12:00:00",
			"direction":       "expense",
			"categoryId":      expenseCatID,
			"amountCny":       "908.46",
			"feeCny":          "0",
			"accountId":       uAccount.ID,
			"note":            "买装备（免手续费）",
			"foreignAmount":   "126.50",
			"foreignCurrency": "USDC",
		}),
		http.StatusOK,
	)
	if updated.FeeCNY != "0.00" {
		t.Fatalf("expected cleared fee 0.00, got %s", updated.FeeCNY)
	}
}

func TestIngestAutoFeeAndOverrides(t *testing.T) {
	h := newTestHarness(t)

	// Create U account with 3% fee over ¥200
	decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name":            "走U账户",
			"defaultCurrency": "USD",
			"feeEnabled":      true,
			"feeRate":         "3%",
			"feeThresholdCny": "200.00",
		}),
		http.StatusCreated,
	)

	// Options endpoint exposes accountFees
	opts := decodeResponse[app.IngestOptions](
		t,
		h.doJSON(http.MethodGet, "/api/v1/ingest/options", testAdminToken, nil),
		http.StatusOK,
	)
	feeCfg, ok := opts.AccountFees["走U账户"]
	if !ok || feeCfg.Rate != "0.030000" || feeCfg.ThresholdCNY != "200.00" {
		t.Fatalf("expected accountFees in ingest options, got %+v", opts.AccountFees)
	}

	// 1. Omitted feeCny on amount > threshold -> auto-splits 908.46 = 882.00 + 26.46
	res1 := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, ingestPath, testAdminToken, map[string]any{
			"category":       "餐饮",
			"amount":         "908.46",
			"account":        "走U账户",
			"foreignAmount":  "126.50",
			"idempotencyKey": "fee-auto-1",
		}),
		http.StatusCreated,
	)
	if res1.Transaction == nil || res1.Transaction.AmountCNY != "908.46" || res1.Transaction.FeeCNY != "26.46" {
		t.Fatalf("expected auto fee 26.46, got %+v", res1.Transaction)
	}
	if !strings.Contains(res1.Summary, "实际 ¥882.00 + 手续费 ¥26.46") {
		t.Fatalf("expected fee breakdown in ingest summary, got %q", res1.Summary)
	}

	// 2. Amount at/below threshold -> fee is 0.00
	res2 := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, ingestPath, testAdminToken, map[string]any{
			"category": "餐饮",
			"amount":   "200.00",
			"account":  "走U账户",
		}),
		http.StatusCreated,
	)
	if res2.Transaction == nil || res2.Transaction.FeeCNY != "0.00" {
		t.Fatalf("expected 0.00 fee at threshold, got %+v", res2.Transaction)
	}

	// 3. Explicit feeCny="0" overrides auto-fee for direct card payments
	res3 := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, ingestPath, testAdminToken, map[string]any{
			"category":       "购物",
			"amount":         "908.46",
			"feeCny":         "0",
			"account":        "走U账户",
			"idempotencyKey": "fee-waive-1",
		}),
		http.StatusCreated,
	)
	if res3.Transaction == nil || res3.Transaction.FeeCNY != "0.00" {
		t.Fatalf("expected explicit 0 fee override, got %+v", res3.Transaction)
	}

	// Idempotent retry with different feeCny conflicts
	if rec := h.doJSON(http.MethodPost, ingestPath, testAdminToken, map[string]any{
		"category":       "购物",
		"amount":         "908.46",
		"feeCny":         "26.46",
		"account":        "走U账户",
		"idempotencyKey": "fee-waive-1",
	}); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict on changed feeCny, got %d %s", rec.Code, rec.Body)
	}

	// 4. Auto trip routing also auto-computes fee
	decodeResponse[domain.TripSummary](
		t,
		h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]string{"name": "周末出行"}),
		http.StatusCreated,
	)
	resTrip := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, ingestPath, testAdminToken, map[string]any{
			"category": "住宿",
			"amount":   "908.46",
			"account":  "走U账户",
			"isTrip":   "auto",
		}),
		http.StatusCreated,
	)
	if !resTrip.IsTrip || resTrip.Expense == nil || resTrip.Expense.FeeCNY != "26.46" {
		t.Fatalf("expected auto fee on trip expense, got %+v", resTrip)
	}
	if !strings.Contains(resTrip.Summary, "实际 ¥882.00 + 手续费 ¥26.46") {
		t.Fatalf("expected fee breakdown in trip ingest summary, got %q", resTrip.Summary)
	}
}

func TestRecurringRuleCopiesFeeCNY(t *testing.T) {
	h := newTestHarness(t)
	h.setNow("2026-12-10 09:00:00")

	cats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK).Items
	accs := decodeResponse[struct {
		Items []domain.Account `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/accounts", testAdminToken, nil), http.StatusOK).Items

	rule := decodeResponse[domain.RecurringRule](
		t,
		h.doJSON(http.MethodPost, "/api/v1/recurring-rules", testAdminToken, map[string]any{
			"dayOfMonth": 10,
			"timeOfDay":  "09:00",
			"direction":  "expense",
			"categoryId": cats[0].ID,
			"amountCny":  "908.46",
			"feeCny":     "26.46",
			"accountId":  accs[0].ID,
			"note":       "固定订阅",
			"isActive":   true,
		}),
		http.StatusCreated,
	)
	if rule.FeeCNY != "26.46" {
		t.Fatalf("expected rule fee 26.46, got %+v", rule)
	}

	posted, err := h.service.ProcessDueRecurring(t.Context())
	if err != nil || posted != 1 {
		t.Fatalf("ProcessDueRecurring posted=%d err=%v", posted, err)
	}

	txs := decodeResponse[domain.TransactionListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/transactions?sourceType=recurring", testAdminToken, nil),
		http.StatusOK,
	)
	if len(txs.Items) != 1 || txs.Items[0].AmountCNY != "908.46" || txs.Items[0].FeeCNY != "26.46" {
		t.Fatalf("expected posted recurring tx with fee 26.46, got %+v", txs.Items)
	}
}
