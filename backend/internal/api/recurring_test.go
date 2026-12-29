package api

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kakeibo/backend/internal/domain"
)

const rulesPath = "/api/v1/recurring-rules"

func (h *testHarness) rulePayload(direction string) map[string]any {
	h.t.Helper()
	cats, err := h.service.ListCategories(h.t.Context(), direction, false)
	if err != nil {
		h.t.Fatal(err)
	}
	accounts, err := h.service.ListAccounts(h.t.Context(), false)
	if err != nil {
		h.t.Fatal(err)
	}
	return map[string]any{
		"dayOfMonth": 31, "timeOfDay": "08:15", "direction": direction,
		"categoryId": cats[0].ID, "accountId": accounts[0].ID,
		"amountCny": "78.65", "note": " 月费 ",
	}
}

func (h *testHarness) setNow(value string) {
	h.t.Helper()
	at, err := time.ParseInLocation(time.DateTime, value, h.service.Location())
	if err != nil {
		h.t.Fatal(err)
	}
	h.service.SetClock(func() time.Time { return at })
}

func (h *testHarness) checkDue(want int) {
	h.t.Helper()
	got, err := h.service.ProcessDueRecurring(h.t.Context())
	if err != nil || got != want {
		h.t.Fatalf("at %s got %d recurring postings, want %d: %v", h.service.Now(), got, want, err)
	}
}

func (h *testHarness) rules() []domain.RecurringRule {
	h.t.Helper()
	return decodeResponse[struct {
		Items []domain.RecurringRule `json:"items"`
	}](
		h.t, h.doJSON(http.MethodGet, rulesPath, testAdminToken, nil), http.StatusOK).Items
}

func TestRecurringCatchUpAndConcurrency(t *testing.T) {
	h := newTestHarness(t)
	expense := h.rulePayload("expense")
	expense["foreignAmount"], expense["foreignCurrency"] = "12.3456", "usd"
	r := decodeResponse[domain.RecurringRule](t, h.doJSON(http.MethodPost, rulesPath, testAdminToken, expense), http.StatusCreated)
	if !r.IsActive || r.NextRunAt == nil || r.NextRunAt.Format(time.RFC3339) != "2026-12-31T08:15:00+08:00" || r.Note != "月费" {
		t.Fatalf("unexpected first occurrence: %+v", r)
	}
	income := h.rulePayload("income")
	income["amountCny"], income["note"] = "6000", "工资"
	decodeResponse[domain.RecurringRule](t, h.doJSON(http.MethodPost, rulesPath, testAdminToken, income), http.StatusCreated)
	h.setNow("2026-12-31 08:14:59")
	h.checkDue(0)

	// Four months missed while offline, two rules due at the same minute.
	h.setNow("2027-03-31 08:15:00")
	var posted atomic.Int64
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			n, err := h.service.ProcessDueRecurring(t.Context())
			if err != nil {
				t.Errorf("concurrent scheduler: %v", err)
			}
			posted.Add(int64(n))
		})
	}
	wg.Wait()
	if posted.Load() != 8 {
		t.Fatalf("got %d postings, want exactly 8", posted.Load())
	}
	h.checkDue(0)
	items := h.rules()
	if len(items) != 2 {
		t.Fatalf("rules: %+v", items)
	}
	for _, item := range items {
		if item.LastRunMonth != "2027-03" || item.NextRunAt == nil || item.NextRunAt.Format(time.DateTime) != "2027-04-30 08:15:00" {
			t.Fatalf("unexpected cursor: %+v", item)
		}
	}
	list := decodeResponse[domain.TransactionListResult](t, h.doJSON(http.MethodGet,
		"/api/v1/transactions?year=2027&month=2&sourceType=recurring&direction=expense", testAdminToken, nil), http.StatusOK)
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("transactions: %+v", list)
	}
	tx := list.Items[0]
	if tx.SourceType != domain.SourceRecurring || tx.RecurringRuleID == nil || *tx.RecurringRuleID != r.ID ||
		tx.RecurringMonth != "2027-02" || tx.OccurredAt.In(h.service.Location()).Format(time.DateTime) != "2027-02-28 08:15:00" ||
		tx.AmountCNY != "78.65" || tx.Note != "月费" || tx.ForeignAmount == nil || *tx.ForeignAmount != "12.3456" ||
		tx.ForeignCurrency == nil || *tx.ForeignCurrency != "USD" {
		t.Fatalf("wrong posted details: %+v", tx)
	}
	stats := decodeResponse[domain.MonthlyAnalytics](t, h.doJSON(http.MethodGet, "/api/v1/analytics/monthly?year=2027&month=2", testAdminToken, nil), http.StatusOK)
	if stats.IncomeCNY != "6000.00" || stats.ExpenseCNY != "78.65" || stats.TransactionCount != 2 {
		t.Fatalf("totals: %+v", stats)
	}

	logs := decodeResponse[domain.OperationLogListResult](t, h.doJSON(http.MethodGet, "/api/v1/operation-logs?source=recurring&resourceType=transaction", testAdminToken, nil), http.StatusOK)
	if logs.Total != 8 || !strings.Contains(string(logs.Items[0].Detail), "recurringRuleId") {
		t.Fatalf("missing or duplicate audit log: %+v", logs)
	}
	backup := decodeResponse[domain.FullBackupExport](t, h.doJSON(http.MethodGet, "/api/v1/export/json", testAdminToken, nil), http.StatusOK)
	if len(backup.RecurringRules) != 2 || len(backup.Transactions) != 8 {
		t.Fatalf("incomplete backup: %+v", backup)
	}
	csv := h.doJSON(http.MethodGet, "/api/v1/export/csv?sourceType=recurring", testAdminToken, nil)
	if csv.Code != http.StatusOK || strings.Count(csv.Body.String(), "自动记账") != 8 {
		t.Fatalf("CSV: %s", csv.Body.String())
	}
}

func TestRecurringRuleLifecycle(t *testing.T) {
	h := newTestHarness(t)
	payload := h.rulePayload("expense")
	payload["dayOfMonth"], payload["timeOfDay"] = 29, "14:30"
	h.setNow("2026-12-29 14:30:40")
	r := decodeResponse[domain.RecurringRule](t, h.doJSON(http.MethodPost, rulesPath, testAdminToken, payload), http.StatusCreated)
	path := fmt.Sprintf("%s/%d", rulesPath, r.ID)
	save := func() domain.RecurringRule {
		t.Helper()
		return decodeResponse[domain.RecurringRule](t, h.doJSON(http.MethodPut, path, testAdminToken, payload), http.StatusOK)
	}
	h.checkDue(1)
	// Deleting this month's posting and moving the schedule later must not
	// recreate it. Subsequent months should use the new content.
	list := decodeResponse[domain.TransactionListResult](t, h.doJSON(http.MethodGet, "/api/v1/transactions", testAdminToken, nil), http.StatusOK)
	txPath := fmt.Sprintf("/api/v1/transactions/%d", list.Items[0].ID)
	decodeResponse[map[string]bool](t, h.doJSON(http.MethodDelete, txPath, testAdminToken, nil), http.StatusOK)
	payload["dayOfMonth"], payload["amountCny"] = 30, "90.01"
	r = save()
	if r.NextRunAt == nil || r.NextRunAt.Format(time.DateOnly) != "2027-01-30" {
		t.Fatalf("month repeated: %+v", r)
	}
	h.setNow("2026-12-31 00:00:00")
	h.checkDue(0)
	payload["isActive"] = false
	if r = save(); r.IsActive || r.NextRunAt != nil {
		t.Fatalf("not paused: %+v", r)
	}
	h.setNow("2027-03-31 00:00:00")
	h.checkDue(0)
	payload["isActive"] = true
	if r = save(); r.NextRunAt == nil || r.NextRunAt.Format(time.DateOnly) != "2027-04-30" {
		t.Fatalf("backfill on resume: %+v", r)
	}
	h.setNow("2027-04-30 14:30:00")
	h.checkDue(1)
	decodeResponse[map[string]bool](t, h.doJSON(http.MethodDelete, path, testAdminToken, nil), http.StatusOK)
	h.setNow("2027-06-30 14:30:00")
	h.checkDue(0)
	if len(h.rules()) != 0 {
		t.Fatal("deleted rule still present")
	}
	list = decodeResponse[domain.TransactionListResult](t, h.doJSON(http.MethodGet, "/api/v1/transactions", testAdminToken, nil), http.StatusOK)
	if list.Total != 1 || list.Items[0].RecurringRuleID != nil || list.Items[0].AmountCNY != "90.01" || list.Items[0].SourceType != domain.SourceRecurring {
		t.Fatalf("history after deleting rule: %+v", list)
	}
	txPath = fmt.Sprintf("/api/v1/transactions/%d", list.Items[0].ID)
	payload["occurredAt"], payload["amountCny"] = "2027-04-28 09:00:00", "123.45"
	edited := decodeResponse[domain.Transaction](t, h.doJSON(http.MethodPut, txPath, testAdminToken, payload), http.StatusOK)
	if edited.AmountCNY != "123.45" || edited.RecurringMonth != "2027-04" {
		t.Fatalf("edit individual entry: %+v", edited)
	}
	logs := decodeResponse[domain.OperationLogListResult](t, h.doJSON(http.MethodGet, "/api/v1/operation-logs?resourceType=recurring_rule", testAdminToken, nil), http.StatusOK)
	if logs.Total != 5 {
		t.Fatalf("rule audit count: %d", logs.Total)
	}
}

func TestRecurringRuleValidationAuthAndReferences(t *testing.T) {
	h := newTestHarness(t)
	payload := h.rulePayload("expense")
	token := decodeResponse[domain.CreatedAPIToken](t, h.doJSON(http.MethodPost, "/api/v1/tokens", testAdminToken, map[string]any{"name": "shortcut"}), http.StatusCreated)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
		path := rulesPath
		if method == http.MethodPut || method == http.MethodDelete {
			path += "/1"
		}
		if res := h.doJSON(method, path, token.Token, payload); res.Code != http.StatusUnauthorized {
			t.Fatalf("%s: %d", method, res.Code)
		}
		if res := h.doIngestJSON(method, path, token.Token, payload); res.Code != http.StatusNotFound {
			t.Fatalf("ingest %s: %d", method, res.Code)
		}
	}
	for field, invalid := range map[string]any{"dayOfMonth": 32, "timeOfDay": "00:60", "direction": "income",
		"amountCny": "0.001", "categoryId": 99999, "accountId": -2, "foreignAmount": "1.00"} {
		bad := maps.Clone(payload)
		bad[field] = invalid
		if res := h.doJSON(http.MethodPost, rulesPath, testAdminToken, bad); res.Code != http.StatusBadRequest {
			t.Errorf("invalid %s: got %d %s", field, res.Code, res.Body.String())
		}
	}
	if len(h.rules()) != 0 {
		t.Fatal("unexpected rule")
	}
	r := decodeResponse[domain.RecurringRule](t, h.doJSON(http.MethodPost, rulesPath, testAdminToken, payload), http.StatusCreated)
	for _, ref := range []string{fmt.Sprintf("accounts/%d", r.AccountID), fmt.Sprintf("categories/%d", r.CategoryID)} {
		path := "/api/v1/" + ref
		if rec := h.doJSON(http.MethodDelete, path, testAdminToken, nil); rec.Code != http.StatusConflict {
			t.Fatalf("referenced %s: %d", ref, rec.Code)
		}
		result := decodeResponse[struct {
			Paused int `json:"pausedRecurringRules"`
		}](t,
			h.doJSON(http.MethodPut, path, testAdminToken, map[string]any{"isActive": false}), http.StatusOK)
		if result.Paused != 1 || h.rules()[0].IsActive {
			t.Fatalf("disabling %s should pause rule", ref)
		}
		if res := h.doJSON(http.MethodPost, rulesPath, testAdminToken, payload); res.Code != http.StatusBadRequest {
			t.Fatalf("inactive %s accepted: %d", ref, res.Code)
		}
		decodeResponse[map[string]any](t, h.doJSON(http.MethodPut, path, testAdminToken, map[string]any{"isActive": true}), http.StatusOK)
		if h.rules()[0].IsActive {
			t.Fatalf("unexpected auto resume: %s", ref)
		}
		decodeResponse[domain.RecurringRule](t, h.doJSON(http.MethodPut, fmt.Sprintf("%s/%d", rulesPath, r.ID), testAdminToken, payload), http.StatusOK)
	}
}
