package app

import (
	"context"
	"fmt"
	"strings"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
)

func (s *Service) ImportOfframpBundle(ctx context.Context, req domain.OfframpImportRequest) (domain.OfframpImportResult, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpImportResult{}, err
	}

	payload := store.OfframpBulkImportPayload{
		ReplaceExisting: req.ReplaceExisting,
		DryRun:          req.DryRun,
		ImportSource:    domain.CleanText(req.ImportSource),
	}

	if len(req.ExpectedOverview) > 0 {
		expectedMap := make(map[string]string, len(req.ExpectedOverview))
		for rawKey, rawVal := range req.ExpectedOverview {
			key := domain.CleanText(rawKey)
			if key == "" {
				continue
			}
			valStr := rawVal.String()
			if valStr == "" {
				return domain.OfframpImportResult{}, fmt.Errorf("%w: expectedOverview.%s 不能为空", domain.ErrBadRequest, key)
			}
			normalized, err := domain.NormalizeDecimalString(valStr)
			if err != nil {
				return domain.OfframpImportResult{}, fmt.Errorf("%w: expectedOverview.%s 无效 (%v)", domain.ErrBadRequest, key, err)
			}
			expectedMap[key] = normalized
		}
		payload.ExpectedOverview = expectedMap
	}

	if req.MonthlyFXLossAllowanceCNY != nil && req.MonthlyFXLossAllowanceCNY.String() != "" {
		v, err := validateExactDecimal(req.MonthlyFXLossAllowanceCNY.String(), 10, 2, true, "每月汇损额度")
		if err != nil {
			return domain.OfframpImportResult{}, err
		}
		payload.MonthlyFXLossAllowanceCNY = &v
	}

	seenAccountNames := make(map[string]string)
	for _, ch := range req.Channels {
		scope := domain.OfframpUsageScope(strings.ToLower(domain.CleanText(ch.UsageScope)))
		if scope != domain.OfframpScopeHKD && scope != domain.OfframpScopeUSDT {
			return domain.OfframpImportResult{}, fmt.Errorf("%w: 渠道 %q 的 usageScope 无效", domain.ErrBadRequest, ch.Code)
		}
		cur, syncCur, err := validateChannelCurrencies(scope, ch.Currency, ch.SyncCurrencies)
		if err != nil {
			return domain.OfframpImportResult{}, fmt.Errorf("渠道 %q: %w", ch.Code, err)
		}
		code := domain.CleanText(ch.Code)
		name := domain.CleanText(ch.Name)
		if name == "" {
			name = code
		}
		accName := domain.CleanText(ch.AccountName)
		if accName != "" {
			accKey := strings.ToLower(accName)
			if prevCode, exists := seenAccountNames[accKey]; exists && prevCode != code {
				return domain.OfframpImportResult{}, fmt.Errorf(
					"%w: 记账账户「%s」不能同时绑定多个渠道（%s、%s）",
					domain.ErrConflict, accName, prevCode, code,
				)
			}
			seenAccountNames[accKey] = code
		}
		payload.Channels = append(payload.Channels, store.OfframpChannelImportItem{
			Code:           code,
			Name:           name,
			UsageScope:     scope,
			Currency:       cur,
			SyncCurrencies: syncCur,
			AccountName:    accName,
			SortOrder:      ch.SortOrder,
		})
	}

	for _, r := range req.CashbackRules {
		effDate, err := validateDateOnly(r.EffectiveDate, "返现生效日期")
		if err != nil {
			return domain.OfframpImportResult{}, err
		}
		rate, err := validateCashbackRate(r.Rate.String())
		if err != nil {
			return domain.OfframpImportResult{}, err
		}
		payload.CashbackRules = append(payload.CashbackRules, store.OfframpCashbackRuleInput{
			ChannelCode:   normalizeHKDChannelAlias(domain.CleanText(r.ChannelCode)),
			EffectiveDate: effDate,
			Rate:          rate,
			Note:          domain.CleanText(r.Note),
		})
	}

	for _, cp := range req.CostPeriods {
		in, err := validateCostPeriodInput(SaveOfframpCostPeriodRequest{
			PeriodCode:    cp.PeriodCode,
			InvestedCNY:   cp.InvestedCNY,
			PurchasedUSDT: cp.PurchasedUSDT,
			ManualOutCost: cp.ManualOutCost,
			Note:          cp.Note,
		})
		if err != nil {
			return domain.OfframpImportResult{}, fmt.Errorf("成本期次 %s: %w", cp.PeriodCode, err)
		}
		payload.CostPeriods = append(payload.CostPeriods, in)
	}

	for _, b := range req.Batches {
		kc := b.KrakenCurrency
		in, err := validateBatchInput(SaveOfframpBatchRequest{
			BatchCode:         b.BatchCode,
			WithdrawalDate:    b.WithdrawalDate,
			RouteSource:       b.RouteSource,
			RouteType:         b.RouteType,
			RecordStatus:      b.RecordStatus,
			Platform:          b.Platform,
			StartUSDT:         b.StartUSDT,
			CostPeriodCode:    b.CostPeriodCode,
			KrakenCurrency:    &kc,
			KrakenGrossAmount: b.KrakenGrossAmount,
			KrakenTradeFee:    b.KrakenTradeFee,
			KrakenWithdrawFee: b.KrakenWithdrawFee,
			WiseDepositAmount: b.WiseDepositAmount,
			WiseArrivalAmount: b.WiseArrivalAmount,
			WiseFee:           b.WiseFee,
			EffectivePoolDate: b.EffectivePoolDate,
			Note:              b.Note,
		}, "")
		if err != nil {
			return domain.OfframpImportResult{}, fmt.Errorf("出金批次 %s: %w", b.BatchCode, err)
		}
		payload.Batches = append(payload.Batches, in)
	}

	for idx, u := range req.HKDUsages {
		var seqPtr *int
		label := fmt.Sprintf("第 %d 条", idx+1)
		if u.SeqNo != nil && *u.SeqNo > 0 {
			sVal := *u.SeqNo
			seqPtr = &sVal
			label = fmt.Sprintf("#%d", sVal)
		}
		in, err := validateHKDUsageInput(SaveOfframpHKDUsageRequest{
			SeqNo:              seqPtr,
			EntryMode:          u.EntryMode,
			PeriodInput:        u.PeriodInput,
			UsageType:          u.UsageType,
			ChannelCode:        u.ChannelCode,
			UsedHKD:            u.UsedHKD,
			SpendCNY:           u.SpendCNY,
			FeeCNY:             u.FeeCNY,
			FXReceivedCNY:      u.FXReceivedCNY,
			LockedCashbackRate: u.LockedCashbackRate,
			PinnedBatchCode:    u.PinnedBatchCode,
			PinnedSplits:       u.PinnedSplits,
			LedgerTxCount:      u.LedgerTxCount,
			Note:               u.Note,
			AuditNote:          u.AuditNote,
		})
		if err != nil {
			return domain.OfframpImportResult{}, fmt.Errorf("HKD去向 %s: %w", label, err)
		}
		in.ImportKey = domain.CleanText(u.ImportKey)
		payload.HKDUsages = append(payload.HKDUsages, in)
	}

	for idx, u := range req.USDTUsages {
		var seqPtr *int
		label := fmt.Sprintf("第 %d 条", idx+1)
		if u.SeqNo != nil && *u.SeqNo > 0 {
			sVal := *u.SeqNo
			seqPtr = &sVal
			label = fmt.Sprintf("#%d", sVal)
		}
		in, err := validateUSDTUsageInput(SaveOfframpUSDTUsageRequest{
			SeqNo:              seqPtr,
			PeriodInput:        u.PeriodInput,
			ChannelCode:        u.ChannelCode,
			SpendCNY:           u.SpendCNY,
			FeeCNY:             u.FeeCNY,
			GrossUSDC:          u.GrossUSDC,
			LockedCashbackRate: u.LockedCashbackRate,
			LedgerTxCount:      u.LedgerTxCount,
			Note:               u.Note,
		})
		if err != nil {
			return domain.OfframpImportResult{}, fmt.Errorf("USDT去向 %s: %w", label, err)
		}
		in.ImportKey = domain.CleanText(u.ImportKey)
		payload.USDTUsages = append(payload.USDTUsages, in)
	}

	for _, rec := range req.Reconciliations {
		in, err := validateReconciliationInput(SaveOfframpReconciliationRequest{
			ChannelCode:         rec.ChannelCode,
			ReconcileDate:       rec.ReconcileDate,
			AppTotalCashbackUSD: rec.AppTotalCashbackUSD,
			RedeemedUSDC:        rec.RedeemedUSDC,
			UnredeemedUSD:       rec.UnredeemedUSD,
			RedeemedTokenQty:    rec.RedeemedTokenQty,
			Note:                rec.Note,
		})
		if err != nil {
			return domain.OfframpImportResult{}, fmt.Errorf("返现核对 %s: %w", rec.ReconcileDate, err)
		}
		in.ImportKey = domain.CleanText(rec.ImportKey)
		payload.Reconciliations = append(payload.Reconciliations, in)
	}

	counts, ws, parityChecked, err := s.store.ImportOfframpData(ctx, payload)
	if err != nil {
		return domain.OfframpImportResult{}, err
	}

	if !req.DryRun {
		s.recordOperationLog(ensureActorSource(ctx, domain.OperationSourceImport), "offramp.import", "offramp", nil,
			fmt.Sprintf("导入出金台账（期次 %d / 批次 %d / HKD去向 %d / 直刷 %d）",
				counts.CostPeriods, counts.Batches, counts.HKDUsages, counts.USDTUsages),
			map[string]any{
				"replaceExisting":      req.ReplaceExisting,
				"costPeriods":          counts.CostPeriods,
				"batches":              counts.Batches,
				"hkdUsages":            counts.HKDUsages,
				"usdtUsages":           counts.USDTUsages,
				"parityMetricsChecked": parityChecked,
				"conservationDiffCny":  ws.Overview.ConservationDiffCNY,
			})
	}

	return domain.OfframpImportResult{
		DryRun:                  req.DryRun,
		ParityMetricsChecked:    parityChecked,
		CostPeriodsImported:     counts.CostPeriods,
		BatchesImported:         counts.Batches,
		HKDUsagesImported:       counts.HKDUsages,
		USDTUsagesImported:      counts.USDTUsages,
		CashbackRulesImported:   counts.CashbackRules,
		ReconciliationsImported: counts.Reconciliations,
		Overview:                ws.Overview,
	}, nil
}
