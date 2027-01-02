package genuikit

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func encoded(value any) string {
	var out strings.Builder
	if reason := writeJSONStrict(&out, value, map[*openuilang.Object]bool{}, 0, maxJoinBytes); reason != "" {
		return ""
	}
	return out.String()
}

func evalWithProblems(t *testing.T, env Environment, expression string) (string, []openuilang.Error) {
	t.Helper()
	lib, err := NewLibrary(env)
	if err != nil {
		t.Fatal(err)
	}
	program := lib.Parse("root = Col([" + expression + "])")
	session := openuilang.NewSession()
	session.Load(program)
	root, problems := session.Render()
	allProblems := append(program.Errors, problems...)
	if root == nil {
		return "null", allProblems
	}
	children, _ := root.Props.Get("children")
	list, _ := children.([]any)
	if len(list) != 1 {
		return "null", allProblems
	}
	return encoded(list[0]), allProblems
}

func fixedEnv(offsetHours int) Environment {
	return Environment{
		Now:      func() time.Time { return time.Date(2026, 10, 10, 2, 30, 0, 0, time.UTC) },
		Location: time.FixedZone("fixed", offsetHours*3600),
		Random:   func() float64 { return 0.5 },
	}
}

func loadZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skipf("timezone %s unavailable: %v", name, err)
	}
	return loc
}

func TestDatePrecisionMonthBucketingAndFormatDate(t *testing.T) {
	env := fixedEnv(-7)
	fns := env.dateFunctions()

	for _, raw := range []any{"2026-10-09", "Jan 2, 2006", "2026/10/09", "2 January 2006"} {
		for _, style := range []string{"time", "datetime"} {
			if _, err := fns["FormatDate"](arguments{object("date", raw, "style", style)}); err == nil || !strings.Contains(err.Error(), "date-time or timestamp") {
				t.Errorf("FormatDate(%v, %q): err = %v", raw, style, err)
			}
		}
		if got, err := fns["FormatDate"](arguments{object("date", raw, "style", "iso")}); err != nil || got == "" {
			t.Errorf("FormatDate(%v, iso) = (%v, %v)", raw, got, err)
		}
	}

	if got, err := fns["FormatDate"](arguments{object("date", "2026-01", "style", "month")}); err != nil || got != "Jan 2026" {
		t.Fatalf("FormatDate(2026-01, month) = (%v, %v), want Jan 2026", got, err)
	}
	for _, style := range []string{"date", "short", "long", "weekday", "iso", "time", "datetime"} {
		if _, err := fns["FormatDate"](arguments{object("date", "2026-01", "style", style)}); err == nil {
			t.Errorf("FormatDate(2026-01, %q) unexpectedly succeeded", style)
		}
	}
	for _, fn := range []string{"AddDays", "AddMonths"} {
		arg := "days"
		if fn == "AddMonths" {
			arg = "months"
		}
		if _, err := fns[fn](arguments{object("date", "2026-01", arg, 1.0)}); err == nil {
			t.Errorf("%s(2026-01, 1) unexpectedly succeeded", fn)
		}
	}

	monthOut, err := fns["Bucket"](arguments{object(
		"rows", []any{
			object("m", "2026-01", "v", 10.0),
			object("m", "2026-01-15", "v", 5.0),
			object("m", "2026-03", "v", 30.0),
		},
		"dateField", "m",
		"unit", "month",
		"field", "v",
	)})
	if err != nil || encoded(monthOut) != `[{"key":"2026-01","value":15},{"key":"2026-02","value":0},{"key":"2026-03","value":30}]` {
		t.Fatalf("Bucket month precision = (%s, %v)", encoded(monthOut), err)
	}
	for _, unit := range []string{"day", "week"} {
		if _, err := fns["Bucket"](arguments{object(
			"rows", []any{object("m", "2026-01", "v", 10.0)},
			"dateField", "m",
			"unit", unit,
			"field", "v",
		)}); err == nil || !strings.Contains(err.Error(), "month-only") {
			t.Errorf("Bucket month-only by %s: err = %v", unit, err)
		}
	}
}

func TestBetweenByDayContractMixedPrecisionAndNonDateGuard(t *testing.T) {
	env := fixedEnv(-7)
	utc := fixedEnv(0)

	cases := []struct {
		name string
		env  Environment
		expr string
		want string
	}{
		{
			name: "same_day_timestamps_normalized_by_day",
			env:  utc,
			expr: `@Count(@Between([{at: "2026-10-09T00:00:00Z"}, {at: "2026-10-09T23:59:59.999999999Z"}, {at: "2026-10-10T00:00:00Z"}], "at", "2026-10-09T12:00:00Z", "2026-10-09T14:00:00Z"))`,
			want: "2",
		},
		{
			name: "same_day_mixed_date_only_and_zoned_bound",
			env:  env,
			expr: `@Count(@Between([{on: "2026-10-09"}, {on: "2026-10-10"}], "on", "2026-10-10T06:30:00Z", "2026-10-10T06:30:00Z"))`,
			want: "1",
		},
		{
			name: "early_morning_utc_crosses_to_prior_local_day",
			env:  env,
			expr: `@Count(@Between([{at: "2026-10-10T00:30:00Z"}, {at: "2026-10-10T06:59:59.999999999Z"}, {at: "2026-10-10T07:00:00Z"}], "at", "2026-10-09", "2026-10-09"))`,
			want: "2",
		},
		{
			name: "local_datetime_without_zone_uses_reader_zone",
			env:  env,
			expr: `@Count(@Between([{at: "2026-10-09T23:30"}, {at: "2026-10-10T00:15"}], "at", "2026-10-09", "2026-10-09"))`,
			want: "1",
		},
		{
			name: "named_and_slash_year_dates_with_iso_bounds",
			env:  utc,
			expr: `@Count(@Between([{on: "Oct 10, 2026"}, {on: "2026/10/20"}], "on", "2026-10-06", "2026-10-19"))`,
			want: "1",
		},
		{
			name: "month_precision_between",
			env:  utc,
			expr: `@Count(@Between([{m: "2026-01"}, {m: "2026-06"}, {m: "2026-12"}], "m", "2026-02", "2026-10"))`,
			want: "1",
		},
		{
			name: "numeric_years_stay_numeric",
			env:  utc,
			expr: `@Count(@Between([{y: 2020}, {y: "2026"}, {y: 2035}], "y", 2021, 2030))`,
			want: "1",
		},
		{
			name: "sku_looking_like_year_stays_text",
			env:  utc,
			expr: `@Count(@Between([{sku: "10001-01-02"}, {sku: "25000-01-02"}], "sku", "10000-00-00", "20000-00-00"))`,
			want: "1",
		},
		{
			name: "semver_stays_text",
			env:  utc,
			expr: `@Count(@Between([{v: "1.2.10"}, {v: "1.2.20"}], "v", "1.2.15", "1.2.25"))`,
			want: "1",
		},
	}
	for _, tc := range cases {
		got, problems := evalWithProblems(t, tc.env, tc.expr)
		if got != tc.want || len(problems) > 0 {
			t.Errorf("%s: got %s, problems %v, want %s", tc.name, got, problems, tc.want)
		}
	}

	for _, expr := range []string{
		`@Between([{on: "2026-10-10"}, {on: "2026-02-30"}], "on", "2026-10-01", "2026-10-31")`,
		`@Between([{on: "2026-10-10"}, {on: "TBD"}], "on", "2026-10-01", "2026-10-31")`,
		`@Between([{on: "03/04/2026"}], "on", "2026-01-01", "2026-12-31")`,
		`@Between([], "on", "2026-02-30", "2026-10-31")`,
		`@Between([{on: "2026-10-05"}], "on", "soon", "2026-10-31")`,
		`@Between([{on: "2026-10"}], "on", "2026-10-01", "2026-10-31")`,
		`@Between([{on: "2026-10-15"}], "on", "2026-01", "2026-12")`,
		`@Between([{on: "2026-10-10"}, {on: null}], "on", "2026-10-01", "2026-10-31")`,
		`@Between([{on: "2026-10-10"}, {}], "on", "2026-10-01", "2026-10-31")`,
		`@Between([{n: 2}, {n: "2px"}], "n", 1, 3)`,
	} {
		got, problems := evalWithProblems(t, utc, expr)
		if got != "null" || len(problems) == 0 {
			t.Errorf("%s: got %s, problems %v, want null with error", expr, got, problems)
		}
	}
}

func TestHistoricalYearsISOEndOfDayAmbiguityAndDST(t *testing.T) {
	utc := fixedEnv(0)
	fns := utc.dateFunctions()

	for _, tc := range []struct {
		input string
		want  string
	}{
		{"0001-01-01", "0001-01-01"},
		{"0050-05-01", "0050-05-01"},
		{"0400-02-29", "0400-02-29"},
		{"0793-06-08T12:00:00Z", "0793-06-08"},
		{"July 4, 1776", "1776-07-04"},
		{"December 25, 0800", "0800-12-25"},
		{"1900-02-28", "1900-02-28"},
		{"2026-10-09T00:00:00Z", "2026-10-09"},
		{"2026-10-09T23:59:59.999999999Z", "2026-10-09"},
		{"2026-10-10t04:30:00z", "2026-10-10"},
		{"2026-10-10 04:30:00+0000", "2026-10-10"},
		{"Sat, 10 Oct 2026 04:30:00 GMT", "2026-10-10"},
		{"Sat, 10 Oct 2026 04:30:00 +0000", "2026-10-10"},
		{"9999-12-31", "9999-12-31"},
	} {
		got, err := fns["FormatDate"](arguments{object("date", tc.input, "style", "iso")})
		if err != nil || got != tc.want {
			t.Errorf("FormatDate(%q, iso) = (%v, %v), want %q", tc.input, got, err, tc.want)
		}
	}

	if got, err := fns["FormatDate"](arguments{object("date", float64(-62135596800000), "style", "iso")}); err != nil || got != "0001-01-01" {
		t.Errorf("min UTC timestamp = (%v, %v)", got, err)
	}
	if _, reason := fixedEnv(-7).parseDate(float64(-62135596800000)); !strings.Contains(reason, "0001..9999") {
		t.Errorf("0001-01-01T00:00:00Z in UTC-7: reason = %q", reason)
	}

	for _, eod := range []string{"2026-10-09T24:00:00Z", "2026-10-09T24:00", "2026-10-09T24:00:00.000+08:00"} {
		_, reason := utc.parseDate(eod)
		if !strings.Contains(reason, "24:00") || !strings.Contains(reason, "00:00:00 on the next day") || strings.Contains(reason, "23:59:59") {
			t.Errorf("ISO 24:00 %q remediation hint should reference exact next-day instant only, got %q", eod, reason)
		}
	}

	for _, tc := range []struct {
		raw  any
		want string
	}{
		{"03/04/2026", "ambiguous"},
		{"1/2/2006", "ambiguous"},
		{"03-04-2026", "ambiguous"},
		{"03.04.2026", "ambiguous"},
		{"26-10-09", "ambiguous"},
		{"Sat, 10 Oct 2026 04:30:00 CST", "ambiguous"},
		{"2026-10-09T24:01:00Z", "invalid time"},
		{"2026-10-09T23:59:60Z", "invalid time"},
		{"2026-10-09T12:00:00+25:00", "invalid timezone offset"},
		{"1900-02-29", "invalid calendar date"},
		{"Mon, 10 Oct 2026 04:30:00 GMT", "weekday"},
		{"0000-01-01", "0001..9999"},
		{"10000-01-01", "0001..9999"},
		{8.64e15, "0001..9999"},
		{-0.5, "whole number of milliseconds"},
		{math.NaN(), "non-finite"},
	} {
		if _, reason := utc.parseDate(tc.raw); !strings.Contains(reason, tc.want) {
			t.Errorf("parseDate(%v): reason = %q, want substring %q", tc.raw, reason, tc.want)
		}
	}

	ny := Environment{Now: time.Now, Location: loadZone(t, "America/New_York")}
	if _, reason := ny.parseDate("2026-03-08T02:30:00"); !strings.Contains(reason, "DST") {
		t.Fatalf("NY spring-forward gap: reason = %q", reason)
	}
	if m, reason := ny.parseDate("2026-03-08T03:00:00"); reason != "" || isoDay(m.day) != "2026-03-08" {
		t.Fatalf("NY post-gap: (%s, %q)", isoDay(m.day), reason)
	}

	sp := Environment{Now: time.Now, Location: loadZone(t, "America/Sao_Paulo")}
	if _, reason := sp.parseDate("2018-11-04T00:30:00"); !strings.Contains(reason, "DST") {
		t.Fatalf("Sao Paulo midnight gap: reason = %q", reason)
	}
	if m, reason := sp.parseDate("November 4, 2018"); reason != "" || m.prec != precDay || isoDay(m.day) != "2018-11-04" {
		t.Fatalf("Sao Paulo date-only: (%s, %v, %q)", isoDay(m.day), m.prec, reason)
	}

	apia := Environment{Now: time.Now, Location: loadZone(t, "Pacific/Apia")}
	if _, reason := apia.parseDate("2011-12-30T12:00:00"); !strings.Contains(reason, "DST") {
		t.Fatalf("Apia skipped day: reason = %q", reason)
	}
}

func TestDateOffsetsRangeBucketLoopsAndProperties(t *testing.T) {
	utc := fixedEnv(0)
	fns := utc.dateFunctions()

	for _, tc := range []struct {
		fn   string
		args *openuilang.Object
	}{
		{"AddDays", object("date", "2026-10-09", "days", 1e12)},
		{"AddDays", object("date", "9999-12-31", "days", 1.0)},
		{"AddDays", object("date", "0001-01-01", "days", -1.0)},
		{"AddDays", object("date", "2026-10-09", "days", 1.5)},
		{"AddDays", object("date", "2026-10-09", "days", math.NaN())},
		{"AddMonths", object("date", "2026-01-01", "months", 1e9)},
		{"AddMonths", object("date", "9999-12-01", "months", 1.0)},
		{"AddMonths", object("date", "0001-01-01", "months", -1.0)},
		{"AddMonths", object("date", "2026-01-01", "months", 0.5)},
		{"StartOf", object("date", "2026-10-09", "unit", "quarter")},
	} {
		if _, err := fns[tc.fn](arguments{tc.args}); err == nil {
			t.Errorf("%s(%v) unexpectedly succeeded", tc.fn, tc.args)
		}
	}

	hugeSpan := []any{
		object("on", "0001-01-01", "v", 10.0),
		object("on", "9999-12-31", "v", 20.0),
	}
	if _, err := fns["Bucket"](arguments{object("rows", hugeSpan, "dateField", "on", "unit", "day", "field", "v", "agg", "sum")}); err == nil {
		t.Fatal("Bucket huge span sum should fail")
	}
	avgOut, err := fns["Bucket"](arguments{object("rows", hugeSpan, "dateField", "on", "unit", "day", "field", "v", "agg", "avg")})
	if err != nil || encoded(avgOut) != `[{"key":"0001-01-01","value":10},{"key":"9999-12-31","value":20}]` {
		t.Fatalf("Bucket huge span avg = (%s, %v)", encoded(avgOut), err)
	}

	for _, unit := range []string{"day", "week", "month"} {
		out, err := fns["Bucket"](arguments{object("rows", []any{object("on", "9999-12-31", "v", 1.0)}, "dateField", "on", "unit", unit, "field", "v", "agg", "sum")})
		if err != nil || len(out.([]any)) != 1 {
			t.Errorf("Bucket 9999-12-31 %s = (%v, %v)", unit, out, err)
		}
	}

	dates := []string{"0001-01-01", "0050-02-28", "0400-02-29", "1969-12-31", "2000-02-29", "2024-02-29", "9999-12-01"}
	for _, d := range dates {
		weekStart, err := fns["StartOf"](arguments{object("date", d, "unit", "week")})
		if err != nil {
			t.Fatalf("StartOf(%s, week): %v", d, err)
		}
		diff, _ := fns["DaysBetween"](arguments{object("from", weekStart, "to", d)})
		if delta := diff.(float64); delta < 0 || delta > 6 {
			t.Errorf("StartOf(%s, week) delta = %v", d, delta)
		}
		for _, k := range []float64{0, 1, 7, 29} {
			forward, err := fns["AddDays"](arguments{object("date", d, "days", k)})
			if err != nil {
				t.Fatalf("AddDays(%s, %v): %v", d, k, err)
			}
			back, err := fns["AddDays"](arguments{object("date", forward, "days", -k)})
			if err != nil || back != d {
				t.Errorf("AddDays round-trip %s +/- %v = (%v, %v)", d, k, back, err)
			}
		}
	}
}
