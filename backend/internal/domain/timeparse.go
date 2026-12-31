package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	// Standard flexible date + time with separator (space or T)
	spacedDateTimeRe = regexp.MustCompile(`^(\d{4})[-/](\d{1,2})[-/](\d{1,2})[T\s]+(\d{1,2}):(\d{2})(?::(\d{2}))?$`)
	// Date only
	dateOnlyRe = regexp.MustCompile(`^(\d{4})[-/](\d{1,2})[-/](\d{1,2})$`)
	// Missing space between day and hour, e.g. "2026/9/516:10:00" or "2026/10/1516:10:00"
	fusedDateTimeRe = regexp.MustCompile(`^(\d{4})[-/](\d{1,2})[-/](\d{2,4}):(\d{2})(?::(\d{2}))?$`)
)

// ValidLedgerYear keeps entry dates and reporting periods in the same range.
func ValidLedgerYear(year int) bool {
	return year >= 1970 && year <= 2100
}

// ParseOccurredAt parses timestamps from UI forms, iOS Shortcuts, or legacy
// Numbers exports. Empty input returns now in loc.
func ParseOccurredAt(raw string, loc *time.Location, now time.Time) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	cleaned := CleanText(raw)
	if cleaned == "" {
		return now.In(loc), nil
	}

	// 1. ISO 8601 / RFC 3339 with explicit timezone offset or Z.
	if parsed, err := time.Parse(time.RFC3339Nano, cleaned); err == nil {
		local := parsed.In(loc)
		if !ValidLedgerYear(local.Year()) {
			return time.Time{}, fmt.Errorf("%w: invalid date in %q", ErrBadRequest, raw)
		}
		return local, nil
	}

	// Normalize Chinese date separators if any (e.g. 2026年12月29日 12:30).
	normalized := strings.NewReplacer("年", "-", "月", "-", "日", " ").Replace(cleaned)
	normalized = strings.TrimSpace(normalized)

	// 2. Spaced YYYY-M-D H:mm[:ss] or YYYY/M/D H:mm[:ss]
	if m := spacedDateTimeRe.FindStringSubmatch(normalized); m != nil {
		return buildLocalTime(m[1], m[2], m[3], m[4], m[5], m[6], loc, raw)
	}

	// 3. Date-only YYYY-M-D / YYYY/M/D
	if m := dateOnlyRe.FindStringSubmatch(normalized); m != nil {
		return buildLocalTime(m[1], m[2], m[3], "0", "0", "0", loc, raw)
	}

	// 4. Fused missing-space format such as "2026/9/516:10:00"
	if m := fusedDateTimeRe.FindStringSubmatch(normalized); m != nil {
		year, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		dayHour := m[3]
		minute, _ := strconv.Atoi(m[4])
		second := 0
		if m[5] != "" {
			second, _ = strconv.Atoi(m[5])
		}
		day, hour, ok := splitFusedDayHour(year, month, dayHour)
		if !ok {
			return time.Time{}, fmt.Errorf("%w: invalid occurredAt %q", ErrBadRequest, raw)
		}
		return validateAndBuildTime(year, month, day, hour, minute, second, loc, raw)
	}

	return time.Time{}, fmt.Errorf("%w: unsupported occurredAt format %q", ErrBadRequest, raw)
}

func buildLocalTime(yStr, mStr, dStr, hStr, minStr, secStr string, loc *time.Location, raw string) (time.Time, error) {
	year, _ := strconv.Atoi(yStr)
	month, _ := strconv.Atoi(mStr)
	day, _ := strconv.Atoi(dStr)
	hour, _ := strconv.Atoi(hStr)
	minute, _ := strconv.Atoi(minStr)
	second := 0
	if secStr != "" {
		second, _ = strconv.Atoi(secStr)
	}
	return validateAndBuildTime(year, month, day, hour, minute, second, loc, raw)
}

func validateAndBuildTime(year, month, day, hour, minute, second int, loc *time.Location, raw string) (time.Time, error) {
	if !ValidLedgerYear(year) || month < 1 || month > 12 {
		return time.Time{}, fmt.Errorf("%w: invalid date in %q", ErrBadRequest, raw)
	}
	if day < 1 || day > daysInMonth(year, month) {
		return time.Time{}, fmt.Errorf("%w: invalid day in %q", ErrBadRequest, raw)
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 || second < 0 || second > 59 {
		return time.Time{}, fmt.Errorf("%w: invalid time in %q", ErrBadRequest, raw)
	}
	t := time.Date(year, time.Month(month), day, hour, minute, second, 0, loc)
	// During a daylight saving gap time.Date silently picks a different
	// local time. Reject it instead of recording the wrong time of purchase.
	if t.Day() != day || t.Hour() != hour || t.Minute() != minute || t.Second() != second {
		return time.Time{}, fmt.Errorf("%w: invalid local time in %q", ErrBadRequest, raw)
	}
	return t, nil
}

func splitFusedDayHour(year, month int, digits string) (day int, hour int, ok bool) {
	maxDay := daysInMonth(year, month)
	switch len(digits) {
	case 4:
		d, _ := strconv.Atoi(digits[:2])
		h, _ := strconv.Atoi(digits[2:])
		if d >= 1 && d <= maxDay && h >= 0 && h <= 23 {
			return d, h, true
		}
		return 0, 0, false
	case 3:
		// Candidate A: 1-digit day + 2-digit hour (e.g. "516" -> day=5, hour=16)
		d1, _ := strconv.Atoi(digits[:1])
		h1, _ := strconv.Atoi(digits[1:])
		cand1 := d1 >= 1 && d1 <= maxDay && h1 >= 0 && h1 <= 23

		// Candidate B: 2-digit day + 1-digit hour (e.g. "259" -> day=25, hour=9)
		d2, _ := strconv.Atoi(digits[:2])
		h2, _ := strconv.Atoi(digits[2:])
		cand2 := d2 >= 1 && d2 <= maxDay && h2 >= 0 && h2 <= 23

		if cand1 {
			// Prefer 2-digit hour (standard HH:mm formatting such as "09" or "16") when both match.
			return d1, h1, true
		}
		if cand2 {
			return d2, h2, true
		}
		return 0, 0, false
	case 2:
		d, _ := strconv.Atoi(digits[:1])
		h, _ := strconv.Atoi(digits[1:])
		if d >= 1 && d <= maxDay && h >= 0 && h <= 23 {
			return d, h, true
		}
		return 0, 0, false
	default:
		return 0, 0, false
	}
}

func daysInMonth(year, month int) int {
	if month < 1 || month > 12 {
		return 0
	}
	return time.Date(year, time.Month(month+1), 0, 0, 0, 0, 0, time.UTC).Day()
}
