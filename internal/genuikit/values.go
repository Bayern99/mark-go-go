package genuikit

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	maxItems   = 10000
	maxSafeInt = 1 << 53
)

type arguments struct{ values *openuilang.Object }

func (a arguments) any(name string) any {
	value, _ := a.values.Get(name)
	return value
}

func (a arguments) has(name string) bool { return a.any(name) != nil }

func (a arguments) list(name string) []any {
	list, _ := a.any(name).([]any)
	return list
}

func (a arguments) number(name string) float64 {
	number, _ := a.any(name).(float64)
	return number
}

func (a arguments) text(name, fallback string) string {
	if text, ok := a.any(name).(string); ok {
		return text
	}
	return fallback
}

func (a arguments) flag(name string) bool {
	on, _ := a.any(name).(bool)
	return on
}

func normalizeZero(value float64) float64 {
	if value == 0 {
		return 0
	}
	return value
}

func finite(value float64) (any, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, errors.New("result is not a finite number")
	}
	return normalizeZero(value), nil
}

func text(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return numeral(v)
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			if item != nil {
				parts[i] = text(item)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

func numeral(value float64) string {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case math.IsInf(value, 1):
		return "Infinity"
	case math.IsInf(value, -1):
		return "-Infinity"
	case value == 0:
		return "0"
	}
	if magnitude := math.Abs(value); magnitude >= 1e21 || magnitude < 1e-6 {
		return strings.Replace(strconv.FormatFloat(value, 'e', -1, 64), "e-0", "e-", 1)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func encoded(value any) string {
	var plain func(any) any
	plain = func(value any) any {
		switch v := value.(type) {
		case []any:
			out := make([]any, len(v))
			for i, item := range v {
				out[i] = plain(item)
			}
			return out
		case *openuilang.Object:
			return ordered{v, plain}
		case nil, string, bool, float64:
			return v
		}
		return nil
	}
	data, err := json.Marshal(plain(value))
	if err != nil {
		return ""
	}
	return string(data)
}

type ordered struct {
	object *openuilang.Object
	plain  func(any) any
}

func (o ordered) MarshalJSON() ([]byte, error) {
	var out strings.Builder
	out.WriteByte('{')
	for i, key := range o.object.Keys {
		if i > 0 {
			out.WriteByte(',')
		}
		name, _ := json.Marshal(key)
		value, err := json.Marshal(o.plain(o.object.Values[key]))
		if err != nil {
			return nil, err
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(value)
	}
	out.WriteByte('}')
	return []byte(out.String()), nil
}

type pathSegment struct {
	key     string
	index   int
	bracket bool
	offset  int
}

func parseCanonicalIndex(raw string) (int, bool) {
	if raw == "" {
		return -1, false
	}
	if raw == "0" {
		return 0, true
	}
	if raw[0] < '1' || raw[0] > '9' {
		return -1, false
	}
	for i := 1; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return -1, false
		}
	}
	index, err := strconv.Atoi(raw)
	if err != nil || index < 0 {
		return -1, false
	}
	return index, true
}

func parsePath(field string) ([]pathSegment, error) {
	if field == "" {
		return nil, nil
	}
	var segments []pathSegment
	i := 0
	for i < len(field) {
		if field[i] == '.' {
			return nil, Diagnostic{
				Code:   IssueInvalidPath,
				Field:  field,
				Row:    -1,
				Detail: "invalid field path syntax",
			}
		}
		if field[i] == '[' {
			end := strings.IndexByte(field[i+1:], ']')
			if end < 0 {
				return nil, Diagnostic{
					Code:   IssueInvalidPath,
					Field:  field,
					Row:    -1,
					Detail: "unclosed array bracket in field path",
				}
			}
			inner := field[i+1 : i+1+end]
			idx, ok := parseCanonicalIndex(inner)
			if !ok {
				return nil, Diagnostic{
					Code:   IssueInvalidPath,
					Field:  field,
					Row:    -1,
					Detail: fmt.Sprintf("invalid array index [%s] in field path", inner),
				}
			}
			segments = append(segments, pathSegment{key: inner, index: idx, bracket: true, offset: i})
			i = i + 1 + end + 1
			if i < len(field) {
				if field[i] == '.' {
					i++
					if i == len(field) {
						return nil, Diagnostic{
							Code:   IssueInvalidPath,
							Field:  field,
							Row:    -1,
							Detail: "trailing dot in field path",
						}
					}
				} else if field[i] != '[' {
					return nil, Diagnostic{
						Code:   IssueInvalidPath,
						Field:  field,
						Row:    -1,
						Detail: "expected '.' or '[' after ']'",
					}
				}
			}
			continue
		}
		start := i
		for i < len(field) && field[i] != '.' && field[i] != '[' && field[i] != ']' {
			i++
		}
		if i < len(field) && field[i] == ']' {
			return nil, Diagnostic{
				Code:   IssueInvalidPath,
				Field:  field,
				Row:    -1,
				Detail: "unexpected ']' in field path",
			}
		}
		part := field[start:i]
		idx, _ := parseCanonicalIndex(part)
		segments = append(segments, pathSegment{key: part, index: idx, offset: start})
		if i < len(field) && field[i] == '.' {
			i++
			if i == len(field) {
				return nil, Diagnostic{
					Code:   IssueInvalidPath,
					Field:  field,
					Row:    -1,
					Detail: "trailing dot in field path",
				}
			}
		}
	}
	return segments, nil
}

func readPath(item any, field string) (any, bool, error) {
	if field == "" {
		return item, true, nil
	}
	if obj, ok := item.(*openuilang.Object); ok && obj != nil {
		if value, found := obj.Get(field); found {
			return value, true, nil
		}
	}
	segments, err := parsePath(field)
	if err != nil {
		return nil, false, err
	}
	current := item
	for _, seg := range segments {
		switch v := current.(type) {
		case nil:
			return nil, false, nil
		case *openuilang.Object:
			if v == nil {
				return nil, false, nil
			}
			if seg.bracket {
				return nil, false, Diagnostic{
					Code:   IssueInvalidPath,
					Field:  field,
					Row:    -1,
					Detail: fmt.Sprintf("cannot apply array index [%s] to object", seg.key),
				}
			}
			if seg.offset > 0 {
				rest := field[seg.offset:]
				if value, found := v.Get(rest); found {
					return value, true, nil
				}
			}
			next, found := v.Get(seg.key)
			if !found {
				return nil, false, nil
			}
			current = next
		case []any:
			if seg.index < 0 {
				return nil, false, Diagnostic{
					Code:   IssueInvalidPath,
					Field:  field,
					Row:    -1,
					Detail: fmt.Sprintf("cannot access non-index %q on array", seg.key),
				}
			}
			if seg.index >= len(v) {
				return nil, false, nil
			}
			current = v[seg.index]
		default:
			return nil, false, Diagnostic{
				Code:   IssueInvalidPath,
				Field:  field,
				Row:    -1,
				Detail: fmt.Sprintf("cannot traverse %q on %s", seg.key, diagnosticValue(current)),
			}
		}
	}
	return current, true, nil
}

func read(item any, field string) any {
	value, _, _ := readPath(item, field)
	return value
}

func cloneObject(source *openuilang.Object) *openuilang.Object {
	out := openuilang.NewObject()
	if source != nil {
		for _, key := range source.Keys {
			out.Set(key, source.Values[key])
		}
	}
	return out
}

func setPath(row any, field string, value any, createMissing bool) (any, error) {
	if field == "" {
		return value, nil
	}
	if obj, ok := row.(*openuilang.Object); ok && obj != nil {
		if _, found := obj.Get(field); found {
			out := cloneObject(obj)
			out.Set(field, value)
			return out, nil
		}
	}
	segments, err := parsePath(field)
	if err != nil {
		return nil, err
	}
	return setPathSegments(row, field, segments, value, createMissing)
}

func setPathSegments(current any, field string, segments []pathSegment, value any, createMissing bool) (any, error) {
	if len(segments) == 0 {
		return value, nil
	}
	seg := segments[0]
	rest := segments[1:]
	switch v := current.(type) {
	case *openuilang.Object:
		if seg.bracket {
			return nil, Diagnostic{
				Code:   IssueInvalidPath,
				Field:  field,
				Row:    -1,
				Detail: fmt.Sprintf("cannot apply array index [%s] to object", seg.key),
			}
		}
		out := cloneObject(v)
		if seg.offset > 0 && v != nil {
			literal := field[seg.offset:]
			if _, found := v.Get(literal); found {
				out.Set(literal, value)
				return out, nil
			}
		}
		if len(rest) == 0 {
			out.Set(seg.key, value)
			return out, nil
		}
		existing, found := out.Get(seg.key)
		if !found || existing == nil {
			if !createMissing {
				return nil, Diagnostic{
					Code:   IssueMissingField,
					Field:  field,
					Row:    -1,
					Detail: "missing parent field",
				}
			}
			existing = openuilang.NewObject()
		}
		updated, err := setPathSegments(existing, field, rest, value, createMissing)
		if err != nil {
			return nil, err
		}
		out.Set(seg.key, updated)
		return out, nil
	case []any:
		if seg.index < 0 {
			return nil, Diagnostic{
				Code:   IssueInvalidPath,
				Field:  field,
				Row:    -1,
				Detail: fmt.Sprintf("cannot access non-index %q on array", seg.key),
			}
		}
		if seg.index >= len(v) {
			return nil, Diagnostic{
				Code:   IssueMissingField,
				Field:  field,
				Row:    -1,
				Detail: fmt.Sprintf("array index %d out of bounds (length %d)", seg.index, len(v)),
			}
		}
		out := slices.Clone(v)
		if len(rest) == 0 {
			out[seg.index] = value
			return out, nil
		}
		updated, err := setPathSegments(out[seg.index], field, rest, value, createMissing)
		if err != nil {
			return nil, err
		}
		out[seg.index] = updated
		return out, nil
	default:
		return nil, Diagnostic{
			Code:   IssueInvalidPath,
			Field:  field,
			Row:    -1,
			Detail: fmt.Sprintf("cannot set %q on %s", seg.key, diagnosticValue(current)),
		}
	}
}

func same(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case float64:
		switch y := b.(type) {
		case float64:
			return x == y
		case string:
			return numeral(x) == y
		}
		return false
	case string:
		switch y := b.(type) {
		case string:
			return x == y
		case float64:
			return x == numeral(y)
		}
		return false
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !same(x[i], y[i]) {
				return false
			}
		}
		return true
	case *openuilang.Object:
		y, ok := b.(*openuilang.Object)
		if !ok || x == nil || y == nil || len(x.Keys) != len(y.Keys) {
			return ok && x == y
		}
		for _, key := range x.Keys {
			other, has := y.Get(key)
			if !has || !same(x.Values[key], other) {
				return false
			}
		}
		return true
	}
	return a == b
}

type numberStatus int

const (
	numOK numberStatus = iota
	numNull
	numNonFinite
	numInvalid
)

func parseNumber(value any) (float64, numberStatus) {
	switch v := value.(type) {
	case nil:
		return 0, numNull
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, numNonFinite
		}
		return normalizeZero(v), numOK
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, numInvalid
		}
		lower := strings.ToLower(trimmed)
		if lower == "nan" || lower == "+nan" || lower == "-nan" ||
			lower == "inf" || lower == "+inf" || lower == "-inf" ||
			lower == "infinity" || lower == "+infinity" || lower == "-infinity" {
			return 0, numNonFinite
		}
		if strings.ContainsAny(trimmed, "_xXpPnNiI") {
			return 0, numInvalid
		}
		number, err := strconv.ParseFloat(trimmed, 64)
		if err != nil {
			if errors.Is(err, strconv.ErrRange) && math.IsInf(number, 0) {
				return 0, numNonFinite
			}
			return 0, numInvalid
		}
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return 0, numNonFinite
		}
		return normalizeZero(number), numOK
	}
	return 0, numInvalid
}

func toNumber(value any) (float64, bool) {
	number, status := parseNumber(value)
	return number, status == numOK
}

func parseStrictInt(value any) (int64, error) {
	raw, ok := value.(float64)
	if !ok {
		return 0, Diagnostic{
			Code:   IssueInvalidArgument,
			Row:    -1,
			Detail: fmt.Sprintf("expected integer, got %s", diagnosticValue(value)),
		}
	}
	if math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 0, Diagnostic{
			Code:   IssueNonFiniteNumber,
			Row:    -1,
			Detail: fmt.Sprintf("expected finite integer, got %s", numeral(raw)),
		}
	}
	if math.Trunc(raw) != raw {
		return 0, Diagnostic{
			Code:   IssueInvalidArgument,
			Row:    -1,
			Detail: fmt.Sprintf("expected whole integer, got %s", numeral(raw)),
		}
	}
	if math.Abs(raw) > maxSafeInt {
		return 0, Diagnostic{
			Code:   IssueNumericOverflow,
			Row:    -1,
			Detail: fmt.Sprintf("integer %s exceeds safe exact range", numeral(raw)),
		}
	}
	return int64(raw), nil
}

func recordNumberIssue(diag *diagnosticCollector, field string, row int, value any, status numberStatus) {
	switch status {
	case numNull:
		diag.add(IssueNullValue, field, "null numeric value", row, "null")
	case numNonFinite:
		diag.add(IssueNonFiniteNumber, field, "non-finite numeric value", row, diagnosticValue(value))
	default:
		diag.add(IssueInvalidNumber, field, "unparseable numeric value", row, diagnosticValue(value))
	}
}

func safeMean(values []float64) (float64, error) {
	if len(values) == 0 {
		return 0, nil
	}
	maxAbs := 0.0
	for _, value := range values {
		if abs := math.Abs(value); abs > maxAbs {
			maxAbs = abs
		}
	}
	if maxAbs == 0 {
		return 0, nil
	}
	_, exp := math.Frexp(maxAbs)
	sum := 0.0
	for _, value := range values {
		sum += math.Ldexp(value, -exp)
	}
	mean := math.Ldexp(sum/float64(len(values)), exp)
	if math.IsNaN(mean) || math.IsInf(mean, 0) {
		return 0, Diagnostic{
			Code:   IssueNumericOverflow,
			Row:    -1,
			Detail: "mean overflowed finite range",
		}
	}
	return normalizeZero(mean), nil
}

func safeMidpoint(a, b float64) float64 {
	if math.Abs(a) < 1e300 && math.Abs(b) < 1e300 {
		return normalizeZero((a + b) / 2)
	}
	return normalizeZero(a/2 + b/2)
}

func safeStats(values []float64) (minVal, maxVal, mean, median, stdev float64, err error) {
	count := len(values)
	if count == 0 {
		return 0, 0, 0, 0, 0, nil
	}
	sorted := slices.Clone(values)
	sort.Float64s(sorted)
	minVal, maxVal = normalizeZero(sorted[0]), normalizeZero(sorted[count-1])
	median = normalizeZero(sorted[count/2])
	if count%2 == 0 {
		median = safeMidpoint(sorted[count/2-1], sorted[count/2])
	}
	maxAbs := max(math.Abs(minVal), math.Abs(maxVal))
	if maxAbs == 0 {
		return 0, 0, 0, 0, 0, nil
	}
	_, exp := math.Frexp(maxAbs)
	scaled := make([]float64, count)
	sum := 0.0
	for i, value := range sorted {
		u := math.Ldexp(value, -exp)
		scaled[i] = u
		sum += u
	}
	meanScaled := sum / float64(count)
	mean = math.Ldexp(meanScaled, exp)
	if math.IsNaN(mean) || math.IsInf(mean, 0) {
		return 0, 0, 0, 0, 0, Diagnostic{
			Code:   IssueNumericOverflow,
			Row:    -1,
			Detail: "mean overflowed finite range",
		}
	}
	maxDiff := 0.0
	diffs := make([]float64, count)
	for i, u := range scaled {
		d := u - meanScaled
		diffs[i] = d
		if abs := math.Abs(d); abs > maxDiff {
			maxDiff = abs
		}
	}
	if maxDiff == 0 {
		return minVal, maxVal, normalizeZero(mean), median, 0, nil
	}
	_, diffExp := math.Frexp(maxDiff)
	sqSum := 0.0
	for _, d := range diffs {
		s := math.Ldexp(d, -diffExp)
		sqSum += s * s
	}
	stdev = math.Ldexp(math.Sqrt(sqSum/float64(count)), exp+diffExp)
	if math.IsNaN(stdev) || math.IsInf(stdev, 0) {
		return 0, 0, 0, 0, 0, Diagnostic{
			Code:   IssueNumericOverflow,
			Row:    -1,
			Detail: "standard deviation overflowed finite range",
		}
	}
	return minVal, maxVal, normalizeZero(mean), median, normalizeZero(stdev), nil
}

func validateAggregateKind(how string) error {
	switch how {
	case "sum", "avg", "count", "min", "max":
		return nil
	default:
		return Diagnostic{
			Code:   IssueInvalidArgument,
			Field:  "agg",
			Row:    -1,
			Detail: fmt.Sprintf("unsupported aggregation %q", how),
		}
	}
}

type indexedRow struct {
	index int
	row   any
}

func indexAllRows(rows []any) []indexedRow {
	out := make([]indexedRow, len(rows))
	for i, row := range rows {
		out[i] = indexedRow{index: i, row: row}
	}
	return out
}

func aggregateRows(rows []indexedRow, field, how string, diag *diagnosticCollector) (float64, bool) {
	if how == "count" {
		return float64(len(rows)), true
	}
	if len(rows) == 0 {
		return 0, true
	}
	values := make([]float64, 0, len(rows))
	valid := true
	for _, entry := range rows {
		raw, exists, err := readPath(entry.row, field)
		if err != nil {
			diag.addError(field, entry.index, err)
			valid = false
			continue
		}
		if !exists {
			diag.add(IssueMissingField, field, "missing field", entry.index, "")
			valid = false
			continue
		}
		number, status := parseNumber(raw)
		if status != numOK {
			recordNumberIssue(diag, field, entry.index, raw, status)
			valid = false
			continue
		}
		values = append(values, number)
	}
	if !valid || len(values) == 0 {
		return 0, false
	}
	switch how {
	case "avg":
		mean, err := safeMean(values)
		if err != nil {
			diag.addError(field, -1, err)
			return 0, false
		}
		return mean, true
	case "min":
		low := values[0]
		for _, value := range values[1:] {
			low = min(low, value)
		}
		return normalizeZero(low), true
	case "max":
		high := values[0]
		for _, value := range values[1:] {
			high = max(high, value)
		}
		return normalizeZero(high), true
	default:
		total := 0.0
		for _, value := range values {
			total += value
			if math.IsNaN(total) || math.IsInf(total, 0) {
				diag.add(IssueNumericOverflow, field, "sum overflowed finite range", -1, "")
				return 0, false
			}
		}
		return normalizeZero(total), true
	}
}

type group struct {
	key  any
	rows []indexedRow
}

func collectGroups(rows []indexedRow, field string, diag *diagnosticCollector) []*group {
	var out []*group
	index := map[string]*group{}
	hasLiteralUnknown := false
	hasFallbackUnknown := false
	firstLiteralUnknownRow := -1
	firstFallbackUnknownRow := -1

	for _, entry := range rows {
		raw, exists, err := readPath(entry.row, field)
		if err != nil {
			diag.addError(field, entry.index, err)
			continue
		}
		if !exists {
			diag.add(IssueMissingField, field, "missing group key", entry.index, "")
			continue
		}
		var name any
		var id string
		switch v := raw.(type) {
		case nil:
			name = "Unknown"
			id = "string:Unknown"
			if !hasFallbackUnknown {
				hasFallbackUnknown = true
				firstFallbackUnknownRow = entry.index
			}
		case string:
			if v == "" {
				name = "Unknown"
				id = "string:Unknown"
				if !hasFallbackUnknown {
					hasFallbackUnknown = true
					firstFallbackUnknownRow = entry.index
				}
			} else {
				name = v
				id = "string:" + v
				if v == "Unknown" && !hasLiteralUnknown {
					hasLiteralUnknown = true
					firstLiteralUnknownRow = entry.index
				}
			}
		case float64:
			if math.IsNaN(v) || math.IsInf(v, 0) {
				diag.add(IssueNonFiniteNumber, field, "non-finite group key", entry.index, numeral(v))
				continue
			}
			clean := normalizeZero(v)
			name = clean
			id = "float64:" + strconv.FormatUint(math.Float64bits(clean), 16)
		case bool:
			name = v
			id = "bool:" + strconv.FormatBool(v)
		default:
			diag.add(IssueInvalidGroupKey, field, "non-scalar group key", entry.index, diagnosticValue(raw))
			continue
		}
		if index[id] == nil {
			index[id] = &group{key: name}
			out = append(out, index[id])
		}
		index[id].rows = append(index[id].rows, entry)
	}
	if hasLiteralUnknown && hasFallbackUnknown {
		diag.add(
			IssueKeyConflict,
			field,
			"literal \"Unknown\" group key conflicts with null/empty key",
			firstFallbackUnknownRow,
			fmt.Sprintf("literal at row %d vs empty/null at row %d", firstLiteralUnknownRow, firstFallbackUnknownRow),
		)
	}
	return out
}

type pivotColumn struct {
	name string
	key  any
}

func collectPivotColumns(colGroups []*group, colField string, diag *diagnosticCollector) []pivotColumn {
	out := make([]pivotColumn, 0, len(colGroups))
	seen := map[string]*group{}
	for _, col := range colGroups {
		colName := text(col.key)
		rowIndex := -1
		if len(col.rows) > 0 {
			rowIndex = col.rows[0].index
		}
		if colName == "key" {
			diag.add(
				IssueKeyConflict,
				colField,
				"dynamic column \"key\" conflicts with Pivot row identifier \"key\"",
				rowIndex,
				diagnosticValue(col.key),
			)
			continue
		}
		if prev, dup := seen[colName]; dup {
			diag.add(
				IssueKeyConflict,
				colField,
				fmt.Sprintf("ambiguous dynamic column %q produced by distinct key values", colName),
				rowIndex,
				fmt.Sprintf("%s vs %s", diagnosticValue(prev.key), diagnosticValue(col.key)),
			)
			continue
		}
		seen[colName] = col
		out = append(out, pivotColumn{name: colName, key: col.key})
	}
	return out
}

func defaultAggregate(a arguments) string {
	if how := a.text("agg", ""); how != "" {
		return how
	}
	if a.text("field", "") != "" {
		return "sum"
	}
	return "count"
}

func object(pairs ...any) *openuilang.Object {
	out := openuilang.NewObject()
	for i := 0; i+1 < len(pairs); i += 2 {
		out.Set(pairs[i].(string), pairs[i+1])
	}
	return out
}

func withField(row any, field string, value any) any {
	if updated, err := setPath(row, field, value, true); err == nil {
		return updated
	}
	out := openuilang.NewObject()
	if source, ok := row.(*openuilang.Object); ok && source != nil {
		for _, key := range source.Keys {
			out.Set(key, source.Values[key])
		}
	}
	out.Set(field, value)
	return out
}
