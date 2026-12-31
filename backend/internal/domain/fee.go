package domain

import (
	"fmt"
	"math/big"
	"strings"
)

const (
	// FeeRateScale matches NUMERIC(8, 6): 1.000000 == 1_000_000.
	FeeRateScale int64 = 1_000_000
)

// ParseFeeRateScaled parses a fee rate expressed either as a decimal fraction
// (e.g. "0.03") or percentage (e.g. "3%", "1.5%") into exact millionths in
// [0, 999999], never routing through float64.
func ParseFeeRateScaled(raw string) (int64, error) {
	cleaned := CleanText(raw)
	if cleaned == "" {
		return 0, nil
	}
	isPct := strings.HasSuffix(cleaned, "%")
	if isPct {
		cleaned = strings.TrimSpace(strings.TrimSuffix(cleaned, "%"))
	}
	r, err := ParseStrictDecimalRat(cleaned)
	if err != nil {
		return 0, fmt.Errorf("%w: 手续费比例格式无效", ErrBadRequest)
	}
	if isPct {
		r = new(big.Rat).Quo(r, big.NewRat(100, 1))
	}
	if r.Sign() < 0 || r.Cmp(big.NewRat(1, 1)) >= 0 {
		return 0, fmt.Errorf("%w: 手续费比例必须在 [0, 100%%) 区间内（如 3%% 或 0.03）", ErrBadRequest)
	}
	scaled := new(big.Rat).Mul(r, big.NewRat(FeeRateScale, 1))
	if !scaled.IsInt() {
		return 0, fmt.Errorf("%w: 手续费比例最多保留 4 位百分数小数（或 6 位小数）", ErrBadRequest)
	}
	return scaled.Num().Int64(), nil
}

// FormatFeeRateScaled formats exact millionths as a canonical 6-decimal string
// matching NUMERIC(8, 6) (e.g. 30000 -> "0.030000").
func FormatFeeRateScaled(scaled int64) string {
	if scaled <= 0 {
		return "0.000000"
	}
	if scaled >= FeeRateScale {
		scaled = FeeRateScale - 1
	}
	return fmt.Sprintf("0.%06d", scaled)
}

// FormatFeeRatePercent formats a stored decimal fee rate (e.g. "0.030000")
// into a compact percentage label (e.g. "3%", "1.5%").
func FormatFeeRatePercent(raw string) string {
	scaled, err := ParseFeeRateScaled(raw)
	if err != nil || scaled <= 0 {
		return "0%"
	}
	// scaled is rate * 1_000_000 == percent * 10_000.
	whole := scaled / 10_000
	frac := scaled % 10_000
	if frac == 0 {
		return fmt.Sprintf("%d%%", whole)
	}
	fracStr := strings.TrimRight(fmt.Sprintf("%04d", frac), "0")
	return fmt.Sprintf("%d.%s%%", whole, fracStr)
}

func ParseAccountFeeConfig(enabled bool, rateRaw string, thresholdRaw string) (string, string, error) {
	rateScaled, err := ParseFeeRateScaled(rateRaw)
	if err != nil {
		return "", "", err
	}
	if enabled && rateScaled <= 0 {
		return "", "", fmt.Errorf("%w: 启用手续费时，手续费比例必须大于 0", ErrBadRequest)
	}
	var thresholdCents int64
	if cleaned := CleanText(thresholdRaw); cleaned != "" {
		thresholdCents, err = ParseCNYCents(cleaned)
		if err != nil || thresholdCents < 0 {
			return "", "", fmt.Errorf("%w: 手续费起收阈值必须为非负数字（最多 2 位小数）", ErrBadRequest)
		}
	}
	return FormatFeeRateScaled(rateScaled), FormatCNYCents(thresholdCents), nil
}

func ParseOptionalFee(raw string, dir Direction, amountCents int64) (string, error) {
	cleaned := CleanText(raw)
	if cleaned == "" {
		return "0.00", nil
	}
	feeCents, err := ParseCNYCents(cleaned)
	if err != nil || feeCents < 0 {
		return "", fmt.Errorf("%w: 手续费必须为非负数字（最多 2 位小数）", ErrBadRequest)
	}
	if feeCents > 0 {
		if dir != DirectionExpense {
			return "", fmt.Errorf("%w: 收入不支持设置手续费", ErrBadRequest)
		}
		if feeCents >= amountCents {
			return "", fmt.Errorf("%w: 手续费必须小于总金额", ErrBadRequest)
		}
	}
	return FormatCNYCents(feeCents), nil
}

// CalculateAccountFeeCents splits a total expense amount (in cents) into
// (feeCents, actualCents) using exact half-up reverse calculation:
//
//	actual = roundHalfUp(total / (1 + rate))
//	if actual > threshold -> fee = total - actual
//	else -> fee = 0, actual = total
//
// For example, total=908.46, rate=3%, threshold=200.00 yields
// actual=882.00 and fee=26.46 (882.00 * 1.03 = 908.46).
func CalculateAccountFeeCents(totalCents int64, feeEnabled bool, feeRateRaw string, feeThresholdRaw string) (feeCents int64, actualCents int64) {
	if !feeEnabled || totalCents <= 0 {
		return 0, totalCents
	}
	rateScaled, err := ParseFeeRateScaled(feeRateRaw)
	if err != nil || rateScaled <= 0 {
		return 0, totalCents
	}
	var thresholdCents int64
	if CleanText(feeThresholdRaw) != "" {
		thresholdCents, err = ParseCNYCents(feeThresholdRaw)
		if err != nil || thresholdCents < 0 {
			return 0, totalCents
		}
	}

	// Exact half-up integer division: floor((2 * total * S + D) / (2 * D))
	// where S = 1_000_000 and D = S + rateScaled.
	scale := big.NewInt(FeeRateScale)
	denom := big.NewInt(FeeRateScale + rateScaled)
	two := big.NewInt(2)

	num := new(big.Int).Mul(two, big.NewInt(totalCents))
	num.Mul(num, scale)
	num.Add(num, denom)

	twoDenom := new(big.Int).Mul(two, denom)
	actual := new(big.Int).Quo(num, twoDenom).Int64()

	if actual <= thresholdCents || actual <= 0 {
		return 0, totalCents
	}
	fee := totalCents - actual
	if fee <= 0 {
		return 0, totalCents
	}
	return fee, actual
}
