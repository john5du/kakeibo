package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kakeibo/backend/internal/app"
	"kakeibo/backend/internal/domain"
)

const ingestPath = "/api/v1/ingest/transaction"

func TestIngestKeyIsolationAndConflicts(t *testing.T) {
	h := newTestHarness(t)
	token := func(name string) string {
		rec := h.doJSON(http.MethodPost, "/api/v1/tokens", testAdminToken, map[string]string{"name": name})
		return decodeResponse[domain.CreatedAPIToken](t, rec, http.StatusCreated).Token
	}
	a, b := token("A"), token("B")
	req := map[string]any{
		"category": "餐饮", "account": "微信", "amount": "100.00", "note": "A的备注",
		"idempotencyKey": "shared", "occurredAt": "2026-01-01 00:30:00",
	}
	post := func(token string) *httptest.ResponseRecorder {
		return h.doJSON(http.MethodPost, ingestPath, token, req)
	}
	first := decodeResponse[app.IngestTransactionResult](t, post(a), http.StatusCreated)
	if first.Transaction == nil || first.Transaction.IdempotencyKey == nil || *first.Transaction.IdempotencyKey != "shared" {
		t.Fatalf("missing original key: %+v", first)
	}

	// Different JSON types, time representations and default direction are equivalent.
	req["amount"], req["direction"], req["occurredAt"] = 100, "支出", "2025-12-31T16:30:00Z"
	retry := decodeResponse[app.IngestTransactionResult](t, post(a), http.StatusOK)
	if !retry.Duplicate || retry.Transaction.ID != first.Transaction.ID {
		t.Fatalf("normalized request did not replay the original: %+v", retry)
	}

	for name, value := range map[string]any{"note": "其他", "amount": 25, "isTrip": true, "category": "交通", "account": "支付宝"} {
		previous := req[name]
		req[name] = value
		if rec := post(a); rec.Code != http.StatusConflict || strings.Contains(rec.Body.String(), "A的备注") {
			t.Fatalf("changed %s should conflict without returning A's record: %d %s", name, rec.Code, rec.Body)
		}
		req[name] = previous
	}

	req["amount"], req["note"] = "25.00", "B的备注"
	second := decodeResponse[app.IngestTransactionResult](t, post(b), http.StatusCreated)
	if second.Transaction == nil || second.Transaction.ID == first.Transaction.ID || second.Transaction.Note != "B的备注" || second.Transaction.AmountCNY != "25.00" {
		t.Fatalf("B did not get an independent record: %+v", second)
	}
	admin := decodeResponse[app.IngestTransactionResult](t, post(testAdminToken), http.StatusCreated)
	if admin.Transaction.ID == second.Transaction.ID {
		t.Fatal("admin and shortcut token shared the same key space")
	}

	// A delayed retry must not recreate a deliberately deleted record.
	path := fmt.Sprintf("/api/v1/transactions/%d", second.Transaction.ID)
	if rec := h.doJSON(http.MethodDelete, path, testAdminToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete: %s", rec.Body)
	}
	if rec := post(b); rec.Code != http.StatusConflict {
		t.Fatalf("expected conflict after deletion, got %d %s", rec.Code, rec.Body)
	}
}

func TestIngestTripRetryAfterSettlement(t *testing.T) {
	h := newTestHarness(t)
	req := map[string]any{
		"category": "餐饮", "account": "微信", "amount": "1,234.56", "isTrip": true, "idempotencyKey": "trip",
	}
	post := func() *httptest.ResponseRecorder {
		return h.doJSON(http.MethodPost, ingestPath, testAdminToken, req)
	}
	if rec := post(); rec.Code != http.StatusBadRequest {
		t.Fatalf("write without active trip should fail: %d %s", rec.Code, rec.Body)
	}
	trip := decodeResponse[domain.TripSummary](t, h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken,
		map[string]string{"name": "测试行程"}), http.StatusCreated)
	first := decodeResponse[app.IngestTransactionResult](t, post(), http.StatusCreated)
	if first.Expense == nil || first.Expense.AmountCNY != "1234.56" || first.Expense.TripID != trip.ID {
		t.Fatalf("failed claim should roll back: %+v", first)
	}
	decodeResponse[domain.TripDetail](t, h.doJSON(http.MethodPost,
		fmt.Sprintf("/api/v1/trips/%d/settle", trip.ID), testAdminToken, nil), http.StatusOK)
	h.service.SetClock(func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) })
	req["amount"] = "1234.56"
	retry := decodeResponse[app.IngestTransactionResult](t, post(), http.StatusOK)
	if !retry.Duplicate || retry.Expense.ID != first.Expense.ID || retry.Trip.Status != domain.TripStatusSettled {
		t.Fatalf("expected original expense even after settlement: %+v", retry)
	}
	req["isTrip"] = false
	if rec := post(); rec.Code != http.StatusConflict {
		t.Fatalf("switch to main ledger should conflict: %d %s", rec.Code, rec.Body)
	}
}

func TestIngestRejectsAmbiguousAmountsAndUnscopedKeys(t *testing.T) {
	h := newTestHarness(t)
	req := map[string]any{"category": "餐饮", "account": "微信", "amount": "12,50", "idempotencyKey": "legacy"}
	post := func() *httptest.ResponseRecorder {
		return h.doJSON(http.MethodPost, ingestPath, testAdminToken, req)
	}
	if rec := post(); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid amount accepted: %d %s", rec.Code, rec.Body)
	}
	req["amount"], req["foreignAmount"], req["foreignCurrency"] = 12, "1,,2", "USD"
	if rec := post(); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid foreign amount accepted: %d %s", rec.Code, rec.Body)
	}
	delete(req, "foreignAmount")
	delete(req, "foreignCurrency")
	// Imports and pre-v4 ingests both store their key directly on the ledger row.
	decodeResponse[domain.ImportBundleResult](t, h.doJSON(http.MethodPost, "/api/v1/import/bundle", testAdminToken,
		map[string]any{"transactions": []map[string]any{{
			"category": "餐饮", "account": "微信", "amountCny": "12", "occurredAt": "2026-12-01",
			"idempotencyKey": "legacy", "note": "历史备注",
		}}}), http.StatusOK)
	if rec := post(); rec.Code != http.StatusConflict || strings.Contains(rec.Body.String(), "历史备注") {
		t.Fatalf("unscoped key must not replay: %d %s", rec.Code, rec.Body)
	}
}

func TestConcurrentIngestRetries(t *testing.T) {
	h := newTestHarness(t)
	const workers = 12
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, workers)
	for i := 0; i < workers; i++ {
		go func() {
			<-start
			results <- h.doJSON(http.MethodPost, ingestPath, testAdminToken, map[string]any{
				"category": "餐饮", "account": "微信", "amount": 100, "idempotencyKey": "race",
			})
		}()
	}
	close(start)
	created := 0
	var id int64
	for i := 0; i < workers; i++ {
		rec := <-results
		if rec.Code == http.StatusCreated {
			created++
		} else if rec.Code != http.StatusOK {
			t.Errorf("concurrent retry: %d %s", rec.Code, rec.Body)
			continue
		}
		res := decodeResponse[app.IngestTransactionResult](t, rec, rec.Code)
		if res.Duplicate != (rec.Code == http.StatusOK) || (id != 0 && id != res.Transaction.ID) {
			t.Errorf("inconsistent receipt: %+v", res)
		}
		id = res.Transaction.ID
	}
	list := decodeResponse[domain.TransactionListResult](t, h.doJSON(http.MethodGet,
		"/api/v1/transactions?year=2026", testAdminToken, nil), http.StatusOK)
	if created != 1 || list.Total != 1 {
		t.Fatalf("expected one write, got %d created and %d rows", created, list.Total)
	}
}

func TestIngestOptionsDynamicAccountsAndCategories(t *testing.T) {
	h := newTestHarness(t)

	// Create a shortcut token and custom active/inactive accounts and categories.
	tok := decodeResponse[domain.CreatedAPIToken](t,
		h.doJSON(http.MethodPost, "/api/v1/tokens", testAdminToken, map[string]string{"name": "iPhone"}),
		http.StatusCreated,
	).Token

	fxAcc := decodeResponse[domain.Account](t,
		h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name": "外币卡", "defaultCurrency": "USD", "sortOrder": 40,
		}),
		http.StatusCreated,
	)
	hkAcc := decodeResponse[domain.Account](t,
		h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name": "港币账户", "defaultCurrency": "hkd", "sortOrder": 50,
		}),
		http.StatusCreated,
	)
	inactiveAcc := decodeResponse[domain.Account](t,
		h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name": "已停用账户", "defaultCurrency": "JPY", "sortOrder": 60,
		}),
		http.StatusCreated,
	)
	decodeResponse[domain.Account](t,
		h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/accounts/%d", inactiveAcc.ID), testAdminToken, map[string]any{
			"name": "已停用账户", "defaultCurrency": "JPY", "sortOrder": 60, "isActive": false,
		}),
		http.StatusOK,
	)
	customCat := decodeResponse[domain.Category](t,
		h.doJSON(http.MethodPost, "/api/v1/categories", testAdminToken, map[string]any{
			"direction": "expense", "name": "宠物", "emoji": "🐱", "color": "#556B2F", "sortOrder": 95,
		}),
		http.StatusCreated,
	)
	inactiveCat := decodeResponse[domain.Category](t,
		h.doJSON(http.MethodPost, "/api/v1/categories", testAdminToken, map[string]any{
			"direction": "income", "name": "停用收入", "emoji": "🚫", "color": "#888888", "sortOrder": 99,
		}),
		http.StatusCreated,
	)
	decodeResponse[domain.Category](t,
		h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/categories/%d", inactiveCat.ID), testAdminToken, map[string]any{
			"name": "停用收入", "emoji": "🚫", "color": "#888888", "sortOrder": 99, "isActive": false,
		}),
		http.StatusOK,
	)

	// Accessible via main handler (with shortcut token or admin token) AND dedicated ingest handler (shortcut token only).
	for _, tc := range []struct {
		name    string
		handler http.Handler
		token   string
	}{
		{"main+shortcut", h.handler, tok},
		{"main+admin", h.handler, testAdminToken},
		{"ingest+shortcut", h.ingestHandler, tok},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/ingest/options", nil)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		tc.handler.ServeHTTP(rec, req)
		opts := decodeResponse[app.IngestOptions](t, rec, http.StatusOK)

		if opts.BaseCurrency != "CNY" {
			t.Fatalf("%s: expected baseCurrency CNY, got %q", tc.name, opts.BaseCurrency)
		}
		if !containsString(opts.ExpenseCategories, customCat.Emoji+customCat.Name) {
			t.Fatalf("%s: expected custom expense category in %v", tc.name, opts.ExpenseCategories)
		}
		if containsString(opts.IncomeCategories, inactiveCat.Emoji+inactiveCat.Name) {
			t.Fatalf("%s: inactive income category must be excluded: %v", tc.name, opts.IncomeCategories)
		}
		if !containsString(opts.Accounts, fxAcc.Name) || !containsString(opts.Accounts, hkAcc.Name) {
			t.Fatalf("%s: expected custom accounts in %v", tc.name, opts.Accounts)
		}
		if containsString(opts.Accounts, inactiveAcc.Name) {
			t.Fatalf("%s: inactive account must be excluded: %v", tc.name, opts.Accounts)
		}
		if opts.ForeignCurrencies[fxAcc.Name] != "USD" || opts.ForeignCurrencies[hkAcc.Name] != "HKD" {
			t.Fatalf("%s: unexpected foreignCurrencies: %+v", tc.name, opts.ForeignCurrencies)
		}
		if _, hasCNY := opts.ForeignCurrencies["微信"]; hasCNY {
			t.Fatalf("%s: base currency account must not appear in foreignCurrencies: %+v", tc.name, opts.ForeignCurrencies)
		}
		if _, hasInactive := opts.ForeignCurrencies[inactiveAcc.Name]; hasInactive {
			t.Fatalf("%s: inactive foreign account must not appear in foreignCurrencies: %+v", tc.name, opts.ForeignCurrencies)
		}
	}
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
