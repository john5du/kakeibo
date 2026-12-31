package domain

import (
	"fmt"
	"math/big"
	"time"
)

// =========================================================================
// STAGE 1a: USDT Direct-Spend Validation & Demand Aggregation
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
		w := &usdtWork{usage: u, feeCNY: new(big.Rat)}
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
		if r, ok := parseRatOpt(u.FeeCNY); ok && r.Sign() > 0 {
			w.feeCNY = r
		}
		if w.spendCNY != nil && w.feeCNY.Sign() > 0 {
			w.grossSpendCNY = ratAdd(w.spendCNY, w.feeCNY)
		}
		if r, ok := parseRatOpt(u.GrossUSDC); ok {
			w.grossUSDC = r
		}

		chRules := rulesByChannel[u.ChannelCode]
		hasDefaultZero := len(chRules) == 0
		if okDate {
			for idx, rule := range chRules {
				if rule.EffectiveDate <= dateStr {
					w.tierIdx = idx + 1
				}
			}
			if w.tierIdx > 0 || hasDefaultZero {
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
		} else if hasDefaultZero {
			w.rate = new(big.Rat)
		}

		if w.grossUSDC != nil && w.rate != nil {
			w.cashbackUSDC = truncRat(ratMul(w.grossUSDC, w.rate), 2)
			w.netUSDC = roundRatHalfUp(ratSub(w.grossUSDC, w.cashbackUSDC), 3)
			if w.spendCNY != nil && w.netUSDC.Sign() > 0 {
				w.effectiveRate = ratDiv(w.spendCNY, w.netUSDC)
			}
			if w.grossSpendCNY != nil && w.netUSDC.Sign() > 0 {
				w.exFeeEffectiveRate = ratDiv(w.grossSpendCNY, w.netUSDC)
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
			w.inputCheckCode, w.inputCheck = OfframpCheckError, "请填月份或日期"
		case !chOK || ch.UsageScope != OfframpScopeUSDT:
			w.inputCheckCode, w.inputCheck = OfframpCheckError, "请核对渠道"
		case w.spendCNY == nil || w.spendCNY.Sign() <= 0 || w.grossUSDC == nil || w.grossUSDC.Sign() <= 0:
			w.inputCheckCode, w.inputCheck = OfframpCheckError, "请填消费和扣除金额"
		case !HasMaxDecimals(w.grossUSDC, 3):
			w.inputCheckCode, w.inputCheck = OfframpCheckError, "毛扣最多三位小数"
		case w.rate == nil || w.rate.Sign() < 0 || w.rate.Cmp(ratOne) >= 0:
			w.inputCheckCode, w.inputCheck = OfframpCheckError, "请核对返现率"
		case midMonthChanges > 0 && w.isMonthOnly && !w.rateLocked:
			w.inputCheckCode, w.inputCheck = OfframpCheckError, "月中变更，请按日期分段"
		case (w.tierIdx > 0 || len(rulesByChannel[u.ChannelCode]) == 0) && segmentCounts[segKey] > 1:
			w.inputCheckCode, w.inputCheck = OfframpCheckError, "同月同档请合并"
		case !periodExists[w.consumeCostCode]:
			w.inputCheckCode, w.inputCheck = OfframpCheckError, "请补消费月成本期次"
		default:
			w.inputCheckCode, w.inputCheck = OfframpCheckOK, "OK"
		}

		if w.inputCheckCode == OfframpCheckOK && w.netUSDC != nil {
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

func finalizeUSDTUsages(usdtWorks []*usdtWork, periodByCode map[string]*periodWork) {
	for _, w := range usdtWorks {
		if w.inputCheckCode != OfframpCheckOK {
			w.checkCode, w.checkStatus = w.inputCheckCode, w.inputCheck
			continue
		}
		cp := periodByCode[w.consumeCostCode]
		prevCP := periodByCode[w.pricingCode]
		if cp == nil {
			w.checkCode, w.checkStatus = OfframpCheckError, "请补消费月成本期次"
			continue
		}
		if cp.directCheckCode != OfframpCheckOK {
			w.checkCode, w.checkStatus = cp.directCheckCode, cp.directCheck
			continue
		}
		if prevCP == nil || prevCP.endingAvgCost == nil || prevCP.endingAvgCost.Sign() <= 0 {
			w.checkCode, w.checkStatus = OfframpCheckError, "请核对原池均价"
			continue
		}
		w.checkCode, w.checkStatus = OfframpCheckOK, "OK"
		w.prevUnitCost = prevCP.endingAvgCost
		w.netCostCNY = ratMul(w.netUSDC, w.prevUnitCost)
		w.costDiffCNY = ratSub(w.spendCNY, w.netCostCNY)
		if w.netCostCNY.Sign() > 0 {
			w.costDiffRatio = ratDiv(w.costDiffCNY, w.netCostCNY)
		}
		if w.grossSpendCNY != nil {
			w.exFeeCostDiffCNY = ratSub(w.grossSpendCNY, w.netCostCNY)
			if w.netCostCNY.Sign() > 0 {
				w.exFeeCostDiffRatio = ratDiv(w.exFeeCostDiffCNY, w.netCostCNY)
			}
		}
	}
}
