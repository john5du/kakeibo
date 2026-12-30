package app

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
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
		return domain.OfframpLedgerSyncPreview{}, fmt.Errorf("%w: 请先在「设置 → 出金设置」中为该渠道绑定对应记账账户，或手动选择一个账户", domain.ErrBadRequest)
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

	startDateStr, endDateStr, startLocal, endLocal, isWholeMonthQuery, err := parseLedgerSyncWindow(q.Period, q.StartDate, q.EndDate, loc)
	if err != nil {
		return domain.OfframpLedgerSyncPreview{}, err
	}

	rawRows, err := s.store.ListOfframpLedgerSyncRows(ctx, accountID, startLocal, endLocal, q.IncludeTrips, loc)
	if err != nil {
		return domain.OfframpLedgerSyncPreview{}, err
	}

	return domain.BuildOfframpLedgerSyncPreview(domain.OfframpLedgerSyncBuildInput{
		ChannelCode:        channelCode,
		AccountID:          accountID,
		AccountName:        accountName,
		StartDate:          startDateStr,
		EndDate:            endDateStr,
		IncludeTrips:       q.IncludeTrips,
		IsWholeMonthQuery:  isWholeMonthQuery,
		ExpectedCurrencies: expectedCurrencies,
		CashbackRules:      channelRules,
		ForeignMaxScale:    foreignScale,
		RawRows:            rawRows,
	})
}

func parseLedgerSyncWindow(period, startDate, endDate string, loc *time.Location) (string, string, time.Time, time.Time, bool, error) {
	periodClean := domain.CleanText(period)
	startClean := domain.CleanText(startDate)
	endClean := domain.CleanText(endDate)

	if startClean != "" && endClean != "" {
		st, err1 := time.ParseInLocation("2006-01-02", startClean, loc)
		et, err2 := time.ParseInLocation("2006-01-02", endClean, loc)
		if err1 != nil || err2 != nil {
			return "", "", time.Time{}, time.Time{}, false, fmt.Errorf("%w: 日期格式须为 YYYY-MM-DD", domain.ErrBadRequest)
		}
		if et.Before(st) {
			return "", "", time.Time{}, time.Time{}, false, fmt.Errorf("%w: 结束日期不能早于开始日期", domain.ErrBadRequest)
		}
		return startClean, endClean, st, et.AddDate(0, 0, 1), false, nil
	}
	if periodClean != "" {
		if len(periodClean) == 7 {
			t, err := time.ParseInLocation("2006-01", periodClean, loc)
			if err != nil {
				return "", "", time.Time{}, time.Time{}, false, fmt.Errorf("%w: 月份格式须为 YYYY-MM", domain.ErrBadRequest)
			}
			startLocal := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
			endLocal := startLocal.AddDate(0, 1, 0)
			return startLocal.Format("2006-01-02"), endLocal.AddDate(0, 0, -1).Format("2006-01-02"), startLocal, endLocal, true, nil
		}
		if len(periodClean) == 10 {
			t, err := time.ParseInLocation("2006-01-02", periodClean, loc)
			if err != nil {
				return "", "", time.Time{}, time.Time{}, false, fmt.Errorf("%w: 日期格式须为 YYYY-MM-DD", domain.ErrBadRequest)
			}
			return periodClean, periodClean, t, t.AddDate(0, 0, 1), false, nil
		}
		return "", "", time.Time{}, time.Time{}, false, fmt.Errorf("%w: 期间格式须为 YYYY-MM 或 YYYY-MM-DD", domain.ErrBadRequest)
	}
	return "", "", time.Time{}, time.Time{}, false, fmt.Errorf("%w: 请提供月份 (period) 或日期区间 (startDate/endDate)", domain.ErrBadRequest)
}

// --- Settings ---

type UpdateOfframpSettingsRequest struct {
	MonthlyFXLossAllowanceCNY domain.FlexibleDecimal `json:"monthlyFxLossAllowanceCny"`
}

func (s *Service) UpdateOfframpSettings(ctx context.Context, req UpdateOfframpSettingsRequest) (domain.OfframpSettings, error) {
	if err := s.requireStore(); err != nil {
		return domain.OfframpSettings{}, err
	}
	val, err := validateExactDecimal(req.MonthlyFXLossAllowanceCNY.String(), 10, 2, true, false, "每月汇损额度")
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
