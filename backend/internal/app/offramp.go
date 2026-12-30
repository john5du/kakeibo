package app

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
	"kakeibo/backend/internal/store"
)

var costPeriodCodePattern = regexp.MustCompile(`^COST-[0-9]{4}(0[1-9]|1[0-2])$`)

// --- Workspace & Ledger Sync ---

func (s *Service) GetOfframpWorkspace(ctx context.Context) (domain.OfframpWorkspace, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpWorkspace{}, err
	}
	raw, err := s.store.LoadOfframpRawData(ctx)
	if err != nil {
		return domain.OfframpWorkspace{}, err
	}
	return domain.ComputeOfframpWorkspace(raw), nil
}

type OfframpLedgerSyncQuery struct {
	ChannelCode  string
	AccountID    int64
	Currency     string
	Period       string // YYYY-MM (optional if StartDate & EndDate provided)
	StartDate    string // YYYY-MM-DD (inclusive)
	EndDate      string // YYYY-MM-DD (inclusive)
	IncludeTrips bool
}

func (s *Service) PreviewOfframpLedgerSync(ctx context.Context, q OfframpLedgerSyncQuery) (domain.OfframpLedgerSyncPreview, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpLedgerSyncPreview{}, err
	}
	loc := s.Location()

	channelCode := domain.CleanText(q.ChannelCode)
	var (
		accountID          int64
		accountName        string
		expectedCurrencies []string
		channelRules       []domain.OfframpCashbackRule
		foreignScale       = 2
	)

	var queryCurrencies []string
	if rawCur := domain.CleanText(q.Currency); rawCur != "" {
		parsed, err := domain.ValidateEquivalentCurrencies(strings.Split(rawCur, ","))
		if err != nil {
			return domain.OfframpLedgerSyncPreview{}, err
		}
		queryCurrencies = parsed
	}

	if channelCode != "" {
		ch, err := s.store.GetOfframpChannelByCode(ctx, channelCode)
		if err != nil {
			return domain.OfframpLedgerSyncPreview{}, err
		}
		if ch.UsageScope == domain.OfframpScopeUSDT {
			foreignScale = 3
		}
		chSync, err := domain.ValidateEquivalentCurrencies(strings.Split(ch.SyncCurrencies, ","))
		if err != nil {
			return domain.OfframpLedgerSyncPreview{}, err
		}
		expectedCurrencies = chSync
		if len(expectedCurrencies) == 0 && strings.TrimSpace(ch.Currency) != "" {
			expectedCurrencies = []string{strings.ToUpper(strings.TrimSpace(ch.Currency))}
		}
		if len(queryCurrencies) > 0 {
			if _, err := domain.ValidateEquivalentCurrencies(append(append([]string(nil), expectedCurrencies...), queryCurrencies...)); err != nil {
				return domain.OfframpLedgerSyncPreview{}, err
			}
			expectedCurrencies = queryCurrencies
		}
		rules, err := s.store.ListOfframpCashbackRulesByChannel(ctx, ch.Code)
		if err != nil {
			return domain.OfframpLedgerSyncPreview{}, err
		}
		channelRules = rules
		if q.AccountID > 0 {
			accountID = q.AccountID
		} else if ch.AccountID != nil {
			accountID = *ch.AccountID
		}
	} else if q.AccountID > 0 {
		accountID = q.AccountID
		if len(queryCurrencies) > 0 {
			expectedCurrencies = queryCurrencies
			if domain.OfframpCurrencyGroup(queryCurrencies[0]) == "USD_STABLE" {
				foreignScale = 3
			} else {
				foreignScale = 4
			}
		}
	}

	if accountID <= 0 {
		return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("%w: 请先在「返现与规则」中为该渠道绑定对应记账账户，或手动选择一个账户", domain.ErrBadRequest)
	}
	acc, err := s.store.GetAccountByID(ctx, accountID)
	if err != nil {
		return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("%w: 绑定的记账账户不存在", domain.ErrBadRequest)
	}
	accountName = acc.Name
	if len(expectedCurrencies) == 0 {
		defCur := strings.ToUpper(strings.TrimSpace(acc.DefaultCurrency))
		if defCur != "" && defCur != "CNY" {
			expectedCurrencies = []string{defCur}
			if domain.OfframpCurrencyGroup(defCur) == "USD_STABLE" {
				foreignScale = 3
			}
		}
	}

	var startDateStr, endDateStr string
	var startLocal, endLocal time.Time
	isWholeMonthQuery := false

	periodClean := domain.CleanText(q.Period)
	startClean := domain.CleanText(q.StartDate)
	endClean := domain.CleanText(q.EndDate)

	if startClean != "" && endClean != "" {
		st, err1 := time.ParseInLocation("2006-01-02", startClean, loc)
		et, err2 := time.ParseInLocation("2006-01-02", endClean, loc)
		if err1 != nil || err2 != nil {
			return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("%w: 日期格式须为 YYYY-MM-DD", domain.ErrBadRequest)
		}
		if et.Before(st) {
			return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("%w: 结束日期不能早于开始日期", domain.ErrBadRequest)
		}
		startDateStr = startClean
		endDateStr = endClean
		startLocal = st
		endLocal = et.AddDate(0, 0, 1)
	} else if periodClean != "" {
		if len(periodClean) == 7 {
			t, err := time.ParseInLocation("2006-01", periodClean, loc)
			if err != nil {
				return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("%w: 月份格式须为 YYYY-MM", domain.ErrBadRequest)
			}
			startLocal = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
			endLocal = startLocal.AddDate(0, 1, 0)
			startDateStr = startLocal.Format("2006-01-02")
			endDateStr = endLocal.AddDate(0, 0, -1).Format("2006-01-02")
			isWholeMonthQuery = true
		} else if len(periodClean) == 10 {
			t, err := time.ParseInLocation("2006-01-02", periodClean, loc)
			if err != nil {
				return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("%w: 日期格式须为 YYYY-MM-DD", domain.ErrBadRequest)
			}
			startLocal = t
			endLocal = t.AddDate(0, 0, 1)
			startDateStr = periodClean
			endDateStr = periodClean
		} else {
			return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("%w: 期间格式须为 YYYY-MM 或 YYYY-MM-DD", domain.ErrBadRequest)
		}
	} else {
		return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("%w: 请提供月份 (period) 或日期区间 (startDate/endDate)", domain.ErrBadRequest)
	}

	return s.store.PreviewOfframpLedgerSync(ctx, store.OfframpLedgerSyncParams{
		ChannelCode:        channelCode,
		AccountID:          accountID,
		AccountName:        accountName,
		StartTime:          startLocal,
		EndTime:            endLocal,
		StartDate:          startDateStr,
		EndDate:            endDateStr,
		Location:           loc,
		IncludeTrips:       q.IncludeTrips,
		IsWholeMonthQuery:  isWholeMonthQuery,
		ExpectedCurrencies: expectedCurrencies,
		CashbackRules:      channelRules,
		ForeignMaxScale:    foreignScale,
	})
}

// --- Settings ---

type UpdateOfframpSettingsRequest struct {
	MonthlyFXLossAllowanceCNY domain.FlexibleDecimal `json:"monthlyFxLossAllowanceCny"`
}

func (s *Service) UpdateOfframpSettings(ctx context.Context, req UpdateOfframpSettingsRequest) (domain.OfframpSettings, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpSettings{}, err
	}
	val, err := validateExactDecimal(req.MonthlyFXLossAllowanceCNY.String(), 2, true, false, "每月汇损额度")
	if err != nil {
		return domain.OfframpSettings{}, err
	}
	updated, err := s.store.UpdateOfframpSettings(ctx, val)
	if err != nil {
		return domain.OfframpSettings{}, err
	}
	s.recordOperationLog(
		ctx,
		"offramp_settings.update",
		"offramp",
		int64Ptr(1),
		fmt.Sprintf("更新出金每月汇损额度为 ¥%s", updated.MonthlyFXLossAllowanceCNY),
		map[string]any{"monthlyFxLossAllowanceCny": updated.MonthlyFXLossAllowanceCNY},
	)
	return updated, nil
}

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
	in, err := s.validateChannelInput(ctx, req, 100, true)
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
	in, err := s.validateChannelInput(ctx, req, existing.SortOrder, existing.IsActive)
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

func (s *Service) validateChannelInput(ctx context.Context, req SaveOfframpChannelRequest, defaultSort int, defaultActive bool) (store.OfframpChannelInput, error) {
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
	code := strings.ToUpper(domain.CleanText(req.PeriodCode))
	// Accept YYYY-MM shorthand and normalize to COST-YYYYMM
	if len(code) == 7 && code[4] == '-' {
		code = "COST-" + code[:4] + code[5:7]
	}
	if !costPeriodCodePattern.MatchString(code) {
		return store.OfframpCostPeriodInput{}, fmt.Errorf("%w: 成本期次格式须为 COST-YYYYMM（如 COST-202612）", domain.ErrBadRequest)
	}
	invested, err := validateExactDecimal(req.InvestedCNY.String(), 2, true, false, "投入 CNY")
	if err != nil {
		return store.OfframpCostPeriodInput{}, err
	}
	purchased, err := validateExactDecimal(req.PurchasedUSDT.String(), 4, true, false, "入池 USDT")
	if err != nil {
		return store.OfframpCostPeriodInput{}, err
	}
	var manualCost *string
	if req.ManualOutCost != nil && req.ManualOutCost.String() != "" {
		v, err := validateExactDecimal(req.ManualOutCost.String(), 6, false, false, "手动转出成本")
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
	startUSDT, err := validateExactDecimal(req.StartUSDT.String(), 4, false, false, "起始 USDT")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	costPeriod := strings.ToUpper(domain.CleanText(req.CostPeriodCode))
	if len(costPeriod) == 7 && costPeriod[4] == '-' {
		costPeriod = "COST-" + costPeriod[:4] + costPeriod[5:7]
	}
	if costPeriod == "" {
		return store.OfframpBatchInput{}, fmt.Errorf("%w: 请选择关联成本期次", domain.ErrBadRequest)
	}

	optDec := func(v *domain.FlexibleDecimal, scale int, label string) (*string, error) {
		if v == nil || v.String() == "" {
			return nil, nil
		}
		res, err := validateExactDecimal(v.String(), scale, true, false, label)
		if err != nil {
			return nil, err
		}
		return &res, nil
	}

	kGross, err := optDec(req.KrakenGrossAmount, 4, "Kraken 成交额")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	kTrade, err := optDec(req.KrakenTradeFee, 4, "Kraken 交易费")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	kWithdraw, err := optDec(req.KrakenWithdrawFee, 4, "Kraken 提现费")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	wDep, err := optDec(req.WiseDepositAmount, 4, "Wise 入金金额")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	wArr, err := optDec(req.WiseArrivalAmount, 4, "Wise 到账金额")
	if err != nil {
		return store.OfframpBatchInput{}, err
	}
	wFee, err := optDec(req.WiseFee, 4, "Wise 手续费")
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

// --- HKD Usages ---

type SaveOfframpHKDUsageRequest struct {
	SeqNo              *int                             `json:"seqNo"`
	EntryMode          string                           `json:"entryMode"`
	PeriodInput        string                           `json:"periodInput"`
	UsageType          string                           `json:"usageType"`
	ChannelCode        string                           `json:"channelCode"`
	UsedHKD            *domain.FlexibleDecimal          `json:"usedHkd"`
	SpendCNY           *domain.FlexibleDecimal          `json:"spendCny"`
	FXReceivedCNY      *domain.FlexibleDecimal          `json:"fxReceivedCny"`
	LockedCashbackRate *domain.FlexibleDecimal          `json:"lockedCashbackRate"`
	PinnedBatchCode    string                           `json:"pinnedBatchCode"`
	PinnedSplits       []domain.OfframpImportPinnedSplit `json:"pinnedSplits"`
	LedgerTxCount      *int                             `json:"ledgerTxCount"`
	MarkLedgerSynced   bool                             `json:"markLedgerSynced"`
	Note               string                           `json:"note"`
	AuditNote          string                           `json:"auditNote"`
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

	optPosDec := func(v *domain.FlexibleDecimal, scale int, label string) (*string, error) {
		if v == nil || v.String() == "" {
			return nil, nil
		}
		res, err := validateExactDecimal(v.String(), scale, false, false, label)
		if err != nil {
			return nil, err
		}
		return &res, nil
	}

	usedHKD, err := optPosDec(req.UsedHKD, 2, "使用 HKD")
	if err != nil {
		return store.OfframpHKDUsageInput{}, err
	}
	spendCNY, err := optPosDec(req.SpendCNY, 2, "消费 CNY")
	if err != nil {
		return store.OfframpHKDUsageInput{}, err
	}
	fxCNY, err := optPosDec(req.FXReceivedCNY, 2, "换汇 CNY 到账")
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
		amt, err := validateExactDecimal(sp.AllocatedHKD.String(), 2, false, false, "分摊 HKD")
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
	GrossUSDC          domain.FlexibleDecimal  `json:"grossUsdc"`
	LockedCashbackRate *domain.FlexibleDecimal `json:"lockedCashbackRate"`
	LedgerTxCount      *int                    `json:"ledgerTxCount"`
	MarkLedgerSynced   bool                    `json:"markLedgerSynced"`
	Note               string                  `json:"note"`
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
		channelCode = "ether.fi"
	}
	spendCNY, err := validateExactDecimal(req.SpendCNY.String(), 2, false, false, "消费 CNY")
	if err != nil {
		return store.OfframpUSDTUsageInput{}, err
	}
	grossUSDC, err := validateExactDecimal(req.GrossUSDC.String(), 3, false, false, "扣除 USDC")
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
		ch = "ether.fi"
	}
	rDate, err := validateDateOnly(req.ReconcileDate, "核对日期")
	if err != nil {
		return store.OfframpReconciliationInput{}, err
	}
	appTotal, err := validateExactDecimal(req.AppTotalCashbackUSD.String(), 2, true, false, "App 累计返现(USD)")
	if err != nil {
		return store.OfframpReconciliationInput{}, err
	}
	redeemed, err := validateExactDecimal(req.RedeemedUSDC.String(), 2, true, false, "累计兑换实得 USDC")
	if err != nil {
		return store.OfframpReconciliationInput{}, err
	}
	unredeemed, err := validateExactDecimal(req.UnredeemedUSD.String(), 2, true, false, "未兑换折合金额(USD)")
	if err != nil {
		return store.OfframpReconciliationInput{}, err
	}
	var tokenQty *string
	if req.RedeemedTokenQty != nil && req.RedeemedTokenQty.String() != "" {
		t, err := validateExactDecimal(req.RedeemedTokenQty.String(), 4, true, false, "累计已兑换代币数量")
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

// --- Bulk Import ---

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
		for k, rawVal := range req.ExpectedOverview {
			key := domain.CleanText(k)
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
		v, err := validateExactDecimal(req.MonthlyFXLossAllowanceCNY.String(), 2, true, false, "每月汇损额度")
		if err != nil {
			return domain.OfframpImportResult{}, err
		}
		payload.MonthlyFXLossAllowanceCNY = &v
	}

	for _, ch := range req.Channels {
		scope := domain.OfframpUsageScope(strings.ToLower(domain.CleanText(ch.UsageScope)))
		if scope != domain.OfframpScopeHKD && scope != domain.OfframpScopeUSDT {
			return domain.OfframpImportResult{}, fmt.Errorf("%w: 渠道 %q 的 usageScope 无效", domain.ErrBadRequest, ch.Code)
		}
		cur, syncCur, err := validateChannelCurrencies(scope, ch.Currency, ch.SyncCurrencies)
		if err != nil {
			return domain.OfframpImportResult{}, fmt.Errorf("渠道 %q: %w", ch.Code, err)
		}
		name := domain.CleanText(ch.Name)
		if name == "" {
			name = domain.CleanText(ch.Code)
		}
		payload.Channels = append(payload.Channels, store.OfframpChannelImportItem{
			Code:           domain.CleanText(ch.Code),
			Name:           name,
			UsageScope:     scope,
			Currency:       cur,
			SyncCurrencies: syncCur,
			AccountName:    domain.CleanText(ch.AccountName),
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

// --- Parsing & Validation Helpers ---

func validateDateOnly(raw string, label string) (string, error) {
	cleaned := domain.CleanText(raw)
	if len(cleaned) != 10 {
		return "", fmt.Errorf("%w: %s格式须为 YYYY-MM-DD", domain.ErrBadRequest, label)
	}
	t, err := time.Parse("2006-01-02", cleaned)
	if err != nil || t.Format("2006-01-02") != cleaned {
		return "", fmt.Errorf("%w: %s不是有效日期", domain.ErrBadRequest, label)
	}
	return cleaned, nil
}

func validateExactDecimal(raw string, maxScale int, allowZero bool, allowNegative bool, label string) (string, error) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return "", fmt.Errorf("%w: %s不能为空", domain.ErrBadRequest, label)
	}
	r, err := domain.ParseStrictDecimalRat(cleaned)
	if err != nil {
		return "", fmt.Errorf("%w: %s格式无效（请检查数字与千分位分隔符）", domain.ErrBadRequest, label)
	}
	if !allowNegative && r.Sign() < 0 {
		return "", fmt.Errorf("%w: %s不能为负数", domain.ErrBadRequest, label)
	}
	if !allowZero && r.Sign() == 0 {
		return "", fmt.Errorf("%w: %s必须大于 0", domain.ErrBadRequest, label)
	}

	// Verify decimal places <= maxScale by checking exact scale multiplication.
	factor := big.NewInt(1)
	ten := big.NewInt(10)
	for i := 0; i < maxScale; i++ {
		factor.Mul(factor, ten)
	}
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(factor))
	if !scaled.IsInt() {
		return "", fmt.Errorf("%w: %s最多保留 %d 位小数", domain.ErrBadRequest, label, maxScale)
	}
	return formatExactRat(r, maxScale), nil
}

func validateCashbackRate(raw string) (string, error) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return "", fmt.Errorf("%w: 返现率不能为空", domain.ErrBadRequest)
	}
	isPct := strings.HasSuffix(cleaned, "%")
	if isPct {
		cleaned = strings.TrimSpace(strings.TrimSuffix(cleaned, "%"))
	}
	r, err := domain.ParseStrictDecimalRat(cleaned)
	if err != nil {
		return "", fmt.Errorf("%w: 返现率格式无效", domain.ErrBadRequest)
	}
	if isPct {
		r = new(big.Rat).Quo(r, big.NewRat(100, 1))
	}
	if r.Sign() < 0 || r.Cmp(big.NewRat(1, 1)) >= 0 {
		return "", fmt.Errorf("%w: 返现率必须在 [0, 1) 区间内（如 0.015 或 1.5%%）", domain.ErrBadRequest)
	}
	return formatExactRat(r, 6), nil
}

func formatExactRat(r *big.Rat, maxScale int) string {
	neg := r.Sign() < 0
	abs := new(big.Rat).Abs(r)
	factor := big.NewInt(1)
	ten := big.NewInt(10)
	for i := 0; i < maxScale; i++ {
		factor.Mul(factor, ten)
	}
	num := new(big.Int).Mul(abs.Num(), factor)
	q, rem := new(big.Int).QuoRem(num, abs.Denom(), new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(abs.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	intPart, fracPart := new(big.Int).QuoRem(q, factor, new(big.Int))
	sign := ""
	if neg && q.Sign() != 0 {
		sign = "-"
	}
	frac := fracPart.String()
	if len(frac) < maxScale {
		frac = strings.Repeat("0", maxScale-len(frac)) + frac
	}
	return fmt.Sprintf("%s%s.%s", sign, intPart.String(), frac)
}

func parseRouteType(raw string) (domain.OfframpRouteType, error) {
	switch strings.ToLower(domain.CleanText(raw)) {
	case "to_hkd", "先到hkd":
		return domain.OfframpRouteToHKD, nil
	case "direct_cny", "直出cny":
		return domain.OfframpRouteDirectCNY, nil
	case "direct_card_cny", "直刷cny":
		return domain.OfframpRouteDirectCardCNY, nil
	default:
		return "", fmt.Errorf("%w: 无效的路线类型 %q", domain.ErrBadRequest, raw)
	}
}

func parseRecordStatus(raw string) (domain.OfframpRecordStatus, error) {
	switch strings.ToLower(domain.CleanText(raw)) {
	case "completed", "已完成":
		return domain.OfframpStatusCompleted, nil
	case "hkd_only", "只到hkd":
		return domain.OfframpStatusHKDOnly, nil
	case "in_transit", "在途":
		return domain.OfframpStatusInTransit, nil
	case "void", "作废":
		return domain.OfframpStatusVoid, nil
	default:
		return "", fmt.Errorf("%w: 无效的记录状态 %q", domain.ErrBadRequest, raw)
	}
}

func parseHKDEntryMode(raw string) (domain.OfframpHKDEntryMode, error) {
	switch strings.ToLower(domain.CleanText(raw)) {
	case "", "auto", "自动":
		return domain.OfframpEntryAuto, nil
	case "pinned", "原批次":
		return domain.OfframpEntryPinned, nil
	case "pending_audit", "待核":
		return domain.OfframpEntryPendingAudit, nil
	case "excluded", "不计入":
		return domain.OfframpEntryExcluded, nil
	default:
		return "", fmt.Errorf("%w: 无效的入账方式 %q", domain.ErrBadRequest, raw)
	}
}

func parseHKDUsageType(raw string) (domain.OfframpHKDUsageType, error) {
	switch strings.ToLower(domain.CleanText(raw)) {
	case "card_spend", "刷卡消费":
		return domain.OfframpHKDCardSpend, nil
	case "fx_to_cny", "换成cny":
		return domain.OfframpHKDFXToCNY, nil
	case "planned_fx", "计划换汇":
		return domain.OfframpHKDPlannedFX, nil
	default:
		return "", fmt.Errorf("%w: 无效的 HKD 去向类型 %q", domain.ErrBadRequest, raw)
	}
}

func normalizeHKDChannelAlias(raw string) string {
	switch raw {
	case "汇丰":
		return "HSBC"
	case "中银香港":
		return "BOCHK"
	default:
		return raw
	}
}

func validateChannelCurrencies(scope domain.OfframpUsageScope, rawCurrency string, rawSync string) (string, string, error) {
	cur := strings.ToUpper(domain.CleanText(rawCurrency))
	if cur == "" {
		if scope == domain.OfframpScopeHKD {
			cur = "HKD"
		} else {
			cur = "USDC"
		}
	}

	syncList, err := domain.ValidateEquivalentCurrencies(strings.Split(rawSync, ","))
	if err != nil {
		return "", "", err
	}

	switch scope {
	case domain.OfframpScopeHKD:
		if cur != "HKD" {
			return "", "", fmt.Errorf("%w: HKD 消费池渠道的结算币种必须为 HKD", domain.ErrBadRequest)
		}
		if len(syncList) == 0 {
			syncList = []string{"HKD"}
		}
		for _, c := range syncList {
			if c != "HKD" {
				return "", "", fmt.Errorf("%w: HKD 消费池渠道的匹配币种仅支持 HKD（不支持 %s）", domain.ErrBadRequest, c)
			}
		}
	case domain.OfframpScopeUSDT:
		if domain.OfframpCurrencyGroup(cur) != "USD_STABLE" {
			return "", "", fmt.Errorf("%w: USDT/USDC 直刷渠道的结算币种仅支持 USD、USDC 或 USDT", domain.ErrBadRequest)
		}
		if len(syncList) == 0 {
			syncList = []string{"USD", "USDC", "USDT"}
		}
		for _, c := range syncList {
			if domain.OfframpCurrencyGroup(c) != "USD_STABLE" {
				return "", "", fmt.Errorf("%w: USDT/USDC 直刷渠道的匹配币种仅支持等值美元/稳定币（USD, USDC, USDT），不支持 %s", domain.ErrBadRequest, c)
			}
		}
	default:
		return "", "", fmt.Errorf("%w: usageScope 必须为 hkd 或 usdt", domain.ErrBadRequest)
	}

	return cur, strings.Join(syncList, ","), nil
}
