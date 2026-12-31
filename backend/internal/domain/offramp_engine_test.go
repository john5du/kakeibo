package domain

import (
	"math/big"
	"reflect"
	"testing"
	"time"
)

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

func TestComputeOfframpWorkspace_FIFONeverBorrowsFutureBatch(t *testing.T) {
	base := func(withFutureBatch bool) OfframpRawData {
		batches := []OfframpBatch{
			{
				ID:                1,
				BatchCode:         "WD-20261001-01",
				WithdrawalDate:    "2026-10-01",
				RouteSource:       "GBP路",
				RouteType:         OfframpRouteToHKD,
				RecordStatus:      OfframpStatusHKDOnly,
				StartUSDT:         "10.0000",
				CostPeriodCode:    "COST-202610",
				WiseArrivalAmount: strPtr("77.9950"),
				WiseFee:           strPtr("0.0000"),
			},
		}
		if withFutureBatch {
			batches = append(batches, OfframpBatch{
				ID:                2,
				BatchCode:         "WD-20261003-01",
				WithdrawalDate:    "2026-10-03",
				RouteSource:       "GBP路",
				RouteType:         OfframpRouteToHKD,
				RecordStatus:      OfframpStatusHKDOnly,
				StartUSDT:         "10.0000",
				CostPeriodCode:    "COST-202610",
				WiseArrivalAmount: strPtr("100.0000"),
				WiseFee:           strPtr("0.0000"),
			})
		}
		return OfframpRawData{
			Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
			CostPeriods: []OfframpCostPeriod{
				{ID: 1, PeriodCode: "COST-202610", InvestedCNY: "140.00", PurchasedUSDT: "20.0000"},
			},
			Batches: batches,
			HKDUsages: []OfframpHKDUsage{
				{
					ID:            1,
					SeqNo:         1,
					EntryMode:     OfframpEntryAuto,
					PeriodInput:   "2026-10-02",
					UsageType:     OfframpHKDFXToCNY,
					UsedHKD:       strPtr("78.00"),
					FXReceivedCNY: strPtr("70.00"),
				},
			},
		}
	}

	for _, withFuture := range []bool{true, false} {
		ws := ComputeOfframpWorkspace(base(withFuture))
		if ws.HKDUsages[0].CheckStatus != "当日池余额不足" {
			t.Fatalf("withFuture=%v: expected 当日池余额不足, got %q", withFuture, ws.HKDUsages[0].CheckStatus)
		}
		if len(ws.Allocations) != 0 {
			t.Fatalf("withFuture=%v: expected 0 allocations, got %d (%+v)", withFuture, len(ws.Allocations), ws.Allocations)
		}
		if withFuture && (ws.Batches[1].RemainingHKD == nil || *ws.Batches[1].RemainingHKD != "100.00") {
			t.Fatalf("future batch should remain untouched at 100.00, got %v", ws.Batches[1].RemainingHKD)
		}
		if ws.Overview.ConservationDiffCNY != "0.000000" || !ws.Overview.ConservationBalanced {
			t.Fatalf("withFuture=%v: expected balanced conservation 0.000000, got %s", withFuture, ws.Overview.ConservationDiffCNY)
		}
	}
}

func TestComputeOfframpWorkspace_FourDecimalHKDPoolConservation(t *testing.T) {
	batches := make([]OfframpBatch, 0, 20)
	for i := 1; i <= 20; i++ {
		batches = append(batches, OfframpBatch{
			ID:                int64(i),
			BatchCode:         "WD-20261001-" + string(rune('A'+i-1)),
			WithdrawalDate:    "2026-10-01",
			RouteSource:       "GBP路",
			RouteType:         OfframpRouteToHKD,
			RecordStatus:      OfframpStatusHKDOnly,
			StartUSDT:         "10.0000",
			CostPeriodCode:    "COST-202610",
			WiseArrivalAmount: strPtr("78.0004"),
			WiseFee:           strPtr("0.0000"),
		})
	}
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202610", InvestedCNY: "1400.00", PurchasedUSDT: "200.0000"},
		},
		Batches: batches,
	}

	ws := ComputeOfframpWorkspace(raw)
	if ws.Overview.HKDPoolRemainingCost != "1400.00" {
		t.Fatalf("expected HKD pool remaining cost 1400.00, got %s", ws.Overview.HKDPoolRemainingCost)
	}
	if ws.Overview.ConservationDiffCNY != "0.000000" || !ws.Overview.ConservationBalanced {
		t.Fatalf("expected exact 0.000000 conservation, got diff=%s balanced=%v", ws.Overview.ConservationDiffCNY, ws.Overview.ConservationBalanced)
	}
	if ws.Overview.PendingAlertCount != 0 {
		t.Fatalf("expected 0 alerts, got %+v", ws.Overview.Alerts)
	}
	if ws.Batches[0].HKDArrivalAmount == nil || *ws.Batches[0].HKDArrivalAmount != "78.0004" {
		t.Fatalf("expected 4-decimal arrival preserved, got %v", ws.Batches[0].HKDArrivalAmount)
	}
}

func TestComputeOfframpWorkspace_FailedPinnedSplitReleasesAllBatches(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202610", InvestedCNY: "140.00", PurchasedUSDT: "20.0000"},
		},
		Batches: []OfframpBatch{
			{
				ID:                1,
				BatchCode:         "WD-A",
				WithdrawalDate:    "2026-10-01",
				RouteSource:       "GBP路",
				RouteType:         OfframpRouteToHKD,
				RecordStatus:      OfframpStatusHKDOnly,
				StartUSDT:         "10.0000",
				CostPeriodCode:    "COST-202610",
				WiseArrivalAmount: strPtr("78.0000"),
			},
			{
				ID:                2,
				BatchCode:         "WD-B",
				WithdrawalDate:    "2026-10-02",
				RouteSource:       "GBP路",
				RouteType:         OfframpRouteToHKD,
				RecordStatus:      OfframpStatusHKDOnly,
				StartUSDT:         "10.0000",
				CostPeriodCode:    "COST-202610",
				WiseArrivalAmount: strPtr("40.0000"),
			},
		},
		HKDUsages: []OfframpHKDUsage{
			// Invalid pinned split: A=30, B=50 (B only has 40 -> whole split fails)
			{
				ID:              1,
				SeqNo:           1,
				EntryMode:       OfframpEntryPinned,
				PeriodInput:     "2026-10-05",
				UsageType:       OfframpHKDFXToCNY,
				UsedHKD:         strPtr("80.00"),
				FXReceivedCNY:   strPtr("72.00"),
				PinnedBatchCode: "WD-A",
				PinnedSplits: []OfframpHKDPinnedSplit{
					{ID: 1, UsageID: 1, BatchCode: "WD-A", AllocatedHKD: "30.00", SortOrder: 1},
					{ID: 2, UsageID: 1, BatchCode: "WD-B", AllocatedHKD: "50.00", SortOrder: 2},
				},
			},
			// Subsequent auto FIFO of 70 must succeed using full 78 of batch A
			{
				ID:            2,
				SeqNo:         2,
				EntryMode:     OfframpEntryAuto,
				PeriodInput:   "2026-10-06",
				UsageType:     OfframpHKDFXToCNY,
				UsedHKD:       strPtr("70.00"),
				FXReceivedCNY: strPtr("63.00"),
			},
		},
	}

	ws := ComputeOfframpWorkspace(raw)
	if ws.HKDUsages[0].CheckStatus != "补充批余额不足" {
		t.Fatalf("expected failed pinned split status 补充批余额不足, got %q", ws.HKDUsages[0].CheckStatus)
	}
	if ws.HKDUsages[1].CheckStatus != "OK" {
		t.Fatalf("expected auto FIFO usage OK after failed split released reservations, got %q", ws.HKDUsages[1].CheckStatus)
	}
	if ws.Batches[0].PinnedReservedHKD != "0.00" || ws.Batches[0].FIFOAvailableHKD != "78.00" {
		t.Fatalf("expected batch A pinnedReserved=0.00 fifoAvailable=78.00, got %s / %s", ws.Batches[0].PinnedReservedHKD, ws.Batches[0].FIFOAvailableHKD)
	}
	if ws.Overview.HKDPoolRemainingHKD != "48.00" {
		t.Fatalf("expected pool remaining 48.00 HKD, got %s", ws.Overview.HKDPoolRemainingHKD)
	}
	if ws.Overview.ConservationDiffCNY != "0.000000" || !ws.Overview.ConservationBalanced {
		t.Fatalf("expected exact conservation 0.000000, got %s", ws.Overview.ConservationDiffCNY)
	}
}

func TestComputeOfframpWorkspace_RouteStatsIncludeEtherfiBatchesAndCustomDirectCards(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		Channels: []OfframpChannel{
			{ID: 1, Code: "ether.fi", Name: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC"},
			{ID: 2, Code: "RedotPay", Name: "RedotPay", UsageScope: OfframpScopeUSDT, Currency: "USDC"},
		},
		CashbackRules: []OfframpCashbackRule{
			{ID: 1, ChannelCode: "ether.fi", EffectiveDate: "2026-09-01", Rate: "0.000000"},
			{ID: 2, ChannelCode: "RedotPay", EffectiveDate: "2026-09-01", Rate: "0.000000"},
		},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202609", InvestedCNY: "700.00", PurchasedUSDT: "100.0000"},
			{ID: 2, PeriodCode: "COST-202610", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
		},
		Batches: []OfframpBatch{
			{
				ID:                1,
				BatchCode:         "WD-ETH-01",
				WithdrawalDate:    "2026-10-05",
				RouteSource:       "ether.fi",
				RouteType:         OfframpRouteDirectCNY,
				RecordStatus:      OfframpStatusCompleted,
				StartUSDT:         "10.0000",
				CostPeriodCode:    "COST-202610",
				WiseArrivalAmount: strPtr("72.0000"),
				WiseFee:           strPtr("0.0000"),
			},
		},
		USDTUsages: []OfframpUSDTUsage{
			{
				ID:          1,
				SeqNo:       1,
				PeriodInput: "2026-10",
				ChannelCode: "RedotPay",
				SpendCNY:    "210.00",
				GrossUSDC:   "30.000",
			},
		},
	}

	ws := ComputeOfframpWorkspace(raw)
	if ws.Overview.RealizedCNY != "282.00" {
		t.Fatalf("expected overview realizedCny 282.00, got %s", ws.Overview.RealizedCNY)
	}

	if len(ws.Overview.RouteStats) != 2 || ws.Overview.RouteStats[0].RouteSource != "ether.fi" || ws.Overview.RouteStats[1].RouteSource != "RedotPay" {
		t.Fatalf("expected only non-empty routes [ether.fi, RedotPay], got %+v", ws.Overview.RouteStats)
	}
	byRoute := make(map[string]OfframpRouteStat)
	sumRealized := mustParseRat("0")
	for _, st := range ws.Overview.RouteStats {
		byRoute[st.RouteSource] = st
		sumRealized = ratAdd(sumRealized, mustParseRat(st.RealizedCNY))
	}
	if byRoute["ether.fi"].Count != 1 || byRoute["ether.fi"].RealizedCNY != "72.00" {
		t.Fatalf("expected ether.fi route to include its direct_cny batch (1 / 72.00), got %+v", byRoute["ether.fi"])
	}
	if byRoute["RedotPay"].Count != 1 || byRoute["RedotPay"].RealizedCNY != "210.00" {
		t.Fatalf("expected custom direct-spend card RedotPay in its own route row (1 / 210.00), got %+v", byRoute["RedotPay"])
	}
	if FormatRatFixed(sumRealized, 2) != ws.Overview.RealizedCNY {
		t.Fatalf("routeStats realized sum (%s) != overview realized (%s)", FormatRatFixed(sumRealized, 2), ws.Overview.RealizedCNY)
	}
}

func TestComputeOfframpWorkspace_CostPeriodCarryOverAndManualCost(t *testing.T) {
	t.Run("ManualOutCostPartialOutflowAndDirectSpendUsesEndingAvg", func(t *testing.T) {
		raw := OfframpRawData{
			Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
			Channels: []OfframpChannel{
				{ID: 1, Code: "ether.fi", Name: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC"},
			},
			CashbackRules: []OfframpCashbackRule{
				{ID: 1, ChannelCode: "ether.fi", EffectiveDate: "2026-01-01", Rate: "0.000000"},
			},
			CostPeriods: []OfframpCostPeriod{
				// 1000 USDT for 7200 CNY (auto avg 7.20), manual out cost 7.00 for 500 USDT -> out cost 3500
				// Ending: 500 USDT, 3700 CNY -> ending avg 7.40
				{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "7200.00", PurchasedUSDT: "1000.0000", ManualOutCost: strPtr("7.000000")},
				// Month 2 direct spend 100 USDC must price at month 1 ending avg 7.40 -> cost 740.00
				{ID: 2, PeriodCode: "COST-202608", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
			},
			Batches: []OfframpBatch{
				{
					ID:                1,
					BatchCode:         "WD-MAN-01",
					WithdrawalDate:    "2026-07-10",
					RouteSource:       "GBP路",
					RouteType:         OfframpRouteDirectCNY,
					RecordStatus:      OfframpStatusCompleted,
					StartUSDT:         "500.0000",
					CostPeriodCode:    "COST-202607",
					WiseArrivalAmount: strPtr("3550.0000"),
					WiseFee:           strPtr("0.0000"),
				},
			},
			USDTUsages: []OfframpUSDTUsage{
				{ID: 1, SeqNo: 1, PeriodInput: "2026-08", ChannelCode: "ether.fi", SpendCNY: "730.00", GrossUSDC: "100.000"},
			},
		}

		ws := ComputeOfframpWorkspace(raw)
		if ws.CostPeriods[0].CheckStatus != "OK" || ws.CostPeriods[1].CheckStatus != "OK" {
			t.Fatalf("expected both cost periods OK, got %q / %q", ws.CostPeriods[0].CheckStatus, ws.CostPeriods[1].CheckStatus)
		}
		if ws.CostPeriods[0].BatchOutCostCNY == nil || *ws.CostPeriods[0].BatchOutCostCNY != "3500.00" {
			t.Fatalf("expected manual batchOutCost 3500.00, got %v", ws.CostPeriods[0].BatchOutCostCNY)
		}
		if ws.CostPeriods[0].EndingAvgCost == nil || *ws.CostPeriods[0].EndingAvgCost != "7.400000" {
			t.Fatalf("expected period 1 ending avg 7.400000, got %v", ws.CostPeriods[0].EndingAvgCost)
		}
		if ws.Batches[0].AppliedUnitCost == nil || *ws.Batches[0].AppliedUnitCost != "7.000000" {
			t.Fatalf("expected batch appliedUnitCost 7.000000, got %v", ws.Batches[0].AppliedUnitCost)
		}
		if ws.USDTUsages[0].PrevMonthUnitCost == nil || *ws.USDTUsages[0].PrevMonthUnitCost != "7.400000" {
			t.Fatalf("expected direct spend priced at ending avg 7.400000, got %v", ws.USDTUsages[0].PrevMonthUnitCost)
		}
		if ws.USDTUsages[0].NetCostCNY == nil || *ws.USDTUsages[0].NetCostCNY != "740.00" {
			t.Fatalf("expected direct spend netCost 740.00, got %v", ws.USDTUsages[0].NetCostCNY)
		}
		if ws.Overview.HoldingUSDT != "400.00" || ws.Overview.HoldingCostCNY != "2960.00" {
			t.Fatalf("expected holding 400.00 USDT / 2960.00 CNY, got %s / %s", ws.Overview.HoldingUSDT, ws.Overview.HoldingCostCNY)
		}
		if ws.Overview.ConservationDiffCNY != "0.000000" || !ws.Overview.ConservationBalanced {
			t.Fatalf("expected conservation 0.000000, got %s (balanced=%v)", ws.Overview.ConservationDiffCNY, ws.Overview.ConservationBalanced)
		}
	})

	t.Run("ClearInventoryRejectsManualCostAndBlocksNextPeriod", func(t *testing.T) {
		raw := OfframpRawData{
			Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
			CostPeriods: []OfframpCostPeriod{
				{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "7200.00", PurchasedUSDT: "1000.0000", ManualOutCost: strPtr("7.000000")},
				{ID: 2, PeriodCode: "COST-202608", InvestedCNY: "700.00", PurchasedUSDT: "100.0000"},
			},
			Batches: []OfframpBatch{
				{
					ID:                1,
					BatchCode:         "WD-CLR-01",
					WithdrawalDate:    "2026-07-10",
					RouteSource:       "GBP路",
					RouteType:         OfframpRouteDirectCNY,
					RecordStatus:      OfframpStatusCompleted,
					StartUSDT:         "1000.0000",
					CostPeriodCode:    "COST-202607",
					WiseArrivalAmount: strPtr("7100.0000"),
				},
			},
		}

		ws := ComputeOfframpWorkspace(raw)
		if ws.CostPeriods[0].CheckStatus != "库存清空需结清成本，请清空手动值采用自动成本" {
			t.Fatalf("unexpected period 1 status: %q", ws.CostPeriods[0].CheckStatus)
		}
		if ws.CostPeriods[1].CheckStatus != "前期成本未结转，请先处理前期" {
			t.Fatalf("unexpected period 2 cascading status: %q", ws.CostPeriods[1].CheckStatus)
		}
		if ws.Batches[0].PoolCheckStatus != "请核成本期次" {
			t.Fatalf("expected batch poolCheck 请核成本期次, got %q", ws.Batches[0].PoolCheckStatus)
		}

		// Clearing manualOutCost should cleanly zero out inventory and balance conservation.
		raw.CostPeriods[0].ManualOutCost = nil
		ws2 := ComputeOfframpWorkspace(raw)
		if ws2.CostPeriods[0].CheckStatus != "OK" || ws2.CostPeriods[1].CheckStatus != "OK" {
			t.Fatalf("expected both periods OK after removing manual cost, got %q / %q", ws2.CostPeriods[0].CheckStatus, ws2.CostPeriods[1].CheckStatus)
		}
		if ws2.CostPeriods[0].EndingUSDT == nil || *ws2.CostPeriods[0].EndingUSDT != "0.00" ||
			ws2.CostPeriods[0].EndingCostCNY == nil || *ws2.CostPeriods[0].EndingCostCNY != "0.00" ||
			ws2.CostPeriods[0].EndingAvgCost != nil {
			t.Fatalf("expected zeroed ending inventory and nil endingAvgCost, got usdt=%v cost=%v avg=%v",
				ws2.CostPeriods[0].EndingUSDT, ws2.CostPeriods[0].EndingCostCNY, ws2.CostPeriods[0].EndingAvgCost)
		}
		if ws2.Overview.ConservationDiffCNY != "0.000000" || !ws2.Overview.ConservationBalanced {
			t.Fatalf("expected exact conservation, got %s", ws2.Overview.ConservationDiffCNY)
		}
	})

	t.Run("CostPeriodAndDirectSpendGuardrails", func(t *testing.T) {
		cases := []struct {
			name       string
			raw        OfframpRawData
			wantPeriod string
			wantDirect string
			wantUsage  string
		}{
			{
				name: "NegativeInvested",
				raw: OfframpRawData{
					CostPeriods: []OfframpCostPeriod{{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "-10.00", PurchasedUSDT: "10.0000"}},
				},
				wantPeriod: "投入CNY需为非负数",
			},
			{
				name: "NegativePurchased",
				raw: OfframpRawData{
					CostPeriods: []OfframpCostPeriod{{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "10.00", PurchasedUSDT: "-1.0000"}},
				},
				wantPeriod: "入池USDT需为非负数",
			},
			{
				name: "NonPositiveManualCost",
				raw: OfframpRawData{
					CostPeriods: []OfframpCostPeriod{{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "70.00", PurchasedUSDT: "10.0000", ManualOutCost: strPtr("0")}},
				},
				wantPeriod: "手动成本需为正数或留空",
			},
			{
				name: "BatchOutExceedsAvailableUSDT",
				raw: OfframpRawData{
					CostPeriods: []OfframpCostPeriod{{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "70.00", PurchasedUSDT: "10.0000"}},
					Batches: []OfframpBatch{{
						ID: 1, BatchCode: "WD-OVER", WithdrawalDate: "2026-07-01",
						RouteType: OfframpRouteDirectCNY, RecordStatus: OfframpStatusCompleted,
						StartUSDT: "15.0000", CostPeriodCode: "COST-202607", WiseArrivalAmount: strPtr("100.00"),
					}},
				},
				wantPeriod: "转出数量超过原池可用USDT",
			},
			{
				name: "ZeroInventoryWithResidualCost",
				raw: OfframpRawData{
					CostPeriods: []OfframpCostPeriod{{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "50.00", PurchasedUSDT: "0.0000"}},
				},
				wantPeriod: "无库存仍有成本，请核实投入或转出",
			},
			{
				name: "ManualCostExceedsAvailableCost",
				raw: OfframpRawData{
					CostPeriods: []OfframpCostPeriod{{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "70.00", PurchasedUSDT: "10.0000", ManualOutCost: strPtr("15.000000")}},
					Batches: []OfframpBatch{{
						ID: 1, BatchCode: "WD-HI", WithdrawalDate: "2026-07-01",
						RouteType: OfframpRouteDirectCNY, RecordStatus: OfframpStatusCompleted,
						StartUSDT: "5.0000", CostPeriodCode: "COST-202607", WiseArrivalAmount: strPtr("35.00"),
					}},
				},
				wantPeriod: "手动转出成本超过可用总成本",
			},
			{
				name: "DirectSpendMissingPrevMonth",
				raw: OfframpRawData{
					Channels:      []OfframpChannel{{ID: 1, Code: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC"}},
					CashbackRules: []OfframpCashbackRule{{ID: 1, ChannelCode: "ether.fi", EffectiveDate: "2026-01-01", Rate: "0.00"}},
					CostPeriods: []OfframpCostPeriod{
						{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "700.00", PurchasedUSDT: "100.0000"},
						// Skips COST-202608!
						{ID: 2, PeriodCode: "COST-202609", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
					},
					USDTUsages: []OfframpUSDTUsage{{ID: 1, SeqNo: 1, PeriodInput: "2026-09", ChannelCode: "ether.fi", SpendCNY: "70.00", GrossUSDC: "10.000"}},
				},
				wantPeriod: "请补上月成本期次",
				wantDirect: "请补上月成本期次",
				wantUsage:  "请补上月成本期次",
			},
			{
				name: "DirectSpendExceedsPoolUSDT",
				raw: OfframpRawData{
					Channels:      []OfframpChannel{{ID: 1, Code: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC"}},
					CashbackRules: []OfframpCashbackRule{{ID: 1, ChannelCode: "ether.fi", EffectiveDate: "2026-01-01", Rate: "0.00"}},
					CostPeriods: []OfframpCostPeriod{
						{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "70.00", PurchasedUSDT: "10.0000"},
						{ID: 2, PeriodCode: "COST-202608", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
					},
					USDTUsages: []OfframpUSDTUsage{{ID: 1, SeqNo: 1, PeriodInput: "2026-08", ChannelCode: "ether.fi", SpendCNY: "140.00", GrossUSDC: "20.000"}},
				},
				wantPeriod: "当月原池余额不足",
				wantDirect: "当月原池余额不足",
				wantUsage:  "当月原池余额不足",
			},
			{
				name: "DirectSpendExceedsAvailableCost",
				raw: OfframpRawData{
					Channels:      []OfframpChannel{{ID: 1, Code: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC"}},
					CashbackRules: []OfframpCashbackRule{{ID: 1, ChannelCode: "ether.fi", EffectiveDate: "2026-01-01", Rate: "0.00"}},
					CostPeriods: []OfframpCostPeriod{
						// Prev month avg = 8.00
						{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "80.00", PurchasedUSDT: "10.0000"},
						// Month 2 buys cheaper (10 USDT for 60 -> avail 20 USDT, 140 CNY), direct spends 19 USDT @ 8.00 = 152 > 140!
						{ID: 2, PeriodCode: "COST-202608", InvestedCNY: "60.00", PurchasedUSDT: "10.0000"},
					},
					USDTUsages: []OfframpUSDTUsage{{ID: 1, SeqNo: 1, PeriodInput: "2026-08", ChannelCode: "ether.fi", SpendCNY: "130.00", GrossUSDC: "19.000"}},
				},
				wantPeriod: "当月原池成本不足",
				wantDirect: "当月原池成本不足",
				wantUsage:  "当月原池成本不足",
			},
			{
				name: "DirectSpendClearsInventoryWithCostMismatch",
				raw: OfframpRawData{
					Channels:      []OfframpChannel{{ID: 1, Code: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC"}},
					CashbackRules: []OfframpCashbackRule{{ID: 1, ChannelCode: "ether.fi", EffectiveDate: "2026-01-01", Rate: "0.00"}},
					CostPeriods: []OfframpCostPeriod{
						// Prev month avg = 7.00
						{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "70.00", PurchasedUSDT: "10.0000"},
						// Month 2 buys more expensive (10 USDT for 80 -> avail 20 USDT, 150 CNY), direct spends all 20 @ 7.00 = 140 != 150!
						{ID: 2, PeriodCode: "COST-202608", InvestedCNY: "80.00", PurchasedUSDT: "10.0000"},
					},
					USDTUsages: []OfframpUSDTUsage{{ID: 1, SeqNo: 1, PeriodInput: "2026-08", ChannelCode: "ether.fi", SpendCNY: "145.00", GrossUSDC: "20.000"}},
				},
				wantPeriod: "清空库存请核成本",
				wantDirect: "清空库存请核成本",
				wantUsage:  "清空库存请核成本",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				ws := ComputeOfframpWorkspace(tc.raw)
				last := ws.CostPeriods[len(ws.CostPeriods)-1]
				if last.CheckStatus != tc.wantPeriod {
					t.Fatalf("expected period checkStatus %q, got %q", tc.wantPeriod, last.CheckStatus)
				}
				if tc.wantDirect != "" && last.DirectCheckStatus != tc.wantDirect {
					t.Fatalf("expected directCheckStatus %q, got %q", tc.wantDirect, last.DirectCheckStatus)
				}
				if tc.wantUsage != "" && ws.USDTUsages[0].CheckStatus != tc.wantUsage {
					t.Fatalf("expected usage checkStatus %q, got %q", tc.wantUsage, ws.USDTUsages[0].CheckStatus)
				}
			})
		}
	})
}

func TestComputeOfframpWorkspace_USDTDirectSpendValidationAndLockedRate(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		Channels: []OfframpChannel{
			{ID: 1, Code: "ZA", UsageScope: OfframpScopeHKD, Currency: "HKD"},
			{ID: 2, Code: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC"},
			{ID: 3, Code: "NoRuleCard", UsageScope: OfframpScopeUSDT, Currency: "USDC"},
		},
		CashbackRules: []OfframpCashbackRule{
			{ID: 1, ChannelCode: "ether.fi", EffectiveDate: "2026-09-01", Rate: "0.030000"},
			{ID: 2, ChannelCode: "ether.fi", EffectiveDate: "2026-10-15", Rate: "0.020000"},
		},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202608", InvestedCNY: "7000.00", PurchasedUSDT: "1000.0000"},
			{ID: 2, PeriodCode: "COST-202609", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
			{ID: 3, PeriodCode: "COST-202610", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
		},
		USDTUsages: []OfframpUSDTUsage{
			{ID: 1, SeqNo: 1, PeriodInput: "bad-date", ChannelCode: "ether.fi", SpendCNY: "100.00", GrossUSDC: "15.000"},
			{ID: 2, SeqNo: 2, PeriodInput: "2026-09", ChannelCode: "ZA", SpendCNY: "100.00", GrossUSDC: "15.000"},
			{ID: 3, SeqNo: 3, PeriodInput: "2026-09", ChannelCode: "ether.fi", SpendCNY: "0.00", GrossUSDC: "15.000"},
			{ID: 4, SeqNo: 4, PeriodInput: "2026-09", ChannelCode: "ether.fi", SpendCNY: "100.00", GrossUSDC: "15.1234"},
			{ID: 5, SeqNo: 5, PeriodInput: "2026-09", ChannelCode: "NoRuleCard", SpendCNY: "100.00", GrossUSDC: "15.000"},
			// Locked cashback rate overrides mid-month change restriction for month-only input!
			{ID: 6, SeqNo: 6, PeriodInput: "2026-10", ChannelCode: "ether.fi", SpendCNY: "200.00", GrossUSDC: "30.000", LockedCashbackRate: strPtr("0.0250")},
			// Two rows in same month+tier (2026-09, tier 1) -> 同月同档请合并
			{ID: 7, SeqNo: 7, PeriodInput: "2026-09-05", ChannelCode: "ether.fi", SpendCNY: "100.00", GrossUSDC: "15.000"},
			{ID: 8, SeqNo: 8, PeriodInput: "2026-09-10", ChannelCode: "ether.fi", SpendCNY: "100.00", GrossUSDC: "15.000"},
			// Missing consume month cost period (2026-11)
			{ID: 9, SeqNo: 9, PeriodInput: "2026-11", ChannelCode: "ether.fi", SpendCNY: "100.00", GrossUSDC: "15.000"},
			// Before earliest rule on a channel that has rules (ether.fi starts 2026-09-01)
			{ID: 10, SeqNo: 10, PeriodInput: "2026-08", ChannelCode: "ether.fi", SpendCNY: "100.00", GrossUSDC: "15.000"},
		},
	}

	ws := ComputeOfframpWorkspace(raw)
	want := []string{
		"请填月份或日期",
		"请核对渠道",
		"请填消费和扣除金额",
		"毛扣最多三位小数",
		"OK",
		"OK",
		"同月同档请合并",
		"同月同档请合并",
		"请补消费月成本期次",
		"请核对返现率",
	}
	for i, w := range want {
		if ws.USDTUsages[i].CheckStatus != w {
			t.Fatalf("usage[%d] (SeqNo=%d): expected %q, got %q", i, ws.USDTUsages[i].SeqNo, w, ws.USDTUsages[i].CheckStatus)
		}
	}
	if ws.USDTUsages[4].AppliedCashbackRate == nil || *ws.USDTUsages[4].AppliedCashbackRate != "0.0000" {
		t.Fatalf("expected default 0.0000 cashback rate on NoRuleCard, got %v", ws.USDTUsages[4].AppliedCashbackRate)
	}
	if !ws.USDTUsages[5].IsCashbackRateLocked || ws.USDTUsages[5].AppliedCashbackRate == nil || *ws.USDTUsages[5].AppliedCashbackRate != "0.0250" {
		t.Fatalf("expected locked cashback rate 0.0250 on usage[5], got locked=%v rate=%v",
			ws.USDTUsages[5].IsCashbackRateLocked, ws.USDTUsages[5].AppliedCashbackRate)
	}
	if ws.Overview.ConservationDiffCNY != "0.000000" || !ws.Overview.ConservationBalanced {
		t.Fatalf("expected exact conservation 0.000000, got %s", ws.Overview.ConservationDiffCNY)
	}
}

func TestComputeOfframpWorkspace_BatchPoolEntryStatusesProfitAllowanceAndPriority(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "7000.00", PurchasedUSDT: "1000.0000"}, // 7.00/USDT
		},
		Batches: []OfframpBatch{
			// 1. direct_cny completed with PROFIT: 100 USDT (cost 700) -> net 730 CNY (+30 profit)
			{
				ID: 1, BatchCode: "WD-PROFIT", WithdrawalDate: "2026-07-01",
				RouteSource: "EUR路", RouteType: OfframpRouteDirectCNY, RecordStatus: OfframpStatusCompleted,
				StartUSDT: "100.0000", CostPeriodCode: "COST-202607",
				WiseArrivalAmount: strPtr("735.0000"), WiseFee: strPtr("5.0000"),
			},
			// 2. completed HKD batch that still has remaining balance -> 已完成仍有余额
			{
				ID: 2, BatchCode: "WD-DONE-REM", WithdrawalDate: "2026-07-02",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusCompleted,
				StartUSDT: "100.0000", CostPeriodCode: "COST-202607",
				WiseArrivalAmount: strPtr("780.0000"),
			},
			// 3. in_transit with arrival already filled -> 到账后请更新状态
			{
				ID: 3, BatchCode: "WD-TRANSIT-ARR", WithdrawalDate: "2026-07-03",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusInTransit,
				StartUSDT: "50.0000", CostPeriodCode: "COST-202607",
				WiseArrivalAmount: strPtr("390.0000"),
			},
			// 4. direct_card_cny non-void -> 请改填USDT去向
			{
				ID: 4, BatchCode: "WD-OLD-CARD", WithdrawalDate: "2026-07-04",
				RouteSource: "ether.fi", RouteType: OfframpRouteDirectCardCNY, RecordStatus: OfframpStatusCompleted,
				StartUSDT: "50.0000", CostPeriodCode: "COST-202607",
			},
			// 5. to_hkd missing arrival -> 待补HKD到账 (unaccounted cost breaks conservation!)
			{
				ID: 5, BatchCode: "WD-NO-HKD", WithdrawalDate: "2026-07-05",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly,
				StartUSDT: "50.0000", CostPeriodCode: "COST-202607",
			},
			// 6. direct_cny missing arrival -> 待补CNY到账
			{
				ID: 6, BatchCode: "WD-NO-CNY", WithdrawalDate: "2026-07-06",
				RouteSource: "EUR路", RouteType: OfframpRouteDirectCNY, RecordStatus: OfframpStatusCompleted,
				StartUSDT: "50.0000", CostPeriodCode: "COST-202607",
			},
			// 7. custom effectivePoolDate earlier than withdrawalDate -> 请核实际入池日
			{
				ID: 7, BatchCode: "WD-BAD-DATE", WithdrawalDate: "2026-07-10",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly,
				StartUSDT: "50.0000", CostPeriodCode: "COST-202607",
				WiseArrivalAmount: strPtr("390.0000"), EffectivePoolDate: strPtr("2026-07-08"),
			},
			// 8. hkd_only untouched healthy batch -> 未开始消化
			{
				ID: 8, BatchCode: "WD-UNTOUCHED", WithdrawalDate: "2026-07-11",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly,
				StartUSDT: "100.0000", CostPeriodCode: "COST-202607",
				WiseArrivalAmount: strPtr("780.0000"),
			},
		},
	}

	ws := ComputeOfframpWorkspace(raw)

	byCode := make(map[string]ComputedBatch)
	for _, b := range ws.Batches {
		byCode[b.BatchCode] = b
	}

	// Profit batch checks
	bp := byCode["WD-PROFIT"]
	if bp.ClosureStatus != "已闭环" || bp.CheckStatus != "OK" ||
		bp.DirectCNYArrival == nil || *bp.DirectCNYArrival != "730.00" ||
		bp.CostDiffCNY == nil || *bp.CostDiffCNY != "30.00" ||
		bp.ActualCombinedRate == nil || *bp.ActualCombinedRate != "7.300000" {
		t.Fatalf("unexpected profit batch: %+v", bp)
	}
	if bp.DerivedKrakenCurrency != "EUR" || bp.WiseOutCurrency != "CNY" || bp.CurrentCurrency != "CNY" {
		t.Fatalf("unexpected currencies on profit batch: kraken=%q wise=%q cur=%q",
			bp.DerivedKrakenCurrency, bp.WiseOutCurrency, bp.CurrentCurrency)
	}
	// Profit must NOT increase remaining FX loss allowance above total allowance (1 * 200 = 200)
	if ws.Overview.TotalAllowanceCNY != "200.00" || ws.Overview.RemainingAllowanceCNY != "200.00" {
		t.Fatalf("expected allowance 200.00 / 200.00 on net gain, got %s / %s",
			ws.Overview.TotalAllowanceCNY, ws.Overview.RemainingAllowanceCNY)
	}

	if byCode["WD-DONE-REM"].CheckStatus != "已完成仍有余额" {
		t.Fatalf("expected 已完成仍有余额, got %q", byCode["WD-DONE-REM"].CheckStatus)
	}
	if byCode["WD-TRANSIT-ARR"].CheckStatus != "到账后请更新状态" {
		t.Fatalf("expected 到账后请更新状态, got %q", byCode["WD-TRANSIT-ARR"].CheckStatus)
	}
	if byCode["WD-OLD-CARD"].CheckStatus != "请改填USDT去向" {
		t.Fatalf("expected 请改填USDT去向, got %q", byCode["WD-OLD-CARD"].CheckStatus)
	}
	if byCode["WD-NO-HKD"].CheckStatus != "待补HKD到账" || byCode["WD-NO-HKD"].ClosureStatus != "未到账" {
		t.Fatalf("expected 待补HKD到账 / 未到账, got %q / %q", byCode["WD-NO-HKD"].CheckStatus, byCode["WD-NO-HKD"].ClosureStatus)
	}
	if byCode["WD-NO-CNY"].CheckStatus != "待补CNY到账" {
		t.Fatalf("expected 待补CNY到账, got %q", byCode["WD-NO-CNY"].CheckStatus)
	}
	if byCode["WD-BAD-DATE"].CheckStatus != "请核实际入池日" {
		t.Fatalf("expected 请核实际入池日, got %q", byCode["WD-BAD-DATE"].CheckStatus)
	}
	if byCode["WD-UNTOUCHED"].ClosureStatus != "未开始消化" || byCode["WD-UNTOUCHED"].CheckStatus != "OK" {
		t.Fatalf("expected 未开始消化 / OK, got %q / %q", byCode["WD-UNTOUCHED"].ClosureStatus, byCode["WD-UNTOUCHED"].CheckStatus)
	}

	// Priority ordering: error batches (1000+) < untouched (4000+) < closed (1e9)
	if !(byCode["WD-DONE-REM"].PriorityScore < byCode["WD-UNTOUCHED"].PriorityScore &&
		byCode["WD-UNTOUCHED"].PriorityScore < byCode["WD-PROFIT"].PriorityScore) {
		t.Fatalf("unexpected priority ordering: err=%d untouched=%d closed=%d",
			byCode["WD-DONE-REM"].PriorityScore, byCode["WD-UNTOUCHED"].PriorityScore, byCode["WD-PROFIT"].PriorityScore)
	}

	// Unarrived/invalid non-in_transit batches leave unaccounted cost -> conservation imbalance alert!
	// Missing from accounted cost: WD-OLD-CARD (50) + WD-NO-HKD (50) + WD-NO-CNY (50) + WD-BAD-DATE (50) = 200 USDT * 7 = 1400 CNY
	// (Note: WD-TRANSIT-ARR has status in_transit so its cost is counted in inTransitCost.)
	if ws.Overview.ConservationBalanced || ws.Overview.ConservationDiffCNY != "1400.000000" {
		t.Fatalf("expected conservation imbalance of 1400.000000, got balanced=%v diff=%s",
			ws.Overview.ConservationBalanced, ws.Overview.ConservationDiffCNY)
	}
	foundConservationAlert := false
	for _, a := range ws.Overview.Alerts {
		if a.Source == "conservation" && a.Code == "COST-CHECK" {
			foundConservationAlert = true
		}
	}
	if !foundConservationAlert {
		t.Fatalf("expected conservation alert in overview.Alerts, got %+v", ws.Overview.Alerts)
	}
}

func TestComputeOfframpWorkspace_EffectivePoolDateOrdersFIFO(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202608", InvestedCNY: "1400.00", PurchasedUSDT: "200.0000"}, // 7.00/USDT
		},
		Batches: []OfframpBatch{
			// Earlier withdrawalDate, LATER effectivePoolDate (2026-08-12) -> cost 700 / 700 = 1.00 CNY/HKD
			{
				ID: 1, BatchCode: "WD-EARLY-WD-LATE-POOL", WithdrawalDate: "2026-08-01",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly,
				StartUSDT: "100.0000", CostPeriodCode: "COST-202608",
				WiseArrivalAmount: strPtr("700.0000"), EffectivePoolDate: strPtr("2026-08-12"),
			},
			// Later withdrawalDate, EARLIER pool date (2026-08-05) -> cost 700 / 800 = 0.875 CNY/HKD
			{
				ID: 2, BatchCode: "WD-LATE-WD-EARLY-POOL", WithdrawalDate: "2026-08-05",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly,
				StartUSDT: "100.0000", CostPeriodCode: "COST-202608",
				WiseArrivalAmount: strPtr("800.0000"),
			},
		},
		HKDUsages: []OfframpHKDUsage{
			// On 2026-08-10, only WD-LATE-WD-EARLY-POOL (800 HKD) is eligible
			{ID: 1, SeqNo: 1, EntryMode: OfframpEntryAuto, PeriodInput: "2026-08-10", UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("500.00"), FXReceivedCNY: strPtr("440.00")},
			// On 2026-08-15, consumes remaining 300 from WD-LATE-WD-EARLY-POOL + 200 from WD-EARLY-WD-LATE-POOL
			{ID: 2, SeqNo: 2, EntryMode: OfframpEntryAuto, PeriodInput: "2026-08-15", UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("500.00"), FXReceivedCNY: strPtr("450.00")},
		},
	}

	ws := ComputeOfframpWorkspace(raw)
	if len(ws.Allocations) != 3 {
		t.Fatalf("expected 3 FIFO allocations, got %d (%+v)", len(ws.Allocations), ws.Allocations)
	}
	if ws.Allocations[0].BatchCode != "WD-LATE-WD-EARLY-POOL" || ws.Allocations[0].AllocatedHKD != "500.00" {
		t.Fatalf("expected first allocation from early-pool batch, got %+v", ws.Allocations[0])
	}
	if ws.Allocations[1].BatchCode != "WD-LATE-WD-EARLY-POOL" || ws.Allocations[1].AllocatedHKD != "300.00" || ws.Allocations[1].LegIndex != 1 {
		t.Fatalf("expected second allocation leg 1 from early-pool batch (300.00), got %+v", ws.Allocations[1])
	}
	if ws.Allocations[2].BatchCode != "WD-EARLY-WD-LATE-POOL" || ws.Allocations[2].AllocatedHKD != "200.00" || ws.Allocations[2].LegIndex != 2 {
		t.Fatalf("expected third allocation leg 2 from late-pool batch (200.00), got %+v", ws.Allocations[2])
	}
	// Usage 2 cost = 300 * 0.875 + 200 * 1.00 = 262.50 + 200.00 = 462.50; realized 450 -> diff -12.50
	if ws.HKDUsages[1].AllocatedCostCNY == nil || *ws.HKDUsages[1].AllocatedCostCNY != "462.50" ||
		ws.HKDUsages[1].CostDiffCNY == nil || *ws.HKDUsages[1].CostDiffCNY != "-12.50" {
		t.Fatalf("unexpected usage 2 cost/diff: cost=%v diff=%v", ws.HKDUsages[1].AllocatedCostCNY, ws.HKDUsages[1].CostDiffCNY)
	}
	if ws.Overview.ConservationDiffCNY != "0.000000" || !ws.Overview.ConservationBalanced {
		t.Fatalf("expected conservation 0.000000, got %s", ws.Overview.ConservationDiffCNY)
	}
}

func TestComputeOfframpWorkspace_HKDUsageValidationPinnedAndCashback(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		Channels: []OfframpChannel{
			{ID: 1, Code: "ZA", Name: "ZA", UsageScope: OfframpScopeHKD, Currency: "HKD"},
			{ID: 2, Code: "HSBC", Name: "HSBC", UsageScope: OfframpScopeHKD, Currency: "HKD"},
		},
		CashbackRules: []OfframpCashbackRule{
			{ID: 1, ChannelCode: "ZA", EffectiveDate: "2026-01-01", Rate: "0.015000"},
			{ID: 2, ChannelCode: "HSBC", EffectiveDate: "2026-01-01", Rate: "0.004000"},
		},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "1400.00", PurchasedUSDT: "200.0000"},
		},
		Batches: []OfframpBatch{
			{
				ID: 1, BatchCode: "WD-B1", WithdrawalDate: "2026-07-05",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly,
				StartUSDT: "100.0000", CostPeriodCode: "COST-202607", WiseArrivalAmount: strPtr("500.0000"),
			},
			{
				ID: 2, BatchCode: "WD-B2", WithdrawalDate: "2026-07-20",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly,
				StartUSDT: "100.0000", CostPeriodCode: "COST-202607", WiseArrivalAmount: strPtr("500.0000"),
			},
		},
		HKDUsages: []OfframpHKDUsage{
			// 1. Excluded row in 2026-07 ZA -> must not trigger dup with valid 2026-07 ZA row, no alert
			{ID: 1, SeqNo: 1, EntryMode: OfframpEntryExcluded, PeriodInput: "2026-07", UsageType: OfframpHKDCardSpend, ChannelCode: "ZA", UsedHKD: strPtr("100.00"), SpendCNY: strPtr("90.00")},
			// 2. Valid locked cashback card spend in 2026-07 ZA using auto FIFO across B1 (400) + B2 (194) -> wait, let's pin B1 first!
			// Single pinned on B1 (100 HKD) with locked cashback rate 0.02 (cashback 2.00, net 98.00)
			{ID: 2, SeqNo: 2, EntryMode: OfframpEntryPinned, PeriodInput: "2026-07", UsageType: OfframpHKDCardSpend, ChannelCode: "ZA", UsedHKD: strPtr("100.00"), SpendCNY: strPtr("90.00"), LockedCashbackRate: strPtr("0.0200"), PinnedBatchCode: "WD-B1"},
			// 3. Auto FIFO card spend spanning B1 (remaining 402.00) + B2 (96.00) = 498.00 net (500 gross @ 0.4% HSBC = 2.00 cashback)
			{ID: 3, SeqNo: 3, EntryMode: OfframpEntryAuto, PeriodInput: "2026-07-25", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC", UsedHKD: strPtr("500.00"), SpendCNY: strPtr("450.00")},
			// 4. Planned FX with fxReceivedCNY set -> 计划已填到账，待核
			{ID: 4, SeqNo: 4, EntryMode: OfframpEntryAuto, PeriodInput: "2026-07-26", UsageType: OfframpHKDPlannedFX, UsedHKD: strPtr("100.00"), FXReceivedCNY: strPtr("90.00")},
			// 5. Card spend with fxReceivedCNY -> 请清空换汇到账
			{ID: 5, SeqNo: 5, EntryMode: OfframpEntryAuto, PeriodInput: "2026-08", UsageType: OfframpHKDCardSpend, ChannelCode: "ZA", UsedHKD: strPtr("50.00"), SpendCNY: strPtr("45.00"), FXReceivedCNY: strPtr("45.00")},
			// 6. FX with spendCNY -> 请清空消费金额
			{ID: 6, SeqNo: 6, EntryMode: OfframpEntryAuto, PeriodInput: "2026-08-01", UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("50.00"), SpendCNY: strPtr("45.00"), FXReceivedCNY: strPtr("45.00")},
			// 7. UsedHKD with 3 decimals -> 请检查扣款数量
			{ID: 7, SeqNo: 7, EntryMode: OfframpEntryAuto, PeriodInput: "2026-08-02", UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("50.123"), FXReceivedCNY: strPtr("45.00")},
			// 8. Missing realizedCNY -> 请补实际人民币金额
			{ID: 8, SeqNo: 8, EntryMode: OfframpEntryAuto, PeriodInput: "2026-08-03", UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("50.00")},
			// 9. Pinned without batch code -> 新记录请选自动
			{ID: 9, SeqNo: 9, EntryMode: OfframpEntryPinned, PeriodInput: "2026-08-04", UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("50.00"), FXReceivedCNY: strPtr("45.00")},
			// 10. Pinned to batch whose pool date (07-20) > settlementDate (07-10) -> 原批次未到账或不匹配
			{ID: 10, SeqNo: 10, EntryMode: OfframpEntryPinned, PeriodInput: "2026-07-10", UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("50.00"), FXReceivedCNY: strPtr("45.00"), PinnedBatchCode: "WD-B2"},
			// 11. Single pinned exceeding B1 remaining capacity (402 available, asks 450) -> 原批余额不足
			{ID: 11, SeqNo: 11, EntryMode: OfframpEntryPinned, PeriodInput: "2026-08-05", UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("450.00"), FXReceivedCNY: strPtr("400.00"), PinnedBatchCode: "WD-B1"},
			// 12. Pinned split sum mismatch -> 请核历史补充分摊
			{
				ID: 12, SeqNo: 12, EntryMode: OfframpEntryPinned, PeriodInput: "2026-08-06", UsageType: OfframpHKDFXToCNY,
				UsedHKD: strPtr("100.00"), FXReceivedCNY: strPtr("90.00"),
				PinnedSplits: []OfframpHKDPinnedSplit{
					{ID: 1, UsageID: 12, BatchCode: "WD-B1", AllocatedHKD: "60.00", SortOrder: 1},
					{ID: 2, UsageID: 12, BatchCode: "WD-B2", AllocatedHKD: "30.00", SortOrder: 2},
				},
			},
			// 13 & 14. Duplicate card spend in 2026-09 HSBC (same rate tier) -> 同月同档请合并
			{ID: 13, SeqNo: 13, EntryMode: OfframpEntryAuto, PeriodInput: "2026-09-01", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC", UsedHKD: strPtr("10.00"), SpendCNY: strPtr("9.00")},
			{ID: 14, SeqNo: 14, EntryMode: OfframpEntryAuto, PeriodInput: "2026-09-02", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC", UsedHKD: strPtr("10.00"), SpendCNY: strPtr("9.00")},
		},
	}

	ws := ComputeOfframpWorkspace(raw)
	want := []string{
		"不计入",
		"OK",
		"OK",
		"计划已填到账，待核",
		"请清空换汇到账",
		"请清空消费金额",
		"请检查扣款数量",
		"请补实际人民币金额",
		"新记录请选自动",
		"原批次未到账或不匹配",
		"原批余额不足",
		"请核历史补充分摊",
		"同月同档请合并",
		"同月同档请合并",
	}
	for i, w := range want {
		if ws.HKDUsages[i].CheckStatus != w {
			t.Fatalf("hkd[%d] (SeqNo=%d): expected %q, got %q", i, ws.HKDUsages[i].SeqNo, w, ws.HKDUsages[i].CheckStatus)
		}
	}

	// Verify locked cashback on HK-0002
	u2 := ws.HKDUsages[1]
	if !u2.IsCashbackRateLocked || *u2.CashbackHKD != "2.00" || *u2.NetUsedHKD != "98.00" {
		t.Fatalf("unexpected locked cashback on HK-0002: %+v", u2)
	}
	// Verify auto FIFO cross-batch splits cashback proportionally on HK-0003 (2 legs)
	u3 := ws.HKDUsages[2]
	if u3.SplitCount != 2 || len(u3.Allocations) != 2 {
		t.Fatalf("expected 2 FIFO legs on HK-0003, got %d", u3.SplitCount)
	}
	// Total cashback across HK-0002 (2.00) + HK-0003 (2.00) = 4.00
	if ws.Overview.TotalCashbackHKD != "4.00" {
		t.Fatalf("expected totalCashbackHKD 4.00, got %s", ws.Overview.TotalCashbackHKD)
	}
	if ws.Overview.SpendCrossBatchUsages != 1 {
		t.Fatalf("expected 1 spendCrossBatchUsage, got %d", ws.Overview.SpendCrossBatchUsages)
	}
	// Excluded row must not set NeedsAttention
	if ws.HKDUsages[0].NeedsAttention {
		t.Fatalf("excluded usage must not set NeedsAttention")
	}
	// Planned FX with arrival must set NeedsAttention
	if !ws.HKDUsages[3].NeedsAttention {
		t.Fatalf("planned_fx with arrival must set NeedsAttention")
	}
	if ws.Overview.ConservationDiffCNY != "0.000000" || !ws.Overview.ConservationBalanced {
		t.Fatalf("expected conservation 0.000000, got %s", ws.Overview.ConservationDiffCNY)
	}
}

func TestComputeOfframpWorkspace_EmptyAndInputOrderDeterminism(t *testing.T) {
	// 1. Empty workspace sanity check
	empty := ComputeOfframpWorkspace(OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
	})
	if !empty.Overview.ConservationBalanced || empty.Overview.ConservationDiffCNY != "0.000000" {
		t.Fatalf("empty workspace should be balanced, got %v / %s", empty.Overview.ConservationBalanced, empty.Overview.ConservationDiffCNY)
	}
	if empty.Overview.PendingAlertCount != 0 || len(empty.Overview.Pools) != 4 || len(empty.Overview.RealizedBreakdown) != 5 || len(empty.Overview.RouteStats) != 0 {
		t.Fatalf("unexpected empty overview dimensions: alerts=%d pools=%d breakdown=%d routes=%d",
			empty.Overview.PendingAlertCount, len(empty.Overview.Pools), len(empty.Overview.RealizedBreakdown), len(empty.Overview.RouteStats))
	}

	// 2. Canonical determinism: reversed inputs must yield identical workspace
	canonical := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		Channels: []OfframpChannel{
			{ID: 1, Code: "ZA", Name: "ZA", UsageScope: OfframpScopeHKD, Currency: "HKD", SortOrder: 10},
			{ID: 2, Code: "HSBC", Name: "HSBC", UsageScope: OfframpScopeHKD, Currency: "HKD", SortOrder: 20},
			{ID: 3, Code: "ether.fi", Name: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC", SortOrder: 30},
		},
		CashbackRules: []OfframpCashbackRule{
			{ID: 1, ChannelCode: "ZA", EffectiveDate: "2026-01-01", Rate: "0.015000"},
			{ID: 2, ChannelCode: "HSBC", EffectiveDate: "2026-01-01", Rate: "0.004000"},
			{ID: 3, ChannelCode: "ether.fi", EffectiveDate: "2026-01-01", Rate: "0.030000"},
			{ID: 4, ChannelCode: "ether.fi", EffectiveDate: "2026-09-01", Rate: "0.020000"},
		},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202607", InvestedCNY: "7200.00", PurchasedUSDT: "1000.0000"},
			{ID: 2, PeriodCode: "COST-202608", InvestedCNY: "7000.00", PurchasedUSDT: "1000.0000"},
			{ID: 3, PeriodCode: "COST-202609", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
		},
		Batches: []OfframpBatch{
			{ID: 1, BatchCode: "WD-01", WithdrawalDate: "2026-07-10", RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly, StartUSDT: "500.0000", CostPeriodCode: "COST-202607", WiseArrivalAmount: strPtr("3900.0000")},
			{ID: 2, BatchCode: "WD-02", WithdrawalDate: "2026-08-05", RouteSource: "EUR路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly, StartUSDT: "500.0000", CostPeriodCode: "COST-202608", WiseArrivalAmount: strPtr("3800.0000")},
		},
		HKDUsages: []OfframpHKDUsage{
			{
				ID: 1, SeqNo: 1, EntryMode: OfframpEntryPinned, PeriodInput: "2026-08", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC",
				UsedHKD: strPtr("1000.00"), SpendCNY: strPtr("900.00"),
				PinnedSplits: []OfframpHKDPinnedSplit{
					{ID: 1, UsageID: 1, BatchCode: "WD-01", AllocatedHKD: "600.00", SortOrder: 1},
					{ID: 2, UsageID: 1, BatchCode: "WD-02", AllocatedHKD: "396.00", SortOrder: 2},
				},
			},
			{ID: 2, SeqNo: 2, EntryMode: OfframpEntryAuto, PeriodInput: "2026-08-20", UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("4000.00"), FXReceivedCNY: strPtr("3600.00")},
		},
		USDTUsages: []OfframpUSDTUsage{
			{ID: 1, SeqNo: 1, PeriodInput: "2026-08", ChannelCode: "ether.fi", SpendCNY: "350.00", GrossUSDC: "50.000"},
			{ID: 2, SeqNo: 2, PeriodInput: "2026-09", ChannelCode: "ether.fi", SpendCNY: "350.00", GrossUSDC: "50.000"},
		},
		Reconciliations: []OfframpCashbackReconciliation{
			{ID: 1, ChannelCode: "ether.fi", ReconcileDate: "2026-08-31", AppTotalCashbackUSD: "50.00", RedeemedUSDC: "40.00", UnredeemedUSD: "8.00"},
			{ID: 2, ChannelCode: "ether.fi", ReconcileDate: "2026-09-30", AppTotalCashbackUSD: "80.00", RedeemedUSDC: "60.00", UnredeemedUSD: "15.00", RedeemedTokenQty: strPtr("100.0000")},
		},
	}

	reversed := OfframpRawData{
		Settings: canonical.Settings,
		Channels: []OfframpChannel{canonical.Channels[2], canonical.Channels[1], canonical.Channels[0]},
		CashbackRules: []OfframpCashbackRule{
			canonical.CashbackRules[3], canonical.CashbackRules[2], canonical.CashbackRules[1], canonical.CashbackRules[0],
		},
		CostPeriods: []OfframpCostPeriod{canonical.CostPeriods[2], canonical.CostPeriods[1], canonical.CostPeriods[0]},
		Batches:     []OfframpBatch{canonical.Batches[1], canonical.Batches[0]},
		HKDUsages: []OfframpHKDUsage{
			canonical.HKDUsages[1],
			{
				ID: 1, SeqNo: 1, EntryMode: OfframpEntryPinned, PeriodInput: "2026-08", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC",
				UsedHKD: strPtr("1000.00"), SpendCNY: strPtr("900.00"),
				PinnedSplits: []OfframpHKDPinnedSplit{
					canonical.HKDUsages[0].PinnedSplits[1],
					canonical.HKDUsages[0].PinnedSplits[0],
				},
			},
		},
		USDTUsages:      []OfframpUSDTUsage{canonical.USDTUsages[1], canonical.USDTUsages[0]},
		Reconciliations: []OfframpCashbackReconciliation{canonical.Reconciliations[1], canonical.Reconciliations[0]},
	}

	wsA := ComputeOfframpWorkspace(canonical)
	wsB := ComputeOfframpWorkspace(reversed)
	// PinnedSplits order on the echoed OfframpHKDUsage follows raw input; normalize only that echo before deep comparison.
	wsB.HKDUsages[0].PinnedSplits = wsA.HKDUsages[0].PinnedSplits
	if !reflect.DeepEqual(wsA, wsB) {
		t.Fatalf("expected identical workspace regardless of input order")
	}
	if wsA.Reconciliations[0].AvgRedeemPriceUSDC != nil {
		t.Fatalf("expected nil avgRedeemPriceUsdc when redeemedTokenQty omitted, got %v", wsA.Reconciliations[0].AvgRedeemPriceUSDC)
	}
	if wsA.Reconciliations[1].AvgRedeemPriceUSDC == nil || *wsA.Reconciliations[1].AvgRedeemPriceUSDC != "0.600000" {
		t.Fatalf("expected avgRedeemPriceUsdc 0.600000, got %v", wsA.Reconciliations[1].AvgRedeemPriceUSDC)
	}
}

func TestParsePeriodOrDate(t *testing.T) {
	cases := []struct {
		in          string
		wantDate    string
		wantMonth   string
		wantIsMonth bool
		wantOK      bool
	}{
		{"2024-02", "2024-02-29", "2024-02", true, true},
		{"2026-02", "2026-02-28", "2026-02", true, true},
		{"2026-09-15", "2026-09-15", "2026-09", false, true},
		{" 2026-12 ", "2026-12-31", "2026-12", true, true},
		{"2026-02-30", "", "", false, false},
		{"2026-13", "", "", false, false},
		{"2026", "", "", false, false},
		{"", "", "", false, false},
	}
	for _, tc := range cases {
		d, m, isM, ok := ParsePeriodOrDate(tc.in)
		if ok != tc.wantOK || d != tc.wantDate || m != tc.wantMonth || isM != tc.wantIsMonth {
			t.Fatalf("ParsePeriodOrDate(%q) = (%q, %q, %v, %v), want (%q, %q, %v, %v)",
				tc.in, d, m, isM, ok, tc.wantDate, tc.wantMonth, tc.wantIsMonth, tc.wantOK)
		}
	}
}

func TestVerifyCostConservation_EpsilonBoundaryAndAlerts(t *testing.T) {
	makePnL := func(invested, accounted string) offrampPnLSummary {
		return offrampPnLSummary{
			totalInvestedCNY:     mustParseRat(invested),
			holdingCostCNY:       mustParseRat(accounted),
			hkdPoolRemCost:       new(big.Rat),
			inTransitCost:        new(big.Rat),
			totalRealizedCostCNY: new(big.Rat),
		}
	}

	// Exact boundary: |diff| == 1e-6 -> balanced, no conservation alert
	atBoundary := verifyCostConservation(makePnL("100.000001", "100.000000"), nil, nil, nil, nil)
	if !atBoundary.balanced || FormatRatFixed(atBoundary.diffCNY, 6) != "0.000001" || len(atBoundary.alerts) != 0 {
		t.Fatalf("expected balanced at 1e-6 boundary with 0 alerts, got balanced=%v diff=%s alerts=%+v",
			atBoundary.balanced, FormatRatFixed(atBoundary.diffCNY, 6), atBoundary.alerts)
	}

	// Slightly beyond boundary: |diff| == 2e-6 -> unbalanced, emits conservation alert first
	overBoundary := verifyCostConservation(
		makePnL("100.000002", "100.000000"),
		[]*periodWork{{period: OfframpCostPeriod{PeriodCode: "COST-202607"}, checkCode: OfframpCheckError, checkStatus: "投入CNY需为非负数"}},
		[]*batchWork{
			{batch: OfframpBatch{BatchCode: "WD-OK"}, checkCode: OfframpCheckOK, checkStatus: "OK"},
			{batch: OfframpBatch{BatchCode: "WD-AUDIT"}, checkCode: OfframpCheckPendingAudit, checkStatus: "换汇待核"},
			{batch: OfframpBatch{BatchCode: "WD-ERR"}, checkCode: OfframpCheckError, checkStatus: "待补HKD到账"},
		},
		[]*hkdWork{
			{usageCode: "HK-0001", checkCode: OfframpCheckPlannedUnexecuted, checkStatus: "计划未执行"},
			{usageCode: "HK-0002", checkCode: OfframpCheckExcluded, checkStatus: "不计入"},
			{usageCode: "HK-0003", checkCode: OfframpCheckPendingAudit, checkStatus: "待核，暂不入账", usage: OfframpHKDUsage{AuditNote: "核对重复"}},
		},
		[]*usdtWork{{usage: OfframpUSDTUsage{SeqNo: 4}, checkCode: OfframpCheckError, checkStatus: "请核对渠道"}},
	)
	if overBoundary.balanced || FormatRatFixed(overBoundary.diffCNY, 6) != "0.000002" {
		t.Fatalf("expected unbalanced diff 0.000002, got balanced=%v diff=%s",
			overBoundary.balanced, FormatRatFixed(overBoundary.diffCNY, 6))
	}
	wantSources := []string{"conservation", "cost_period", "batch", "hkd_usage", "usdt_usage"}
	if len(overBoundary.alerts) != len(wantSources) {
		t.Fatalf("expected %d alerts, got %d (%+v)", len(wantSources), len(overBoundary.alerts), overBoundary.alerts)
	}
	for i, src := range wantSources {
		if overBoundary.alerts[i].Source != src {
			t.Fatalf("alert[%d]: expected source %q, got %q", i, src, overBoundary.alerts[i].Source)
		}
	}
	if overBoundary.alerts[3].Detail != "核对重复" || overBoundary.alerts[4].Code != "US-0004" {
		t.Fatalf("unexpected alert details: %+v", overBoundary.alerts)
	}
}

func TestComputeOfframpWorkspace_HKDMidMonthCashbackChangeEnforcement(t *testing.T) {
	base := func(usages []OfframpHKDUsage) OfframpRawData {
		return OfframpRawData{
			Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
			Channels: []OfframpChannel{
				{ID: 1, Code: "HSBC", Name: "HSBC", UsageScope: OfframpScopeHKD, Currency: "HKD"},
			},
			CashbackRules: []OfframpCashbackRule{
				{ID: 1, ChannelCode: "HSBC", EffectiveDate: "2026-09-01", Rate: "0.010000"},
				{ID: 2, ChannelCode: "HSBC", EffectiveDate: "2026-10-15", Rate: "0.020000"},
			},
			CostPeriods: []OfframpCostPeriod{
				{ID: 1, PeriodCode: "COST-202610", InvestedCNY: "7000.00", PurchasedUSDT: "1000.0000"},
			},
			Batches: []OfframpBatch{
				{
					ID: 1, BatchCode: "WD-20261001-01", WithdrawalDate: "2026-10-01",
					RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly,
					StartUSDT: "100.0000", CostPeriodCode: "COST-202610",
					WiseArrivalAmount: strPtr("780.0000"), WiseFee: strPtr("0.0000"),
				},
			},
			HKDUsages: usages,
		}
	}

	// 1. Whole-month entry without locked rate must ask user to split by date
	wsMonth := ComputeOfframpWorkspace(base([]OfframpHKDUsage{
		{ID: 1, SeqNo: 1, EntryMode: OfframpEntryAuto, PeriodInput: "2026-10", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC", UsedHKD: strPtr("200.00"), SpendCNY: strPtr("180.00")},
	}))
	if wsMonth.HKDUsages[0].CheckStatus != "月中变更，请按日期分段" {
		t.Fatalf("expected HKD mid-month warning, got %q", wsMonth.HKDUsages[0].CheckStatus)
	}

	// 2. Two dated segments in different rate tiers must both succeed and allocate FIFO
	wsSplit := ComputeOfframpWorkspace(base([]OfframpHKDUsage{
		{ID: 1, SeqNo: 1, EntryMode: OfframpEntryAuto, PeriodInput: "2026-10-14", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC", UsedHKD: strPtr("100.00"), SpendCNY: strPtr("90.00")},
		{ID: 2, SeqNo: 2, EntryMode: OfframpEntryAuto, PeriodInput: "2026-10-31", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC", UsedHKD: strPtr("200.00"), SpendCNY: strPtr("180.00")},
	}))
	if wsSplit.HKDUsages[0].CheckStatus != "OK" || *wsSplit.HKDUsages[0].AppliedCashbackRate != "0.0100" {
		t.Fatalf("expected first HKD segment OK @ 1%%, got %+v", wsSplit.HKDUsages[0])
	}
	if wsSplit.HKDUsages[1].CheckStatus != "OK" || *wsSplit.HKDUsages[1].AppliedCashbackRate != "0.0200" {
		t.Fatalf("expected second HKD segment OK @ 2%%, got %+v", wsSplit.HKDUsages[1])
	}
	if wsSplit.Overview.ConservationDiffCNY != "0.000000" {
		t.Fatalf("expected conservation diff 0.000000, got %s", wsSplit.Overview.ConservationDiffCNY)
	}

	// 3. Duplicate entries in the same month and same tier must still be rejected
	wsDup := ComputeOfframpWorkspace(base([]OfframpHKDUsage{
		{ID: 1, SeqNo: 1, EntryMode: OfframpEntryAuto, PeriodInput: "2026-10-16", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC", UsedHKD: strPtr("100.00"), SpendCNY: strPtr("90.00")},
		{ID: 2, SeqNo: 2, EntryMode: OfframpEntryAuto, PeriodInput: "2026-10-20", UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC", UsedHKD: strPtr("100.00"), SpendCNY: strPtr("90.00")},
	}))
	if wsDup.HKDUsages[0].CheckStatus != "同月同档请合并" || wsDup.HKDUsages[1].CheckStatus != "同月同档请合并" {
		t.Fatalf("expected duplicate same-tier rejection, got %q / %q", wsDup.HKDUsages[0].CheckStatus, wsDup.HKDUsages[1].CheckStatus)
	}
}

func TestComputeCashbackReconciliations_IsolatedByChannel(t *testing.T) {
	recons := []OfframpCashbackReconciliation{
		{ID: 1, ChannelCode: "ether.fi", ReconcileDate: "2026-09-01", AppTotalCashbackUSD: "100.00", RedeemedUSDC: "80.00", UnredeemedUSD: "15.00"},   // diff 5.00
		{ID: 2, ChannelCode: "card-b", ReconcileDate: "2026-09-05", AppTotalCashbackUSD: "50.00", RedeemedUSDC: "30.00", UnredeemedUSD: "0.00"},      // diff 20.00
		{ID: 3, ChannelCode: "ether.fi", ReconcileDate: "2026-10-01", AppTotalCashbackUSD: "120.00", RedeemedUSDC: "95.00", UnredeemedUSD: "17.50"},  // diff 7.50 (+2.50)
		{ID: 4, ChannelCode: "card-b", ReconcileDate: "2026-10-05", AppTotalCashbackUSD: "80.00", RedeemedUSDC: "55.00", UnredeemedUSD: "6.00"},      // diff 19.00 (-1.00)
	}
	got := computeCashbackReconciliations(recons)
	want := []struct {
		diff string
		base string
	}{
		{"5.00", "0.00"},
		{"20.00", "0.00"},
		{"7.50", "2.50"},
		{"19.00", "-1.00"},
	}
	for i, w := range want {
		if got[i].DiffUSD != w.diff || got[i].DiffFromBaselineUSD != w.base {
			t.Fatalf("recon[%d] (%s): want diff=%s base=%s, got diff=%s base=%s",
				i, got[i].ChannelCode, w.diff, w.base, got[i].DiffUSD, got[i].DiffFromBaselineUSD)
		}
	}
}

func TestComputeOfframpWorkspace_PaymentFeeExFeeComparisonAndOverview(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		Channels: []OfframpChannel{
			{ID: 1, Code: "HSBC", Name: "HSBC", UsageScope: OfframpScopeHKD, Currency: "HKD", SortOrder: 10, IsActive: true},
			{ID: 2, Code: "ether.fi", Name: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC", SortOrder: 20, IsActive: true},
		},
		CashbackRules: []OfframpCashbackRule{
			{ID: 1, ChannelCode: "HSBC", EffectiveDate: "2000-01-01", Rate: "0.000000"},
			{ID: 2, ChannelCode: "ether.fi", EffectiveDate: "2026-09-01", Rate: "0.030000"},
		},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202609", InvestedCNY: "7200.00", PurchasedUSDT: "1000.0000"}, // avg 7.20
			{ID: 2, PeriodCode: "COST-202610", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
		},
		Batches: []OfframpBatch{
			{
				ID: 1, BatchCode: "WD-20260910-01", WithdrawalDate: "2026-09-10",
				RouteSource: "GBP路", RouteType: OfframpRouteToHKD, RecordStatus: OfframpStatusHKDOnly,
				StartUSDT: "100.0000", CostPeriodCode: "COST-202609", // cost 720.00
				WiseArrivalAmount: strPtr("800.0000"), WiseFee: strPtr("0.0000"), // pool unit cost = 0.90 CNY/HKD
			},
		},
		HKDUsages: []OfframpHKDUsage{
			// 200 HKD @ cost 0.90 = 180.00 CNY; net spend 175.00 + fee 5.25 = gross 180.25
			// canonical diff = -5.00; ex-fee diff = +0.25; ex-fee rate = 180.25 / 200 = 0.901250
			{
				ID: 1, SeqNo: 1, EntryMode: OfframpEntryAuto, PeriodInput: "2026-10",
				UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC",
				UsedHKD: strPtr("200.00"), SpendCNY: strPtr("175.00"), FeeCNY: "5.25",
			},
			// Pending audit card spend with fee: must NOT count in overview fee totals
			{
				ID: 2, SeqNo: 2, EntryMode: OfframpEntryPendingAudit, PeriodInput: "2026-10",
				UsageType: OfframpHKDCardSpend, ChannelCode: "HSBC",
				UsedHKD: strPtr("100.00"), SpendCNY: strPtr("88.00"), FeeCNY: "2.64",
			},
			// FX to CNY: never carries fee comparison
			{
				ID: 3, SeqNo: 3, EntryMode: OfframpEntryAuto, PeriodInput: "2026-10-15",
				UsageType: OfframpHKDFXToCNY, UsedHKD: strPtr("100.00"), FXReceivedCNY: strPtr("91.00"), FeeCNY: "0.00",
			},
		},
		USDTUsages: []OfframpUSDTUsage{
			// Gross 100.000 USDC @ 3% cashback = 3.00 -> net 97.000 USDC
			// Cost = 97.000 * 7.20 = 698.40; net spend 690.00 + fee 20.70 = gross 710.70
			// canonical diff = -8.40; ex-fee diff = +12.30; ex-fee rate = 710.70 / 97 = 7.326804
			{
				ID: 1, SeqNo: 1, PeriodInput: "2026-10", ChannelCode: "ether.fi",
				SpendCNY: "690.00", FeeCNY: "20.70", GrossUSDC: "100.000",
			},
		},
	}

	ws := ComputeOfframpWorkspace(raw)

	// Conservation must stay strictly 0.000000
	if !ws.Overview.ConservationBalanced || ws.Overview.ConservationDiffCNY != "0.000000" {
		t.Fatalf("expected balanced conservation, got balanced=%v diff=%s", ws.Overview.ConservationBalanced, ws.Overview.ConservationDiffCNY)
	}

	// HKD card spend ex-fee metrics
	hkd0 := ws.HKDUsages[0]
	if hkd0.FeeCNY != "5.25" || hkd0.GrossSpendCNY == nil || *hkd0.GrossSpendCNY != "180.25" {
		t.Fatalf("unexpected HKD grossSpendCny: %+v", hkd0)
	}
	if hkd0.ExFeeEffectiveRateCNYPerHKD == nil || *hkd0.ExFeeEffectiveRateCNYPerHKD != "0.901250" {
		t.Fatalf("expected HKD exFee rate 0.901250, got %v", hkd0.ExFeeEffectiveRateCNYPerHKD)
	}
	if hkd0.CostDiffCNY == nil || *hkd0.CostDiffCNY != "-5.00" {
		t.Fatalf("expected canonical HKD costDiff -5.00, got %v", hkd0.CostDiffCNY)
	}
	if hkd0.ExFeeCostDiffCNY == nil || *hkd0.ExFeeCostDiffCNY != "0.25" {
		t.Fatalf("expected HKD exFeeCostDiff 0.25, got %v", hkd0.ExFeeCostDiffCNY)
	}
	// FX row has no ex-fee comparison
	if ws.HKDUsages[2].GrossSpendCNY != nil || ws.HKDUsages[2].ExFeeCostDiffCNY != nil {
		t.Fatalf("expected nil ex-fee fields on fx_to_cny, got %+v", ws.HKDUsages[2])
	}

	// USDT direct spend ex-fee metrics
	usdt0 := ws.USDTUsages[0]
	if usdt0.FeeCNY != "20.70" || usdt0.GrossSpendCNY == nil || *usdt0.GrossSpendCNY != "710.70" {
		t.Fatalf("unexpected USDT grossSpendCny: %+v", usdt0)
	}
	if usdt0.ExFeeEffectiveRateCNY == nil || *usdt0.ExFeeEffectiveRateCNY != "7.326804" {
		t.Fatalf("expected USDT exFee rate 7.326804, got %v", usdt0.ExFeeEffectiveRateCNY)
	}
	if usdt0.CostDiffCNY == nil || *usdt0.CostDiffCNY != "-8.40" {
		t.Fatalf("expected canonical USDT costDiff -8.40, got %v", usdt0.CostDiffCNY)
	}
	if usdt0.ExFeeCostDiffCNY == nil || *usdt0.ExFeeCostDiffCNY != "12.30" {
		t.Fatalf("expected USDT exFeeCostDiff 12.30, got %v", usdt0.ExFeeCostDiffCNY)
	}

	// Overview totals: only OK rows count -> HKD fee 5.25 + USDT fee 20.70 = 25.95
	// Canonical realized = 175 + 91 + 690 = 956.00; cost = 180 + 90 + 698.40 = 968.40; diff = -12.40
	// Ex-fee realized = 981.95; ex-fee diff = -12.40 + 25.95 = +13.55
	if ws.Overview.TotalHKDPaymentFeeCNY != "5.25" || ws.Overview.TotalUSDTPaymentFeeCNY != "20.70" || ws.Overview.TotalPaymentFeeCNY != "25.95" {
		t.Fatalf("unexpected overview fee totals: hkd=%s usdt=%s total=%s",
			ws.Overview.TotalHKDPaymentFeeCNY, ws.Overview.TotalUSDTPaymentFeeCNY, ws.Overview.TotalPaymentFeeCNY)
	}
	if ws.Overview.RealizedCNY != "956.00" || ws.Overview.RealizedCostDiffCNY != "-12.40" {
		t.Fatalf("canonical overview changed unexpectedly: realized=%s diff=%s", ws.Overview.RealizedCNY, ws.Overview.RealizedCostDiffCNY)
	}
	if ws.Overview.ExFeeRealizedCNY != "981.95" || ws.Overview.ExFeeRealizedCostDiffCNY != "13.55" {
		t.Fatalf("unexpected overview ex-fee totals: realized=%s diff=%s", ws.Overview.ExFeeRealizedCNY, ws.Overview.ExFeeRealizedCostDiffCNY)
	}

	// Breakdown rows carry per-bucket fee and ex-fee diff
	byKey := make(map[string]OfframpRealizedRow, len(ws.Overview.RealizedBreakdown))
	for _, row := range ws.Overview.RealizedBreakdown {
		byKey[row.Key] = row
	}
	if byKey["hkd_spend"].FeeCNY != "5.25" || byKey["hkd_spend"].ExFeeCostDiffCNY == nil || *byKey["hkd_spend"].ExFeeCostDiffCNY != "0.25" {
		t.Fatalf("unexpected hkd_spend breakdown fee: %+v", byKey["hkd_spend"])
	}
	if byKey["hkd_fx"].FeeCNY != "0.00" || byKey["hkd_fx"].ExFeeCostDiffCNY != nil {
		t.Fatalf("unexpected hkd_fx breakdown fee: %+v", byKey["hkd_fx"])
	}
	if byKey["etherfi_spend"].FeeCNY != "20.70" || byKey["etherfi_spend"].ExFeeCostDiffCNY == nil || *byKey["etherfi_spend"].ExFeeCostDiffCNY != "12.30" {
		t.Fatalf("unexpected etherfi_spend breakdown fee: %+v", byKey["etherfi_spend"])
	}
	if byKey["total"].FeeCNY != "25.95" || byKey["total"].ExFeeCostDiffCNY == nil || *byKey["total"].ExFeeCostDiffCNY != "13.55" {
		t.Fatalf("unexpected total breakdown fee: %+v", byKey["total"])
	}
}

func TestComputeOfframpWorkspace_MultipleUSDTChannelsBreakdown(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		Channels: []OfframpChannel{
			{ID: 1, Code: "ether.fi", Name: "ether.fi", UsageScope: OfframpScopeUSDT, Currency: "USDC", SortOrder: 10, IsActive: true},
			{ID: 2, Code: "onchain", Name: "链上直付", UsageScope: OfframpScopeUSDT, Currency: "USDT", SortOrder: 20, IsActive: true},
		},
		CashbackRules: []OfframpCashbackRule{
			{ID: 1, ChannelCode: "ether.fi", EffectiveDate: "2026-01-01", Rate: "0.030000"},
			{ID: 2, ChannelCode: "onchain", EffectiveDate: "2026-01-01", Rate: "0.000000"},
		},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202609", InvestedCNY: "7000.00", PurchasedUSDT: "1000.0000"}, // 7.000000
			{ID: 2, PeriodCode: "COST-202610", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
		},
		USDTUsages: []OfframpUSDTUsage{
			// 100.000 * 3% = 3.00 -> net 97.000 * 7.00 = 679.00; spend 690.00, fee 10.00 -> diff +11.00
			{
				ID:          1,
				SeqNo:       1,
				PeriodInput: "2026-10",
				ChannelCode: "ether.fi",
				SpendCNY:    "690.00",
				FeeCNY:      "10.00",
				GrossUSDC:   "100.000",
			},
			// 50.000 * 0% = 0.00 -> net 50.000 * 7.00 = 350.00; spend 345.00, fee 0.00 -> diff -5.00
			{
				ID:          2,
				SeqNo:       2,
				PeriodInput: "2026-10",
				ChannelCode: "onchain",
				SpendCNY:    "345.00",
				FeeCNY:      "0.00",
				GrossUSDC:   "50.000",
			},
		},
	}

	ws := ComputeOfframpWorkspace(raw)
	if !ws.Overview.ConservationBalanced || ws.Overview.ConservationDiffCNY != "0.000000" {
		t.Fatalf("expected balanced conservation, got balanced=%v diff=%s", ws.Overview.ConservationBalanced, ws.Overview.ConservationDiffCNY)
	}

	byKey := make(map[string]OfframpRealizedRow, len(ws.Overview.RealizedBreakdown))
	for _, row := range ws.Overview.RealizedBreakdown {
		byKey[row.Key] = row
	}

	eth, ok := byKey["etherfi_spend"]
	if !ok {
		t.Fatalf("missing etherfi_spend row: %+v", ws.Overview.RealizedBreakdown)
	}
	if eth.Label != "ether.fi 消费" || eth.Currency != "USDC" || eth.Count != 1 {
		t.Fatalf("unexpected etherfi_spend row: %+v", eth)
	}
	if eth.RealizedCNY != "690.00" || eth.RealizedCostCNY != "679.00" || eth.CostDiffCNY != "11.00" || eth.FeeCNY != "10.00" {
		t.Fatalf("unexpected etherfi_spend amounts: %+v", eth)
	}

	oc, ok := byKey["usdt_spend:onchain"]
	if !ok {
		t.Fatalf("missing usdt_spend:onchain row: %+v", ws.Overview.RealizedBreakdown)
	}
	if oc.Label != "链上直付 消费" || oc.Currency != "USDT" || oc.Count != 1 {
		t.Fatalf("unexpected usdt_spend:onchain row: %+v", oc)
	}
	if oc.RealizedCNY != "345.00" || oc.RealizedCostCNY != "350.00" || oc.CostDiffCNY != "-5.00" || oc.FeeCNY != "0.00" {
		t.Fatalf("unexpected usdt_spend:onchain amounts: %+v", oc)
	}

	tot := byKey["total"]
	if tot.Count != 2 || tot.RealizedCNY != "1035.00" || tot.RealizedCostCNY != "1029.00" || tot.CostDiffCNY != "6.00" || tot.FeeCNY != "10.00" {
		t.Fatalf("unexpected total row: %+v", tot)
	}

	routeByName := make(map[string]OfframpRouteStat, len(ws.Overview.RouteStats))
	for _, st := range ws.Overview.RouteStats {
		routeByName[st.RouteSource] = st
	}
	if routeByName["ether.fi"].Count != 1 || routeByName["ether.fi"].RealizedCNY != "690.00" {
		t.Fatalf("unexpected ether.fi route stat: %+v", routeByName["ether.fi"])
	}
	if routeByName["onchain"].Count != 1 || routeByName["onchain"].RealizedCNY != "345.00" {
		t.Fatalf("unexpected onchain route stat: %+v", routeByName["onchain"])
	}
}

func TestComputeOfframpWorkspace_DefaultZeroCashbackWhenNoRules(t *testing.T) {
	raw := OfframpRawData{
		Settings: OfframpSettings{ID: 1, MonthlyFXLossAllowanceCNY: "200.00"},
		Channels: []OfframpChannel{
			{ID: 1, Code: "onchain", Name: "USDT 链上", UsageScope: OfframpScopeUSDT, Currency: "USDT", SortOrder: 10, IsActive: true},
			{ID: 2, Code: "BOCHK", Name: "中银香港", UsageScope: OfframpScopeHKD, Currency: "HKD", SortOrder: 20, IsActive: true},
		},
		CostPeriods: []OfframpCostPeriod{
			{ID: 1, PeriodCode: "COST-202611", InvestedCNY: "7000.00", PurchasedUSDT: "1000.0000"},
			{ID: 2, PeriodCode: "COST-202612", InvestedCNY: "0.00", PurchasedUSDT: "0.0000"},
		},
		Batches: []OfframpBatch{
			{
				ID:                1,
				BatchCode:         "WD-20261110-01",
				WithdrawalDate:    "2026-11-10",
				RouteSource:       "GBP路",
				RouteType:         OfframpRouteToHKD,
				RecordStatus:      OfframpStatusHKDOnly,
				StartUSDT:         "100.0000",
				CostPeriodCode:    "COST-202611",
				WiseArrivalAmount: strPtr("780.0000"),
				WiseFee:           strPtr("0.0000"),
			},
		},
		HKDUsages: []OfframpHKDUsage{
			{
				ID:          1,
				SeqNo:       1,
				EntryMode:   OfframpEntryAuto,
				PeriodInput: "2026-12",
				UsageType:   OfframpHKDCardSpend,
				ChannelCode: "BOCHK",
				UsedHKD:     strPtr("100.00"),
				SpendCNY:    strPtr("90.00"),
			},
		},
		USDTUsages: []OfframpUSDTUsage{
			{
				ID:          1,
				SeqNo:       1,
				PeriodInput: "2026-12",
				ChannelCode: "onchain",
				SpendCNY:    "146.00",
				GrossUSDC:   "22.114",
			},
		},
	}

	ws := ComputeOfframpWorkspace(raw)
	if !ws.Overview.ConservationBalanced || ws.Overview.ConservationDiffCNY != "0.000000" {
		t.Fatalf("expected balanced conservation, got balanced=%v diff=%s", ws.Overview.ConservationBalanced, ws.Overview.ConservationDiffCNY)
	}

	u := ws.USDTUsages[0]
	if u.CheckStatus != "OK" || u.AppliedCashbackRate == nil || *u.AppliedCashbackRate != "0.0000" || u.CashbackUSDC == nil || *u.CashbackUSDC != "0.00" {
		t.Fatalf("expected USDT usage OK with 0%% default cashback, got %+v", u)
	}
	h := ws.HKDUsages[0]
	if h.CheckStatus != "OK" || h.AppliedCashbackRate == nil || *h.AppliedCashbackRate != "0.0000" || h.CashbackHKD == nil || *h.CashbackHKD != "0.00" {
		t.Fatalf("expected HKD usage OK with 0%% default cashback, got %+v", h)
	}

	// Two USDT rows in the same month on a 0-rule channel must still trigger duplicate merge check
	rawDup := raw
	rawDup.USDTUsages = append(append([]OfframpUSDTUsage(nil), raw.USDTUsages...), OfframpUSDTUsage{
		ID:          2,
		SeqNo:       2,
		PeriodInput: "2026-12-15",
		ChannelCode: "onchain",
		SpendCNY:    "100.00",
		GrossUSDC:   "15.000",
	})
	wsDup := ComputeOfframpWorkspace(rawDup)
	if wsDup.USDTUsages[0].CheckStatus != "同月同档请合并" || wsDup.USDTUsages[1].CheckStatus != "同月同档请合并" {
		t.Fatalf("expected duplicate check for 0-rule USDT channel, got %q / %q", wsDup.USDTUsages[0].CheckStatus, wsDup.USDTUsages[1].CheckStatus)
	}

	// Whole-month ledger sync with no cashback rules returns a single YYYY-MM segment at 0.000000
	usdtAmt := "22.114"
	usdtCur := "USDT"
	preview, err := BuildOfframpLedgerSyncPreview(OfframpLedgerSyncBuildInput{
		ChannelCode:        "onchain",
		AccountID:          1,
		AccountName:        "链上钱包",
		StartDate:          "2026-12-01",
		EndDate:            "2026-12-31",
		IncludeTrips:       true,
		IsWholeMonthQuery:  true,
		ExpectedCurrencies: []string{"USD", "USDC", "USDT"},
		CashbackRules:      nil,
		ForeignMaxScale:    3,
		RawRows: []OfframpLedgerSyncRawRow{
			{
				OccurredAt: time.Date(2026, 12, 31, 2, 0, 0, 0, time.UTC),
				LocalDate:  "2026-12-31",
				Item: OfframpLedgerSyncItem{
					Source:          "transaction",
					ID:              1,
					AmountCNY:       "146.00",
					FeeCNY:          "0.00",
					ForeignAmount:   &usdtAmt,
					ForeignCurrency: &usdtCur,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected sync preview error: %v", err)
	}
	if len(preview.Segments) != 1 || preview.HasMultipleSegments || preview.CrossesRateChange {
		t.Fatalf("expected single segment without rate change, got %+v", preview)
	}
	seg := preview.Segments[0]
	if seg.PeriodInput != "2026-12" || seg.CashbackRate == nil || *seg.CashbackRate != "0.000000" {
		t.Fatalf("expected periodInput=2026-12 and cashbackRate=0.000000, got %+v", seg)
	}
}
