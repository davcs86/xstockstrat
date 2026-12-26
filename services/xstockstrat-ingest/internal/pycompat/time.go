package pycompat

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	minTime = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	maxTime = time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC)
)

// ErrDateRange is Python's OverflowError for a value outside years 1-9999.
var ErrDateRange = errors.New("date value out of range")

// ISOFormat is isoformat() of an aware UTC datetime.
func ISOFormat(t time.Time) string {
	if t.Nanosecond()/1000 == 0 {
		return t.UTC().Format("2006-01-02T15:04:05+00:00")
	}
	return t.UTC().Format("2006-01-02T15:04:05.000000+00:00")
}

// ParseTimestamp is mcp_client_loop._parse_ts: ok is false for text Python cannot parse, err is set
// when the parsed value leaves the representable range. A value without an offset is UTC.
func ParseTimestamp(s string) (t time.Time, ok bool, err error) {
	t, offset, ok := fromISOFormat(strings.ReplaceAll(s, "Z", "+00:00"))
	if !ok {
		return time.Time{}, false, nil
	}
	utc := t.Add(-offset)
	if utc.Before(minTime) || utc.After(maxTime) {
		return time.Time{}, false, ErrDateRange
	}
	// Timestamp.FromDatetime takes the seconds from the UTC value but the fraction from the local one.
	return time.Unix(utc.Unix(), int64(t.Nanosecond())).UTC(), true, nil
}

// fromISOFormat ports CPython 3.13's datetime.fromisoformat; the date/time separator is any one
// character, so the split is by code point.
func fromISOFormat(s string) (t time.Time, offset time.Duration, ok bool) {
	runes := []rune(s)
	if !utf8.ValidString(s) || len(runes) < 7 {
		return time.Time{}, 0, false
	}
	at := dateLength(runes)
	if at < 0 {
		return time.Time{}, 0, false
	}
	at = min(at, len(runes))
	day, ok := parseDate(string(runes[:at]))
	if !ok {
		return time.Time{}, 0, false
	}
	if at == len(runes) {
		return day, 0, true
	}
	clock, offset, ok := parseTime(string(runes[at+1:]))
	return day.Add(clock), offset, ok
}

// dateLength finds the date/time separator, which decides between the extended, basic and week forms.
func dateLength(s []rune) int {
	digit := func(i int) bool { return s[i] >= '0' && s[i] <= '9' }
	n := len(s)
	switch {
	case n == 7:
		return 7
	case s[4] == '-':
		if s[5] != 'W' {
			return 10
		}
		if n > 8 && s[8] == '-' {
			if n == 9 {
				return -1
			}
			if n > 10 && digit(10) {
				return 8
			}
			return 10
		}
		return 8
	case s[4] == 'W':
		i := 7
		for i < n && digit(i) {
			i++
		}
		if i < 9 {
			return i
		}
		if i%2 == 0 {
			return 7
		}
		return 8
	default:
		return 8
	}
}

func parseDate(s string) (time.Time, bool) {
	if len(s) != 7 && len(s) != 8 && len(s) != 10 {
		return time.Time{}, false
	}
	year, ok := digits(s, 0, 4)
	if !ok || year < 1 {
		return time.Time{}, false
	}
	sep := 0
	if s[4] == '-' {
		sep = 1
	}
	pos := 4 + sep
	if s[pos] == 'W' {
		return parseWeekDate(s, year, pos+1, sep)
	}
	month, ok := digits(s, pos, 2)
	pos += 2
	if !ok || (pos < len(s) && s[pos] == '-') != (sep == 1) {
		return time.Time{}, false
	}
	pos += sep
	day, ok := digits(s, pos, 2)
	if !ok || pos+2 != len(s) || month < 1 || month > 12 || day < 1 {
		return time.Time{}, false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return t, t.Day() == day
}

func parseWeekDate(s string, year, pos, sep int) (time.Time, bool) {
	week, ok := digits(s, pos, 2)
	pos += 2
	if !ok {
		return time.Time{}, false
	}
	day := 1
	if pos < len(s) {
		if (s[pos] == '-') != (sep == 1) {
			return time.Time{}, false
		}
		pos += sep
		if day, ok = digits(s, pos, 1); !ok || pos+1 != len(s) {
			return time.Time{}, false
		}
	}
	jan4 := time.Date(year, 1, 4, 0, 0, 0, 0, time.UTC)
	monday := jan4.AddDate(0, 0, -(int(jan4.Weekday())+6)%7)
	t := monday.AddDate(0, 0, (week-1)*7+day-1)
	if gotYear, gotWeek := t.ISOWeek(); week < 1 || day < 1 || day > 7 || gotYear != year || gotWeek != week {
		return time.Time{}, false
	}
	return t, !t.Before(minTime) && !t.After(maxTime)
}

// parseTime ports parse_isoformat_time of CPython's C module, which differs from its pure-Python
// twin: text left over between the clock and an offset is ignored.
func parseTime(s string) (clock, offset time.Duration, ok bool) {
	zone := strings.IndexAny(s, "+-Z")
	end := zone
	if zone < 0 {
		end = len(s)
	}
	c, ok := parseClock(s[:end])
	if !ok || c.hour > 23 || c.minute > 59 || c.second > 59 {
		return 0, 0, false
	}
	clock = c.duration()
	switch {
	case zone < 0:
		return clock, 0, !c.leftover
	case s[zone] == 'Z':
		return clock, 0, zone == len(s)-1
	}
	o, ok := parseClock(s[zone+1:])
	offset = o.duration()
	if !ok || o.leftover || offset >= 24*time.Hour {
		return 0, 0, false
	}
	if s[zone] == '-' {
		offset = -offset
	}
	return clock, offset, true
}

type clockFields struct {
	hour, minute, second, micro int
	leftover                    bool
}

func (c clockFields) duration() time.Duration {
	return time.Duration(c.hour)*time.Hour + time.Duration(c.minute)*time.Minute +
		time.Duration(c.second)*time.Second + time.Duration(c.micro)*time.Microsecond
}

// parseClock ports parse_hh_mm_ss_ff: a fraction may follow any field, and once three fields are
// read the rest is taken as one.
func parseClock(s string) (c clockFields, ok bool) {
	pos, colons := 0, false
fields:
	for i, field := range []*int{&c.hour, &c.minute, &c.second} {
		if *field, ok = digits(s, pos, 2); !ok {
			return c, false
		}
		pos += 2
		if pos == len(s) {
			return c, true
		}
		next := s[pos]
		if i == 0 {
			colons = next == ':'
		}
		if pos+1 == len(s) {
			c.leftover = true
			return c, next != '.' && next != ','
		}
		switch {
		case colons && next == ':':
			pos++
		case next == '.' || next == ',':
			pos++
			break fields
		case colons:
			return c, false
		}
	}
	n := min(len(s)-pos, 6)
	if c.micro, ok = digits(s, pos, n); !ok {
		return c, false
	}
	for i := n; i < 6; i++ {
		c.micro *= 10
	}
	for pos += n; pos < len(s) && isDigit(s[pos]); pos++ {
	}
	c.leftover = pos < len(s)
	return c, true
}

func digits(s string, pos, n int) (int, bool) {
	if pos+n > len(s) {
		return 0, false
	}
	v := 0
	for _, c := range []byte(s[pos : pos+n]) {
		if !isDigit(c) {
			return 0, false
		}
		v = v*10 + int(c-'0')
	}
	return v, true
}
