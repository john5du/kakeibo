package domain

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// =========================================================================
// STAGE 4: Batch Finalization & Global P&L / Route Summary
// =========================================================================

func finalizeBatchMetrics(
	batchWorks []*batchWork,
	accum allocationAccum,
	pendingAuditBatches map[string]bool,
) {
	for idx, bw := range batchWorks {
		b := bw.batch
		bid := b.ID

		if bw.hkdArrival != nil && bw.startUSDT.Sign() > 0 {
			bw.hkdStageRate = ratDiv(bw.hkdArrival, bw.startUSDT)
		}

		if bw.poolCurrency == "HKD" {
			used := accum.batchUsedHKD[bid]
			if used == nil {
				used = new(big.Rat)
			}
			bw.usedHKD = used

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
		} else if b.RecordStatus != OfframpStatusVoid {
			bw.cashbackHKD = new(big.Rat)
			if b.RouteType == OfframpRouteDirectCNY && bw.poolCheckCode == OfframpCheckOK {
				bw.realizedCNY = bw.directCNYArrival
				bw.realizedCostCNY = bw.batchTotalCostCNY
			}
		}

		// Closure status
		switch {
		case bw.poolCheckCode == OfframpCheckNone:
			bw.closureCode, bw.closureStatus = OfframpClosureNone, ""
		case bw.poolCheckCode == OfframpCheckInTransit:
			bw.closureCode, bw.closureStatus = OfframpClosureInTransit, "在途"
		case bw.poolCheckCode == OfframpCheckVoid:
			bw.closureCode, bw.closureStatus = OfframpClosureVoid, "作废"
		case bw.poolCheckCode != OfframpCheckOK:
			bw.closureCode, bw.closureStatus = OfframpClosureNotArrived, "未到账"
		case b.RouteType == OfframpRouteDirectCNY:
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

		if bw.closureCode == OfframpClosureClosed && bw.realizedCNY != nil && bw.startUSDT.Sign() > 0 {
			bw.actualCombRate = ratDiv(bw.realizedCNY, bw.startUSDT)
		}
		if b.RecordStatus != OfframpStatusVoid && bw.realizedCNY != nil && bw.realizedCostCNY != nil {
			bw.costDiffCNY = ratSub(bw.realizedCNY, bw.realizedCostCNY)
			if bw.realizedCostCNY.Sign() > 0 {
				bw.costDiffRatio = ratDiv(bw.costDiffCNY, bw.realizedCostCNY)
			}
		}

		// Batch check status
		switch {
		case bw.poolCheckCode == OfframpCheckNone || bw.poolCheckCode == OfframpCheckVoid:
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

		// Priority score
		switch {
		case b.RecordStatus == OfframpStatusVoid:
			bw.priorityScore = 1_000_000_000
		case bw.checkCode != OfframpCheckNone && bw.checkCode != OfframpCheckOK:
			bw.priorityScore = 1000 + idx
		case bw.closureCode == OfframpClosurePartial:
			bw.priorityScore = 2000 + idx
		case bw.closureCode == OfframpClosureNotArrived || bw.closureCode == OfframpClosureInTransit:
			bw.priorityScore = 3000 + idx
		case bw.closureCode == OfframpClosureNotStarted:
			bw.priorityScore = 4000 + idx
		default:
			bw.priorityScore = 1_000_000_000
		}
	}
}

func summarizeOfframpPnL(
	settings OfframpSettings,
	periodWorks []*periodWork,
	batchWorks []*batchWork,
	hkdWorks []*hkdWork,
	allAllocs []allocInternal,
	usdtWorks []*usdtWork,
) offrampPnLSummary {
	totalInvestedCNY := new(big.Rat)
	totalPurchasedUSDT := new(big.Rat)
	validBuyMonths := 0
	var latestPeriod *periodWork
	for _, pw := range periodWorks {
		totalInvestedCNY = ratAdd(totalInvestedCNY, pw.investedCNY)
		totalPurchasedUSDT = ratAdd(totalPurchasedUSDT, pw.purchasedUSDT)
		if pw.isValidBuyMonth {
			validBuyMonths++
		}
		latestPeriod = pw
	}

	holdingUSDT := new(big.Rat)
	holdingCostCNY := new(big.Rat)
	latestPeriodCode := ""
	if latestPeriod != nil {
		latestPeriodCode = latestPeriod.period.PeriodCode
		if latestPeriod.endingUSDT != nil {
			holdingUSDT = new(big.Rat).Set(latestPeriod.endingUSDT)
		}
		if latestPeriod.endingCostCNY != nil {
			holdingCostCNY = new(big.Rat).Set(latestPeriod.endingCostCNY)
		}
	}
	var poolAvgCost *big.Rat
	if holdingUSDT.Sign() > 0 {
		poolAvgCost = ratDiv(holdingCostCNY, holdingUSDT)
	}
	var histBuyAvg *big.Rat
	if totalPurchasedUSDT.Sign() > 0 {
		histBuyAvg = ratDiv(totalInvestedCNY, totalPurchasedUSDT)
	}

	totalDirectOutUSDT := new(big.Rat)
	totalDirectRealCNY := new(big.Rat)
	totalDirectCostCNY := new(big.Rat)
	totalDirectCashbackUSDC := new(big.Rat)
	totalUSDTPaymentFeeCNY := new(big.Rat)
	okDirectCount := 0
	for _, w := range usdtWorks {
		if w.checkCode == OfframpCheckOK {
			okDirectCount++
			totalDirectOutUSDT = ratAdd(totalDirectOutUSDT, w.netUSDC)
			totalDirectRealCNY = ratAdd(totalDirectRealCNY, w.spendCNY)
			totalDirectCostCNY = ratAdd(totalDirectCostCNY, w.netCostCNY)
			if w.cashbackUSDC != nil {
				totalDirectCashbackUSDC = ratAdd(totalDirectCashbackUSDC, w.cashbackUSDC)
			}
			if w.feeCNY != nil && w.feeCNY.Sign() > 0 {
				totalUSDTPaymentFeeCNY = ratAdd(totalUSDTPaymentFeeCNY, w.feeCNY)
			}
		}
	}

	totalBatchOutUSDT := new(big.Rat)
	hkdPoolRemHKD := new(big.Rat)
	hkdPoolRemCost := new(big.Rat)
	inTransitUSDT := new(big.Rat)
	inTransitCost := new(big.Rat)
	batchRealCNY := new(big.Rat)
	batchRealCostCNY := new(big.Rat)
	closedBatchUSDT := new(big.Rat)
	closedBatchRealCNY := new(big.Rat)
	directCNYBatchUSDT := new(big.Rat)
	directCNYBatchReal := new(big.Rat)
	directCNYBatchCost := new(big.Rat)
	directCNYBatchCount := 0
	activeBatchCount := 0
	openBatchCount := 0

	for _, bw := range batchWorks {
		if bw.batch.RecordStatus == OfframpStatusVoid {
			continue
		}
		activeBatchCount++
		totalBatchOutUSDT = ratAdd(totalBatchOutUSDT, bw.startUSDT)
		if bw.poolCurrency == "HKD" {
			hkdPoolRemHKD = ratAdd(hkdPoolRemHKD, bw.remainingHKD)
			hkdPoolRemCost = ratAdd(hkdPoolRemCost, bw.remainingCostCNY)
		}
		if bw.batch.RecordStatus == OfframpStatusInTransit {
			inTransitUSDT = ratAdd(inTransitUSDT, bw.startUSDT)
			if bw.batchTotalCostCNY != nil {
				inTransitCost = ratAdd(inTransitCost, bw.batchTotalCostCNY)
			}
		}
		if bw.realizedCNY != nil {
			batchRealCNY = ratAdd(batchRealCNY, bw.realizedCNY)
		}
		if bw.realizedCostCNY != nil {
			batchRealCostCNY = ratAdd(batchRealCostCNY, bw.realizedCostCNY)
		}
		switch bw.closureCode {
		case OfframpClosureClosed:
			closedBatchUSDT = ratAdd(closedBatchUSDT, bw.startUSDT)
			if bw.realizedCNY != nil {
				closedBatchRealCNY = ratAdd(closedBatchRealCNY, bw.realizedCNY)
			}
			if bw.batch.RouteType == OfframpRouteDirectCNY {
				directCNYBatchCount++
				directCNYBatchUSDT = ratAdd(directCNYBatchUSDT, bw.startUSDT)
				if bw.realizedCNY != nil {
					directCNYBatchReal = ratAdd(directCNYBatchReal, bw.realizedCNY)
				}
				if bw.realizedCostCNY != nil {
					directCNYBatchCost = ratAdd(directCNYBatchCost, bw.realizedCostCNY)
				}
			}
		case OfframpClosureNotArrived,
			OfframpClosureNotStarted,
			OfframpClosurePartial,
			OfframpClosureInTransit,
			OfframpClosureOverAllocated:
			openBatchCount++
		}
	}

	totalRealizedCNY := ratAdd(batchRealCNY, totalDirectRealCNY)
	totalRealizedCostCNY := ratAdd(batchRealCostCNY, totalDirectCostCNY)
	realizedCostDiffCNY := ratSub(totalRealizedCNY, totalRealizedCostCNY)
	var realizedCostDiffRatio *big.Rat
	if totalRealizedCostCNY.Sign() > 0 {
		realizedCostDiffRatio = ratDiv(realizedCostDiffCNY, totalRealizedCostCNY)
	}

	var closedOfframpRate *big.Rat
	if closedBatchUSDT.Sign() > 0 {
		closedOfframpRate = ratDiv(closedBatchRealCNY, closedBatchUSDT)
	}

	monthlyAllowance := mustParseRat(settings.MonthlyFXLossAllowanceCNY)
	totalAllowance := roundRatHalfUp(ratMul(monthlyAllowance, big.NewRat(int64(validBuyMonths), 1)), 2)
	lossDrag := ratMin(ratZero, realizedCostDiffCNY)
	remainingAllowance := roundRatHalfUp(ratAdd(totalAllowance, lossDrag), 2)

	realizedBreakdown, totalCashbackHKD, totalHKDPaymentFeeCNY, spendCrossUsages, fxCrossUsages := buildRealizedBreakdown(
		allAllocs,
		hkdWorks,
		totalDirectOutUSDT,
		totalDirectRealCNY,
		totalDirectCostCNY,
		totalUSDTPaymentFeeCNY,
		okDirectCount,
		directCNYBatchUSDT,
		directCNYBatchReal,
		directCNYBatchCost,
		directCNYBatchCount,
		totalRealizedCNY,
		totalRealizedCostCNY,
	)

	totalPaymentFeeCNY := ratAdd(totalHKDPaymentFeeCNY, totalUSDTPaymentFeeCNY)
	exFeeRealizedCNY := ratAdd(totalRealizedCNY, totalPaymentFeeCNY)
	exFeeRealizedCostDiffCNY := ratAdd(realizedCostDiffCNY, totalPaymentFeeCNY)
	var exFeeRealizedCostDiffRatio *big.Rat
	if totalRealizedCostCNY.Sign() > 0 {
		exFeeRealizedCostDiffRatio = ratDiv(exFeeRealizedCostDiffCNY, totalRealizedCostCNY)
	}

	routeStats := buildRouteStats(batchWorks, usdtWorks)

	pools := []OfframpPoolRow{
		{
			Key:      "usdt_pool",
			Label:    "USDT 统一原池",
			Quantity: formatRatTrimmed(holdingUSDT, 2, 4),
			Currency: "USDT",
			CostCNY:  formatRatFixed(holdingCostCNY, 2),
		},
		{
			Key:      "direct_spend",
			Label:    "直刷累计净用（已扣）",
			Quantity: formatRatTrimmed(totalDirectOutUSDT, 2, 3),
			Currency: "USDT/USDC",
			CostCNY:  formatRatFixed(totalDirectCostCNY, 2),
		},
		{
			Key:      "hkd_pool",
			Label:    "HKD 池（已入账）",
			Quantity: formatRatTrimmed(hkdPoolRemHKD, 2, 4),
			Currency: "HKD",
			CostCNY:  formatRatFixed(hkdPoolRemCost, 2),
		},
		{
			Key:      "in_transit",
			Label:    "在途出金（起始数量）",
			Quantity: formatRatTrimmed(inTransitUSDT, 2, 3),
			Currency: "USDT",
			CostCNY:  formatRatFixed(inTransitCost, 2),
		},
	}

	return offrampPnLSummary{
		totalInvestedCNY:        totalInvestedCNY,
		totalPurchasedUSDT:      totalPurchasedUSDT,
		validBuyMonths:          validBuyMonths,
		latestPeriodCode:        latestPeriodCode,
		holdingUSDT:             holdingUSDT,
		holdingCostCNY:          holdingCostCNY,
		poolAvgCost:             poolAvgCost,
		histBuyAvg:              histBuyAvg,
		totalDirectOutUSDT:      totalDirectOutUSDT,
		totalDirectRealCNY:      totalDirectRealCNY,
		totalDirectCostCNY:      totalDirectCostCNY,
		totalDirectCashbackUSDC: totalDirectCashbackUSDC,
		totalBatchOutUSDT:       totalBatchOutUSDT,
		hkdPoolRemHKD:           hkdPoolRemHKD,
		hkdPoolRemCost:          hkdPoolRemCost,
		inTransitUSDT:           inTransitUSDT,
		inTransitCost:           inTransitCost,
		totalRealizedCNY:        totalRealizedCNY,
		totalRealizedCostCNY:    totalRealizedCostCNY,
		realizedCostDiffCNY:     realizedCostDiffCNY,
		realizedCostDiffRatio:   realizedCostDiffRatio,
		closedOfframpRate:       closedOfframpRate,
		activeBatchCount:        activeBatchCount,
		openBatchCount:          openBatchCount,
		monthlyAllowance:        monthlyAllowance,
		totalAllowance:          totalAllowance,
		remainingAllowance:      remainingAllowance,
		totalCashbackHKD:           totalCashbackHKD,
		totalHKDPaymentFeeCNY:      totalHKDPaymentFeeCNY,
		totalUSDTPaymentFeeCNY:     totalUSDTPaymentFeeCNY,
		totalPaymentFeeCNY:         totalPaymentFeeCNY,
		exFeeRealizedCNY:           exFeeRealizedCNY,
		exFeeRealizedCostDiffCNY:   exFeeRealizedCostDiffCNY,
		exFeeRealizedCostDiffRatio: exFeeRealizedCostDiffRatio,
		spendCrossUsages:           spendCrossUsages,
		fxCrossUsages:           fxCrossUsages,
		pools:                   pools,
		realizedBreakdown:       realizedBreakdown,
		routeStats:              routeStats,
	}
}

func buildRealizedBreakdown(
	allAllocs []allocInternal,
	hkdWorks []*hkdWork,
	totalDirectOutUSDT *big.Rat,
	totalDirectRealCNY *big.Rat,
	totalDirectCostCNY *big.Rat,
	totalUSDTPaymentFeeCNY *big.Rat,
	okDirectCount int,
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
		if w.checkCode == OfframpCheckOK {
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
	}

	makeRealizedRow := func(key, label, cur string, qty *big.Rat, qtyMaxScale int, real, cost, fee *big.Rat, count int) OfframpRealizedRow {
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
			s := formatRatFixed(exDiff, 2)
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
			RealizedCNY:      formatRatFixed(real, 2),
			RealizedCostCNY:  formatRatFixed(cost, 2),
			CostDiffCNY:      formatRatFixed(diff, 2),
			CostDiffPct:      formatPctPtr(ratio),
			FeeCNY:           formatRatFixed(fee, 2),
			ExFeeCostDiffCNY: exFeeDiff,
			ExFeeCostDiffPct: exFeePct,
			Count:            count,
		}
	}

	totalFee := ratAdd(hkdSpendFee, totalUSDTPaymentFeeCNY)
	rows := []OfframpRealizedRow{
		makeRealizedRow("hkd_spend", "HKD 消费", "HKD", hkdSpendQty, 2, hkdSpendReal, hkdSpendCost, hkdSpendFee, hkdSpendCount),
		makeRealizedRow("hkd_fx", "HKD 换汇", "HKD", hkdFXQty, 2, hkdFXReal, hkdFXCost, ratZero, hkdFXCount),
		makeRealizedRow("etherfi_spend", OfframpDefaultUSDTChannel+" 消费", "USDT/USDC", totalDirectOutUSDT, 3, totalDirectRealCNY, totalDirectCostCNY, totalUSDTPaymentFeeCNY, okDirectCount),
		makeRealizedRow("direct_cny", "直出 CNY", "USDT", directCNYBatchUSDT, 3, directCNYBatchReal, directCNYBatchCost, ratZero, directCNYBatchCount),
		makeRealizedRow("total", "合计", "", nil, 2, totalRealizedCNY, totalRealizedCostCNY, totalFee, hkdSpendCount+hkdFXCount+okDirectCount+directCNYBatchCount),
	}

	return rows, totalCashbackHKD, hkdSpendFee, spendCrossUsages, fxCrossUsages
}

func buildRouteStats(batchWorks []*batchWork, usdtWorks []*usdtWork) []OfframpRouteStat {
	type routeAgg struct {
		count           int
		totalUSDT       *big.Rat
		closedUSDT      *big.Rat
		closedRealCNY   *big.Rat
		realizedCNY     *big.Rat
		realizedCostCNY *big.Rat
		costDiffCNY     *big.Rat
		closedCount     int
		openCount       int
		spendCrossCount int
		fxCrossCount    int
	}
	newRouteAgg := func() *routeAgg {
		return &routeAgg{
			totalUSDT:       new(big.Rat),
			closedUSDT:      new(big.Rat),
			closedRealCNY:   new(big.Rat),
			realizedCNY:     new(big.Rat),
			realizedCostCNY: new(big.Rat),
			costDiffCNY:     new(big.Rat),
		}
	}
	getRouteAgg := func(m map[string]*routeAgg, key string) *routeAgg {
		if a, ok := m[key]; ok {
			return a
		}
		a := newRouteAgg()
		m[key] = a
		return a
	}

	batchRouteAgg := make(map[string]*routeAgg)
	for _, bw := range batchWorks {
		if bw.batch.RecordStatus == OfframpStatusVoid {
			continue
		}
		rs := strings.TrimSpace(bw.batch.RouteSource)
		if rs == "" {
			rs = OfframpRouteOther
		}
		a := getRouteAgg(batchRouteAgg, rs)
		a.count++
		a.totalUSDT = ratAdd(a.totalUSDT, bw.startUSDT)
		if bw.realizedCNY != nil {
			a.realizedCNY = ratAdd(a.realizedCNY, bw.realizedCNY)
		}
		if bw.realizedCostCNY != nil {
			a.realizedCostCNY = ratAdd(a.realizedCostCNY, bw.realizedCostCNY)
		}
		if bw.costDiffCNY != nil {
			a.costDiffCNY = ratAdd(a.costDiffCNY, bw.costDiffCNY)
		}
		if bw.closureCode == OfframpClosureClosed {
			a.closedCount++
			a.closedUSDT = ratAdd(a.closedUSDT, bw.startUSDT)
			if bw.realizedCNY != nil {
				a.closedRealCNY = ratAdd(a.closedRealCNY, bw.realizedCNY)
			}
		} else if bw.closureCode != OfframpClosureNone && bw.closureCode != OfframpClosureVoid {
			a.openCount++
		}
		if bw.spendCrossCount > 0 {
			a.spendCrossCount++
		}
		if bw.fxCrossCount > 0 {
			a.fxCrossCount++
		}
	}

	directChannelAgg := make(map[string]*routeAgg)
	for _, w := range usdtWorks {
		ch := strings.TrimSpace(w.usage.ChannelCode)
		if ch == "" {
			ch = OfframpRouteOther
		}
		a := getRouteAgg(directChannelAgg, ch)
		if w.checkCode == OfframpCheckOK {
			a.count++
			a.closedCount++
			a.totalUSDT = ratAdd(a.totalUSDT, w.netUSDC)
			a.closedUSDT = ratAdd(a.closedUSDT, w.netUSDC)
			a.closedRealCNY = ratAdd(a.closedRealCNY, w.spendCNY)
			a.realizedCNY = ratAdd(a.realizedCNY, w.spendCNY)
			a.realizedCostCNY = ratAdd(a.realizedCostCNY, w.netCostCNY)
			a.costDiffCNY = ratAdd(a.costDiffCNY, w.costDiffCNY)
		} else {
			a.openCount++
		}
	}

	routeOrder := []string{OfframpRouteEUR, OfframpRouteGBP, OfframpDefaultUSDTChannel, OfframpRouteOther}
	routeSeen := map[string]bool{
		OfframpRouteEUR:           true,
		OfframpRouteGBP:           true,
		OfframpDefaultUSDTChannel: true,
		OfframpRouteOther:         true,
	}
	var extraRoutes []string
	for rs := range batchRouteAgg {
		if !routeSeen[rs] {
			routeSeen[rs] = true
			extraRoutes = append(extraRoutes, rs)
		}
	}
	for ch := range directChannelAgg {
		if !routeSeen[ch] {
			routeSeen[ch] = true
			extraRoutes = append(extraRoutes, ch)
		}
	}
	sort.Strings(extraRoutes)
	routeOrder = append(routeOrder, extraRoutes...)

	routeStats := make([]OfframpRouteStat, 0, len(routeOrder))
	for _, rs := range routeOrder {
		merged := newRouteAgg()
		for _, part := range []*routeAgg{batchRouteAgg[rs], directChannelAgg[rs]} {
			if part == nil {
				continue
			}
			merged.count += part.count
			merged.totalUSDT = ratAdd(merged.totalUSDT, part.totalUSDT)
			merged.closedUSDT = ratAdd(merged.closedUSDT, part.closedUSDT)
			merged.closedRealCNY = ratAdd(merged.closedRealCNY, part.closedRealCNY)
			merged.realizedCNY = ratAdd(merged.realizedCNY, part.realizedCNY)
			merged.realizedCostCNY = ratAdd(merged.realizedCostCNY, part.realizedCostCNY)
			merged.costDiffCNY = ratAdd(merged.costDiffCNY, part.costDiffCNY)
			merged.closedCount += part.closedCount
			merged.openCount += part.openCount
			merged.spendCrossCount += part.spendCrossCount
			merged.fxCrossCount += part.fxCrossCount
		}
		var clRate *big.Rat
		if merged.closedUSDT.Sign() > 0 {
			clRate = ratDiv(merged.closedRealCNY, merged.closedUSDT)
		}
		var ratio *big.Rat
		if merged.realizedCostCNY.Sign() > 0 {
			ratio = ratDiv(merged.costDiffCNY, merged.realizedCostCNY)
		}
		routeStats = append(routeStats, OfframpRouteStat{
			RouteSource:          rs,
			Count:                merged.count,
			TotalUSDT:            formatRatTrimmed(merged.totalUSDT, 2, 3),
			ClosedUSDT:           formatRatTrimmed(merged.closedUSDT, 2, 3),
			RealizedCNY:          formatRatFixed(merged.realizedCNY, 2),
			ClosedRate:           formatRatFixedPtr(clRate, 6),
			CostDiffCNY:          formatRatFixed(merged.costDiffCNY, 2),
			CostDiffPct:          formatPctPtr(ratio),
			ClosedCount:          merged.closedCount,
			OpenCount:            merged.openCount,
			SpendCrossBatchCount: merged.spendCrossCount,
			FXCrossBatchCount:    merged.fxCrossCount,
		})
	}

	return routeStats
}

// =========================================================================
// STAGE 5: Global Cost Conservation Verification & Alerts
// =========================================================================

func verifyCostConservation(
	pnl offrampPnLSummary,
	periodWorks []*periodWork,
	batchWorks []*batchWork,
	hkdWorks []*hkdWork,
	usdtWorks []*usdtWork,
) offrampConservationResult {
	accountedCost := ratAdd(
		ratAdd(pnl.holdingCostCNY, pnl.hkdPoolRemCost),
		ratAdd(pnl.inTransitCost, pnl.totalRealizedCostCNY),
	)
	rawConservationDiff := ratSub(pnl.totalInvestedCNY, accountedCost)
	conservationDiff := roundRatHalfUp(rawConservationDiff, 6)
	conservationBalanced := ratAbs(rawConservationDiff).Cmp(ratCostEps) <= 0

	alerts := []OfframpAlert{}
	if !conservationBalanced {
		alerts = append(alerts, OfframpAlert{
			Source:     "conservation",
			Code:       "COST-CHECK",
			StatusCode: OfframpCheckError,
			Severity:   OfframpAlertError,
			Message:    fmt.Sprintf("成本核对差额不为 0（当前 %s CNY）", formatRatTrimmed(conservationDiff, 2, 6)),
		})
	}
	for _, pw := range periodWorks {
		if isAlertableCheckCode(pw.checkCode) {
			alerts = append(alerts, OfframpAlert{
				Source:     "cost_period",
				Code:       pw.period.PeriodCode,
				StatusCode: pw.checkCode,
				Severity:   alertSeverityForCheckCode(pw.checkCode),
				Message:    pw.checkStatus,
			})
		}
	}
	for _, bw := range batchWorks {
		if isAlertableCheckCode(bw.checkCode) && bw.checkCode != OfframpCheckPendingAudit {
			alerts = append(alerts, OfframpAlert{
				Source:     "batch",
				Code:       bw.batch.BatchCode,
				StatusCode: bw.checkCode,
				Severity:   alertSeverityForCheckCode(bw.checkCode),
				Message:    bw.checkStatus,
			})
		}
	}
	for _, w := range hkdWorks {
		if isAlertableCheckCode(w.checkCode) {
			alerts = append(alerts, OfframpAlert{
				Source:     "hkd_usage",
				Code:       w.usageCode,
				StatusCode: w.checkCode,
				Severity:   alertSeverityForCheckCode(w.checkCode),
				Message:    w.checkStatus,
				Detail:     w.usage.AuditNote,
			})
		}
	}
	for _, w := range usdtWorks {
		if isAlertableCheckCode(w.checkCode) {
			alerts = append(alerts, OfframpAlert{
				Source:     "usdt_usage",
				Code:       fmt.Sprintf("US-%04d", w.usage.SeqNo),
				StatusCode: w.checkCode,
				Severity:   alertSeverityForCheckCode(w.checkCode),
				Message:    w.checkStatus,
			})
		}
	}

	return offrampConservationResult{
		diffCNY:  conservationDiff,
		balanced: conservationBalanced,
		alerts:   alerts,
	}
}

// =========================================================================
// STAGE 6: Output Materialization
// =========================================================================

func buildOfframpWorkspace(
	input offrampNormalizedInput,
	periodWorks []*periodWork,
	batchWorks []*batchWork,
	hkdWorks []*hkdWork,
	computedAllocs []ComputedAllocation,
	usdtWorks []*usdtWork,
	pnl offrampPnLSummary,
	conservation offrampConservationResult,
) OfframpWorkspace {
	overview := OfframpOverview{
		PoolAvgCostCNYPerUSDT: formatRatFixedPtr(pnl.poolAvgCost, 6),
		HoldingUSDT:           formatRatTrimmed(pnl.holdingUSDT, 2, 4),
		HoldingCostCNY:        formatRatFixed(pnl.holdingCostCNY, 2),
		RealizedCostDiffCNY:   formatRatFixed(pnl.realizedCostDiffCNY, 2),
		RealizedCostDiffPct:   formatPctPtr(pnl.realizedCostDiffRatio),
		MonthlyAllowanceCNY:   formatRatFixed(pnl.monthlyAllowance, 2),
		ValidBuyMonths:        pnl.validBuyMonths,
		TotalAllowanceCNY:     formatRatFixed(pnl.totalAllowance, 2),
		RemainingAllowanceCNY: formatRatFixed(pnl.remainingAllowance, 2),
		HistoricalBuyAvg:      formatRatFixedPtr(pnl.histBuyAvg, 6),
		TotalInvestedCNY:      formatRatFixed(pnl.totalInvestedCNY, 2),
		TotalPurchasedUSDT:    formatRatTrimmed(pnl.totalPurchasedUSDT, 2, 4),
		TotalBatchOutUSDT:     formatRatTrimmed(pnl.totalBatchOutUSDT, 2, 4),
		TotalDirectOutUSDT:    formatRatTrimmed(pnl.totalDirectOutUSDT, 2, 3),
		LatestPeriodCode:      pnl.latestPeriodCode,
		TotalCashbackHKD:         formatRatFixed(pnl.totalCashbackHKD, 2),
		TotalCashbackUSDC:        formatRatFixed(pnl.totalDirectCashbackUSDC, 2),
		TotalPaymentFeeCNY:       formatRatFixed(pnl.totalPaymentFeeCNY, 2),
		TotalHKDPaymentFeeCNY:    formatRatFixed(pnl.totalHKDPaymentFeeCNY, 2),
		TotalUSDTPaymentFeeCNY:   formatRatFixed(pnl.totalUSDTPaymentFeeCNY, 2),
		ExFeeRealizedCNY:         formatRatFixed(pnl.exFeeRealizedCNY, 2),
		ExFeeRealizedCostDiffCNY: formatRatFixed(pnl.exFeeRealizedCostDiffCNY, 2),
		ExFeeRealizedCostDiffPct: formatPctPtr(pnl.exFeeRealizedCostDiffRatio),
		RealizedCNY:              formatRatFixed(pnl.totalRealizedCNY, 2),
		TotalRealizedCostCNY:  formatRatFixed(pnl.totalRealizedCostCNY, 2),
		ClosedOfframpRate:     formatRatFixedPtr(pnl.closedOfframpRate, 6),
		HKDPoolRemainingHKD:   formatRatTrimmed(pnl.hkdPoolRemHKD, 2, 4),
		HKDPoolRemainingCost:  formatRatFixed(pnl.hkdPoolRemCost, 2),
		InTransitUSDT:         formatRatTrimmed(pnl.inTransitUSDT, 2, 3),
		InTransitCostCNY:      formatRatFixed(pnl.inTransitCost, 2),
		ConservationDiffCNY:   formatRatFixed(conservation.diffCNY, 6),
		ConservationBalanced:  conservation.balanced,
		PendingAlertCount:     len(conservation.alerts),
		OpenBatchCount:        pnl.openBatchCount,
		ActiveBatchCount:      pnl.activeBatchCount,
		SpendCrossBatchUsages: pnl.spendCrossUsages,
		FXCrossBatchUsages:    pnl.fxCrossUsages,
		Pools:                 pnl.pools,
		RealizedBreakdown:     pnl.realizedBreakdown,
		RouteStats:            pnl.routeStats,
		Alerts:                conservation.alerts,
	}

	return OfframpWorkspace{
		Overview:        overview,
		Settings:        input.settings,
		Channels:        input.channels,
		CashbackRules:   input.rules,
		CostPeriods:     materializeCostPeriods(periodWorks),
		Batches:         materializeBatches(batchWorks),
		HKDUsages:       materializeHKDUsages(hkdWorks),
		Allocations:     computedAllocs,
		USDTUsages:      materializeUSDTUsages(usdtWorks),
		Reconciliations: computeCashbackReconciliations(input.recons),
	}
}

func materializeCostPeriods(periodWorks []*periodWork) []ComputedCostPeriod {
	out := make([]ComputedCostPeriod, len(periodWorks))
	for i, pw := range periodWorks {
		out[i] = ComputedCostPeriod{
			OfframpCostPeriod:     pw.period,
			MonthBuyAvg:           formatRatFixedPtr(pw.monthBuyAvg, 6),
			CumInvestedCNY:        formatRatFixed(pw.cumInvestedCNY, 2),
			CumPurchasedUSDT:      formatRatTrimmed(pw.cumPurchasedUSDT, 2, 4),
			CumBuyAvg:             formatRatFixedPtr(pw.cumBuyAvg, 6),
			BatchOutUSDT:          formatRatTrimmed(pw.batchOutUSDT, 2, 4),
			BatchOutCount:         pw.batchOutCount,
			BatchOutCostCNY:       formatRatFixedPtr(pw.batchOutCostCNY, 2),
			PeriodAutoAvg:         formatRatFixedPtr(pw.periodAutoAvg, 6),
			DirectOutUSDT:         formatRatTrimmed(pw.directOutUSDT, 2, 3),
			DirectOutCostCNY:      formatRatFixed(pw.directOutCostCNY, 2),
			EndingUSDT:            formatRatTrimmedPtr(pw.endingUSDT, 2, 4),
			EndingCostCNY:         formatRatFixedPtr(pw.endingCostCNY, 2),
			EndingAvgCost:         formatRatFixedPtr(pw.endingAvgCost, 6),
			IsValidBuyMonth:       pw.isValidBuyMonth,
			DirectCheckStatusCode: pw.directCheckCode,
			DirectCheckStatus:     pw.directCheck,
			CheckStatusCode:       pw.checkCode,
			CheckStatus:           pw.checkStatus,
		}
	}
	return out
}

func materializeBatches(batchWorks []*batchWork) []ComputedBatch {
	out := make([]ComputedBatch, len(batchWorks))
	for i, bw := range batchWorks {
		var curBal *string
		curCur := ""
		if bw.batch.RecordStatus != OfframpStatusVoid {
			switch {
			case bw.batch.RecordStatus == OfframpStatusInTransit:
				curCur = bw.krakenCur
			case bw.poolCurrency == "HKD":
				curCur = "HKD"
				curBal = formatRatTrimmedPtr(bw.remainingHKD, 2, 4)
			case bw.batch.RouteType == OfframpRouteDirectCNY && bw.poolCheckCode == OfframpCheckOK:
				curCur = "CNY"
				curBal = formatRatFixedPtr(bw.realizedCNY, 2)
			default:
				curCur = bw.krakenCur
			}
		}
		out[i] = ComputedBatch{
			OfframpBatch:          bw.batch,
			DerivedKrakenCurrency: bw.krakenCur,
			WiseOutCurrency:       bw.wiseOutCur,
			AppliedUnitCost:       formatRatFixedPtr(bw.appliedUnitCost, 6),
			HKDArrivalAmount:      formatRatTrimmedPtr(bw.hkdArrival, 2, 4),
			DirectCNYArrival:      formatRatFixedPtr(bw.directCNYArrival, 2),
			BatchTotalCostCNY:     formatRatFixedPtr(bw.batchTotalCostCNY, 2),
			PoolCurrency:          bw.poolCurrency,
			ResolvedPoolDate:      bw.resolvedPoolDate,
			PoolUnitCost:          formatRatFixedPtr(bw.poolUnitCost, 6),
			PinnedReservedHKD:     formatRatTrimmed(bw.pinnedReserved, 2, 4),
			FIFOAvailableHKD:      formatRatTrimmed(bw.fifoAvailable, 2, 4),
			UsedHKD:               formatRatTrimmedPtr(bw.usedHKD, 2, 4),
			SpendUsedHKD:          formatRatFixedPtr(bw.spendUsedHKD, 2),
			FXUsedHKD:             formatRatFixedPtr(bw.fxUsedHKD, 2),
			SpendRealizedCNY:      formatRatFixedPtr(bw.spendRealizedCNY, 2),
			FXRealizedCNY:         formatRatFixedPtr(bw.fxRealizedCNY, 2),
			RealizedCNY:           formatRatFixedPtr(bw.realizedCNY, 2),
			RealizedCostCNY:       formatRatFixedPtr(bw.realizedCostCNY, 2),
			RemainingHKD:          formatRatTrimmedPtr(bw.remainingHKD, 2, 4),
			RemainingCostCNY:      formatRatFixedPtr(bw.remainingCostCNY, 2),
			CurrentBalance:        curBal,
			CurrentCurrency:       curCur,
			CashbackHKD:           formatRatFixedPtr(bw.cashbackHKD, 2),
			ClosureStatusCode:     bw.closureCode,
			ClosureStatus:         bw.closureStatus,
			HKDStageRate:          formatRatFixedPtr(bw.hkdStageRate, 6),
			ActualCombinedRate:    formatRatFixedPtr(bw.actualCombRate, 6),
			CostDiffCNY:           formatRatFixedPtr(bw.costDiffCNY, 2),
			CostDiffPct:           formatPctPtr(bw.costDiffRatio),
			PoolCheckStatusCode:   bw.poolCheckCode,
			PoolCheckStatus:       bw.poolCheck,
			CheckStatusCode:       bw.checkCode,
			CheckStatus:           bw.checkStatus,
			SpendCrossBatchCount:  bw.spendCrossCount,
			FXCrossBatchCount:     bw.fxCrossCount,
			PriorityScore:         bw.priorityScore,
			Allocations:           bw.allocs,
		}
	}
	return out
}

func materializeHKDUsages(hkdWorks []*hkdWork) []ComputedHKDUsage {
	out := make([]ComputedHKDUsage, len(hkdWorks))
	for i, w := range hkdWorks {
		needsAttn := isAlertableCheckCode(w.checkCode)
		usage := w.usage
		if usage.PinnedSplits == nil {
			usage.PinnedSplits = []OfframpHKDPinnedSplit{}
		}
		if strings.TrimSpace(usage.FeeCNY) == "" {
			usage.FeeCNY = "0.00"
		}
		out[i] = ComputedHKDUsage{
			OfframpHKDUsage:             usage,
			UsageCode:                   w.usageCode,
			SettlementDate:              w.settlementDate,
			MonthKey:                    w.monthKey,
			AppliedCashbackRate:         formatRatFixedPtr(w.cashbackRate, 4),
			IsCashbackRateLocked:        w.rateLocked,
			CashbackHKD:                 formatRatFixedPtr(w.cashbackHKD, 2),
			NetUsedHKD:                  formatRatFixedPtr(w.netUsedHKD, 2),
			RealizedCNY:                 formatRatFixedPtr(w.realizedCNY, 2),
			GrossSpendCNY:               formatRatFixedPtr(w.grossSpendCNY, 2),
			AllocatedCostCNY:            formatRatFixedPtr(w.allocatedCostCNY, 2),
			CostDiffCNY:                 formatRatFixedPtr(w.costDiffCNY, 2),
			CostDiffPct:                 formatPctPtr(w.costDiffRatio),
			ExFeeCostDiffCNY:            formatRatFixedPtr(w.exFeeCostDiffCNY, 2),
			ExFeeCostDiffPct:            formatPctPtr(w.exFeeCostDiffRatio),
			EffectiveRateHKDPerCNY:      formatRatFixedPtr(w.effRateHKDPerCNY, 6),
			EffectiveRateCNYPerHKD:      formatRatFixedPtr(w.effRateCNYPerHKD, 6),
			ExFeeEffectiveRateCNYPerHKD: formatRatFixedPtr(w.exFeeEffRateCNYPerHKD, 6),
			CostRateHKDPerCNY:           formatRatFixedPtr(w.costRateHKDPerCNY, 6),
			CostRateCNYPerHKD:           formatRatFixedPtr(w.costRateCNYPerHKD, 6),
			SplitCount:                  len(w.allocs),
			CheckStatusCode:             w.checkCode,
			CheckStatus:                 w.checkStatus,
			NeedsAttention:              needsAttn,
			Allocations:                 w.allocs,
		}
	}
	return out
}

func materializeUSDTUsages(usdtWorks []*usdtWork) []ComputedUSDTUsage {
	out := make([]ComputedUSDTUsage, len(usdtWorks))
	for i, w := range usdtWorks {
		usage := w.usage
		if strings.TrimSpace(usage.FeeCNY) == "" {
			usage.FeeCNY = "0.00"
		}
		out[i] = ComputedUSDTUsage{
			OfframpUSDTUsage:      usage,
			UsageCode:             fmt.Sprintf("US-%04d", w.usage.SeqNo),
			PricingPeriodCode:     w.pricingCode,
			ConsumeDate:           w.consumeDate,
			MonthKey:              w.monthKey,
			AppliedCashbackRate:   formatRatFixedPtr(w.rate, 4),
			IsCashbackRateLocked:  w.rateLocked,
			CashbackUSDC:          formatRatFixedPtr(w.cashbackUSDC, 2),
			NetUSDC:               formatRatTrimmedPtr(w.netUSDC, 2, 3),
			GrossSpendCNY:         formatRatFixedPtr(w.grossSpendCNY, 2),
			EffectiveRateCNY:      formatRatFixedPtr(w.effectiveRate, 6),
			ExFeeEffectiveRateCNY: formatRatFixedPtr(w.exFeeEffectiveRate, 6),
			PrevMonthUnitCost:     formatRatFixedPtr(w.prevUnitCost, 6),
			NetCostCNY:            formatRatFixedPtr(w.netCostCNY, 2),
			CostDiffCNY:           formatRatFixedPtr(w.costDiffCNY, 2),
			CostDiffPct:           formatPctPtr(w.costDiffRatio),
			ExFeeCostDiffCNY:      formatRatFixedPtr(w.exFeeCostDiffCNY, 2),
			ExFeeCostDiffPct:      formatPctPtr(w.exFeeCostDiffRatio),
			CheckStatusCode:       w.checkCode,
			CheckStatus:           w.checkStatus,
			NeedsAttention:        isAlertableCheckCode(w.checkCode),
		}
	}
	return out
}

func computeCashbackReconciliations(recons []OfframpCashbackReconciliation) []ComputedReconciliation {
	out := make([]ComputedReconciliation, len(recons))
	baselineByChannel := make(map[string]*big.Rat)
	for i, rec := range recons {
		appTotal := mustParseRat(rec.AppTotalCashbackUSD)
		redeemed := mustParseRat(rec.RedeemedUSDC)
		unredeemed := mustParseRat(rec.UnredeemedUSD)
		diff := roundRatHalfUp(ratSub(ratSub(appTotal, redeemed), unredeemed), 2)
		chKey := strings.TrimSpace(rec.ChannelCode)
		baselineDiff, exists := baselineByChannel[chKey]
		if !exists {
			baselineDiff = diff
			baselineByChannel[chKey] = diff
		}
		deltaBase := roundRatHalfUp(ratSub(diff, baselineDiff), 2)
		var avgPrice *big.Rat
		if qty, ok := parseRatPtr(rec.RedeemedTokenQty); ok && qty.Sign() > 0 {
			avgPrice = ratDiv(redeemed, qty)
		}
		out[i] = ComputedReconciliation{
			OfframpCashbackReconciliation: rec,
			DiffUSD:                       formatRatFixed(diff, 2),
			DiffFromBaselineUSD:           formatRatFixed(deltaBase, 2),
			AvgRedeemPriceUSDC:            formatRatFixedPtr(avgPrice, 6),
		}
	}
	return out
}
