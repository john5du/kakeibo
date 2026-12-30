package domain

import (
	"fmt"
	"math/big"
	"strings"
)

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
		PoolAvgCostCNYPerUSDT:    formatRatFixedPtr(pnl.poolAvgCost, 6),
		HoldingUSDT:              formatRatTrimmed(pnl.holdingUSDT, 2, 4),
		HoldingCostCNY:           FormatRatFixed(pnl.holdingCostCNY, 2),
		RealizedCostDiffCNY:      FormatRatFixed(pnl.realizedCostDiffCNY, 2),
		RealizedCostDiffPct:      formatPctPtr(pnl.realizedCostDiffRatio),
		MonthlyAllowanceCNY:      FormatRatFixed(pnl.monthlyAllowance, 2),
		ValidBuyMonths:           pnl.validBuyMonths,
		TotalAllowanceCNY:        FormatRatFixed(pnl.totalAllowance, 2),
		RemainingAllowanceCNY:    FormatRatFixed(pnl.remainingAllowance, 2),
		HistoricalBuyAvg:         formatRatFixedPtr(pnl.histBuyAvg, 6),
		TotalInvestedCNY:         FormatRatFixed(pnl.totalInvestedCNY, 2),
		TotalPurchasedUSDT:       formatRatTrimmed(pnl.totalPurchasedUSDT, 2, 4),
		TotalBatchOutUSDT:        formatRatTrimmed(pnl.totalBatchOutUSDT, 2, 4),
		TotalDirectOutUSDT:       formatRatTrimmed(pnl.totalDirectOutUSDT, 2, 3),
		LatestPeriodCode:         pnl.latestPeriodCode,
		TotalCashbackHKD:         FormatRatFixed(pnl.totalCashbackHKD, 2),
		TotalCashbackUSDC:        FormatRatFixed(pnl.totalDirectCashbackUSDC, 2),
		TotalPaymentFeeCNY:       FormatRatFixed(pnl.totalPaymentFeeCNY, 2),
		TotalHKDPaymentFeeCNY:    FormatRatFixed(pnl.totalHKDPaymentFeeCNY, 2),
		TotalUSDTPaymentFeeCNY:   FormatRatFixed(pnl.totalUSDTPaymentFeeCNY, 2),
		ExFeeRealizedCNY:         FormatRatFixed(pnl.exFeeRealizedCNY, 2),
		ExFeeRealizedCostDiffCNY: FormatRatFixed(pnl.exFeeRealizedCostDiffCNY, 2),
		ExFeeRealizedCostDiffPct: formatPctPtr(pnl.exFeeRealizedCostDiffRatio),
		RealizedCNY:              FormatRatFixed(pnl.totalRealizedCNY, 2),
		TotalRealizedCostCNY:     FormatRatFixed(pnl.totalRealizedCostCNY, 2),
		ClosedOfframpRate:        formatRatFixedPtr(pnl.closedOfframpRate, 6),
		HKDPoolRemainingHKD:      formatRatTrimmed(pnl.hkdPoolRemHKD, 2, 4),
		HKDPoolRemainingCost:     FormatRatFixed(pnl.hkdPoolRemCost, 2),
		InTransitUSDT:            formatRatTrimmed(pnl.inTransitUSDT, 2, 3),
		InTransitCostCNY:         FormatRatFixed(pnl.inTransitCost, 2),
		ConservationDiffCNY:      FormatRatFixed(conservation.diffCNY, 6),
		ConservationBalanced:     conservation.balanced,
		PendingAlertCount:        len(conservation.alerts),
		OpenBatchCount:           pnl.openBatchCount,
		ActiveBatchCount:         pnl.activeBatchCount,
		SpendCrossBatchUsages:    pnl.spendCrossUsages,
		FXCrossBatchUsages:       pnl.fxCrossUsages,
		Pools:                    pnl.pools,
		RealizedBreakdown:        pnl.realizedBreakdown,
		RouteStats:               pnl.routeStats,
		Alerts:                   conservation.alerts,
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
			CumInvestedCNY:        FormatRatFixed(pw.cumInvestedCNY, 2),
			CumPurchasedUSDT:      formatRatTrimmed(pw.cumPurchasedUSDT, 2, 4),
			CumBuyAvg:             formatRatFixedPtr(pw.cumBuyAvg, 6),
			BatchOutUSDT:          formatRatTrimmed(pw.batchOutUSDT, 2, 4),
			BatchOutCount:         pw.batchOutCount,
			BatchOutCostCNY:       formatRatFixedPtr(pw.batchOutCostCNY, 2),
			PeriodAutoAvg:         formatRatFixedPtr(pw.periodAutoAvg, 6),
			DirectOutUSDT:         formatRatTrimmed(pw.directOutUSDT, 2, 3),
			DirectOutCostCNY:      FormatRatFixed(pw.directOutCostCNY, 2),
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
			DiffUSD:                       FormatRatFixed(diff, 2),
			DiffFromBaselineUSD:           FormatRatFixed(deltaBase, 2),
			AvgRedeemPriceUSDC:            formatRatFixedPtr(avgPrice, 6),
		}
	}
	return out
}
