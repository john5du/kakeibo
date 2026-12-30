package domain

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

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
			bw.poolCheckCode, bw.poolCheck = OfframpCheckError, "请改填USDT去向"
		case b.RecordStatus == OfframpStatusVoid:
			bw.poolCheckCode, bw.poolCheck = OfframpCheckVoid, "作废"
		case bw.startUSDT.Sign() <= 0:
			bw.poolCheckCode, bw.poolCheck = OfframpCheckError, "请核起始USDT"
		case bw.appliedUnitCost == nil || bw.appliedUnitCost.Sign() <= 0:
			bw.poolCheckCode, bw.poolCheck = OfframpCheckError, "请核成本期次"
		case b.RecordStatus == OfframpStatusInTransit && (hasWiseArr || hasCustomPoolDate):
			bw.poolCheckCode, bw.poolCheck = OfframpCheckError, "到账后请更新状态"
		case b.RecordStatus == OfframpStatusInTransit:
			bw.poolCheckCode, bw.poolCheck = OfframpCheckInTransit, "在途"
		case b.RouteType == OfframpRouteToHKD && (bw.hkdArrival == nil || bw.hkdArrival.Sign() <= 0):
			bw.poolCheckCode, bw.poolCheck = OfframpCheckError, "待补HKD到账"
		case b.RouteType == OfframpRouteDirectCNY && (bw.directCNYArrival == nil || bw.directCNYArrival.Sign() <= 0):
			bw.poolCheckCode, bw.poolCheck = OfframpCheckError, "待补CNY到账"
		case hasCustomPoolDate && effDate < b.WithdrawalDate:
			bw.poolCheckCode, bw.poolCheck = OfframpCheckError, "请核实际入池日"
		default:
			bw.poolCheckCode, bw.poolCheck = OfframpCheckOK, "OK"
		}

		if bw.poolCheckCode == OfframpCheckOK && b.RouteType == OfframpRouteToHKD {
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

	var okHKDWorks []*hkdWork
	for _, w := range hkdWorks {
		if w.dataCheckCode == OfframpCheckOK {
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
			feeCNY:    new(big.Rat),
			allocs:    []ComputedAllocation{},
		}
		hkdWorks[i] = w

		if d, mk, isMonthOnly, ok := ParsePeriodOrDate(u.PeriodInput); ok {
			w.settlementDate = d
			w.monthKey = mk
			w.isMonthOnly = isMonthOnly
		}
		if r, ok := parseRatPtr(u.UsedHKD); ok {
			w.usedHKD = r
		}

		switch u.UsageType {
		case OfframpHKDCardSpend:
			if r, ok := parseRatPtr(u.SpendCNY); ok {
				w.realizedCNY = r
			}
			if r, ok := parseRatOpt(u.FeeCNY); ok && r.Sign() > 0 {
				w.feeCNY = r
			}
			if w.realizedCNY != nil && w.feeCNY.Sign() > 0 {
				w.grossSpendCNY = ratAdd(w.realizedCNY, w.feeCNY)
			}
			chRules := rulesByChannel[u.ChannelCode]
			if w.settlementDate != "" && u.ChannelCode != "" {
				for idx, rule := range chRules {
					if rule.EffectiveDate <= w.settlementDate {
						w.tierIdx = idx + 1
					}
				}
			}
			if locked, ok := parseRatPtr(u.LockedCashbackRate); ok {
				w.cashbackRate = locked
				w.rateLocked = true
			} else if w.tierIdx > 0 {
				if rr, ok := parseRatOpt(chRules[w.tierIdx-1].Rate); ok {
					w.cashbackRate = rr
				}
			} else if u.ChannelCode != "" {
				w.cashbackRate = resolveHKDCashbackRate(chRules, w.settlementDate)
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
		if w.netUsedHKD != nil && w.grossSpendCNY != nil && w.grossSpendCNY.Sign() > 0 && w.netUsedHKD.Sign() > 0 {
			w.exFeeEffRateCNYPerHKD = ratDiv(w.grossSpendCNY, w.netUsedHKD)
		}

		if u.UsageType == OfframpHKDCardSpend &&
			u.EntryMode != OfframpEntryExcluded &&
			u.EntryMode != OfframpEntryPendingAudit &&
			w.monthKey != "" && u.ChannelCode != "" {
			key := fmt.Sprintf("%s|%s|%d", u.ChannelCode, w.monthKey, w.tierIdx)
			cardMonthDupCounts[key]++
		}
	}

	pendingAuditBatches := make(map[string]bool)
	for _, w := range hkdWorks {
		u := w.usage
		if u.EntryMode == OfframpEntryPendingAudit && strings.TrimSpace(u.PinnedBatchCode) != "" {
			pendingAuditBatches[strings.TrimSpace(u.PinnedBatchCode)] = true
		}

		_, hasSpendCNY := parseRatPtr(u.SpendCNY)
		_, hasFXCNY := parseRatPtr(u.FXReceivedCNY)
		midMonthChanges := countMidMonthCashbackChanges(rulesByChannel[u.ChannelCode], w.settlementDate, w.monthKey)
		segKey := fmt.Sprintf("%s|%s|%d", u.ChannelCode, w.monthKey, w.tierIdx)

		switch {
		case u.EntryMode == OfframpEntryPendingAudit:
			w.dataCheckCode, w.dataCheck = OfframpCheckPendingAudit, "待核，暂不入账"
		case u.EntryMode == OfframpEntryExcluded:
			w.dataCheckCode, w.dataCheck = OfframpCheckExcluded, "不计入"
		case u.EntryMode != OfframpEntryAuto && u.EntryMode != OfframpEntryPinned:
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "请检查入账方式"
		case w.settlementDate == "":
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "请填有效月份或日期"
		case u.UsageType == OfframpHKDPlannedFX && hasFXCNY:
			w.dataCheckCode, w.dataCheck = OfframpCheckPlannedHasArrival, "计划已填到账，待核"
		case u.UsageType == OfframpHKDPlannedFX:
			w.dataCheckCode, w.dataCheck = OfframpCheckPlannedUnexecuted, "计划未执行"
		case u.UsageType != OfframpHKDCardSpend && u.UsageType != OfframpHKDFXToCNY:
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "请选去向类型"
		case u.UsageType == OfframpHKDCardSpend && hasFXCNY:
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "请清空换汇到账"
		case u.UsageType == OfframpHKDFXToCNY && hasSpendCNY:
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "请清空消费金额"
		case w.usedHKD == nil || w.usedHKD.Sign() <= 0 || !hasMaxDecimals(w.usedHKD, 2):
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "请检查扣款数量"
		case w.realizedCNY == nil || w.realizedCNY.Sign() <= 0:
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "请补实际人民币金额"
		case u.UsageType == OfframpHKDCardSpend && (u.ChannelCode == "" || w.cashbackRate == nil || w.cashbackRate.Sign() < 0 || w.cashbackRate.Cmp(ratOne) >= 0):
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "请检查卡片或返现率"
		case u.UsageType == OfframpHKDCardSpend && midMonthChanges > 0 && w.isMonthOnly && !w.rateLocked:
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "月中变更，请按日期分段"
		case u.UsageType == OfframpHKDCardSpend && cardMonthDupCounts[segKey] > 1:
			w.dataCheckCode, w.dataCheck = OfframpCheckError, "同月同档请合并"
		case u.EntryMode == OfframpEntryPinned:
			legs, code, check := validatePinnedLegs(u, w.netUsedHKD, w.settlementDate, batchByCode)
			w.pinnedLegs = legs
			w.dataCheckCode, w.dataCheck = code, check
		default:
			w.dataCheckCode, w.dataCheck = OfframpCheckOK, "OK"
		}

		if w.dataCheckCode != OfframpCheckOK {
			w.checkCode, w.checkStatus = w.dataCheckCode, w.dataCheck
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
) ([]pinnedLeg, OfframpCheckStatusCode, string) {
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
				return nil, OfframpCheckError, "请核历史补充分摊"
			}
			bw := batchByCode[bc]
			if bw == nil || bw.poolCurrency != "HKD" || bw.resolvedPoolDate > settlementDate {
				return nil, OfframpCheckError, "请核历史补充分摊"
			}
			seenBatch[bc] = true
			splitSum = ratAdd(splitSum, amt)
			legs = append(legs, pinnedLeg{batchCode: bc, amountHKD: amt})
		}
		if ratAbs(ratSub(splitSum, netUsedHKD)).Cmp(ratSplitMatch) > 0 {
			return nil, OfframpCheckError, "请核历史补充分摊"
		}
		return legs, OfframpCheckOK, "OK"
	}

	if bc := strings.TrimSpace(u.PinnedBatchCode); bc != "" {
		bw := batchByCode[bc]
		if bw == nil || bw.poolCurrency != "HKD" || bw.resolvedPoolDate > settlementDate {
			return nil, OfframpCheckError, "原批次未到账或不匹配"
		}
		return []pinnedLeg{{batchCode: bc, amountHKD: new(big.Rat).Set(netUsedHKD)}}, OfframpCheckOK, "OK"
	}

	return nil, OfframpCheckError, "新记录请选自动"
}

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
				w.checkCode = OfframpCheckError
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
			w.checkCode, w.checkStatus = OfframpCheckOK, "OK"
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

		eligiblePool := new(big.Rat)
		for _, bw := range fifoBatches {
			if bw.resolvedPoolDate <= w.settlementDate {
				eligiblePool = ratAdd(eligiblePool, bw.fifoAvailable)
			}
		}
		nextCursor := ratAdd(fifoCursor, w.netUsedHKD)
		if nextCursor.Cmp(eligiblePool) > 0 {
			w.checkCode, w.checkStatus = OfframpCheckError, "当日池余额不足"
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

		if allocTotal.Cmp(w.netUsedHKD) != 0 {
			w.checkCode, w.checkStatus = OfframpCheckError, "当日池余额不足"
			continue
		}
		w.checkCode, w.checkStatus = OfframpCheckOK, "OK"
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

	for _, w := range hkdWorks {
		if w.checkCode == OfframpCheckOK {
			cost := usageCostSums[w.usage.ID]
			if cost == nil {
				cost = new(big.Rat)
			}
			w.allocatedCostCNY = cost
			w.costDiffCNY = ratSub(w.realizedCNY, cost)
			if cost.Sign() > 0 {
				w.costDiffRatio = ratDiv(w.costDiffCNY, cost)
				w.costRateHKDPerCNY = ratDiv(w.netUsedHKD, cost)
			}
			if w.grossSpendCNY != nil {
				w.exFeeCostDiffCNY = ratSub(w.grossSpendCNY, cost)
				if cost.Sign() > 0 {
					w.exFeeCostDiffRatio = ratDiv(w.exFeeCostDiffCNY, cost)
				}
			}
			if w.netUsedHKD.Sign() > 0 {
				w.costRateCNYPerHKD = ratDiv(cost, w.netUsedHKD)
			}
		}
	}

	return accum
}
