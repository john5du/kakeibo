package app

import (
	"context"
	"fmt"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
)

const maxOfframpBatchCreateItems = 50

// --- HKD Usages ---

type SaveOfframpHKDUsageRequest struct {
	SeqNo              *int                              `json:"seqNo"`
	EntryMode          string                            `json:"entryMode"`
	PeriodInput        string                            `json:"periodInput"`
	UsageType          string                            `json:"usageType"`
	ChannelCode        string                            `json:"channelCode"`
	UsedHKD            *domain.FlexibleDecimal           `json:"usedHkd"`
	SpendCNY           *domain.FlexibleDecimal           `json:"spendCny"`
	FeeCNY             *domain.FlexibleDecimal           `json:"feeCny"`
	FXReceivedCNY      *domain.FlexibleDecimal           `json:"fxReceivedCny"`
	LockedCashbackRate *domain.FlexibleDecimal           `json:"lockedCashbackRate"`
	PinnedBatchCode    string                            `json:"pinnedBatchCode"`
	PinnedSplits       []domain.OfframpImportPinnedSplit `json:"pinnedSplits"`
	LedgerTxCount      *int                              `json:"ledgerTxCount"`
	MarkLedgerSynced   bool                              `json:"markLedgerSynced"`
	Note               string                            `json:"note"`
	AuditNote          string                            `json:"auditNote"`
}

type BatchCreateOfframpHKDUsagesRequest struct {
	Items []SaveOfframpHKDUsageRequest `json:"items"`
}

func (s *Service) BatchCreateOfframpHKDUsages(ctx context.Context, req BatchCreateOfframpHKDUsagesRequest) ([]domain.OfframpHKDUsage, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: 批量创建列表不能为空", domain.ErrBadRequest)
	}
	if len(req.Items) > maxOfframpBatchCreateItems {
		return nil, fmt.Errorf("%w: 单次最多批量创建 %d 条记录", domain.ErrBadRequest, maxOfframpBatchCreateItems)
	}
	inputs := make([]store.OfframpHKDUsageInput, 0, len(req.Items))
	for i, item := range req.Items {
		in, err := validateHKDUsageInput(item)
		if err != nil {
			return nil, fmt.Errorf("第 %d 条 HKD 去向无效: %w", i+1, err)
		}
		inputs = append(inputs, in)
	}
	created, err := s.store.BatchCreateOfframpHKDUsages(ctx, inputs)
	if err != nil {
		return nil, err
	}
	s.recordOperationLog(ctx, "offramp_hkd_usage.batch_create", "offramp", nil,
		fmt.Sprintf("批量新增 HKD 去向 %d 条", len(created)),
		map[string]any{"count": len(created)})
	return created, nil
}

func (s *Service) CreateOfframpHKDUsage(ctx context.Context, req SaveOfframpHKDUsageRequest) (domain.OfframpHKDUsage, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpHKDUsage{}, err
	}
	in, err := validateHKDUsageInput(req)
	if err != nil {
		return domain.OfframpHKDUsage{}, err
	}
	created, err := s.store.CreateOfframpHKDUsage(ctx, in)
	if err != nil {
		return domain.OfframpHKDUsage{}, err
	}
	s.recordOperationLog(ctx, "offramp_hkd_usage.create", "offramp", &created.ID,
		fmt.Sprintf("新增 HKD 去向「HK-%04d」", created.SeqNo),
		map[string]any{"seqNo": created.SeqNo, "usageType": created.UsageType, "channelCode": created.ChannelCode})
	return created, nil
}

func (s *Service) UpdateOfframpHKDUsage(ctx context.Context, id int64, req SaveOfframpHKDUsageRequest) (domain.OfframpHKDUsage, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpHKDUsage{}, err
	}
	in, err := validateHKDUsageInput(req)
	if err != nil {
		return domain.OfframpHKDUsage{}, err
	}
	updated, err := s.store.UpdateOfframpHKDUsage(ctx, id, in)
	if err != nil {
		return domain.OfframpHKDUsage{}, err
	}
	s.recordOperationLog(ctx, "offramp_hkd_usage.update", "offramp", &updated.ID,
		fmt.Sprintf("更新 HKD 去向「HK-%04d」", updated.SeqNo),
		map[string]any{"seqNo": updated.SeqNo, "entryMode": updated.EntryMode, "usageType": updated.UsageType})
	return updated, nil
}

func (s *Service) DeleteOfframpHKDUsage(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	deleted, err := s.store.DeleteOfframpHKDUsage(ctx, id)
	if err != nil {
		return err
	}
	s.recordOperationLog(ctx, "offramp_hkd_usage.delete", "offramp", &id,
		fmt.Sprintf("删除 HKD 去向「HK-%04d」", deleted.SeqNo),
		map[string]any{"seqNo": deleted.SeqNo})
	return nil
}

func validateHKDUsageInput(req SaveOfframpHKDUsageRequest) (store.OfframpHKDUsageInput, error) {
	entryMode, err := parseHKDEntryMode(req.EntryMode)
	if err != nil {
		return store.OfframpHKDUsageInput{}, err
	}
	usageType, err := parseHKDUsageType(req.UsageType)
	if err != nil {
		return store.OfframpHKDUsageInput{}, err
	}
	periodInput := domain.CleanText(req.PeriodInput)
	if periodInput != "" {
		if _, _, _, ok := domain.ParsePeriodOrDate(periodInput); !ok {
			return store.OfframpHKDUsageInput{}, fmt.Errorf("%w: 日期/月份格式须为 YYYY-MM 或 YYYY-MM-DD", domain.ErrBadRequest)
		}
	}

	optPosDec := func(v *domain.FlexibleDecimal, maxIntDigits int, scale int, label string) (*string, error) {
		if v == nil || v.String() == "" {
			return nil, nil
		}
		res, err := validateExactDecimal(v.String(), maxIntDigits, scale, false, false, label)
		if err != nil {
			return nil, err
		}
		return &res, nil
	}

	usedHKD, err := optPosDec(req.UsedHKD, 12, 2, "使用 HKD")
	if err != nil {
		return store.OfframpHKDUsageInput{}, err
	}
	spendCNY, err := optPosDec(req.SpendCNY, 12, 2, "消费 CNY")
	if err != nil {
		return store.OfframpHKDUsageInput{}, err
	}
	feeCNY := "0.00"
	if req.FeeCNY != nil && req.FeeCNY.String() != "" {
		f, err := validateExactDecimal(req.FeeCNY.String(), 12, 2, true, false, "支付手续费 CNY")
		if err != nil {
			return store.OfframpHKDUsageInput{}, err
		}
		if usageType != domain.OfframpHKDCardSpend && f != "0.00" {
			return store.OfframpHKDUsageInput{}, fmt.Errorf("%w: 仅刷卡消费支持填写支付手续费", domain.ErrBadRequest)
		}
		feeCNY = f
	}
	fxCNY, err := optPosDec(req.FXReceivedCNY, 12, 2, "换汇 CNY 到账")
	if err != nil {
		return store.OfframpHKDUsageInput{}, err
	}

	var lockedRate *string
	if req.LockedCashbackRate != nil && req.LockedCashbackRate.String() != "" {
		r, err := validateCashbackRate(req.LockedCashbackRate.String())
		if err != nil {
			return store.OfframpHKDUsageInput{}, err
		}
		lockedRate = &r
	}

	channelCode := normalizeHKDChannelAlias(domain.CleanText(req.ChannelCode))
	splits := make([]store.OfframpHKDPinnedSplitInput, 0, len(req.PinnedSplits))
	for _, sp := range req.PinnedSplits {
		bc := domain.CleanText(sp.BatchCode)
		if bc == "" {
			return store.OfframpHKDUsageInput{}, fmt.Errorf("%w: 原批次拆分的批次号不能为空", domain.ErrBadRequest)
		}
		amt, err := validateExactDecimal(sp.AllocatedHKD.String(), 12, 2, false, false, "分摊 HKD")
		if err != nil {
			return store.OfframpHKDUsageInput{}, err
		}
		splits = append(splits, store.OfframpHKDPinnedSplitInput{
			BatchCode:    bc,
			AllocatedHKD: amt,
		})
	}

	return store.OfframpHKDUsageInput{
		SeqNo:              req.SeqNo,
		EntryMode:          entryMode,
		PeriodInput:        periodInput,
		UsageType:          usageType,
		ChannelCode:        channelCode,
		UsedHKD:            usedHKD,
		SpendCNY:           spendCNY,
		FeeCNY:             feeCNY,
		FXReceivedCNY:      fxCNY,
		LockedCashbackRate: lockedRate,
		PinnedBatchCode:    domain.CleanText(req.PinnedBatchCode),
		PinnedSplits:       splits,
		LedgerTxCount:      req.LedgerTxCount,
		MarkLedgerSynced:   req.MarkLedgerSynced,
		Note:               domain.CleanText(req.Note),
		AuditNote:          domain.CleanText(req.AuditNote),
	}, nil
}

// --- USDT Usages ---

type SaveOfframpUSDTUsageRequest struct {
	SeqNo              *int                    `json:"seqNo"`
	PeriodInput        string                  `json:"periodInput"`
	ChannelCode        string                  `json:"channelCode"`
	SpendCNY           domain.FlexibleDecimal  `json:"spendCny"`
	FeeCNY             *domain.FlexibleDecimal `json:"feeCny"`
	GrossUSDC          domain.FlexibleDecimal  `json:"grossUsdc"`
	LockedCashbackRate *domain.FlexibleDecimal `json:"lockedCashbackRate"`
	LedgerTxCount      *int                    `json:"ledgerTxCount"`
	MarkLedgerSynced   bool                    `json:"markLedgerSynced"`
	Note               string                  `json:"note"`
}

type BatchCreateOfframpUSDTUsagesRequest struct {
	Items []SaveOfframpUSDTUsageRequest `json:"items"`
}

func (s *Service) BatchCreateOfframpUSDTUsages(ctx context.Context, req BatchCreateOfframpUSDTUsagesRequest) ([]domain.OfframpUSDTUsage, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: 批量创建列表不能为空", domain.ErrBadRequest)
	}
	if len(req.Items) > maxOfframpBatchCreateItems {
		return nil, fmt.Errorf("%w: 单次最多批量创建 %d 条记录", domain.ErrBadRequest, maxOfframpBatchCreateItems)
	}
	inputs := make([]store.OfframpUSDTUsageInput, 0, len(req.Items))
	for i, item := range req.Items {
		in, err := validateUSDTUsageInput(item)
		if err != nil {
			return nil, fmt.Errorf("第 %d 条直刷消费无效: %w", i+1, err)
		}
		inputs = append(inputs, in)
	}
	created, err := s.store.BatchCreateOfframpUSDTUsages(ctx, inputs)
	if err != nil {
		return nil, err
	}
	s.recordOperationLog(ctx, "offramp_usdt_usage.batch_create", "offramp", nil,
		fmt.Sprintf("批量新增直刷消费 %d 条", len(created)),
		map[string]any{"count": len(created)})
	return created, nil
}

func (s *Service) CreateOfframpUSDTUsage(ctx context.Context, req SaveOfframpUSDTUsageRequest) (domain.OfframpUSDTUsage, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpUSDTUsage{}, err
	}
	in, err := validateUSDTUsageInput(req)
	if err != nil {
		return domain.OfframpUSDTUsage{}, err
	}
	created, err := s.store.CreateOfframpUSDTUsage(ctx, in)
	if err != nil {
		return domain.OfframpUSDTUsage{}, err
	}
	s.recordOperationLog(ctx, "offramp_usdt_usage.create", "offramp", &created.ID,
		fmt.Sprintf("新增直刷消费「US-%04d」（¥%s / %s USDC）", created.SeqNo, created.SpendCNY, created.GrossUSDC),
		map[string]any{"seqNo": created.SeqNo, "periodInput": created.PeriodInput, "channelCode": created.ChannelCode})
	return created, nil
}

func (s *Service) UpdateOfframpUSDTUsage(ctx context.Context, id int64, req SaveOfframpUSDTUsageRequest) (domain.OfframpUSDTUsage, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpUSDTUsage{}, err
	}
	in, err := validateUSDTUsageInput(req)
	if err != nil {
		return domain.OfframpUSDTUsage{}, err
	}
	updated, err := s.store.UpdateOfframpUSDTUsage(ctx, id, in)
	if err != nil {
		return domain.OfframpUSDTUsage{}, err
	}
	s.recordOperationLog(ctx, "offramp_usdt_usage.update", "offramp", &updated.ID,
		fmt.Sprintf("更新直刷消费「US-%04d」", updated.SeqNo),
		map[string]any{"seqNo": updated.SeqNo, "periodInput": updated.PeriodInput})
	return updated, nil
}

func (s *Service) DeleteOfframpUSDTUsage(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	deleted, err := s.store.DeleteOfframpUSDTUsage(ctx, id)
	if err != nil {
		return err
	}
	s.recordOperationLog(ctx, "offramp_usdt_usage.delete", "offramp", &id,
		fmt.Sprintf("删除直刷消费「US-%04d」", deleted.SeqNo),
		map[string]any{"seqNo": deleted.SeqNo})
	return nil
}

func validateUSDTUsageInput(req SaveOfframpUSDTUsageRequest) (store.OfframpUSDTUsageInput, error) {
	periodInput := domain.CleanText(req.PeriodInput)
	if _, _, _, ok := domain.ParsePeriodOrDate(periodInput); !ok {
		return store.OfframpUSDTUsageInput{}, fmt.Errorf("%w: 消费月份或日期须为 YYYY-MM 或 YYYY-MM-DD", domain.ErrBadRequest)
	}
	channelCode := domain.CleanText(req.ChannelCode)
	if channelCode == "" {
		channelCode = domain.OfframpDefaultUSDTChannel
	}
	spendCNY, err := validateExactDecimal(req.SpendCNY.String(), 12, 2, false, false, "消费 CNY")
	if err != nil {
		return store.OfframpUSDTUsageInput{}, err
	}
	feeCNY := "0.00"
	if req.FeeCNY != nil && req.FeeCNY.String() != "" {
		f, err := validateExactDecimal(req.FeeCNY.String(), 12, 2, true, false, "支付手续费 CNY")
		if err != nil {
			return store.OfframpUSDTUsageInput{}, err
		}
		feeCNY = f
	}
	grossUSDC, err := validateExactDecimal(req.GrossUSDC.String(), 11, 3, false, false, "扣除 USDC")
	if err != nil {
		return store.OfframpUSDTUsageInput{}, err
	}
	var lockedRate *string
	if req.LockedCashbackRate != nil && req.LockedCashbackRate.String() != "" {
		r, err := validateCashbackRate(req.LockedCashbackRate.String())
		if err != nil {
			return store.OfframpUSDTUsageInput{}, err
		}
		lockedRate = &r
	}
	return store.OfframpUSDTUsageInput{
		SeqNo:              req.SeqNo,
		PeriodInput:        periodInput,
		ChannelCode:        channelCode,
		SpendCNY:           spendCNY,
		FeeCNY:             feeCNY,
		GrossUSDC:          grossUSDC,
		LockedCashbackRate: lockedRate,
		LedgerTxCount:      req.LedgerTxCount,
		MarkLedgerSynced:   req.MarkLedgerSynced,
		Note:               domain.CleanText(req.Note),
	}, nil
}

// --- Cashback Reconciliations ---

type SaveOfframpReconciliationRequest struct {
	ChannelCode         string                  `json:"channelCode"`
	ReconcileDate       string                  `json:"reconcileDate"`
	AppTotalCashbackUSD domain.FlexibleDecimal  `json:"appTotalCashbackUsd"`
	RedeemedUSDC        domain.FlexibleDecimal  `json:"redeemedUsdc"`
	UnredeemedUSD       domain.FlexibleDecimal  `json:"unredeemedUsd"`
	RedeemedTokenQty    *domain.FlexibleDecimal `json:"redeemedTokenQty"`
	Note                string                  `json:"note"`
}

func (s *Service) CreateOfframpReconciliation(ctx context.Context, req SaveOfframpReconciliationRequest) (domain.OfframpCashbackReconciliation, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpCashbackReconciliation{}, err
	}
	in, err := validateReconciliationInput(req)
	if err != nil {
		return domain.OfframpCashbackReconciliation{}, err
	}
	created, err := s.store.CreateOfframpReconciliation(ctx, in)
	if err != nil {
		return domain.OfframpCashbackReconciliation{}, err
	}
	s.recordOperationLog(ctx, "offramp_reconciliation.create", "offramp", &created.ID,
		fmt.Sprintf("新增返现兑换核对（%s）", created.ReconcileDate), nil)
	return created, nil
}

func (s *Service) UpdateOfframpReconciliation(ctx context.Context, id int64, req SaveOfframpReconciliationRequest) (domain.OfframpCashbackReconciliation, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpCashbackReconciliation{}, err
	}
	in, err := validateReconciliationInput(req)
	if err != nil {
		return domain.OfframpCashbackReconciliation{}, err
	}
	updated, err := s.store.UpdateOfframpReconciliation(ctx, id, in)
	if err != nil {
		return domain.OfframpCashbackReconciliation{}, err
	}
	s.recordOperationLog(ctx, "offramp_reconciliation.update", "offramp", &updated.ID,
		fmt.Sprintf("更新返现兑换核对（%s）", updated.ReconcileDate), nil)
	return updated, nil
}

func (s *Service) DeleteOfframpReconciliation(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	if err := s.store.DeleteOfframpReconciliation(ctx, id); err != nil {
		return err
	}
	s.recordOperationLog(ctx, "offramp_reconciliation.delete", "offramp", &id, "删除返现兑换核对记录", nil)
	return nil
}

func validateReconciliationInput(req SaveOfframpReconciliationRequest) (store.OfframpReconciliationInput, error) {
	ch := domain.CleanText(req.ChannelCode)
	if ch == "" {
		ch = domain.OfframpDefaultUSDTChannel
	}
	rDate, err := validateDateOnly(req.ReconcileDate, "核对日期")
	if err != nil {
		return store.OfframpReconciliationInput{}, err
	}
	appTotal, err := validateExactDecimal(req.AppTotalCashbackUSD.String(), 12, 2, true, false, "App 累计返现(USD)")
	if err != nil {
		return store.OfframpReconciliationInput{}, err
	}
	redeemed, err := validateExactDecimal(req.RedeemedUSDC.String(), 12, 2, true, false, "累计兑换实得 USDC")
	if err != nil {
		return store.OfframpReconciliationInput{}, err
	}
	unredeemed, err := validateExactDecimal(req.UnredeemedUSD.String(), 12, 2, true, false, "未兑换折合金额(USD)")
	if err != nil {
		return store.OfframpReconciliationInput{}, err
	}
	var tokenQty *string
	if req.RedeemedTokenQty != nil && req.RedeemedTokenQty.String() != "" {
		t, err := validateExactDecimal(req.RedeemedTokenQty.String(), 12, 4, true, false, "累计已兑换代币数量")
		if err != nil {
			return store.OfframpReconciliationInput{}, err
		}
		tokenQty = &t
	}
	return store.OfframpReconciliationInput{
		ChannelCode:         ch,
		ReconcileDate:       rDate,
		AppTotalCashbackUSD: appTotal,
		RedeemedUSDC:        redeemed,
		UnredeemedUSD:       unredeemed,
		RedeemedTokenQty:    tokenQty,
		Note:                domain.CleanText(req.Note),
	}, nil
}
