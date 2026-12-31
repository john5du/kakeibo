package domain

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// OfframpLedgerSyncRawRow holds one raw expense row read from transactions or
// trip_expenses for offramp ledger sync aggregation.
type OfframpLedgerSyncRawRow struct {
	OccurredAt time.Time
	LocalDate  string
	Item       OfframpLedgerSyncItem
}

// OfframpLedgerSyncBuildInput provides the normalized parameters and raw rows
// required to build an OfframpLedgerSyncPreview in the domain layer.
type OfframpLedgerSyncBuildInput struct {
	ChannelCode        string
	AccountID          int64
	AccountName        string
	StartDate          string
	EndDate            string
	IncludeTrips       bool
	IsWholeMonthQuery  bool
	ExpectedCurrencies []string
	CashbackRules      []OfframpCashbackRule
	ForeignMaxScale    int
	RawRows            []OfframpLedgerSyncRawRow
}

type syncTotals struct {
	items             []OfframpLedgerSyncItem
	main              int
	net, fee, foreign big.Rat
}

func (t *syncTotals) add(item OfframpLedgerSyncItem, net, fee, foreign *big.Rat) {
	t.items = append(t.items, item)
	if item.Source == "transaction" {
		t.main++
	}
	t.net.Add(&t.net, net)
	t.fee.Add(&t.fee, fee)
	t.foreign.Add(&t.foreign, foreign)
}

func (t *syncTotals) matches(scale int) OfframpLedgerSyncMatches {
	return OfframpLedgerSyncMatches{
		Items:               t.items,
		MatchedCount:        len(t.items),
		MainLedgerCount:     t.main,
		TripExpenseCount:    len(t.items) - t.main,
		MatchedCNYTotal:     FormatRatFixed(&t.net, 2),
		MatchedFeeCNYTotal:  FormatRatFixed(&t.fee, 2),
		MatchedForeignTotal: formatRatTrimmed(&t.foreign, 2, scale),
	}
}

// BuildOfframpLedgerSyncPreview filters, aggregates, and partitions raw ledger
// expense rows across calendar months and cashback rule effective dates.
func BuildOfframpLedgerSyncPreview(in OfframpLedgerSyncBuildInput) (OfframpLedgerSyncPreview, error) {
	validatedExpected, err := ValidateEquivalentCurrencies(in.ExpectedCurrencies)
	if err != nil {
		return OfframpLedgerSyncPreview{}, err
	}
	expectedSet := make(map[string]bool, len(validatedExpected))
	for _, cu := range validatedExpected {
		expectedSet[cu] = true
	}

	rawItems := append([]OfframpLedgerSyncRawRow(nil), in.RawRows...)
	sort.Slice(rawItems, func(i, j int) bool {
		if !rawItems[i].OccurredAt.Equal(rawItems[j].OccurredAt) {
			return rawItems[i].OccurredAt.Before(rawItems[j].OccurredAt)
		}
		if rawItems[i].Item.Source != rawItems[j].Item.Source {
			return rawItems[i].Item.Source < rawItems[j].Item.Source
		}
		return rawItems[i].Item.ID < rawItems[j].Item.ID
	})

	detectCurrencies := len(expectedSet) == 0
	var detected []string
	preview := OfframpLedgerSyncPreview{
		ChannelCode:        in.ChannelCode,
		AccountID:          in.AccountID,
		AccountName:        in.AccountName,
		StartDate:          in.StartDate,
		EndDate:            in.EndDate,
		IncludeTrips:       in.IncludeTrips,
		ExpectedCurrencies: validatedExpected,
		UnmatchedItems:     []OfframpLedgerSyncItem{},
		Segments:           []OfframpLedgerSyncSegment{},
	}

	ranges := SplitLedgerSyncRanges(in.StartDate, in.EndDate, in.CashbackRules)
	segments := make([]*syncTotals, len(ranges))
	total := syncTotals{items: []OfframpLedgerSyncItem{}}
	var unmatchedCNY big.Rat
	for _, row := range rawItems {
		item := row.Item
		fee := mustParseRat(item.FeeCNY)
		if fee.Sign() < 0 {
			fee = ratZero
		}
		net := ratSub(mustParseRat(item.AmountCNY), fee)
		if net.Sign() < 0 {
			net = ratZero
		}
		item.FeeCNY = FormatRatFixed(fee, 2)
		item.NetCNY = FormatRatFixed(net, 2)

		currency := ""
		if item.ForeignCurrency != nil {
			currency = strings.ToUpper(strings.TrimSpace(*item.ForeignCurrency))
		}
		foreign, ok := parseRatPtr(item.ForeignAmount)
		if !ok || foreign.Sign() <= 0 || currency == "" || (!detectCurrencies && !expectedSet[currency]) {
			preview.UnmatchedItems = append(preview.UnmatchedItems, item)
			unmatchedCNY.Add(&unmatchedCNY, net)
			continue
		}

		if detectCurrencies && !expectedSet[currency] {
			expectedSet[currency] = true
			detected = append(detected, currency)
		}

		total.add(item, net, fee, foreign)
		// The ranges are sorted and disjoint. Locate the row's one segment
		// without rescanning all payments for every month or rate change.
		i := sort.Search(len(ranges), func(i int) bool { return ranges[i].End >= row.LocalDate })
		if i < len(ranges) && row.LocalDate >= ranges[i].Start {
			if segments[i] == nil {
				segments[i] = &syncTotals{}
			}
			segments[i].add(item, net, fee, foreign)
		}
	}

	if detectCurrencies {
		sort.Strings(detected)
		if _, err := ValidateEquivalentCurrencies(detected); err != nil {
			return OfframpLedgerSyncPreview{}, fmt.Errorf(
				"%w: 该账户在所选区间存在多种非等值外币（%s），请指定目标币种 (currency) 或选择对应渠道后再同步",
				ErrBadRequest, strings.Join(detected, ", "),
			)
		}
		preview.ExpectedCurrencies = detected
	}

	scale := in.ForeignMaxScale
	if scale <= 0 {
		scale = 2
	}
	preview.OfframpLedgerSyncMatches = total.matches(scale)
	preview.UnmatchedCount = len(preview.UnmatchedItems)
	preview.UnmatchedCNYTotal = FormatRatFixed(&unmatchedCNY, 2)

	for i, segment := range segments {
		if segment == nil {
			continue
		}
		sr := ranges[i]
		monthKey := sr.Start[:7]
		var (
			cbRate  *string
			effDate string
		)
		if matchedRule := FindEffectiveCashbackRule(in.CashbackRules, sr.End); matchedRule != nil {
			rVal := matchedRule.Rate
			cbRate = &rVal
			effDate = matchedRule.EffectiveDate
		} else if len(in.CashbackRules) == 0 {
			zeroRate := "0.000000"
			cbRate = &zeroRate
		}

		periodInput := sr.End
		if in.IsWholeMonthQuery && len(ranges) == 1 {
			periodInput = monthKey
		}

		preview.Segments = append(preview.Segments, OfframpLedgerSyncSegment{
			PeriodInput:              periodInput,
			StartDate:                sr.Start,
			EndDate:                  sr.End,
			MonthKey:                 monthKey,
			CashbackRate:             cbRate,
			RateEffectiveDate:        effDate,
			OfframpLedgerSyncMatches: segment.matches(scale),
		})
	}

	preview.HasMultipleSegments = len(preview.Segments) > 1
	preview.CrossesMonth = in.StartDate[:7] != in.EndDate[:7]
	for _, rule := range in.CashbackRules {
		if rule.EffectiveDate > in.StartDate && rule.EffectiveDate <= in.EndDate {
			preview.CrossesRateChange = true
			break
		}
	}

	return preview, nil
}

// LedgerSyncDateRange represents an inclusive YYYY-MM-DD sub-range produced
// by splitting on month boundaries and cashback rate effective dates.
type LedgerSyncDateRange struct {
	Start string
	End   string
}

// SplitLedgerSyncRanges partitions [startDate, endDate] by calendar month
// boundaries and cashback rule effective dates strictly within (startDate, endDate].
func SplitLedgerSyncRanges(startDate, endDate string, rules []OfframpCashbackRule) []LedgerSyncDateRange {
	st, err1 := time.Parse("2006-01-02", startDate)
	et, err2 := time.Parse("2006-01-02", endDate)
	if err1 != nil || err2 != nil || et.Before(st) {
		return []LedgerSyncDateRange{{Start: startDate, End: endDate}}
	}

	cutSet := make(map[string]bool)
	curMonth := time.Date(st.Year(), st.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	for !curMonth.After(et) {
		cutSet[curMonth.Format("2006-01-02")] = true
		curMonth = curMonth.AddDate(0, 1, 0)
	}
	for _, r := range rules {
		if r.EffectiveDate > startDate && r.EffectiveDate <= endDate {
			cutSet[r.EffectiveDate] = true
		}
	}

	cuts := make([]string, 0, len(cutSet))
	for d := range cutSet {
		cuts = append(cuts, d)
	}
	sort.Strings(cuts)

	ranges := make([]LedgerSyncDateRange, 0, len(cuts)+1)
	curStart := startDate
	for _, cut := range cuts {
		cutTime, err := time.Parse("2006-01-02", cut)
		if err != nil {
			continue
		}
		prevEnd := cutTime.AddDate(0, 0, -1).Format("2006-01-02")
		if curStart <= prevEnd {
			ranges = append(ranges, LedgerSyncDateRange{Start: curStart, End: prevEnd})
		}
		curStart = cut
	}
	if curStart <= endDate {
		ranges = append(ranges, LedgerSyncDateRange{Start: curStart, End: endDate})
	}
	return ranges
}

// FindEffectiveCashbackRule returns the latest cashback rule active on dateStr.
func FindEffectiveCashbackRule(rules []OfframpCashbackRule, dateStr string) *OfframpCashbackRule {
	var matched *OfframpCashbackRule
	for i := range rules {
		if rules[i].EffectiveDate <= dateStr {
			if matched == nil || rules[i].EffectiveDate >= matched.EffectiveDate {
				matched = &rules[i]
			}
		}
	}
	return matched
}
