package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kakeibo/backend/internal/domain"
)

func TestDecodeSingleJSONBodyWithinLimit(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		optional   bool
		status     int
	}{
		{"empty", "", false, http.StatusBadRequest},
		{"optional", "  \n", true, http.StatusOK},
		{"exact limit", `{"id":1}`, false, http.StatusOK},
		{"whitespace", " {}\t\n", false, http.StatusOK},
		{"next object", "{}{}", false, http.StatusBadRequest},
		{"next null", "{} null", true, http.StatusBadRequest},
		{"garbage", "{}x", false, http.StatusBadRequest},
		{"partial", "{} {", true, http.StatusBadRequest},
		{"over limit", `{"id":12}`, false, http.StatusRequestEntityTooLarge},
		{"trailing whitespace over limit", "{}       ", true, http.StatusRequestEntityTooLarge},
		{"optional whitespace over limit", "         ", true, http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			w := httptest.NewRecorder()
			var body map[string]int
			ok := decodeJSONBodyWithLimit(w, r, &body, 8, tc.optional)
			if ok != (tc.status == http.StatusOK) || w.Code != tc.status {
				t.Errorf("decoded=%v, status=%d, want %d", ok, w.Code, tc.status)
			}
		})
	}
}

func TestMalformedBodyDoesNotWriteToLedger(t *testing.T) {
	h := newTestHarness(t)
	req := httptest.NewRequest(http.MethodPost, ingestPath, strings.NewReader(
		`{"category":"餐饮","account":"微信","amount":"1.00"} {}`))
	req.Header.Set("Authorization", "Bearer "+testAdminToken)
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected malformed body to be rejected, got %d", w.Code)
	}
	list := decodeResponse[domain.TransactionListResult](t, h.doJSON(http.MethodGet,
		"/api/v1/transactions", testAdminToken, nil), http.StatusOK)
	if list.Total != 0 {
		t.Errorf("malformed request created %d records", list.Total)
	}
}

func TestFilterBoundsForTransactionsAndExport(t *testing.T) {
	h := newTestHarness(t)
	for _, day := range []string{"2025-12-31", "2026-01-01", "2026-01-02", "2027-01-01"} {
		rec := h.doJSON(http.MethodPost, ingestPath, testAdminToken, map[string]any{
			"category": "餐饮", "account": "微信", "amount": "1.00", "occurredAt": day + " 23:59:59",
		})
		if rec.Code != http.StatusCreated {
			t.Fatal(rec.Body)
		}
	}
	for _, path := range []string{"/api/v1/transactions", "/api/v1/export/csv"} {
		for _, filter := range []string{
			"year=-1", "year=2101", "month=-1", "categoryId=-5", "accountId=-5",
			"sourceType=unknown", "startDate=2026-01-02&endDate=2026-01-01",
		} {
			if w := h.doJSON(http.MethodGet, path+"?"+filter, testAdminToken, nil); w.Code != http.StatusBadRequest {
				t.Errorf("%s?%s got %d", path, filter, w.Code)
			}
		}
	}
	for query, count := range map[string]int{
		"year=2026&startDate=2026-01-02":          1,
		"year=2026&endDate=2026-01-01":            1,
		"startDate=2026-01-01&endDate=2026-01-01": 1,
		"month=1&sourceType=normal":               2,
	} {
		list := decodeResponse[domain.TransactionListResult](t, h.doJSON(http.MethodGet,
			"/api/v1/transactions?"+query, testAdminToken, nil), http.StatusOK)
		csv := h.doJSON(http.MethodGet, "/api/v1/export/csv?"+query, testAdminToken, nil)
		if list.Total != count || csv.Code != http.StatusOK || strings.Count(csv.Body.String(), "\n") != count+1 {
			t.Errorf("filter %s, want %d records, got %d, CSV %s", query, count, list.Total, csv.Body)
		}
	}
	for _, path := range []string{
		"/api/v1/analytics/monthly?month=-1", "/api/v1/analytics/yearly?year=-1",
		"/api/v1/operation-logs?startDate=2026-01-02&endDate=2026-01-01",
	} {
		if w := h.doJSON(http.MethodGet, path, testAdminToken, nil); w.Code != http.StatusBadRequest {
			t.Errorf("%s got %d", path, w.Code)
		}
	}
}

func TestResourceWriteValidation(t *testing.T) {
	h := newTestHarness(t)
	for _, tc := range []struct {
		method, path string
		status       int
		message      string
	}{
		{http.MethodGet, "accounts/1", http.StatusMethodNotAllowed, "method not allowed"},
		{http.MethodPost, "categories/1", http.StatusMethodNotAllowed, "method not allowed"},
		{http.MethodDelete, "accounts", http.StatusMethodNotAllowed, "method not allowed"},
		{http.MethodGet, "offramp/batches", http.StatusMethodNotAllowed, "method not allowed"},
		{http.MethodPut, "accounts/0", http.StatusBadRequest, "invalid account id"},
		{http.MethodGet, "categories/abc", http.StatusBadRequest, "invalid category id"},
		{http.MethodPut, "offramp/cost-periods/-1", http.StatusBadRequest, "invalid cost period id"},
		{http.MethodPost, "categories", http.StatusBadRequest, "invalid json body"},
		{http.MethodPut, "offramp/batches/1", http.StatusBadRequest, "invalid json body"},
		{http.MethodDelete, "accounts/999999", http.StatusNotFound, "not found"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := h.doJSON(tc.method, "/api/v1/"+tc.path, testAdminToken, nil)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.message) {
				t.Fatalf("got %d %s, want %d containing %q", rec.Code, rec.Body, tc.status, tc.message)
			}
		})
	}
}
