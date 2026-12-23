package linkedin

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	slashDate = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{2,4})(?:[ T].*)?$`)
	slashYM   = regexp.MustCompile(`^(\d{1,2})/(\d{4})$`)
	yearOnly  = regexp.MustCompile(`^(\d{4})$`)
)

var dayLayouts = []string{
	"2006-01-02", "2006/01/02", "2006-01-02 15:04:05", "2006-01-02T15:04:05", time.RFC3339,
	"Jan 2, 2006", "January 2, 2006", "Jan 2 2006", "2 Jan 2006", "02 Jan 2006", "2 January 2006",
	"2-Jan-2006", "02-Jan-06", "Mon Jan 2 2006", "Monday, January 2, 2006",
}

var monthLayouts = []string{"Jan 2006", "January 2006", "2006-01", "2006/01", "Jan, 2006", "Jan-2006", "Jan-06"}

// ParseDate reads the date formats a LinkedIn export is known to use. It returns YYYY-MM-DD, or
// YYYY-MM when only a month is known, or YYYY when only a year is. Slash dates are read as
// month/day/year (LinkedIn's US format) unless the first number is above 12, which can only be
// a day. ok is false for anything else, including impossible dates.
func ParseDate(raw string) (string, bool) {
	s := strings.Join(strings.Fields(raw), " ")
	if s == "" {
		return "", false
	}
	if m := slashDate.FindStringSubmatch(s); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		if len(m[3]) == 2 {
			y += 2000
		}
		month, day := a, b
		if a > 12 {
			month, day = b, a
		}
		t := time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if month < 1 || month > 12 || t.Day() != day || y < 1900 || y > 2200 {
			return "", false
		}
		return t.Format("2006-01-02"), true
	}
	if m := slashYM.FindStringSubmatch(s); m != nil {
		month, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		if month < 1 || month > 12 {
			return "", false
		}
		return time.Date(y, time.Month(month), 1, 0, 0, 0, 0, time.UTC).Format("2006-01"), true
	}
	for _, l := range dayLayouts {
		if t, err := time.Parse(l, s); err == nil {
			if t.Year() < 1900 || t.Year() > 2200 {
				return "", false
			}
			return t.Format("2006-01-02"), true
		}
	}
	for _, l := range monthLayouts {
		if t, err := time.Parse(l, s); err == nil {
			if t.Year() < 1900 || t.Year() > 2200 {
				return "", false
			}
			return t.Format("2006-01"), true
		}
	}
	if m := yearOnly.FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[1])
		if y >= 1900 && y <= 2200 {
			return m[1], true
		}
	}
	return "", false
}

// fullDate widens a partial date to the first of its month or year, for fields that need a day.
func fullDate(d string) string {
	switch len(d) {
	case 4:
		return d + "-01-01"
	case 7:
		return d + "-01"
	}
	return d
}
