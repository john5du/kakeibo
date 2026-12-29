package domain

import (
	"errors"
	"testing"
	"time"
)

func TestMonthlyScheduleValidation(t *testing.T) {
	for _, s := range []MonthlySchedule{
		{0, "09:00"}, {32, "09:00"}, {1, ""}, {1, "9:00"}, {1, "24:00"},
		{1, "23:60"}, {1, "00:00:00"}, {1, "12:00Z"},
	} {
		if err := s.Validate(); !errors.Is(err, ErrBadRequest) {
			t.Errorf("invalid schedule %+v accepted: %v", s, err)
		}
	}
	for _, s := range []MonthlySchedule{{1, "00:00"}, {31, "23:59"}} {
		if err := s.Validate(); err != nil {
			t.Errorf("valid schedule %+v rejected: %v", s, err)
		}
	}
}

func TestMonthlyScheduleCalendar(t *testing.T) {
	for _, tc := range []struct {
		zone, now   string
		day         int
		clock, want string
	}{
		{"Asia/Shanghai", "2026-01-31 23:59:59", 31, "23:59", "2026-01-31 23:59"},
		{"Asia/Shanghai", "2026-02-01 00:00:00", 31, "08:15", "2026-02-28 08:15"},
		{"Asia/Shanghai", "2028-02-28 10:00:00", 30, "00:00", "2028-02-29 00:00"},
		{"Asia/Shanghai", "2028-02-29 08:16:00", 31, "08:15", "2028-03-31 08:15"},
		{"Asia/Shanghai", "2026-12-29 08:16:00", 1, "00:00", "2027-01-01 00:00"},
		{"America/New_York", "2026-03-01 00:00:00", 8, "02:30", "2026-03-08 03:30"},
		{"America/New_York", "2026-10-31 23:59:00", 1, "01:30", "2026-11-01 01:30"},
	} {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		now, err := time.ParseInLocation(time.DateTime, tc.now, loc)
		if err != nil {
			t.Fatal(err)
		}
		s := MonthlySchedule{tc.day, tc.clock}
		got := s.InMonth(s.FirstMonth(now), loc)
		if got.Location() != loc || got.Format("2006-01-02 15:04") != tc.want {
			t.Errorf("next %+v from %v = %v, want %s", s, now, got, tc.want)
		}
	}
}
