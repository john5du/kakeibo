package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const (
	// MaxCNYCents fits within NUMERIC(12, 2) -> max 9,999,999,999.99.
	MaxCNYCents int64 = 999_999_999_999
	// MaxForeignUnits fits within NUMERIC(12, 4) -> max 99,999,999.9999.
	MaxForeignUnits int64 = 999_999_999_999
	// MaxForeignTotalUnits fits within NUMERIC(16, 4) -> max 999,999,999,999.9999.
	MaxForeignTotalUnits int64 = 9_999_999_999_999_999
)

// FlexibleDecimal accepts either a JSON number (e.g. 45.5) or a JSON string
// (e.g. "45.5", "\u200b2.84 ") or null, preserving exact decimal digits without
// ever routing through float64.
type FlexibleDecimal string

func (d *FlexibleDecimal) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*d = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*d = FlexibleDecimal(CleanText(s))
		return nil
	}
	// JSON number token: validate as a raw numeric literal without float64.
	raw := string(trimmed)
	if !isJSONNumberToken(raw) {
		return fmt.Errorf("invalid decimal value %q", raw)
	}
	*d = FlexibleDecimal(raw)
	return nil
}

func (d FlexibleDecimal) String() string {
	return CleanText(string(d))
}

// FlexibleBool accepts JSON booleans, numeric 0/1, null, or fault-tolerant
// strings (including Chinese labels and zero-width characters) for iOS Shortcuts.
type FlexibleBool bool

func (b *FlexibleBool) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*b = false
		return nil
	}
	switch string(trimmed) {
	case "true", "1":
		*b = true
		return nil
	case "false", "0":
		*b = false
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		switch strings.ToLower(CleanText(s)) {
		case "", "false", "0", "no", "off", "否", "普通", "主账", "主账本":
			*b = false
			return nil
		case "true", "1", "yes", "on", "是", "旅行", "旅行账本", "旅行消费":
			*b = true
			return nil
		default:
			return fmt.Errorf("invalid boolean value %q", s)
		}
	}
	return fmt.Errorf("invalid boolean value %q", string(trimmed))
}

func (b FlexibleBool) Bool() bool {
	return bool(b)
}

// IngestTripMode controls how iOS Shortcuts ingest routes a transaction between
// the main ledger and the sole active ongoing trip.
type IngestTripMode string

const (
	IngestTripModeFalse IngestTripMode = "false"
	IngestTripModeTrue  IngestTripMode = "true"
	IngestTripModeAuto  IngestTripMode = "auto"
)

func (m IngestTripMode) Canonical() IngestTripMode {
	switch m {
	case IngestTripModeTrue, IngestTripModeAuto:
		return m
	default:
		return IngestTripModeFalse
	}
}

func (m *IngestTripMode) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*m = IngestTripModeFalse
		return nil
	}
	switch string(trimmed) {
	case "true", "1":
		*m = IngestTripModeTrue
		return nil
	case "false", "0":
		*m = IngestTripModeFalse
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		switch strings.ToLower(CleanText(s)) {
		case "", "false", "0", "no", "off", "否", "普通", "主账", "主账本":
			*m = IngestTripModeFalse
			return nil
		case "true", "1", "yes", "on", "是", "旅行", "旅行账本", "旅行消费":
			*m = IngestTripModeTrue
			return nil
		case "auto", "自动", "智能":
			*m = IngestTripModeAuto
			return nil
		default:
			return fmt.Errorf("invalid isTrip value %q", s)
		}
	}
	return fmt.Errorf("invalid isTrip value %q", string(trimmed))
}

func isJSONNumberToken(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[i] == '-' || s[i] == '+' {
		i++
		if i >= len(s) {
			return false
		}
	}
	digitsBefore := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		digitsBefore++
		i++
	}
	digitsAfter := 0
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			digitsAfter++
			i++
		}
	}
	return i == len(s) && (digitsBefore > 0 || digitsAfter > 0)
}

// CleanText strips zero-width / BOM characters and leading/trailing whitespace.
func CleanText(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff':
			continue
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// NormalizeCategoryKey strips emojis, symbols, variation selectors, and spaces
// for fuzzy category matching (e.g. "🍽️餐饮" -> "餐饮").
func NormalizeCategoryKey(s string) string {
	cleaned := CleanText(s)
	if cleaned == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(cleaned))
	for _, r := range cleaned {
		if unicode.IsSpace(r) || unicode.Is(unicode.So, r) || unicode.Is(unicode.Sk, r) || unicode.Is(unicode.Cf, r) {
			continue
		}
		if r == '\ufe0f' || r == '\ufe0e' {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

var (
	groupedDecimal     = regexp.MustCompile(`^[+-]?[0-9]{1,3}(,[0-9]{3})+(\.[0-9]+)?$`)
	strictDecimalToken = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]+)?|\.[0-9]+)$`)
)

// NormalizeDecimalString strips zero-width chars, optional currency symbols, and
// validates thousands grouping and decimal syntax before removing commas.
func NormalizeDecimalString(raw string) (string, error) {
	s := CleanText(raw)
	s = strings.TrimPrefix(s, "¥")
	s = strings.TrimPrefix(s, "￥")
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("%w: amount is required", ErrBadRequest)
	}
	if strings.Contains(s, ",") {
		if !groupedDecimal.MatchString(s) {
			return "", fmt.Errorf("%w: invalid thousands grouping in amount %q", ErrBadRequest, raw)
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	if !strictDecimalToken.MatchString(s) {
		return "", fmt.Errorf("%w: invalid amount %q", ErrBadRequest, raw)
	}
	return s, nil
}

// ParseStrictDecimalRat parses an exact decimal string into a *big.Rat after
// strictly validating thousands separators and decimal syntax (rejecting fractions
// like "1/2", scientific notation, or malformed comma groupings like "1,23").
func ParseStrictDecimalRat(raw string) (*big.Rat, error) {
	s, err := NormalizeDecimalString(raw)
	if err != nil {
		return nil, err
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("%w: invalid amount %q", ErrBadRequest, raw)
	}
	return r, nil
}

// ParseScaledDecimal parses an exact decimal string into integer units at the
// requested decimal scale (e.g. scale=2 for cents, scale=4 for ten-thousandths).
func ParseScaledDecimal(raw string, scale int, maxAbs int64) (int64, error) {
	s, err := NormalizeDecimalString(raw)
	if err != nil {
		return 0, err
	}

	neg := false
	switch s[0] {
	case '-':
		neg = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("%w: invalid amount %q", ErrBadRequest, raw)
	}

	intPart := s
	fracPart := ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart = s[:dot]
		fracPart = s[dot+1:]
		if strings.ContainsRune(fracPart, '.') {
			return 0, fmt.Errorf("%w: invalid amount %q", ErrBadRequest, raw)
		}
	}
	if intPart == "" && fracPart == "" {
		return 0, fmt.Errorf("%w: invalid amount %q", ErrBadRequest, raw)
	}
	if intPart == "" {
		intPart = "0"
	}
	for _, r := range intPart {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%w: invalid amount %q", ErrBadRequest, raw)
		}
	}
	for _, r := range fracPart {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%w: invalid amount %q", ErrBadRequest, raw)
		}
	}

	// Trim trailing zeros beyond scale so e.g. "12.3400" works cleanly at scale=2.
	trimmedFrac := strings.TrimRight(fracPart, "0")
	if len(trimmedFrac) > scale {
		return 0, fmt.Errorf("%w: amount %q exceeds %d decimal places", ErrBadRequest, raw, scale)
	}
	paddedFrac := trimmedFrac + strings.Repeat("0", scale-len(trimmedFrac))

	intVal, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: amount %q out of range", ErrBadRequest, raw)
	}
	var fracVal int64
	if scale > 0 {
		fracVal, err = strconv.ParseInt(paddedFrac, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%w: invalid amount %q", ErrBadRequest, raw)
		}
	}

	mul := int64(1)
	for i := 0; i < scale; i++ {
		mul *= 10
	}
	if intVal > (maxAbs-fracVal)/mul {
		return 0, fmt.Errorf("%w: amount %q out of range", ErrBadRequest, raw)
	}
	total := intVal*mul + fracVal
	if neg {
		total = -total
	}
	return total, nil
}

// ParseCNYCents parses a CNY amount string (up to 2 decimal places) into exact cents.
func ParseCNYCents(raw string) (int64, error) {
	return ParseScaledDecimal(raw, 2, MaxCNYCents)
}

// FormatCNYCents formats exact integer cents as a canonical 2-decimal-place string.
func FormatCNYCents(cents int64) string {
	neg := cents < 0
	abs := cents
	if neg {
		abs = -abs
	}
	sign := ""
	if neg {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%02d", sign, abs/100, abs%100)
}

// FormatCNYDisplay formats exact cents with thousand separators for notification text.
func FormatCNYDisplay(cents int64) string {
	neg := cents < 0
	abs := cents
	if neg {
		abs = -abs
	}
	intStr := strconv.FormatInt(abs/100, 10)
	fracStr := fmt.Sprintf("%02d", abs%100)

	var grouped strings.Builder
	rem := len(intStr) % 3
	if rem > 0 {
		grouped.WriteString(intStr[:rem])
	}
	for i := rem; i < len(intStr); i += 3 {
		if grouped.Len() > 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteString(intStr[i : i+3])
	}

	if neg {
		return "-¥" + grouped.String() + "." + fracStr
	}
	return "¥" + grouped.String() + "." + fracStr
}

// ParseForeignUnits parses a foreign amount string (up to 4 decimal places).
func ParseForeignUnits(raw string) (int64, error) {
	return ParseScaledDecimal(raw, 4, MaxForeignUnits)
}

// ParseForeignTotalUnits parses an aggregated foreign total string (up to 4 decimal places).
func ParseForeignTotalUnits(raw string) (int64, error) {
	return ParseScaledDecimal(raw, 4, MaxForeignTotalUnits)
}

// FormatForeignUnits formats 4-decimal scaled units cleanly (keeping 2..4 decimals).
func FormatForeignUnits(units int64) string {
	neg := units < 0
	abs := units
	if neg {
		abs = -abs
	}
	sign := ""
	if neg {
		sign = "-"
	}
	frac := fmt.Sprintf("%04d", abs%10000)
	frac = strings.TrimRight(frac, "0")
	if len(frac) < 2 {
		frac += strings.Repeat("0", 2-len(frac))
	}
	return fmt.Sprintf("%s%d.%s", sign, abs/10000, frac)
}

// FormatPercentRatio computes (part / total) * 100 rounded to 2 decimal places
// using integer arithmetic (half-up).
func FormatPercentRatio(partCents int64, totalCents int64) string {
	if totalCents == 0 {
		return "0.00"
	}
	neg := (partCents < 0) != (totalCents < 0)
	p := partCents
	if p < 0 {
		p = -p
	}
	t := totalCents
	if t < 0 {
		t = -t
	}
	// Scale by 10000 (percentage with 2 decimal places), half-up rounding.
	basisPoints := (p*10000 + t/2) / t
	if neg && basisPoints > 0 {
		return fmt.Sprintf("-%d.%02d", basisPoints/100, basisPoints%100)
	}
	return fmt.Sprintf("%d.%02d", basisPoints/100, basisPoints%100)
}
