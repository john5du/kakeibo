package api

import (
	"fmt"
	"net/http"
	"testing"

	"kakeibo/backend/internal/domain"
)

func TestOfframpAPI_CRUDAndLedgerSyncWithTrips(t *testing.T) {
	h := newTestHarness(t)

	// 1. Seeded workspace loads cleanly with defaults
	ws := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
	if ws.Settings.MonthlyFXLossAllowanceCNY != "200.00" {
		t.Fatalf("expected default allowance 200.00, got %s", ws.Settings.MonthlyFXLossAllowanceCNY)
	}
	if len(ws.Channels) < 4 {
		t.Fatalf("expected 4 seeded channels, got %d", len(ws.Channels))
	}

	// 2. Create a foreign account "HSBC HK" in main ledger, and bind channel HSBC to it
	acc := decodeResponse[domain.Account](t, h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
		"name":            "HSBC HK",
		"defaultCurrency": "HKD",
	}), http.StatusCreated)

	var hsbcChannel domain.OfframpChannel
	for _, ch := range ws.Channels {
		if ch.Code == "HSBC" {
			hsbcChannel = ch
			break
		}
	}
	if hsbcChannel.ID == 0 {
		t.Fatal("seeded HSBC channel not found")
	}

	updatedCh := decodeResponse[domain.OfframpChannel](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", hsbcChannel.ID), testAdminToken, map[string]any{
		"code":           hsbcChannel.Code,
		"name":           hsbcChannel.Name,
		"usageScope":     hsbcChannel.UsageScope,
		"currency":       hsbcChannel.Currency,
		"syncCurrencies": "HKD",
		"accountId":      acc.ID,
	}), http.StatusOK)
	if updatedCh.AccountID == nil || *updatedCh.AccountID != acc.ID {
		t.Fatalf("expected HSBC channel bound to account %d, got %+v", acc.ID, updatedCh)
	}

	// 3. Create normal expense + unmatched expense + trip expense + settle trip on HSBC HK in 2026-10
	catsResp := decodeResponse[struct {
		Items []domain.Category `json:"items"`
	}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK)
	catID := catsResp.Items[0].ID

	// Main ledger normal HKD expense
	h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt":      "2026-10-05 12:00:00",
		"direction":       "expense",
		"categoryId":      catID,
		"amountCny":       "90.50",
		"accountId":       acc.ID,
		"foreignAmount":   "100.00",
		"foreignCurrency": "HKD",
		"note":            "日常刷卡",
	})
	// Main ledger expense on same account missing foreign amount (should appear in unmatchedItems)
	h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
		"occurredAt": "2026-10-06 12:00:00",
		"direction":  "expense",
		"categoryId": catID,
		"amountCny":  "20.00",
		"accountId":  acc.ID,
		"note":       "忘填港币",
	})

	// Create trip + HKD trip expense + settle trip (settlement tx must NOT be double counted!)
	trip := decodeResponse[domain.TripSummary](t, h.doJSON(http.MethodPost, "/api/v1/trips", testAdminToken, map[string]any{
		"name": "香港周末行",
	}), http.StatusCreated)
	decodeResponse[domain.TripExpense](t, h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/expenses", trip.ID), testAdminToken, map[string]any{
		"occurredAt":      "2026-10-12 18:00:00",
		"categoryId":      catID,
		"amountCny":       "181.00",
		"accountId":       acc.ID,
		"foreignAmount":   "200.00",
		"foreignCurrency": "HKD",
		"note":            "旅行餐饮",
	}), http.StatusCreated)
	decodeResponse[domain.TripSummary](t, h.doJSON(http.MethodPost, fmt.Sprintf("/api/v1/trips/%d/settle", trip.ID), testAdminToken, map[string]any{
		"occurredAt": "2026-10-13 20:00:00",
		"categoryId": catID,
	}), http.StatusOK)

	// 4. Preview ledger sync for HSBC in 2026-10 (includeTrips=true by default)
	syncPreview := decodeResponse[domain.OfframpLedgerSyncPreview](
		t,
		h.doJSON(http.MethodGet, "/api/v1/offramp/ledger-sync?channelCode=HSBC&period=2026-10", testAdminToken, nil),
		http.StatusOK,
	)
	if syncPreview.MatchedCount != 2 || syncPreview.MainLedgerCount != 1 || syncPreview.TripExpenseCount != 1 {
		t.Fatalf("expected 2 matched (1 main + 1 trip), got %+v", syncPreview)
	}
	if syncPreview.MatchedCNYTotal != "271.50" || syncPreview.MatchedForeignTotal != "300.00" {
		t.Fatalf("expected matched 271.50 CNY / 300.00 HKD, got %s / %s", syncPreview.MatchedCNYTotal, syncPreview.MatchedForeignTotal)
	}
	if syncPreview.UnmatchedCount != 1 || syncPreview.UnmatchedCNYTotal != "20.00" {
		t.Fatalf("expected 1 unmatched (20.00 CNY), got %+v", syncPreview)
	}

	// 5. Create cost period + batch + synced HKD usage and verify workspace recalculation
	cp := decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
		"periodCode":    "COST-202610",
		"investedCny":   "7000.00",
		"purchasedUsdt": "1000.00",
	}), http.StatusCreated)
	if cp.PeriodCode != "COST-202610" {
		t.Fatalf("unexpected cost period: %+v", cp)
	}

	decodeResponse[domain.OfframpBatch](t, h.doJSON(http.MethodPost, "/api/v1/offramp/batches", testAdminToken, map[string]any{
		"batchCode":         "WD-20261001-01",
		"withdrawalDate":    "2026-10-01",
		"routeSource":       "GBP路",
		"routeType":         "to_hkd",
		"recordStatus":      "hkd_only",
		"platform":          "Kraken -> Wise",
		"startUsdt":         "500.00",
		"costPeriodCode":    "COST-202610",
		"wiseArrivalAmount": "3900.00",
		"wiseFee":           "0.00",
	}), http.StatusCreated)

	hkdUsage := decodeResponse[domain.OfframpHKDUsage](t, h.doJSON(http.MethodPost, "/api/v1/offramp/hkd-usages", testAdminToken, map[string]any{
		"entryMode":        "auto",
		"periodInput":      "2026-10",
		"usageType":        "card_spend",
		"channelCode":      "HSBC",
		"usedHkd":          syncPreview.MatchedForeignTotal,
		"spendCny":         syncPreview.MatchedCNYTotal,
		"ledgerTxCount":    syncPreview.MatchedCount,
		"markLedgerSynced": true,
		"note":             "从账本同步",
	}), http.StatusCreated)
	if hkdUsage.SeqNo != 1 || hkdUsage.LedgerSyncedAt == nil {
		t.Fatalf("expected seqNo=1 & ledgerSyncedAt set, got %+v", hkdUsage)
	}

	ws2 := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
	if ws2.Overview.ConservationDiffCNY != "0.000000" || !ws2.Overview.ConservationBalanced {
		t.Fatalf("expected balanced workspace, got diff=%s", ws2.Overview.ConservationDiffCNY)
	}
	if len(ws2.Allocations) != 1 || ws2.HKDUsages[0].CheckStatus != "OK" {
		t.Fatalf("expected 1 FIFO allocation and OK status, got allocs=%d status=%s", len(ws2.Allocations), ws2.HKDUsages[0].CheckStatus)
	}
}

func TestOfframpAPI_BulkImportReplace(t *testing.T) {
	h := newTestHarness(t)

	res := decodeResponse[domain.OfframpImportResult](t, h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, map[string]any{
		"replaceExisting":           true,
		"monthlyFxLossAllowanceCny": "250.00",
		"costPeriods": []map[string]any{
			{"periodCode": "COST-202601", "investedCny": "7200.00", "purchasedUsdt": "1000.00"},
			{"periodCode": "COST-202602", "investedCny": "0.00", "purchasedUsdt": "0.00"},
		},
		"batches": []map[string]any{
			{
				"batchCode":         "WD-20260115-01",
				"withdrawalDate":    "2026-01-15",
				"routeSource":       "GBP路",
				"routeType":         "to_hkd",
				"recordStatus":      "completed",
				"startUsdt":         "500.00",
				"costPeriodCode":    "COST-202601",
				"wiseArrivalAmount": "3900.00",
				"wiseFee":           "0.00",
			},
		},
		"hkdUsages": []map[string]any{
			{
				"seqNo":         1,
				"entryMode":     "auto",
				"periodInput":   "2026-01-20",
				"usageType":     "fx_to_cny",
				"usedHkd":       "3900.00",
				"fxReceivedCny": "3550.00",
			},
		},
		"usdtUsages": []map[string]any{
			{
				"seqNo":              1,
				"periodInput":        "2026-02",
				"channelCode":        "ether.fi",
				"spendCny":           "700.00",
				"grossUsdc":          "100.000",
				"lockedCashbackRate": "0.030000",
			},
		},
	}), http.StatusOK)

	if res.CostPeriodsImported != 2 || res.BatchesImported != 1 || res.HKDUsagesImported != 1 || res.USDTUsagesImported != 1 {
		t.Fatalf("unexpected import counts: %+v", res)
	}
	if res.Overview.ConservationDiffCNY != "0.000000" || !res.Overview.ConservationBalanced {
		t.Fatalf("expected balanced overview after import, got %+v", res.Overview)
	}
	if res.Overview.MonthlyAllowanceCNY != "250.00" || res.Overview.TotalAllowanceCNY != "250.00" {
		t.Fatalf("expected allowance 250.00 (1 valid buy month), got %+v", res.Overview)
	}
}
