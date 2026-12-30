package domain

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	ratZero       = big.NewRat(0, 1)
	ratOne        = big.NewRat(1, 1)
	ratHundred    = big.NewRat(100, 1)
	ratQtyEps     = big.NewRat(1, 100_000_000) // 1e-8
	ratCostEps    = big.NewRat(1, 1_000_000)   // 1e-6
	ratSplitMatch = big.NewRat(1, 1000)        // 0.001
)

func mustParseRat(s string) *big.Rat {
	r, ok := parseRatOpt(s)
	if !ok || r == nil {
		return new(big.Rat)
	}
	return r
}

func parseRatOpt(s string) (*big.Rat, bool) {
	cleaned := strings.TrimSpace(s)
	if cleaned == "" {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(cleaned)
	if !ok {
		return nil, false
	}
	return r, true
}

func parseRatPtr(p *string) (*big.Rat, bool) {
	if p == nil {
		return nil, false
	}
	return parseRatOpt(*p)
}

func ratAdd(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Add(a, b)
}

func ratSub(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Sub(a, b)
}

func ratMul(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Mul(a, b)
}

func ratDiv(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Quo(a, b)
}

func ratAbs(a *big.Rat) *big.Rat {
	return new(big.Rat).Abs(a)
}

func ratMin(a, b *big.Rat) *big.Rat {
	if a.Cmp(b) <= 0 {
		return new(big.Rat).Set(a)
	}
	return new(big.Rat).Set(b)
}

func ratMax(a, b *big.Rat) *big.Rat {
	if a.Cmp(b) >= 0 {
		return new(big.Rat).Set(a)
	}
	return new(big.Rat).Set(b)
}

func pow10Big(scale int) *big.Int {
	p := big.NewInt(1)
	ten := big.NewInt(10)
	for i := 0; i < scale; i++ {
		p.Mul(p, ten)
	}
	return p
}

// roundRatHalfUp rounds r to the given decimal scale using standard half-away-from-zero
// rounding (matching Excel's ROUND function).
func roundRatHalfUp(r *big.Rat, scale int) *big.Rat {
	if r == nil || r.Sign() == 0 {
		return new(big.Rat)
	}
	neg := r.Sign() < 0
	abs := ratAbs(r)
	factor := pow10Big(scale)

	// scaled = abs * 10^scale = num / den
	num := new(big.Int).Mul(abs.Num(), factor)
	den := abs.Denom()

	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	// Round up if 2*rem >= den
	twiceRem := new(big.Int).Lsh(rem, 1)
	if twiceRem.Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	res := new(big.Rat).SetFrac(q, factor)
	if neg && res.Sign() != 0 {
		res.Neg(res)
	}
	return res
}

// truncRat truncates r toward zero to the given decimal scale (matching Excel's TRUNC).
func truncRat(r *big.Rat, scale int) *big.Rat {
	if r == nil || r.Sign() == 0 {
		return new(big.Rat)
	}
	neg := r.Sign() < 0
	abs := ratAbs(r)
	factor := pow10Big(scale)

	num := new(big.Int).Mul(abs.Num(), factor)
	q := new(big.Int).Quo(num, abs.Denom())
	res := new(big.Rat).SetFrac(q, factor)
	if neg && res.Sign() != 0 {
		res.Neg(res)
	}
	return res
}

func formatRatFixed(r *big.Rat, scale int) string {
	if r == nil {
		return ""
	}
	rounded := roundRatHalfUp(r, scale)
	if rounded.Sign() == 0 {
		if scale == 0 {
			return "0"
		}
		return "0." + strings.Repeat("0", scale)
	}
	neg := rounded.Sign() < 0
	abs := ratAbs(rounded)
	factor := pow10Big(scale)
	scaled := new(big.Int).Quo(new(big.Int).Mul(abs.Num(), factor), abs.Denom())

	intPart, fracPart := new(big.Int).QuoRem(scaled, factor, new(big.Int))
	sign := ""
	if neg {
		sign = "-"
	}
	if scale == 0 {
		return sign + intPart.String()
	}
	fracStr := fracPart.String()
	if len(fracStr) < scale {
		fracStr = strings.Repeat("0", scale-len(fracStr)) + fracStr
	}
	return fmt.Sprintf("%s%s.%s", sign, intPart.String(), fracStr)
}

func formatRatFixedPtr(r *big.Rat, scale int) *string {
	if r == nil {
		return nil
	}
	s := formatRatFixed(r, scale)
	return &s
}

func formatRatTrimmed(r *big.Rat, minScale, maxScale int) string {
	s := formatRatFixed(r, maxScale)
	dot := strings.IndexByte(s, '.')
	if dot < 0 {
		return s
	}
	intPart := s[:dot]
	frac := strings.TrimRight(s[dot+1:], "0")
	if len(frac) < minScale {
		frac += strings.Repeat("0", minScale-len(frac))
	}
	if frac == "" {
		return intPart
	}
	return intPart + "." + frac
}

func formatRatTrimmedPtr(r *big.Rat, minScale, maxScale int) *string {
	if r == nil {
		return nil
	}
	s := formatRatTrimmed(r, minScale, maxScale)
	return &s
}

// formatPctPtr converts a decimal ratio (e.g. -0.018201) to percentage string ("-1.82").
func formatPctPtr(ratio *big.Rat) *string {
	if ratio == nil {
		return nil
	}
	pct := ratMul(ratio, ratHundred)
	return formatRatFixedPtr(pct, 2)
}

// hasMaxDecimals checks if r equals roundRatHalfUp(r, scale) exactly.
func hasMaxDecimals(r *big.Rat, scale int) bool {
	return r.Cmp(roundRatHalfUp(r, scale)) == 0
}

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
		// Last calendar day of that month: day 0 of next month.
		lastDay := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC)
		return lastDay.Format("2006-01-02"), cleaned, true, true
	}
	return "", "", false, false
}

func prevCostPeriodCode(periodCode string) string {
	// periodCode format: COST-YYYYMM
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
	// monthKey: YYYY-MM -> COST-YYYYMM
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
	case "EUR路":
		return "EUR"
	case "GBP路":
		return "GBP"
	case "ether.fi":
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
	usage           OfframpUSDTUsage
	consumeDate     string
	monthKey        string
	isMonthOnly     bool
	pricingCode     string
	consumeCostCode string
	spendCNY        *big.Rat
	grossUSDC       *big.Rat
	rate            *big.Rat
	rateLocked      bool
	tierIdx         int
	cashbackUSDC    *big.Rat
	netUSDC         *big.Rat
	inputCheck      string
	checkStatus     string
	prevUnitCost    *big.Rat
	netCostCNY      *big.Rat
	costDiffCNY     *big.Rat
	costDiffRatio   *big.Rat
	effectiveRate   *big.Rat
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
	batchOutCostCNY  *big.Rat // nil if failed
	directReqUSDT    *big.Rat
	directOutUSDT    *big.Rat
	directOutCostCNY *big.Rat
	endingUSDT       *big.Rat
	endingCostCNY    *big.Rat
	endingAvgCost    *big.Rat
	isValidBuyMonth  bool
	directCheck      string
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
	closureStatus     string
	hkdStageRate      *big.Rat
	actualCombRate    *big.Rat
	costDiffCNY       *big.Rat
	costDiffRatio     *big.Rat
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
	usage             OfframpHKDUsage
	usageCode         string
	settlementDate    string
	monthKey          string
	usedHKD           *big.Rat
	realizedCNY       *big.Rat
	cashbackRate      *big.Rat
	rateLocked        bool
	cashbackHKD       *big.Rat
	netUsedHKD        *big.Rat
	pinnedLegs        []pinnedLeg
	pinnedValid       bool
	dataCheck         string
	checkStatus       string
	allocs            []ComputedAllocation
	allocatedCostCNY  *big.Rat
	costDiffCNY       *big.Rat
	costDiffRatio     *big.Rat
	effRateHKDPerCNY  *big.Rat
	effRateCNYPerHKD  *big.Rat
	costRateHKDPerCNY *big.Rat
	costRateCNYPerHKD *big.Rat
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
	totalCashbackHKD        *big.Rat
	spendCrossUsages        int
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

// =========================================================================
// STAGE 1: Cost Carry-Over (USDT Direct-Spend + Moving Weighted Average)
// =========================================================================

func prepareUSDTUsages(
	usdtUsages []OfframpUSDTUsage,
	channelByCode map[string]OfframpChannel,
	rulesByChannel map[string][]OfframpCashbackRule,
	periodExists map[string]bool,
) ([]*usdtWork, map[string]*big.Rat) {
	usdtWorks := make([]*usdtWork, len(usdtUsages))
	segmentCounts := make(map[string]int)

	for i, u := range usdtUsages {
		w := &usdtWork{usage: u}
		usdtWorks[i] = w

		dateStr, mKey, isMonthOnly, okDate := ParsePeriodOrDate(u.PeriodInput)
		if okDate {
			w.consumeDate = dateStr
			w.monthKey = mKey
			w.isMonthOnly = isMonthOnly
			w.consumeCostCode = monthKeyToCostCode(mKey)
			w.pricingCode = prevCostPeriodCode(w.consumeCostCode)
		}

		if r, ok := parseRatOpt(u.SpendCNY); ok {
			w.spendCNY = r
		}
		if r, ok := parseRatOpt(u.GrossUSDC); ok {
			w.grossUSDC = r
		}

		chRules := rulesByChannel[u.ChannelCode]
		if okDate {
			for idx, rule := range chRules {
				if rule.EffectiveDate <= dateStr {
					w.tierIdx = idx + 1
				}
			}
			if w.tierIdx > 0 {
				segKey := fmt.Sprintf("%s|%s|%d", u.ChannelCode, mKey, w.tierIdx)
				segmentCounts[segKey]++
			}
		}

		if locked, ok := parseRatPtr(u.LockedCashbackRate); ok {
			w.rate = locked
			w.rateLocked = true
		} else if w.tierIdx > 0 {
			if rr, ok := parseRatOpt(chRules[w.tierIdx-1].Rate); ok {
				w.rate = rr
			}
		}

		if w.grossUSDC != nil && w.rate != nil {
			w.cashbackUSDC = truncRat(ratMul(w.grossUSDC, w.rate), 2)
			w.netUSDC = roundRatHalfUp(ratSub(w.grossUSDC, w.cashbackUSDC), 3)
			if w.spendCNY != nil && w.netUSDC.Sign() > 0 {
				w.effectiveRate = ratDiv(w.spendCNY, w.netUSDC)
			}
		}
	}

	directDemandByCostCode := make(map[string]*big.Rat)
	for _, w := range usdtWorks {
		u := w.usage
		ch, chOK := channelByCode[u.ChannelCode]
		midMonthChanges := countMidMonthCashbackChanges(rulesByChannel[u.ChannelCode], w.consumeDate, w.monthKey)
		segKey := fmt.Sprintf("%s|%s|%d", u.ChannelCode, w.monthKey, w.tierIdx)

		switch {
		case w.consumeDate == "":
			w.inputCheck = "请填月份或日期"
		case !chOK || ch.UsageScope != OfframpScopeUSDT:
			w.inputCheck = "请核对渠道"
		case w.spendCNY == nil || w.spendCNY.Sign() <= 0 || w.grossUSDC == nil || w.grossUSDC.Sign() <= 0:
			w.inputCheck = "请填消费和扣除金额"
		case !hasMaxDecimals(w.grossUSDC, 3):
			w.inputCheck = "毛扣最多三位小数"
		case w.rate == nil || w.rate.Sign() < 0 || w.rate.Cmp(ratOne) >= 0:
			w.inputCheck = "请核对返现率"
		case midMonthChanges > 0 && w.isMonthOnly && !w.rateLocked:
			w.inputCheck = "月中变更，请按日期分段"
		case w.tierIdx > 0 && segmentCounts[segKey] > 1:
			w.inputCheck = "同月同档请合并"
		case !periodExists[w.consumeCostCode]:
			w.inputCheck = "请补消费月成本期次"
		default:
			w.inputCheck = "OK"
		}

		if w.inputCheck == "OK" && w.netUSDC != nil {
			cur := directDemandByCostCode[w.consumeCostCode]
			if cur == nil {
				cur = new(big.Rat)
			}
			directDemandByCostCode[w.consumeCostCode] = ratAdd(cur, w.netUSDC)
		}
	}

	return usdtWorks, directDemandByCostCode
}

func countMidMonthCashbackChanges(chRules []OfframpCashbackRule, consumeDate, monthKey string) int {
	if consumeDate == "" || len(monthKey) != 7 {
		return 0
	}
	monthStart := monthKey + "-01"
	t, _ := time.Parse("2006-01-02", monthStart)
	nextMonthStart := t.AddDate(0, 1, 0).Format("2006-01-02")
	changes := 0
	for _, rule := range chRules {
		if rule.EffectiveDate > monthStart && rule.EffectiveDate < nextMonthStart {
			changes++
		}
	}
	return changes
}

func computeCostCarryOver(
	periods []OfframpCostPeriod,
	batches []OfframpBatch,
	directDemandByCostCode map[string]*big.Rat,
) ([]*periodWork, map[string]*periodWork) {
	batchOutUSDTByPeriod := make(map[string]*big.Rat)
	batchOutCountByPeriod := make(map[string]int)
	for _, b := range batches {
		if b.RecordStatus == OfframpStatusVoid {
			continue
		}
		if qty, ok := parseRatOpt(b.StartUSDT); ok && qty.Sign() > 0 {
			cur := batchOutUSDTByPeriod[b.CostPeriodCode]
			if cur == nil {
				cur = new(big.Rat)
			}
			batchOutUSDTByPeriod[b.CostPeriodCode] = ratAdd(cur, qty)
			batchOutCountByPeriod[b.CostPeriodCode]++
		}
	}

	periodWorks := make([]*periodWork, len(periods))
	periodByCode := make(map[string]*periodWork, len(periods))

	cumInvested := new(big.Rat)
	cumPurchased := new(big.Rat)
	cumBatchOutUSDT := new(big.Rat)
	cumBatchOutCost := new(big.Rat)
	cumDirectOutUSDT := new(big.Rat)
	cumDirectOutCost := new(big.Rat)
	allPriorOK := true

	for i, p := range periods {
		pw := &periodWork{
			period:           p,
			investedCNY:      mustParseRat(p.InvestedCNY),
			purchasedUSDT:    mustParseRat(p.PurchasedUSDT),
			batchOutUSDT:     new(big.Rat),
			batchOutCount:    batchOutCountByPeriod[p.PeriodCode],
			directReqUSDT:    new(big.Rat),
			directOutUSDT:    new(big.Rat),
			directOutCostCNY: new(big.Rat),
		}
		if mc, ok := parseRatPtr(p.ManualOutCost); ok {
			pw.manualOutCost = mc
		}
		if q := batchOutUSDTByPeriod[p.PeriodCode]; q != nil {
			pw.batchOutUSDT = new(big.Rat).Set(q)
		}
		if dq := directDemandByCostCode[p.PeriodCode]; dq != nil {
			pw.directReqUSDT = roundRatHalfUp(dq, 3)
		}
		if pw.purchasedUSDT.Sign() > 0 {
			pw.monthBuyAvg = ratDiv(pw.investedCNY, pw.purchasedUSDT)
		}
		pw.isValidBuyMonth = pw.investedCNY.Sign() > 0 && pw.purchasedUSDT.Sign() > 0

		cumInvested = ratAdd(cumInvested, pw.investedCNY)
		cumPurchased = ratAdd(cumPurchased, pw.purchasedUSDT)
		pw.cumInvestedCNY = new(big.Rat).Set(cumInvested)
		pw.cumPurchasedUSDT = new(big.Rat).Set(cumPurchased)
		if cumPurchased.Sign() > 0 {
			pw.cumBuyAvg = ratDiv(cumInvested, cumPurchased)
		}

		// Available inventory & cost BEFORE this period's outflows.
		availUSDT := ratSub(ratSub(cumPurchased, cumBatchOutUSDT), cumDirectOutUSDT)
		availCost := ratSub(ratSub(cumInvested, cumBatchOutCost), cumDirectOutCost)

		if allPriorOK && availUSDT.Sign() > 0 && availCost.Sign() >= 0 {
			pw.periodAutoAvg = ratDiv(availCost, availUSDT)
		}

		batchOutCost, batchCheck := computePeriodBatchOutCost(pw, availUSDT, availCost, allPriorOK)
		pw.batchOutCostCNY = batchOutCost

		if pw.batchOutCostCNY == nil {
			allPriorOK = false
			pw.directCheck = "请核对成本池"
			pw.checkStatus = batchCheck
		} else {
			cumBatchOutUSDT = ratAdd(cumBatchOutUSDT, pw.batchOutUSDT)
			cumBatchOutCost = ratAdd(cumBatchOutCost, pw.batchOutCostCNY)

			availAfterBatchUSDT := roundRatHalfUp(ratSub(availUSDT, pw.batchOutUSDT), 8)
			availAfterBatchCost := ratSub(availCost, pw.batchOutCostCNY)

			var prevPW *periodWork
			if i > 0 {
				prevPW = periodWorks[i-1]
			}
			directOutUSDT, directOutCost, directCheck := computePeriodDirectOut(pw, prevPW, availAfterBatchUSDT, availAfterBatchCost)
			pw.directCheck = directCheck
			pw.directOutUSDT = directOutUSDT
			pw.directOutCostCNY = directOutCost

			cumDirectOutUSDT = ratAdd(cumDirectOutUSDT, pw.directOutUSDT)
			cumDirectOutCost = ratAdd(cumDirectOutCost, pw.directOutCostCNY)

			endingUSDT := roundRatHalfUp(ratSub(availAfterBatchUSDT, pw.directOutUSDT), 8)
			if ratAbs(endingUSDT).Cmp(ratQtyEps) < 0 {
				endingUSDT = new(big.Rat)
			}
			endingCost := ratSub(availAfterBatchCost, pw.directOutCostCNY)
			if ratAbs(endingCost).Cmp(ratCostEps) < 0 {
				endingCost = new(big.Rat)
			}
			pw.endingUSDT = endingUSDT
			pw.endingCostCNY = endingCost
			if endingUSDT.Cmp(ratQtyEps) > 0 {
				pw.endingAvgCost = ratDiv(endingCost, endingUSDT)
			}

			if pw.directCheck != "OK" {
				pw.checkStatus = pw.directCheck
			} else {
				pw.checkStatus = "OK"
			}
		}

		periodWorks[i] = pw
		periodByCode[p.PeriodCode] = pw
	}

	return periodWorks, periodByCode
}

func computePeriodBatchOutCost(
	pw *periodWork,
	availUSDT *big.Rat,
	availCost *big.Rat,
	allPriorOK bool,
) (*big.Rat, string) {
	switch {
	case pw.investedCNY.Sign() < 0:
		return nil, "投入CNY需为非负数"
	case pw.purchasedUSDT.Sign() < 0:
		return nil, "入池USDT需为非负数"
	case pw.manualOutCost != nil && pw.manualOutCost.Sign() <= 0:
		return nil, "手动成本需为正数或留空"
	case !allPriorOK:
		return nil, "前期成本未结转，请先处理前期"
	case ratAdd(availUSDT, ratQtyEps).Cmp(pw.batchOutUSDT) < 0:
		return nil, "转出数量超过原池可用USDT"
	case pw.batchOutUSDT.Sign() == 0:
		if availUSDT.Sign() == 0 && ratAbs(availCost).Cmp(ratCostEps) >= 0 {
			return nil, "无库存仍有成本，请核实投入或转出"
		}
		return new(big.Rat), "OK"
	default:
		unitCost := pw.periodAutoAvg
		if pw.manualOutCost != nil {
			unitCost = pw.manualOutCost
		}
		if unitCost == nil || unitCost.Sign() < 0 {
			return nil, "本期成本数据不完整"
		}
		tentative := ratMul(pw.batchOutUSDT, unitCost)
		remQty := ratSub(availUSDT, pw.batchOutUSDT)
		remCost := ratSub(availCost, tentative)
		if tentative.Cmp(ratAdd(availCost, ratCostEps)) > 0 {
			return nil, "手动转出成本超过可用总成本"
		}
		if ratAbs(remQty).Cmp(ratQtyEps) < 0 && ratAbs(remCost).Cmp(ratCostEps) >= 0 {
			return nil, "库存清空需结清成本，请清空手动值采用自动成本"
		}
		return tentative, "OK"
	}
}

func computePeriodDirectOut(
	pw *periodWork,
	prevPW *periodWork,
	availAfterBatchUSDT *big.Rat,
	availAfterBatchCost *big.Rat,
) (*big.Rat, *big.Rat, string) {
	if pw.directReqUSDT.Sign() == 0 {
		return new(big.Rat), new(big.Rat), "OK"
	}
	expectedPrev := prevCostPeriodCode(pw.period.PeriodCode)
	switch {
	case prevPW == nil || prevPW.period.PeriodCode != expectedPrev:
		return new(big.Rat), new(big.Rat), "请补上月成本期次"
	case prevPW.checkStatus != "OK" || prevPW.endingAvgCost == nil || prevPW.endingAvgCost.Sign() <= 0:
		return new(big.Rat), new(big.Rat), "请核对上月末均价"
	case pw.directReqUSDT.Cmp(ratAdd(availAfterBatchUSDT, ratQtyEps)) > 0:
		return new(big.Rat), new(big.Rat), "当月原池余额不足"
	default:
		directCost := ratMul(pw.directReqUSDT, prevPW.endingAvgCost)
		if directCost.Cmp(ratAdd(availAfterBatchCost, ratCostEps)) > 0 {
			return new(big.Rat), new(big.Rat), "当月原池成本不足"
		}
		if ratAbs(ratSub(pw.directReqUSDT, availAfterBatchUSDT)).Cmp(ratQtyEps) < 0 &&
			ratAbs(ratSub(directCost, availAfterBatchCost)).Cmp(ratCostEps) > 0 {
			return new(big.Rat), new(big.Rat), "清空库存请核成本"
		}
		return new(big.Rat).Set(pw.directReqUSDT), directCost, "OK"
	}
}

func finalizeUSDTUsages(usdtWorks []*usdtWork, periodByCode map[string]*periodWork) {
	for _, w := range usdtWorks {
		if w.inputCheck != "OK" {
			w.checkStatus = w.inputCheck
			continue
		}
		cp := periodByCode[w.consumeCostCode]
		prevCP := periodByCode[w.pricingCode]
		if cp == nil {
			w.checkStatus = "请补消费月成本期次"
			continue
		}
		if cp.directCheck != "OK" {
			w.checkStatus = cp.directCheck
			continue
		}
		if prevCP == nil || prevCP.endingAvgCost == nil || prevCP.endingAvgCost.Sign() <= 0 {
			w.checkStatus = "请核对原池均价"
			continue
		}
		w.checkStatus = "OK"
		w.prevUnitCost = prevCP.endingAvgCost
		w.netCostCNY = ratMul(w.netUSDC, w.prevUnitCost)
		w.costDiffCNY = ratSub(w.spendCNY, w.netCostCNY)
		if w.netCostCNY.Sign() > 0 {
			w.costDiffRatio = ratDiv(w.costDiffCNY, w.netCostCNY)
		}
	}
}

// =========================================================================
// STAGE 2: Batch Pool Entry (Pre-Allocation)
// =========================================================================

func prepareBatchPoolEntries(
	batches []OfframpBatch,
	periodByCode map[string]*periodWork,
) ([]*batchWork, map[string]*batchWork) {
	batchWorks := make([]*batchWork, len(batches))
	batchByCode := make(map[string]*batchWork, len(batches))

	for i, b := range batches {
		bw := &batchWork{
			batch:          b,
			krakenCur:      deriveKrakenCurrency(b.RouteSource, b.KrakenCurrency),
			wiseOutCur:     deriveWiseOutCurrency(b.RouteType),
			startUSDT:      mustParseRat(b.StartUSDT),
			pinnedReserved: new(big.Rat),
			fifoAvailable:  new(big.Rat),
			allocs:         []ComputedAllocation{},
		}

		if cp := periodByCode[b.CostPeriodCode]; cp != nil && cp.batchOutCostCNY != nil {
			if cp.manualOutCost != nil {
				bw.appliedUnitCost = cp.manualOutCost
			} else if cp.periodAutoAvg != nil {
				bw.appliedUnitCost = cp.periodAutoAvg
			}
		}

		wiseArr, hasWiseArr := parseRatPtr(b.WiseArrivalAmount)
		wiseFee, hasWiseFee := parseRatPtr(b.WiseFee)
		if !hasWiseFee {
			wiseFee = new(big.Rat)
		}

		if b.RecordStatus != OfframpStatusVoid {
			if b.RouteType == OfframpRouteToHKD && hasWiseArr {
				bw.hkdArrival = ratSub(wiseArr, wiseFee)
			}
			if b.RouteType == OfframpRouteDirectCNY && hasWiseArr {
				bw.directCNYArrival = ratSub(wiseArr, wiseFee)
			}
			if bw.startUSDT.Sign() > 0 && bw.appliedUnitCost != nil && bw.appliedUnitCost.Sign() > 0 {
				bw.batchTotalCostCNY = ratMul(bw.startUSDT, bw.appliedUnitCost)
			}
		}

		effDate := b.WithdrawalDate
		hasCustomPoolDate := false
		if b.EffectivePoolDate != nil && strings.TrimSpace(*b.EffectivePoolDate) != "" {
			effDate = strings.TrimSpace(*b.EffectivePoolDate)
			hasCustomPoolDate = true
		}

		switch {
		case b.RouteType == OfframpRouteDirectCardCNY && b.RecordStatus != OfframpStatusVoid:
			bw.poolCheck = "请改填USDT去向"
		case b.RecordStatus == OfframpStatusVoid:
			bw.poolCheck = "作废"
		case bw.startUSDT.Sign() <= 0:
			bw.poolCheck = "请核起始USDT"
		case bw.appliedUnitCost == nil || bw.appliedUnitCost.Sign() <= 0:
			bw.poolCheck = "请核成本期次"
		case b.RecordStatus == OfframpStatusInTransit && (hasWiseArr || hasCustomPoolDate):
			bw.poolCheck = "到账后请更新状态"
		case b.RecordStatus == OfframpStatusInTransit:
			bw.poolCheck = "在途"
		case b.RouteType == OfframpRouteToHKD && (bw.hkdArrival == nil || bw.hkdArrival.Sign() <= 0):
			bw.poolCheck = "待补HKD到账"
		case b.RouteType == OfframpRouteDirectCNY && (bw.directCNYArrival == nil || bw.directCNYArrival.Sign() <= 0):
			bw.poolCheck = "待补CNY到账"
		case hasCustomPoolDate && effDate < b.WithdrawalDate:
			bw.poolCheck = "请核实际入池日"
		default:
			bw.poolCheck = "OK"
		}

		if bw.poolCheck == "OK" && b.RouteType == OfframpRouteToHKD {
			bw.poolCurrency = "HKD"
			bw.resolvedPoolDate = effDate
			bw.poolInAmount = new(big.Rat).Set(bw.hkdArrival)
			if bw.batchTotalCostCNY != nil && bw.poolInAmount.Sign() > 0 {
				bw.poolUnitCost = ratDiv(bw.batchTotalCostCNY, bw.poolInAmount)
			}
		}

		batchWorks[i] = bw
		batchByCode[b.BatchCode] = bw
	}

	return batchWorks, batchByCode
}

// =========================================================================
// STAGE 3: HKD Usage Validation, Pinned Reservation, and FIFO Allocation
// =========================================================================

func runHKDFIFOAllocation(
	hkdUsages []OfframpHKDUsage,
	rulesByChannel map[string][]OfframpCashbackRule,
	batchWorks []*batchWork,
	batchByCode map[string]*batchWork,
) offrampAllocationResult {
	hkdWorks, pendingAuditBatches := prepareHKDUsages(hkdUsages, rulesByChannel, batchByCode)

	// Process valid HKD usages in chronological order (settlementDate ASC, seqNo ASC).
	var okHKDWorks []*hkdWork
	for _, w := range hkdWorks {
		if w.dataCheck == "OK" {
			okHKDWorks = append(okHKDWorks, w)
		}
	}
	sort.Slice(okHKDWorks, func(i, j int) bool {
		if okHKDWorks[i].settlementDate != okHKDWorks[j].settlementDate {
			return okHKDWorks[i].settlementDate < okHKDWorks[j].settlementDate
		}
		return okHKDWorks[i].usage.SeqNo < okHKDWorks[j].usage.SeqNo
	})

	reservePinnedAllocations(okHKDWorks, batchByCode)
	allAllocs := allocateHKDUsagesFIFO(okHKDWorks, batchWorks, batchByCode)
	accum := accumulateHKDAllocations(allAllocs, hkdWorks)

	return offrampAllocationResult{
		hkdWorks:            hkdWorks,
		pendingAuditBatches: pendingAuditBatches,
		allAllocs:           allAllocs,
		accum:               accum,
	}
}

func prepareHKDUsages(
	hkdUsages []OfframpHKDUsage,
	rulesByChannel map[string][]OfframpCashbackRule,
	batchByCode map[string]*batchWork,
) ([]*hkdWork, map[string]bool) {
	hkdWorks := make([]*hkdWork, len(hkdUsages))
	cardMonthDupCounts := make(map[string]int)

	for i, u := range hkdUsages {
		w := &hkdWork{
			usage:     u,
			usageCode: fmt.Sprintf("HK-%04d", u.SeqNo),
			allocs:    []ComputedAllocation{},
		}
		hkdWorks[i] = w

		if d, mk, _, ok := ParsePeriodOrDate(u.PeriodInput); ok {
			w.settlementDate = d
			w.monthKey = mk
		}
		if r, ok := parseRatPtr(u.UsedHKD); ok {
			w.usedHKD = r
		}

		switch u.UsageType {
		case OfframpHKDCardSpend:
			if r, ok := parseRatPtr(u.SpendCNY); ok {
				w.realizedCNY = r
			}
			if locked, ok := parseRatPtr(u.LockedCashbackRate); ok {
				w.cashbackRate = locked
				w.rateLocked = true
			} else if u.ChannelCode != "" {
				w.cashbackRate = resolveHKDCashbackRate(rulesByChannel[u.ChannelCode], w.settlementDate)
			}
			if w.usedHKD != nil && w.cashbackRate != nil {
				w.cashbackHKD = truncRat(ratMul(w.usedHKD, w.cashbackRate), 2)
			}
		case OfframpHKDFXToCNY:
			if r, ok := parseRatPtr(u.FXReceivedCNY); ok {
				w.realizedCNY = r
			}
			w.cashbackHKD = new(big.Rat)
		}

		if w.usedHKD != nil && w.cashbackHKD != nil {
			w.netUsedHKD = roundRatHalfUp(ratSub(w.usedHKD, w.cashbackHKD), 2)
		}

		if w.netUsedHKD != nil && w.realizedCNY != nil && w.realizedCNY.Sign() > 0 && w.netUsedHKD.Sign() > 0 {
			w.effRateHKDPerCNY = ratDiv(w.netUsedHKD, w.realizedCNY)
			w.effRateCNYPerHKD = ratDiv(w.realizedCNY, w.netUsedHKD)
		}

		if u.UsageType == OfframpHKDCardSpend &&
			u.EntryMode != OfframpEntryExcluded &&
			u.EntryMode != OfframpEntryPendingAudit &&
			w.monthKey != "" && u.ChannelCode != "" {
			key := w.monthKey + "|" + u.ChannelCode
			cardMonthDupCounts[key]++
		}
	}

	// Track batches referenced by pending_audit rows (matches Excel 换汇待核).
	pendingAuditBatches := make(map[string]bool)
	for _, w := range hkdWorks {
		u := w.usage
		if u.EntryMode == OfframpEntryPendingAudit && strings.TrimSpace(u.PinnedBatchCode) != "" {
			pendingAuditBatches[strings.TrimSpace(u.PinnedBatchCode)] = true
		}

		_, hasSpendCNY := parseRatPtr(u.SpendCNY)
		_, hasFXCNY := parseRatPtr(u.FXReceivedCNY)

		switch {
		case u.EntryMode == OfframpEntryPendingAudit:
			w.dataCheck = "待核，暂不入账"
		case u.EntryMode == OfframpEntryExcluded:
			w.dataCheck = "不计入"
		case u.EntryMode != OfframpEntryAuto && u.EntryMode != OfframpEntryPinned:
			w.dataCheck = "请检查入账方式"
		case w.settlementDate == "":
			w.dataCheck = "请填有效月份或日期"
		case u.UsageType == OfframpHKDPlannedFX && hasFXCNY:
			w.dataCheck = "计划已填到账，待核"
		case u.UsageType == OfframpHKDPlannedFX:
			w.dataCheck = "计划未执行"
		case u.UsageType != OfframpHKDCardSpend && u.UsageType != OfframpHKDFXToCNY:
			w.dataCheck = "请选去向类型"
		case u.UsageType == OfframpHKDCardSpend && hasFXCNY:
			w.dataCheck = "请清空换汇到账"
		case u.UsageType == OfframpHKDFXToCNY && hasSpendCNY:
			w.dataCheck = "请清空消费金额"
		case w.usedHKD == nil || w.usedHKD.Sign() <= 0 || !hasMaxDecimals(w.usedHKD, 2):
			w.dataCheck = "请检查扣款数量"
		case w.realizedCNY == nil || w.realizedCNY.Sign() <= 0:
			w.dataCheck = "请补实际人民币金额"
		case u.UsageType == OfframpHKDCardSpend && (u.ChannelCode == "" || w.cashbackRate == nil || w.cashbackRate.Sign() < 0 || w.cashbackRate.Cmp(ratOne) >= 0):
			w.dataCheck = "请检查卡片或返现率"
		case u.UsageType == OfframpHKDCardSpend && cardMonthDupCounts[w.monthKey+"|"+u.ChannelCode] > 1:
			w.dataCheck = "同月同渠道请合并"
		case u.EntryMode == OfframpEntryPinned:
			legs, check := validatePinnedLegs(u, w.netUsedHKD, w.settlementDate, batchByCode)
			w.pinnedLegs = legs
			w.dataCheck = check
		default:
			w.dataCheck = "OK"
		}

		if w.dataCheck != "OK" {
			w.checkStatus = w.dataCheck
		}
	}

	return hkdWorks, pendingAuditBatches
}

func resolveHKDCashbackRate(chRules []OfframpCashbackRule, settlementDate string) *big.Rat {
	lookupDate := settlementDate
	if lookupDate == "" {
		lookupDate = "9999-12-31"
	}
	var matched *OfframpCashbackRule
	for idx := range chRules {
		if chRules[idx].EffectiveDate <= lookupDate {
			matched = &chRules[idx]
		}
	}
	if matched == nil {
		return nil
	}
	if rr, ok := parseRatOpt(matched.Rate); ok {
		return rr
	}
	return nil
}

func validatePinnedLegs(
	u OfframpHKDUsage,
	netUsedHKD *big.Rat,
	settlementDate string,
	batchByCode map[string]*batchWork,
) ([]pinnedLeg, string) {
	if len(u.PinnedSplits) > 0 {
		splits := append([]OfframpHKDPinnedSplit(nil), u.PinnedSplits...)
		sort.Slice(splits, func(a, b int) bool {
			if splits[a].SortOrder != splits[b].SortOrder {
				return splits[a].SortOrder < splits[b].SortOrder
			}
			return splits[a].ID < splits[b].ID
		})
		seenBatch := make(map[string]bool, len(splits))
		splitSum := new(big.Rat)
		legs := make([]pinnedLeg, 0, len(splits))
		for _, sp := range splits {
			bc := strings.TrimSpace(sp.BatchCode)
			amt, ok := parseRatOpt(sp.AllocatedHKD)
			if bc == "" || !ok || amt.Sign() <= 0 || seenBatch[bc] {
				return nil, "请核历史补充分摊"
			}
			bw := batchByCode[bc]
			if bw == nil || bw.poolCurrency != "HKD" || bw.resolvedPoolDate > settlementDate {
				return nil, "请核历史补充分摊"
			}
			seenBatch[bc] = true
			splitSum = ratAdd(splitSum, amt)
			legs = append(legs, pinnedLeg{batchCode: bc, amountHKD: amt})
		}
		if ratAbs(ratSub(splitSum, netUsedHKD)).Cmp(ratSplitMatch) > 0 {
			return nil, "请核历史补充分摊"
		}
		return legs, "OK"
	}

	if bc := strings.TrimSpace(u.PinnedBatchCode); bc != "" {
		bw := batchByCode[bc]
		if bw == nil || bw.poolCurrency != "HKD" || bw.resolvedPoolDate > settlementDate {
			return nil, "原批次未到账或不匹配"
		}
		return []pinnedLeg{{batchCode: bc, amountHKD: new(big.Rat).Set(netUsedHKD)}}, "OK"
	}

	return nil, "新记录请选自动"
}

// reservePinnedAllocations atomically validates and reserves pinned allocations
// BEFORE building the FIFO queue. If any leg exceeds its target batch's remaining
// unreserved capacity, the entire usage is rejected and no legs are reserved.
func reservePinnedAllocations(okHKDWorks []*hkdWork, batchByCode map[string]*batchWork) {
	for _, w := range okHKDWorks {
		if w.usage.EntryMode != OfframpEntryPinned {
			continue
		}
		canReserve := true
		for idx, leg := range w.pinnedLegs {
			bw := batchByCode[leg.batchCode]
			if bw == nil || ratAdd(bw.pinnedReserved, leg.amountHKD).Cmp(bw.poolInAmount) > 0 {
				canReserve = false
				if idx == 0 {
					w.checkStatus = "原批余额不足"
				} else {
					w.checkStatus = "补充批余额不足"
				}
				break
			}
		}
		if !canReserve {
			continue
		}
		w.pinnedValid = true
		for _, leg := range w.pinnedLegs {
			bw := batchByCode[leg.batchCode]
			bw.pinnedReserved = ratAdd(bw.pinnedReserved, leg.amountHKD)
		}
	}
}

func allocateHKDUsagesFIFO(
	okHKDWorks []*hkdWork,
	batchWorks []*batchWork,
	batchByCode map[string]*batchWork,
) []allocInternal {
	// Build FIFO queue from HKD batches with remaining exact fifoAvailable > 0.
	var fifoBatches []*batchWork
	for _, bw := range batchWorks {
		if bw.poolCurrency != "HKD" {
			continue
		}
		avail := ratSub(bw.poolInAmount, bw.pinnedReserved)
		if avail.Sign() > 0 {
			bw.fifoAvailable = avail
			fifoBatches = append(fifoBatches, bw)
		} else {
			bw.fifoAvailable = new(big.Rat)
		}
	}
	sort.Slice(fifoBatches, func(i, j int) bool {
		if fifoBatches[i].resolvedPoolDate != fifoBatches[j].resolvedPoolDate {
			return fifoBatches[i].resolvedPoolDate < fifoBatches[j].resolvedPoolDate
		}
		return fifoBatches[i].batch.BatchCode < fifoBatches[j].batch.BatchCode
	})

	fifoTotal := new(big.Rat)
	for _, bw := range fifoBatches {
		bw.fifoStart = new(big.Rat).Set(fifoTotal)
		fifoTotal = ratAdd(fifoTotal, bw.fifoAvailable)
		bw.fifoEnd = new(big.Rat).Set(fifoTotal)
	}

	var allAllocs []allocInternal
	fifoCursor := new(big.Rat)

	for _, w := range okHKDWorks {
		if w.usage.EntryMode == OfframpEntryPinned {
			if !w.pinnedValid {
				continue
			}
			w.checkStatus = "OK"
			splitCnt := len(w.pinnedLegs)
			for idx, leg := range w.pinnedLegs {
				bw := batchByCode[leg.batchCode]
				costCNY := ratMul(bw.poolUnitCost, leg.amountHKD)
				realCNY := ratDiv(ratMul(w.realizedCNY, leg.amountHKD), w.netUsedHKD)
				pnlCNY := ratSub(realCNY, costCNY)
				cb := new(big.Rat)
				if idx == 0 {
					cb = new(big.Rat).Set(w.cashbackHKD)
				}
				allAllocs = append(allAllocs, allocInternal{
					usage:        w,
					batch:        bw,
					allocatedHKD: new(big.Rat).Set(leg.amountHKD),
					unitCost:     bw.poolUnitCost,
					costCNY:      costCNY,
					realizedCNY:  realCNY,
					pnlCNY:       pnlCNY,
					cashbackHKD:  cb,
					mode:         string(OfframpEntryPinned),
					splitCount:   splitCnt,
					legIndex:     idx + 1,
				})
			}
			continue
		}

		// Auto FIFO mode: compare exact unrounded cumulative eligible HKD pool
		// as of settlementDate so future batches can never be borrowed.
		eligiblePool := new(big.Rat)
		for _, bw := range fifoBatches {
			if bw.resolvedPoolDate <= w.settlementDate {
				eligiblePool = ratAdd(eligiblePool, bw.fifoAvailable)
			}
		}
		nextCursor := ratAdd(fifoCursor, w.netUsedHKD)
		if nextCursor.Cmp(eligiblePool) > 0 {
			w.checkStatus = "当日池余额不足"
			continue
		}

		rangeStart := new(big.Rat).Set(fifoCursor)
		rangeEnd := nextCursor

		var overlapping []*batchWork
		for _, bw := range fifoBatches {
			if bw.resolvedPoolDate > w.settlementDate {
				continue
			}
			if bw.fifoEnd.Cmp(rangeStart) > 0 && bw.fifoStart.Cmp(rangeEnd) < 0 {
				overlapping = append(overlapping, bw)
			}
		}

		pendingAllocs := make([]allocInternal, 0, len(overlapping))
		allocTotal := new(big.Rat)
		splitCnt := len(overlapping)
		for idx, bw := range overlapping {
			lo := ratMax(rangeStart, bw.fifoStart)
			hi := ratMin(rangeEnd, bw.fifoEnd)
			allocHKD := ratSub(hi, lo)
			if allocHKD.Sign() <= 0 {
				continue
			}
			allocTotal = ratAdd(allocTotal, allocHKD)
			costCNY := ratMul(bw.poolUnitCost, allocHKD)
			realCNY := ratDiv(ratMul(w.realizedCNY, allocHKD), w.netUsedHKD)
			pnlCNY := ratSub(realCNY, costCNY)
			cb := ratDiv(ratMul(w.cashbackHKD, allocHKD), w.netUsedHKD)
			pendingAllocs = append(pendingAllocs, allocInternal{
				usage:        w,
				batch:        bw,
				allocatedHKD: allocHKD,
				unitCost:     bw.poolUnitCost,
				costCNY:      costCNY,
				realizedCNY:  realCNY,
				pnlCNY:       pnlCNY,
				cashbackHKD:  cb,
				mode:         string(OfframpEntryAuto),
				splitCount:   splitCnt,
				legIndex:     idx + 1,
			})
		}

		// Only commit allocations and advance cursor when allocated sum strictly matches netUsedHKD.
		if allocTotal.Cmp(w.netUsedHKD) != 0 {
			w.checkStatus = "当日池余额不足"
			continue
		}
		w.checkStatus = "OK"
		fifoCursor = nextCursor
		allAllocs = append(allAllocs, pendingAllocs...)
	}

	return allAllocs
}

func accumulateHKDAllocations(allAllocs []allocInternal, hkdWorks []*hkdWork) allocationAccum {
	usageCostSums := make(map[int64]*big.Rat)
	accum := allocationAccum{
		computedAllocs:   make([]ComputedAllocation, 0, len(allAllocs)),
		batchUsedHKD:     make(map[int64]*big.Rat),
		batchSpendHKD:    make(map[int64]*big.Rat),
		batchFXHKD:       make(map[int64]*big.Rat),
		batchSpendCNY:    make(map[int64]*big.Rat),
		batchFXCNY:       make(map[int64]*big.Rat),
		batchCostCNY:     make(map[int64]*big.Rat),
		batchCashbackHKD: make(map[int64]*big.Rat),
	}

	addRatMap := func(m map[int64]*big.Rat, key int64, v *big.Rat) {
		if m[key] == nil {
			m[key] = new(big.Rat)
		}
		m[key] = ratAdd(m[key], v)
	}

	for _, a := range allAllocs {
		var ratio *big.Rat
		if a.costCNY.Sign() > 0 {
			ratio = ratDiv(a.pnlCNY, a.costCNY)
		}
		ca := ComputedAllocation{
			UsageCode:        a.usage.usageCode,
			UsageID:          a.usage.usage.ID,
			SettlementDate:   a.usage.settlementDate,
			Currency:         "HKD",
			UsageType:        string(a.usage.usage.UsageType),
			ChannelCode:      a.usage.usage.ChannelCode,
			BatchCode:        a.batch.batch.BatchCode,
			BatchID:          a.batch.batch.ID,
			AllocatedHKD:     formatRatTrimmed(a.allocatedHKD, 2, 4),
			UnitCostCNY:      formatRatFixed(a.unitCost, 6),
			AllocatedCostCNY: formatRatFixed(a.costCNY, 2),
			RealizedCNY:      formatRatFixed(a.realizedCNY, 2),
			PnLCNY:           formatRatFixed(a.pnlCNY, 2),
			CashbackHKD:      formatRatFixed(a.cashbackHKD, 2),
			Mode:             a.mode,
			SplitCount:       a.splitCount,
			LegIndex:         a.legIndex,
			CostDiffPct:      formatPctPtr(ratio),
		}
		accum.computedAllocs = append(accum.computedAllocs, ca)
		a.usage.allocs = append(a.usage.allocs, ca)
		a.batch.allocs = append(a.batch.allocs, ca)

		addRatMap(usageCostSums, a.usage.usage.ID, a.costCNY)

		bid := a.batch.batch.ID
		addRatMap(accum.batchUsedHKD, bid, a.allocatedHKD)
		addRatMap(accum.batchCostCNY, bid, a.costCNY)
		addRatMap(accum.batchCashbackHKD, bid, a.cashbackHKD)
		if a.usage.usage.UsageType == OfframpHKDCardSpend {
			addRatMap(accum.batchSpendHKD, bid, a.allocatedHKD)
			addRatMap(accum.batchSpendCNY, bid, a.realizedCNY)
			if a.splitCount > 1 {
				a.batch.spendCrossCount++
			}
		} else if a.usage.usage.UsageType == OfframpHKDFXToCNY {
			addRatMap(accum.batchFXHKD, bid, a.allocatedHKD)
			addRatMap(accum.batchFXCNY, bid, a.realizedCNY)
			if a.splitCount > 1 {
				a.batch.fxCrossCount++
			}
		}
	}

	// Finalize HKD usage metrics (UNIFIED negative = loss ratio).
	for _, w := range hkdWorks {
		if w.checkStatus == "OK" {
			cost := usageCostSums[w.usage.ID]
			if cost == nil {
				cost = new(big.Rat)
			}
			w.allocatedCostCNY = cost
			w.costDiffCNY = ratSub(w.realizedCNY, cost)
			if cost.Sign() > 0 {
				w.costDiffRatio = ratDiv(w.costDiffCNY, cost) // negative = loss
				w.costRateHKDPerCNY = ratDiv(w.netUsedHKD, cost)
			}
			if w.netUsedHKD.Sign() > 0 {
				w.costRateCNYPerHKD = ratDiv(cost, w.netUsedHKD)
			}
		}
	}

	return accum
}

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

			rem := ratSub(bw.poolInAmount, used)
			bw.remainingHKD = rem
			bw.remainingCostCNY = ratMul(rem, bw.poolUnitCost)

			if used.Sign() > 0 {
				totReal := new(big.Rat)
				if bw.spendRealizedCNY != nil {
					totReal = ratAdd(totReal, bw.spendRealizedCNY)
				}
				if bw.fxRealizedCNY != nil {
					totReal = ratAdd(totReal, bw.fxRealizedCNY)
				}
				bw.realizedCNY = totReal
				bw.realizedCostCNY = accum.batchCostCNY[bid]
				if bw.realizedCostCNY == nil {
					bw.realizedCostCNY = new(big.Rat)
				}
			}
			if cb := accum.batchCashbackHKD[bid]; cb != nil {
				bw.cashbackHKD = cb
			} else {
				bw.cashbackHKD = new(big.Rat)
			}
		} else if b.RecordStatus != OfframpStatusVoid {
			bw.cashbackHKD = new(big.Rat)
			if b.RouteType == OfframpRouteDirectCNY && bw.poolCheck == "OK" {
				bw.realizedCNY = bw.directCNYArrival
				bw.realizedCostCNY = bw.batchTotalCostCNY
			}
		}

		// Closure status (AD)
		switch {
		case bw.poolCheck == "" || bw.poolCheck == "在途" || bw.poolCheck == "作废":
			bw.closureStatus = bw.poolCheck
		case bw.poolCheck != "OK":
			bw.closureStatus = "未到账"
		case b.RouteType == OfframpRouteDirectCNY:
			bw.closureStatus = "已闭环"
		case bw.remainingHKD != nil && bw.remainingHKD.Sign() < 0:
			bw.closureStatus = "去向超额"
		case bw.remainingHKD != nil && bw.remainingHKD.Sign() == 0:
			bw.closureStatus = "已闭环"
		case bw.usedHKD != nil && bw.usedHKD.Sign() > 0:
			bw.closureStatus = "部分闭环"
		default:
			bw.closureStatus = "未开始消化"
		}

		if bw.closureStatus == "已闭环" && bw.realizedCNY != nil && bw.startUSDT.Sign() > 0 {
			bw.actualCombRate = ratDiv(bw.realizedCNY, bw.startUSDT)
		}
		if b.RecordStatus != OfframpStatusVoid && bw.realizedCNY != nil && bw.realizedCostCNY != nil {
			bw.costDiffCNY = ratSub(bw.realizedCNY, bw.realizedCostCNY)
			if bw.realizedCostCNY.Sign() > 0 {
				bw.costDiffRatio = ratDiv(bw.costDiffCNY, bw.realizedCostCNY)
			}
		}

		// Batch check status (AI)
		switch {
		case bw.poolCheck == "" || bw.poolCheck == "作废":
			bw.checkStatus = ""
		case bw.poolCheck != "OK" && bw.poolCheck != "在途":
			bw.checkStatus = bw.poolCheck
		case pendingAuditBatches[b.BatchCode]:
			bw.checkStatus = "换汇待核"
		case bw.poolCurrency == "HKD" && bw.pinnedReserved.Cmp(bw.poolInAmount) > 0:
			bw.checkStatus = "原批余额不足"
		case b.RecordStatus == OfframpStatusCompleted && bw.remainingHKD != nil && bw.remainingHKD.Sign() > 0:
			bw.checkStatus = "已完成仍有余额"
		default:
			bw.checkStatus = "OK"
		}

		// Priority score (matches 汇总!R)
		switch {
		case b.RecordStatus == OfframpStatusVoid:
			bw.priorityScore = 1_000_000_000
		case bw.checkStatus != "" && bw.checkStatus != "OK":
			bw.priorityScore = 1000 + idx
		case bw.closureStatus == "部分闭环":
			bw.priorityScore = 2000 + idx
		case bw.closureStatus == "未到账" || bw.closureStatus == "在途":
			bw.priorityScore = 3000 + idx
		case bw.closureStatus == "未开始消化":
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

	// Direct-spend (ether.fi / USDT usages) totals
	totalDirectOutUSDT := new(big.Rat)
	totalDirectRealCNY := new(big.Rat)
	totalDirectCostCNY := new(big.Rat)
	totalDirectCashbackUSDC := new(big.Rat)
	okDirectCount := 0
	for _, w := range usdtWorks {
		if w.checkStatus == "OK" {
			okDirectCount++
			totalDirectOutUSDT = ratAdd(totalDirectOutUSDT, w.netUSDC)
			totalDirectRealCNY = ratAdd(totalDirectRealCNY, w.spendCNY)
			totalDirectCostCNY = ratAdd(totalDirectCostCNY, w.netCostCNY)
			if w.cashbackUSDC != nil {
				totalDirectCashbackUSDC = ratAdd(totalDirectCashbackUSDC, w.cashbackUSDC)
			}
		}
	}

	// Batch totals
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
		if bw.closureStatus == "已闭环" {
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
		} else if bw.closureStatus == "未到账" || bw.closureStatus == "未开始消化" ||
			bw.closureStatus == "部分闭环" || bw.closureStatus == "在途" || bw.closureStatus == "去向超额" {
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

	// FX Loss Allowance
	monthlyAllowance := mustParseRat(settings.MonthlyFXLossAllowanceCNY)
	totalAllowance := roundRatHalfUp(ratMul(monthlyAllowance, big.NewRat(int64(validBuyMonths), 1)), 2)
	lossDrag := ratMin(ratZero, realizedCostDiffCNY)
	remainingAllowance := roundRatHalfUp(ratAdd(totalAllowance, lossDrag), 2)

	realizedBreakdown, totalCashbackHKD, spendCrossUsages, fxCrossUsages := buildRealizedBreakdown(
		allAllocs,
		hkdWorks,
		totalDirectOutUSDT,
		totalDirectRealCNY,
		totalDirectCostCNY,
		okDirectCount,
		directCNYBatchUSDT,
		directCNYBatchReal,
		directCNYBatchCost,
		directCNYBatchCount,
		totalRealizedCNY,
		totalRealizedCostCNY,
	)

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
		totalCashbackHKD:        totalCashbackHKD,
		spendCrossUsages:        spendCrossUsages,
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
	okDirectCount int,
	directCNYBatchUSDT *big.Rat,
	directCNYBatchReal *big.Rat,
	directCNYBatchCost *big.Rat,
	directCNYBatchCount int,
	totalRealizedCNY *big.Rat,
	totalRealizedCostCNY *big.Rat,
) ([]OfframpRealizedRow, *big.Rat, int, int) {
	hkdSpendQty := new(big.Rat)
	hkdSpendReal := new(big.Rat)
	hkdSpendCost := new(big.Rat)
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
		if w.checkStatus == "OK" {
			if w.usage.UsageType == OfframpHKDCardSpend {
				hkdSpendCount++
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

	makeRealizedRow := func(key, label, cur string, qty *big.Rat, qtyMaxScale int, real, cost *big.Rat, count int) OfframpRealizedRow {
		diff := ratSub(real, cost)
		var ratio *big.Rat
		if cost.Sign() > 0 {
			ratio = ratDiv(diff, cost)
		}
		var qtyPtr *string
		if qty != nil {
			s := formatRatTrimmed(qty, 2, qtyMaxScale)
			qtyPtr = &s
		}
		return OfframpRealizedRow{
			Key:             key,
			Label:           label,
			Currency:        cur,
			NetQuantity:     qtyPtr,
			RealizedCNY:     formatRatFixed(real, 2),
			RealizedCostCNY: formatRatFixed(cost, 2),
			CostDiffCNY:     formatRatFixed(diff, 2),
			CostDiffPct:     formatPctPtr(ratio),
			Count:           count,
		}
	}

	rows := []OfframpRealizedRow{
		makeRealizedRow("hkd_spend", "HKD 消费", "HKD", hkdSpendQty, 2, hkdSpendReal, hkdSpendCost, hkdSpendCount),
		makeRealizedRow("hkd_fx", "HKD 换汇", "HKD", hkdFXQty, 2, hkdFXReal, hkdFXCost, hkdFXCount),
		makeRealizedRow("etherfi_spend", "ether.fi 消费", "USDT/USDC", totalDirectOutUSDT, 3, totalDirectRealCNY, totalDirectCostCNY, okDirectCount),
		makeRealizedRow("direct_cny", "直出 CNY", "USDT", directCNYBatchUSDT, 3, directCNYBatchReal, directCNYBatchCost, directCNYBatchCount),
		makeRealizedRow("total", "合计", "", nil, 2, totalRealizedCNY, totalRealizedCostCNY, hkdSpendCount+hkdFXCount+okDirectCount+directCNYBatchCount),
	}

	return rows, totalCashbackHKD, spendCrossUsages, fxCrossUsages
}

// buildRouteStats aggregates non-void batches by routeSource and USDT direct-spend
// usages by channelCode separately, then merges by key so no batch is dropped and
// custom direct-spend cards stay separate.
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
			rs = "其他"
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
		if bw.closureStatus == "已闭环" {
			a.closedCount++
			a.closedUSDT = ratAdd(a.closedUSDT, bw.startUSDT)
			if bw.realizedCNY != nil {
				a.closedRealCNY = ratAdd(a.closedRealCNY, bw.realizedCNY)
			}
		} else if bw.closureStatus != "" && bw.closureStatus != "作废" {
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
			ch = "其他"
		}
		a := getRouteAgg(directChannelAgg, ch)
		if w.checkStatus == "OK" {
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

	routeOrder := []string{"EUR路", "GBP路", "ether.fi", "其他"}
	routeSeen := map[string]bool{"EUR路": true, "GBP路": true, "ether.fi": true, "其他": true}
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

// verifyCostConservation enforces the accounting conservation invariant:
// totalInvestedCNY - (holdingCost + hkdPoolRemCost + inTransitCost + totalRealizedCost) == 0
// and aggregates actionable alerts across all offramp tables.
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
			Source:  "conservation",
			Code:    "COST-CHECK",
			Message: fmt.Sprintf("成本核对差额不为 0（当前 %s CNY）", formatRatTrimmed(conservationDiff, 2, 6)),
		})
	}
	for _, pw := range periodWorks {
		if pw.checkStatus != "" && pw.checkStatus != "OK" {
			alerts = append(alerts, OfframpAlert{
				Source:  "cost_period",
				Code:    pw.period.PeriodCode,
				Message: pw.checkStatus,
			})
		}
	}
	for _, bw := range batchWorks {
		if bw.checkStatus != "" && bw.checkStatus != "OK" && bw.checkStatus != "换汇待核" {
			alerts = append(alerts, OfframpAlert{
				Source:  "batch",
				Code:    bw.batch.BatchCode,
				Message: bw.checkStatus,
			})
		}
	}
	for _, w := range hkdWorks {
		if w.checkStatus != "OK" && w.checkStatus != "" && w.checkStatus != "计划未执行" && w.checkStatus != "不计入" {
			alerts = append(alerts, OfframpAlert{
				Source:  "hkd_usage",
				Code:    w.usageCode,
				Message: w.checkStatus,
				Detail:  w.usage.AuditNote,
			})
		}
	}
	for _, w := range usdtWorks {
		if w.checkStatus != "OK" && w.checkStatus != "" {
			alerts = append(alerts, OfframpAlert{
				Source:  "usdt_usage",
				Code:    fmt.Sprintf("US-%04d", w.usage.SeqNo),
				Message: w.checkStatus,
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
		TotalCashbackHKD:      formatRatFixed(pnl.totalCashbackHKD, 2),
		TotalCashbackUSDC:     formatRatFixed(pnl.totalDirectCashbackUSDC, 2),
		RealizedCNY:           formatRatFixed(pnl.totalRealizedCNY, 2),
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
			OfframpCostPeriod: pw.period,
			MonthBuyAvg:       formatRatFixedPtr(pw.monthBuyAvg, 6),
			CumInvestedCNY:    formatRatFixed(pw.cumInvestedCNY, 2),
			CumPurchasedUSDT:  formatRatTrimmed(pw.cumPurchasedUSDT, 2, 4),
			CumBuyAvg:         formatRatFixedPtr(pw.cumBuyAvg, 6),
			BatchOutUSDT:      formatRatTrimmed(pw.batchOutUSDT, 2, 4),
			BatchOutCount:     pw.batchOutCount,
			BatchOutCostCNY:   formatRatFixedPtr(pw.batchOutCostCNY, 2),
			PeriodAutoAvg:     formatRatFixedPtr(pw.periodAutoAvg, 6),
			DirectOutUSDT:     formatRatTrimmed(pw.directOutUSDT, 2, 3),
			DirectOutCostCNY:  formatRatFixed(pw.directOutCostCNY, 2),
			EndingUSDT:        formatRatTrimmedPtr(pw.endingUSDT, 2, 4),
			EndingCostCNY:     formatRatFixedPtr(pw.endingCostCNY, 2),
			EndingAvgCost:     formatRatFixedPtr(pw.endingAvgCost, 6),
			IsValidBuyMonth:   pw.isValidBuyMonth,
			DirectCheckStatus: pw.directCheck,
			CheckStatus:       pw.checkStatus,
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
			case bw.batch.RouteType == OfframpRouteDirectCNY && bw.poolCheck == "OK":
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
			ClosureStatus:         bw.closureStatus,
			HKDStageRate:          formatRatFixedPtr(bw.hkdStageRate, 6),
			ActualCombinedRate:    formatRatFixedPtr(bw.actualCombRate, 6),
			CostDiffCNY:           formatRatFixedPtr(bw.costDiffCNY, 2),
			CostDiffPct:           formatPctPtr(bw.costDiffRatio),
			PoolCheckStatus:       bw.poolCheck,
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
		needsAttn := w.checkStatus != "OK" && w.checkStatus != "" && w.checkStatus != "计划未执行" && w.checkStatus != "不计入"
		if w.usage.PinnedSplits == nil {
			w.usage.PinnedSplits = []OfframpHKDPinnedSplit{}
		}
		out[i] = ComputedHKDUsage{
			OfframpHKDUsage:        w.usage,
			UsageCode:              w.usageCode,
			SettlementDate:         w.settlementDate,
			MonthKey:               w.monthKey,
			AppliedCashbackRate:    formatRatFixedPtr(w.cashbackRate, 4),
			IsCashbackRateLocked:   w.rateLocked,
			CashbackHKD:            formatRatFixedPtr(w.cashbackHKD, 2),
			NetUsedHKD:             formatRatFixedPtr(w.netUsedHKD, 2),
			RealizedCNY:            formatRatFixedPtr(w.realizedCNY, 2),
			AllocatedCostCNY:       formatRatFixedPtr(w.allocatedCostCNY, 2),
			CostDiffCNY:            formatRatFixedPtr(w.costDiffCNY, 2),
			CostDiffPct:            formatPctPtr(w.costDiffRatio),
			EffectiveRateHKDPerCNY: formatRatFixedPtr(w.effRateHKDPerCNY, 6),
			EffectiveRateCNYPerHKD: formatRatFixedPtr(w.effRateCNYPerHKD, 6),
			CostRateHKDPerCNY:      formatRatFixedPtr(w.costRateHKDPerCNY, 6),
			CostRateCNYPerHKD:      formatRatFixedPtr(w.costRateCNYPerHKD, 6),
			SplitCount:             len(w.allocs),
			CheckStatus:            w.checkStatus,
			NeedsAttention:         needsAttn,
			Allocations:            w.allocs,
		}
	}
	return out
}

func materializeUSDTUsages(usdtWorks []*usdtWork) []ComputedUSDTUsage {
	out := make([]ComputedUSDTUsage, len(usdtWorks))
	for i, w := range usdtWorks {
		out[i] = ComputedUSDTUsage{
			OfframpUSDTUsage:     w.usage,
			UsageCode:            fmt.Sprintf("US-%04d", w.usage.SeqNo),
			PricingPeriodCode:    w.pricingCode,
			ConsumeDate:          w.consumeDate,
			MonthKey:             w.monthKey,
			AppliedCashbackRate:  formatRatFixedPtr(w.rate, 4),
			IsCashbackRateLocked: w.rateLocked,
			CashbackUSDC:         formatRatFixedPtr(w.cashbackUSDC, 2),
			NetUSDC:              formatRatTrimmedPtr(w.netUSDC, 2, 3),
			EffectiveRateCNY:     formatRatFixedPtr(w.effectiveRate, 6),
			PrevMonthUnitCost:    formatRatFixedPtr(w.prevUnitCost, 6),
			NetCostCNY:           formatRatFixedPtr(w.netCostCNY, 2),
			CostDiffCNY:          formatRatFixedPtr(w.costDiffCNY, 2),
			CostDiffPct:          formatPctPtr(w.costDiffRatio),
			CheckStatus:          w.checkStatus,
			NeedsAttention:       w.checkStatus != "OK" && w.checkStatus != "",
		}
	}
	return out
}

// computeCashbackReconciliations calculates reconciliation deltas against the
// earliest snapshot baseline (matches USDT去向!Q2:X).
func computeCashbackReconciliations(recons []OfframpCashbackReconciliation) []ComputedReconciliation {
	out := make([]ComputedReconciliation, len(recons))
	var baselineDiff *big.Rat
	for i, rec := range recons {
		appTotal := mustParseRat(rec.AppTotalCashbackUSD)
		redeemed := mustParseRat(rec.RedeemedUSDC)
		unredeemed := mustParseRat(rec.UnredeemedUSD)
		diff := roundRatHalfUp(ratSub(ratSub(appTotal, redeemed), unredeemed), 2)
		if i == 0 {
			baselineDiff = diff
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
