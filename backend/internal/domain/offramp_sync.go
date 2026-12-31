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

	if len(expectedSet) == 0 {
		detectedSet := make(map[string]bool)
		var detected []string
		for _, r := range rawItems {
			if r.Item.ForeignAmount != nil && r.Item.ForeignCurrency != nil {
				if fr, ok := new(big.Rat).SetString(*r.Item.ForeignAmount); ok && fr.Sign() > 0 {
					cur := strings.ToUpper(strings.TrimSpace(*r.Item.ForeignCurrency))
					if cur != "" && !detectedSet[cur] {
						detectedSet[cur] = true
						detected = append(detected, cur)
					}
				}
			}
		}
		sort.Strings(detected)
		if _, err := ValidateEquivalentCurrencies(detected); err != nil {
			return OfframpLedgerSyncPreview{}, fmt.Errorf(
				"%w: 该账户在所选区间存在多种非等值外币（%s），请指定目标币种 (currency) 或选择对应渠道后再同步",
				ErrBadRequest, strings.Join(detected, ", "),
			)
		}
		validatedExpected = detected
		for _, cu := range detected {
			expectedSet[cu] = true
		}
	}

	preview := OfframpLedgerSyncPreview{
		ChannelCode:        in.ChannelCode,
		AccountID:          in.AccountID,
		AccountName:        in.AccountName,
		StartDate:          in.StartDate,
		EndDate:            in.EndDate,
		IncludeTrips:       in.IncludeTrips,
		ExpectedCurrencies: validatedExpected,
		Items:              []OfframpLedgerSyncItem{},
		UnmatchedItems:     []OfframpLedgerSyncItem{},
		Segments:           []OfframpLedgerSyncSegment{},
	}

	type matchedEntry struct {
		localDate  string
		item       OfframpLedgerSyncItem
		netRat     *big.Rat
		feeRat     *big.Rat
		foreignRat *big.Rat
	}
	var matchedEntries []matchedEntry

	matchedCNY := new(big.Rat)
	matchedFeeCNY := new(big.Rat)
	matchedForeign := new(big.Rat)
	unmatchedCNY := new(big.Rat)

	for _, r := range rawItems {
		it := r.Item
		cnyRat, _ := new(big.Rat).SetString(it.AmountCNY)
		if cnyRat == nil {
			cnyRat = new(big.Rat)
		}
		feeRat, _ := new(big.Rat).SetString(it.FeeCNY)
		if feeRat == nil || feeRat.Sign() < 0 {
			feeRat = new(big.Rat)
		}
		netRat := ratSub(cnyRat, feeRat)
		if netRat.Sign() < 0 {
			netRat = new(big.Rat)
		}
		it.FeeCNY = FormatRatFixed(feeRat, 2)
		it.NetCNY = FormatRatFixed(netRat, 2)

		matched := false
		var foreignRat *big.Rat
		if it.ForeignAmount != nil && it.ForeignCurrency != nil {
			cur := strings.ToUpper(strings.TrimSpace(*it.ForeignCurrency))
			if expectedSet[cur] {
				if fr, ok := new(big.Rat).SetString(*it.ForeignAmount); ok && fr.Sign() > 0 {
					foreignRat = fr
					matched = true
				}
			}
		}

		if matched {
			preview.Items = append(preview.Items, it)
			preview.MatchedCount++
			if it.Source == "transaction" {
				preview.MainLedgerCount++
			} else {
				preview.TripExpenseCount++
			}
			matchedCNY = ratAdd(matchedCNY, netRat)
			matchedFeeCNY = ratAdd(matchedFeeCNY, feeRat)
			matchedForeign = ratAdd(matchedForeign, foreignRat)
			matchedEntries = append(matchedEntries, matchedEntry{
				localDate:  r.LocalDate,
				item:       it,
				netRat:     netRat,
				feeRat:     feeRat,
				foreignRat: foreignRat,
			})
		} else {
			preview.UnmatchedItems = append(preview.UnmatchedItems, it)
			preview.UnmatchedCount++
			unmatchedCNY = ratAdd(unmatchedCNY, netRat)
		}
	}

	scale := in.ForeignMaxScale
	if scale <= 0 {
		scale = 2
	}
	preview.MatchedCNYTotal = FormatRatFixed(matchedCNY, 2)
	preview.MatchedFeeCNYTotal = FormatRatFixed(matchedFeeCNY, 2)
	preview.MatchedForeignTotal = formatRatTrimmed(matchedForeign, 2, scale)
	preview.UnmatchedCNYTotal = FormatRatFixed(unmatchedCNY, 2)

	subRanges := SplitLedgerSyncRanges(in.StartDate, in.EndDate, in.CashbackRules)
	totalRangeCount := len(subRanges)
	distinctMonths := make(map[string]bool)
	distinctRateKeys := make(map[string]bool)
	for _, sr := range subRanges {
		segCNY := new(big.Rat)
		segFeeCNY := new(big.Rat)
		segForeign := new(big.Rat)
		segMain := 0
		segTrip := 0
		segItems := make([]OfframpLedgerSyncItem, 0)
		for _, me := range matchedEntries {
			if me.localDate >= sr.Start && me.localDate <= sr.End {
				segItems = append(segItems, me.item)
				segCNY = ratAdd(segCNY, me.netRat)
				segFeeCNY = ratAdd(segFeeCNY, me.feeRat)
				segForeign = ratAdd(segForeign, me.foreignRat)
				if me.item.Source == "transaction" {
					segMain++
				} else {
					segTrip++
				}
			}
		}
		if len(segItems) == 0 {
			continue
		}
		monthKey := sr.Start[:7]
		distinctMonths[monthKey] = true

		var (
			cbRate  *string
			effDate string
		)
		if matchedRule := FindEffectiveCashbackRule(in.CashbackRules, sr.End); matchedRule != nil {
			rVal := matchedRule.Rate
			cbRate = &rVal
			effDate = matchedRule.EffectiveDate
			distinctRateKeys[effDate+"|"+rVal] = true
		} else if len(in.CashbackRules) == 0 {
			zeroRate := "0.000000"
			cbRate = &zeroRate
		}

		periodInput := sr.End
		if in.IsWholeMonthQuery && totalRangeCount == 1 {
			periodInput = monthKey
		}

		preview.Segments = append(preview.Segments, OfframpLedgerSyncSegment{
			PeriodInput:         periodInput,
			StartDate:           sr.Start,
			EndDate:             sr.End,
			MonthKey:            monthKey,
			CashbackRate:        cbRate,
			RateEffectiveDate:   effDate,
			MatchedCount:        len(segItems),
			MainLedgerCount:     segMain,
			TripExpenseCount:    segTrip,
			MatchedCNYTotal:     FormatRatFixed(segCNY, 2),
			MatchedFeeCNYTotal:  FormatRatFixed(segFeeCNY, 2),
			MatchedForeignTotal: formatRatTrimmed(segForeign, 2, scale),
			Items:               segItems,
		})
	}

	preview.HasMultipleSegments = len(preview.Segments) > 1
	preview.CrossesMonth = len(distinctMonths) > 1 || in.StartDate[:7] != in.EndDate[:7]
	if len(distinctRateKeys) > 1 {
		preview.CrossesRateChange = true
	} else {
		for _, r := range in.CashbackRules {
			if r.EffectiveDate > in.StartDate && r.EffectiveDate <= in.EndDate {
				preview.CrossesRateChange = true
				break
			}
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
