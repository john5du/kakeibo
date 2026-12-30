package domain

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ParsePeriodOrDate resolves either "YYYY-MM" (returning the last calendar day
// of that month) or "YYYY-MM-DD" (returning that exact day).
func ParsePeriodOrDate(raw string) (dateStr string, monthKey string, isMonthOnly bool, ok bool) {
	cleaned := strings.TrimSpace(raw)
	if len(cleaned) == 10 {
		t, err := time.Parse("2006-01-02", cleaned)
		if err != nil || t.Format("2006-01-02") != cleaned {
			return "", "", false, false
		}
		return cleaned, t.Format("2006-01"), false, true
	}
	if len(cleaned) == 7 && cleaned[4] == '-' {
		t, err := time.Parse("2006-01", cleaned)
		if err != nil || t.Format("2006-01") != cleaned {
			return "", "", false, false
		}
		lastDay := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC)
		return lastDay.Format("2006-01-02"), cleaned, true, true
	}
	return "", "", false, false
}

func prevCostPeriodCode(periodCode string) string {
	if len(periodCode) != 11 || !strings.HasPrefix(periodCode, "COST-") {
		return ""
	}
	y, err1 := strconv.Atoi(periodCode[5:9])
	m, err2 := strconv.Atoi(periodCode[9:11])
	if err1 != nil || err2 != nil || m < 1 || m > 12 {
		return ""
	}
	prev := time.Date(y, time.Month(m), 0, 0, 0, 0, 0, time.UTC)
	return fmt.Sprintf("COST-%04d%02d", prev.Year(), prev.Month())
}

func monthKeyToCostCode(monthKey string) string {
	if len(monthKey) != 7 || monthKey[4] != '-' {
		return ""
	}
	return "COST-" + monthKey[:4] + monthKey[5:7]
}

func deriveKrakenCurrency(routeSource, explicit string) string {
	if c := strings.ToUpper(strings.TrimSpace(explicit)); c != "" {
		return c
	}
	switch strings.TrimSpace(routeSource) {
	case OfframpRouteEUR:
		return "EUR"
	case OfframpRouteGBP:
		return "GBP"
	case OfframpDefaultUSDTChannel:
		return "USD"
	default:
		return ""
	}
}

func deriveWiseOutCurrency(routeType OfframpRouteType) string {
	switch routeType {
	case OfframpRouteToHKD:
		return "HKD"
	case OfframpRouteDirectCNY, OfframpRouteDirectCardCNY:
		return "CNY"
	default:
		return ""
	}
}

func isAlertableCheckCode(code OfframpCheckStatusCode) bool {
	switch code {
	case OfframpCheckNone,
		OfframpCheckOK,
		OfframpCheckPlannedUnexecuted,
		OfframpCheckExcluded,
		OfframpCheckVoid,
		OfframpCheckInTransit:
		return false
	default:
		return true
	}
}

func alertSeverityForCheckCode(code OfframpCheckStatusCode) OfframpAlertSeverity {
	switch code {
	case OfframpCheckPendingAudit, OfframpCheckPlannedHasArrival, OfframpCheckInTransit:
		return OfframpAlertWarning
	default:
		return OfframpAlertError
	}
}

// --- Engine Working Types ---

type offrampNormalizedInput struct {
	settings       OfframpSettings
	channels       []OfframpChannel
	rules          []OfframpCashbackRule
	periods        []OfframpCostPeriod
	batches        []OfframpBatch
	hkdUsages      []OfframpHKDUsage
	usdtUsages     []OfframpUSDTUsage
	recons         []OfframpCashbackReconciliation
	channelByCode  map[string]OfframpChannel
	rulesByChannel map[string][]OfframpCashbackRule
	periodExists   map[string]bool
}

type usdtWork struct {
	usage              OfframpUSDTUsage
	consumeDate        string
	monthKey           string
	isMonthOnly        bool
	pricingCode        string
	consumeCostCode    string
	spendCNY           *big.Rat
	feeCNY             *big.Rat
	grossSpendCNY      *big.Rat
	grossUSDC          *big.Rat
	rate               *big.Rat
	rateLocked         bool
	tierIdx            int
	cashbackUSDC       *big.Rat
	netUSDC            *big.Rat
	inputCheckCode     OfframpCheckStatusCode
	inputCheck         string
	checkCode          OfframpCheckStatusCode
	checkStatus        string
	prevUnitCost       *big.Rat
	netCostCNY         *big.Rat
	costDiffCNY        *big.Rat
	costDiffRatio      *big.Rat
	exFeeCostDiffCNY   *big.Rat
	exFeeCostDiffRatio *big.Rat
	effectiveRate      *big.Rat
	exFeeEffectiveRate *big.Rat
}

type periodWork struct {
	period           OfframpCostPeriod
	investedCNY      *big.Rat
	purchasedUSDT    *big.Rat
	manualOutCost    *big.Rat
	monthBuyAvg      *big.Rat
	cumInvestedCNY   *big.Rat
	cumPurchasedUSDT *big.Rat
	cumBuyAvg        *big.Rat
	batchOutUSDT     *big.Rat
	batchOutCount    int
	periodAutoAvg    *big.Rat
	batchOutCostCNY  *big.Rat
	directReqUSDT    *big.Rat
	directOutUSDT    *big.Rat
	directOutCostCNY *big.Rat
	endingUSDT       *big.Rat
	endingCostCNY    *big.Rat
	endingAvgCost    *big.Rat
	isValidBuyMonth  bool
	directCheckCode  OfframpCheckStatusCode
	directCheck      string
	checkCode        OfframpCheckStatusCode
	checkStatus      string
}

type batchWork struct {
	batch             OfframpBatch
	krakenCur         string
	wiseOutCur        string
	startUSDT         *big.Rat
	appliedUnitCost   *big.Rat
	hkdArrival        *big.Rat
	directCNYArrival  *big.Rat
	batchTotalCostCNY *big.Rat
	poolCheckCode     OfframpCheckStatusCode
	poolCheck         string
	poolCurrency      string
	resolvedPoolDate  string
	poolInAmount      *big.Rat
	poolUnitCost      *big.Rat
	pinnedReserved    *big.Rat
	fifoAvailable     *big.Rat
	fifoStart         *big.Rat
	fifoEnd           *big.Rat
	allocs            []ComputedAllocation
	usedHKD           *big.Rat
	spendUsedHKD      *big.Rat
	fxUsedHKD         *big.Rat
	spendRealizedCNY  *big.Rat
	fxRealizedCNY     *big.Rat
	realizedCNY       *big.Rat
	realizedCostCNY   *big.Rat
	remainingHKD      *big.Rat
	remainingCostCNY  *big.Rat
	cashbackHKD       *big.Rat
	closureCode       OfframpClosureStatusCode
	closureStatus     string
	hkdStageRate      *big.Rat
	actualCombRate    *big.Rat
	costDiffCNY       *big.Rat
	costDiffRatio     *big.Rat
	checkCode         OfframpCheckStatusCode
	checkStatus       string
	spendCrossCount   int
	fxCrossCount      int
	priorityScore     int
}

type pinnedLeg struct {
	batchCode string
	amountHKD *big.Rat
}

type hkdWork struct {
	usage                 OfframpHKDUsage
	usageCode             string
	settlementDate        string
	monthKey              string
	isMonthOnly           bool
	tierIdx               int
	usedHKD               *big.Rat
	realizedCNY           *big.Rat
	feeCNY                *big.Rat
	grossSpendCNY         *big.Rat
	cashbackRate          *big.Rat
	rateLocked            bool
	cashbackHKD           *big.Rat
	netUsedHKD            *big.Rat
	pinnedLegs            []pinnedLeg
	pinnedValid           bool
	dataCheckCode         OfframpCheckStatusCode
	dataCheck             string
	checkCode             OfframpCheckStatusCode
	checkStatus           string
	allocs                []ComputedAllocation
	allocatedCostCNY      *big.Rat
	costDiffCNY           *big.Rat
	costDiffRatio         *big.Rat
	exFeeCostDiffCNY      *big.Rat
	exFeeCostDiffRatio    *big.Rat
	effRateHKDPerCNY      *big.Rat
	effRateCNYPerHKD      *big.Rat
	exFeeEffRateCNYPerHKD *big.Rat
	costRateHKDPerCNY     *big.Rat
	costRateCNYPerHKD     *big.Rat
}

type allocInternal struct {
	usage        *hkdWork
	batch        *batchWork
	allocatedHKD *big.Rat
	unitCost     *big.Rat
	costCNY      *big.Rat
	realizedCNY  *big.Rat
	pnlCNY       *big.Rat
	cashbackHKD  *big.Rat
	mode         string
	splitCount   int
	legIndex     int
}

type allocationAccum struct {
	computedAllocs   []ComputedAllocation
	batchUsedHKD     map[int64]*big.Rat
	batchSpendHKD    map[int64]*big.Rat
	batchFXHKD       map[int64]*big.Rat
	batchSpendCNY    map[int64]*big.Rat
	batchFXCNY       map[int64]*big.Rat
	batchCostCNY     map[int64]*big.Rat
	batchCashbackHKD map[int64]*big.Rat
}

type offrampAllocationResult struct {
	hkdWorks            []*hkdWork
	pendingAuditBatches map[string]bool
	allAllocs           []allocInternal
	accum               allocationAccum
}

type offrampPnLSummary struct {
	totalInvestedCNY        *big.Rat
	totalPurchasedUSDT      *big.Rat
	validBuyMonths          int
	latestPeriodCode        string
	holdingUSDT             *big.Rat
	holdingCostCNY          *big.Rat
	poolAvgCost             *big.Rat
	histBuyAvg              *big.Rat
	totalDirectOutUSDT      *big.Rat
	totalDirectRealCNY      *big.Rat
	totalDirectCostCNY      *big.Rat
	totalDirectCashbackUSDC *big.Rat
	totalBatchOutUSDT       *big.Rat
	hkdPoolRemHKD           *big.Rat
	hkdPoolRemCost          *big.Rat
	inTransitUSDT           *big.Rat
	inTransitCost           *big.Rat
	totalRealizedCNY        *big.Rat
	totalRealizedCostCNY    *big.Rat
	realizedCostDiffCNY     *big.Rat
	realizedCostDiffRatio   *big.Rat
	closedOfframpRate       *big.Rat
	activeBatchCount        int
	openBatchCount          int
	monthlyAllowance        *big.Rat
	totalAllowance          *big.Rat
	remainingAllowance      *big.Rat
	totalCashbackHKD           *big.Rat
	totalHKDPaymentFeeCNY      *big.Rat
	totalUSDTPaymentFeeCNY     *big.Rat
	totalPaymentFeeCNY         *big.Rat
	exFeeRealizedCNY           *big.Rat
	exFeeRealizedCostDiffCNY   *big.Rat
	exFeeRealizedCostDiffRatio *big.Rat
	spendCrossUsages           int
	fxCrossUsages           int
	pools                   []OfframpPoolRow
	realizedBreakdown       []OfframpRealizedRow
	routeStats              []OfframpRouteStat
}

type offrampConservationResult struct {
	diffCNY  *big.Rat
	balanced bool
	alerts   []OfframpAlert
}

// ComputeOfframpWorkspace runs the complete deterministic exact-rational
// recalculation across cost periods, batches, USDT direct-spend, HKD pinned &
// FIFO allocations, cashback reconciliations, and global summary/conservation.
func ComputeOfframpWorkspace(raw OfframpRawData) OfframpWorkspace {
	input := normalizeOfframpInput(raw)

	// 1. Cost carry-over: USDT direct-spend demand, moving-weighted-average cost periods, and direct-spend pricing.
	usdtWorks, directDemand := prepareUSDTUsages(input.usdtUsages, input.channelByCode, input.rulesByChannel, input.periodExists)
	periodWorks, periodByCode := computeCostCarryOver(input.periods, input.batches, directDemand)
	finalizeUSDTUsages(usdtWorks, periodByCode)

	// 2. Batch pool entry (pre-allocation).
	batchWorks, batchByCode := prepareBatchPoolEntries(input.batches, periodByCode)

	// 3. HKD usage validation, pinned batch reservation, and FIFO allocation.
	allocResult := runHKDFIFOAllocation(input.hkdUsages, input.rulesByChannel, batchWorks, batchByCode)

	// 4. Batch finalization and global P&L / route summary.
	finalizeBatchMetrics(batchWorks, allocResult.accum, allocResult.pendingAuditBatches)
	pnl := summarizeOfframpPnL(input.settings, periodWorks, batchWorks, allocResult.hkdWorks, allocResult.allAllocs, usdtWorks)

	// 5. Global cost conservation check and cross-table alert aggregation.
	conservation := verifyCostConservation(pnl, periodWorks, batchWorks, allocResult.hkdWorks, usdtWorks)

	// 6. Materialize output workspace.
	return buildOfframpWorkspace(input, periodWorks, batchWorks, allocResult.hkdWorks, allocResult.accum.computedAllocs, usdtWorks, pnl, conservation)
}

// =========================================================================
// STAGE 0: Canonical Sorting & Indexing
// =========================================================================

func normalizeOfframpInput(raw OfframpRawData) offrampNormalizedInput {
	channels := append([]OfframpChannel(nil), raw.Channels...)
	sort.Slice(channels, func(i, j int) bool {
		if channels[i].SortOrder != channels[j].SortOrder {
			return channels[i].SortOrder < channels[j].SortOrder
		}
		return channels[i].ID < channels[j].ID
	})

	rules := append([]OfframpCashbackRule(nil), raw.CashbackRules...)
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].ChannelCode != rules[j].ChannelCode {
			return rules[i].ChannelCode < rules[j].ChannelCode
		}
		if rules[i].EffectiveDate != rules[j].EffectiveDate {
			return rules[i].EffectiveDate < rules[j].EffectiveDate
		}
		return rules[i].ID < rules[j].ID
	})

	periods := append([]OfframpCostPeriod(nil), raw.CostPeriods...)
	sort.Slice(periods, func(i, j int) bool {
		return periods[i].PeriodCode < periods[j].PeriodCode
	})

	batches := append([]OfframpBatch(nil), raw.Batches...)
	sort.Slice(batches, func(i, j int) bool {
		if batches[i].WithdrawalDate != batches[j].WithdrawalDate {
			return batches[i].WithdrawalDate < batches[j].WithdrawalDate
		}
		if batches[i].BatchCode != batches[j].BatchCode {
			return batches[i].BatchCode < batches[j].BatchCode
		}
		return batches[i].ID < batches[j].ID
	})

	hkdUsages := append([]OfframpHKDUsage(nil), raw.HKDUsages...)
	sort.Slice(hkdUsages, func(i, j int) bool {
		if hkdUsages[i].SeqNo != hkdUsages[j].SeqNo {
			return hkdUsages[i].SeqNo < hkdUsages[j].SeqNo
		}
		return hkdUsages[i].ID < hkdUsages[j].ID
	})

	usdtUsages := append([]OfframpUSDTUsage(nil), raw.USDTUsages...)
	sort.Slice(usdtUsages, func(i, j int) bool {
		if usdtUsages[i].SeqNo != usdtUsages[j].SeqNo {
			return usdtUsages[i].SeqNo < usdtUsages[j].SeqNo
		}
		return usdtUsages[i].ID < usdtUsages[j].ID
	})

	recons := append([]OfframpCashbackReconciliation(nil), raw.Reconciliations...)
	sort.Slice(recons, func(i, j int) bool {
		if recons[i].ReconcileDate != recons[j].ReconcileDate {
			return recons[i].ReconcileDate < recons[j].ReconcileDate
		}
		return recons[i].ID < recons[j].ID
	})

	channelByCode := make(map[string]OfframpChannel, len(channels))
	for _, ch := range channels {
		channelByCode[ch.Code] = ch
	}
	rulesByChannel := make(map[string][]OfframpCashbackRule)
	for _, r := range rules {
		rulesByChannel[r.ChannelCode] = append(rulesByChannel[r.ChannelCode], r)
	}
	periodExists := make(map[string]bool, len(periods))
	for _, p := range periods {
		periodExists[p.PeriodCode] = true
	}

	return offrampNormalizedInput{
		settings:       raw.Settings,
		channels:       channels,
		rules:          rules,
		periods:        periods,
		batches:        batches,
		hkdUsages:      hkdUsages,
		usdtUsages:     usdtUsages,
		recons:         recons,
		channelByCode:  channelByCode,
		rulesByChannel: rulesByChannel,
		periodExists:   periodExists,
	}
}
