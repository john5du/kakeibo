package domain

import (
	"fmt"
	"time"
)

type MonthlySchedule struct {
	DayOfMonth int    `json:"dayOfMonth"`
	TimeOfDay  string `json:"timeOfDay"`
}

type RecurringRule struct {
	ID int64 `json:"id"`
	MonthlySchedule
	Direction       Direction  `json:"direction"`
	CategoryID      int64      `json:"categoryId"`
	AmountCNY       string     `json:"amountCny"`
	FeeCNY          string     `json:"feeCny"`
	AccountID       int64      `json:"accountId"`
	Note            string     `json:"note"`
	ForeignAmount   *string    `json:"foreignAmount,omitempty"`
	ForeignCurrency *string    `json:"foreignCurrency,omitempty"`
	IsActive        bool       `json:"isActive"`
	NextRunAt       *time.Time `json:"nextRunAt,omitempty"`
	LastRunMonth    string     `json:"lastRunMonth,omitempty"`
}

func (s MonthlySchedule) Validate() error {
	if s.DayOfMonth < 1 || s.DayOfMonth > 31 {
		return fmt.Errorf("%w: 每月记账日必须在 1 到 31 之间", ErrBadRequest)
	}
	if _, err := time.Parse("15:04", s.TimeOfDay); err != nil || len(s.TimeOfDay) != 5 {
		return fmt.Errorf("%w: 记账时间必须为 HH:mm（00:00 到 23:59）", ErrBadRequest)
	}
	return nil
}

// InMonth resolves a validated schedule in the ledger timezone. The database
// stores a calendar month, not an instant, so a short February cannot shift
// March's day of month or a timezone change shift the configured wall time.
func (s MonthlySchedule) InMonth(month time.Time, loc *time.Location) time.Time {
	year, m := month.Year(), month.Month()
	last := time.Date(year, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := min(s.DayOfMonth, last)
	clock, _ := time.Parse("15:04", s.TimeOfDay)
	at := time.Date(year, m, day, clock.Hour(), clock.Minute(), 0, 0, loc)

	// A spring-forward gap can cause time.Date to round backwards. In that
	// case move forward by the gap, never posting before the requested time.
	_, offset := at.Zone()
	wall := at.UTC().Add(time.Duration(offset) * time.Second)
	want := time.Date(year, m, day, clock.Hour(), clock.Minute(), 0, 0, time.UTC)
	if wall.Before(want) {
		at = at.Add(want.Sub(wall))
	}
	return at
}

// FirstMonth includes the current minute, but never backfills earlier minutes
// when a rule is created, edited or resumed. Return a timezone-free DATE key.
func (s MonthlySchedule) FirstMonth(now time.Time) time.Time {
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if s.InMonth(month, now.Location()).Before(now.Truncate(time.Minute)) {
		return month.AddDate(0, 1, 0)
	}
	return month
}
