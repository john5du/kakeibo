package domain

import "testing"

func TestParseAndFormatFeeRate(t *testing.T) {
	cases := []struct {
		raw     string
		want    int64
		fmtStr  string
		pctStr  string
		wantErr bool
	}{
		{raw: "", want: 0, fmtStr: "0.000000", pctStr: "0%"},
		{raw: "0", want: 0, fmtStr: "0.000000", pctStr: "0%"},
		{raw: "0.03", want: 30_000, fmtStr: "0.030000", pctStr: "3%"},
		{raw: "3%", want: 30_000, fmtStr: "0.030000", pctStr: "3%"},
		{raw: "1.5%", want: 15_000, fmtStr: "0.015000", pctStr: "1.5%"},
		{raw: "2.55%", want: 25_500, fmtStr: "0.025500", pctStr: "2.55%"},
		{raw: "0.0001%", want: 1, fmtStr: "0.000001", pctStr: "0.0001%"},
		{raw: "100%", wantErr: true},
		{raw: "1", wantErr: true},
		{raw: "-1%", wantErr: true},
		{raw: "1.23456%", wantErr: true},
		{raw: "abc", wantErr: true},
	}

	for _, tc := range cases {
		got, err := ParseFeeRateScaled(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseFeeRateScaled(%q) expected error, got %d", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseFeeRateScaled(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Errorf("ParseFeeRateScaled(%q) = %d, want %d", tc.raw, got, tc.want)
		}
		if gotFmt := FormatFeeRateScaled(got); gotFmt != tc.fmtStr {
			t.Errorf("FormatFeeRateScaled(%d) = %q, want %q", got, gotFmt, tc.fmtStr)
		}
		if gotPct := FormatFeeRatePercent(tc.fmtStr); gotPct != tc.pctStr {
			t.Errorf("FormatFeeRatePercent(%q) = %q, want %q", tc.fmtStr, gotPct, tc.pctStr)
		}
	}
}

func TestCalculateAccountFeeCents(t *testing.T) {
	cases := []struct {
		name       string
		totalCents int64
		enabled    bool
		rate       string
		threshold  string
		wantFee    int64
		wantActual int64
	}{
		{
			name:       "user example 882 + 3% = 908.46",
			totalCents: 90846,
			enabled:    true,
			rate:       "0.030000",
			threshold:  "200.00",
			wantFee:    2646,
			wantActual: 88200,
		},
		{
			name:       "exactly at threshold 200.00 is free",
			totalCents: 20000,
			enabled:    true,
			rate:       "0.030000",
			threshold:  "200.00",
			wantFee:    0,
			wantActual: 20000,
		},
		{
			name:       "gap 205.00 below 200*1.03 is free",
			totalCents: 20500,
			enabled:    true,
			rate:       "0.030000",
			threshold:  "200.00",
			wantFee:    0,
			wantActual: 20500,
		},
		{
			name:       "exact boundary 206.00 yields actual 200.00 not exceeding threshold",
			totalCents: 20600,
			enabled:    true,
			rate:       "0.030000",
			threshold:  "200.00",
			wantFee:    0,
			wantActual: 20600,
		},
		{
			name:       "first cent above threshold 200.01 -> 206.01",
			totalCents: 20601,
			enabled:    true,
			rate:       "0.030000",
			threshold:  "200.00",
			wantFee:    600,
			wantActual: 20001,
		},
		{
			name:       "zero threshold applies to any amount",
			totalCents: 10000,
			enabled:    true,
			rate:       "0.030000",
			threshold:  "0.00",
			wantFee:    291,
			wantActual: 9709,
		},
		{
			name:       "one cent with zero threshold keeps actual positive",
			totalCents: 1,
			enabled:    true,
			rate:       "0.030000",
			threshold:  "0.00",
			wantFee:    0,
			wantActual: 1,
		},
		{
			name:       "disabled fee returns zero",
			totalCents: 90846,
			enabled:    false,
			rate:       "0.030000",
			threshold:  "200.00",
			wantFee:    0,
			wantActual: 90846,
		},
		{
			name:       "1.5% fee with half-up rounding",
			totalCents: 101500,
			enabled:    true,
			rate:       "1.5%",
			threshold:  "0",
			wantFee:    1500,
			wantActual: 100000,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotFee, gotActual := CalculateAccountFeeCents(tc.totalCents, tc.enabled, tc.rate, tc.threshold)
			if gotFee != tc.wantFee || gotActual != tc.wantActual {
				t.Errorf("CalculateAccountFeeCents(%d) = (%d, %d), want (%d, %d)",
					tc.totalCents, gotFee, gotActual, tc.wantFee, tc.wantActual)
			}
			if gotFee+gotActual != tc.totalCents {
				t.Errorf("invariant violated: fee(%d) + actual(%d) != total(%d)", gotFee, gotActual, tc.totalCents)
			}
		})
	}
}
