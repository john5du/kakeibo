package domain

import (
	"math/big"
	"sort"
	"strings"
)

// =========================================================================
// STAGE 4: Batch Finalization & Global P&L Summary
// =========================================================================

func finalizeBatchMetrics(
	batchWorks []*batchWork,
	accum allocationAccum,
	pendingAuditBatches map[string]bool,
) {
	for idx, bw := range batchWorks {
		b := bw.batch

		if bw.hkdArrival != nil && bw.startUSDT.Sign() > 0 {
			bw.hkdStageRate = ratDiv(bw.hkdArrival, bw.startUSDT)
		}

		if bw.poolCurrency == "HKD" {
			applyHKDBatchAllocations(bw, accum)
		} else if b.RecordStatus != OfframpStatusVoid {
			bw.cashbackHKD = new(big.Rat)
			if b.RouteType == OfframpRouteDirectCNY && bw.poolCheckCode == OfframpCheckOK {
				bw.realizedCNY = bw.directCNYArrival
				bw.realizedCostCNY = bw.batchTotalCostCNY
			}
		}

		resolveBatchClosureStatus(bw)

		if bw.closureCode == OfframpClosureClosed && bw.realizedCNY != nil && bw.startUSDT.Sign() > 0 {
			bw.actualCombRate = ratDiv(bw.realizedCNY, bw.startUSDT)
		}
		if b.RecordStatus != OfframpStatusVoid && bw.realizedCNY != nil && bw.realizedCostCNY != nil {
			bw.costDiffCNY = ratSub(bw.realizedCNY, bw.realizedCostCNY)
			if bw.realizedCostCNY.Sign() > 0 {
				bw.costDiffRatio = ratDiv(bw.costDiffCNY, bw.realizedCostCNY)
			}
		}

		resolveBatchCheckStatus(bw, pendingAuditBatches)
		bw.priorityScore = computeBatchPriorityScore(bw, idx)
	}
}

func applyHKDBatchAllocations(bw *batchWork, accum allocationAccum) {
	bid := bw.batch.ID

	if used := accum.batchUsedHKD[bid]; used != nil {
		bw.usedHKD = used
	} else {
		bw.usedHKD = new(big.Rat)
	}
	if s := accum.batchSpendHKD[bid]; s != nil {
		bw.spendUsedHKD = s
	} else {
		bw.spendUsedHKD = new(big.Rat)
	}
	if f := accum.batchFXHKD[bid]; f != nil {
		bw.fxUsedHKD = f
	} else {
		bw.fxUsedHKD = new(big.Rat)
	}
	if sc := accum.batchSpendCNY[bid]; sc != nil && bw.spendUsedHKD.Sign() > 0 {
		bw.spendRealizedCNY = sc
	}
	if fc := accum.batchFXCNY[bid]; fc != nil && bw.fxUsedHKD.Sign() > 0 {
		bw.fxRealizedCNY = fc
	}

	bw.realizedCNY = new(big.Rat)
	if bw.spendRealizedCNY != nil {
		bw.realizedCNY = ratAdd(bw.realizedCNY, bw.spendRealizedCNY)
	}
	if bw.fxRealizedCNY != nil {
		bw.realizedCNY = ratAdd(bw.realizedCNY, bw.fxRealizedCNY)
	}
	if rc := accum.batchCostCNY[bid]; rc != nil {
		bw.realizedCostCNY = rc
	} else {
		bw.realizedCostCNY = new(big.Rat)
	}

	remHKD := roundRatHalfUp(ratSub(bw.poolInAmount, bw.usedHKD), 8)
	if ratAbs(remHKD).Cmp(ratQtyEps) < 0 {
		remHKD = new(big.Rat)
	}
	bw.remainingHKD = remHKD

	if bw.batchTotalCostCNY != nil && bw.realizedCostCNY != nil {
		remCost := ratSub(bw.batchTotalCostCNY, bw.realizedCostCNY)
		if bw.remainingHKD.Sign() == 0 && ratAbs(remCost).Cmp(ratCostEps) < 0 {
			remCost = new(big.Rat)
		}
		bw.remainingCostCNY = remCost
	}
	if cb := accum.batchCashbackHKD[bid]; cb != nil {
		bw.cashbackHKD = cb
	} else {
		bw.cashbackHKD = new(big.Rat)
	}
}

func resolveBatchClosureStatus(bw *batchWork) {
	switch {
	case bw.poolCheckCode == OfframpCheckInTransit:
		bw.closureCode, bw.closureStatus = OfframpClosureInTransit, "在途"
	case bw.poolCheckCode == OfframpCheckVoid:
		bw.closureCode, bw.closureStatus = OfframpClosureVoid, "作废"
	case bw.poolCheckCode != OfframpCheckOK:
		bw.closureCode, bw.closureStatus = OfframpClosureNotArrived, "未到账"
	case bw.batch.RouteType == OfframpRouteDirectCNY:
		bw.closureCode, bw.closureStatus = OfframpClosureClosed, "已闭环"
	case bw.remainingHKD != nil && bw.remainingHKD.Sign() < 0:
		bw.closureCode, bw.closureStatus = OfframpClosureOverAllocated, "去向超额"
	case bw.remainingHKD != nil && bw.remainingHKD.Sign() == 0:
		bw.closureCode, bw.closureStatus = OfframpClosureClosed, "已闭环"
	case bw.usedHKD != nil && bw.usedHKD.Sign() > 0:
		bw.closureCode, bw.closureStatus = OfframpClosurePartial, "部分闭环"
	default:
		bw.closureCode, bw.closureStatus = OfframpClosureNotStarted, "未开始消化"
	}
}

func resolveBatchCheckStatus(bw *batchWork, pendingAuditBatches map[string]bool) {
	b := bw.batch
	switch {
	case bw.poolCheckCode == OfframpCheckVoid:
		bw.checkCode, bw.checkStatus = OfframpCheckNone, ""
	case bw.poolCheckCode != OfframpCheckOK && bw.poolCheckCode != OfframpCheckInTransit:
		bw.checkCode, bw.checkStatus = bw.poolCheckCode, bw.poolCheck
	case pendingAuditBatches[b.BatchCode]:
		bw.checkCode, bw.checkStatus = OfframpCheckPendingAudit, "换汇待核"
	case bw.poolCurrency == "HKD" && bw.pinnedReserved.Cmp(bw.poolInAmount) > 0:
		bw.checkCode, bw.checkStatus = OfframpCheckError, "原批余额不足"
	case b.RecordStatus == OfframpStatusCompleted && bw.remainingHKD != nil && bw.remainingHKD.Sign() > 0:
		bw.checkCode, bw.checkStatus = OfframpCheckError, "已完成仍有余额"
	default:
		bw.checkCode, bw.checkStatus = OfframpCheckOK, "OK"
	}
}

func computeBatchPriorityScore(bw *batchWork, idx int) int {
	switch {
	case bw.batch.RecordStatus == OfframpStatusVoid:
		return 1_000_000_000
	case bw.checkCode != OfframpCheckNone && bw.checkCode != OfframpCheckOK:
		return 1000 + idx
	case bw.closureCode == OfframpClosurePartial:
		return 2000 + idx
	case bw.closureCode == OfframpClosureNotArrived || bw.closureCode == OfframpClosureInTransit:
		return 3000 + idx
	case bw.closureCode == OfframpClosureNotStarted:
		return 4000 + idx
	default:
		return 1_000_000_000
	}
}

type periodSummaryMetrics struct {
	totalInvestedCNY   *big.Rat
	totalPurchasedUSDT *big.Rat
	validBuyMonths     int
	latestPeriodCode   string
	holdingUSDT        *big.Rat
	holdingCostCNY     *big.Rat
	poolAvgCost        *big.Rat
	histBuyAvg         *big.Rat
}

func summarizePeriodMetrics(periodWorks []*periodWork) periodSummaryMetrics {
	m := periodSummaryMetrics{
		totalInvestedCNY:   new(big.Rat),
		totalPurchasedUSDT: new(big.Rat),
		holdingUSDT:        new(big.Rat),
		holdingCostCNY:     new(big.Rat),
	}
	var latestPeriod *periodWork
	for _, pw := range periodWorks {
		m.totalInvestedCNY = ratAdd(m.totalInvestedCNY, pw.investedCNY)
		m.totalPurchasedUSDT = ratAdd(m.totalPurchasedUSDT, pw.purchasedUSDT)
		if pw.isValidBuyMonth {
			m.validBuyMonths++
		}
		latestPeriod = pw
	}
	if latestPeriod != nil {
		m.latestPeriodCode = latestPeriod.period.PeriodCode
		if latestPeriod.endingUSDT != nil {
			m.holdingUSDT = new(big.Rat).Set(latestPeriod.endingUSDT)
		}
		if latestPeriod.endingCostCNY != nil {
			m.holdingCostCNY = new(big.Rat).Set(latestPeriod.endingCostCNY)
		}
	}
	if m.holdingUSDT.Sign() > 0 {
		m.poolAvgCost = ratDiv(m.holdingCostCNY, m.holdingUSDT)
	}
	if m.totalPurchasedUSDT.Sign() > 0 {
		m.histBuyAvg = ratDiv(m.totalInvestedCNY, m.totalPurchasedUSDT)
	}
	return m
}

type directUsageSummaryMetrics struct {
	totalDirectOutUSDT      *big.Rat
	totalDirectRealCNY      *big.Rat
	totalDirectCostCNY      *big.Rat
	totalDirectCashbackUSDC *big.Rat
	totalUSDTPaymentFeeCNY  *big.Rat
	okDirectCount           int
}

func summarizeDirectUsageMetrics(usdtWorks []*usdtWork) directUsageSummaryMetrics {
	m := directUsageSummaryMetrics{
		totalDirectOutUSDT:      new(big.Rat),
		totalDirectRealCNY:      new(big.Rat),
		totalDirectCostCNY:      new(big.Rat),
		totalDirectCashbackUSDC: new(big.Rat),
		totalUSDTPaymentFeeCNY:  new(big.Rat),
	}
	for _, w := range usdtWorks {
		if w.checkCode != OfframpCheckOK {
			continue
		}
		m.okDirectCount++
		m.totalDirectOutUSDT = ratAdd(m.totalDirectOutUSDT, w.netUSDC)
		m.totalDirectRealCNY = ratAdd(m.totalDirectRealCNY, w.spendCNY)
		m.totalDirectCostCNY = ratAdd(m.totalDirectCostCNY, w.netCostCNY)
		if w.cashbackUSDC != nil {
			m.totalDirectCashbackUSDC = ratAdd(m.totalDirectCashbackUSDC, w.cashbackUSDC)
		}
		if w.feeCNY != nil && w.feeCNY.Sign() > 0 {
			m.totalUSDTPaymentFeeCNY = ratAdd(m.totalUSDTPaymentFeeCNY, w.feeCNY)
		}
	}
	return m
}

type batchSummaryMetrics struct {
	totalBatchOutUSDT   *big.Rat
	hkdPoolRemHKD       *big.Rat
	hkdPoolRemCost      *big.Rat
	inTransitUSDT       *big.Rat
	inTransitCost       *big.Rat
	batchRealCNY        *big.Rat
	batchRealCostCNY    *big.Rat
	closedBatchUSDT     *big.Rat
	closedBatchRealCNY  *big.Rat
	directCNYBatchUSDT  *big.Rat
	directCNYBatchReal  *big.Rat
	directCNYBatchCost  *big.Rat
	directCNYBatchCount int
	activeBatchCount    int
	openBatchCount      int
}

func summarizeBatchMetrics(batchWorks []*batchWork) batchSummaryMetrics {
	m := batchSummaryMetrics{
		totalBatchOutUSDT:  new(big.Rat),
		hkdPoolRemHKD:      new(big.Rat),
		hkdPoolRemCost:     new(big.Rat),
		inTransitUSDT:      new(big.Rat),
		inTransitCost:      new(big.Rat),
		batchRealCNY:       new(big.Rat),
		batchRealCostCNY:   new(big.Rat),
		closedBatchUSDT:    new(big.Rat),
		closedBatchRealCNY: new(big.Rat),
		directCNYBatchUSDT: new(big.Rat),
		directCNYBatchReal: new(big.Rat),
		directCNYBatchCost: new(big.Rat),
	}
	for _, bw := range batchWorks {
		if bw.batch.RecordStatus == OfframpStatusVoid {
			continue
		}
		m.activeBatchCount++
		m.totalBatchOutUSDT = ratAdd(m.totalBatchOutUSDT, bw.startUSDT)
		if bw.poolCurrency == "HKD" {
			m.hkdPoolRemHKD = ratAdd(m.hkdPoolRemHKD, bw.remainingHKD)
			m.hkdPoolRemCost = ratAdd(m.hkdPoolRemCost, bw.remainingCostCNY)
		}
		if bw.batch.RecordStatus == OfframpStatusInTransit {
			m.inTransitUSDT = ratAdd(m.inTransitUSDT, bw.startUSDT)
			if bw.batchTotalCostCNY != nil {
				m.inTransitCost = ratAdd(m.inTransitCost, bw.batchTotalCostCNY)
			}
		}
		if bw.realizedCNY != nil {
			m.batchRealCNY = ratAdd(m.batchRealCNY, bw.realizedCNY)
		}
		if bw.realizedCostCNY != nil {
			m.batchRealCostCNY = ratAdd(m.batchRealCostCNY, bw.realizedCostCNY)
		}
		switch bw.closureCode {
		case OfframpClosureClosed:
			m.closedBatchUSDT = ratAdd(m.closedBatchUSDT, bw.startUSDT)
			if bw.realizedCNY != nil {
				m.closedBatchRealCNY = ratAdd(m.closedBatchRealCNY, bw.realizedCNY)
			}
			if bw.batch.RouteType == OfframpRouteDirectCNY {
				m.directCNYBatchCount++
				m.directCNYBatchUSDT = ratAdd(m.directCNYBatchUSDT, bw.startUSDT)
				if bw.realizedCNY != nil {
					m.directCNYBatchReal = ratAdd(m.directCNYBatchReal, bw.realizedCNY)
				}
				if bw.realizedCostCNY != nil {
					m.directCNYBatchCost = ratAdd(m.directCNYBatchCost, bw.realizedCostCNY)
				}
			}
		case OfframpClosureNotArrived,
			OfframpClosureNotStarted,
			OfframpClosurePartial,
			OfframpClosureInTransit,
			OfframpClosureOverAllocated:
			m.openBatchCount++
		}
	}
	return m
}

func buildPoolRows(
	holdingUSDT, holdingCostCNY *big.Rat,
	totalDirectOutUSDT, totalDirectCostCNY *big.Rat,
	hkdPoolRemHKD, hkdPoolRemCost *big.Rat,
	inTransitUSDT, inTransitCost *big.Rat,
) []OfframpPoolRow {
	return []OfframpPoolRow{
		{
			Key:      "usdt_pool",
			Label:    "USDT 统一原池",
			Quantity: formatRatTrimmed(holdingUSDT, 2, 4),
			Currency: "USDT",
			CostCNY:  FormatRatFixed(holdingCostCNY, 2),
		},
		{
			Key:      "direct_spend",
			Label:    "直刷累计净用（已扣）",
			Quantity: formatRatTrimmed(totalDirectOutUSDT, 2, 3),
			Currency: "USDT/USDC",
			CostCNY:  FormatRatFixed(totalDirectCostCNY, 2),
		},
		{
			Key:      "hkd_pool",
			Label:    "HKD 池（已入账）",
			Quantity: formatRatTrimmed(hkdPoolRemHKD, 2, 4),
			Currency: "HKD",
			CostCNY:  FormatRatFixed(hkdPoolRemCost, 2),
		},
		{
			Key:      "in_transit",
			Label:    "在途出金（起始数量）",
			Quantity: formatRatTrimmed(inTransitUSDT, 2, 3),
			Currency: "USDT",
			CostCNY:  FormatRatFixed(inTransitCost, 2),
		},
	}
}

func summarizeOfframpPnL(
	settings OfframpSettings,
	channels []OfframpChannel,
	channelByCode map[string]OfframpChannel,
	periodWorks []*periodWork,
	batchWorks []*batchWork,
	hkdWorks []*hkdWork,
	allAllocs []allocInternal,
	usdtWorks []*usdtWork,
) offrampPnLSummary {
	pm := summarizePeriodMetrics(periodWorks)
	dm := summarizeDirectUsageMetrics(usdtWorks)
	bm := summarizeBatchMetrics(batchWorks)

	totalRealizedCNY := ratAdd(bm.batchRealCNY, dm.totalDirectRealCNY)
	totalRealizedCostCNY := ratAdd(bm.batchRealCostCNY, dm.totalDirectCostCNY)
	realizedCostDiffCNY := ratSub(totalRealizedCNY, totalRealizedCostCNY)
	var realizedCostDiffRatio *big.Rat
	if totalRealizedCostCNY.Sign() > 0 {
		realizedCostDiffRatio = ratDiv(realizedCostDiffCNY, totalRealizedCostCNY)
	}

	var closedOfframpRate *big.Rat
	if bm.closedBatchUSDT.Sign() > 0 {
		closedOfframpRate = ratDiv(bm.closedBatchRealCNY, bm.closedBatchUSDT)
	}

	monthlyAllowance := mustParseRat(settings.MonthlyFXLossAllowanceCNY)
	totalAllowance := roundRatHalfUp(ratMul(monthlyAllowance, big.NewRat(int64(pm.validBuyMonths), 1)), 2)
	lossDrag := ratMin(ratZero, realizedCostDiffCNY)
	remainingAllowance := roundRatHalfUp(ratAdd(totalAllowance, lossDrag), 2)

	realizedBreakdown, totalCashbackHKD, totalHKDPaymentFeeCNY, spendCrossUsages, fxCrossUsages := buildRealizedBreakdown(
		allAllocs,
		hkdWorks,
		usdtWorks,
		channels,
		channelByCode,
		bm.directCNYBatchUSDT,
		bm.directCNYBatchReal,
		bm.directCNYBatchCost,
		bm.directCNYBatchCount,
		totalRealizedCNY,
		totalRealizedCostCNY,
	)

	totalPaymentFeeCNY := ratAdd(totalHKDPaymentFeeCNY, dm.totalUSDTPaymentFeeCNY)
	exFeeRealizedCNY := ratAdd(totalRealizedCNY, totalPaymentFeeCNY)
	exFeeRealizedCostDiffCNY := ratAdd(realizedCostDiffCNY, totalPaymentFeeCNY)
	var exFeeRealizedCostDiffRatio *big.Rat
	if totalRealizedCostCNY.Sign() > 0 {
		exFeeRealizedCostDiffRatio = ratDiv(exFeeRealizedCostDiffCNY, totalRealizedCostCNY)
	}

	routeStats := buildRouteStats(batchWorks, usdtWorks)
	pools := buildPoolRows(
		pm.holdingUSDT, pm.holdingCostCNY,
		dm.totalDirectOutUSDT, dm.totalDirectCostCNY,
		bm.hkdPoolRemHKD, bm.hkdPoolRemCost,
		bm.inTransitUSDT, bm.inTransitCost,
	)

	return offrampPnLSummary{
		totalInvestedCNY:           pm.totalInvestedCNY,
		totalPurchasedUSDT:         pm.totalPurchasedUSDT,
		validBuyMonths:             pm.validBuyMonths,
		latestPeriodCode:           pm.latestPeriodCode,
		holdingUSDT:                pm.holdingUSDT,
		holdingCostCNY:             pm.holdingCostCNY,
		poolAvgCost:                pm.poolAvgCost,
		histBuyAvg:                 pm.histBuyAvg,
		totalDirectOutUSDT:         dm.totalDirectOutUSDT,
		totalDirectCashbackUSDC:    dm.totalDirectCashbackUSDC,
		totalBatchOutUSDT:          bm.totalBatchOutUSDT,
		hkdPoolRemHKD:              bm.hkdPoolRemHKD,
		hkdPoolRemCost:             bm.hkdPoolRemCost,
		inTransitUSDT:              bm.inTransitUSDT,
		inTransitCost:              bm.inTransitCost,
		totalRealizedCNY:           totalRealizedCNY,
		totalRealizedCostCNY:       totalRealizedCostCNY,
		realizedCostDiffCNY:        realizedCostDiffCNY,
		realizedCostDiffRatio:      realizedCostDiffRatio,
		closedOfframpRate:          closedOfframpRate,
		activeBatchCount:           bm.activeBatchCount,
		openBatchCount:             bm.openBatchCount,
		monthlyAllowance:           monthlyAllowance,
		totalAllowance:             totalAllowance,
		remainingAllowance:         remainingAllowance,
		totalCashbackHKD:           totalCashbackHKD,
		totalHKDPaymentFeeCNY:      totalHKDPaymentFeeCNY,
		totalUSDTPaymentFeeCNY:     dm.totalUSDTPaymentFeeCNY,
		totalPaymentFeeCNY:         totalPaymentFeeCNY,
		exFeeRealizedCNY:           exFeeRealizedCNY,
		exFeeRealizedCostDiffCNY:   exFeeRealizedCostDiffCNY,
		exFeeRealizedCostDiffRatio: exFeeRealizedCostDiffRatio,
		spendCrossUsages:           spendCrossUsages,
		fxCrossUsages:              fxCrossUsages,
		pools:                      pools,
		realizedBreakdown:          realizedBreakdown,
		routeStats:                 routeStats,
	}
}

func formatRealizedRow(key, label, cur string, qty *big.Rat, qtyMaxScale int, real, cost, fee *big.Rat, count int) OfframpRealizedRow {
	diff := ratSub(real, cost)
	var ratio *big.Rat
	if cost.Sign() > 0 {
		ratio = ratDiv(diff, cost)
	}
	if fee == nil {
		fee = ratZero
	}
	var exFeeDiff *string
	var exFeePct *string
	if fee.Sign() > 0 {
		exDiff := ratAdd(diff, fee)
		s := FormatRatFixed(exDiff, 2)
		exFeeDiff = &s
		if cost.Sign() > 0 {
			exFeePct = formatPctPtr(ratDiv(exDiff, cost))
		}
	}
	var qtyPtr *string
	if qty != nil {
		s := formatRatTrimmed(qty, 2, qtyMaxScale)
		qtyPtr = &s
	}
	return OfframpRealizedRow{
		Key:              key,
		Label:            label,
		Currency:         cur,
		NetQuantity:      qtyPtr,
		RealizedCNY:      FormatRatFixed(real, 2),
		RealizedCostCNY:  FormatRatFixed(cost, 2),
		CostDiffCNY:      FormatRatFixed(diff, 2),
		CostDiffPct:      formatPctPtr(ratio),
		FeeCNY:           FormatRatFixed(fee, 2),
		ExFeeCostDiffCNY: exFeeDiff,
		ExFeeCostDiffPct: exFeePct,
		Count:            count,
	}
}

type directBreakdownAgg struct {
	qty   *big.Rat
	real  *big.Rat
	cost  *big.Rat
	fee   *big.Rat
	count int
}

func newDirectBreakdownAgg() *directBreakdownAgg {
	return &directBreakdownAgg{
		qty:  new(big.Rat),
		real: new(big.Rat),
		cost: new(big.Rat),
		fee:  new(big.Rat),
	}
}

func buildRealizedBreakdown(
	allAllocs []allocInternal,
	hkdWorks []*hkdWork,
	usdtWorks []*usdtWork,
	channels []OfframpChannel,
	channelByCode map[string]OfframpChannel,
	directCNYBatchUSDT *big.Rat,
	directCNYBatchReal *big.Rat,
	directCNYBatchCost *big.Rat,
	directCNYBatchCount int,
	totalRealizedCNY *big.Rat,
	totalRealizedCostCNY *big.Rat,
) ([]OfframpRealizedRow, *big.Rat, *big.Rat, int, int) {
	hkdSpendQty := new(big.Rat)
	hkdSpendReal := new(big.Rat)
	hkdSpendCost := new(big.Rat)
	hkdSpendFee := new(big.Rat)
	hkdFXQty := new(big.Rat)
	hkdFXReal := new(big.Rat)
	hkdFXCost := new(big.Rat)
	totalCashbackHKD := new(big.Rat)
	for _, a := range allAllocs {
		totalCashbackHKD = ratAdd(totalCashbackHKD, a.cashbackHKD)
		if a.usage.usage.UsageType == OfframpHKDCardSpend {
			hkdSpendQty = ratAdd(hkdSpendQty, a.allocatedHKD)
			hkdSpendReal = ratAdd(hkdSpendReal, a.realizedCNY)
			hkdSpendCost = ratAdd(hkdSpendCost, a.costCNY)
		} else if a.usage.usage.UsageType == OfframpHKDFXToCNY {
			hkdFXQty = ratAdd(hkdFXQty, a.allocatedHKD)
			hkdFXReal = ratAdd(hkdFXReal, a.realizedCNY)
			hkdFXCost = ratAdd(hkdFXCost, a.costCNY)
		}
	}

	hkdSpendCount := 0
	hkdFXCount := 0
	spendCrossUsages := 0
	fxCrossUsages := 0
	for _, w := range hkdWorks {
		if w.checkCode != OfframpCheckOK {
			continue
		}
		if w.usage.UsageType == OfframpHKDCardSpend {
			hkdSpendCount++
			if w.feeCNY != nil && w.feeCNY.Sign() > 0 {
				hkdSpendFee = ratAdd(hkdSpendFee, w.feeCNY)
			}
			if len(w.allocs) > 1 {
				spendCrossUsages++
			}
		} else if w.usage.UsageType == OfframpHKDFXToCNY {
			hkdFXCount++
			if len(w.allocs) > 1 {
				fxCrossUsages++
			}
		}
	}

	directBuckets := make(map[string]*directBreakdownAgg)
	totalUSDTPaymentFeeCNY := new(big.Rat)
	totalOKDirectCount := 0
	for _, w := range usdtWorks {
		if w.checkCode != OfframpCheckOK {
			continue
		}
		code := strings.TrimSpace(w.usage.ChannelCode)
		if code == "" {
			code = OfframpDefaultUSDTChannel
		}
		b := directBuckets[code]
		if b == nil {
			b = newDirectBreakdownAgg()
			directBuckets[code] = b
		}
		b.qty = ratAdd(b.qty, w.netUSDC)
		b.real = ratAdd(b.real, w.spendCNY)
		b.cost = ratAdd(b.cost, w.netCostCNY)
		if w.feeCNY != nil && w.feeCNY.Sign() > 0 {
			b.fee = ratAdd(b.fee, w.feeCNY)
			totalUSDTPaymentFeeCNY = ratAdd(totalUSDTPaymentFeeCNY, w.feeCNY)
		}
		b.count++
		totalOKDirectCount++
	}

	orderedDirectCodes := make([]string, 0, len(directBuckets)+1)
	seenDirect := make(map[string]bool, len(directBuckets)+1)
	for _, ch := range channels {
		if ch.UsageScope != OfframpScopeUSDT {
			continue
		}
		if seenDirect[ch.Code] {
			continue
		}
		b := directBuckets[ch.Code]
		if ch.Code == OfframpDefaultUSDTChannel || (b != nil && b.count > 0) {
			seenDirect[ch.Code] = true
			orderedDirectCodes = append(orderedDirectCodes, ch.Code)
		}
	}
	var extraDirectCodes []string
	for code, b := range directBuckets {
		if !seenDirect[code] && b.count > 0 {
			seenDirect[code] = true
			extraDirectCodes = append(extraDirectCodes, code)
		}
	}
	sort.Strings(extraDirectCodes)
	orderedDirectCodes = append(orderedDirectCodes, extraDirectCodes...)
	if len(orderedDirectCodes) == 0 {
		orderedDirectCodes = []string{OfframpDefaultUSDTChannel}
	}

	totalFee := ratAdd(hkdSpendFee, totalUSDTPaymentFeeCNY)
	rows := make([]OfframpRealizedRow, 0, 4+len(orderedDirectCodes))
	rows = append(rows,
		formatRealizedRow("hkd_spend", "HKD 消费", "HKD", hkdSpendQty, 2, hkdSpendReal, hkdSpendCost, hkdSpendFee, hkdSpendCount),
		formatRealizedRow("hkd_fx", "HKD 换汇", "HKD", hkdFXQty, 2, hkdFXReal, hkdFXCost, ratZero, hkdFXCount),
	)
	for _, code := range orderedDirectCodes {
		b := directBuckets[code]
		if b == nil {
			b = newDirectBreakdownAgg()
		}
		key := "usdt_spend:" + code
		if code == OfframpDefaultUSDTChannel {
			key = "etherfi_spend"
		}
		ch, ok := channelByCode[code]
		displayName := code
		if ok && strings.TrimSpace(ch.Name) != "" {
			displayName = strings.TrimSpace(ch.Name)
		}
		currency := "USDT/USDC"
		if ok && strings.TrimSpace(ch.Currency) != "" {
			currency = strings.ToUpper(strings.TrimSpace(ch.Currency))
		}
		rows = append(rows, formatRealizedRow(key, displayName+" 消费", currency, b.qty, 3, b.real, b.cost, b.fee, b.count))
	}
	rows = append(rows,
		formatRealizedRow("direct_cny", "直出 CNY", "USDT", directCNYBatchUSDT, 3, directCNYBatchReal, directCNYBatchCost, ratZero, directCNYBatchCount),
		formatRealizedRow("total", "合计", "", nil, 2, totalRealizedCNY, totalRealizedCostCNY, totalFee, hkdSpendCount+hkdFXCount+totalOKDirectCount+directCNYBatchCount),
	)

	return rows, totalCashbackHKD, hkdSpendFee, spendCrossUsages, fxCrossUsages
}
