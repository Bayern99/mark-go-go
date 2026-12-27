package genuikit

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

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

func TestDatePrecisionInFormatDateAndBetween(t *testing.T) {
	env := fixedEnv(-7)
	fns := env.dateFunctions()

	for _, raw := range []any{"2026-10-09", "Jan 2, 2006", "2026/10/09", "2 January 2006"} {
		for _, style := range []string{"time", "datetime"} {
			_, err := fns["FormatDate"](arguments{object("date", raw, "style", style)})
			if !HasIssueCode(err, IssueDatePrecision) {
				t.Errorf("FormatDate(%v, %q): err = %v, want %s", raw, style, err, IssueDatePrecision)
			}
		}
		for _, style := range []string{"date", "short", "long", "weekday", "month", "iso"} {
			got, err := fns["FormatDate"](arguments{object("date", raw, "style", style)})
			if err != nil || got == "" {
				t.Errorf("FormatDate(%v, %q) = (%v, %v), want formatted string", raw, style, got, err)
			}
		}
	}

	got, problems := evalWithProblems(t, env, `@FormatDate("2026-10-09", "time")`)
	if got != "null" || len(problems) == 0 {
		t.Fatalf("FormatDate date-only with time style: got %s, problems %v", got, problems)
	}

	got, problems = evalWithProblems(t, fixedEnv(0),
		`@Count(@Between([{at: "2026-10-09T09:59:59.999999999Z"}, {at: "2026-10-09T10:00:00Z"}, {at: "2026-10-09T14:00:00Z"}, {at: "2026-10-09T14:00:00.000000001Z"}], "at", "2026-10-09T10:00:00Z", "2026-10-09T14:00:00Z"))`)
	if got != "2" || len(problems) > 0 {
		t.Fatalf("Between instant vs instant = %s, problems %v, want 2", got, problems)
	}

	got, problems = evalWithProblems(t, env,
		`@Count(@Between([{at: "2026-10-10T06:59:59.999999999Z"}, {at: "2026-10-10T07:00:00.000000000Z"}], "at", "2026-10-09", "2026-10-09"))`)
	if got != "1" || len(problems) > 0 {
		t.Fatalf("Between end-of-day subsecond = %s, problems %v, want 1", got, problems)
	}

	got, problems = evalWithProblems(t, fixedEnv(0),
		`@Count(@Between([{on: "2026-10-08"}, {on: "2026-10-10"}, {on: "2026-10-12"}], "on", "2026-10-09T10:00:00Z", "2026-10-11T10:00:00Z"))`)
	if got != "1" || len(problems) > 0 {
		t.Fatalf("Between date-only strictly separated from instant bounds = %s, problems %v, want 1", got, problems)
	}

	_, err := fns["Between"](arguments{object(
		"rows", []any{object("on", "2026-10-09")},
		"field", "on",
		"min", "2026-10-09T10:00:00Z",
		"max", "2026-10-11T10:00:00Z",
	)})
	if !HasIssueCode(err, IssueDatePrecision) {
		t.Fatalf("Between date-only on same day as time-specific bound: err = %v, want %s", err, IssueDatePrecision)
	}
}

func TestHistoricalYearsPreservedAndOutOfRangeRejected(t *testing.T) {
	env := fixedEnv(0)
	fns := env.dateFunctions()

	for _, tc := range []struct {
		input string
		want  string
	}{
		{"0001-01-01", "0001-01-01"},
		{"0050-05-01", "0050-05-01"},
		{"0400-02-29", "0400-02-29"},
		{"0793-06-08T12:00:00Z", "0793-06-08"},
		{"1066-10-14", "1066-10-14"},
		{"1776-07-04", "1776-07-04"},
		{"July 4, 1776", "1776-07-04"},
		{"December 25, 0800", "0800-12-25"},
		{"1900-02-28", "1900-02-28"},
		{"9999-12-31", "9999-12-31"},
	} {
		got, err := fns["FormatDate"](arguments{object("date", tc.input, "style", "iso")})
		if err != nil || got != tc.want {
			t.Errorf("FormatDate(%q, iso) = (%v, %v), want %q", tc.input, got, err, tc.want)
		}
	}

	got, err := fns["AddDays"](arguments{object("date", "0050-05-01", "days", 10.0)})
	if err != nil || got != "0050-05-11" {
		t.Errorf("AddDays historical = (%v, %v), want 0050-05-11", got, err)
	}

	got, err = fns["StartOf"](arguments{object("date", "0001-01-01", "unit", "week")})
	if err != nil || got != "0001-01-01" {
		t.Errorf("StartOf 0001-01-01 week = (%v, %v), want 0001-01-01", got, err)
	}

	got, err = fns["FormatDate"](arguments{object("date", float64(-62135596800000), "style", "iso")})
	if err != nil || got != "0001-01-01" {
		t.Errorf("FormatDate min UTC timestamp = (%v, %v), want 0001-01-01", got, err)
	}

	got, err = fns["FormatDate"](arguments{object("date", float64(-86400000), "style", "iso")})
	if err != nil || got != "1969-12-31" {
		t.Errorf("FormatDate pre-1970 timestamp = (%v, %v), want 1969-12-31", got, err)
	}

	if _, err := fixedEnv(-7).parse(float64(-62135596800000)); !HasIssueCode(err, IssueDateOutOfRange) {
		t.Errorf("0001-01-01T00:00:00Z in UTC-7: err = %v, want %s", err, IssueDateOutOfRange)
	}

	for _, bad := range []any{"0000-01-01", "-0001-01-01", "10000-01-01", "0000-01-01T00:00:00Z", 8.64e15, -8.64e15} {
		if _, err := env.parse(bad); !HasIssueCode(err, IssueDateOutOfRange) {
			t.Errorf("parse(%v): err = %v, want %s", bad, err, IssueDateOutOfRange)
		}
	}

	if _, err := env.parse("1900-02-29"); !HasIssueCode(err, IssueInvalidDate) {
		t.Errorf("parse(1900-02-29): err = %v, want %s", err, IssueInvalidDate)
	}

	bucketOut, err := fns["Bucket"](arguments{object(
		"rows", []any{object("on", "0050-05-01", "v", 2.0), object("on", "0050-05-15", "v", 3.0)},
		"dateField", "on",
		"unit", "month",
		"field", "v",
	)})
	if err != nil || encoded(bucketOut) != `[{"key":"0050-05","value":5}]` {
		t.Errorf("Bucket historical month = (%s, %v)", encoded(bucketOut), err)
	}
}

func TestAmbiguousAndInvalidDatesRejected(t *testing.T) {
	env := fixedEnv(0)

	for _, ambiguous := range []string{
		"03/04/2026",
		"1/2/2006",
		"13/02/2026",
		"02/13/2026",
		"03-04-2026",
		"03.04.2026",
		"26-10-09",
		"01/02/26",
		"Sat, 10 Oct 2026 04:30:00 CST",
	} {
		if _, err := env.parse(ambiguous); !HasIssueCode(err, IssueAmbiguousDate) {
			t.Errorf("parse(%q): err = %v, want %s", ambiguous, err, IssueAmbiguousDate)
		}
	}

	for _, invalid := range []any{
		"",
		"   ",
		"2026",
		"2026-10",
		"Oct 2026",
		"2026-02-29",
		"2026-02-30",
		"2026-10-09T24:00:00Z",
		"2026-10-09T24:00",
		"2026-10-09T23:59:60Z",
		"2026-10-09T12:00:00+25:00",
		"2026-10-09T12:00:00+08:60",
		"Mon, 10 Oct 2026 04:30:00 GMT",
		"Mon, 10 Oct 2026 04:30:00 +0000",
		1791606600000.5,
		-0.5,
		true,
	} {
		if _, err := env.parse(invalid); !HasIssueCode(err, IssueInvalidDate) {
			t.Errorf("parse(%v): err = %v, want %s", invalid, err, IssueInvalidDate)
		}
	}

	for _, nonFinite := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := env.parse(nonFinite); !HasIssueCode(err, IssueNonFiniteNumber) {
			t.Errorf("parse(%v): err = %v, want %s", nonFinite, err, IssueNonFiniteNumber)
		}
	}

	for _, validISO := range []struct {
		raw string
		day string
	}{
		{"2026-10-10t04:30:00z", "2026-10-10"},
		{"2026-10-10 04:30:00+0000", "2026-10-10"},
		{"2026-10-10T04:30+00:00", "2026-10-10"},
		{"2026-10-09T23:59:59.999999999Z", "2026-10-09"},
		{"Sat, 10 Oct 2026 04:30:00 GMT", "2026-10-10"},
		{"Sat, 10 Oct 2026 04:30:00 +0000", "2026-10-10"},
	} {
		m, err := env.parse(validISO.raw)
		if err != nil || !m.hasTime || isoDay(m.day) != validISO.day {
			t.Errorf("parse(%q) = (day=%s, hasTime=%v, err=%v), want %s", validISO.raw, isoDay(m.day), m.hasTime, err, validISO.day)
		}
	}
}

func TestDSTSpringForwardMidnightGapAndFallBack(t *testing.T) {
	ny := loadZone(t, "America/New_York")
	nyEnv := Environment{Now: time.Now, Location: ny}

	if _, err := nyEnv.parse("2026-03-08T02:30:00"); !HasIssueCode(err, IssueDSTGap) {
		t.Fatalf("NY spring-forward 02:30: err = %v, want %s", err, IssueDSTGap)
	}
	if _, err := nyEnv.parse("March 8, 2026 02:15:00"); !HasIssueCode(err, IssueDSTGap) {
		t.Fatalf("NY spring-forward named 02:15: err = %v, want %s", err, IssueDSTGap)
	}
	if m, err := nyEnv.parse("2026-03-08T01:59:59"); err != nil || isoDay(m.day) != "2026-03-08" {
		t.Fatalf("NY pre-gap 01:59:59 = (%s, %v)", isoDay(m.day), err)
	}
	if m, err := nyEnv.parse("2026-03-08T03:00:00"); err != nil || isoDay(m.day) != "2026-03-08" {
		t.Fatalf("NY post-gap 03:00:00 = (%s, %v)", isoDay(m.day), err)
	}

	got, problems := evalWithProblems(t, nyEnv,
		`@Count(@Between([{at: "2026-11-01T01:30:00-04:00"}, {at: "2026-11-01T01:30:00-05:00"}], "at", "2026-11-01T01:00:00-04:00", "2026-11-01T01:45:00-04:00"))`)
	if got != "1" || len(problems) > 0 {
		t.Fatalf("NY fall-back zoned Between = %s, problems %v, want 1", got, problems)
	}

	sp := loadZone(t, "America/Sao_Paulo")
	spEnv := Environment{Now: time.Now, Location: sp}
	if _, err := spEnv.parse("2018-11-04T00:30:00"); !HasIssueCode(err, IssueDSTGap) {
		t.Fatalf("Sao Paulo midnight DST gap: err = %v, want %s", err, IssueDSTGap)
	}
	for _, dateOnly := range []string{"2018-11-04", "November 4, 2018"} {
		m, err := spEnv.parse(dateOnly)
		if err != nil || m.hasTime || isoDay(m.day) != "2018-11-04" {
			t.Fatalf("Sao Paulo date-only %q = (day=%s, hasTime=%v, err=%v), want 2018-11-04", dateOnly, isoDay(m.day), m.hasTime, err)
		}
	}

	apia := loadZone(t, "Pacific/Apia")
	apiaEnv := Environment{Now: time.Now, Location: apia}
	if _, err := apiaEnv.parse("2011-12-30T12:00:00"); !HasIssueCode(err, IssueDSTGap) {
		t.Fatalf("Apia skipped calendar day: err = %v, want %s", err, IssueDSTGap)
	}
}

func TestDateOffsetsRangeAndBucketLoopSafety(t *testing.T) {
	env := fixedEnv(0)
	fns := env.dateFunctions()

	for _, tc := range []struct {
		fn   string
		args *openuilang.Object
		code IssueCode
	}{
		{"AddDays", object("date", "2026-10-09", "days", 1e12), IssueDateOutOfRange},
		{"AddDays", object("date", "2026-10-09", "days", 1e9), IssueDateOutOfRange},
		{"AddDays", object("date", "9999-12-31", "days", 1.0), IssueDateOutOfRange},
		{"AddDays", object("date", "0001-01-01", "days", -1.0), IssueDateOutOfRange},
		{"AddDays", object("date", "2026-10-09", "days", 1.5), IssueInvalidArgument},
		{"AddDays", object("date", "2026-10-09", "days", math.NaN()), IssueNonFiniteNumber},
		{"AddDays", object("date", "2026-10-09", "days", math.Inf(1)), IssueNonFiniteNumber},
		{"AddMonths", object("date", "2026-01-01", "months", 1e9), IssueDateOutOfRange},
		{"AddMonths", object("date", "2026-01-01", "months", 1e12), IssueDateOutOfRange},
		{"AddMonths", object("date", "9999-12-01", "months", 1.0), IssueDateOutOfRange},
		{"AddMonths", object("date", "0001-01-01", "months", -1.0), IssueDateOutOfRange},
		{"AddMonths", object("date", "2026-01-01", "months", 0.5), IssueInvalidArgument},
		{"AddMonths", object("date", "2026-01-01", "months", math.NaN()), IssueNonFiniteNumber},
		{"StartOf", object("date", "2026-10-09", "unit", "quarter"), IssueInvalidArgument},
	} {
		if _, err := fns[tc.fn](arguments{tc.args}); !HasIssueCode(err, tc.code) {
			t.Errorf("%s(%v): err = %v, want %s", tc.fn, tc.args, err, tc.code)
		}
	}

	if got, err := fns["AddMonths"](arguments{object("date", "2024-01-31", "months", 1.0)}); err != nil || got != "2024-02-29" {
		t.Errorf("AddMonths leap year = (%v, %v), want 2024-02-29", got, err)
	}

	hugeSpanRows := []any{
		object("on", "0001-01-01", "v", 10.0),
		object("on", "9999-12-31", "v", 20.0),
	}
	if _, err := fns["Bucket"](arguments{object("rows", hugeSpanRows, "dateField", "on", "unit", "day", "field", "v", "agg", "sum")}); !HasIssueCode(err, IssueLimitExceeded) {
		t.Fatalf("Bucket huge span sum: err = %v, want %s", err, IssueLimitExceeded)
	}

	start := time.Now()
	avgOut, err := fns["Bucket"](arguments{object("rows", hugeSpanRows, "dateField", "on", "unit", "day", "field", "v", "agg", "avg")})
	if err != nil {
		t.Fatalf("Bucket huge span avg failed: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("Bucket huge span avg took too long: %v", time.Since(start))
	}
	if encoded(avgOut) != `[{"key":"0001-01-01","value":10},{"key":"9999-12-31","value":20}]` {
		t.Fatalf("Bucket huge span avg = %s", encoded(avgOut))
	}

	for _, unit := range []string{"day", "week", "month"} {
		out, err := fns["Bucket"](arguments{object(
			"rows", []any{object("on", "9999-12-31", "v", 1.0)},
			"dateField", "on",
			"unit", unit,
			"field", "v",
			"agg", "sum",
		)})
		if err != nil || len(out.([]any)) != 1 {
			t.Errorf("Bucket 9999-12-31 %s = (%v, %v)", unit, out, err)
		}
	}
}

func TestDateArithmeticProperties(t *testing.T) {
	env := fixedEnv(0)
	fns := env.dateFunctions()

	dates := []string{"0001-01-01", "0050-02-28", "0400-02-29", "1582-10-15", "1969-12-31", "1970-01-01", "2000-02-29", "2024-02-29", "2026-10-09", "9999-12-01"}
	offsets := []float64{0, 1, 7, 29, 365, 366, 1461}

	for _, d := range dates {
		weekStart, err := fns["StartOf"](arguments{object("date", d, "unit", "week")})
		if err != nil {
			t.Fatalf("StartOf(%s, week): %v", d, err)
		}
		diff, err := fns["DaysBetween"](arguments{object("from", weekStart, "to", d)})
		if err != nil {
			t.Fatalf("DaysBetween(%v, %s): %v", weekStart, d, err)
		}
		if delta := diff.(float64); delta < 0 || delta > 6 {
			t.Errorf("StartOf(%s, week)=%v has delta %v outside [0, 6]", d, weekStart, delta)
		}
		parsedStart, err := env.parse(weekStart)
		if err != nil || calendar(parsedStart.day).Weekday() != time.Monday {
			t.Errorf("StartOf(%s, week)=%v is not Monday", d, weekStart)
		}

		for _, k := range offsets {
			if d == "9999-12-01" && k > 30 {
				continue
			}
			forward, err := fns["AddDays"](arguments{object("date", d, "days", k)})
			if err != nil {
				t.Fatalf("AddDays(%s, %v): %v", d, k, err)
			}
			back, err := fns["AddDays"](arguments{object("date", forward, "days", -k)})
			if err != nil {
				t.Fatalf("AddDays(%v, -%v): %v", forward, k, err)
			}
			if back != d {
				t.Errorf("AddDays round-trip failed for %s +/- %v: got %v", d, k, back)
			}
			between, err := fns["DaysBetween"](arguments{object("from", d, "to", forward)})
			if err != nil || between != k {
				t.Errorf("DaysBetween(%s, %v) = (%v, %v), want %v", d, forward, between, err, k)
			}
		}
	}
}

func TestBetweenNeverDegradesDatesToLexicographicalOrder(t *testing.T) {
	env := fixedEnv(0)

	cases := []struct {
		name string
		expr string
		want string
	}{
		{
			name: "named_date_with_iso_bounds",
			expr: `@Count(@Between([{on: "Oct 10, 2026"}, {on: "Oct 20, 2026"}], "on", "2026-10-06", "2026-10-19"))`,
			want: "1",
		},
		{
			name: "slash_year_date_with_iso_bounds",
			expr: `@Count(@Between([{on: "2026/10/10"}, {on: "2026/10/20"}], "on", "2026-10-06", "2026-10-19"))`,
			want: "1",
		},
		{
			name: "semver_text_not_misclassified_as_date",
			expr: `@Count(@Between([{v: "1.2.10"}, {v: "1.2.20"}], "v", "1.2.15", "1.2.25"))`,
			want: "1",
		},
	}
	for _, tc := range cases {
		got, problems := evalWithProblems(t, env, tc.expr)
		if got != tc.want || len(problems) > 0 {
			t.Errorf("%s: got %s, problems %v, want %s", tc.name, got, problems, tc.want)
		}
	}

	badExprs := []struct {
		name string
		expr string
	}{
		{"invalid_row_date", `@Between([{on: "2026-10-10"}, {on: "2026-02-30"}], "on", "2026-10-01", "2026-10-31")`},
		{"unparseable_row_date", `@Between([{on: "2026-10-10"}, {on: "TBD"}], "on", "2026-10-01", "2026-10-31")`},
		{"ambiguous_row_date", `@Between([{on: "03/04/2026"}], "on", "2026-01-01", "2026-12-31")`},
		{"invalid_date_bound_empty_rows", `@Between([], "on", "2026-02-30", "2026-10-31")`},
		{"ambiguous_date_bound_empty_rows", `@Between([], "on", "03/04/2026", "2026-10-31")`},
		{"text_bound_against_date_rows", `@Between([{on: "2026-10-05"}], "on", "soon", "2026-10-31")`},
		{"null_row_in_between", `@Between([{on: "2026-10-10"}, {on: null}], "on", "2026-10-01", "2026-10-31")`},
		{"missing_field_in_between", `@Between([{on: "2026-10-10"}, {}], "on", "2026-10-01", "2026-10-31")`},
		{"unparseable_numeric_in_between", `@Between([{n: 2}, {n: "2px"}], "n", 1, 3)`},
	}
	for _, tc := range badExprs {
		got, problems := evalWithProblems(t, env, tc.expr)
		if got != "null" || len(problems) == 0 {
			t.Errorf("%s: got %s, problems %v, want null with diagnostic error", tc.name, got, problems)
		}
	}

	var parsed []any
	got, problems := evalWithProblems(t, env, `@Between([{n: 2}, {n: "5"}, {n: " 10 "}], "n", 3, 12)`)
	if len(problems) > 0 || json.Unmarshal([]byte(got), &parsed) != nil || len(parsed) != 2 {
		t.Fatalf("Between mixed numeric representations = %s, problems %v", got, problems)
	}

	got, problems = evalWithProblems(t, env, `@Between([{on: "2026-10-05"}], "on", "2026-02-30", "2026-10-10")`)
	if got != "null" || len(problems) == 0 || !strings.Contains(problems[0].Message, "Between") {
		t.Fatalf("expected Between diagnostic in problems, got %s %v", got, problems)
	}
}
