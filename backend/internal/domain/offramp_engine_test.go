package domain

import "testing"

func strPtr(s string) *string { return &s }

func TestComputeOfframpWorkspace_FullAccountingAndConservation(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{
			ID:                        1,
			MonthlyFXLossAllowanceCNY: "200.00",
		},
		Channels: []OfframpChannel{
			{ID: 1, Code: "ZA", Name: "ZA Bank", UsageScope: OfframpScopeHKD, Currency: "HKD", SortOrder: 10, IsActive: true},
			{ID: 2, Code: "HSBC", Name: "HSBC", UsageScope: OfframpScopeHKD, Currency: "HKD", SortOrder: 20, IsActive: true},
			{ID: 3, Code: "ether.fi", Name: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC", SortOrder: 30, IsActive: true},
		},
		CashbackRules: []OfframpCashbackRule{
			{ID: 1, ChannelCode: "ZA", EffectiveDate: "2000-01-01", Rate: "0.015000"},
			{ID: 2, ChannelCode: "HSBC", EffectiveDate: "2000-01-01", Rate: "0.004000"},
			{ID: 3, ChannelCode: "ether.fi", EffectiveDate: "2026-09-01", Rate: "0.030000"},
		},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "14400.00", PurchasedUSDT: "2000.0000"}, // avg 7.20
			{ID: 2, PeriodCode: "COST-202608", InvestedCNY: "7000.00", PurchasedUSDT: "1000.0000"},  // after 1000 out @ 7.20 -> (7200+7000)/2000 = 7.10
			{ID: 3, PeriodCode: "COST-202609", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},        // 0-buy month for direct spend
		},
		Batches: []OfframpBatch{
			{
				ID:                1,
				BatchCode:         "WD-20260710-01",
				WithdrawalDate:    "2026-07-10",
				RouteSource:       "GBP路",
				RouteType:         OfframpRouteToHKD,
				RecordStatus:      OfframpStatusCompleted,
				StartUSDT:         "1000.0000",
				CostPeriodCode:    "COST-202607",
				WiseArrivalAmount: strPtr("7800.0000"),
				WiseFee:           strPtr("0.0000"),
			},
			{
				ID:                2,
				BatchCode:         "WD-20260805-01",
				WithdrawalDate:    "2026-08-05",
				RouteSource:       "GBP路",
				RouteType:         OfframpRouteToHKD,
				RecordStatus:      OfframpStatusHKDOnly,
				StartUSDT:         "500.0000",
				CostPeriodCode:    "COST-202608",
				WiseArrivalAmount: strPtr("3900.0000"),
				WiseFee:           strPtr("10.0000"), // net HKD arrival = 3890.00
			},
			{
				ID:             3,
				BatchCode:      "WD-20260820-01",
				WithdrawalDate: "2026-08-20",
				RouteSource:    "EUR路",
				RouteType:      OfframpRouteToHKD,
				RecordStatus:   OfframpStatusInTransit,
				StartUSDT:      "200.0000",
				CostPeriodCode: "COST-202608",
			},
			{
				ID:             4,
				BatchCode:      "WD-20260821-VOID",
				WithdrawalDate: "2026-08-21",
				RouteSource:    "ether.fi",
				RouteType:      OfframpRouteDirectCardCNY,
				RecordStatus:   OfframpStatusVoid,
				StartUSDT:      "500.0000",
				CostPeriodCode: "COST-202608",
			},
		},
		HKDUsages: []OfframpHKDUsage{
			// Pinned multi-batch split (like HK-0015): gross 1000.00 on HSBC (0.4% -> TRUNC(4.00)=4.00, net=996.00)
			// Split: 800.00 from batch 1 + 196.00 from batch 2
			{
				ID:              1,
				SeqNo:           1,
				EntryMode:       OfframpEntryPinned,
				PeriodInput:     "2026-08",
				UsageType:       OfframpHKDCardSpend,
				ChannelCode:     "HSBC",
				UsedHKD:         strPtr("1000.00"),
				SpendCNY:        strPtr("900.00"),
				PinnedBatchCode: "WD-20260710-01",
				PinnedSplits: []OfframpHKDPinnedSplit{
					{ID: 1, UsageID: 1, BatchCode: "WD-20260710-01", AllocatedHKD: "800.00", SortOrder: 1},
					{ID: 2, UsageID: 1, BatchCode: "WD-20260805-01", AllocatedHKD: "196.00", SortOrder: 2},
				},
			},
			// Auto FIFO: FX 8000.00 HKD -> spans remaining 7000.00 of batch 1 + 1000.00 of batch 2
			{
				ID:            2,
				SeqNo:         2,
				EntryMode:     OfframpEntryAuto,
				PeriodInput:   "2026-08-15",
				UsageType:     OfframpHKDFXToCNY,
				UsedHKD:       strPtr("8000.00"),
				FXReceivedCNY: strPtr("7200.00"),
			},
			// Pending audit: must NOT deduct pool or affect P&L, must generate alert
			{
				ID:              3,
				SeqNo:           3,
				EntryMode:       OfframpEntryPendingAudit,
				PeriodInput:     "",
				UsageType:       OfframpHKDFXToCNY,
				UsedHKD:         strPtr("500.00"),
				PinnedBatchCode: "WD-20260805-01",
				AuditNote:       "待核实是否重复",
			},
			// Planned FX: must NOT deduct pool, must NOT count as alert
			{
				ID:          4,
				SeqNo:       4,
				EntryMode:   OfframpEntryAuto,
				PeriodInput: "2026-08-25",
				UsageType:   OfframpHKDPlannedFX,
				UsedHKD:     strPtr("1000.00"),
			},
		},
		USDTUsages: []OfframpUSDTUsage{
			// Direct spend in 2026-09: priced at 2026-08 ending avg (7.10 CNY/USDT)
			// Gross 100.333 * 0.03 = 3.00999 -> TRUNC to 2 = 3.00 -> net = 97.333
			// Net cost = 97.333 * 7.10 = 691.0643 -> 691.06; spend = 680.00 -> diff = -11.06
			{
				ID:          1,
				SeqNo:       1,
				PeriodInput: "2026-09",
				ChannelCode: "ether.fi",
				SpendCNY:    "680.00",
				GrossUSDC:   "100.333",
			},
		},
		Reconciliations: []OfframpCashbackReconciliation{
			{
				ID:                  1,
				ChannelCode:         "ether.fi",
				ReconcileDate:       "2026-09-15",
				AppTotalCashbackUSD: "100.00",
				RedeemedUSDC:        "80.00",
				UnredeemedUSD:       "15.00",
				RedeemedTokenQty:    strPtr("100.0000"),
			},
			{
				ID:                  2,
				ChannelCode:         "ether.fi",
				ReconcileDate:       "2026-10-15",
				AppTotalCashbackUSD: "150.00",
				RedeemedUSDC:        "120.00",
				UnredeemedUSD:       "22.50",
				RedeemedTokenQty:    strPtr("150.0000"),
			},
		},
	}

	ws := ComputeOfframpWorkspace(raw)

	// 1. Strict cost conservation must be EXACT 0.000000!
	if ws.Overview.ConservationDiffCNY != "0.000000" || !ws.Overview.ConservationBalanced {
		t.Fatalf("expected conservation diff 0.000000, got %s (balanced=%v)", ws.Overview.ConservationDiffCNY, ws.Overview.ConservationBalanced)
	}

	// 2. Cost periods: check moving weighted average and previous-month pricing for direct spend
	if len(ws.CostPeriods) != 3 {
		t.Fatalf("expected 3 cost periods, got %d", len(ws.CostPeriods))
	}
	if ws.CostPeriods[0].EndingAvgCost == nil || *ws.CostPeriods[0].EndingAvgCost != "7.200000" {
		t.Fatalf("expected COST-202607 ending avg 7.200000, got %v", ws.CostPeriods[0].EndingAvgCost)
	}
	if ws.CostPeriods[1].EndingAvgCost == nil || *ws.CostPeriods[1].EndingAvgCost != "7.100000" {
		t.Fatalf("expected COST-202608 ending avg 7.100000, got %v", ws.CostPeriods[1].EndingAvgCost)
	}
	// COST-202608 ending qty = 2000 - 1000 + 1000 - 500 - 200 = 1300
	if ws.CostPeriods[1].EndingUSDT == nil || *ws.CostPeriods[1].EndingUSDT != "1300.00" {
		t.Fatalf("expected COST-202608 ending USDT 1300.00, got %v", ws.CostPeriods[1].EndingUSDT)
	}
	// COST-202609 direct spend deducted 97.333 -> ending = 1202.667
	if ws.CostPeriods[2].EndingUSDT == nil || *ws.CostPeriods[2].EndingUSDT != "1202.667" {
		t.Fatalf("expected COST-202609 ending USDT 1202.667, got %v", ws.CostPeriods[2].EndingUSDT)
	}

	// 3. USDT usage check: TRUNC cashback & previous month pricing & negative loss ratio
	u0 := ws.USDTUsages[0]
	if u0.CheckStatus != "OK" {
		t.Fatalf("expected US-0001 OK, got %q", u0.CheckStatus)
	}
	if u0.CashbackUSDC == nil || *u0.CashbackUSDC != "3.00" {
		t.Fatalf("expected cashback 3.00, got %v", u0.CashbackUSDC)
	}
	if u0.NetUSDC == nil || *u0.NetUSDC != "97.333" {
		t.Fatalf("expected net USDC 97.333, got %v", u0.NetUSDC)
	}
	if u0.PrevMonthUnitCost == nil || *u0.PrevMonthUnitCost != "7.100000" {
		t.Fatalf("expected prev month unit cost 7.100000, got %v", u0.PrevMonthUnitCost)
	}
	if u0.CostDiffCNY == nil || *u0.CostDiffCNY != "-11.06" {
		t.Fatalf("expected cost diff -11.06, got %v", u0.CostDiffCNY)
	}
	if u0.CostDiffPct == nil || (*u0.CostDiffPct)[0] != '-' {
		t.Fatalf("expected negative costDiffPct on loss, got %v", u0.CostDiffPct)
	}

	// 4. HKD pinned multi-batch split + FIFO cross-batch split + unified negative loss ratio
	hk1 := ws.HKDUsages[0]
	if hk1.CheckStatus != "OK" || hk1.SplitCount != 2 {
		t.Fatalf("expected HK-0001 OK with 2 pinned splits, got status=%q splits=%d", hk1.CheckStatus, hk1.SplitCount)
	}
	if hk1.CostDiffPct == nil || (*hk1.CostDiffPct)[0] != '-' {
		t.Fatalf("expected unified negative costDiffPct for HKD loss, got %v", hk1.CostDiffPct)
	}

	hk2 := ws.HKDUsages[1]
	if hk2.CheckStatus != "OK" || hk2.SplitCount != 2 {
		t.Fatalf("expected HK-0002 OK spanning 2 FIFO batches, got status=%q splits=%d", hk2.CheckStatus, hk2.SplitCount)
	}

	// Batch 1 should be fully closed (7800 = 800 pinned + 7000 FIFO)
	b1 := ws.Batches[0]
	if b1.ClosureStatus != "已闭环" || b1.ActualCombinedRate == nil {
		t.Fatalf("expected batch 1 已闭环 with combined rate, got status=%q rate=%v", b1.ClosureStatus, b1.ActualCombinedRate)
	}
	// Batch 2 should have remaining HKD = 3890 - 196 - 1000 = 2694.00 and checkStatus "换汇待核" (from HK-0003)
	b2 := ws.Batches[1]
	if b2.RemainingHKD == nil || *b2.RemainingHKD != "2694.00" {
		t.Fatalf("expected batch 2 remaining 2694.00, got %v", b2.RemainingHKD)
	}
	if b2.CheckStatus != "换汇待核" {
		t.Fatalf("expected batch 2 checkStatus 换汇待核, got %q", b2.CheckStatus)
	}

	// 5. FX loss allowance: 2 valid buy months * 200 = 400.00
	if ws.Overview.ValidBuyMonths != 2 || ws.Overview.TotalAllowanceCNY != "400.00" {
		t.Fatalf("expected 2 valid buy months & 400.00 allowance, got %d / %s", ws.Overview.ValidBuyMonths, ws.Overview.TotalAllowanceCNY)
	}
	// Pending alerts: only HK-0003 pending_audit (planned_fx does not alert; batch 换汇待核 is not double-counted per Excel 汇总!K23)
	if ws.Overview.PendingAlertCount != 1 {
		t.Fatalf("expected 1 pending alert, got %d (%+v)", ws.Overview.PendingAlertCount, ws.Overview.Alerts)
	}

	// 6. Cashback reconciliation baseline delta
	if len(ws.Reconciliations) != 2 {
		t.Fatalf("expected 2 reconciliations, got %d", len(ws.Reconciliations))
	}
	if ws.Reconciliations[0].DiffUSD != "5.00" || ws.Reconciliations[0].DiffFromBaselineUSD != "0.00" {
		t.Fatalf("unexpected recon[0]: %+v", ws.Reconciliations[0])
	}
	if ws.Reconciliations[1].DiffUSD != "7.50" || ws.Reconciliations[1].DiffFromBaselineUSD != "2.50" {
		t.Fatalf("unexpected recon[1]: %+v", ws.Reconciliations[1])
	}
}

func TestComputeOfframpWorkspace_MidMonthCashbackChangeEnforcement(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		Channels: []OfframpChannel{
			{ID: 1, Code: "ether.fi", Name: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC"},
		},
		CashbackRules: []OfframpCashbackRule{
			{ID: 1, ChannelCode: "ether.fi", EffectiveDate: "2026-09-01", Rate: "0.030000"},
			{ID: 2, ChannelCode: "ether.fi", EffectiveDate: "2026-10-15", Rate: "0.020000"}, // mid-month change!
		},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202609", InvestedCNY: "7000.00", PurchasedUSDT: "1000.0000"},
			{ID: 2, PeriodCode: "COST-202610", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
		},
		USDTUsages: []OfframpUSDTUsage{
			{ID: 1, SeqNo: 1, PeriodInput: "2026-10", ChannelCode: "ether.fi", SpendCNY: "500.00", GrossUSDC: "70.000"},
		},
	}

	ws := ComputeOfframpWorkspace(raw)
	if ws.USDTUsages[0].CheckStatus != "月中变更，请按日期分段" {
		t.Fatalf("expected mid-month split warning, got %q", ws.USDTUsages[0].CheckStatus)
	}

	// Splitting into two dated rows must succeed!
	raw.USDTUsages = []OfframpUSDTUsage{
		{ID: 1, SeqNo: 1, PeriodInput: "2026-10-10", ChannelCode: "ether.fi", SpendCNY: "200.00", GrossUSDC: "30.000"},
		{ID: 2, SeqNo: 2, PeriodInput: "2026-10-20", ChannelCode: "ether.fi", SpendCNY: "300.00", GrossUSDC: "40.000"},
	}
	ws2 := ComputeOfframpWorkspace(raw)
	if ws2.USDTUsages[0].CheckStatus != "OK" || *ws2.USDTUsages[0].AppliedCashbackRate != "0.0300" {
		t.Fatalf("expected first half OK @ 3%%, got %+v", ws2.USDTUsages[0])
	}
	if ws2.USDTUsages[1].CheckStatus != "OK" || *ws2.USDTUsages[1].AppliedCashbackRate != "0.0200" {
		t.Fatalf("expected second half OK @ 2%%, got %+v", ws2.USDTUsages[1])
	}
	if ws2.Overview.ConservationDiffCNY != "0.000000" {
		t.Fatalf("expected conservation diff 0.000000, got %s", ws2.Overview.ConservationDiffCNY)
	}
}
