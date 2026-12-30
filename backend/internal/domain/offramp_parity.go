package domain

import (
	"fmt"
	"math/big"
	"sort"
)

// VerifyOfframpExpectedOverview compares computed overview metrics against
// expected Excel/snapshot baseline values within a tolerance of 0.000005.
func VerifyOfframpExpectedOverview(expected map[string]string, ov OfframpOverview) (int, []string, error) {
	actualByKey := map[string]*string{
		"poolAvgCostCnyPerUsdt": ov.PoolAvgCostCNYPerUSDT,
		"holdingUsdt":           &ov.HoldingUSDT,
		"holdingCostCny":        &ov.HoldingCostCNY,
		"realizedCostDiffCny":   &ov.RealizedCostDiffCNY,
		"monthlyAllowanceCny":   &ov.MonthlyAllowanceCNY,
		"totalAllowanceCny":     &ov.TotalAllowanceCNY,
		"remainingAllowanceCny": &ov.RemainingAllowanceCNY,
		"historicalBuyAvg":      ov.HistoricalBuyAvg,
		"totalInvestedCny":      &ov.TotalInvestedCNY,
		"totalPurchasedUsdt":    &ov.TotalPurchasedUSDT,
		"totalBatchOutUsdt":     &ov.TotalBatchOutUSDT,
		"totalDirectOutUsdt":    &ov.TotalDirectOutUSDT,
		"totalCashbackHkd":         &ov.TotalCashbackHKD,
		"totalCashbackUsdc":        &ov.TotalCashbackUSDC,
		"totalPaymentFeeCny":       &ov.TotalPaymentFeeCNY,
		"totalHkdPaymentFeeCny":    &ov.TotalHKDPaymentFeeCNY,
		"totalUsdtPaymentFeeCny":   &ov.TotalUSDTPaymentFeeCNY,
		"exFeeRealizedCny":         &ov.ExFeeRealizedCNY,
		"exFeeRealizedCostDiffCny": &ov.ExFeeRealizedCostDiffCNY,
		"realizedCny":              &ov.RealizedCNY,
		"totalRealizedCostCny":  &ov.TotalRealizedCostCNY,
		"closedOfframpRate":     ov.ClosedOfframpRate,
		"conservationDiffCny":   &ov.ConservationDiffCNY,
		"hkdPoolRemainingHkd":   &ov.HKDPoolRemainingHKD,
		"hkdPoolRemainingCost":  &ov.HKDPoolRemainingCost,
		"inTransitUsdt":         &ov.InTransitUSDT,
		"inTransitCostCny":      &ov.InTransitCostCNY,
	}

	keys := make([]string, 0, len(expected))
	for k := range expected {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	tol := big.NewRat(5, 1_000_000) // 0.000005
	var mismatches []string
	checked := 0
	for _, k := range keys {
		actPtr, exists := actualByKey[k]
		if !exists {
			return 0, nil, fmt.Errorf("%w: 未知的 expectedOverview 指标 %q", ErrBadRequest, k)
		}
		expVal := expected[k]
		expRat, ok := new(big.Rat).SetString(expVal)
		if !ok {
			return 0, nil, fmt.Errorf("%w: expectedOverview.%s 数值无效 (%q)", ErrBadRequest, k, expVal)
		}
		checked++
		if actPtr == nil {
			mismatches = append(mismatches, fmt.Sprintf("%s: expected=%s vs actual=<nil>", k, expVal))
			continue
		}
		actRat, ok := new(big.Rat).SetString(*actPtr)
		if !ok {
			mismatches = append(mismatches, fmt.Sprintf("%s: expected=%s vs actual=%s", k, expVal, *actPtr))
			continue
		}
		diff := ratAbs(ratSub(actRat, expRat))
		if diff.Cmp(tol) > 0 {
			mismatches = append(mismatches, fmt.Sprintf("%s: expected=%s vs actual=%s", k, expVal, *actPtr))
		}
	}
	return checked, mismatches, nil
}
