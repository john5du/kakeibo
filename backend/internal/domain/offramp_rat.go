package domain

import (
	"fmt"
	"math/big"
	"strings"
)

var (
	ratZero       = big.NewRat(0, 1)
	ratOne        = big.NewRat(1, 1)
	ratHundred    = big.NewRat(100, 1)
	ratQtyEps     = big.NewRat(1, 100_000_000) // 1e-8
	ratCostEps    = big.NewRat(1, 1_000_000)   // 1e-6
	ratSplitMatch = big.NewRat(1, 1000)        // 0.001
)

func mustParseRat(s string) *big.Rat {
	r, ok := parseRatOpt(s)
	if !ok || r == nil {
		return new(big.Rat)
	}
	return r
}

func parseRatOpt(s string) (*big.Rat, bool) {
	cleaned := strings.TrimSpace(s)
	if cleaned == "" {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(cleaned)
	if !ok {
		return nil, false
	}
	return r, true
}

func parseRatPtr(p *string) (*big.Rat, bool) {
	if p == nil {
		return nil, false
	}
	return parseRatOpt(*p)
}

func ratAdd(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Add(a, b)
}

func ratSub(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Sub(a, b)
}

func ratMul(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Mul(a, b)
}

func ratDiv(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Quo(a, b)
}

func ratAbs(a *big.Rat) *big.Rat {
	return new(big.Rat).Abs(a)
}

func ratMin(a, b *big.Rat) *big.Rat {
	if a.Cmp(b) <= 0 {
		return new(big.Rat).Set(a)
	}
	return new(big.Rat).Set(b)
}

func ratMax(a, b *big.Rat) *big.Rat {
	if a.Cmp(b) >= 0 {
		return new(big.Rat).Set(a)
	}
	return new(big.Rat).Set(b)
}

func pow10Big(scale int) *big.Int {
	p := big.NewInt(1)
	ten := big.NewInt(10)
	for i := 0; i < scale; i++ {
		p.Mul(p, ten)
	}
	return p
}

// RoundRatHalfUp rounds r to the given decimal scale using standard half-away-from-zero
// rounding (matching Excel's ROUND function).
func RoundRatHalfUp(r *big.Rat, scale int) *big.Rat {
	if r == nil || r.Sign() == 0 {
		return new(big.Rat)
	}
	neg := r.Sign() < 0
	abs := ratAbs(r)
	factor := pow10Big(scale)

	num := new(big.Int).Mul(abs.Num(), factor)
	den := abs.Denom()

	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	twiceRem := new(big.Int).Lsh(rem, 1)
	if twiceRem.Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	res := new(big.Rat).SetFrac(q, factor)
	if neg && res.Sign() != 0 {
		res.Neg(res)
	}
	return res
}

func roundRatHalfUp(r *big.Rat, scale int) *big.Rat {
	return RoundRatHalfUp(r, scale)
}

// TruncRat truncates r toward zero to the given decimal scale (matching Excel's TRUNC).
func TruncRat(r *big.Rat, scale int) *big.Rat {
	if r == nil || r.Sign() == 0 {
		return new(big.Rat)
	}
	neg := r.Sign() < 0
	abs := ratAbs(r)
	factor := pow10Big(scale)

	num := new(big.Int).Mul(abs.Num(), factor)
	q := new(big.Int).Quo(num, abs.Denom())
	res := new(big.Rat).SetFrac(q, factor)
	if neg && res.Sign() != 0 {
		res.Neg(res)
	}
	return res
}

func truncRat(r *big.Rat, scale int) *big.Rat {
	return TruncRat(r, scale)
}

// FormatRatFixed formats r using half-away-from-zero rounding to exactly scale decimal places.
func FormatRatFixed(r *big.Rat, scale int) string {
	if r == nil {
		return ""
	}
	rounded := RoundRatHalfUp(r, scale)
	if rounded.Sign() == 0 {
		if scale == 0 {
			return "0"
		}
		return "0." + strings.Repeat("0", scale)
	}
	neg := rounded.Sign() < 0
	abs := ratAbs(rounded)
	factor := pow10Big(scale)
	scaled := new(big.Int).Quo(new(big.Int).Mul(abs.Num(), factor), abs.Denom())

	intPart, fracPart := new(big.Int).QuoRem(scaled, factor, new(big.Int))
	sign := ""
	if neg {
		sign = "-"
	}
	if scale == 0 {
		return sign + intPart.String()
	}
	fracStr := fracPart.String()
	if len(fracStr) < scale {
		fracStr = strings.Repeat("0", scale-len(fracStr)) + fracStr
	}
	return fmt.Sprintf("%s%s.%s", sign, intPart.String(), fracStr)
}

func formatRatFixed(r *big.Rat, scale int) string {
	return FormatRatFixed(r, scale)
}

// FormatRatFixedPtr formats a nullable rational to a fixed decimal string pointer.
func FormatRatFixedPtr(r *big.Rat, scale int) *string {
	if r == nil {
		return nil
	}
	s := FormatRatFixed(r, scale)
	return &s
}

func formatRatFixedPtr(r *big.Rat, scale int) *string {
	return FormatRatFixedPtr(r, scale)
}

// FormatRatTrimmed formats r to at most maxScale decimals, trimming trailing zeros down to minScale.
func FormatRatTrimmed(r *big.Rat, minScale, maxScale int) string {
	s := FormatRatFixed(r, maxScale)
	dot := strings.IndexByte(s, '.')
	if dot < 0 {
		return s
	}
	intPart := s[:dot]
	frac := strings.TrimRight(s[dot+1:], "0")
	if len(frac) < minScale {
		frac += strings.Repeat("0", minScale-len(frac))
	}
	if frac == "" {
		return intPart
	}
	return intPart + "." + frac
}

func formatRatTrimmed(r *big.Rat, minScale, maxScale int) string {
	return FormatRatTrimmed(r, minScale, maxScale)
}

// FormatRatTrimmedPtr formats a nullable rational with trimmed trailing zeros.
func FormatRatTrimmedPtr(r *big.Rat, minScale, maxScale int) *string {
	if r == nil {
		return nil
	}
	s := FormatRatTrimmed(r, minScale, maxScale)
	return &s
}

func formatRatTrimmedPtr(r *big.Rat, minScale, maxScale int) *string {
	return FormatRatTrimmedPtr(r, minScale, maxScale)
}

// FormatPctPtr converts a decimal ratio (e.g. -0.018201) to percentage string ("-1.82").
func FormatPctPtr(ratio *big.Rat) *string {
	if ratio == nil {
		return nil
	}
	pct := ratMul(ratio, ratHundred)
	return FormatRatFixedPtr(pct, 2)
}

func formatPctPtr(ratio *big.Rat) *string {
	return FormatPctPtr(ratio)
}

// HasMaxDecimals checks if r equals RoundRatHalfUp(r, scale) exactly.
func HasMaxDecimals(r *big.Rat, scale int) bool {
	return r.Cmp(RoundRatHalfUp(r, scale)) == 0
}

func hasMaxDecimals(r *big.Rat, scale int) bool {
	return HasMaxDecimals(r, scale)
}

// WithinMaxIntDigits reports whether |r| < 10^maxIntDigits.
func WithinMaxIntDigits(r *big.Rat, maxIntDigits int) bool {
	if maxIntDigits <= 0 {
		return true
	}
	limit := pow10Big(maxIntDigits)
	return ratAbs(r).Cmp(new(big.Rat).SetInt(limit)) < 0
}
