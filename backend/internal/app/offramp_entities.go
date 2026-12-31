package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
)

// --- Channels ---

type SaveOfframpChannelRequest struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	UsageScope     string `json:"usageScope"`
	Currency       string `json:"currency"`
	SyncCurrencies string `json:"syncCurrencies"`
	AccountID      *int64 `json:"accountId"`
	SortOrder      *int   `json:"sortOrder"`
	IsActive       *bool  `json:"isActive"`
}

func (s *Service) CreateOfframpChannel(ctx context.Context, req SaveOfframpChannelRequest) (domain.OfframpChannel, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpChannel{}, err
	}
	in, err := s.validateChannelInput(ctx, req, 0, 100, true)
	if err != nil {
		return domain.OfframpChannel{}, err
	}
	created, err := s.store.CreateOfframpChannel(ctx, in)
	if err != nil {
		return domain.OfframpChannel{}, err
	}
	s.recordOperationLog(ctx, "offramp_channel.create", "offramp", &created.ID,
		fmt.Sprintf("新增出金渠道「%s」", created.Code),
		map[string]any{"code": created.Code, "usageScope": created.UsageScope, "accountId": created.AccountID})
	return created, nil
}

func (s *Service) UpdateOfframpChannel(ctx context.Context, id int64, req SaveOfframpChannelRequest) (domain.OfframpChannel, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpChannel{}, err
	}
	existing, err := s.store.GetOfframpChannelByID(ctx, id)
	if err != nil {
		return domain.OfframpChannel{}, err
	}
	in, err := s.validateChannelInput(ctx, req, id, existing.SortOrder, existing.IsActive)
	if err != nil {
		return domain.OfframpChannel{}, err
	}
	updated, err := s.store.UpdateOfframpChannel(ctx, id, in)
	if err != nil {
		return domain.OfframpChannel{}, err
	}
	s.recordOperationLog(ctx, "offramp_channel.update", "offramp", &updated.ID,
		fmt.Sprintf("更新出金渠道「%s」", updated.Code),
		map[string]any{"code": updated.Code, "accountId": updated.AccountID, "syncCurrencies": updated.SyncCurrencies})
	return updated, nil
}

func (s *Service) DeleteOfframpChannel(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	existing, err := s.store.GetOfframpChannelByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteOfframpChannel(ctx, id); err != nil {
		return err
	}
	s.recordOperationLog(ctx, "offramp_channel.delete", "offramp", &id,
		fmt.Sprintf("删除出金渠道「%s」", existing.Code),
		map[string]any{"code": existing.Code})
	return nil
}

func (s *Service) validateChannelInput(ctx context.Context, req SaveOfframpChannelRequest, excludeChannelID int64, defaultSort int, defaultActive bool) (store.OfframpChannelInput, error) {
	code := domain.CleanText(req.Code)
	if code == "" {
		return store.OfframpChannelInput{}, fmt.Errorf("%w: 渠道标识不能为空", domain.ErrBadRequest)
	}
	name := domain.CleanText(req.Name)
	if name == "" {
		name = code
	}
	scope := domain.OfframpUsageScope(strings.ToLower(domain.CleanText(req.UsageScope)))
	if scope != domain.OfframpScopeHKD && scope != domain.OfframpScopeUSDT {
		return store.OfframpChannelInput{}, fmt.Errorf("%w: usageScope 必须为 hkd 或 usdt", domain.ErrBadRequest)
	}
	cur, syncCur, err := validateChannelCurrencies(scope, req.Currency, req.SyncCurrencies)
	if err != nil {
		return store.OfframpChannelInput{}, err
	}
	var accID *int64
	if req.AccountID != nil && *req.AccountID > 0 {
		if _, err := s.store.GetAccountByID(ctx, *req.AccountID); err != nil {
			return store.OfframpChannelInput{}, fmt.Errorf("%w: 绑定的记账账户不存在", domain.ErrBadRequest)
		}
		bound, err := s.store.GetOfframpChannelByAccountID(ctx, *req.AccountID)
		if err == nil && bound.ID != excludeChannelID {
			return store.OfframpChannelInput{}, fmt.Errorf("%w: 该记账账户已绑定渠道「%s」，一个记账账户只能绑定一个渠道", domain.ErrConflict, bound.Code)
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return store.OfframpChannelInput{}, err
		}
		v := *req.AccountID
		accID = &v
	}
	sortOrder := defaultSort
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}
	isActive := defaultActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	return store.OfframpChannelInput{
		Code:           code,
		Name:           name,
		UsageScope:     scope,
		Currency:       cur,
		SyncCurrencies: syncCur,
		AccountID:      accID,
		SortOrder:      sortOrder,
		IsActive:       isActive,
	}, nil
}

// --- Cashback Rules ---

type SaveOfframpCashbackRuleRequest struct {
	ChannelCode   string                 `json:"channelCode"`
	EffectiveDate string                 `json:"effectiveDate"`
	Rate          domain.FlexibleDecimal `json:"rate"`
	Note          string                 `json:"note"`
}

func (s *Service) CreateOfframpCashbackRule(ctx context.Context, req SaveOfframpCashbackRuleRequest) (domain.OfframpCashbackRule, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpCashbackRule{}, err
	}
	in, err := s.validateCashbackRuleInput(ctx, req)
	if err != nil {
		return domain.OfframpCashbackRule{}, err
	}
	created, err := s.store.CreateOfframpCashbackRule(ctx, in)
	if err != nil {
		return domain.OfframpCashbackRule{}, err
	}
	s.recordOperationLog(ctx, "offramp_cashback_rule.create", "offramp", &created.ID,
		fmt.Sprintf("新增「%s」返现率 %s（%s 起）", created.ChannelCode, created.Rate, created.EffectiveDate),
		map[string]any{"channelCode": created.ChannelCode, "effectiveDate": created.EffectiveDate, "rate": created.Rate})
	return created, nil
}

func (s *Service) UpdateOfframpCashbackRule(ctx context.Context, id int64, req SaveOfframpCashbackRuleRequest) (domain.OfframpCashbackRule, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpCashbackRule{}, err
	}
	in, err := s.validateCashbackRuleInput(ctx, req)
	if err != nil {
		return domain.OfframpCashbackRule{}, err
	}
	updated, err := s.store.UpdateOfframpCashbackRule(ctx, id, in)
	if err != nil {
		return domain.OfframpCashbackRule{}, err
	}
	s.recordOperationLog(ctx, "offramp_cashback_rule.update", "offramp", &updated.ID,
		fmt.Sprintf("更新「%s」返现率 %s（%s 起）", updated.ChannelCode, updated.Rate, updated.EffectiveDate),
		map[string]any{"channelCode": updated.ChannelCode, "effectiveDate": updated.EffectiveDate, "rate": updated.Rate})
	return updated, nil
}

func (s *Service) DeleteOfframpCashbackRule(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	if err := s.store.DeleteOfframpCashbackRule(ctx, id); err != nil {
		return err
	}
	s.recordOperationLog(ctx, "offramp_cashback_rule.delete", "offramp", &id, "删除返现率规则", nil)
	return nil
}

func (s *Service) validateCashbackRuleInput(ctx context.Context, req SaveOfframpCashbackRuleRequest) (store.OfframpCashbackRuleInput, error) {
	chCode := domain.CleanText(req.ChannelCode)
	if chCode == "" {
		return store.OfframpCashbackRuleInput{}, fmt.Errorf("%w: 请选择渠道", domain.ErrBadRequest)
	}
	if _, err := s.store.GetOfframpChannelByCode(ctx, chCode); err != nil {
		return store.OfframpCashbackRuleInput{}, fmt.Errorf("%w: 渠道 %q 不存在", domain.ErrBadRequest, chCode)
	}
	effDate, err := validateDateOnly(req.EffectiveDate, "生效日期")
	if err != nil {
		return store.OfframpCashbackRuleInput{}, err
	}
	rate, err := validateCashbackRate(req.Rate.String())
	if err != nil {
		return store.OfframpCashbackRuleInput{}, err
	}
	return store.OfframpCashbackRuleInput{
		ChannelCode:   chCode,
		EffectiveDate: effDate,
		Rate:          rate,
		Note:          domain.CleanText(req.Note),
	}, nil
}

// --- Cost Periods ---

type SaveOfframpCostPeriodRequest struct {
	PeriodCode    string                  `json:"periodCode"`
	InvestedCNY   domain.FlexibleDecimal  `json:"investedCny"`
	PurchasedUSDT domain.FlexibleDecimal  `json:"purchasedUsdt"`
	ManualOutCost *domain.FlexibleDecimal `json:"manualOutCost"`
	Note          string                  `json:"note"`
}

func (s *Service) CreateOfframpCostPeriod(ctx context.Context, req SaveOfframpCostPeriodRequest) (domain.OfframpCostPeriod, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpCostPeriod{}, err
	}
	in, err := validateCostPeriodInput(req)
	if err != nil {
		return domain.OfframpCostPeriod{}, err
	}
	created, err := s.store.CreateOfframpCostPeriod(ctx, in)
	if err != nil {
		return domain.OfframpCostPeriod{}, err
	}
	s.recordOperationLog(ctx, "offramp_cost_period.create", "offramp", &created.ID,
		fmt.Sprintf("新增成本期次「%s」（投入 ¥%s / %s USDT）", created.PeriodCode, created.InvestedCNY, created.PurchasedUSDT),
		map[string]any{"periodCode": created.PeriodCode, "investedCny": created.InvestedCNY, "purchasedUsdt": created.PurchasedUSDT})
	return created, nil
}

func (s *Service) UpdateOfframpCostPeriod(ctx context.Context, id int64, req SaveOfframpCostPeriodRequest) (domain.OfframpCostPeriod, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpCostPeriod{}, err
	}
	in, err := validateCostPeriodInput(req)
	if err != nil {
		return domain.OfframpCostPeriod{}, err
	}
	updated, err := s.store.UpdateOfframpCostPeriod(ctx, id, in)
	if err != nil {
		return domain.OfframpCostPeriod{}, err
	}
	s.recordOperationLog(ctx, "offramp_cost_period.update", "offramp", &updated.ID,
		fmt.Sprintf("更新成本期次「%s」", updated.PeriodCode),
		map[string]any{"periodCode": updated.PeriodCode, "investedCny": updated.InvestedCNY, "purchasedUsdt": updated.PurchasedUSDT})
	return updated, nil
}

func (s *Service) DeleteOfframpCostPeriod(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	deleted, err := s.store.DeleteOfframpCostPeriod(ctx, id)
	if err != nil {
		return err
	}
	s.recordOperationLog(ctx, "offramp_cost_period.delete", "offramp", &id,
		fmt.Sprintf("删除成本期次「%s」", deleted.PeriodCode),
		map[string]any{"periodCode": deleted.PeriodCode})
	return nil
}

func validateCostPeriodInput(req SaveOfframpCostPeriodRequest) (store.OfframpCostPeriodInput, error) {
	code := normalizeCostPeriodCode(req.PeriodCode)
	if !costPeriodCodePattern.MatchString(code) {
		return store.OfframpCostPeriodInput{}, fmt.Errorf("%w: 成本期次格式须为 COST-YYYYMM（如 COST-202612）", domain.ErrBadRequest)
	}
	invested, err := validateExactDecimal(req.InvestedCNY.String(), 12, 2, true, "投入 CNY")
	if err != nil {
		return store.OfframpCostPeriodInput{}, err
	}
	purchased, err := validateExactDecimal(req.PurchasedUSDT.String(), 10, 4, true, "入池 USDT")
	if err != nil {
		return store.OfframpCostPeriodInput{}, err
	}
	var manualCost *string
	if req.ManualOutCost != nil && req.ManualOutCost.String() != "" {
		v, err := validateExactDecimal(req.ManualOutCost.String(), 8, 6, false, "手动转出成本")
		if err != nil {
			return store.OfframpCostPeriodInput{}, err
		}
		manualCost = &v
	}
	return store.OfframpCostPeriodInput{
		PeriodCode:    code,
		InvestedCNY:   invested,
		PurchasedUSDT: purchased,
		ManualOutCost: manualCost,
		Note:          domain.CleanText(req.Note),
	}, nil
}

// --- Batches ---

type SaveOfframpBatchRequest struct {
	BatchCode         string                  `json:"batchCode"`
	WithdrawalDate    string                  `json:"withdrawalDate"`
	RouteSource       string                  `json:"routeSource"`
	RouteType         string                  `json:"routeType"`
	RecordStatus      string                  `json:"recordStatus"`
	Platform          string                  `json:"platform"`
	StartUSDT         domain.FlexibleDecimal  `json:"startUsdt"`
	CostPeriodCode    string                  `json:"costPeriodCode"`
	KrakenCurrency    *string                 `json:"krakenCurrency"`
	KrakenGrossAmount *domain.FlexibleDecimal `json:"krakenGrossAmount"`
	KrakenTradeFee    *domain.FlexibleDecimal `json:"krakenTradeFee"`
	KrakenWithdrawFee *domain.FlexibleDecimal `json:"krakenWithdrawFee"`
	WiseDepositAmount *domain.FlexibleDecimal `json:"wiseDepositAmount"`
	WiseArrivalAmount *domain.FlexibleDecimal `json:"wiseArrivalAmount"`
	WiseFee           *domain.FlexibleDecimal `json:"wiseFee"`
	EffectivePoolDate *string                 `json:"effectivePoolDate"`
	Note              string                  `json:"note"`
}

func (s *Service) CreateOfframpBatch(ctx context.Context, req SaveOfframpBatchRequest) (domain.OfframpBatch, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpBatch{}, err
	}
	in, err := validateBatchInput(req, "")
	if err != nil {
		return domain.OfframpBatch{}, err
	}
	created, err := s.store.CreateOfframpBatch(ctx, in)
	if err != nil {
		return domain.OfframpBatch{}, err
	}
	s.recordOperationLog(ctx, "offramp_batch.create", "offramp", &created.ID,
		fmt.Sprintf("新增出金批次「%s」（%s USDT）", created.BatchCode, created.StartUSDT),
		map[string]any{"batchCode": created.BatchCode, "routeSource": created.RouteSource, "recordStatus": created.RecordStatus})
	return created, nil
}

func (s *Service) UpdateOfframpBatch(ctx context.Context, id int64, req SaveOfframpBatchRequest) (domain.OfframpBatch, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpBatch{}, err
	}
	existing, err := s.store.GetOfframpBatchByID(ctx, id)
	if err != nil {
		return domain.OfframpBatch{}, err
	}
	in, err := validateBatchInput(req, existing.KrakenCurrency)
	if err != nil {
		return domain.OfframpBatch{}, err
	}
	updated, err := s.store.UpdateOfframpBatch(ctx, id, in)
	if err != nil {
		return domain.OfframpBatch{}, err
	}
	s.recordOperationLog(ctx, "offramp_batch.update", "offramp", &updated.ID,
		fmt.Sprintf("更新出金批次「%s」", updated.BatchCode),
		map[string]any{"batchCode": updated.BatchCode, "recordStatus": updated.RecordStatus})
	return updated, nil
}

func (s *Service) DeleteOfframpBatch(ctx context.Context, id int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	deleted, err := s.store.DeleteOfframpBatch(ctx, id)
	if err != nil {
		return err
	}
	s.recordOperationLog(ctx, "offramp_batch.delete", "offramp", &id,
		fmt.Sprintf("删除出金批次「%s」", deleted.BatchCode),
		map[string]any{"batchCode": deleted.BatchCode})
	return nil
}

func validateBatchInput(req SaveOfframpBatchRequest, defaultKrakenCurrency string) (store.OfframpBatchInput, error) {
	batchCode := domain.CleanText(req.BatchCode)
	if batchCode == "" {
		return store.OfframpBatchInput{}, fmt.Errorf("%w: 出金批次号不能为空", domain.ErrBadRequest)
	}
	wDate, err := validateDateOnly(req.WithdrawalDate, "出金日期")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	routeSource := domain.CleanText(req.RouteSource)
	if routeSource == "" {
		return store.OfframpBatchInput{}, fmt.Errorf("%w: 请选择路线来源", domain.ErrBadRequest)
	}
	routeType, err := parseRouteType(req.RouteType)
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	recordStatus, err := parseRecordStatus(req.RecordStatus)
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	startUSDT, err := validateExactDecimal(req.StartUSDT.String(), 10, 4, false, "起始 USDT")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	costPeriod := normalizeCostPeriodCode(req.CostPeriodCode)
	if costPeriod == "" {
		return store.OfframpBatchInput{}, fmt.Errorf("%w: 请选择关联成本期次", domain.ErrBadRequest)
	}
	if !costPeriodCodePattern.MatchString(costPeriod) {
		return store.OfframpBatchInput{}, fmt.Errorf("%w: 关联成本期次格式须为 COST-YYYYMM（如 COST-202612）", domain.ErrBadRequest)
	}

	optDec := func(v *domain.FlexibleDecimal, maxIntDigits int, scale int, label string) (*string, error) {
		if v == nil || v.String() == "" {
			return nil, nil
		}
		res, err := validateExactDecimal(v.String(), maxIntDigits, scale, true, label)
		if err != nil {
			return nil, err
		}
		return &res, nil
	}

	kGross, err := optDec(req.KrakenGrossAmount, 10, 4, "Kraken 成交额")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	kTrade, err := optDec(req.KrakenTradeFee, 10, 4, "Kraken 交易费")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	kWithdraw, err := optDec(req.KrakenWithdrawFee, 10, 4, "Kraken 提现费")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	wDep, err := optDec(req.WiseDepositAmount, 10, 4, "Wise 入金金额")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	wArr, err := optDec(req.WiseArrivalAmount, 10, 4, "Wise 到账金额")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	wFee, err := optDec(req.WiseFee, 10, 4, "Wise 手续费")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}

	var effPoolDate *string
	if req.EffectivePoolDate != nil && domain.CleanText(*req.EffectivePoolDate) != "" {
		d, err := validateDateOnly(*req.EffectivePoolDate, "实际入池日")
		if err != nil {
			return store.OfframpBatchInput{}, err
		}
		effPoolDate = &d
	}

	krakenCur := strings.ToUpper(domain.CleanText(defaultKrakenCurrency))
	if req.KrakenCurrency != nil {
		krakenCur = strings.ToUpper(domain.CleanText(*req.KrakenCurrency))
	}

	return store.OfframpBatchInput{
		BatchCode:         batchCode,
		WithdrawalDate:    wDate,
		RouteSource:       routeSource,
		RouteType:         routeType,
		RecordStatus:      recordStatus,
		Platform:          domain.CleanText(req.Platform),
		StartUSDT:         startUSDT,
		CostPeriodCode:    costPeriod,
		KrakenCurrency:    krakenCur,
		KrakenGrossAmount: kGross,
		KrakenTradeFee:    kTrade,
		KrakenWithdrawFee: kWithdraw,
		WiseDepositAmount: wDep,
		WiseArrivalAmount: wArr,
		WiseFee:           wFee,
		EffectivePoolDate: effPoolDate,
		Note:              domain.CleanText(req.Note),
	}, nil
}

func normalizeCostPeriodCode(raw string) string {
	code := strings.ToUpper(domain.CleanText(raw))
	if len(code) == 7 && code[4] == '-' {
		return "COST-" + code[:4] + code[5:7]
	}
	return code
}
