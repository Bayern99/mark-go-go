package genuikit

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	dayLength       = 24 * time.Hour
	daySeconds      = int64(dayLength / time.Second)
	minCalendarYear = 1
	maxCalendarYear = 9999
)

var (
	minCalendarDay = dayOf(minCalendarYear, time.January, 1)
	maxCalendarDay = dayOf(maxCalendarYear, time.December, 31)
	minTimestampMs = time.Date(minCalendarYear, time.January, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	maxTimestampMs = time.Date(maxCalendarYear, time.December, 31, 23, 59, 59, 999_000_000, time.UTC).UnixMilli()

	isoDateOnlyRe   = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	slashYearDateRe = regexp.MustCompile(`^(\d{4})/(\d{2})/(\d{2})$`)
	isoDateTimeRe   = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})([Tt ])(\d{2}):(\d{2})(?::(\d{2})(?:\.(\d{1,9}))?)?(?:([Zz])|([+-])(\d{2}):?(\d{2}))?$`)
	isoDatePrefixRe = regexp.MustCompile(`^\d{4}-\d{1,2}-\d{1,2}(?:[Tt ]|$)`)
	outOfRangeYrRe  = regexp.MustCompile(`^(?:[+-]?\d{5,}|-\d{4})[-/]\d{1,2}[-/]\d{1,2}`)
	ambiguousNumRe  = regexp.MustCompile(`^(?:\d{1,2}/\d{1,2}/\d{2,4}|\d{1,2}-\d{1,2}-\d{2,4}|\d{1,2}\.\d{1,2}\.\d{4})(?:[Tt ]|$)`)
	slashAttemptRe  = regexp.MustCompile(`^\d{4}/\d{1,2}/\d{1,2}(?:[Tt ]|$)`)
	monthNameDateRe = regexp.MustCompile(`(?i)^(?:(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:tember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\s+\d{1,2},\s*\d{1,5}|\d{1,2}\s+(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:tember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\s+\d{1,5})`)

	namedDateOnlyLayouts = []string{
		"January 2, 2006",
		"Jan 2, 2006",
		"2 January 2006",
		"2 Jan 2006",
	}
	namedLocalDateTimeLayouts = []string{
		"January 2, 2006 15:04:05",
		"Jan 2, 2006 15:04:05",
		"January 2, 2006 15:04",
		"Jan 2, 2006 15:04",
	}
)

type moment struct {
	day     int
	hasTime bool
	instant time.Time
}

func dayOf(year int, month time.Month, day int) int {
	return int(time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / daySeconds)
}

func calendar(day int) time.Time {
	return time.Unix(int64(day)*daySeconds, 0).UTC()
}

func isoDay(day int) string {
	return calendar(day).Format("2006-01-02")
}

func isoMonth(day int) string {
	at := calendar(day)
	return fmt.Sprintf("%04d-%02d", at.Year(), at.Month())
}

func validCalendarYear(year int) bool {
	return year >= minCalendarYear && year <= maxCalendarYear
}

func validCalendarDay(day int) bool {
	return day >= minCalendarDay && day <= maxCalendarDay
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func (env Environment) location() *time.Location {
	if env.Location != nil {
		return env.Location
	}
	return time.UTC
}

func resolveLocalWallTime(year int, month time.Month, day, hour, minute, second, nsec int, raw string, loc *time.Location) (moment, error) {
	if !validCalendarYear(year) {
		return moment{}, Diagnostic{
			Code:    IssueDateOutOfRange,
			Row:     -1,
			Detail:  "date year outside supported range 0001..9999",
			Samples: []string{fmt.Sprintf("%q", raw)},
			Count:   1,
		}
	}
	instant := time.Date(year, month, day, hour, minute, second, nsec, loc)
	if instant.Year() != year || instant.Month() != month || instant.Day() != day ||
		instant.Hour() != hour || instant.Minute() != minute || instant.Second() != second ||
		instant.Nanosecond() != nsec {
		return moment{}, Diagnostic{
			Code:    IssueDSTGap,
			Row:     -1,
			Detail:  fmt.Sprintf("non-existent local wall time in timezone %s", loc.String()),
			Samples: []string{fmt.Sprintf("%q", raw)},
			Count:   1,
		}
	}
	return moment{day: dayOf(instant.Date()), hasTime: true, instant: instant}, nil
}

func parseISOInstant(trimmed string, match []string, loc *time.Location) (moment, error) {
	year, _ := strconv.Atoi(match[1])
	monthNum, _ := strconv.Atoi(match[2])
	dayNum, _ := strconv.Atoi(match[3])
	hour, _ := strconv.Atoi(match[5])
	minute, _ := strconv.Atoi(match[6])
	second := 0
	if match[7] != "" {
		second, _ = strconv.Atoi(match[7])
	}
	nsec := 0
	if match[8] != "" {
		padded := match[8] + strings.Repeat("0", 9-len(match[8]))
		nsec, _ = strconv.Atoi(padded)
	}
	if !validCalendarYear(year) {
		return moment{}, Diagnostic{
			Code:    IssueDateOutOfRange,
			Row:     -1,
			Detail:  "date year outside supported range 0001..9999",
			Samples: []string{fmt.Sprintf("%q", trimmed)},
			Count:   1,
		}
	}
	if monthNum < 1 || monthNum > 12 || dayNum < 1 || dayNum > daysInMonth(year, time.Month(monthNum)) {
		return moment{}, Diagnostic{
			Code:    IssueInvalidDate,
			Row:     -1,
			Detail:  "invalid calendar date",
			Samples: []string{fmt.Sprintf("%q", trimmed)},
			Count:   1,
		}
	}
	if hour > 23 || minute > 59 || second > 59 {
		return moment{}, Diagnostic{
			Code:    IssueInvalidDate,
			Row:     -1,
			Detail:  "invalid time of day",
			Samples: []string{fmt.Sprintf("%q", trimmed)},
			Count:   1,
		}
	}
	if match[9] != "" {
		instant := time.Date(year, time.Month(monthNum), dayNum, hour, minute, second, nsec, time.UTC).In(loc)
		if !validCalendarYear(instant.Year()) {
			return moment{}, Diagnostic{
				Code:    IssueDateOutOfRange,
				Row:     -1,
				Detail:  "local date outside supported range 0001..9999",
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		return moment{day: dayOf(instant.Date()), hasTime: true, instant: instant}, nil
	}
	if match[10] != "" {
		offHour, _ := strconv.Atoi(match[11])
		offMin, _ := strconv.Atoi(match[12])
		if offHour > 23 || offMin > 59 {
			return moment{}, Diagnostic{
				Code:    IssueInvalidDate,
				Row:     -1,
				Detail:  "invalid timezone offset",
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		offsetSeconds := offHour*3600 + offMin*60
		if match[10] == "-" {
			offsetSeconds = -offsetSeconds
		}
		zone := time.FixedZone("", offsetSeconds)
		instant := time.Date(year, time.Month(monthNum), dayNum, hour, minute, second, nsec, zone).In(loc)
		if !validCalendarYear(instant.Year()) {
			return moment{}, Diagnostic{
				Code:    IssueDateOutOfRange,
				Row:     -1,
				Detail:  "local date outside supported range 0001..9999",
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		return moment{day: dayOf(instant.Date()), hasTime: true, instant: instant}, nil
	}
	return resolveLocalWallTime(year, time.Month(monthNum), dayNum, hour, minute, second, nsec, trimmed, loc)
}

func parseRFC1123Strict(trimmed string, loc *time.Location) (moment, bool, error) {
	if instant, err := time.Parse(time.RFC1123Z, trimmed); err == nil {
		prefix, _, _ := strings.Cut(trimmed, ",")
		if prefix != instant.Weekday().String()[:3] {
			return moment{}, true, Diagnostic{
				Code:    IssueInvalidDate,
				Row:     -1,
				Detail:  "weekday does not match calendar date",
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		local := instant.In(loc)
		if !validCalendarYear(instant.Year()) || !validCalendarYear(local.Year()) {
			return moment{}, true, Diagnostic{
				Code:    IssueDateOutOfRange,
				Row:     -1,
				Detail:  "date year outside supported range 0001..9999",
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		return moment{day: dayOf(local.Date()), hasTime: true, instant: local}, true, nil
	}
	if instant, err := time.Parse(time.RFC1123, trimmed); err == nil {
		zoneName, _ := instant.Zone()
		if zoneName != "GMT" && zoneName != "UTC" {
			return moment{}, true, Diagnostic{
				Code:    IssueAmbiguousDate,
				Row:     -1,
				Detail:  fmt.Sprintf("ambiguous timezone abbreviation %q", zoneName),
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		utc := time.Date(instant.Year(), instant.Month(), instant.Day(), instant.Hour(), instant.Minute(), instant.Second(), instant.Nanosecond(), time.UTC)
		prefix, _, _ := strings.Cut(trimmed, ",")
		if prefix != utc.Weekday().String()[:3] {
			return moment{}, true, Diagnostic{
				Code:    IssueInvalidDate,
				Row:     -1,
				Detail:  "weekday does not match calendar date",
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		local := utc.In(loc)
		if !validCalendarYear(utc.Year()) || !validCalendarYear(local.Year()) {
			return moment{}, true, Diagnostic{
				Code:    IssueDateOutOfRange,
				Row:     -1,
				Detail:  "date year outside supported range 0001..9999",
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		return moment{day: dayOf(local.Date()), hasTime: true, instant: local}, true, nil
	}
	return moment{}, false, nil
}

func (env Environment) parse(value any) (moment, error) {
	loc := env.location()
	switch v := value.(type) {
	case nil:
		return moment{}, Diagnostic{
			Code:    IssueNullValue,
			Row:     -1,
			Detail:  "null date value",
			Samples: []string{"null"},
			Count:   1,
		}
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return moment{}, Diagnostic{
				Code:    IssueNonFiniteNumber,
				Row:     -1,
				Detail:  "non-finite timestamp",
				Samples: []string{numeral(v)},
				Count:   1,
			}
		}
		if math.Trunc(v) != v {
			return moment{}, Diagnostic{
				Code:    IssueInvalidDate,
				Row:     -1,
				Detail:  "timestamp must be a whole number of milliseconds",
				Samples: []string{numeral(v)},
				Count:   1,
			}
		}
		if v < float64(minTimestampMs-daySeconds*1000) || v > float64(maxTimestampMs+daySeconds*1000) {
			return moment{}, Diagnostic{
				Code:    IssueDateOutOfRange,
				Row:     -1,
				Detail:  "timestamp outside supported calendar range 0001..9999",
				Samples: []string{numeral(v)},
				Count:   1,
			}
		}
		instant := time.UnixMilli(int64(v)).In(loc)
		if !validCalendarYear(instant.Year()) {
			return moment{}, Diagnostic{
				Code:    IssueDateOutOfRange,
				Row:     -1,
				Detail:  "timestamp local date outside supported calendar range 0001..9999",
				Samples: []string{numeral(v)},
				Count:   1,
			}
		}
		return moment{day: dayOf(instant.Date()), hasTime: true, instant: instant}, nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return moment{}, Diagnostic{
				Code:    IssueInvalidDate,
				Row:     -1,
				Detail:  "empty date string",
				Samples: []string{fmt.Sprintf("%q", v)},
				Count:   1,
			}
		}
		if outOfRangeYrRe.MatchString(trimmed) {
			return moment{}, Diagnostic{
				Code:    IssueDateOutOfRange,
				Row:     -1,
				Detail:  "date year outside supported range 0001..9999",
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		if ambiguousNumRe.MatchString(trimmed) {
			return moment{}, Diagnostic{
				Code:    IssueAmbiguousDate,
				Row:     -1,
				Detail:  "ambiguous numeric date; use YYYY-MM-DD or ISO 8601",
				Samples: []string{fmt.Sprintf("%q", trimmed)},
				Count:   1,
			}
		}
		if isoDateOnlyRe.MatchString(trimmed) {
			day, err := time.Parse("2006-01-02", trimmed)
			if err != nil {
				return moment{}, Diagnostic{
					Code:    IssueInvalidDate,
					Row:     -1,
					Detail:  "invalid calendar date",
					Samples: []string{fmt.Sprintf("%q", trimmed)},
					Count:   1,
				}
			}
			if !validCalendarYear(day.Year()) {
				return moment{}, Diagnostic{
					Code:    IssueDateOutOfRange,
					Row:     -1,
					Detail:  "date year outside supported range 0001..9999",
					Samples: []string{fmt.Sprintf("%q", trimmed)},
					Count:   1,
				}
			}
			return moment{day: dayOf(day.Date()), hasTime: false}, nil
		}
		if slashYearDateRe.MatchString(trimmed) {
			day, err := time.Parse("2006/01/02", trimmed)
			if err != nil {
				return moment{}, Diagnostic{
					Code:    IssueInvalidDate,
					Row:     -1,
					Detail:  "invalid calendar date",
					Samples: []string{fmt.Sprintf("%q", trimmed)},
					Count:   1,
				}
			}
			if !validCalendarYear(day.Year()) {
				return moment{}, Diagnostic{
					Code:    IssueDateOutOfRange,
					Row:     -1,
					Detail:  "date year outside supported range 0001..9999",
					Samples: []string{fmt.Sprintf("%q", trimmed)},
					Count:   1,
				}
			}
			return moment{day: dayOf(day.Date()), hasTime: false}, nil
		}
		if match := isoDateTimeRe.FindStringSubmatch(trimmed); match != nil {
			return parseISOInstant(trimmed, match, loc)
		}
		if parsed, matched, err := parseRFC1123Strict(trimmed, loc); matched {
			return parsed, err
		}
		for _, layout := range namedDateOnlyLayouts {
			if day, err := time.Parse(layout, trimmed); err == nil {
				if !validCalendarYear(day.Year()) {
					return moment{}, Diagnostic{
						Code:    IssueDateOutOfRange,
						Row:     -1,
						Detail:  "date year outside supported range 0001..9999",
						Samples: []string{fmt.Sprintf("%q", trimmed)},
						Count:   1,
					}
				}
				return moment{day: dayOf(day.Date()), hasTime: false}, nil
			}
		}
		for _, layout := range namedLocalDateTimeLayouts {
			if wall, err := time.Parse(layout, trimmed); err == nil {
				return resolveLocalWallTime(
					wall.Year(), wall.Month(), wall.Day(),
					wall.Hour(), wall.Minute(), wall.Second(), wall.Nanosecond(),
					trimmed, loc,
				)
			}
		}
	}
	return moment{}, Diagnostic{
		Code:    IssueInvalidDate,
		Row:     -1,
		Detail:  "invalid date",
		Samples: []string{diagnosticValue(value)},
		Count:   1,
	}
}

func looksLikeDateAttempt(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	return isoDatePrefixRe.MatchString(trimmed) ||
		outOfRangeYrRe.MatchString(trimmed) ||
		ambiguousNumRe.MatchString(trimmed) ||
		slashAttemptRe.MatchString(trimmed) ||
		monthNameDateRe.MatchString(trimmed)
}

var dateStyles = map[string]string{
	"date": "Jan 2, 2006", "short": "Jan 2", "long": "Monday, January 2, 2006", "weekday": "Mon",
	"month": "Jan 2006", "time": "3:04 PM", "datetime": "Jan 2, 3:04 PM",
}

func (env Environment) dateFunctions() map[string]function {
	return map[string]function{
		"Now": func(arguments) (any, error) {
			now := env.Now().UTC()
			if !validCalendarYear(now.Year()) {
				return nil, singleDiagnostic("Now", IssueDateOutOfRange, "", "current time outside supported range 0001..9999", "")
			}
			return now.Format("2006-01-02T15:04:05.000Z"), nil
		},
		"Today": func(arguments) (any, error) {
			now := env.Now().In(env.location())
			if !validCalendarYear(now.Year()) {
				return nil, singleDiagnostic("Today", IssueDateOutOfRange, "", "current local date outside supported range 0001..9999", "")
			}
			return isoDay(dayOf(now.Date())), nil
		},
		"FormatDate": func(a arguments) (any, error) {
			parsed, err := env.parse(a.any("date"))
			if err != nil {
				diag := newDiagnosticCollector("FormatDate")
				diag.addError("date", -1, err)
				return nil, diag.err()
			}
			style := a.text("style", "date")
			if style == "iso" {
				return isoDay(parsed.day), nil
			}
			layout, ok := dateStyles[style]
			if !ok {
				return nil, singleDiagnostic("FormatDate", IssueInvalidArgument, "style", fmt.Sprintf("unsupported date style %q", style), "")
			}
			if style == "time" || style == "datetime" {
				if !parsed.hasTime {
					return nil, singleDiagnostic(
						"FormatDate",
						IssueDatePrecision,
						"date",
						fmt.Sprintf("style %q requires a date-time or timestamp, got date-only value", style),
						diagnosticValue(a.any("date")),
					)
				}
				return parsed.instant.Format(layout), nil
			}
			if parsed.hasTime {
				return parsed.instant.Format(layout), nil
			}
			return calendar(parsed.day).Format(layout), nil
		},
		"AddDays": func(a arguments) (any, error) {
			diag := newDiagnosticCollector("AddDays")
			parsed, dateErr := env.parse(a.any("date"))
			if dateErr != nil {
				diag.addError("date", -1, dateErr)
			}
			offset, offsetErr := parseStrictInt(a.any("days"))
			if offsetErr != nil {
				diag.addError("days", -1, offsetErr)
			}
			if err := diag.err(); err != nil {
				return nil, err
			}
			target := int64(parsed.day) + offset
			if target < int64(minCalendarDay) || target > int64(maxCalendarDay) {
				return nil, singleDiagnostic(
					"AddDays",
					IssueDateOutOfRange,
					"days",
					"resulting date outside supported range 0001-01-01..9999-12-31",
					fmt.Sprintf("%s + %d days", isoDay(parsed.day), offset),
				)
			}
			return isoDay(int(target)), nil
		},
		"DaysBetween": func(a arguments) (any, error) {
			diag := newDiagnosticCollector("DaysBetween")
			from, fromErr := env.parse(a.any("from"))
			if fromErr != nil {
				diag.addError("from", -1, fromErr)
			}
			to, toErr := env.parse(a.any("to"))
			if toErr != nil {
				diag.addError("to", -1, toErr)
			}
			if err := diag.err(); err != nil {
				return nil, err
			}
			return float64(to.day - from.day), nil
		},
		"AddMonths": func(a arguments) (any, error) {
			diag := newDiagnosticCollector("AddMonths")
			parsed, dateErr := env.parse(a.any("date"))
			if dateErr != nil {
				diag.addError("date", -1, dateErr)
			}
			offset, offsetErr := parseStrictInt(a.any("months"))
			if offsetErr != nil {
				diag.addError("months", -1, offsetErr)
			}
			if err := diag.err(); err != nil {
				return nil, err
			}
			year, month, date := calendar(parsed.day).Date()
			totalMonths := int64(year)*12 + int64(month-1) + offset
			minMonths := int64(minCalendarYear) * 12
			maxMonths := int64(maxCalendarYear)*12 + 11
			if totalMonths < minMonths || totalMonths > maxMonths {
				return nil, singleDiagnostic(
					"AddMonths",
					IssueDateOutOfRange,
					"months",
					"resulting date outside supported range 0001-01-01..9999-12-31",
					fmt.Sprintf("%s + %d months", isoDay(parsed.day), offset),
				)
			}
			targetYear := int(totalMonths / 12)
			targetMonth := time.Month(totalMonths%12 + 1)
			last := daysInMonth(targetYear, targetMonth)
			return isoDay(dayOf(targetYear, targetMonth, min(date, last))), nil
		},
		"MonthsBetween": func(a arguments) (any, error) {
			diag := newDiagnosticCollector("MonthsBetween")
			from, fromErr := env.parse(a.any("from"))
			if fromErr != nil {
				diag.addError("from", -1, fromErr)
			}
			to, toErr := env.parse(a.any("to"))
			if toErr != nil {
				diag.addError("to", -1, toErr)
			}
			if err := diag.err(); err != nil {
				return nil, err
			}
			y1, m1, d1 := calendar(from.day).Date()
			y2, m2, d2 := calendar(to.day).Date()
			months := (y2-y1)*12 + int(m2) - int(m1)
			if months > 0 && d2 < d1 {
				months--
			}
			if months < 0 && d2 > d1 {
				months++
			}
			return float64(months), nil
		},
		"StartOf": func(a arguments) (any, error) {
			diag := newDiagnosticCollector("StartOf")
			parsed, dateErr := env.parse(a.any("date"))
			if dateErr != nil {
				diag.addError("date", -1, dateErr)
			}
			unit := a.text("unit", "")
			if unit != "week" && unit != "month" && unit != "year" {
				diag.add(IssueInvalidArgument, "unit", fmt.Sprintf("unsupported StartOf unit %q", unit), -1, "")
			}
			if err := diag.err(); err != nil {
				return nil, err
			}
			start := periodStart(parsed.day, unit)
			if !validCalendarDay(start) {
				return nil, singleDiagnostic("StartOf", IssueDateOutOfRange, "date", "period start outside supported range 0001..9999", isoDay(parsed.day))
			}
			return isoDay(start), nil
		},
		"Between": func(a arguments) (any, error) {
			return env.between(a)
		},
		"Bucket": func(a arguments) (any, error) {
			return env.bucket(a)
		},
	}
}

func periodStart(day int, unit string) int {
	at := calendar(day)
	switch unit {
	case "week":
		return day - (int(at.Weekday())+6)%7
	case "month":
		return dayOf(at.Year(), at.Month(), 1)
	case "year":
		return dayOf(at.Year(), time.January, 1)
	}
	return day
}

func nextPeriod(start int, unit string) (int, bool) {
	switch unit {
	case "week":
		next := int64(start) + 7
		if next <= int64(start) || next > int64(maxCalendarDay)+7 {
			return 0, false
		}
		return int(next), true
	case "month":
		at := calendar(start)
		year, month := at.Year(), at.Month()
		if year > maxCalendarYear {
			return 0, false
		}
		if month == time.December {
			return dayOf(year+1, time.January, 1), true
		}
		return dayOf(year, month+1, 1), true
	default:
		next := int64(start) + 1
		if next <= int64(start) || next > int64(maxCalendarDay)+1 {
			return 0, false
		}
		return int(next), true
	}
}

func periodSpanCount(first, last int, unit string) int64 {
	if last < first {
		return 0
	}
	switch unit {
	case "week":
		return int64(last-first)/7 + 1
	case "month":
		y1, m1, _ := calendar(first).Date()
		y2, m2, _ := calendar(last).Date()
		return int64((y2-y1)*12+int(m2-m1)) + 1
	default:
		return int64(last-first) + 1
	}
}

func (env Environment) bucket(a arguments) (any, error) {
	diag := newDiagnosticCollector("Bucket")
	rows := a.list("rows")
	dateField := a.text("dateField", "")
	unit := a.text("unit", "day")
	field := a.text("field", "")
	how := defaultAggregate(a)

	if unit != "day" && unit != "week" && unit != "month" {
		diag.add(IssueInvalidArgument, "unit", fmt.Sprintf("unsupported Bucket unit %q", unit), -1, "")
	}
	if err := validateAggregateKind(how); err != nil {
		diag.addError("agg", -1, err)
	}
	if len(rows) == 0 {
		if _, err := parsePath(dateField); err != nil {
			diag.addError(dateField, -1, err)
		}
		if how != "count" {
			if _, err := parsePath(field); err != nil {
				diag.addError(field, -1, err)
			}
		}
		if err := diag.err(); err != nil {
			return nil, err
		}
		return []any{}, nil
	}

	periods := map[int][]indexedRow{}
	var starts []int
	for i, row := range rows {
		raw, exists, err := readPath(row, dateField)
		if err != nil {
			diag.addError(dateField, i, err)
			continue
		}
		if !exists {
			diag.add(IssueMissingField, dateField, "missing date field", i, "")
			continue
		}
		parsed, err := env.parse(raw)
		if err != nil {
			diag.addError(dateField, i, err)
			continue
		}
		if unit == "day" || unit == "week" || unit == "month" {
			start := periodStart(parsed.day, unit)
			if !validCalendarDay(start) {
				diag.add(IssueDateOutOfRange, dateField, "period start outside supported range 0001..9999", i, isoDay(parsed.day))
				continue
			}
			if _, seen := periods[start]; !seen {
				starts = append(starts, start)
			}
			periods[start] = append(periods[start], indexedRow{index: i, row: row})
		}
	}

	if how != "count" && diag.err() != nil {
		aggregateRows(indexAllRows(rows), field, how, diag)
		return nil, diag.err()
	}
	if err := diag.err(); err != nil {
		return nil, err
	}

	sort.Ints(starts)
	label := func(start int) string {
		if unit == "month" {
			return isoMonth(start)
		}
		return isoDay(start)
	}

	if how == "sum" || how == "count" {
		span := periodSpanCount(starts[0], starts[len(starts)-1], unit)
		if span > maxItems {
			return nil, singleDiagnostic("Bucket", IssueLimitExceeded, dateField, fmt.Sprintf("date span covers %d %s periods, exceeding limit of %d", span, unit, maxItems), "")
		}
		out := make([]any, 0, int(span))
		for start := starts[0]; start <= starts[len(starts)-1]; {
			if members, ok := periods[start]; ok {
				val, _ := aggregateRows(members, field, how, diag)
				out = append(out, object("key", label(start), "value", val))
			} else {
				out = append(out, object("key", label(start), "value", 0.0))
			}
			if len(out) > maxItems {
				return nil, singleDiagnostic("Bucket", IssueLimitExceeded, dateField, fmt.Sprintf("more than %d periods", maxItems), "")
			}
			next, ok := nextPeriod(start, unit)
			if !ok || next <= start {
				break
			}
			start = next
		}
		if err := diag.err(); err != nil {
			return nil, err
		}
		return out, nil
	}

	if len(starts) > maxItems {
		return nil, singleDiagnostic("Bucket", IssueLimitExceeded, dateField, fmt.Sprintf("more than %d periods", maxItems), "")
	}
	out := make([]any, 0, len(starts))
	for _, start := range starts {
		val, _ := aggregateRows(periods[start], field, how, diag)
		out = append(out, object("key", label(start), "value", val))
	}
	if err := diag.err(); err != nil {
		return nil, err
	}
	return out, nil
}

type betweenDomain int

const (
	domainNone betweenDomain = iota
	domainNumber
	domainDate
	domainText
)

type boundInfo struct {
	present     bool
	raw         any
	isFloat     bool
	isNumber    bool
	numVal      float64
	isDate      bool
	dateVal     moment
	dateAttempt bool
	dateErr     error
	isText      bool
	textVal     string
}

func (env Environment) classifyBound(value any, name string, diag *diagnosticCollector) (boundInfo, bool) {
	if value == nil {
		return boundInfo{}, true
	}
	info := boundInfo{present: true, raw: value}
	switch v := value.(type) {
	case float64:
		num, status := parseNumber(v)
		if status != numOK {
			recordNumberIssue(diag, name, -1, value, status)
			return info, false
		}
		info.isFloat = true
		info.isNumber = true
		info.numVal = num
		return info, true
	case string:
		num, status := parseNumber(v)
		if status == numNonFinite {
			recordNumberIssue(diag, name, -1, value, status)
			return info, false
		}
		if status == numOK {
			info.isNumber = true
			info.numVal = num
			info.isText = true
			info.textVal = v
			return info, true
		}
		parsed, err := env.parse(v)
		if err == nil {
			info.isDate = true
			info.dateVal = parsed
			return info, true
		}
		if HasIssueCode(err, IssueAmbiguousDate) || HasIssueCode(err, IssueDSTGap) || HasIssueCode(err, IssueDateOutOfRange) || looksLikeDateAttempt(v) {
			info.dateAttempt = true
			info.dateErr = err
			diag.addError(name, -1, err)
			return info, false
		}
		info.isText = true
		info.textVal = v
		return info, true
	default:
		diag.add(IssueTypeMismatch, name, "bound must be a number, date, or string", -1, diagnosticValue(value))
		return info, false
	}
}

func (env Environment) rowsSuggestDates(values []any) bool {
	for _, value := range values {
		str, ok := value.(string)
		if !ok {
			continue
		}
		if _, status := parseNumber(str); status == numOK {
			continue
		}
		if _, err := env.parse(str); err == nil {
			return true
		}
		if looksLikeDateAttempt(str) {
			return true
		}
	}
	return false
}

func (env Environment) inferBetweenDomain(minB, maxB boundInfo, rowValues []any, diag *diagnosticCollector) (betweenDomain, moment, moment, bool) {
	if !minB.present && !maxB.present {
		return domainNone, moment{}, moment{}, true
	}
	resolveDateBound := func(b boundInfo, name string) (moment, bool) {
		if !b.present {
			return moment{}, true
		}
		if b.isDate {
			return b.dateVal, true
		}
		if b.isFloat {
			parsed, err := env.parse(b.raw)
			if err != nil {
				diag.addError(name, -1, err)
				return moment{}, false
			}
			return parsed, true
		}
		diag.add(IssueInvalidDate, name, "date bound expected", -1, diagnosticValue(b.raw))
		return moment{}, false
	}

	if minB.isDate || maxB.isDate {
		minM, okMin := resolveDateBound(minB, "min")
		maxM, okMax := resolveDateBound(maxB, "max")
		return domainDate, minM, maxM, okMin && okMax
	}

	rowsAreDates := env.rowsSuggestDates(rowValues)
	if rowsAreDates {
		minM, okMin := resolveDateBound(minB, "min")
		maxM, okMax := resolveDateBound(maxB, "max")
		return domainDate, minM, maxM, okMin && okMax
	}

	if minB.present && maxB.present {
		if minB.isNumber && maxB.isNumber {
			return domainNumber, moment{}, moment{}, true
		}
		if minB.isText && maxB.isText && !minB.isFloat && !maxB.isFloat {
			return domainText, moment{}, moment{}, true
		}
		diag.add(IssueTypeMismatch, "min/max", "incompatible bound types", -1, fmt.Sprintf("%s and %s", diagnosticValue(minB.raw), diagnosticValue(maxB.raw)))
		return domainNone, moment{}, moment{}, false
	}

	only := minB
	if !only.present {
		only = maxB
	}
	if only.isNumber {
		return domainNumber, moment{}, moment{}, true
	}
	return domainText, moment{}, moment{}, true
}

func compareMomentLower(value, lower moment) (bool, bool) {
	if value.hasTime && lower.hasTime {
		return !value.instant.Before(lower.instant), true
	}
	if !lower.hasTime {
		return value.day >= lower.day, true
	}
	if value.day < lower.day {
		return false, true
	}
	if value.day > lower.day {
		return true, true
	}
	return false, false
}

func compareMomentUpper(value, upper moment) (bool, bool) {
	if value.hasTime && upper.hasTime {
		return !value.instant.After(upper.instant), true
	}
	if !upper.hasTime {
		return value.day <= upper.day, true
	}
	if value.day > upper.day {
		return false, true
	}
	if value.day < upper.day {
		return true, true
	}
	return false, false
}

func (env Environment) between(a arguments) (any, error) {
	diag := newDiagnosticCollector("Between")
	rows := a.list("rows")
	field := a.text("field", "")

	minBound, minOK := env.classifyBound(a.any("min"), "min", diag)
	maxBound, maxOK := env.classifyBound(a.any("max"), "max", diag)

	if len(rows) == 0 {
		if _, err := parsePath(field); err != nil {
			diag.addError(field, -1, err)
		}
		if minOK && maxOK {
			env.inferBetweenDomain(minBound, maxBound, nil, diag)
		}
		if err := diag.err(); err != nil {
			return nil, err
		}
		return []any{}, nil
	}

	extracted := make([]any, len(rows))
	extractedOK := make([]bool, len(rows))
	for i, row := range rows {
		raw, exists, err := readPath(row, field)
		if err != nil {
			diag.addError(field, i, err)
			continue
		}
		if !exists {
			diag.add(IssueMissingField, field, "missing field", i, "")
			continue
		}
		if raw == nil {
			diag.add(IssueNullValue, field, "null value", i, "null")
			continue
		}
		extracted[i] = raw
		extractedOK[i] = true
	}

	if !minOK || !maxOK {
		return nil, diag.err()
	}

	domain, minDate, maxDate, domainOK := env.inferBetweenDomain(minBound, maxBound, extracted, diag)
	if !domainOK {
		return nil, diag.err()
	}

	out := []any{}
	for i, row := range rows {
		if !extractedOK[i] {
			continue
		}
		raw := extracted[i]
		switch domain {
		case domainNone:
			if f, ok := raw.(float64); ok && (math.IsNaN(f) || math.IsInf(f, 0)) {
				diag.add(IssueNonFiniteNumber, field, "non-finite numeric value", i, numeral(f))
				continue
			}
			out = append(out, row)
		case domainNumber:
			num, status := parseNumber(raw)
			if status != numOK {
				recordNumberIssue(diag, field, i, raw, status)
				continue
			}
			if (!minBound.present || num >= minBound.numVal) && (!maxBound.present || num <= maxBound.numVal) {
				out = append(out, row)
			}
		case domainDate:
			parsed, err := env.parse(raw)
			if err != nil {
				diag.addError(field, i, err)
				continue
			}
			keep := true
			if minBound.present {
				pass, exact := compareMomentLower(parsed, minDate)
				if !exact {
					diag.add(IssueDatePrecision, field, "cannot compare date-only value against time-specific min bound on the same day", i, diagnosticValue(raw))
					continue
				}
				keep = keep && pass
			}
			if maxBound.present {
				pass, exact := compareMomentUpper(parsed, maxDate)
				if !exact {
					diag.add(IssueDatePrecision, field, "cannot compare date-only value against time-specific max bound on the same day", i, diagnosticValue(raw))
					continue
				}
				keep = keep && pass
			}
			if keep {
				out = append(out, row)
			}
		case domainText:
			str, ok := raw.(string)
			if !ok {
				diag.add(IssueTypeMismatch, field, "expected string value for text comparison", i, diagnosticValue(raw))
				continue
			}
			if (!minBound.present || strings.Compare(str, minBound.textVal) >= 0) && (!maxBound.present || strings.Compare(str, maxBound.textVal) <= 0) {
				out = append(out, row)
			}
		}
	}
	if err := diag.err(); err != nil {
		return nil, err
	}
	return out, nil
}

func formatBinEdge(edge float64, places int) string {
	if edge == 0 {
		return "0"
	}
	if places > 0 {
		scale := math.Pow(10, float64(places))
		if !math.IsInf(scale, 0) && math.Abs(edge) <= math.MaxFloat64/scale/2 {
			rounded := math.Round(edge*scale) / scale
			if !math.IsNaN(rounded) && !math.IsInf(rounded, 0) {
				return numeral(normalizeZero(rounded))
			}
		}
	}
	return numeral(normalizeZero(edge))
}

func expandSingletonHigh(low float64) (float64, bool) {
	if high := low + 1; high > low && !math.IsInf(high, 0) {
		return high, true
	}
	if low == 0 {
		return 1, true
	}
	_, exp := math.Frexp(math.Abs(low))
	step := math.Ldexp(1, exp-40)
	if high := low + step; high > low && !math.IsInf(high, 0) {
		return high, true
	}
	return 0, false
}

func expandSingletonLow(high float64) (float64, bool) {
	if low := high - 1; low < high && !math.IsInf(low, 0) {
		return low, true
	}
	if high == 0 {
		return -1, true
	}
	_, exp := math.Frexp(math.Abs(high))
	step := math.Ldexp(1, exp-40)
	if low := high - step; low < high && !math.IsInf(low, 0) {
		return low, true
	}
	return 0, false
}

func readNumericSeries(op string, rows []any, field string) ([]float64, error) {
	diag := newDiagnosticCollector(op)
	if len(rows) == 0 {
		if _, err := parsePath(field); err != nil {
			diag.addError(field, -1, err)
		}
		return nil, diag.err()
	}
	values := make([]float64, len(rows))
	for i, row := range rows {
		raw, exists, err := readPath(row, field)
		if err != nil {
			diag.addError(field, i, err)
			continue
		}
		if !exists {
			diag.add(IssueMissingField, field, "missing field", i, "")
			continue
		}
		num, status := parseNumber(raw)
		if status != numOK {
			recordNumberIssue(diag, field, i, raw, status)
			continue
		}
		values[i] = num
	}
	if err := diag.err(); err != nil {
		return nil, err
	}
	return values, nil
}

func readNumberList(op string, list []any, field string) ([]float64, error) {
	diag := newDiagnosticCollector(op)
	if len(list) == 0 {
		return nil, nil
	}
	values := make([]float64, 0, len(list))
	for i, item := range list {
		num, status := parseNumber(item)
		if status != numOK {
			recordNumberIssue(diag, field, i, item, status)
			continue
		}
		values = append(values, num)
	}
	if err := diag.err(); err != nil {
		return nil, err
	}
	return values, nil
}

var dataFunctions = map[string]function{
	"GroupBy": func(a arguments) (any, error) {
		diag := newDiagnosticCollector("GroupBy")
		rows := a.list("rows")
		keyField := a.text("key", "")
		field := a.text("field", "")
		how := defaultAggregate(a)

		if err := validateAggregateKind(how); err != nil {
			diag.addError("agg", -1, err)
		}
		if len(rows) == 0 {
			if _, err := parsePath(keyField); err != nil {
				diag.addError(keyField, -1, err)
			}
			if how != "count" {
				if _, err := parsePath(field); err != nil {
					diag.addError(field, -1, err)
				}
			}
			if err := diag.err(); err != nil {
				return nil, err
			}
			return []any{}, nil
		}

		indexed := indexAllRows(rows)
		grouped := collectGroups(indexed, keyField, diag)
		if diag.err() != nil {
			if how != "count" {
				aggregateRows(indexed, field, how, diag)
			}
			return nil, diag.err()
		}

		out := make([]any, 0, len(grouped))
		for _, g := range grouped {
			val, _ := aggregateRows(g.rows, field, how, diag)
			out = append(out, object("key", g.key, "value", val))
		}
		if err := diag.err(); err != nil {
			return nil, err
		}
		return out, nil
	},
	"Pivot": func(a arguments) (any, error) {
		diag := newDiagnosticCollector("Pivot")
		rows := a.list("rows")
		rowKey := a.text("rowKey", "")
		colKey := a.text("colKey", "")
		field := a.text("field", "")
		how := defaultAggregate(a)

		if err := validateAggregateKind(how); err != nil {
			diag.addError("agg", -1, err)
		}
		if len(rows) == 0 {
			if _, err := parsePath(rowKey); err != nil {
				diag.addError(rowKey, -1, err)
			}
			if _, err := parsePath(colKey); err != nil {
				diag.addError(colKey, -1, err)
			}
			if how != "count" {
				if _, err := parsePath(field); err != nil {
					diag.addError(field, -1, err)
				}
			}
			if err := diag.err(); err != nil {
				return nil, err
			}
			return []any{}, nil
		}

		indexed := indexAllRows(rows)
		rowGroups := collectGroups(indexed, rowKey, diag)
		colGroups := collectGroups(indexed, colKey, diag)
		columns := collectPivotColumns(colGroups, colKey, diag)
		if diag.err() != nil {
			if how != "count" {
				aggregateRows(indexed, field, how, diag)
			}
			return nil, diag.err()
		}

		var emptyCell any
		if how == "sum" || how == "count" {
			emptyCell = 0.0
		}

		out := make([]any, 0, len(rowGroups))
		for _, rg := range rowGroups {
			row := object("key", rg.key)
			for _, col := range columns {
				row.Set(col.name, emptyCell)
			}
			cells := collectGroups(rg.rows, colKey, diag)
			for _, cell := range cells {
				val, _ := aggregateRows(cell.rows, field, how, diag)
				row.Set(text(cell.key), val)
			}
			out = append(out, row)
		}
		if err := diag.err(); err != nil {
			return nil, err
		}
		return out, nil
	},
	"Top": func(a arguments) (any, error) {
		diag := newDiagnosticCollector("Top")
		rows := a.list("rows")
		field := a.text("field", "")
		direction := a.text("direction", "desc")
		if direction != "desc" && direction != "asc" {
			diag.add(IssueInvalidArgument, "direction", fmt.Sprintf("unsupported direction %q", direction), -1, "")
		}
		n, nErr := parseStrictInt(a.any("n"))
		if nErr != nil {
			diag.addError("n", -1, nErr)
		} else if n < 0 {
			diag.add(IssueInvalidArgument, "n", "n must be zero or greater", -1, strconv.FormatInt(n, 10))
		}
		if len(rows) == 0 {
			if _, err := parsePath(field); err != nil {
				diag.addError(field, -1, err)
			}
			if err := diag.err(); err != nil {
				return nil, err
			}
			return []any{}, nil
		}

		type ranked struct {
			row   any
			value float64
			known bool
		}
		order := make([]ranked, len(rows))
		for i, row := range rows {
			raw, exists, err := readPath(row, field)
			if err != nil {
				diag.addError(field, i, err)
				continue
			}
			if !exists {
				diag.add(IssueMissingField, field, "missing field", i, "")
				continue
			}
			if raw == nil {
				order[i] = ranked{row: row, known: false}
				continue
			}
			num, status := parseNumber(raw)
			if status != numOK {
				recordNumberIssue(diag, field, i, raw, status)
				continue
			}
			order[i] = ranked{row: row, value: num, known: true}
		}
		if err := diag.err(); err != nil {
			return nil, err
		}

		ascending := direction == "asc"
		sort.SliceStable(order, func(i, j int) bool {
			if !order[i].known || !order[j].known {
				return order[i].known && !order[j].known
			}
			if ascending {
				return order[i].value < order[j].value
			}
			return order[i].value > order[j].value
		})
		limit := len(order)
		if n < int64(limit) {
			limit = int(n)
		}
		out := make([]any, limit)
		for i := 0; i < limit; i++ {
			out[i] = order[i].row
		}
		return out, nil
	},
	"Cumulative": func(a arguments) (any, error) {
		rows := a.list("rows")
		field := a.text("field", "")
		values, err := readNumericSeries("Cumulative", rows, field)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return []any{}, nil
		}
		diag := newDiagnosticCollector("Cumulative")
		out := make([]any, len(rows))
		total := 0.0
		for i, row := range rows {
			total += values[i]
			if math.IsNaN(total) || math.IsInf(total, 0) {
				diag.add(IssueNumericOverflow, field, "running total overflowed finite range", i, "")
				break
			}
			next := normalizeZero(total)
			if field == "" {
				out[i] = next
			} else {
				updated, setErr := setPath(row, field, next, false)
				if setErr != nil {
					diag.addError(field, i, setErr)
					continue
				}
				out[i] = updated
			}
		}
		if err := diag.err(); err != nil {
			return nil, err
		}
		return out, nil
	},
	"MovingAvg": func(a arguments) (any, error) {
		diag := newDiagnosticCollector("MovingAvg")
		rows := a.list("rows")
		field := a.text("field", "")
		windowRaw, winErr := parseStrictInt(a.any("window"))
		if winErr != nil {
			diag.addError("window", -1, winErr)
		} else if windowRaw < 1 {
			diag.add(IssueInvalidArgument, "window", "window must be at least 1", -1, strconv.FormatInt(windowRaw, 10))
		}
		values, valErr := readNumericSeries("MovingAvg", rows, field)
		if valErr != nil {
			diag.addError(field, -1, valErr)
		}
		if err := diag.err(); err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return []any{}, nil
		}
		window := len(rows)
		if windowRaw < int64(window) {
			window = int(windowRaw)
		}
		out := make([]any, len(rows))
		for i, row := range rows {
			from := max(0, i-window+1)
			avg, meanErr := safeMean(values[from : i+1])
			if meanErr != nil {
				diag.addError(field, i, meanErr)
				continue
			}
			if field == "" {
				out[i] = avg
			} else {
				updated, setErr := setPath(row, field, avg, false)
				if setErr != nil {
					diag.addError(field, i, setErr)
					continue
				}
				out[i] = updated
			}
		}
		if err := diag.err(); err != nil {
			return nil, err
		}
		return out, nil
	},
	"Change": func(a arguments) (any, error) {
		diag := newDiagnosticCollector("Change")
		current, curStatus := parseNumber(a.any("current"))
		if curStatus != numOK {
			recordNumberIssue(diag, "current", -1, a.any("current"), curStatus)
		}
		previous, prevStatus := parseNumber(a.any("previous"))
		if prevStatus != numOK {
			recordNumberIssue(diag, "previous", -1, a.any("previous"), prevStatus)
		}
		if err := diag.err(); err != nil {
			return nil, err
		}
		if previous == 0 {
			return nil, nil
		}
		absPrev := math.Abs(previous)
		diff := current - previous
		var ratio float64
		if math.IsInf(diff, 0) {
			ratio = current/absPrev - previous/absPrev
		} else {
			ratio = diff / absPrev
		}
		percent := ratio * 100
		if math.IsNaN(percent) || math.IsInf(percent, 0) {
			return nil, singleDiagnostic("Change", IssueNumericOverflow, "", "percent change overflowed finite range", "")
		}
		return normalizeZero(percent), nil
	},
	"Histogram": func(a arguments) (any, error) {
		diag := newDiagnosticCollector("Histogram")
		binsRaw, binsErr := parseStrictInt(a.any("bins"))
		if binsErr != nil {
			diag.addError("bins", -1, binsErr)
		} else if binsRaw < 1 || binsRaw > 500 {
			diag.add(IssueInvalidArgument, "bins", "bins must be from 1 to 500", -1, strconv.FormatInt(binsRaw, 10))
		}
		values, valErr := readNumberList("Histogram", a.list("values"), "values")
		if valErr != nil {
			diag.addError("values", -1, valErr)
		}

		hasMin := a.has("min")
		hasMax := a.has("max")
		var explicitMin, explicitMax float64
		if hasMin {
			num, status := parseNumber(a.any("min"))
			if status != numOK {
				recordNumberIssue(diag, "min", -1, a.any("min"), status)
			} else {
				explicitMin = num
			}
		}
		if hasMax {
			num, status := parseNumber(a.any("max"))
			if status != numOK {
				recordNumberIssue(diag, "max", -1, a.any("max"), status)
			} else {
				explicitMax = num
			}
		}
		if err := diag.err(); err != nil {
			return nil, err
		}

		bins := int(binsRaw)
		low, high := 0.0, 1.0
		if len(values) > 0 {
			low, high = values[0], values[0]
			for _, value := range values[1:] {
				low, high = min(low, value), max(high, value)
			}
		}
		switch {
		case hasMin && hasMax:
			if explicitMax <= explicitMin {
				return nil, singleDiagnostic("Histogram", IssueInvalidArgument, "min/max", "max must be greater than min", fmt.Sprintf("min=%s, max=%s", numeral(explicitMin), numeral(explicitMax)))
			}
			low, high = explicitMin, explicitMax
		case hasMin:
			low = explicitMin
			if len(values) == 0 {
				var ok bool
				high, ok = expandSingletonHigh(low)
				if !ok {
					return nil, singleDiagnostic("Histogram", IssueNumericOverflow, "min", "cannot form non-empty range from min", numeral(low))
				}
			} else if low > high {
				return nil, singleDiagnostic("Histogram", IssueInvalidArgument, "min", "min exceeds maximum value in data", fmt.Sprintf("min=%s, dataMax=%s", numeral(low), numeral(high)))
			} else if low == high {
				var ok bool
				high, ok = expandSingletonHigh(low)
				if !ok {
					return nil, singleDiagnostic("Histogram", IssueNumericOverflow, "min", "cannot form non-empty range from min", numeral(low))
				}
			}
		case hasMax:
			high = explicitMax
			if len(values) == 0 {
				var ok bool
				low, ok = expandSingletonLow(high)
				if !ok {
					return nil, singleDiagnostic("Histogram", IssueNumericOverflow, "max", "cannot form non-empty range from max", numeral(high))
				}
			} else if high < low {
				return nil, singleDiagnostic("Histogram", IssueInvalidArgument, "max", "max is less than minimum value in data", fmt.Sprintf("max=%s, dataMin=%s", numeral(high), numeral(low)))
			} else if high == low {
				var ok bool
				low, ok = expandSingletonLow(high)
				if !ok {
					return nil, singleDiagnostic("Histogram", IssueNumericOverflow, "max", "cannot form non-empty range from max", numeral(high))
				}
			}
		default:
			if len(values) > 0 && high == low {
				var ok bool
				high, ok = expandSingletonHigh(low)
				if !ok {
					return nil, singleDiagnostic("Histogram", IssueNumericOverflow, "values", "cannot form non-empty range around value", numeral(low))
				}
			}
		}

		width := high/float64(bins) - low/float64(bins)
		if !(width > 0) || math.IsNaN(width) || math.IsInf(width, 0) {
			return nil, singleDiagnostic("Histogram", IssueNumericOverflow, "", "bin width is not a positive finite number", fmt.Sprintf("min=%s, max=%s, bins=%d", numeral(low), numeral(high), bins))
		}
		places := min(100, max(0, 1-int(math.Floor(math.Log10(width)))))
		counts := make([]float64, bins)
		for _, value := range values {
			if value < low || value > high {
				continue
			}
			var rawIdx float64
			if diff := value - low; !math.IsInf(diff, 0) {
				rawIdx = diff / width
			} else {
				rawIdx = value/width - low/width
			}
			idx := int(math.Floor(rawIdx))
			if idx < 0 {
				idx = 0
			} else if idx >= bins {
				idx = bins - 1
			}
			counts[idx]++
		}
		out := make([]any, bins)
		for i, count := range counts {
			frac := float64(i) / float64(bins)
			edge := low*(1-frac) + high*frac
			if i == 0 {
				edge = low
			}
			out[i] = object("key", formatBinEdge(edge, places), "value", count)
		}
		return out, nil
	},
	"Stats": func(a arguments) (any, error) {
		values, err := readNumberList("Stats", a.list("values"), "values")
		if err != nil {
			return nil, err
		}
		count := len(values)
		if count == 0 {
			return object("count", 0.0, "min", 0.0, "max", 0.0, "mean", 0.0, "median", 0.0, "stdev", 0.0), nil
		}
		minVal, maxVal, mean, median, stdev, err := safeStats(values)
		if err != nil {
			diag := newDiagnosticCollector("Stats")
			diag.addError("values", -1, err)
			return nil, diag.err()
		}
		return object("count", float64(count), "min", minVal, "max", maxVal, "mean", mean, "median", median, "stdev", stdev), nil
	},
}
