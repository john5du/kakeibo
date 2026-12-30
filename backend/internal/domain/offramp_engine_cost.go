package domain

import "math/big"

// =========================================================================
// STAGE 1b: Moving-Weighted-Average Cost Period Carry-Over
// =========================================================================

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

		availUSDT := ratSub(ratSub(cumPurchased, cumBatchOutUSDT), cumDirectOutUSDT)
		availCost := ratSub(ratSub(cumInvested, cumBatchOutCost), cumDirectOutCost)

		if allPriorOK && availUSDT.Sign() > 0 && availCost.Sign() >= 0 {
			pw.periodAutoAvg = ratDiv(availCost, availUSDT)
		}

		batchOutCost, batchCode, batchMsg := computePeriodBatchOutCost(pw, availUSDT, availCost, allPriorOK)
		pw.batchOutCostCNY = batchOutCost

		if pw.batchOutCostCNY == nil {
			allPriorOK = false
			pw.directCheckCode, pw.directCheck = OfframpCheckError, "请核对成本池"
			pw.checkCode, pw.checkStatus = batchCode, batchMsg
		} else {
			cumBatchOutUSDT = ratAdd(cumBatchOutUSDT, pw.batchOutUSDT)
			cumBatchOutCost = ratAdd(cumBatchOutCost, pw.batchOutCostCNY)

			availAfterBatchUSDT := roundRatHalfUp(ratSub(availUSDT, pw.batchOutUSDT), 8)
			availAfterBatchCost := ratSub(availCost, pw.batchOutCostCNY)

			var prevPW *periodWork
			if i > 0 {
				prevPW = periodWorks[i-1]
			}
			directOutUSDT, directOutCost, directCode, directMsg := computePeriodDirectOut(pw, prevPW, availAfterBatchUSDT, availAfterBatchCost)
			pw.directCheckCode, pw.directCheck = directCode, directMsg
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

			if pw.directCheckCode != OfframpCheckOK {
				pw.checkCode, pw.checkStatus = pw.directCheckCode, pw.directCheck
			} else {
				pw.checkCode, pw.checkStatus = OfframpCheckOK, "OK"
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
) (*big.Rat, OfframpCheckStatusCode, string) {
	switch {
	case pw.investedCNY.Sign() < 0:
		return nil, OfframpCheckError, "投入CNY需为非负数"
	case pw.purchasedUSDT.Sign() < 0:
		return nil, OfframpCheckError, "入池USDT需为非负数"
	case pw.manualOutCost != nil && pw.manualOutCost.Sign() <= 0:
		return nil, OfframpCheckError, "手动成本需为正数或留空"
	case !allPriorOK:
		return nil, OfframpCheckError, "前期成本未结转，请先处理前期"
	case ratAdd(availUSDT, ratQtyEps).Cmp(pw.batchOutUSDT) < 0:
		return nil, OfframpCheckError, "转出数量超过原池可用USDT"
	case pw.batchOutUSDT.Sign() == 0:
		if availUSDT.Sign() == 0 && ratAbs(availCost).Cmp(ratCostEps) >= 0 {
			return nil, OfframpCheckError, "无库存仍有成本，请核实投入或转出"
		}
		return new(big.Rat), OfframpCheckOK, "OK"
	default:
		unitCost := pw.periodAutoAvg
		if pw.manualOutCost != nil {
			unitCost = pw.manualOutCost
		}
		if unitCost == nil || unitCost.Sign() < 0 {
			return nil, OfframpCheckError, "本期成本数据不完整"
		}
		tentative := ratMul(pw.batchOutUSDT, unitCost)
		remQty := ratSub(availUSDT, pw.batchOutUSDT)
		remCost := ratSub(availCost, tentative)
		if tentative.Cmp(ratAdd(availCost, ratCostEps)) > 0 {
			return nil, OfframpCheckError, "手动转出成本超过可用总成本"
		}
		if ratAbs(remQty).Cmp(ratQtyEps) < 0 && ratAbs(remCost).Cmp(ratCostEps) >= 0 {
			return nil, OfframpCheckError, "库存清空需结清成本，请清空手动值采用自动成本"
		}
		return tentative, OfframpCheckOK, "OK"
	}
}

func computePeriodDirectOut(
	pw *periodWork,
	prevPW *periodWork,
	availAfterBatchUSDT *big.Rat,
	availAfterBatchCost *big.Rat,
) (*big.Rat, *big.Rat, OfframpCheckStatusCode, string) {
	if pw.directReqUSDT.Sign() == 0 {
		return new(big.Rat), new(big.Rat), OfframpCheckOK, "OK"
	}
	expectedPrev := prevCostPeriodCode(pw.period.PeriodCode)
	switch {
	case prevPW == nil || prevPW.period.PeriodCode != expectedPrev:
		return new(big.Rat), new(big.Rat), OfframpCheckError, "请补上月成本期次"
	case prevPW.checkCode != OfframpCheckOK || prevPW.endingAvgCost == nil || prevPW.endingAvgCost.Sign() <= 0:
		return new(big.Rat), new(big.Rat), OfframpCheckError, "请核对上月末均价"
	case pw.directReqUSDT.Cmp(ratAdd(availAfterBatchUSDT, ratQtyEps)) > 0:
		return new(big.Rat), new(big.Rat), OfframpCheckError, "当月原池余额不足"
	default:
		directCost := ratMul(pw.directReqUSDT, prevPW.endingAvgCost)
		if directCost.Cmp(ratAdd(availAfterBatchCost, ratCostEps)) > 0 {
			return new(big.Rat), new(big.Rat), OfframpCheckError, "当月原池成本不足"
		}
		if ratAbs(ratSub(pw.directReqUSDT, availAfterBatchUSDT)).Cmp(ratQtyEps) < 0 &&
			ratAbs(ratSub(directCost, availAfterBatchCost)).Cmp(ratCostEps) > 0 {
			return new(big.Rat), new(big.Rat), OfframpCheckError, "清空库存请核成本"
		}
		return new(big.Rat).Set(pw.directReqUSDT), directCost, OfframpCheckOK, "OK"
	}
}
