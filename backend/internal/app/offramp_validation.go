package app

import (
	"fmt"
	"math/big"
	"strings"
	"time"

	"kakeibo/backend/internal/domain"
)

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

func validateExactDecimal(raw string, maxIntDigits int, maxScale int, allowZero bool, label string) (string, error) {
	cleaned := domain.CleanText(raw)
	if cleaned == "" {
		return "", fmt.Errorf("%w: %s不能为空", domain.ErrBadRequest, label)
	}
	r, err := domain.ParseStrictDecimalRat(cleaned)
	if err != nil {
		return "", fmt.Errorf("%w: %s格式无效（请检查数字与千分位分隔符）", domain.ErrBadRequest, label)
	}
	if r.Sign() < 0 {
		return "", fmt.Errorf("%w: %s不能为负数", domain.ErrBadRequest, label)
	}
	if !allowZero && r.Sign() == 0 {
		return "", fmt.Errorf("%w: %s必须大于 0", domain.ErrBadRequest, label)
	}
	if !domain.WithinMaxIntDigits(r, maxIntDigits) {
		return "", fmt.Errorf("%w: %s超出数值上限（整数位最多 %d 位）", domain.ErrBadRequest, label, maxIntDigits)
	}
	if !domain.HasMaxDecimals(r, maxScale) {
		return "", fmt.Errorf("%w: %s最多保留 %d 位小数", domain.ErrBadRequest, label, maxScale)
	}
	return domain.FormatRatFixed(r, maxScale), nil
}

func validateOptionalDecimal(v *domain.FlexibleDecimal, maxIntDigits, scale int, allowZero bool, label string) (*string, error) {
	if v == nil || v.String() == "" {
		return nil, nil
	}
	res, err := validateExactDecimal(v.String(), maxIntDigits, scale, allowZero, label)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func validatePaymentFee(v *domain.FlexibleDecimal) (string, error) {
	if v == nil || v.String() == "" {
		return "0.00", nil
	}
	return validateExactDecimal(v.String(), 12, 2, true, "支付手续费 CNY")
}

func validateLockedRate(v *domain.FlexibleDecimal) (*string, error) {
	if v == nil || v.String() == "" {
		return nil, nil
	}
	rate, err := validateCashbackRate(v.String())
	if err != nil {
		return nil, err
	}
	return &rate, nil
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
	return domain.FormatRatFixed(r, 6), nil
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
