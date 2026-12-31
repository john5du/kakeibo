package api

import (
	"fmt"
	"net/http"
	"strings"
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

	if len(syncPreview.Items) != 2 || syncPreview.Items[0].Source != "transaction" || syncPreview.Items[0].TripID != nil ||
		syncPreview.Items[1].Source != "trip_expense" || syncPreview.Items[1].TripID == nil ||
		*syncPreview.Items[1].TripID != trip.ID || syncPreview.Items[1].TripName != trip.Name {
		t.Fatalf("unexpected ledger sources: %+v", syncPreview.Items)
	}
	mainOnly := decodeResponse[domain.OfframpLedgerSyncPreview](t, h.doJSON(http.MethodGet,
		"/api/v1/offramp/ledger-sync?channelCode=HSBC&period=2026-10&includeTrips=false", testAdminToken, nil), http.StatusOK)
	if mainOnly.MatchedCount != 1 || mainOnly.TripExpenseCount != 0 || mainOnly.MatchedCNYTotal != "90.50" ||
		len(mainOnly.UnmatchedItems) != 1 || mainOnly.UnmatchedItems[0].ForeignAmount != nil {
		t.Fatalf("unexpected main-only sync: %+v", mainOnly)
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

func TestOfframpAPI_ReviewRegressions(t *testing.T) {
	t.Run("Issue1_TransactionalParityCheckAndDryRunPreservesExistingLedger", func(t *testing.T) {
		h := newTestHarness(t)

		// Seed existing ledger
		decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
			"periodCode":    "COST-202601",
			"investedCny":   "7000.00",
			"purchasedUsdt": "1000.00",
		}), http.StatusCreated)

		// Replace with mismatched expectedOverview must fail AND roll back completely
		rec := h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, map[string]any{
			"replaceExisting": true,
			"expectedOverview": map[string]any{
				"totalInvestedCny": "9999.00",
			},
			"costPeriods": []map[string]any{
				{"periodCode": "COST-202602", "investedCny": "100.00", "purchasedUsdt": "10.00"},
			},
			"batches":    []map[string]any{},
			"hkdUsages":  []map[string]any{},
			"usdtUsages": []map[string]any{},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on parity mismatch, got %d: %s", rec.Code, rec.Body.String())
		}

		wsAfterFail := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if len(wsAfterFail.CostPeriods) != 1 || wsAfterFail.CostPeriods[0].PeriodCode != "COST-202601" || wsAfterFail.CostPeriods[0].InvestedCNY != "7000.00" {
			t.Fatalf("old ledger was mutated after failed replace: %+v", wsAfterFail.CostPeriods)
		}

		// DryRun with valid expectedOverview returns verified preview without mutating DB
		dryRes := decodeResponse[domain.OfframpImportResult](t, h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, map[string]any{
			"replaceExisting": true,
			"dryRun":          true,
			"expectedOverview": map[string]any{
				"totalInvestedCny":    "700.00",
				"conservationDiffCny": "0.000000",
			},
			"costPeriods": []map[string]any{
				{"periodCode": "COST-202602", "investedCny": "700.00", "purchasedUsdt": "100.00"},
			},
			"batches":    []map[string]any{},
			"hkdUsages":  []map[string]any{},
			"usdtUsages": []map[string]any{},
		}), http.StatusOK)
		if !dryRes.DryRun || dryRes.ParityMetricsChecked != 2 {
			t.Fatalf("expected dryRun=true parityMetricsChecked=2, got %+v", dryRes)
		}
		wsAfterDry := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if len(wsAfterDry.CostPeriods) != 1 || wsAfterDry.CostPeriods[0].PeriodCode != "COST-202601" {
			t.Fatalf("dryRun mutated DB state: %+v", wsAfterDry.CostPeriods)
		}
	})

	t.Run("Issue2_And_Issue14_ImportProvenancePreventsSeqOverwriteAndReconDuplicates", func(t *testing.T) {
		h := newTestHarness(t)

		// 1. Web synced USDT usage (seqNo=1) and HKD usage (seqNo=1)
		webUSDT := decodeResponse[domain.OfframpUSDTUsage](t, h.doJSON(http.MethodPost, "/api/v1/offramp/usdt-usages", testAdminToken, map[string]any{
			"periodInput":      "2026-12",
			"channelCode":      "ether.fi",
			"spendCny":         "1400.00",
			"grossUsdc":        "200.000",
			"markLedgerSynced": true,
			"note":             "网页12月同步",
		}), http.StatusCreated)
		if webUSDT.SeqNo != 1 || webUSDT.LedgerSyncedAt == nil {
			t.Fatalf("expected web USDT seqNo=1 with synced timestamp, got %+v", webUSDT)
		}

		webHKD := decodeResponse[domain.OfframpHKDUsage](t, h.doJSON(http.MethodPost, "/api/v1/offramp/hkd-usages", testAdminToken, map[string]any{
			"entryMode":        "auto",
			"periodInput":      "2026-12",
			"usageType":        "card_spend",
			"channelCode":      "HSBC",
			"usedHkd":          "500.00",
			"spendCny":         "450.00",
			"markLedgerSynced": true,
			"note":             "网页12月HKD",
		}), http.StatusCreated)
		if webHKD.SeqNo != 1 {
			t.Fatalf("expected web HKD seqNo=1, got %+v", webHKD)
		}

		// 2. Non-replace import with conflicting seqNo=1 MUST return 409 and preserve web record
		conflictUSDT := h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, map[string]any{
			"replaceExisting": false,
			"costPeriods":     []map[string]any{},
			"batches":         []map[string]any{},
			"hkdUsages":       []map[string]any{},
			"usdtUsages": []map[string]any{
				{"seqNo": 1, "periodInput": "2026-11", "channelCode": "ether.fi", "spendCny": "120.00", "grossUsdc": "17.000"},
			},
		})
		if conflictUSDT.Code != http.StatusConflict {
			t.Fatalf("expected 409 on USDT seq_no conflict with web record, got %d: %s", conflictUSDT.Code, conflictUSDT.Body.String())
		}

		conflictHKD := h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, map[string]any{
			"replaceExisting": false,
			"costPeriods":     []map[string]any{},
			"batches":         []map[string]any{},
			"hkdUsages": []map[string]any{
				{"seqNo": 1, "entryMode": "auto", "periodInput": "2026-11", "usageType": "card_spend", "channelCode": "HSBC", "usedHkd": "100.00", "spendCny": "90.00"},
			},
			"usdtUsages": []map[string]any{},
		})
		if conflictHKD.Code != http.StatusConflict {
			t.Fatalf("expected 409 on HKD seq_no conflict with web record, got %d: %s", conflictHKD.Code, conflictHKD.Body.String())
		}

		// Verify web records remain completely intact
		wsCheck := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if len(wsCheck.USDTUsages) != 1 || wsCheck.USDTUsages[0].SpendCNY != "1400.00" || wsCheck.USDTUsages[0].PeriodInput != "2026-12" {
			t.Fatalf("web USDT record was overwritten: %+v", wsCheck.USDTUsages)
		}

		// 3. Import with omitted seqNo (missing source seqNo) allocates seqNo=2 and retries idempotently
		importPayload := map[string]any{
			"replaceExisting": false,
			"importSource":    "withdrawal_xlsx:nov.xlsx",
			"costPeriods":     []map[string]any{},
			"batches":         []map[string]any{},
			"hkdUsages":       []map[string]any{},
			"usdtUsages": []map[string]any{
				{"importKey": "usdt:row:2", "periodInput": "2026-11", "channelCode": "ether.fi", "spendCny": "120.00", "grossUsdc": "17.000", "note": "v1"},
			},
			"reconciliations": []map[string]any{
				{"channelCode": "ether.fi", "reconcileDate": "2026-11-30", "appTotalCashbackUsd": "50.00", "redeemedUsdc": "40.00", "unredeemedUsd": "8.00"},
			},
		}
		decodeResponse[domain.OfframpImportResult](t, h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, importPayload), http.StatusOK)
		// Retry same import twice (also testing reconciliation dedup without explicit importKey!)
		importPayload["usdtUsages"].([]map[string]any)[0]["note"] = "v2"
		decodeResponse[domain.OfframpImportResult](t, h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, importPayload), http.StatusOK)

		// Add a second distinct reconciliation on the SAME date -> both snapshots preserved
		decodeResponse[domain.OfframpImportResult](t, h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, map[string]any{
			"replaceExisting": false,
			"importSource":    "withdrawal_xlsx:nov.xlsx",
			"costPeriods":     []map[string]any{},
			"batches":         []map[string]any{},
			"hkdUsages":       []map[string]any{},
			"usdtUsages":      []map[string]any{},
			"reconciliations": []map[string]any{
				{"channelCode": "ether.fi", "reconcileDate": "2026-11-30", "appTotalCashbackUsd": "55.00", "redeemedUsdc": "44.00", "unredeemedUsd": "9.00"},
			},
		}), http.StatusOK)

		wsAfterRetry := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if len(wsAfterRetry.USDTUsages) != 2 || wsAfterRetry.USDTUsages[0].SpendCNY != "1400.00" || wsAfterRetry.USDTUsages[1].Note != "v2" {
			t.Fatalf("expected web record intact + idempotent retry on imported row, got %+v", wsAfterRetry.USDTUsages)
		}
		if len(wsAfterRetry.Reconciliations) != 2 {
			t.Fatalf("expected 2 distinct same-day reconciliations with zero retry duplicates, got %d (%+v)", len(wsAfterRetry.Reconciliations), wsAfterRetry.Reconciliations)
		}
	})

	t.Run("Issue3_FullJSONBackupContainsAllOfframpDataAndRecomputesIdentically", func(t *testing.T) {
		h := newTestHarness(t)

		acc := decodeResponse[domain.Account](t, h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name":            "HSBC Card",
			"defaultCurrency": "HKD",
		}), http.StatusCreated)

		decodeResponse[domain.OfframpImportResult](t, h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, map[string]any{
			"replaceExisting":           true,
			"monthlyFxLossAllowanceCny": "250.00",
			"channels": []map[string]any{
				{"code": "HSBC", "name": "HSBC", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD", "accountName": acc.Name, "sortOrder": 10},
				{"code": "ether.fi", "name": "ether.fi", "usageScope": "usdt", "currency": "USDC", "syncCurrencies": "USD,USDC,USDT", "sortOrder": 20},
			},
			"costPeriods": []map[string]any{
				{"periodCode": "COST-202607", "investedCny": "7200.00", "purchasedUsdt": "1000.00"},
				{"periodCode": "COST-202608", "investedCny": "7000.00", "purchasedUsdt": "1000.00"},
			},
			"batches": []map[string]any{
				{"batchCode": "WD-1", "withdrawalDate": "2026-07-10", "routeSource": "GBP路", "routeType": "to_hkd", "recordStatus": "hkd_only", "startUsdt": "500.00", "costPeriodCode": "COST-202607", "wiseArrivalAmount": "3900.00"},
				{"batchCode": "WD-2", "withdrawalDate": "2026-08-05", "routeSource": "GBP路", "routeType": "to_hkd", "recordStatus": "hkd_only", "startUsdt": "500.00", "costPeriodCode": "COST-202608", "wiseArrivalAmount": "3900.00"},
			},
			"hkdUsages": []map[string]any{
				{
					"seqNo":           1,
					"entryMode":       "pinned",
					"periodInput":     "2026-08",
					"usageType":       "card_spend",
					"channelCode":     "HSBC",
					"usedHkd":         "1000.00",
					"spendCny":        "900.00",
					"pinnedBatchCode": "WD-1",
					"pinnedSplits": []map[string]any{
						{"batchCode": "WD-1", "allocatedHkd": "600.00"},
						{"batchCode": "WD-2", "allocatedHkd": "396.00"},
					},
				},
			},
			"usdtUsages": []map[string]any{
				{"seqNo": 1, "periodInput": "2026-08", "channelCode": "ether.fi", "spendCny": "700.00", "grossUsdc": "100.000", "lockedCashbackRate": "0.030000"},
			},
			"reconciliations": []map[string]any{
				{"channelCode": "ether.fi", "reconcileDate": "2026-08-31", "appTotalCashbackUsd": "10.00", "redeemedUsdc": "8.00", "unredeemedUsd": "1.50"},
			},
		}), http.StatusOK)

		wsOrig := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		backup := decodeResponse[domain.FullBackupExport](t, h.doJSON(http.MethodGet, "/api/v1/export/json", testAdminToken, nil), http.StatusOK)

		if backup.Offramp.Settings.MonthlyFXLossAllowanceCNY != "250.00" ||
			len(backup.Offramp.Channels) < 2 ||
			len(backup.Offramp.CostPeriods) != 2 ||
			len(backup.Offramp.Batches) != 2 ||
			len(backup.Offramp.HKDUsages) != 1 ||
			len(backup.Offramp.HKDUsages[0].PinnedSplits) != 2 ||
			len(backup.Offramp.USDTUsages) != 1 ||
			len(backup.Offramp.Reconciliations) != 1 {
			t.Fatalf("incomplete offramp backup payload: %+v", backup.Offramp)
		}

		wsRecomputed := domain.ComputeOfframpWorkspace(backup.Offramp)
		if wsRecomputed.Overview.HoldingUSDT != wsOrig.Overview.HoldingUSDT ||
			wsRecomputed.Overview.HoldingCostCNY != wsOrig.Overview.HoldingCostCNY ||
			wsRecomputed.Overview.HKDPoolRemainingHKD != wsOrig.Overview.HKDPoolRemainingHKD ||
			wsRecomputed.Overview.HKDPoolRemainingCost != wsOrig.Overview.HKDPoolRemainingCost ||
			wsRecomputed.Overview.RealizedCNY != wsOrig.Overview.RealizedCNY ||
			wsRecomputed.Overview.TotalRealizedCostCNY != wsOrig.Overview.TotalRealizedCostCNY ||
			wsRecomputed.Overview.ConservationDiffCNY != "0.000000" {
			t.Fatalf("recomputed backup overview differs: orig=%+v recomputed=%+v", wsOrig.Overview, wsRecomputed.Overview)
		}
	})

	t.Run("Issue4_RenamingChannelPeriodAndBatchCascadesAtomically", func(t *testing.T) {
		h := newTestHarness(t)

		wsInit := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		var hsbcCh, ethCh domain.OfframpChannel
		for _, c := range wsInit.Channels {
			if c.Code == "HSBC" {
				hsbcCh = c
			}
			if c.Code == "ether.fi" {
				ethCh = c
			}
		}

		cp1 := decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
			"periodCode": "COST-202609", "investedCny": "7000.00", "purchasedUsdt": "1000.00",
		}), http.StatusCreated)
		decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
			"periodCode": "COST-202610", "investedCny": "0.00", "purchasedUsdt": "0.00",
		}), http.StatusCreated)
		batch := decodeResponse[domain.OfframpBatch](t, h.doJSON(http.MethodPost, "/api/v1/offramp/batches", testAdminToken, map[string]any{
			"batchCode": "WD-OLD-01", "withdrawalDate": "2026-09-10", "routeSource": "GBP路",
			"routeType": "to_hkd", "recordStatus": "hkd_only", "startUsdt": "100.00",
			"costPeriodCode": "COST-202609", "wiseArrivalAmount": "780.00",
		}), http.StatusCreated)
		decodeResponse[domain.OfframpHKDUsage](t, h.doJSON(http.MethodPost, "/api/v1/offramp/hkd-usages", testAdminToken, map[string]any{
			"entryMode": "pinned", "periodInput": "2026-09", "usageType": "card_spend",
			"channelCode": "HSBC", "usedHkd": "50.00", "spendCny": "45.00",
			"pinnedBatchCode": "WD-OLD-01",
		}), http.StatusCreated)
		decodeResponse[domain.OfframpUSDTUsage](t, h.doJSON(http.MethodPost, "/api/v1/offramp/usdt-usages", testAdminToken, map[string]any{
			"periodInput": "2026-10", "channelCode": "ether.fi", "spendCny": "700.00", "grossUsdc": "100.000",
		}), http.StatusCreated)
		decodeResponse[domain.OfframpCashbackReconciliation](t, h.doJSON(http.MethodPost, "/api/v1/offramp/reconciliations", testAdminToken, map[string]any{
			"channelCode": "ether.fi", "reconcileDate": "2026-10-31", "appTotalCashbackUsd": "3.00", "redeemedUsdc": "2.00", "unredeemedUsd": "1.00",
		}), http.StatusCreated)

		wsBefore := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)

		// Rename HSBC -> HSBC2 (unlocked rate must continue matching!)
		decodeResponse[domain.OfframpChannel](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", hsbcCh.ID), testAdminToken, map[string]any{
			"code": "HSBC2", "name": "HSBC 2", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD",
		}), http.StatusOK)

		// Rename ether.fi -> ether.fi-new
		decodeResponse[domain.OfframpChannel](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", ethCh.ID), testAdminToken, map[string]any{
			"code": "ether.fi-new", "name": "ether.fi New", "usageScope": "usdt", "currency": "USDC", "syncCurrencies": "USD,USDC,USDT",
		}), http.StatusOK)

		// Rename batch WD-OLD-01 -> WD-NEW-01
		decodeResponse[domain.OfframpBatch](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/batches/%d", batch.ID), testAdminToken, map[string]any{
			"batchCode": "WD-NEW-01", "withdrawalDate": "2026-09-10", "routeSource": "GBP路",
			"routeType": "to_hkd", "recordStatus": "hkd_only", "startUsdt": "100.00",
			"costPeriodCode": "COST-202609", "wiseArrivalAmount": "780.00",
		}), http.StatusOK)

		wsAfter := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if wsAfter.HKDUsages[0].CheckStatus != "OK" || wsAfter.HKDUsages[0].ChannelCode != "HSBC2" || wsAfter.HKDUsages[0].PinnedBatchCode != "WD-NEW-01" {
			t.Fatalf("HKD usage broke after renames: %+v", wsAfter.HKDUsages[0])
		}
		if wsAfter.USDTUsages[0].CheckStatus != "OK" || wsAfter.USDTUsages[0].ChannelCode != "ether.fi-new" {
			t.Fatalf("USDT usage broke after rename: %+v", wsAfter.USDTUsages[0])
		}
		if wsAfter.Reconciliations[0].ChannelCode != "ether.fi-new" {
			t.Fatalf("reconciliation channel did not cascade: %+v", wsAfter.Reconciliations[0])
		}
		if wsAfter.Overview.RealizedCNY != wsBefore.Overview.RealizedCNY ||
			wsAfter.Overview.RealizedCostDiffCNY != wsBefore.Overview.RealizedCostDiffCNY ||
			wsAfter.Overview.HKDPoolRemainingHKD != wsBefore.Overview.HKDPoolRemainingHKD {
			t.Fatalf("accounting changed after renames: before=%+v after=%+v", wsBefore.Overview, wsAfter.Overview)
		}

		// Changing usageScope or deleting a referenced channel must return 409 Conflict
		scopeRec := h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", hsbcCh.ID), testAdminToken, map[string]any{
			"code": "HSBC2", "name": "HSBC 2", "usageScope": "usdt", "currency": "USDC", "syncCurrencies": "USD,USDC,USDT",
		})
		if scopeRec.Code != http.StatusConflict {
			t.Fatalf("expected 409 when changing usageScope of referenced channel, got %d", scopeRec.Code)
		}
		delRec := h.doJSON(http.MethodDelete, fmt.Sprintf("/api/v1/offramp/channels/%d", hsbcCh.ID), testAdminToken, nil)
		if delRec.Code != http.StatusConflict {
			t.Fatalf("expected 409 when deleting referenced channel, got %d", delRec.Code)
		}

		// Rename cost period cascades to batch.costPeriodCode
		decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/cost-periods/%d", cp1.ID), testAdminToken, map[string]any{
			"periodCode": "COST-202608", "investedCny": "7000.00", "purchasedUsdt": "1000.00",
		}), http.StatusOK)
		wsAfterPeriod := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if wsAfterPeriod.Batches[0].CostPeriodCode != "COST-202608" {
			t.Fatalf("expected batch costPeriodCode cascaded to COST-202608, got %s", wsAfterPeriod.Batches[0].CostPeriodCode)
		}
	})

	t.Run("Issue5_LedgerSyncSegmentsCrossRateAndCrossMonth", func(t *testing.T) {
		h := newTestHarness(t)

		acc := decodeResponse[domain.Account](t, h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name": "ether.fi Card", "defaultCurrency": "USD",
		}), http.StatusCreated)
		wsInit := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		var ethCh domain.OfframpChannel
		for _, c := range wsInit.Channels {
			if c.Code == "ether.fi" {
				ethCh = c
			}
		}
		decodeResponse[domain.OfframpChannel](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", ethCh.ID), testAdminToken, map[string]any{
			"code": "ether.fi", "name": "ether.fi", "usageScope": "usdt", "currency": "USDC", "syncCurrencies": "USD,USDC,USDT", "accountId": acc.ID,
		}), http.StatusOK)
		// Add mid-month rate change: 2% starting 2026-12-15 (seeded 3% from 2026-09-01)
		decodeResponse[domain.OfframpCashbackRule](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cashback-rules", testAdminToken, map[string]any{
			"channelCode": "ether.fi", "effectiveDate": "2026-12-15", "rate": "2%", "note": "年中降档",
		}), http.StatusCreated)

		catsResp := decodeResponse[struct {
			Items []domain.Category `json:"items"`
		}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK)
		catID := catsResp.Items[0].ID

		for _, tx := range []map[string]any{
			{"occurredAt": "2026-11-28 12:00:00", "direction": "expense", "categoryId": catID, "amountCny": "350.00", "accountId": acc.ID, "foreignAmount": "50.00", "foreignCurrency": "USDC", "note": "Nov"},
			{"occurredAt": "2026-12-03 12:00:00", "direction": "expense", "categoryId": catID, "amountCny": "700.00", "accountId": acc.ID, "foreignAmount": "100.00", "foreignCurrency": "USDC", "note": "Dec early"},
			{"occurredAt": "2026-12-18 12:00:00", "direction": "expense", "categoryId": catID, "amountCny": "700.00", "accountId": acc.ID, "foreignAmount": "100.00", "foreignCurrency": "USDC", "note": "Dec late"},
		} {
			h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, tx)
		}

		// Cross-rate custom range 2026-12-01..2026-12-31
		crossRate := decodeResponse[domain.OfframpLedgerSyncPreview](t, h.doJSON(
			http.MethodGet, "/api/v1/offramp/ledger-sync?channelCode=ether.fi&startDate=2026-12-01&endDate=2026-12-31", testAdminToken, nil,
		), http.StatusOK)
		if !crossRate.HasMultipleSegments || !crossRate.CrossesRateChange || crossRate.CrossesMonth || len(crossRate.Segments) != 2 {
			t.Fatalf("expected 2 rate-split segments in Dec, got %+v", crossRate)
		}
		if crossRate.Segments[0].PeriodInput != "2026-12-14" || crossRate.Segments[0].MatchedForeignTotal != "100.00" ||
			crossRate.Segments[1].PeriodInput != "2026-12-31" || crossRate.Segments[1].MatchedForeignTotal != "100.00" {
			t.Fatalf("unexpected Dec segments: %+v", crossRate.Segments)
		}

		// Save both rate-split segments and confirm exact 3% + 2% cashback (5.00 USDC total, 195.00 net)
		decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
			"periodCode": "COST-202611", "investedCny": "7000.00", "purchasedUsdt": "1000.00",
		}), http.StatusCreated)
		decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
			"periodCode": "COST-202612", "investedCny": "0.00", "purchasedUsdt": "0.00",
		}), http.StatusCreated)
		for _, seg := range crossRate.Segments {
			decodeResponse[domain.OfframpUSDTUsage](t, h.doJSON(http.MethodPost, "/api/v1/offramp/usdt-usages", testAdminToken, map[string]any{
				"periodInput":      seg.PeriodInput,
				"channelCode":      "ether.fi",
				"spendCny":         seg.MatchedCNYTotal,
				"grossUsdc":        seg.MatchedForeignTotal,
				"ledgerTxCount":    seg.MatchedCount,
				"markLedgerSynced": true,
			}), http.StatusCreated)
		}
		wsSeg := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if wsSeg.Overview.TotalCashbackUSDC != "5.00" || wsSeg.Overview.TotalDirectOutUSDT != "195.00" {
			t.Fatalf("expected 5.00 USDC cashback and 195.00 net USDC across segments, got cashback=%s net=%s",
				wsSeg.Overview.TotalCashbackUSDC, wsSeg.Overview.TotalDirectOutUSDT)
		}

		// Cross-month custom range 2026-11-20..2026-12-10
		crossMonth := decodeResponse[domain.OfframpLedgerSyncPreview](t, h.doJSON(
			http.MethodGet, "/api/v1/offramp/ledger-sync?channelCode=ether.fi&startDate=2026-11-20&endDate=2026-12-10", testAdminToken, nil,
		), http.StatusOK)
		if !crossMonth.HasMultipleSegments || !crossMonth.CrossesMonth || len(crossMonth.Segments) != 2 {
			t.Fatalf("expected 2 cross-month segments, got %+v", crossMonth)
		}
		if crossMonth.Segments[0].PeriodInput != "2026-11-30" || crossMonth.Segments[1].PeriodInput != "2026-12-10" {
			t.Fatalf("unexpected cross-month segment periodInputs: %+v", crossMonth.Segments)
		}

		// Single-segment whole month 2026-11
		singleMonth := decodeResponse[domain.OfframpLedgerSyncPreview](t, h.doJSON(
			http.MethodGet, "/api/v1/offramp/ledger-sync?channelCode=ether.fi&period=2026-11", testAdminToken, nil,
		), http.StatusOK)
		if singleMonth.HasMultipleSegments || len(singleMonth.Segments) != 1 || singleMonth.Segments[0].PeriodInput != "2026-11" {
			t.Fatalf("expected single whole-month segment 2026-11, got %+v", singleMonth)
		}
	})

	t.Run("Issue9_MixedCurrencyRejectionAndChannelCurrencyValidation", func(t *testing.T) {
		h := newTestHarness(t)

		cnyAcc := decodeResponse[domain.Account](t, h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
			"name": "混合币种卡", "defaultCurrency": "CNY",
		}), http.StatusCreated)
		catsResp := decodeResponse[struct {
			Items []domain.Category `json:"items"`
		}](t, h.doJSON(http.MethodGet, "/api/v1/categories?direction=expense", testAdminToken, nil), http.StatusOK)
		catID := catsResp.Items[0].ID

		h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt": "2026-10-05 12:00:00", "direction": "expense", "categoryId": catID,
			"amountCny": "72.00", "accountId": cnyAcc.ID, "foreignAmount": "10.00", "foreignCurrency": "USD",
		})
		h.doJSON(http.MethodPost, "/api/v1/transactions", testAdminToken, map[string]any{
			"occurredAt": "2026-10-06 12:00:00", "direction": "expense", "categoryId": catID,
			"amountCny": "9.20", "accountId": cnyAcc.ID, "foreignAmount": "10.00", "foreignCurrency": "HKD",
		})

		// Account-only sync without currency must reject mixed USD + HKD
		mixedRec := h.doJSON(http.MethodGet, fmt.Sprintf("/api/v1/offramp/ledger-sync?accountId=%d&period=2026-10", cnyAcc.ID), testAdminToken, nil)
		if mixedRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 when account-only sync encounters mixed USD+HKD, got %d: %s", mixedRec.Code, mixedRec.Body.String())
		}

		// Specifying target currency succeeds cleanly
		hkdOnly := decodeResponse[domain.OfframpLedgerSyncPreview](t, h.doJSON(
			http.MethodGet, fmt.Sprintf("/api/v1/offramp/ledger-sync?accountId=%d&period=2026-10&currency=HKD", cnyAcc.ID), testAdminToken, nil,
		), http.StatusOK)
		if hkdOnly.MatchedCount != 1 || hkdOnly.MatchedForeignTotal != "10.00" || hkdOnly.UnmatchedCount != 1 {
			t.Fatalf("expected 1 HKD matched (10.00) and 1 unmatched, got %+v", hkdOnly)
		}

		// Channel syncCurrencies validation rejects non-equivalent currencies
		badCh1 := h.doJSON(http.MethodPost, "/api/v1/offramp/channels", testAdminToken, map[string]any{
			"code": "BAD1", "name": "Bad1", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD,USD",
		})
		if badCh1.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for mixed syncCurrencies on hkd channel, got %d", badCh1.Code)
		}
		badCh2 := h.doJSON(http.MethodPost, "/api/v1/offramp/channels", testAdminToken, map[string]any{
			"code": "BAD2", "name": "Bad2", "usageScope": "usdt", "currency": "USDC", "syncCurrencies": "HKD",
		})
		if badCh2.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for HKD syncCurrencies on usdt channel, got %d", badCh2.Code)
		}
	})

	t.Run("Issue11_BatchNoteEditPreservesOmittedKrakenCurrency", func(t *testing.T) {
		h := newTestHarness(t)

		decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
			"periodCode": "COST-202610", "investedCny": "7000.00", "purchasedUsdt": "1000.00",
		}), http.StatusCreated)
		batch := decodeResponse[domain.OfframpBatch](t, h.doJSON(http.MethodPost, "/api/v1/offramp/batches", testAdminToken, map[string]any{
			"batchCode": "WD-JPY-01", "withdrawalDate": "2026-10-05", "routeSource": "其他",
			"routeType": "to_hkd", "recordStatus": "in_transit", "startUsdt": "100.00",
			"costPeriodCode": "COST-202610", "krakenCurrency": "JPY", "note": "初始备注",
		}), http.StatusCreated)

		// Update note while omitting krakenCurrency -> must preserve "JPY"
		updated := decodeResponse[domain.OfframpBatch](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/batches/%d", batch.ID), testAdminToken, map[string]any{
			"batchCode": "WD-JPY-01", "withdrawalDate": "2026-10-05", "routeSource": "其他",
			"routeType": "to_hkd", "recordStatus": "in_transit", "startUsdt": "100.00",
			"costPeriodCode": "COST-202610", "note": "只改备注",
		}), http.StatusOK)
		if updated.KrakenCurrency != "JPY" {
			t.Fatalf("expected krakenCurrency preserved as JPY, got %q", updated.KrakenCurrency)
		}
		ws := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if ws.Batches[0].CurrentCurrency != "JPY" {
			t.Fatalf("expected currentCurrency JPY, got %q", ws.Batches[0].CurrentCurrency)
		}

		// Explicitly sending empty krakenCurrency clears it
		cleared := decodeResponse[domain.OfframpBatch](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/batches/%d", batch.ID), testAdminToken, map[string]any{
			"batchCode": "WD-JPY-01", "withdrawalDate": "2026-10-05", "routeSource": "其他",
			"routeType": "to_hkd", "recordStatus": "in_transit", "startUsdt": "100.00",
			"costPeriodCode": "COST-202610", "krakenCurrency": "", "note": "显式清空币种",
		}), http.StatusOK)
		if cleared.KrakenCurrency != "" {
			t.Fatalf("expected krakenCurrency explicitly cleared, got %q", cleared.KrakenCurrency)
		}
	})

	t.Run("Issue12_InvalidThousandsGroupingRejected", func(t *testing.T) {
		h := newTestHarness(t)

		for _, badAmt := range []string{"1,23", "1,,234", "1,23,456", "1/2"} {
			rec := h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
				"periodCode":    "COST-202610",
				"investedCny":   badAmt,
				"purchasedUsdt": "100.00",
			})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for invalid investedCny %q, got %d: %s", badAmt, rec.Code, rec.Body.String())
			}
		}

		okPeriod := decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
			"periodCode":    "COST-202610",
			"investedCny":   "1,234.56",
			"purchasedUsdt": "1,000.00",
		}), http.StatusCreated)
		if okPeriod.InvestedCNY != "1234.56" || okPeriod.PurchasedUSDT != "1000.0000" {
			t.Fatalf("unexpected valid grouped decimal result: %+v", okPeriod)
		}
	})

	t.Run("IssueP0_DecimalUpperBoundReturns400", func(t *testing.T) {
		h := newTestHarness(t)

		cases := []struct {
			name string
			path string
			body map[string]any
		}{
			{
				name: "cost_period_invested_cny_overflow",
				path: "/api/v1/offramp/cost-periods",
				body: map[string]any{
					"periodCode":    "COST-202610",
					"investedCny":   "1000000000000.00",
					"purchasedUsdt": "100.00",
				},
			},
			{
				name: "cost_period_manual_out_cost_overflow",
				path: "/api/v1/offramp/cost-periods",
				body: map[string]any{
					"periodCode":    "COST-202610",
					"investedCny":   "100.00",
					"purchasedUsdt": "10.00",
					"manualOutCost": "100000000.000000",
				},
			},
			{
				name: "usdt_usage_gross_usdc_overflow",
				path: "/api/v1/offramp/usdt-usages",
				body: map[string]any{
					"periodInput": "2026-10",
					"channelCode": "ether.fi",
					"spendCny":    "100.00",
					"grossUsdc":   "100000000000.000",
				},
			},
		}
		for _, tc := range cases {
			rec := h.doJSON(http.MethodPost, tc.path, testAdminToken, tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s: expected 400, got %d: %s", tc.name, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("IssueP0_BatchCreateUsagesIsAtomic", func(t *testing.T) {
		h := newTestHarness(t)

		// Invalid second item must reject entire USDT batch with 0 rows persisted
		badUSDT := h.doJSON(http.MethodPost, "/api/v1/offramp/usdt-usages/batch", testAdminToken, map[string]any{
			"items": []map[string]any{
				{"periodInput": "2026-10-14", "channelCode": "ether.fi", "spendCny": "100.00", "grossUsdc": "14.000"},
				{"periodInput": "bad-date", "channelCode": "ether.fi", "spendCny": "200.00", "grossUsdc": "28.000"},
			},
		})
		if badUSDT.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid USDT batch, got %d: %s", badUSDT.Code, badUSDT.Body.String())
		}
		wsAfterBad := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if len(wsAfterBad.USDTUsages) != 0 {
			t.Fatalf("expected 0 USDT usages after rejected batch, got %d", len(wsAfterBad.USDTUsages))
		}

		// Valid USDT batch persists atomically
		okUSDT := decodeResponse[struct {
			Items []domain.OfframpUSDTUsage `json:"items"`
		}](t, h.doJSON(http.MethodPost, "/api/v1/offramp/usdt-usages/batch", testAdminToken, map[string]any{
			"items": []map[string]any{
				{"periodInput": "2026-10-14", "channelCode": "ether.fi", "spendCny": "100.00", "grossUsdc": "14.000", "markLedgerSynced": true, "ledgerTxCount": 1},
				{"periodInput": "2026-10-31", "channelCode": "ether.fi", "spendCny": "200.00", "grossUsdc": "28.000", "markLedgerSynced": true, "ledgerTxCount": 2},
			},
		}), http.StatusCreated)
		if len(okUSDT.Items) != 2 || okUSDT.Items[0].SeqNo != 1 || okUSDT.Items[1].SeqNo != 2 {
			t.Fatalf("unexpected created USDT batch: %+v", okUSDT.Items)
		}

		// Valid HKD batch persists atomically
		okHKD := decodeResponse[struct {
			Items []domain.OfframpHKDUsage `json:"items"`
		}](t, h.doJSON(http.MethodPost, "/api/v1/offramp/hkd-usages/batch", testAdminToken, map[string]any{
			"items": []map[string]any{
				{"entryMode": "auto", "periodInput": "2026-10-14", "usageType": "card_spend", "channelCode": "HSBC", "usedHkd": "100.00", "spendCny": "90.00", "markLedgerSynced": true, "ledgerTxCount": 1},
				{"entryMode": "auto", "periodInput": "2026-10-31", "usageType": "card_spend", "channelCode": "HSBC", "usedHkd": "200.00", "spendCny": "180.00", "markLedgerSynced": true, "ledgerTxCount": 2},
			},
		}), http.StatusCreated)
		if len(okHKD.Items) != 2 || okHKD.Items[0].SeqNo != 1 || okHKD.Items[1].SeqNo != 2 {
			t.Fatalf("unexpected created HKD batch: %+v", okHKD.Items)
		}
	})

	t.Run("PaymentFeePersistenceAndExFeeComparison", func(t *testing.T) {
		h := newTestHarness(t)

		// Seed cost periods + HKD batch
		decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
			"periodCode": "COST-202609", "investedCny": "7200.00", "purchasedUsdt": "1000.00",
		}), http.StatusCreated)
		decodeResponse[domain.OfframpCostPeriod](t, h.doJSON(http.MethodPost, "/api/v1/offramp/cost-periods", testAdminToken, map[string]any{
			"periodCode": "COST-202610", "investedCny": "0.00", "purchasedUsdt": "0.00",
		}), http.StatusCreated)
		decodeResponse[domain.OfframpBatch](t, h.doJSON(http.MethodPost, "/api/v1/offramp/batches", testAdminToken, map[string]any{
			"batchCode": "WD-20260910-01", "withdrawalDate": "2026-09-10", "routeSource": "GBP路",
			"routeType": "to_hkd", "recordStatus": "hkd_only", "startUsdt": "100.00",
			"costPeriodCode": "COST-202609", "wiseArrivalAmount": "800.00", "wiseFee": "0.00",
		}), http.StatusCreated)

		// Reject non-zero fee on fx_to_cny
		badFX := h.doJSON(http.MethodPost, "/api/v1/offramp/hkd-usages", testAdminToken, map[string]any{
			"entryMode": "auto", "periodInput": "2026-10-15", "usageType": "fx_to_cny",
			"usedHkd": "100.00", "fxReceivedCny": "91.00", "feeCny": "3.00",
		})
		if badFX.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for non-zero feeCny on fx_to_cny, got %d: %s", badFX.Code, badFX.Body.String())
		}

		// Create HKD card_spend with feeCny
		hkd := decodeResponse[domain.OfframpHKDUsage](t, h.doJSON(http.MethodPost, "/api/v1/offramp/hkd-usages", testAdminToken, map[string]any{
			"entryMode": "auto", "periodInput": "2026-10", "usageType": "card_spend",
			"channelCode": "BOCHK", "usedHkd": "200.00", "spendCny": "175.00", "feeCny": "5.25",
		}), http.StatusCreated)
		if hkd.FeeCNY != "5.25" {
			t.Fatalf("expected persisted HKD feeCny 5.25, got %q", hkd.FeeCNY)
		}

		// Create USDT direct spend with feeCny, then update feeCny
		usdt := decodeResponse[domain.OfframpUSDTUsage](t, h.doJSON(http.MethodPost, "/api/v1/offramp/usdt-usages", testAdminToken, map[string]any{
			"periodInput": "2026-10", "channelCode": "ether.fi",
			"spendCny": "690.00", "feeCny": "10.00", "grossUsdc": "100.000",
		}), http.StatusCreated)
		if usdt.FeeCNY != "10.00" {
			t.Fatalf("expected persisted USDT feeCny 10.00, got %q", usdt.FeeCNY)
		}
		usdtUpdated := decodeResponse[domain.OfframpUSDTUsage](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/usdt-usages/%d", usdt.ID), testAdminToken, map[string]any{
			"periodInput": "2026-10", "channelCode": "ether.fi",
			"spendCny": "690.00", "feeCny": "20.70", "grossUsdc": "100.000",
		}), http.StatusOK)
		if usdtUpdated.FeeCNY != "20.70" {
			t.Fatalf("expected updated USDT feeCny 20.70, got %q", usdtUpdated.FeeCNY)
		}

		// Workspace returns ex-fee fields and overview payment fee totals
		ws := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)
		if ws.Overview.TotalPaymentFeeCNY != "25.95" || ws.Overview.TotalHKDPaymentFeeCNY != "5.25" || ws.Overview.TotalUSDTPaymentFeeCNY != "20.70" {
			t.Fatalf("unexpected overview payment fees: %+v", ws.Overview)
		}
		if ws.Overview.ExFeeRealizedCostDiffCNY != "12.55" {
			t.Fatalf("expected overview exFeeRealizedCostDiffCny 12.55, got %s", ws.Overview.ExFeeRealizedCostDiffCNY)
		}
		if ws.HKDUsages[0].GrossSpendCNY == nil || *ws.HKDUsages[0].GrossSpendCNY != "180.25" {
			t.Fatalf("unexpected workspace HKD grossSpendCny: %+v", ws.HKDUsages[0])
		}
		if ws.USDTUsages[0].GrossSpendCNY == nil || *ws.USDTUsages[0].GrossSpendCNY != "710.70" {
			t.Fatalf("unexpected workspace USDT grossSpendCny: %+v", ws.USDTUsages[0])
		}
	})
}

func TestOfframpAPI_ChannelAccountUniqueBinding(t *testing.T) {
	h := newTestHarness(t)

	acc := decodeResponse[domain.Account](t, h.doJSON(http.MethodPost, "/api/v1/accounts", testAdminToken, map[string]any{
		"name": "HSBC HKD Card", "defaultCurrency": "HKD",
	}), http.StatusCreated)
	ws := decodeResponse[domain.OfframpWorkspace](t, h.doJSON(http.MethodGet, "/api/v1/offramp/workspace", testAdminToken, nil), http.StatusOK)

	var hsbcCh, zaCh domain.OfframpChannel
	for _, ch := range ws.Channels {
		switch ch.Code {
		case "HSBC":
			hsbcCh = ch
		case "ZA":
			zaCh = ch
		}
	}
	if hsbcCh.ID == 0 || zaCh.ID == 0 {
		t.Fatalf("expected seeded HSBC and ZA channels, got %+v", ws.Channels)
	}

	// 1. Bind HSBC to acc X -> 200 OK
	decodeResponse[domain.OfframpChannel](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", hsbcCh.ID), testAdminToken, map[string]any{
		"code": "HSBC", "name": "HSBC", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD",
		"accountId": acc.ID,
	}), http.StatusOK)

	// 2. Create a new channel bound to acc X -> 409 Conflict mentioning HSBC
	createRec := h.doJSON(http.MethodPost, "/api/v1/offramp/channels", testAdminToken, map[string]any{
		"code": "DUP-CH", "name": "Dup", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD",
		"accountId": acc.ID,
	})
	if createRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on create with bound account, got %d: %s", createRec.Code, createRec.Body.String())
	}
	if !strings.Contains(createRec.Body.String(), "HSBC") {
		t.Fatalf("expected conflict message to mention HSBC, got %s", createRec.Body.String())
	}

	// 3. Update ZA to bind acc X -> 409 Conflict mentioning HSBC
	updateOtherRec := h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", zaCh.ID), testAdminToken, map[string]any{
		"code": "ZA", "name": "ZA Bank", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD",
		"accountId": acc.ID,
	})
	if updateOtherRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on update with bound account, got %d: %s", updateOtherRec.Code, updateOtherRec.Body.String())
	}
	if !strings.Contains(updateOtherRec.Body.String(), "HSBC") {
		t.Fatalf("expected conflict message to mention HSBC, got %s", updateOtherRec.Body.String())
	}

	// 4. Update HSBC keeping acc X -> 200 OK
	decodeResponse[domain.OfframpChannel](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", hsbcCh.ID), testAdminToken, map[string]any{
		"code": "HSBC", "name": "HSBC Bank", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD",
		"accountId": acc.ID,
	}), http.StatusOK)

	// 5. Unbind HSBC -> 200 OK, then bind ZA to acc X -> 200 OK
	decodeResponse[domain.OfframpChannel](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", hsbcCh.ID), testAdminToken, map[string]any{
		"code": "HSBC", "name": "HSBC Bank", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD",
		"accountId": nil,
	}), http.StatusOK)
	decodeResponse[domain.OfframpChannel](t, h.doJSON(http.MethodPut, fmt.Sprintf("/api/v1/offramp/channels/%d", zaCh.ID), testAdminToken, map[string]any{
		"code": "ZA", "name": "ZA Bank", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD",
		"accountId": acc.ID,
	}), http.StatusOK)

	// 6. Bulk import with two channels sharing accountName -> 409 Conflict
	importRec := h.doJSON(http.MethodPost, "/api/v1/offramp/import", testAdminToken, map[string]any{
		"dryRun": true,
		"channels": []map[string]any{
			{"code": "ZA", "name": "ZA Bank", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD", "accountName": "HSBC HKD Card"},
			{"code": "BOCHK", "name": "BOCHK", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD", "accountName": "hsbc hkd card"},
		},
	})
	if importRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on import with duplicate accountName, got %d: %s", importRec.Code, importRec.Body.String())
	}
}
