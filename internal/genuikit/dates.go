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

	isoMonthOnlyRe  = regexp.MustCompile(`^(\d{4})-(\d{2})$`)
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

type datePrecision int

const (
	precMonth datePrecision = iota + 1
	precDay
	precInstant
)

type moment struct {
	prec    datePrecision
	year    int
	month   time.Month
	day     int
	instant time.Time
}

func (m moment) monthKey() int {
	return m.year*12 + int(m.month-1)
}

func formatMonthKey(key int) string {
	return fmt.Sprintf("%04d-%02d", key/12, key%12+1)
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

func resolveLocalWallTime(year int, month time.Month, day, hour, minute, second, nsec int, loc *time.Location) (moment, string) {
	if !validCalendarYear(year) {
		return moment{}, "date year outside supported range 0001..9999"
	}
	instant := time.Date(year, month, day, hour, minute, second, nsec, loc)
	if instant.Year() != year || instant.Month() != month || instant.Day() != day ||
		instant.Hour() != hour || instant.Minute() != minute || instant.Second() != second ||
		instant.Nanosecond() != nsec {
		return moment{}, "non-existent local wall time in DST gap"
	}
	return moment{
		prec:    precInstant,
		year:    year,
		month:   month,
		day:     dayOf(year, month, day),
		instant: instant,
	}, ""
}

func parseISOInstant(match []string, loc *time.Location) (moment, string) {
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
		return moment{}, "date year outside supported range 0001..9999"
	}
	if monthNum < 1 || monthNum > 12 || dayNum < 1 || dayNum > daysInMonth(year, time.Month(monthNum)) {
		return moment{}, "invalid calendar date"
	}
	if hour == 24 && minute == 0 && second == 0 && nsec == 0 {
		return moment{}, "ISO 24:00 end-of-day is unsupported; use 00:00:00 on the next day or 23:59:59"
	}
	if hour > 23 || minute > 59 || second > 59 {
		return moment{}, "invalid time of day"
	}
	if match[9] != "" {
		instant := time.Date(year, time.Month(monthNum), dayNum, hour, minute, second, nsec, time.UTC).In(loc)
		if !validCalendarYear(instant.Year()) {
			return moment{}, "local date outside supported range 0001..9999"
		}
		y, mo, d := instant.Date()
		return moment{prec: precInstant, year: y, month: mo, day: dayOf(y, mo, d), instant: instant}, ""
	}
	if match[10] != "" {
		offHour, _ := strconv.Atoi(match[11])
		offMin, _ := strconv.Atoi(match[12])
		if offHour > 23 || offMin > 59 {
			return moment{}, "invalid timezone offset"
		}
		offsetSeconds := offHour*3600 + offMin*60
		if match[10] == "-" {
			offsetSeconds = -offsetSeconds
		}
		zone := time.FixedZone("", offsetSeconds)
		instant := time.Date(year, time.Month(monthNum), dayNum, hour, minute, second, nsec, zone).In(loc)
		if !validCalendarYear(instant.Year()) {
			return moment{}, "local date outside supported range 0001..9999"
		}
		y, mo, d := instant.Date()
		return moment{prec: precInstant, year: y, month: mo, day: dayOf(y, mo, d), instant: instant}, ""
	}
	return resolveLocalWallTime(year, time.Month(monthNum), dayNum, hour, minute, second, nsec, loc)
}

func parseRFC1123Strict(trimmed string, loc *time.Location) (moment, bool, string) {
	if instant, err := time.Parse(time.RFC1123Z, trimmed); err == nil {
		prefix, _, _ := strings.Cut(trimmed, ",")
		if prefix != instant.Weekday().String()[:3] {
			return moment{}, true, "weekday does not match calendar date"
		}
		local := instant.In(loc)
		if !validCalendarYear(instant.Year()) || !validCalendarYear(local.Year()) {
			return moment{}, true, "date year outside supported range 0001..9999"
		}
		y, mo, d := local.Date()
		return moment{prec: precInstant, year: y, month: mo, day: dayOf(y, mo, d), instant: local}, true, ""
	}
	if instant, err := time.Parse(time.RFC1123, trimmed); err == nil {
		zoneName, _ := instant.Zone()
		if zoneName != "GMT" && zoneName != "UTC" {
			return moment{}, true, "ambiguous timezone abbreviation"
		}
		utc := time.Date(instant.Year(), instant.Month(), instant.Day(), instant.Hour(), instant.Minute(), instant.Second(), instant.Nanosecond(), time.UTC)
		prefix, _, _ := strings.Cut(trimmed, ",")
		if prefix != utc.Weekday().String()[:3] {
			return moment{}, true, "weekday does not match calendar date"
		}
		local := utc.In(loc)
		if !validCalendarYear(utc.Year()) || !validCalendarYear(local.Year()) {
			return moment{}, true, "date year outside supported range 0001..9999"
		}
		y, mo, d := local.Date()
		return moment{prec: precInstant, year: y, month: mo, day: dayOf(y, mo, d), instant: local}, true, ""
	}
	return moment{}, false, ""
}

func (env Environment) parseDate(value any) (moment, string) {
	loc := env.location()
	switch v := value.(type) {
	case nil:
		return moment{}, "null date value"
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return moment{}, "non-finite timestamp"
		}
		if math.Trunc(v) != v {
			return moment{}, "timestamp must be a whole number of milliseconds"
		}
		if v < float64(minTimestampMs-daySeconds*1000) || v > float64(maxTimestampMs+daySeconds*1000) {
			return moment{}, "timestamp outside supported range 0001..9999"
		}
		instant := time.UnixMilli(int64(v)).In(loc)
		if !validCalendarYear(instant.Year()) {
			return moment{}, "timestamp local date outside supported range 0001..9999"
		}
		y, mo, d := instant.Date()
		return moment{prec: precInstant, year: y, month: mo, day: dayOf(y, mo, d), instant: instant}, ""
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return moment{}, "empty date string"
		}
		if outOfRangeYrRe.MatchString(trimmed) {
			return moment{}, "date year outside supported range 0001..9999"
		}
		if ambiguousNumRe.MatchString(trimmed) {
			return moment{}, "ambiguous numeric date; use YYYY-MM-DD or ISO 8601"
		}
		if match := isoMonthOnlyRe.FindStringSubmatch(trimmed); match != nil {
			year, _ := strconv.Atoi(match[1])
			monthNum, _ := strconv.Atoi(match[2])
			if !validCalendarYear(year) {
				return moment{}, "date year outside supported range 0001..9999"
			}
			if monthNum < 1 || monthNum > 12 {
				return moment{}, "invalid calendar month"
			}
			return moment{prec: precMonth, year: year, month: time.Month(monthNum)}, ""
		}
		if isoDateOnlyRe.MatchString(trimmed) {
			day, err := time.Parse("2006-01-02", trimmed)
			if err != nil {
				return moment{}, "invalid calendar date"
			}
			if !validCalendarYear(day.Year()) {
				return moment{}, "date year outside supported range 0001..9999"
			}
			y, mo, d := day.Date()
			return moment{prec: precDay, year: y, month: mo, day: dayOf(y, mo, d)}, ""
		}
		if slashYearDateRe.MatchString(trimmed) {
			day, err := time.Parse("2006/01/02", trimmed)
			if err != nil {
				return moment{}, "invalid calendar date"
			}
			if !validCalendarYear(day.Year()) {
				return moment{}, "date year outside supported range 0001..9999"
			}
			y, mo, d := day.Date()
			return moment{prec: precDay, year: y, month: mo, day: dayOf(y, mo, d)}, ""
		}
		if match := isoDateTimeRe.FindStringSubmatch(trimmed); match != nil {
			return parseISOInstant(match, loc)
		}
		if parsed, matched, reason := parseRFC1123Strict(trimmed, loc); matched {
			return parsed, reason
		}
		for _, layout := range namedDateOnlyLayouts {
			if day, err := time.Parse(layout, trimmed); err == nil {
				if !validCalendarYear(day.Year()) {
					return moment{}, "date year outside supported range 0001..9999"
				}
				y, mo, d := day.Date()
				return moment{prec: precDay, year: y, month: mo, day: dayOf(y, mo, d)}, ""
			}
		}
		for _, layout := range namedLocalDateTimeLayouts {
			if wall, err := time.Parse(layout, trimmed); err == nil {
				return resolveLocalWallTime(
					wall.Year(), wall.Month(), wall.Day(),
					wall.Hour(), wall.Minute(), wall.Second(), wall.Nanosecond(),
					loc,
				)
			}
		}
	}
	return moment{}, "invalid date"
}

func (env Environment) parseDay(value any) (moment, string) {
	parsed, reason := env.parseDate(value)
	if reason != "" {
		return moment{}, reason
	}
	if parsed.prec == precMonth {
		return moment{}, "month-only date lacks a calendar day"
	}
	return parsed, ""
}

func looksLikeCalendarDateAttempt(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	return isoDatePrefixRe.MatchString(trimmed) ||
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
				return nil, singleIssue("Now", "", "current time outside supported range 0001..9999", "")
			}
			return now.Format("2006-01-02T15:04:05.000Z"), nil
		},
		"Today": func(arguments) (any, error) {
			now := env.Now().In(env.location())
			if !validCalendarYear(now.Year()) {
				return nil, singleIssue("Today", "", "current local date outside supported range 0001..9999", "")
			}
			return isoDay(dayOf(now.Date())), nil
		},
		"FormatDate": func(a arguments) (any, error) {
			rawDate := a.any("date")
			parsed, reason := env.parseDate(rawDate)
			if reason != "" {
				return nil, singleIssue("FormatDate", "date", reason, valueKind(rawDate))
			}
			style := a.text("style", "date")
			if style == "iso" {
				if parsed.prec == precMonth {
					return nil, singleIssue("FormatDate", "date", "month-only date lacks a calendar day", "string")
				}
				return isoDay(parsed.day), nil
			}
			layout, ok := dateStyles[style]
			if !ok {
				return nil, singleIssue("FormatDate", "style", "unsupported date style", "")
			}
			if style == "month" {
				if parsed.prec == precMonth {
					return time.Date(parsed.year, parsed.month, 1, 0, 0, 0, 0, time.UTC).Format(layout), nil
				}
				if parsed.prec == precInstant {
					return parsed.instant.Format(layout), nil
				}
				return calendar(parsed.day).Format(layout), nil
			}
			if parsed.prec == precMonth {
				return nil, singleIssue("FormatDate", "date", "month-only date lacks a calendar day", "string")
			}
			if style == "time" || style == "datetime" {
				if parsed.prec != precInstant {
					return nil, singleIssue("FormatDate", "date", "style requires a date-time or timestamp", valueKind(rawDate))
				}
				return parsed.instant.Format(layout), nil
			}
			if parsed.prec == precInstant {
				return parsed.instant.Format(layout), nil
			}
			return calendar(parsed.day).Format(layout), nil
		},
		"AddDays": func(a arguments) (any, error) {
			issues := newIssues("AddDays")
			parsed, dateReason := env.parseDay(a.any("date"))
			if dateReason != "" {
				issues.add("date", dateReason, -1, valueKind(a.any("date")))
			}
			offset, offsetReason := parseStrictInt(a.any("days"))
			if offsetReason != "" {
				issues.add("days", offsetReason, -1, valueKind(a.any("days")))
			}
			if err := issues.err(); err != nil {
				return nil, err
			}
			target := int64(parsed.day) + offset
			if target < int64(minCalendarDay) || target > int64(maxCalendarDay) {
				return nil, singleIssue("AddDays", "days", "resulting date outside supported range 0001-01-01..9999-12-31", "number")
			}
			return isoDay(int(target)), nil
		},
		"DaysBetween": func(a arguments) (any, error) {
			issues := newIssues("DaysBetween")
			from, fromReason := env.parseDay(a.any("from"))
			if fromReason != "" {
				issues.add("from", fromReason, -1, valueKind(a.any("from")))
			}
			to, toReason := env.parseDay(a.any("to"))
			if toReason != "" {
				issues.add("to", toReason, -1, valueKind(a.any("to")))
			}
			if err := issues.err(); err != nil {
				return nil, err
			}
			return float64(to.day - from.day), nil
		},
		"AddMonths": func(a arguments) (any, error) {
			issues := newIssues("AddMonths")
			parsed, dateReason := env.parseDay(a.any("date"))
			if dateReason != "" {
				issues.add("date", dateReason, -1, valueKind(a.any("date")))
			}
			offset, offsetReason := parseStrictInt(a.any("months"))
			if offsetReason != "" {
				issues.add("months", offsetReason, -1, valueKind(a.any("months")))
			}
			if err := issues.err(); err != nil {
				return nil, err
			}
			year, month, date := calendar(parsed.day).Date()
			totalMonths := int64(year)*12 + int64(month-1) + offset
			minMonths := int64(minCalendarYear) * 12
			maxMonths := int64(maxCalendarYear)*12 + 11
			if totalMonths < minMonths || totalMonths > maxMonths {
				return nil, singleIssue("AddMonths", "months", "resulting date outside supported range 0001-01-01..9999-12-31", "number")
			}
			targetYear := int(totalMonths / 12)
			targetMonth := time.Month(totalMonths%12 + 1)
			last := daysInMonth(targetYear, targetMonth)
			return isoDay(dayOf(targetYear, targetMonth, min(date, last))), nil
		},
		"MonthsBetween": func(a arguments) (any, error) {
			issues := newIssues("MonthsBetween")
			from, fromReason := env.parseDay(a.any("from"))
			if fromReason != "" {
				issues.add("from", fromReason, -1, valueKind(a.any("from")))
			}
			to, toReason := env.parseDay(a.any("to"))
			if toReason != "" {
				issues.add("to", toReason, -1, valueKind(a.any("to")))
			}
			if err := issues.err(); err != nil {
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
			issues := newIssues("StartOf")
			parsed, dateReason := env.parseDay(a.any("date"))
			if dateReason != "" {
				issues.add("date", dateReason, -1, valueKind(a.any("date")))
			}
			unit := a.text("unit", "")
			if unit != "week" && unit != "month" && unit != "year" {
				issues.add("unit", "unsupported StartOf unit", -1, "")
			}
			if err := issues.err(); err != nil {
				return nil, err
			}
			start := periodStart(parsed.day, unit)
			if !validCalendarDay(start) {
				return nil, singleIssue("StartOf", "date", "period start outside supported range 0001..9999", "")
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

func (env Environment) bucket(a arguments) (any, error) {
	issues := newIssues("Bucket")
	rows := a.list("rows")
	dateFieldName := a.text("dateField", "")
	unit := a.text("unit", "day")
	fieldName := a.text("field", "")
	how := defaultAggregate(a)

	if unit != "day" && unit != "week" && unit != "month" {
		issues.add("unit", "unsupported Bucket unit", -1, "")
	}
	if reason := validateAggregateKind(how); reason != "" {
		issues.add("agg", reason, -1, "")
	}
	datePath, dateErr := compilePath(dateFieldName)
	if dateErr != nil {
		issues.add(dateFieldName, dateErr.Error(), -1, "")
	}
	var fieldPath compiledPath
	if how != "count" {
		var fieldErr error
		fieldPath, fieldErr = compilePath(fieldName)
		if fieldErr != nil {
			issues.add(fieldName, fieldErr.Error(), -1, "")
		}
	}
	if issues.has() {
		return nil, issues.err()
	}
	if len(rows) == 0 {
		return []any{}, nil
	}

	periods := map[int][]indexedRow{}
	var starts []int
	for i, row := range rows {
		raw, exists, reason := datePath.read(row)
		if reason != "" {
			issues.add(datePath.raw, reason, i, valueKind(row))
			continue
		}
		if !exists {
			issues.add(datePath.raw, "missing date field", i, "")
			continue
		}
		parsed, parseReason := env.parseDate(raw)
		if parseReason != "" {
			issues.add(datePath.raw, parseReason, i, valueKind(raw))
			continue
		}
		var key int
		if unit == "month" {
			key = parsed.monthKey()
		} else {
			if parsed.prec == precMonth {
				issues.add(datePath.raw, "month-only date cannot bucket by day or week", i, "string")
				continue
			}
			key = periodStart(parsed.day, unit)
			if !validCalendarDay(key) {
				issues.add(datePath.raw, "period start outside supported range 0001..9999", i, "")
				continue
			}
		}
		if _, seen := periods[key]; !seen {
			starts = append(starts, key)
		}
		periods[key] = append(periods[key], indexedRow{index: i, row: row})
	}

	if issues.has() {
		if how != "count" {
			aggregateRows(indexAllRows(rows), fieldPath, how, issues)
		}
		return nil, issues.err()
	}

	sort.Ints(starts)
	label := func(key int) string {
		if unit == "month" {
			return formatMonthKey(key)
		}
		return isoDay(key)
	}

	if how == "sum" || how == "count" {
		step := 1
		if unit == "week" {
			step = 7
		}
		span := int64(starts[len(starts)-1]-starts[0])/int64(step) + 1
		if span > maxItems {
			return nil, singleIssue("Bucket", datePath.raw, fmt.Sprintf("date span exceeds limit of %d periods", maxItems), "")
		}
		out := make([]any, 0, int(span))
		for key := starts[0]; key <= starts[len(starts)-1]; key += step {
			if members, ok := periods[key]; ok {
				val, _ := aggregateRows(members, fieldPath, how, issues)
				out = append(out, object("key", label(key), "value", val))
			} else {
				out = append(out, object("key", label(key), "value", 0.0))
			}
			if key > starts[len(starts)-1]-step {
				break
			}
		}
		if err := issues.err(); err != nil {
			return nil, err
		}
		return out, nil
	}

	if len(starts) > maxItems {
		return nil, singleIssue("Bucket", datePath.raw, fmt.Sprintf("more than %d periods", maxItems), "")
	}
	out := make([]any, 0, len(starts))
	for _, key := range starts {
		val, _ := aggregateRows(periods[key], fieldPath, how, issues)
		out = append(out, object("key", label(key), "value", val))
	}
	if err := issues.err(); err != nil {
		return nil, err
	}
	return out, nil
}

type betweenDomain int

const (
	domainNone betweenDomain = iota
	domainNumber
	domainDay
	domainMonth
	domainText
)

type boundInfo struct {
	present  bool
	raw      any
	isFloat  bool
	isNumber bool
	numVal   float64
	isDate   bool
	dateVal  moment
	isText   bool
	textVal  string
}

func (env Environment) classifyBound(value any, name string, issues *issueCollector) (boundInfo, bool) {
	if value == nil {
		return boundInfo{}, true
	}
	info := boundInfo{present: true, raw: value}
	switch v := value.(type) {
	case float64:
		num, status := parseNumber(v)
		if status != numOK {
			recordNumberIssue(issues, name, -1, value, status)
			return info, false
		}
		info.isFloat = true
		info.isNumber = true
		info.numVal = num
		return info, true
	case string:
		num, status := parseNumber(v)
		if status == numNonFinite {
			recordNumberIssue(issues, name, -1, value, status)
			return info, false
		}
		if status == numOK {
			info.isNumber = true
			info.numVal = num
			info.isText = true
			info.textVal = v
			return info, true
		}
		parsed, reason := env.parseDate(v)
		if reason == "" {
			info.isDate = true
			info.dateVal = parsed
			return info, true
		}
		if looksLikeCalendarDateAttempt(v) {
			issues.add(name, reason, -1, "string")
			return info, false
		}
		info.isText = true
		info.textVal = v
		return info, true
	default:
		issues.add(name, "bound must be a number, date, or string", -1, valueKind(value))
		return info, false
	}
}

func (env Environment) rowsDatePrecision(values []any) datePrecision {
	var found datePrecision
	for _, value := range values {
		str, ok := value.(string)
		if !ok {
			continue
		}
		if _, status := parseNumber(str); status == numOK {
			continue
		}
		if parsed, reason := env.parseDate(str); reason == "" {
			if parsed.prec == precDay || parsed.prec == precInstant {
				return precDay
			}
			found = precMonth
		}
	}
	return found
}

func (env Environment) inferBetweenDomain(minB, maxB boundInfo, rowValues []any, issues *issueCollector) (betweenDomain, moment, moment, bool) {
	if !minB.present && !maxB.present {
		return domainNone, moment{}, moment{}, true
	}
	resolveDayBound := func(b boundInfo, name string) (moment, bool) {
		if !b.present {
			return moment{}, true
		}
		if b.isDate {
			if b.dateVal.prec == precMonth {
				issues.add(name, "month-only bound cannot mix with full calendar date", -1, "string")
				return moment{}, false
			}
			return b.dateVal, true
		}
		if b.isFloat {
			parsed, reason := env.parseDay(b.raw)
			if reason != "" {
				issues.add(name, reason, -1, "number")
				return moment{}, false
			}
			return parsed, true
		}
		issues.add(name, "invalid date bound", -1, valueKind(b.raw))
		return moment{}, false
	}
	resolveMonthBound := func(b boundInfo, name string) (moment, bool) {
		if !b.present {
			return moment{}, true
		}
		if b.isDate && b.dateVal.prec == precMonth {
			return b.dateVal, true
		}
		issues.add(name, "month-precision bound expected", -1, valueKind(b.raw))
		return moment{}, false
	}

	if (minB.isDate && minB.dateVal.prec != precMonth) || (maxB.isDate && maxB.dateVal.prec != precMonth) {
		minM, okMin := resolveDayBound(minB, "min")
		maxM, okMax := resolveDayBound(maxB, "max")
		return domainDay, minM, maxM, okMin && okMax
	}

	if (minB.isDate && minB.dateVal.prec == precMonth) || (maxB.isDate && maxB.dateVal.prec == precMonth) {
		minM, okMin := resolveMonthBound(minB, "min")
		maxM, okMax := resolveMonthBound(maxB, "max")
		return domainMonth, minM, maxM, okMin && okMax
	}

	if rowPrec := env.rowsDatePrecision(rowValues); rowPrec == precDay {
		minM, okMin := resolveDayBound(minB, "min")
		maxM, okMax := resolveDayBound(maxB, "max")
		return domainDay, minM, maxM, okMin && okMax
	}

	if minB.present && maxB.present {
		if minB.isNumber && maxB.isNumber {
			return domainNumber, moment{}, moment{}, true
		}
		if minB.isText && maxB.isText && !minB.isFloat && !maxB.isFloat {
			return domainText, moment{}, moment{}, true
		}
		issues.add("min/max", "incompatible bound types", -1, "")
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

func (env Environment) between(a arguments) (any, error) {
	issues := newIssues("Between")
	rows := a.list("rows")
	fieldName := a.text("field", "")

	fieldPath, pathErr := compilePath(fieldName)
	if pathErr != nil {
		issues.add(fieldName, pathErr.Error(), -1, "")
	}
	minBound, minOK := env.classifyBound(a.any("min"), "min", issues)
	maxBound, maxOK := env.classifyBound(a.any("max"), "max", issues)

	if len(rows) == 0 {
		if minOK && maxOK {
			env.inferBetweenDomain(minBound, maxBound, nil, issues)
		}
		if err := issues.err(); err != nil {
			return nil, err
		}
		return []any{}, nil
	}
	if pathErr != nil {
		return nil, issues.err()
	}

	extracted := make([]any, len(rows))
	extractedOK := make([]bool, len(rows))
	for i, row := range rows {
		raw, exists, reason := fieldPath.read(row)
		if reason != "" {
			issues.add(fieldPath.raw, reason, i, valueKind(row))
			continue
		}
		if !exists {
			issues.add(fieldPath.raw, "missing field", i, "")
			continue
		}
		if raw == nil {
			issues.add(fieldPath.raw, "null value", i, "null")
			continue
		}
		extracted[i] = raw
		extractedOK[i] = true
	}

	if !minOK || !maxOK {
		return nil, issues.err()
	}

	domain, minDate, maxDate, domainOK := env.inferBetweenDomain(minBound, maxBound, extracted, issues)
	if !domainOK {
		return nil, issues.err()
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
				issues.add(fieldPath.raw, "non-finite numeric value", i, "non-finite number")
				continue
			}
			out = append(out, row)
		case domainNumber:
			num, status := parseNumber(raw)
			if status != numOK {
				recordNumberIssue(issues, fieldPath.raw, i, raw, status)
				continue
			}
			if (!minBound.present || num >= minBound.numVal) && (!maxBound.present || num <= maxBound.numVal) {
				out = append(out, row)
			}
		case domainDay:
			parsed, reason := env.parseDay(raw)
			if reason != "" {
				issues.add(fieldPath.raw, reason, i, valueKind(raw))
				continue
			}
			if (!minBound.present || parsed.day >= minDate.day) && (!maxBound.present || parsed.day <= maxDate.day) {
				out = append(out, row)
			}
		case domainMonth:
			parsed, reason := env.parseDate(raw)
			if reason != "" {
				issues.add(fieldPath.raw, reason, i, valueKind(raw))
				continue
			}
			if parsed.prec != precMonth {
				issues.add(fieldPath.raw, "cannot mix full date with month-only bounds", i, valueKind(raw))
				continue
			}
			key := parsed.monthKey()
			if (!minBound.present || key >= minDate.monthKey()) && (!maxBound.present || key <= maxDate.monthKey()) {
				out = append(out, row)
			}
		case domainText:
			str, ok := raw.(string)
			if !ok {
				issues.add(fieldPath.raw, "expected string value for text comparison", i, valueKind(raw))
				continue
			}
			if (!minBound.present || strings.Compare(str, minBound.textVal) >= 0) && (!maxBound.present || strings.Compare(str, maxBound.textVal) <= 0) {
				out = append(out, row)
			}
		}
	}
	if err := issues.err(); err != nil {
		return nil, err
	}
	return out, nil
}
