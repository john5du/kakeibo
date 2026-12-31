package domain

import (
	"testing"
	"time"
)

func TestParseOccurredAt(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai: %v", err)
	}
	now := time.Date(2026, 12, 29, 14, 30, 0, 0, shanghai)

	cases := []struct {
		raw  string
		want string
	}{
		{"", "2026-12-29 14:30:00"},
		{"\u200b   ", "2026-12-29 14:30:00"},
		{"2026-12-29T12:30:00+08:00", "2026-12-29 12:30:00"},
		{"2026-12-29T04:30:00Z", "2026-12-29 12:30:00"},
		{"2026-12-29 12:30:45", "2026-12-29 12:30:45"},
		{"2026/9/5 8:05:00", "2026-09-05 08:05:00"},
		{"2026/9/516:10:00", "2026-09-05 16:10:00"},
		{"2026/10/1516:10:00", "2026-10-15 16:10:00"},
		{"2026/9/259:05:00", "2026-09-25 09:05:00"},
		{"2026-09-05", "2026-09-05 00:00:00"},
		{"2026年9月5日 16:10", "2026-09-05 16:10:00"},
	}

	for _, tc := range cases {
		got, err := ParseOccurredAt(tc.raw, shanghai, now)
		if err != nil {
			t.Fatalf("ParseOccurredAt(%q) error: %v", tc.raw, err)
		}
		if formatted := got.Format("2006-01-02 15:04:05"); formatted != tc.want {
			t.Fatalf("ParseOccurredAt(%q) = %s, want %s", tc.raw, formatted, tc.want)
		}
	}

	for _, invalid := range []string{"not-a-date", "2026-02-30 10:00:00", "2026-12-29 25:00:00"} {
		if _, err := ParseOccurredAt(invalid, shanghai, now); err == nil {
			t.Fatalf("expected ParseOccurredAt(%q) to fail", invalid)
		}
	}
}

func TestOccurredAtRespectsLedgerTimezone(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ParseOccurredAt("1969-12-31T16:00:00Z", shanghai, time.Time{}); err != nil || got.Year() != 1970 {
		t.Fatalf("first local instant: %v, %v", got, err)
	}
	for _, raw := range []string{"1969-12-31T15:59:59Z", "2100-12-31T16:00:00Z", "2101-01-01 00:00"} {
		if _, err := ParseOccurredAt(raw, shanghai, time.Time{}); err == nil {
			t.Errorf("accepted unreportable local date %q", raw)
		}
	}
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseOccurredAt("2026-03-08 02:30", ny, time.Time{}); err == nil {
		t.Error("accepted a nonexistent local time")
	}
	early, err := ParseOccurredAt("2026-11-01T01:30:00-04:00", ny, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	late, err := ParseOccurredAt("2026-11-01T01:30:00-05:00", ny, time.Time{})
	if err != nil || late.Sub(early) != time.Hour {
		t.Fatalf("lost explicit offset during repeated hour: %v, %v, %v", early, late, err)
	}
}
