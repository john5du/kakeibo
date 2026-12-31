package domain

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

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

func newRouteAgg() *routeAgg {
	return &routeAgg{
		totalUSDT:       new(big.Rat),
		closedUSDT:      new(big.Rat),
		closedRealCNY:   new(big.Rat),
		realizedCNY:     new(big.Rat),
		realizedCostCNY: new(big.Rat),
		costDiffCNY:     new(big.Rat),
	}
}

func (a *routeAgg) merge(part *routeAgg) {
	if part == nil {
		return
	}
	a.count += part.count
	a.totalUSDT = ratAdd(a.totalUSDT, part.totalUSDT)
	a.closedUSDT = ratAdd(a.closedUSDT, part.closedUSDT)
	a.closedRealCNY = ratAdd(a.closedRealCNY, part.closedRealCNY)
	a.realizedCNY = ratAdd(a.realizedCNY, part.realizedCNY)
	a.realizedCostCNY = ratAdd(a.realizedCostCNY, part.realizedCostCNY)
	a.costDiffCNY = ratAdd(a.costDiffCNY, part.costDiffCNY)
	a.closedCount += part.closedCount
	a.openCount += part.openCount
	a.spendCrossCount += part.spendCrossCount
	a.fxCrossCount += part.fxCrossCount
}

func getOrCreateRouteAgg(m map[string]*routeAgg, key string) *routeAgg {
	if a, ok := m[key]; ok {
		return a
	}
	a := newRouteAgg()
	m[key] = a
	return a
}

func buildRouteStats(batchWorks []*batchWork, usdtWorks []*usdtWork) []OfframpRouteStat {
	batchRouteAgg := make(map[string]*routeAgg)
	for _, bw := range batchWorks {
		if bw.batch.RecordStatus == OfframpStatusVoid {
			continue
		}
		rs := strings.TrimSpace(bw.batch.RouteSource)
		if rs == "" {
			rs = OfframpRouteOther
		}
		a := getOrCreateRouteAgg(batchRouteAgg, rs)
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
		} else if bw.closureCode != OfframpClosureVoid {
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
		a := getOrCreateRouteAgg(directChannelAgg, ch)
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
		merged.merge(batchRouteAgg[rs])
		merged.merge(directChannelAgg[rs])
		if merged.count == 0 {
			continue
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
			RealizedCNY:          FormatRatFixed(merged.realizedCNY, 2),
			ClosedRate:           formatRatFixedPtr(clRate, 6),
			CostDiffCNY:          FormatRatFixed(merged.costDiffCNY, 2),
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
