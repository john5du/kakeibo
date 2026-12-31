package domain

import (
	"encoding/json"
	"math/big"
	"testing"
)

func TestParseAndFormatCNY(t *testing.T) {
	cases := []struct {
		in      string
		cents   int64
		canon   string
		display string
	}{
		{"0", 0, "0.00", "¥0.00"},
		{"45.5", 4550, "45.50", "¥45.50"},
		{"\u200b 1,234.56 ", 123456, "1234.56", "¥1,234.56"},
		{"-1,234,567.89", -123456789, "-1234567.89", "-¥1,234,567.89"},
		{"¥8944.89", 894489, "8944.89", "¥8,944.89"},
		{"12.3400", 1234, "12.34", "¥12.34"},
		{"-100.05", -10005, "-100.05", "-¥100.05"},
	}

	for _, tc := range cases {
		got, err := ParseCNYCents(tc.in)
		if err != nil {
			t.Fatalf("ParseCNYCents(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.cents {
			t.Fatalf("ParseCNYCents(%q) = %d, want %d", tc.in, got, tc.cents)
		}
		if c := FormatCNYCents(got); c != tc.canon {
			t.Fatalf("FormatCNYCents(%d) = %q, want %q", got, c, tc.canon)
		}
		if d := FormatCNYDisplay(got); d != tc.display {
			t.Fatalf("FormatCNYDisplay(%d) = %q, want %q", got, d, tc.display)
		}
	}

	for _, invalid := range []string{"", "abc", "12.345", "1.2.3", "99999999999.99"} {
		if _, err := ParseCNYCents(invalid); err == nil {
			t.Fatalf("expected ParseCNYCents(%q) to fail", invalid)
		}
	}
}

func TestRejectAmbiguousCommaAmounts(t *testing.T) {
	for _, raw := range []string{"12,50", "1,23", "1,,2", "1,,234", "1,23,456", "1234,567", ",123", "123,", "1.2,345", "1,234.5,6", "1/2", "1e3", "1,234."} {
		if _, err := ParseCNYCents(raw); err == nil {
			t.Errorf("accepted invalid CNY amount %q", raw)
		}
		if _, err := ParseForeignUnits(raw); err == nil {
			t.Errorf("accepted invalid foreign amount %q", raw)
		}
		if _, err := ParseStrictDecimalRat(raw); err == nil {
			t.Errorf("accepted invalid strict decimal %q", raw)
		}
	}
	r, err := ParseStrictDecimalRat("¥1,234.56")
	if err != nil || r.FloatString(2) != "1234.56" {
		t.Fatalf("expected ParseStrictDecimalRat(\"¥1,234.56\") = 1234.56, got r=%v err=%v", r, err)
	}
}

func TestParseAndFormatForeign(t *testing.T) {
	u, err := ParseForeignUnits("\u200b6.88")
	if err != nil || u != 68800 || FormatForeignUnits(u) != "6.88" {
		t.Fatalf("unexpected foreign parse: u=%d fmt=%q err=%v", u, FormatForeignUnits(u), err)
	}
	u2, err := ParseForeignUnits("0.1234")
	if err != nil || u2 != 1234 || FormatForeignUnits(u2) != "0.1234" {
		t.Fatalf("unexpected 4dp foreign parse: u=%d fmt=%q err=%v", u2, FormatForeignUnits(u2), err)
	}
	if _, err := ParseForeignUnits("1.12345"); err == nil {
		t.Fatalf("expected 5dp foreign amount to fail")
	}
	// Aggregated foreign totals may exceed single-row MaxForeignUnits (e.g. VND/KRW/JPY sums).
	if _, err := ParseForeignUnits("250000000.1250"); err == nil {
		t.Fatal("single foreign payment exceeded the column limit")
	}
	if got := FormatForeignUnits(2_500_000_001_250); got != "250000000.125" {
		t.Fatalf("unexpected foreign total %q", got)
	}
	if got := FormatForeignUnits(-68800); got != "-6.88" {
		t.Fatalf("expected -6.88, got %q", got)
	}
}

func TestFlexibleDecimalUnmarshal(t *testing.T) {
	type payload struct {
		A FlexibleDecimal `json:"a"`
		B FlexibleDecimal `json:"b"`
		C FlexibleDecimal `json:"c"`
		D FlexibleDecimal `json:"d"`
	}
	var p payload
	if err := json.Unmarshal([]byte(`{"a":45.5,"b":"\u200b 6.88 ","c":null,"d":""}`), &p); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if p.A.String() != "45.5" || p.B.String() != "6.88" || p.C.String() != "" || p.D.String() != "" {
		t.Fatalf("unexpected unmarshal result: %+v", p)
	}
}

func TestFlexibleBoolUnmarshal(t *testing.T) {
	type payload struct {
		A FlexibleBool `json:"a"`
		B FlexibleBool `json:"b"`
		C FlexibleBool `json:"c"`
		D FlexibleBool `json:"d"`
		E FlexibleBool `json:"e"`
		F FlexibleBool `json:"f"`
		G FlexibleBool `json:"g"`
		H FlexibleBool `json:"h"`
	}
	var p payload
	raw := `{"a":true,"b":false,"c":1,"d":0,"e":"\u200b是 ","f":"旅行","g":"普通","h":null}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("unmarshal FlexibleBool failed: %v", err)
	}
	if !p.A.Bool() || p.B.Bool() || !p.C.Bool() || p.D.Bool() || !p.E.Bool() || !p.F.Bool() || p.G.Bool() || p.H.Bool() {
		t.Fatalf("unexpected FlexibleBool values: %+v", p)
	}

	var invalid FlexibleBool
	if err := json.Unmarshal([]byte(`"maybe"`), &invalid); err == nil {
		t.Fatalf("expected invalid FlexibleBool string to fail")
	}
}

func TestIngestTripModeUnmarshal(t *testing.T) {
	type payload struct {
		A IngestTripMode `json:"a"`
		B IngestTripMode `json:"b"`
		C IngestTripMode `json:"c"`
		D IngestTripMode `json:"d"`
		E IngestTripMode `json:"e"`
		F IngestTripMode `json:"f"`
		G IngestTripMode `json:"g"`
		H IngestTripMode `json:"h"`
		I IngestTripMode `json:"i"`
		J IngestTripMode `json:"j"`
	}
	var p payload
	raw := `{"a":true,"b":false,"c":1,"d":0,"e":"\u200b是 ","f":"旅行","g":"普通","h":null,"i":"\u200bAUTO ","j":"自动"}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("unmarshal IngestTripMode failed: %v", err)
	}
	if p.A != IngestTripModeTrue || p.B != IngestTripModeFalse || p.C != IngestTripModeTrue || p.D != IngestTripModeFalse ||
		p.E != IngestTripModeTrue || p.F != IngestTripModeTrue || p.G != IngestTripModeFalse || p.H != IngestTripModeFalse ||
		p.I != IngestTripModeAuto || p.J != IngestTripModeAuto {
		t.Fatalf("unexpected IngestTripMode values: %+v", p)
	}

	var empty IngestTripMode
	if empty.Canonical() != IngestTripModeFalse {
		t.Fatalf("expected empty mode canonical to be false, got %q", empty.Canonical())
	}

	var invalid IngestTripMode
	if err := json.Unmarshal([]byte(`"maybe"`), &invalid); err == nil {
		t.Fatalf("expected invalid IngestTripMode string to fail")
	}
}

func TestNormalizeCategoryKey(t *testing.T) {
	if got := NormalizeCategoryKey("🍽️ 餐饮"); got != "餐饮" {
		t.Fatalf("expected 餐饮, got %q", got)
	}
	if got := NormalizeCategoryKey("⛰️风景"); got != "风景" {
		t.Fatalf("expected 风景, got %q", got)
	}
}

func TestFormatPercentRatio(t *testing.T) {
	if got := FormatPercentRatio(1, 3); got != "33.33" {
		t.Fatalf("expected 33.33, got %q", got)
	}
	if got := FormatPercentRatio(2, 3); got != "66.67" {
		t.Fatalf("expected 66.67, got %q", got)
	}
	if got := FormatPercentRatio(100, 0); got != "0.00" {
		t.Fatalf("expected 0.00, got %q", got)
	}
}

func TestPercentRatioLargeTotalsAndRounding(t *testing.T) {
	for _, tc := range []struct {
		part, total int64
		want        string
	}{
		{1_000_000_000_000_000, 2_000_000_000_000_000, "50.00"},
		{-1_000_000_000_000_000, 1, "-100000000000000000.00"},
		{1, -20_000, "-0.01"},
		{-1, 20_001, "0.00"},
	} {
		if got := FormatPercentRatio(tc.part, tc.total); got != tc.want {
			t.Errorf("FormatPercentRatio(%d,%d) = %q, want %q", tc.part, tc.total, got, tc.want)
		}
	}
}

func TestFormatRatFixed(t *testing.T) {
	for _, tc := range []struct {
		value string
		scale int
		want  string
	}{
		{"1.005", 2, "1.01"},
		{"-1.005", 2, "-1.01"},
		{"-0.0049", 2, "0.00"},
		{"-0.4", 0, "0"},
		{"-0.5", 0, "-1"},
		{"999999999999.99995", 4, "1000000000000.0000"},
		{"1/3", 6, "0.333333"},
	} {
		value, ok := new(big.Rat).SetString(tc.value)
		if !ok {
			t.Fatal(tc.value)
		}
		if got := FormatRatFixed(value, tc.scale); got != tc.want {
			t.Errorf("FormatRatFixed(%s, %d) = %q, want %q", tc.value, tc.scale, got, tc.want)
		}
	}
}
