package app

import (
	"errors"
	"testing"
	"time"

	"kakeibo/backend/internal/config"
	"kakeibo/backend/internal/domain"
)

func TestValidateExactDecimalBoundsAndPrecision(t *testing.T) {
	got, err := validateExactDecimal("1,234.50", 12, 2, true, false, "金额")
	if err != nil || got != "1234.50" {
		t.Fatalf("expected 1234.50, got %q (err=%v)", got, err)
	}
	for _, tc := range []struct {
		name string
		raw  string
		ints int
		dec  int
		zero bool
	}{
		{"overflow_int_digits", "1000000000000.00", 12, 2, true},
		{"too_many_decimals", "12.345", 12, 2, true},
		{"zero_rejected", "0", 12, 2, false},
		{"negative_rejected", "-1.00", 12, 2, true},
		{"invalid_grouping", "1,23.45", 12, 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := validateExactDecimal(tc.raw, tc.ints, tc.dec, tc.zero, false, "金额"); !errors.Is(err, domain.ErrBadRequest) {
				t.Fatalf("expected ErrBadRequest for %q, got %v", tc.raw, err)
			}
		})
	}
}

func TestValidateCashbackRate(t *testing.T) {
	got, err := validateCashbackRate("1.5%")
	if err != nil || got != "0.015000" {
		t.Fatalf("expected 0.015000, got %q (err=%v)", got, err)
	}
	got2, err := validateCashbackRate("0.03")
	if err != nil || got2 != "0.030000" {
		t.Fatalf("expected 0.030000, got %q (err=%v)", got2, err)
	}
	for _, bad := range []string{"", "-0.01", "1", "100%"} {
		if _, err := validateCashbackRate(bad); !errors.Is(err, domain.ErrBadRequest) {
			t.Fatalf("expected ErrBadRequest for %q, got %v", bad, err)
		}
	}
}

func TestValidateBatchInputCostPeriodCode(t *testing.T) {
	base := func(period string) SaveOfframpBatchRequest {
		return SaveOfframpBatchRequest{
			BatchCode:      "WD-1",
			WithdrawalDate: "2026-10-05",
			RouteSource:    domain.OfframpRouteGBP,
			RouteType:      string(domain.OfframpRouteToHKD),
			RecordStatus:   string(domain.OfframpStatusInTransit),
			StartUSDT:      domain.FlexibleDecimal("100.00"),
			CostPeriodCode: period,
		}
	}
	in, err := validateBatchInput(base("2026-10"), "")
	if err != nil || in.CostPeriodCode != "COST-202610" {
		t.Fatalf("expected normalized COST-202610, got %q (err=%v)", in.CostPeriodCode, err)
	}
	for _, bad := range []string{"", "COST-202613", "COST-202600", "foo"} {
		if _, err := validateBatchInput(base(bad), ""); !errors.Is(err, domain.ErrBadRequest) {
			t.Fatalf("expected ErrBadRequest for costPeriodCode %q, got %v", bad, err)
		}
	}
}

func TestNormalizeTransactionFilter(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	svc := NewServiceWithStore(config.Config{Location: loc, Timezone: "Asia/Shanghai"}, nil)
	svc.SetClock(func() time.Time { return time.Date(2026, 12, 30, 12, 0, 0, 0, loc) })

	f, err := svc.normalizeTransactionFilter(domain.TransactionFilter{Month: 5, Direction: "支出"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.Year != 2026 || f.Month != 5 || f.Direction != string(domain.DirectionExpense) {
		t.Fatalf("unexpected normalized filter: %+v", f)
	}
	if _, err := svc.normalizeTransactionFilter(domain.TransactionFilter{Month: 13}); !errors.Is(err, domain.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for month=13, got %v", err)
	}
}

func TestBuildOfframpLedgerSyncPreviewPartitionsByMonthAndRate(t *testing.T) {
	fAmt1 := "10.00"
	fAmt2 := "20.00"
	fCur := "USD"
	preview, err := domain.BuildOfframpLedgerSyncPreview(domain.OfframpLedgerSyncBuildInput{
		ChannelCode:        "ether.fi",
		AccountID:          1,
		AccountName:        "ether.fi Card",
		StartDate:          "2026-10-01",
		EndDate:            "2026-10-31",
		IncludeTrips:       true,
		IsWholeMonthQuery:  true,
		ExpectedCurrencies: []string{"USD", "USDC", "USDT"},
		CashbackRules: []domain.OfframpCashbackRule{
			{ChannelCode: "ether.fi", EffectiveDate: "2026-09-01", Rate: "0.030000"},
			{ChannelCode: "ether.fi", EffectiveDate: "2026-10-15", Rate: "0.020000"},
		},
		ForeignMaxScale: 3,
		RawRows: []domain.OfframpLedgerSyncRawRow{
			{
				OccurredAt: time.Date(2026, 10, 10, 10, 0, 0, 0, time.UTC),
				LocalDate:  "2026-10-10",
				Item: domain.OfframpLedgerSyncItem{
					Source: "transaction", ID: 1, AmountCNY: "75.00", FeeCNY: "2.00",
					ForeignAmount: &fAmt1, ForeignCurrency: &fCur, Note: "before",
				},
			},
			{
				OccurredAt: time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC),
				LocalDate:  "2026-10-20",
				Item: domain.OfframpLedgerSyncItem{
					Source: "transaction", ID: 2, AmountCNY: "144.00", FeeCNY: "0.00",
					ForeignAmount: &fAmt2, ForeignCurrency: &fCur, Note: "after",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !preview.HasMultipleSegments || !preview.CrossesRateChange || len(preview.Segments) != 2 {
		t.Fatalf("expected 2 rate-split segments, got %+v", preview)
	}
	if preview.Segments[0].MatchedCNYTotal != "73.00" || preview.Segments[0].MatchedFeeCNYTotal != "2.00" || *preview.Segments[0].CashbackRate != "0.030000" {
		t.Fatalf("unexpected segment[0]: %+v", preview.Segments[0])
	}
	if preview.Segments[1].MatchedCNYTotal != "144.00" || *preview.Segments[1].CashbackRate != "0.020000" {
		t.Fatalf("unexpected segment[1]: %+v", preview.Segments[1])
	}
}
