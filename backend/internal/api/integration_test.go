package api

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/config"
	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
	"kakeibo/backend/internal/testdb"
)

const testAdminToken = "test-admin-secret"

type testHarness struct {
	t             *testing.T
	service       *app.Service
	handler       http.Handler
	ingestHandler http.Handler
}

func newTestHarness(t *testing.T) *testHarness {
	t.Helper()
	dsn := testdb.DSN(t)
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai: %v", err)
	}
	cfg := config.Config{
		ServerAddr:  ":0",
		UIDist:      t.TempDir(),
		DatabaseURL: dsn,
		AdminToken:  testAdminToken,
		Timezone:    "Asia/Shanghai",
		Location:    loc,
	}
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatalf("open test store: %v", err)
	}
	svc := app.NewServiceWithStore(cfg, st)
	svc.SetClock(func() time.Time {
		return time.Date(2026, 12, 29, 14, 30, 0, 0, loc)
	})
	t.Cleanup(func() { _ = svc.Close() })

	srv := NewServerWithConfig(svc, cfg)
	return &testHarness{
		t:             t,
		service:       svc,
		handler:       srv.Handler(),
		ingestHandler: srv.IngestHandler(),
	}
}

func (h *testHarness) doJSON(method, path string, token string, body any) *httptest.ResponseRecorder {
	return h.doJSONWith(h.handler, method, path, token, body)
}

func (h *testHarness) doIngestJSON(method, path string, token string, body any) *httptest.ResponseRecorder {
	return h.doJSONWith(h.ingestHandler, method, path, token, body)
}

func (h *testHarness) doJSONWith(target http.Handler, method, path string, token string, body any) *httptest.ResponseRecorder {
	h.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			h.t.Fatalf("encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	target.ServeHTTP(rec, req)
	return rec
}

func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("expected HTTP %d, got %d; body=%s", wantStatus, rec.Code, rec.Body.String())
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response JSON: %v; body=%s", err, rec.Body.String())
	}
	return out
}

func TestMetadataCRUDAndReorder(t *testing.T) {
	h := newTestHarness(t)

	// Create custom expense category
	rec := h.doJSON(http.MethodPost, "/api/v1/categories", testAdminToken, map[string]any{
		"direction": "expense",
		"name":      "宠物",
		"emoji":     "🐱",
		"color":     "#AA6633",
	})
	cat := decodeResponse[domain.Category](t, rec, http.StatusCreated)
	if cat.Name != "宠物" || cat.Emoji != "🐱" || !cat.IsActive {
		t.Fatalf("unexpected created category: %+v", cat)
	}

	// Duplicate name returns 409
	rec = h.doJSON(http.MethodPost, "/api/v1/categories", testAdminToken, map[string]any{
		"direction": "expense",
		"name":      "宠物",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate category, got %d", rec.Code)
	}

	// Update and deactivate category
	rec = h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/categories/%d", cat.ID), testAdminToken, map[string]any{
		"name":     "毛孩子",
		"isActive": false,
	})
	updatedCat := decodeResponse[domain.Category](t, rec, http.StatusOK)
	if updatedCat.Name != "毛孩子" || updatedCat.IsActive {
		t.Fatalf("unexpected updated category: %+v", updatedCat)
	}

	// Delete unreferenced category succeeds
	rec = h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/categories/%d", cat.ID), testAdminToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting unreferenced category, got %d: %s", rec.Code, rec.Body.String())
	}

	// Account CRUD + reorder
	rec = h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
		"name":            "U",
		"defaultCurrency": "usd",
	})
	accU := decodeResponse[domain.Account](t, rec, http.StatusCreated)
	if accU.DefaultCurrency != "USD" {
		t.Fatalf("expected uppercased USD, got %q", accU.DefaultCurrency)
	}

	rec = h.doJSON(http.MethodGet, "/api/v1/accounts", testAdminToken, nil)
	accList := decodeResponse[struct {
		Items []domain.Account `json:"items"`
	}](t, rec, http.StatusOK)
	ids := make([]int64, 0, len(accList.Items))
	for i := len(accList.Items) - 1; i >= 0; i-- {
		ids = append(ids, accList.Items[i].ID)
	}
	rec = h.doJSON(http.MethodPut, "/api/v1/accounts/reorder", testAdminToken, map[string]any{"ids": ids})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 reordering accounts, got %d: %s", rec.Code, rec.Body.String())
	}

	// Settings update (legacy trackingStartDate field is ignored; start date stays dynamic)
	rec = h.doJSON(http.MethodPut, "/api/v1/settings", testAdminToken, map[string]any{
		"bookName":          "测试家计簿",
		"trackingStartDate": "2025-10-15",
		"baseCurrency":      "CNY",
	})
	settings := decodeResponse[domain.LedgerSettings](t, rec, http.StatusOK)
	if settings.BookName != "测试家计簿" {
		t.Fatalf("expected updated book name, got %q", settings.BookName)
	}
	if settings.TrackingStartDate != nil {
		t.Fatalf("expected nil dynamic trackingStartDate on empty ledger, got %q", *settings.TrackingStartDate)
	}
}

func TestTransactionsFilteringAnalyticsAndTimezoneBoundaries(t *testing.T) {
	h := newTestHarness(t)

	// Fetch seeded categories & accounts
	expCats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK).Items
	incCats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=income", testAdminToken, nil), http.StatusOK).Items
	accounts := decodeResponse[struct {
		Items []domain.Account `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/accounts", testAdminToken, nil), http.StatusOK).Items

	foodID := expCats[0].ID
	salaryID := incCats[0].ID
	wechatID := accounts[0].ID

	// 1. Late Dec 31 2025 (+08:00) — must belong strictly to 2025-12, NOT 2026-01
	rec := h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt": "2025-12-31T23:59:59+08:00",
		"direction":  "expense",
		"categoryId": foodID,
		"amountCny":  "88.80",
		"accountId":  wechatID,
		"note":       "跨年宵夜",
	})
	_ = decodeResponse[domain.Transaction](t, rec, http.StatusCreated)

	// 2. Jan 1 2026 00:00:00 (+08:00) — must belong strictly to 2026-01
	rec = h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt":      "2026-01-01T00:00:00+08:00",
		"direction":       "expense",
		"categoryId":      foodID,
		"amountCny":       "100.00",
		"accountId":       wechatID,
		"note":            "🅿️",
		"foreignAmount":   "14.20",
		"foreignCurrency": "USD",
	})
	txJan := decodeResponse[domain.Transaction](t, rec, http.StatusCreated)
	if txJan.ForeignAmount == nil || *txJan.ForeignAmount != "14.20" || txJan.ForeignCurrency == nil || *txJan.ForeignCurrency != "USD" {
		t.Fatalf("unexpected foreign fields: %+v", txJan)
	}

	// 3. Dec 1 2026 00:00:00 (+08:00) — verifies exact >= start boundary (fixing old Numbers '>' Dec bug)
	rec = h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt": "2026-12-01T00:00:00+08:00",
		"direction":  "expense",
		"categoryId": foodID,
		"amountCny":  "50.50",
		"accountId":  wechatID,
		"note":       "🅿️",
	})
	_ = decodeResponse[domain.Transaction](t, rec, http.StatusCreated)

	// 4. Income in 2026-12
	rec = h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt": "2026-12-10 09:30:00",
		"direction":  "income",
		"categoryId": salaryID,
		"amountCny":  "1000.00",
		"accountId":  wechatID,
		"note":       "十二月薪资",
	})
	_ = decodeResponse[domain.Transaction](t, rec, http.StatusCreated)

	// Yearly analytics for 2026
	yearly := decodeResponse[domain.YearlyAnalytics](
		t,
		h.doJSON(http.MethodGet, "/api/v1/analytics/yearly?year=2026", testAdminToken, nil),
		http.StatusOK,
	)
	if yearly.IncomeCNY != "1000.00" || yearly.ExpenseCNY != "150.50" || yearly.BalanceCNY != "849.50" {
		t.Fatalf("unexpected 2026 yearly KPIs: %+v", yearly)
	}
	if yearly.Months[0].ExpenseCNY != "100.00" || yearly.Months[11].ExpenseCNY != "50.50" || yearly.Months[11].IncomeCNY != "1000.00" {
		t.Fatalf("unexpected 2026 monthly rollup: jan=%+v dec=%+v", yearly.Months[0], yearly.Months[11])
	}
	if len(yearly.AvailableYears) < 2 || yearly.AvailableYears[0] != 2026 || yearly.AvailableYears[1] != 2025 {
		t.Fatalf("expected available years [2026, 2025], got %+v", yearly.AvailableYears)
	}
	if len(yearly.ExpenseAccounts) != len(accounts) {
		t.Fatalf("expected %d expense accounts in yearly analytics, got %+v", len(accounts), yearly.ExpenseAccounts)
	}
	if yearly.ExpenseAccounts[0].AccountID == nil || *yearly.ExpenseAccounts[0].AccountID != wechatID ||
		yearly.ExpenseAccounts[0].AmountCNY != "150.50" || yearly.ExpenseAccounts[0].Percentage != "100.00" ||
		yearly.ExpenseAccounts[0].Count != 2 {
		t.Fatalf("unexpected primary yearly expense account: %+v", yearly.ExpenseAccounts[0])
	}
	if yearly.ExpenseAccounts[1].AmountCNY != "0.00" || yearly.ExpenseAccounts[1].Percentage != "0.00" || yearly.ExpenseAccounts[1].Count != 0 {
		t.Fatalf("expected zero-spend active account in yearly analytics, got %+v", yearly.ExpenseAccounts[1])
	}

	// Monthly analytics for 2025-12 must include the 23:59:59+08:00 record
	monthly2025 := decodeResponse[domain.MonthlyAnalytics](
		t,
		h.doJSON(http.MethodGet, "/api/v1/analytics/monthly?year=2025&month=12", testAdminToken, nil),
		http.StatusOK,
	)
	if monthly2025.ExpenseCNY != "88.80" || monthly2025.TransactionCount != 1 {
		t.Fatalf("unexpected 2025-12 monthly analytics: %+v", monthly2025)
	}

	if monthly2025.SavingsRate != nil || len(monthly2025.Days) != 31 || monthly2025.Days[30] != (domain.DayAggregate{Day: 31, ExpenseCNY: "88.80", IncomeCNY: "0.00", Count: 1}) {
		t.Fatalf("unexpected last day of December: %+v", monthly2025.Days)
	}
	monthly2026 := decodeResponse[domain.MonthlyAnalytics](t,
		h.doJSON(http.MethodGet, "/api/v1/analytics/monthly?year=2026&month=12", testAdminToken, nil), http.StatusOK)
	if len(monthly2026.Days) != 31 || monthly2026.SavingsRate == nil || *monthly2026.SavingsRate != "94.95" ||
		monthly2026.Days[0].ExpenseCNY != "50.50" || monthly2026.Days[9].IncomeCNY != "1000.00" || monthly2026.BalanceCNY != "949.50" {
		t.Fatalf("unexpected December daily totals: %+v", monthly2026)
	}
	if len(monthly2026.ExpenseAccounts) != len(accounts) ||
		monthly2026.ExpenseAccounts[0].AmountCNY != "50.50" ||
		monthly2026.ExpenseAccounts[0].Percentage != "100.00" ||
		monthly2026.ExpenseAccounts[0].Count != 1 {
		t.Fatalf("unexpected 2026-12 expense accounts: %+v", monthly2026.ExpenseAccounts)
	}
	leap := decodeResponse[domain.MonthlyAnalytics](t,
		h.doJSON(http.MethodGet, "/api/v1/analytics/monthly?year=2024&month=2", testAdminToken, nil), http.StatusOK)
	if len(leap.Days) != 29 || leap.Days[28] != (domain.DayAggregate{Day: 29, ExpenseCNY: "0.00", IncomeCNY: "0.00"}) {
		t.Fatalf("expected a full empty leap month: %+v", leap.Days)
	}

	// Multi-filter + pagination: filter year=2026, pageSize=1, summary must cover ALL 3 matching rows
	listRes := decodeResponse[domain.TransactionListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/transactions?year=2026&page=1&pageSize=1", testAdminToken, nil),
		http.StatusOK,
	)
	if listRes.Total != 3 || len(listRes.Items) != 1 || listRes.Summary.ExpenseCNY != "150.50" || listRes.Summary.IncomeCNY != "1000.00" {
		t.Fatalf("unexpected filtered transaction list: %+v", listRes)
	}

	// Currency=foreign filter
	foreignRes := decodeResponse[domain.TransactionListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/transactions?currency=foreign", testAdminToken, nil),
		http.StatusOK,
	)
	if foreignRes.Total != 1 || foreignRes.Items[0].ID != txJan.ID {
		t.Fatalf("expected 1 foreign transaction, got %+v", foreignRes)
	}

	// Note suggestions: 🅿️ appeared twice so should rank #1
	sugRes := decodeResponse[struct {
		Items []domain.NoteSuggestion `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/transactions/note-suggestions", testAdminToken, nil), http.StatusOK)
	if len(sugRes.Items) == 0 || sugRes.Items[0].Note != "🅿️" || sugRes.Items[0].Count != 2 {
		t.Fatalf("unexpected note suggestions: %+v", sugRes.Items)
	}

	// Deleting a referenced category returns 409
	rec = h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/categories/%d", foodID), testAdminToken, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting referenced category, got %d", rec.Code)
	}
}

func TestAnalyticsExpenseAccountsWithInactiveAndTripSettlement(t *testing.T) {
	h := newTestHarness(t)

	expCats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK).Items
	accounts := decodeResponse[struct {
		Items []domain.Account `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/accounts", testAdminToken, nil), http.StatusOK).Items

	foodID := expCats[0].ID
	activeAccID := accounts[0].ID

	inactiveWithSpend := decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name":            "旧卡",
			"defaultCurrency": "CNY",
		}),
		http.StatusCreated,
	)
	inactiveEmpty := decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name":            "废弃卡",
			"defaultCurrency": "CNY",
		}),
		http.StatusCreated,
	)

	// Record expenses on activeAcc and inactiveWithSpend in 2026-08
	_ = decodeResponse[domain.Transaction](
		t,
		h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt": "2026-08-05 12:00:00",
			"direction":  "expense",
			"categoryId": foodID,
			"amountCny":  "100.00",
			"accountId":  activeAccID,
			"note":       "午餐",
		}),
		http.StatusCreated,
	)
	_ = decodeResponse[domain.Transaction](
		t,
		h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt": "2026-08-06 12:00:00",
			"direction":  "expense",
			"categoryId": foodID,
			"amountCny":  "200.00",
			"accountId":  inactiveWithSpend.ID,
			"note":       "晚餐",
		}),
		http.StatusCreated,
	)

	// Deactivate both created accounts
	_ = decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/accounts/%d", inactiveWithSpend.ID), testAdminToken, map[string]any{
			"isActive": false,
		}),
		http.StatusOK,
	)
	_ = decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/accounts/%d", inactiveEmpty.ID), testAdminToken, map[string]any{
			"isActive": false,
		}),
		http.StatusOK,
	)

	// Create and settle a trip in 2026-08 -> produces trip_settlement with account_id = NULL
	trip := decodeResponse[domain.TripSummary](
		t,
		h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]any{
			"name": "夏日短途",
		}),
		http.StatusCreated,
	)
	_ = decodeResponse[domain.TripExpense](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/expenses", trip.ID), testAdminToken, map[string]any{
			"occurredAt": "2026-08-10 10:00:00",
			"categoryId": foodID,
			"amountCny":  "500.00",
			"accountId":  activeAccID,
			"note":       "住宿",
		}),
		http.StatusCreated,
	)
	_ = decodeResponse[domain.TripDetail](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/settle", trip.ID), testAdminToken, map[string]any{
			"occurredAt":            "2026-08-12 20:00:00",
			"splitReimbursementCny": "400.00",
		}),
		http.StatusOK,
	)

	checkAccounts := func(label string, totalExpense string, list []domain.AccountAggregate) {
		t.Helper()
		totalCents, err := domain.ParseCNYCents(totalExpense)
		if err != nil {
			t.Fatalf("%s: parse total expense: %v", label, err)
		}
		if totalCents != 40000 {
			t.Fatalf("%s: expected total expense 400.00, got %s", label, totalExpense)
		}

		var (
			sumCents          int64
			foundActive       bool
			foundInactiveUsed bool
			foundTrip         bool
		)
		for _, item := range list {
			cents, err := domain.ParseCNYCents(item.AmountCNY)
			if err != nil {
				t.Fatalf("%s: parse account %s amount: %v", label, item.Name, err)
			}
			sumCents += cents

			if item.AccountID == nil {
				foundTrip = true
				if item.Name != "旅行结账" || !item.IsTripSettlement || item.AmountCNY != "100.00" || item.Percentage != "25.00" || item.Count != 1 {
					t.Fatalf("%s: unexpected trip settlement bucket: %+v", label, item)
				}
				continue
			}
			switch *item.AccountID {
			case activeAccID:
				foundActive = true
				if item.AmountCNY != "100.00" || item.Percentage != "25.00" || item.Count != 1 {
					t.Fatalf("%s: unexpected active account row: %+v", label, item)
				}
			case inactiveWithSpend.ID:
				foundInactiveUsed = true
				if item.IsActive || item.AmountCNY != "200.00" || item.Percentage != "50.00" || item.Count != 1 {
					t.Fatalf("%s: unexpected inactive-with-spend row: %+v", label, item)
				}
			case inactiveEmpty.ID:
				t.Fatalf("%s: inactive account without expenses must be omitted: %+v", label, item)
			}
		}
		if !foundActive || !foundInactiveUsed || !foundTrip {
			t.Fatalf("%s: missing expected buckets (active=%v inactiveUsed=%v trip=%v): %+v",
				label, foundActive, foundInactiveUsed, foundTrip, list)
		}
		if sumCents != totalCents {
			t.Fatalf("%s: expenseAccounts sum %d != expenseCny %d", label, sumCents, totalCents)
		}
	}

	monthly := decodeResponse[domain.MonthlyAnalytics](
		t,
		h.doJSON(http.MethodGet, "/api/v1/analytics/monthly?year=2026&month=8", testAdminToken, nil),
		http.StatusOK,
	)
	checkAccounts("monthly 2026-08", monthly.ExpenseCNY, monthly.ExpenseAccounts)

	yearly := decodeResponse[domain.YearlyAnalytics](
		t,
		h.doJSON(http.MethodGet, "/api/v1/analytics/yearly?year=2026", testAdminToken, nil),
		http.StatusOK,
	)
	checkAccounts("yearly 2026", yearly.ExpenseCNY, yearly.ExpenseAccounts)
}

func TestTransactionsForeignCurrencySummaries(t *testing.T) {
	h := newTestHarness(t)

	expCats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK).Items
	incCats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=income", testAdminToken, nil), http.StatusOK).Items
	accounts := decodeResponse[struct {
		Items []domain.Account `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/accounts", testAdminToken, nil), http.StatusOK).Items

	foodID := expCats[0].ID
	salaryID := incCats[0].ID
	accID := accounts[0].ID

	// Pure CNY expense
	_ = decodeResponse[domain.Transaction](t, h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt": "2026-06-01 12:00:00",
		"direction":  "expense",
		"categoryId": foodID,
		"amountCny":  "50.00",
		"accountId":  accID,
		"note":       "人民币午饭",
	}), http.StatusCreated)

	// USD expense #1 (with 4-decimal precision)
	_ = decodeResponse[domain.Transaction](t, h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt":      "2026-06-02 12:00:00",
		"direction":       "expense",
		"categoryId":      foodID,
		"amountCny":       "100.00",
		"accountId":       accID,
		"note":            "美金消费1",
		"foreignAmount":   "13.505",
		"foreignCurrency": "usd",
	}), http.StatusCreated)

	// USD expense #2
	_ = decodeResponse[domain.Transaction](t, h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt":      "2026-06-03 12:00:00",
		"direction":       "expense",
		"categoryId":      foodID,
		"amountCny":       "200.00",
		"accountId":       accID,
		"note":            "美金消费2",
		"foreignAmount":   "26.495",
		"foreignCurrency": "USD",
	}), http.StatusCreated)

	// USD income
	_ = decodeResponse[domain.Transaction](t, h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt":      "2026-06-04 09:00:00",
		"direction":       "income",
		"categoryId":      salaryID,
		"amountCny":       "720.00",
		"accountId":       accID,
		"note":            "美金收入",
		"foreignAmount":   "100.00",
		"foreignCurrency": "USD",
	}), http.StatusCreated)

	// HKD expense
	_ = decodeResponse[domain.Transaction](t, h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt":      "2026-06-05 18:00:00",
		"direction":       "expense",
		"categoryId":      foodID,
		"amountCny":       "180.00",
		"accountId":       accID,
		"note":            "港币消费",
		"foreignAmount":   "195.25",
		"foreignCurrency": "HKD",
	}), http.StatusCreated)

	// 1. Specific currency filter (USD) with pagination pageSize=1 must aggregate ALL 3 USD rows
	usdRes := decodeResponse[domain.TransactionListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/transactions?year=2026&currency=USD&page=1&pageSize=1", testAdminToken, nil),
		http.StatusOK,
	)
	if usdRes.Total != 3 || len(usdRes.Items) != 1 {
		t.Fatalf("expected 3 total USD transactions (1 on page), got total=%d len=%d", usdRes.Total, len(usdRes.Items))
	}
	if usdRes.Summary.IncomeCNY != "720.00" || usdRes.Summary.ExpenseCNY != "300.00" || usdRes.Summary.NetCNY != "420.00" {
		t.Fatalf("unexpected USD CNY summary: %+v", usdRes.Summary)
	}
	if len(usdRes.Summary.ForeignSummaries) != 1 {
		t.Fatalf("expected 1 foreign summary for USD, got %+v", usdRes.Summary.ForeignSummaries)
	}
	usdSum := usdRes.Summary.ForeignSummaries[0]
	if usdSum.Currency != "USD" || usdSum.Income != "100.00" || usdSum.Expense != "40.00" || usdSum.Net != "60.00" || usdSum.Count != 3 {
		t.Fatalf("unexpected USD foreign summary: %+v", usdSum)
	}

	// 2. Foreign filter ("foreign") returns sorted multi-currency breakdown (HKD, USD)
	foreignRes := decodeResponse[domain.TransactionListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/transactions?year=2026&currency=foreign", testAdminToken, nil),
		http.StatusOK,
	)
	if foreignRes.Total != 4 || foreignRes.Summary.IncomeCNY != "720.00" || foreignRes.Summary.ExpenseCNY != "480.00" || foreignRes.Summary.NetCNY != "240.00" {
		t.Fatalf("unexpected foreign CNY summary: %+v", foreignRes.Summary)
	}
	if len(foreignRes.Summary.ForeignSummaries) != 2 {
		t.Fatalf("expected 2 foreign summaries (HKD, USD), got %+v", foreignRes.Summary.ForeignSummaries)
	}
	hkdSum := foreignRes.Summary.ForeignSummaries[0]
	if hkdSum.Currency != "HKD" || hkdSum.Income != "0.00" || hkdSum.Expense != "195.25" || hkdSum.Net != "-195.25" || hkdSum.Count != 1 {
		t.Fatalf("unexpected HKD foreign summary: %+v", hkdSum)
	}
	usdSum2 := foreignRes.Summary.ForeignSummaries[1]
	if usdSum2.Currency != "USD" || usdSum2.Income != "100.00" || usdSum2.Expense != "40.00" || usdSum2.Net != "60.00" || usdSum2.Count != 3 {
		t.Fatalf("unexpected USD foreign summary in multi-currency query: %+v", usdSum2)
	}

	// 3. Unmatched specific currency returns empty slice (never null)
	eurRec := h.doJSON(http.MethodGet, "/api/v1/transactions?year=2026&currency=EUR", testAdminToken, nil)
	eurRes := decodeResponse[domain.TransactionListResult](t, eurRec, http.StatusOK)
	if eurRes.Total != 0 || eurRes.Summary.ForeignSummaries == nil || len(eurRes.Summary.ForeignSummaries) != 0 {
		t.Fatalf("expected empty non-nil foreignSummaries for EUR, got %+v", eurRes.Summary)
	}
	if !strings.Contains(eurRec.Body.String(), `"foreignSummaries":[]`) {
		t.Fatalf("expected JSON empty array for foreignSummaries, got body=%s", eurRec.Body.String())
	}

	// 4. CNY-only filter returns empty foreignSummaries
	cnyRes := decodeResponse[domain.TransactionListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/transactions?year=2026&currency=CNY", testAdminToken, nil),
		http.StatusOK,
	)
	if cnyRes.Total != 1 || cnyRes.Summary.ExpenseCNY != "50.00" || len(cnyRes.Summary.ForeignSummaries) != 0 {
		t.Fatalf("expected 1 CNY row and empty foreignSummaries, got %+v", cnyRes.Summary)
	}
}

func TestDirectEntryRetriesAndTripExpenseEdits(t *testing.T) {
	h := newTestHarness(t)
	cats, err := h.service.ListCategories(t.Context(), "expense", false)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := h.service.ListAccounts(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	entry := map[string]any{
		"categoryId": cats[0].ID, "accountId": accounts[0].ID, "amountCny": "15.90",
		"direction": "expense", "idempotencyKey": "  direct\u200b  ",
	}
	post := func(path string) *httptest.ResponseRecorder {
		return h.doJSON(http.MethodPost, path, testAdminToken, entry)
	}
	tx := decodeResponse[domain.Transaction](t, post("/api/v1/transactions"), http.StatusCreated)
	retry := decodeResponse[domain.Transaction](t, post("/api/v1/transactions"), http.StatusOK)
	if retry.ID != tx.ID || tx.IdempotencyKey == nil || *tx.IdempotencyKey != "direct" || tx.TripID != nil || tx.ForeignAmount != nil {
		t.Fatalf("unexpected direct transaction: %+v, retry: %+v", tx, retry)
	}

	// Direct writes use independent keys in the main ledger and trip expenses.
	trip := decodeResponse[domain.TripSummary](t, h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken,
		map[string]string{"name": "测试行程"}), http.StatusCreated)
	path := fmt.Sprintf("/api/v1/trips/%d/expenses", trip.ID)
	delete(entry, "direction")
	entry["foreignAmount"], entry["foreignCurrency"] = "2.5430", "usd"
	expense := decodeResponse[domain.TripExpense](t, post(path), http.StatusCreated)
	again := decodeResponse[domain.TripExpense](t, post(path), http.StatusOK)
	if again.ID != expense.ID || expense.IdempotencyKey == nil || *expense.IdempotencyKey != "direct" ||
		expense.ForeignAmount == nil || *expense.ForeignAmount != "2.543" || expense.ForeignCurrency == nil || *expense.ForeignCurrency != "USD" {
		t.Fatalf("unexpected trip expense: %+v, retry: %+v", expense, again)
	}

	itemPath := fmt.Sprintf("%s/%d", path, expense.ID)
	delete(entry, "idempotencyKey")
	entry["foreignAmount"] = "2.54321"
	if rec := h.doJSON(http.MethodPut, itemPath, testAdminToken, entry); rec.Code != http.StatusBadRequest {
		t.Fatalf("edit accepted excess precision: %d %s", rec.Code, rec.Body)
	}
	entry["amountCny"], entry["foreignAmount"], entry["foreignCurrency"] = "16", "", ""
	edited := decodeResponse[domain.TripExpense](t, h.doJSON(http.MethodPut, itemPath, testAdminToken, entry), http.StatusOK)
	if edited.AmountCNY != "16.00" || edited.ForeignAmount != nil || edited.ForeignCurrency != nil ||
		edited.IdempotencyKey == nil || *edited.IdempotencyKey != "direct" {
		t.Fatalf("edit should clear only the foreign fields and retain the key: %+v", edited)
	}
}

func TestTripLifecycleSplitSettlementAndProtection(t *testing.T) {
	h := newTestHarness(t)

	expCats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK).Items
	accounts := decodeResponse[struct {
		Items []domain.Account `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/accounts", testAdminToken, nil), http.StatusOK).Items

	foodID := expCats[0].ID
	hotelID := expCats[2].ID
	acc1 := accounts[0].ID
	acc2 := accounts[1].ID

	// Create trip
	trip := decodeResponse[domain.TripSummary](
		t,
		h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]any{
			"name": "京都关西行",
			"note": "两人同行",
		}),
		http.StatusCreated,
	)

	// Second ongoing trip is rejected with 409 Conflict
	if rec := h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]any{
		"name": "北海道冬季行",
	}); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 creating second ongoing trip, got %d: %s", rec.Code, rec.Body.String())
	}

	// Unified POST /api/v1/transactions with isTrip=true routes to active ongoing trip
	activeTripRec := decodeResponse[app.CreateTripExpenseRecordResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt":      "2026-10-02 18:30:00",
			"direction":       "expense",
			"categoryId":      foodID,
			"amountCny":       "600.00",
			"accountId":       acc1,
			"note":            "怀石料理",
			"foreignAmount":   "12000",
			"foreignCurrency": "JPY",
			"isTrip":          true,
		}),
		http.StatusCreated,
	)
	if !activeTripRec.IsTrip || activeTripRec.Trip.ID != trip.ID || activeTripRec.Expense.AmountCNY != "600.00" {
		t.Fatalf("unexpected unified trip transaction result: %+v", activeTripRec)
	}

	// Unified POST /api/v1/transactions with isTrip=true rejects income
	if rec := h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt": "2026-10-02 19:00:00",
		"direction":  "income",
		"categoryId": foodID,
		"amountCny":  "100.00",
		"accountId":  acc1,
		"isTrip":     true,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for income with isTrip=true, got %d", rec.Code)
	}

	// Add second expense on another account & currency
	_ = decodeResponse[domain.TripExpense](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/expenses", trip.ID), testAdminToken, map[string]any{
			"occurredAt":      "2026-10-03 10:00:00",
			"categoryId":      hotelID,
			"amountCny":       "1400.00",
			"accountId":       acc2,
			"note":            "温泉旅馆",
			"foreignAmount":   "200.5",
			"foreignCurrency": "USD",
		}),
		http.StatusCreated,
	)

	// Detail checks before settlement
	detail := decodeResponse[domain.TripDetail](
		t,
		h.doJSON(http.MethodGet, fmt.Sprintf("/api/v1/trips/%d", trip.ID), testAdminToken, nil),
		http.StatusOK,
	)
	if detail.Trip.TotalCNY != "2000.00" || len(detail.Trip.ForeignTotals) != 2 || len(detail.AccountBreakdown) != 2 {
		t.Fatalf("unexpected trip detail before settlement: %+v", detail)
	}

	// Reject split > total
	rec := h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/settle", trip.ID), testAdminToken, map[string]any{
		"splitReimbursementCny": "2500.00",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when split > total, got %d", rec.Code)
	}

	// Settle with AA reimbursement 1000.00 -> net 1000.00 into main ledger
	settled := decodeResponse[domain.TripDetail](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/settle", trip.ID), testAdminToken, map[string]any{
			"splitReimbursementCny": "1000.00",
			"splitNote":             "2人同行AA返还",
		}),
		http.StatusOK,
	)
	if settled.Trip.Status != domain.TripStatusSettled || settled.Trip.SettlementAmountCNY == nil || *settled.Trip.SettlementAmountCNY != "1000.00" {
		t.Fatalf("unexpected settled trip: %+v", settled.Trip)
	}
	if settled.SettlementTransaction == nil || settled.SettlementTransaction.SourceType != domain.SourceTripSettlement || settled.SettlementTransaction.AmountCNY != "1000.00" {
		t.Fatalf("unexpected settlement tx: %+v", settled.SettlementTransaction)
	}
	if settled.Trip.NeedsResync {
		t.Fatalf("expected needsResync=false immediately after settle")
	}

	// Settlement transaction is protected against direct PUT/DELETE on /transactions/{id}
	txID := settled.SettlementTransaction.ID
	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/transactions/%d", txID), testAdminToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 deleting trip settlement tx directly, got %d", rec.Code)
	}
	if rec := h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/transactions/%d", txID), testAdminToken, map[string]any{
		"occurredAt": "2026-10-03 10:00:00",
		"direction":  "expense",
		"categoryId": foodID,
		"amountCny":  "1.00",
		"accountId":  acc1,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 editing trip settlement tx directly, got %d", rec.Code)
	}

	// Settled trip cannot be deleted without force=true
	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/trips/%d", trip.ID), testAdminToken, nil); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting settled trip without force, got %d", rec.Code)
	}

	// Add late expense -> needsResync must turn true
	_ = decodeResponse[domain.TripExpense](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/expenses", trip.ID), testAdminToken, map[string]any{
			"occurredAt": "2026-10-04 08:00:00",
			"categoryId": foodID,
			"amountCny":  "200.00",
			"accountId":  acc1,
			"note":       "机场拉面",
		}),
		http.StatusCreated,
	)
	drifted := decodeResponse[domain.TripDetail](
		t,
		h.doJSON(http.MethodGet, fmt.Sprintf("/api/v1/trips/%d", trip.ID), testAdminToken, nil),
		http.StatusOK,
	)
	if !drifted.Trip.NeedsResync || drifted.Trip.NetCNY != "1200.00" {
		t.Fatalf("expected needsResync=true and netCny=1200.00, got %+v", drifted.Trip)
	}

	// Re-settle syncs main ledger tx amount in place
	resynced := decodeResponse[domain.TripDetail](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/settle", trip.ID), testAdminToken, nil),
		http.StatusOK,
	)
	if resynced.Trip.NeedsResync || resynced.SettlementTransaction.ID != txID || resynced.SettlementTransaction.AmountCNY != "1200.00" {
		t.Fatalf("expected resynced tx id=%d amount=1200.00, got %+v", txID, resynced)
	}

	// After settling, no ongoing trip is active -> isTrip=true on POST /api/v1/transactions must fail with 400
	if rec := h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt": "2026-10-05 10:00:00",
		"direction":  "expense",
		"categoryId": foodID,
		"amountCny":  "50.00",
		"accountId":  acc1,
		"isTrip":     true,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for isTrip=true with no ongoing trip, got %d: %s", rec.Code, rec.Body.String())
	}

	// Creating a new ongoing trip succeeds once the first trip is settled,
	// and unsettling the first trip while the second is ongoing must fail with 409.
	trip2 := decodeResponse[domain.TripSummary](
		t,
		h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]any{
			"name": "北海道冬季行",
		}),
		http.StatusCreated,
	)
	if rec := h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/unsettle", trip.ID), testAdminToken, nil); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 unsettling trip while another trip is ongoing, got %d: %s", rec.Code, rec.Body.String())
	}
	// Delete the second ongoing trip so unsettling trip1 succeeds
	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/trips/%d", trip2.ID), testAdminToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting ongoing trip2, got %d", rec.Code)
	}

	// Unsettle removes main ledger tx and restores ongoing status
	unsettled := decodeResponse[domain.TripDetail](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/unsettle", trip.ID), testAdminToken, nil),
		http.StatusOK,
	)
	if unsettled.Trip.Status != domain.TripStatusOngoing || unsettled.SettlementTransaction != nil {
		t.Fatalf("unexpected unsettled trip: %+v", unsettled)
	}
	if rec := h.doJSON(http.MethodGet, fmt.Sprintf("/api/v1/transactions/%d", txID), testAdminToken, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected settlement tx %d to be deleted after unsettle, got %d", txID, rec.Code)
	}
}

func TestShortcutsIngestTokensAndIdempotency(t *testing.T) {
	h := newTestHarness(t)

	// Create foreign-currency account "U" (defaultCurrency=USD)
	_ = decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name":            "U",
			"defaultCurrency": "USD",
		}),
		http.StatusCreated,
	)

	// Create write-only API token
	tokResp := decodeResponse[domain.CreatedAPIToken](
		t,
		h.doJSON(http.MethodPost, "/api/v1/tokens", testAdminToken, map[string]any{
			"name": "iPhone 快捷指令",
		}),
		http.StatusCreated,
	)
	if !strings.HasPrefix(tokResp.Token, "kb_") || !tokResp.Item.IsActive {
		t.Fatalf("unexpected created api token: %+v", tokResp)
	}

	// Write-only token cannot access admin endpoints
	if rec := h.doJSON(http.MethodGet, "/api/v1/transactions", tokResp.Token, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for write-only token on admin route, got %d", rec.Code)
	}

	// Fault-tolerant ingest: zero-width chars, fused date, emoji-free category, auto USD fallback
	ingestReq := map[string]any{
		"occurredAt":     "\u200b2026/9/516:10:00",
		"direction":      "支出",
		"category":       "餐饮",
		"amount":         "\u200b45.5",
		"account":        "U ",
		"note":           "\u200b午餐 ",
		"foreignAmount":  "6.88",
		"idempotencyKey": "sc-tx-001",
	}
	res1 := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, ingestReq),
		http.StatusCreated,
	)
	if res1.IsTrip || res1.Duplicate || res1.Transaction == nil || res1.Transaction.AmountCNY != "45.50" || res1.Transaction.CategoryName != "餐饮" {
		t.Fatalf("unexpected ingest result: %+v", res1)
	}
	if res1.Transaction.ForeignCurrency == nil || *res1.Transaction.ForeignCurrency != "USD" {
		t.Fatalf("expected auto USD fallback from account defaultCurrency, got %+v", res1.Transaction)
	}
	if !strings.Contains(res1.Summary, "🍽️餐饮 ¥45.50") || !strings.Contains(res1.Summary, "6.88 USD") || !strings.Contains(res1.Summary, "本月支出 ¥45.50") {
		t.Fatalf("unexpected summary: %q", res1.Summary)
	}

	// Idempotent retry returns 200 OK with duplicate=true and identical ID
	res2 := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, ingestReq),
		http.StatusOK,
	)
	if res2.IsTrip || !res2.Duplicate || res2.Transaction == nil || res2.Transaction.ID != res1.Transaction.ID {
		t.Fatalf("expected idempotent retry to return original tx %d, got %+v", res1.Transaction.ID, res2)
	}

	// Legacy separate /api/v1/ingest/trip-expense route has been merged & removed
	if rec := h.doJSON(http.MethodPost, "/api/v1/ingest/trip-expense", tokResp.Token, map[string]any{
		"category": "餐饮",
		"amount":   "128",
		"account":  "U",
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for removed /api/v1/ingest/trip-expense route, got %d", rec.Code)
	}

	// Unified ingest with isTrip=true without an active ongoing trip fails with 400
	if rec := h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, map[string]any{
		"category": "餐饮",
		"amount":   "128",
		"account":  "U",
		"isTrip":   true,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no ongoing trip, got %d: %s", rec.Code, rec.Body.String())
	}

	// Create ongoing trip, then ingest with isTrip="旅行" -> routes to sole active ongoing trip!
	trip := decodeResponse[domain.TripSummary](
		t,
		h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]any{"name": "川西自驾"}),
		http.StatusCreated,
	)
	tripIngestReq := map[string]any{
		"isTrip":         "\u200b旅行",
		"category":       "餐饮",
		"amount":         128,
		"account":        "U",
		"note":           "牦牛肉火锅",
		"foreignAmount":  19.38,
		"idempotencyKey": "sc-trip-001",
	}
	tripIngest := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, tripIngestReq),
		http.StatusCreated,
	)
	if !tripIngest.IsTrip || tripIngest.Trip == nil || tripIngest.Expense == nil || tripIngest.Trip.ID != trip.ID || tripIngest.Trip.TotalCNY != "128.00" || !strings.Contains(tripIngest.Summary, "川西自驾") {
		t.Fatalf("unexpected trip ingest result: %+v", tripIngest)
	}

	// Idempotent retry for trip ingest returns 200 OK with duplicate=true
	tripIngestDup := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, tripIngestReq),
		http.StatusOK,
	)
	if !tripIngestDup.IsTrip || !tripIngestDup.Duplicate || tripIngestDup.Expense == nil || tripIngestDup.Expense.ID != tripIngest.Expense.ID {
		t.Fatalf("expected idempotent retry for trip ingest, got %+v", tripIngestDup)
	}

	// Unified ingest rejects income when isTrip=true
	if rec := h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, map[string]any{
		"direction": "收入",
		"category":  "工资",
		"amount":    "100",
		"account":   "U",
		"isTrip":    true,
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for income with isTrip=true, got %d", rec.Code)
	}

	// Revoke token -> subsequent ingest returns 401
	revokedTok := decodeResponse[domain.APIToken](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/tokens/%d/revoke", tokResp.Item.ID), testAdminToken, nil),
		http.StatusOK,
	)
	if revokedTok.IsActive {
		t.Fatalf("expected token to be inactive after revoke, got %+v", revokedTok)
	}
	if rec := h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, ingestReq); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revoking api token, got %d", rec.Code)
	}

	// Delete revoked token -> removed from token list
	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/tokens/%d", tokResp.Item.ID), testAdminToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting revoked token, got %d: %s", rec.Code, rec.Body.String())
	}
	listAfterDelete := decodeResponse[struct {
		Items []domain.APIToken `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/tokens", testAdminToken, nil), http.StatusOK)
	if len(listAfterDelete.Items) != 0 {
		t.Fatalf("expected 0 tokens after delete, got %+v", listAfterDelete.Items)
	}

	// Directly delete an active token without revoking first -> immediately invalidates and removes it
	activeTok := decodeResponse[domain.CreatedAPIToken](
		t,
		h.doJSON(http.MethodPost, "/api/v1/tokens", testAdminToken, map[string]any{"name": "临时设备"}),
		http.StatusCreated,
	)
	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/tokens/%d", activeTok.Item.ID), testAdminToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 directly deleting active token, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", activeTok.Token, ingestReq); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after directly deleting active token, got %d", rec.Code)
	}
	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/tokens/%d", activeTok.Item.ID), testAdminToken, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting already-deleted token, got %d", rec.Code)
	}
}

func TestImportBundleFeeErrorsIdentifyRecord(t *testing.T) {
	h := newTestHarness(t)
	for _, tc := range []struct {
		key              string
		item             map[string]any
		location, reason string
	}{
		{"accounts", map[string]any{"name": "手续费测试", "feeEnabled": true, "feeRate": "0"}, "accounts[手续费测试]", "手续费比例必须大于 0"},
		{"transactions", map[string]any{"occurredAt": "2026-05-01", "direction": "收入", "amountCny": "10", "feeCny": "1"}, "transactions[0]", "收入不支持设置手续费"},
		{"trips", map[string]any{"name": "旅行测试", "expenses": []map[string]any{{"occurredAt": "2026-05-01", "amountCny": "10", "feeCny": "10"}}}, "trips[0].expenses[0]", "手续费必须小于总金额"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			rec := h.doJSON(http.MethodPost, "/api/v1/import/bundle", testAdminToken, map[string]any{tc.key: []map[string]any{tc.item}})
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.location) || !strings.Contains(rec.Body.String(), tc.reason) {
				t.Fatalf("unexpected error %d %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestImportBundleIdempotencyAndExports(t *testing.T) {
	h := newTestHarness(t)

	// Pre-create an ongoing trip to verify settled historical trips in ImportBundle do not
	// collide with the single-ongoing-trip partial unique index.
	_ = decodeResponse[domain.TripSummary](
		t,
		h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]any{"name": "当前进行中测试行程"}),
		http.StatusCreated,
	)

	bundle := map[string]any{
		"settings": map[string]any{
			"bookName":          "导入测试账本",
			"trackingStartDate": "2025-10-15",
		},
		"accounts": []map[string]any{
			{"name": "招行卡", "defaultCurrency": "CNY"},
			{"name": "U", "defaultCurrency": "USD"},
		},
		"transactions": []map[string]any{
			{
				"occurredAt":     "2026/05/01 12:00:00",
				"direction":      "支出",
				"category":       "🍽️餐饮",
				"amountCny":      "68.5",
				"account":        "招行卡",
				"note":           "午饭",
				"idempotencyKey": "imp-tx-1",
			},
			{
				"occurredAt":     "2026/05/15 09:00:00",
				"direction":      "收入",
				"category":       "工资",
				"amountCny":      "12000",
				"account":        "招行卡",
				"note":           "五月工资",
				"idempotencyKey": "imp-tx-2",
			},
		},
		"trips": []map[string]any{
			{
				"name": "五一厦门行",
				"expenses": []map[string]any{
					{
						"occurredAt":     "2026-05-02 13:00:00",
						"category":       "餐饮",
						"amountCny":      "300",
						"account":        "招行卡",
						"note":           "海鲜",
						"idempotencyKey": "imp-te-1",
					},
					{
						"occurredAt":      "2026-05-03 11:00:00",
						"category":        "住宿",
						"amountCny":       "700",
						"account":         "U",
						"foreignAmount":   "98.50",
						"foreignCurrency": "USD",
						"note":            "民宿",
						"idempotencyKey":  "imp-te-2",
					},
				},
				"settlement": map[string]any{
					"occurredAt":          "2026-05-04 20:00:00",
					"category":            "⛰️风景",
					"note":                "五一厦门行",
					"settlementAmountCny": "650.00",
					"splitNote":           "同行分摊返还",
				},
			},
		},
	}

	first := decodeResponse[domain.ImportBundleResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/import/bundle", testAdminToken, bundle),
		http.StatusOK,
	)
	if first.TransactionsInserted != 2 || first.TripsCreated != 1 || first.TripExpensesInserted != 2 || first.TripsSettled != 1 {
		t.Fatalf("unexpected first import result: %+v", first)
	}
	if len(first.TripReconcile) != 2 {
		t.Fatalf("expected 2 trips in reconcile, got %+v", first.TripReconcile)
	}
	var xiamenTrip *domain.TripReconcileRow
	for i := range first.TripReconcile {
		if first.TripReconcile[i].Name == "五一厦门行" {
			xiamenTrip = &first.TripReconcile[i]
			break
		}
	}
	if xiamenTrip == nil || xiamenTrip.SplitReimbursementCNY != "350.00" || xiamenTrip.SettlementAmountCNY == nil || *xiamenTrip.SettlementAmountCNY != "650.00" {
		t.Fatalf("expected auto-derived split 350.00 and settlement 650.00, got %+v", first.TripReconcile)
	}
	if len(first.MonthlyReconcile) != 1 || first.MonthlyReconcile[0].ExpenseCNY != "718.50" || first.MonthlyReconcile[0].IncomeCNY != "12000.00" {
		t.Fatalf("unexpected monthly reconcile: %+v", first.MonthlyReconcile)
	}

	// Second run must be 100% idempotent
	second := decodeResponse[domain.ImportBundleResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/import/bundle", testAdminToken, bundle),
		http.StatusOK,
	)
	if second.TransactionsInserted != 0 || second.TransactionsSkipped != 2 || second.TripExpensesInserted != 0 || second.TripExpensesSkipped != 2 || second.TripsSettled != 0 {
		t.Fatalf("expected idempotent second run, got %+v", second)
	}

	// Export CSV (UTF-8 BOM + header + 3 rows)
	csvRec := h.doJSON(http.MethodGet, "/api/v1/export/csv?year=2026", testAdminToken, nil)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on CSV export, got %d", csvRec.Code)
	}
	rawCSV := csvRec.Body.Bytes()
	if !bytes.HasPrefix(rawCSV, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM on CSV export")
	}
	records, err := csv.NewReader(bytes.NewReader(rawCSV[3:])).ReadAll()
	if err != nil {
		t.Fatalf("parse exported CSV: %v", err)
	}
	if len(records) != 4 { // header + 2 normal tx + 1 trip settlement tx
		t.Fatalf("expected 4 CSV rows (header + 3 tx), got %d", len(records))
	}

	// Export JSON full backup
	backup := decodeResponse[domain.FullBackupExport](
		t,
		h.doJSON(http.MethodGet, "/api/v1/export/json", testAdminToken, nil),
		http.StatusOK,
	)
	if backup.Settings.BookName != "导入测试账本" || len(backup.Trips) != 2 || len(backup.TripExpenses) != 2 || len(backup.Transactions) != 3 {
		t.Fatalf("unexpected JSON backup counts: trips=%d expenses=%d tx=%d", len(backup.Trips), len(backup.TripExpenses), len(backup.Transactions))
	}
	if backup.Settings.TrackingStartDate == nil || *backup.Settings.TrackingStartDate != "2026-05-01" {
		t.Fatalf("expected dynamic trackingStartDate 2026-05-01 from earliest imported entry, got %v", backup.Settings.TrackingStartDate)
	}
	for _, trip := range backup.Trips {
		if trip.ID == xiamenTrip.TripID {
			settledAt := time.Date(2026, 5, 4, 20, 0, 0, 0, h.service.Location())
			if trip.SettledAt == nil || !trip.SettledAt.Equal(settledAt) || trip.SettlementTransactionID == nil {
				t.Fatalf("expected original settlement time and transaction in backup: %+v", trip)
			}
		} else if trip.SettledAt != nil || trip.SettlementTransactionID != nil || trip.SettlementAmountCNY != nil {
			t.Fatalf("ongoing trip should have no settlement fields: %+v", trip)
		}
	}
}

func TestDynamicTrackingStartDateAcrossTransactionsAndTrips(t *testing.T) {
	h := newTestHarness(t)

	expCats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK).Items
	accounts := decodeResponse[struct {
		Items []domain.Account `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/accounts", testAdminToken, nil), http.StatusOK).Items

	foodID := expCats[0].ID
	wechatID := accounts[0].ID

	assertStart := func(label string, wantDate string, wantDays int) {
		t.Helper()
		settings := decodeResponse[domain.LedgerOverview](
			t,
			h.doJSON(http.MethodGet, "/api/v1/settings", testAdminToken, nil),
			http.StatusOK,
		)
		yearly := decodeResponse[domain.YearlyAnalytics](
			t,
			h.doJSON(http.MethodGet, "/api/v1/analytics/yearly?year=2026", testAdminToken, nil),
			http.StatusOK,
		)
		if len(settings.AvailableYears) == 0 || !slices.Equal(yearly.AvailableYears, settings.AvailableYears) {
			t.Fatalf("%s: settings and yearly report disagree on available years: %v, %v", label, settings.AvailableYears, yearly.AvailableYears)
		}
		if wantDate == "" {
			if settings.TrackingStartDate != nil || yearly.TrackingStartDate != nil {
				t.Fatalf("%s: expected nil trackingStartDate, got settings=%v yearly=%v", label, settings.TrackingStartDate, yearly.TrackingStartDate)
			}
		} else {
			if settings.TrackingStartDate == nil || *settings.TrackingStartDate != wantDate {
				t.Fatalf("%s: expected settings trackingStartDate=%q, got %v", label, wantDate, settings.TrackingStartDate)
			}
			if yearly.TrackingStartDate == nil || *yearly.TrackingStartDate != wantDate {
				t.Fatalf("%s: expected yearly trackingStartDate=%q, got %v", label, wantDate, yearly.TrackingStartDate)
			}
		}
		if yearly.TrackedDays != wantDays {
			t.Fatalf("%s: expected trackedDays=%d, got %d", label, wantDays, yearly.TrackedDays)
		}
	}

	// 1. Empty ledger: trackingStartDate is nil and trackedDays is 0.
	assertStart("empty", "", 0)

	// 2. Trip expense only (early morning +08:00, previous calendar day in UTC) must use ledger timezone.
	trip := decodeResponse[domain.TripSummary](
		t,
		h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]any{"name": "跨年旅行"}),
		http.StatusCreated,
	)
	tripExpLater := decodeResponse[domain.TripExpense](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/expenses", trip.ID), testAdminToken, map[string]any{
			"occurredAt": "2026-12-20T00:30:00+08:00",
			"categoryId": foodID,
			"amountCny":  "88.00",
			"accountId":  wechatID,
			"note":       "凌晨宵夜",
		}),
		http.StatusCreated,
	)
	assertStart("trip-only", "2026-12-20", 9)

	// 3. Earlier main transaction shifts trackingStartDate earlier.
	mainTx := decodeResponse[domain.Transaction](
		t,
		h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt": "2026-12-10T10:00:00+08:00",
			"direction":  "expense",
			"categoryId": foodID,
			"amountCny":  "45.00",
			"accountId":  wechatID,
			"note":       "日常午餐",
		}),
		http.StatusCreated,
	)
	assertStart("earlier-main-tx", "2026-12-10", 19)

	// 4. Even earlier trip expense takes precedence over main transaction.
	tripExpEarlier := decodeResponse[domain.TripExpense](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/expenses", trip.ID), testAdminToken, map[string]any{
			"occurredAt": "2026-12-01T23:59:59+08:00",
			"categoryId": foodID,
			"amountCny":  "120.00",
			"accountId":  wechatID,
			"note":       "机票订金",
		}),
		http.StatusCreated,
	)
	assertStart("earlier-trip-expense", "2026-12-01", 28)

	// 5. Updating settings does not override dynamic trackingStartDate.
	updatedSettings := decodeResponse[domain.LedgerSettings](
		t,
		h.doJSON(http.MethodPut, "/api/v1/settings", testAdminToken, map[string]any{
			"bookName":          "动态账本",
			"trackingStartDate": "2020-01-01",
		}),
		http.StatusOK,
	)
	if updatedSettings.TrackingStartDate == nil || *updatedSettings.TrackingStartDate != "2026-12-01" {
		t.Fatalf("expected PUT settings to keep dynamic start date 2026-12-01, got %v", updatedSettings.TrackingStartDate)
	}

	// 6. Deleting earliest records advances trackingStartDate step by step and returns to nil when empty.
	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/trips/%d/expenses/%d", trip.ID, tripExpEarlier.ID), testAdminToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete earlier trip expense: %d %s", rec.Code, rec.Body.String())
	}
	assertStart("after-delete-earlier-trip", "2026-12-10", 19)

	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/transactions/%d", mainTx.ID), testAdminToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete main tx: %d %s", rec.Code, rec.Body.String())
	}
	assertStart("after-delete-main-tx", "2026-12-20", 9)

	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/trips/%d/expenses/%d", trip.ID, tripExpLater.ID), testAdminToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete last trip expense: %d %s", rec.Code, rec.Body.String())
	}
	assertStart("after-delete-all", "", 0)
}

func TestShortcutAutoTripModeAndTripControl(t *testing.T) {
	h := newTestHarness(t)

	_ = decodeResponse[domain.Account](
		t,
		h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name":            "U",
			"defaultCurrency": "USD",
		}),
		http.StatusCreated,
	)

	tokResp := decodeResponse[domain.CreatedAPIToken](
		t,
		h.doJSON(http.MethodPost, "/api/v1/tokens", testAdminToken, map[string]any{
			"name": "iPhone 快捷指令",
		}),
		http.StatusCreated,
	)

	// 1. Status with no active trip
	statusIdle := decodeResponse[app.IngestTripResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/trip", tokResp.Token, map[string]any{
			"action": "status",
		}),
		http.StatusOK,
	)
	if statusIdle.Active || statusIdle.Trip != nil || !strings.Contains(statusIdle.Summary, "没有进行中的旅行") {
		t.Fatalf("unexpected idle trip status: %+v", statusIdle)
	}

	// 2. isTrip="auto" with no active trip routes expense to main ledger
	mainAuto := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, map[string]any{
			"direction":      "支出",
			"category":       "餐饮",
			"amount":         "32.5",
			"account":        "U",
			"note":           "日常午饭",
			"isTrip":         "auto",
			"idempotencyKey": "auto-main-1",
		}),
		http.StatusCreated,
	)
	if mainAuto.IsTrip || mainAuto.Transaction == nil || mainAuto.Transaction.AmountCNY != "32.50" {
		t.Fatalf("expected auto mode without active trip to write main ledger, got %+v", mainAuto)
	}

	// 3. Settle without active trip fails with 400
	if rec := h.doJSON(http.MethodPost, "/api/v1/ingest/trip", tokResp.Token, map[string]any{
		"action": "settle",
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 settling with no active trip, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Start trip via /api/v1/ingest/trip using shortcut token
	started := decodeResponse[app.IngestTripResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/trip", tokResp.Token, map[string]any{
			"action": "start",
			"name":   "2026东京",
		}),
		http.StatusCreated,
	)
	if !started.Active || started.Trip == nil || started.Trip.Name != "2026东京" || !strings.Contains(started.Summary, "已开始旅行") {
		t.Fatalf("unexpected start trip response: %+v", started)
	}

	// Starting another trip while one is active returns 409 Conflict
	if rec := h.doJSON(http.MethodPost, "/api/v1/ingest/trip", tokResp.Token, map[string]any{
		"action": "start",
		"name":   "2026大阪",
	}); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 starting duplicate active trip, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. isTrip="auto" with active trip routes EXPENSE to active trip
	tripAuto := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, map[string]any{
			"direction":      "支出",
			"category":       "🍽️餐饮",
			"amount":         "260",
			"account":        "U",
			"note":           "寿喜烧",
			"foreignAmount":  "36.5",
			"isTrip":         "auto",
			"idempotencyKey": "auto-trip-1",
		}),
		http.StatusCreated,
	)
	if !tripAuto.IsTrip || tripAuto.Trip == nil || tripAuto.Expense == nil || tripAuto.Trip.Name != "2026东京" || tripAuto.Trip.TotalCNY != "260.00" {
		t.Fatalf("expected auto mode expense during active trip to write trip_expenses, got %+v", tripAuto)
	}

	// 6. isTrip="auto" with active trip still routes INCOME to main ledger
	incomeAuto := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, map[string]any{
			"direction":      "收入",
			"category":       "🧧红包",
			"amount":         "200",
			"account":        "U",
			"note":           "旅途红包",
			"isTrip":         "自动",
			"idempotencyKey": "auto-income-1",
		}),
		http.StatusCreated,
	)
	if incomeAuto.IsTrip || incomeAuto.Transaction == nil || incomeAuto.Transaction.Direction != domain.DirectionIncome {
		t.Fatalf("expected auto mode income during active trip to write main ledger, got %+v", incomeAuto)
	}

	// 7. Status during active trip shows count, CNY total, and foreign total
	statusActive := decodeResponse[app.IngestTripResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/trip", tokResp.Token, map[string]any{
			"action": "查看",
		}),
		http.StatusOK,
	)
	if !statusActive.Active || statusActive.Trip == nil || statusActive.Trip.ExpenseCount != 1 ||
		!strings.Contains(statusActive.Summary, "¥260.00") || !strings.Contains(statusActive.Summary, "36.50 USD") {
		t.Fatalf("unexpected active trip status: %+v", statusActive)
	}

	// 8. Settle active trip via /api/v1/ingest/trip with optional split reimbursement
	settled := decodeResponse[app.IngestTripResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/trip", tokResp.Token, map[string]any{
			"action":                "settle",
			"splitReimbursementCny": "60",
		}),
		http.StatusOK,
	)
	if settled.Active || settled.Trip == nil || settled.Trip.Status != domain.TripStatusSettled ||
		settled.Trip.NetCNY != "200.00" || !strings.Contains(settled.Summary, "实入主账 ¥200.00") {
		t.Fatalf("unexpected settled trip response: %+v", settled)
	}

	// 9. After settling, isTrip="auto" routes expense back to main ledger
	afterSettle := decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, map[string]any{
			"direction": "支出",
			"category":  "交通",
			"amount":    "18",
			"account":   "U",
			"note":      "机场快线",
			"isTrip":    "auto",
		}),
		http.StatusCreated,
	)
	if afterSettle.IsTrip || afterSettle.Transaction == nil || afterSettle.Transaction.AmountCNY != "18.00" {
		t.Fatalf("expected auto mode after settle to write main ledger, got %+v", afterSettle)
	}
}

func TestDedicatedIngestListenerIsolation(t *testing.T) {
	h := newTestHarness(t)

	tokResp := decodeResponse[domain.CreatedAPIToken](
		t,
		h.doJSON(http.MethodPost, "/api/v1/tokens", testAdminToken, map[string]any{
			"name": "公网快捷指令",
		}),
		http.StatusCreated,
	)

	// UI, health, and admin API are completely unreachable (404) on the ingest listener.
	for _, path := range []string{"/", "/api/health", "/api/v1/transactions", "/api/v1/trips", "/api/v1/settings"} {
		if rec := h.doIngestJSON(http.MethodGet, path, testAdminToken, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 on ingest listener for GET %s, got %d", path, rec.Code)
		}
	}

	// ADMIN_TOKEN is rejected with 401 on the ingest listener even for ingest paths.
	if rec := h.doIngestJSON(http.MethodPost, "/api/v1/ingest/transaction", testAdminToken, map[string]any{
		"category": "餐饮",
		"amount":   "20",
		"account":  "微信",
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected ADMIN_TOKEN to be rejected (401) on dedicated ingest listener, got %d", rec.Code)
	}

	// Active revocable API token works end-to-end for trip control and auto-routed transaction ingest.
	started := decodeResponse[app.IngestTripResult](
		t,
		h.doIngestJSON(http.MethodPost, "/api/v1/ingest/trip", tokResp.Token, map[string]any{
			"action": "start",
			"name":   "公网测试行程",
		}),
		http.StatusCreated,
	)
	if !started.Active || started.Trip == nil || started.Trip.Name != "公网测试行程" {
		t.Fatalf("unexpected trip start on ingest listener: %+v", started)
	}

	recTx := decodeResponse[app.IngestTransactionResult](
		t,
		h.doIngestJSON(http.MethodPost, "/api/v1/ingest/transaction", tokResp.Token, map[string]any{
			"category":       "餐饮",
			"amount":         "88.8",
			"account":        "微信",
			"note":           "拉面",
			"isTrip":         "auto",
			"idempotencyKey": "public-ingest-1",
		}),
		http.StatusCreated,
	)
	if !recTx.IsTrip || recTx.Trip == nil || recTx.Trip.TotalCNY != "88.80" {
		t.Fatalf("unexpected transaction ingest on ingest listener: %+v", recTx)
	}

	// Revoking the token immediately blocks the dedicated ingest listener.
	_ = decodeResponse[domain.APIToken](
		t,
		h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/tokens/%d/revoke", tokResp.Item.ID), testAdminToken, nil),
		http.StatusOK,
	)
	if rec := h.doIngestJSON(http.MethodPost, "/api/v1/ingest/trip", tokResp.Token, map[string]any{
		"action": "status",
	}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revoking token on dedicated ingest listener, got %d", rec.Code)
	}
}

func TestOperationLogsAndShortcutKeyRemarkPersistence(t *testing.T) {
	h := newTestHarness(t)

	expCats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK).Items
	accounts := decodeResponse[struct {
		Items []domain.Account `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/accounts", testAdminToken, nil), http.StatusOK).Items
	foodID := expCats[0].ID
	wechatID := accounts[0].ID

	// 1. Create a shortcut API key with remark "主力 iPhone"
	iphoneTok := decodeResponse[domain.CreatedAPIToken](
		t,
		h.doJSON(http.MethodPost, "/api/v1/tokens", testAdminToken, map[string]any{"name": "主力 iPhone"}),
		http.StatusCreated,
	)

	// Write-only shortcut token cannot read operation logs.
	if rec := h.doJSON(http.MethodGet, "/api/v1/operation-logs", iphoneTok.Token, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for shortcut token reading operation logs, got %d", rec.Code)
	}
	if rec := h.doIngestJSON(http.MethodGet, "/api/v1/operation-logs", iphoneTok.Token, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for operation logs on dedicated ingest listener, got %d", rec.Code)
	}

	// 2. Web transaction create -> update -> delete
	webTx := decodeResponse[domain.Transaction](
		t,
		h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt": "2026-12-29 12:00:00",
			"direction":  "expense",
			"categoryId": foodID,
			"amountCny":  "38.00",
			"accountId":  wechatID,
			"note":       "网页记账午饭",
		}),
		http.StatusCreated,
	)
	_ = decodeResponse[domain.Transaction](
		t,
		h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/transactions/%d", webTx.ID), testAdminToken, map[string]any{
			"occurredAt": "2026-12-29 12:00:00",
			"direction":  "expense",
			"categoryId": foodID,
			"amountCny":  "42.00",
			"accountId":  wechatID,
			"note":       "网页记账午饭加蛋",
		}),
		http.StatusOK,
	)
	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/transactions/%d", webTx.ID), testAdminToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete web tx failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Shortcut ingest transaction (main ledger) + idempotent retry (must NOT duplicate log)
	scTxReq := map[string]any{
		"category":       "餐饮",
		"amount":         "55.5",
		"account":        "微信",
		"note":           "快捷指令咖啡",
		"idempotencyKey": "audit-sc-1",
	}
	_ = decodeResponse[app.IngestTransactionResult](
		t,
		h.doIngestJSON(http.MethodPost, "/api/v1/ingest/transaction", iphoneTok.Token, scTxReq),
		http.StatusCreated,
	)
	_ = decodeResponse[app.IngestTransactionResult](
		t,
		h.doIngestJSON(http.MethodPost, "/api/v1/ingest/transaction", iphoneTok.Token, scTxReq),
		http.StatusOK,
	)

	// 4. Shortcut trip lifecycle: start (logged) -> status (NOT logged) -> trip expense (logged) -> settle (logged)
	_ = decodeResponse[app.IngestTripResult](
		t,
		h.doIngestJSON(http.MethodPost, "/api/v1/ingest/trip", iphoneTok.Token, map[string]any{
			"action": "start",
			"name":   "札幌雪祭",
		}),
		http.StatusCreated,
	)
	_ = decodeResponse[app.IngestTripResult](
		t,
		h.doIngestJSON(http.MethodPost, "/api/v1/ingest/trip", iphoneTok.Token, map[string]any{
			"action": "status",
		}),
		http.StatusOK,
	)
	_ = decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", iphoneTok.Token, map[string]any{
			"category": "餐饮",
			"amount":   "160",
			"account":  "微信",
			"note":     "汤咖喱",
			"isTrip":   "auto",
		}),
		http.StatusCreated,
	)
	_ = decodeResponse[app.IngestTripResult](
		t,
		h.doIngestJSON(http.MethodPost, "/api/v1/ingest/trip", iphoneTok.Token, map[string]any{
			"action": "settle",
		}),
		http.StatusOK,
	)

	// 5. Shortcut ingest using ADMIN_TOKEN (source=shortcut, empty apiTokenName)
	_ = decodeResponse[app.IngestTransactionResult](
		t,
		h.doJSON(http.MethodPost, "/api/v1/ingest/transaction", testAdminToken, map[string]any{
			"category": "交通",
			"amount":   "6",
			"account":  "微信",
			"note":     "管理员测试快捷记账",
		}),
		http.StatusCreated,
	)

	// 6. Directly delete the active shortcut key -> logs must retain its remark!
	if rec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/tokens/%d", iphoneTok.Item.ID), testAdminToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("direct delete api token failed: %d %s", rec.Code, rec.Body.String())
	}

	// Verify shortcut logs filtered by source=shortcut & keyword matching deleted key's remark
	shortcutByKey := decodeResponse[domain.OperationLogListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/operation-logs?source=shortcut&q=主力+iPhone", testAdminToken, nil),
		http.StatusOK,
	)
	// Expected exactly 4 logs for "主力 iPhone":
	// 1. transaction.create (咖啡, retry NOT duplicated)
	// 2. trip.create (札幌雪祭)
	// 3. trip_expense.create (汤咖喱)
	// 4. trip.settle (札幌雪祭)
	// (status is read-only and not logged)
	if shortcutByKey.Total != 4 || len(shortcutByKey.Items) != 4 {
		t.Fatalf("expected 4 shortcut logs for deleted key remark '主力 iPhone', got total=%d items=%+v", shortcutByKey.Total, shortcutByKey.Items)
	}
	wantActions := []string{"trip.settle", "trip_expense.create", "trip.create", "transaction.create"}
	for idx, wantAction := range wantActions {
		item := shortcutByKey.Items[idx]
		if item.Action != wantAction {
			t.Fatalf("log[%d]: expected action %q, got %q (summary=%q)", idx, wantAction, item.Action, item.Summary)
		}
		if item.Source != domain.OperationSourceShortcut {
			t.Fatalf("log[%d]: expected source shortcut, got %q", idx, item.Source)
		}
		if item.APITokenName != "主力 iPhone" {
			t.Fatalf("log[%d]: expected preserved key remark '主力 iPhone', got %q", idx, item.APITokenName)
		}
		if item.APITokenPrefix != iphoneTok.Item.TokenPrefix {
			t.Fatalf("log[%d]: expected preserved key prefix %q, got %q", idx, iphoneTok.Item.TokenPrefix, item.APITokenPrefix)
		}
	}

	// Verify all shortcut logs include the ADMIN_TOKEN ingest entry (empty apiTokenName)
	allShortcut := decodeResponse[domain.OperationLogListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/operation-logs?source=shortcut", testAdminToken, nil),
		http.StatusOK,
	)
	if allShortcut.Total != 5 {
		t.Fatalf("expected 5 total shortcut logs (4 key + 1 admin), got %d", allShortcut.Total)
	}
	if allShortcut.Items[0].APITokenName != "" || allShortcut.Items[0].APITokenID != nil {
		t.Fatalf("expected admin shortcut log to have empty token name and nil token id, got %+v", allShortcut.Items[0])
	}

	// Verify token lifecycle logs exist (token.delete & token.create)
	tokenLogs := decodeResponse[domain.OperationLogListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/operation-logs?resourceType=api_token", testAdminToken, nil),
		http.StatusOK,
	)
	if tokenLogs.Total != 2 || tokenLogs.Items[0].Action != "token.delete" || tokenLogs.Items[1].Action != "token.create" {
		t.Fatalf("unexpected api_token logs: %+v", tokenLogs)
	}
	if !strings.Contains(tokenLogs.Items[0].Summary, "主力 iPhone") {
		t.Fatalf("expected token.delete summary to include key remark, got %q", tokenLogs.Items[0].Summary)
	}

	// Verify web transaction logs exist (delete, update, create)
	webTxLogs := decodeResponse[domain.OperationLogListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/operation-logs?source=web&resourceType=transaction", testAdminToken, nil),
		http.StatusOK,
	)
	if webTxLogs.Total != 3 ||
		webTxLogs.Items[0].Action != "transaction.delete" ||
		webTxLogs.Items[1].Action != "transaction.update" ||
		webTxLogs.Items[2].Action != "transaction.create" {
		t.Fatalf("unexpected web transaction logs: %+v", webTxLogs)
	}

	// Verify pagination and invalid filter rejection
	paged := decodeResponse[domain.OperationLogListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/operation-logs?page=1&pageSize=2", testAdminToken, nil),
		http.StatusOK,
	)
	if len(paged.Items) != 2 || paged.Total != 10 {
		t.Fatalf("expected 10 total logs with pageSize=2, got len=%d total=%d", len(paged.Items), paged.Total)
	}
	if rec := h.doJSON(http.MethodGet, "/api/v1/operation-logs?source=invalid", testAdminToken, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid source filter, got %d", rec.Code)
	}
}

func TestSearchEscapesLikeWildcards(t *testing.T) {
	h := newTestHarness(t)

	cats := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK)
	accs := decodeResponse[struct {
		Items []domain.Account `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/accounts", testAdminToken, nil), http.StatusOK)
	catID := cats.Items[0].ID
	accID := accs.Items[0].ID

	for _, note := range []string{"返现 100% 活动", "消费 1000 元", "A_B 测试", "AXB 测试"} {
		decodeResponse[domain.Transaction](t, h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt": "2026-10-05 12:00:00",
			"direction":  "expense",
			"categoryId": catID,
			"amountCny":  "10.00",
			"accountId":  accID,
			"note":       note,
		}), http.StatusCreated)
	}

	pct := decodeResponse[domain.TransactionListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/transactions?q=100%25", testAdminToken, nil),
		http.StatusOK,
	)
	if pct.Total != 1 || pct.Items[0].Note != "返现 100% 活动" {
		t.Fatalf("expected literal %% search to match 1 row, got %+v", pct)
	}

	underscore := decodeResponse[domain.TransactionListResult](
		t,
		h.doJSON(http.MethodGet, "/api/v1/transactions?q=A_B", testAdminToken, nil),
		http.StatusOK,
	)
	if underscore.Total != 1 || underscore.Items[0].Note != "A_B 测试" {
		t.Fatalf("expected literal _ search to match 1 row, got %+v", underscore)
	}

	// CSV export must enforce the same month validation as list
	if rec := h.doJSON(http.MethodGet, "/api/v1/export/csv?month=13", testAdminToken, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid CSV export month=13, got %d", rec.Code)
	}
}

func TestSettingsShowsOnlyRecordedLocalYearsAndCurrentYear(t *testing.T) {
	h := newTestHarness(t)
	for _, instant := range []string{
		"2019-12-31T15:59:59Z", "2019-12-31T16:00:00Z", "2022-12-31T16:00:00Z",
	} {
		w := h.doJSON(http.MethodPost, ingestPath, testAdminToken, map[string]any{
			"category": "餐饮", "account": "微信", "amount": "3.00", "occurredAt": instant,
		})
		if w.Code != http.StatusCreated {
			t.Fatal(w.Body)
		}
	}
	settings := decodeResponse[domain.LedgerOverview](t, h.doJSON(
		http.MethodGet, "/api/v1/settings", testAdminToken, nil), http.StatusOK)
	if !slices.Equal(settings.AvailableYears, []int{2026, 2023, 2020, 2019}) {
		t.Fatalf("unexpected local years: %v", settings.AvailableYears)
	}
}
