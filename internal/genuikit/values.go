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
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	maxItems       = 10000
	maxPivotCells  = 100000
	maxPathDepth   = 32
	maxEncodeDepth = 64
	maxSafeInt     = 1 << 53
	maxIssues      = 6
	maxIssueRows   = 3
	maxFieldRunes  = 48
	maxErrorRunes  = 320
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

func truncateUTF8(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		runes := []rune(s)
		return string(runes[:maxRunes])
	}
	count := 0
	for i := range s {
		if count == maxRunes-3 {
			return s[:i] + "..."
		}
		count++
	}
	return s
}

func compactField(field string) string {
	if utf8.RuneCountInString(field) <= maxFieldRunes {
		return field
	}
	runes := []rune(field)
	head := maxFieldRunes/2 - 2
	tail := maxFieldRunes - head - 3
	return string(runes[:head]) + "..." + string(runes[len(runes)-tail:])
}

type issueKey struct {
	field  string
	reason string
	kind   string
}

type issueEntry struct {
	field  string
	reason string
	kind   string
	count  int
	rows   []int
}

type issueCollector struct {
	op         string
	entries    []issueEntry
	index      map[issueKey]int
	suppressed int
}

func newIssues(op string) *issueCollector {
	return &issueCollector{op: op, index: map[issueKey]int{}}
}

func valueKind(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "non-finite number"
		}
		return "number"
	case []any:
		return "array"
	case *openuilang.Object:
		return "object"
	default:
		return "unsupported value"
	}
}

func (c *issueCollector) add(field, reason string, row int, kind string) {
	field = compactField(field)
	key := issueKey{field: field, reason: reason, kind: kind}
	if at, ok := c.index[key]; ok {
		entry := &c.entries[at]
		entry.count++
		if row >= 0 && len(entry.rows) < maxIssueRows {
			entry.rows = append(entry.rows, row)
		}
		return
	}
	if len(c.entries) >= maxIssues {
		c.suppressed++
		return
	}
	entry := issueEntry{field: field, reason: reason, kind: kind, count: 1}
	if row >= 0 {
		entry.rows = []int{row}
	}
	c.index[key] = len(c.entries)
	c.entries = append(c.entries, entry)
}

func (c *issueCollector) has() bool {
	return len(c.entries) > 0 || c.suppressed > 0
}

func (c *issueCollector) err() error {
	if !c.has() {
		return nil
	}
	parts := make([]string, 0, len(c.entries)+1)
	for _, entry := range c.entries {
		var b strings.Builder
		if entry.field != "" {
			fmt.Fprintf(&b, "field %q: ", entry.field)
		}
		b.WriteString(entry.reason)
		if entry.kind != "" {
			fmt.Fprintf(&b, " (%s)", entry.kind)
		}
		if len(entry.rows) > 0 {
			b.WriteString(" at ")
			if entry.count == 1 {
				fmt.Fprintf(&b, "row %d", entry.rows[0])
			} else {
				fmt.Fprintf(&b, "%d rows [", entry.count)
				for i, row := range entry.rows {
					if i > 0 {
						b.WriteString(", ")
					}
					b.WriteString(strconv.Itoa(row))
				}
				if entry.count > len(entry.rows) {
					fmt.Fprintf(&b, ", +%d more", entry.count-len(entry.rows))
				}
				b.WriteByte(']')
			}
		} else if entry.count > 1 {
			fmt.Fprintf(&b, " (%d occurrences)", entry.count)
		}
		parts = append(parts, b.String())
	}
	if c.suppressed > 0 {
		parts = append(parts, fmt.Sprintf("+%d more issues", c.suppressed))
	}
	msg := strings.Join(parts, "; ")
	if c.op != "" {
		msg = c.op + ": " + msg
	}
	return errors.New(truncateUTF8(msg, maxErrorRunes))
}

func singleIssue(op, field, reason, kind string) error {
	c := newIssues(op)
	c.add(field, reason, -1, kind)
	return c.err()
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

func encodeJSONStrict(value any) (string, string) {
	var out strings.Builder
	seen := map[*openuilang.Object]bool{}
	if reason := writeJSONStrict(&out, value, seen, 0); reason != "" {
		return "", reason
	}
	return out.String(), ""
}

func writeJSONStrict(out *strings.Builder, value any, seen map[*openuilang.Object]bool, depth int) string {
	if depth > maxEncodeDepth {
		return "value nesting exceeds maximum depth"
	}
	switch v := value.(type) {
	case nil:
		out.WriteString("null")
		return ""
	case bool:
		out.WriteString(strconv.FormatBool(v))
		return ""
	case string:
		data, err := json.Marshal(v)
		if err != nil {
			return "unencodable string value"
		}
		out.Write(data)
		return ""
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "non-finite numeric value"
		}
		data, err := json.Marshal(normalizeZero(v))
		if err != nil {
			return "unencodable numeric value"
		}
		out.Write(data)
		return ""
	case []any:
		out.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				out.WriteByte(',')
			}
			if reason := writeJSONStrict(out, item, seen, depth+1); reason != "" {
				return reason
			}
		}
		out.WriteByte(']')
		return ""
	case *openuilang.Object:
		if v == nil {
			out.WriteString("null")
			return ""
		}
		if seen[v] {
			return "cyclic object value"
		}
		seen[v] = true
		defer delete(seen, v)
		out.WriteByte('{')
		for i, key := range v.Keys {
			if i > 0 {
				out.WriteByte(',')
			}
			name, err := json.Marshal(key)
			if err != nil {
				return "unencodable object key"
			}
			out.Write(name)
			out.WriteByte(':')
			if reason := writeJSONStrict(out, v.Values[key], seen, depth+1); reason != "" {
				return reason
			}
		}
		out.WriteByte('}')
		return ""
	default:
		return "unsupported value for JSON encoding"
	}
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

type compiledPath struct {
	raw         string
	simple      bool
	singleIndex int
	segments    []pathSegment
	syntaxErr   string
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
	if err != nil || index < 0 || index > maxItems {
		return -1, false
	}
	return index, true
}

func compilePath(field string) compiledPath {
	if field == "" {
		return compiledPath{raw: "", simple: true, singleIndex: -1}
	}
	if !strings.ContainsAny(field, ".[]") {
		idx, _ := parseCanonicalIndex(field)
		return compiledPath{raw: field, simple: true, singleIndex: idx}
	}
	var segments []pathSegment
	i := 0
	for i < len(field) {
		if field[i] == '.' {
			return compiledPath{raw: field, singleIndex: -1, syntaxErr: "invalid field path syntax"}
		}
		if field[i] == '[' {
			end := strings.IndexByte(field[i+1:], ']')
			if end < 0 {
				return compiledPath{raw: field, singleIndex: -1, syntaxErr: "unclosed array bracket in field path"}
			}
			inner := field[i+1 : i+1+end]
			idx, ok := parseCanonicalIndex(inner)
			if !ok {
				return compiledPath{raw: field, singleIndex: -1, syntaxErr: "invalid array index in field path"}
			}
			segments = append(segments, pathSegment{key: inner, index: idx, bracket: true, offset: i})
			if len(segments) > maxPathDepth {
				return compiledPath{raw: field, singleIndex: -1, syntaxErr: fmt.Sprintf("field path exceeds maximum depth of %d", maxPathDepth)}
			}
			i += end + 2
			if i < len(field) {
				if field[i] == '.' {
					i++
					if i == len(field) {
						return compiledPath{raw: field, singleIndex: -1, syntaxErr: "trailing dot in field path"}
					}
				} else if field[i] != '[' {
					return compiledPath{raw: field, singleIndex: -1, syntaxErr: "expected '.' or '[' after ']'"}
				}
			}
			continue
		}
		start := i
		for i < len(field) && field[i] != '.' && field[i] != '[' && field[i] != ']' {
			i++
		}
		if i < len(field) && field[i] == ']' {
			return compiledPath{raw: field, singleIndex: -1, syntaxErr: "unexpected ']' in field path"}
		}
		part := field[start:i]
		idx, _ := parseCanonicalIndex(part)
		segments = append(segments, pathSegment{key: part, index: idx, offset: start})
		if len(segments) > maxPathDepth {
			return compiledPath{raw: field, singleIndex: -1, syntaxErr: fmt.Sprintf("field path exceeds maximum depth of %d", maxPathDepth)}
		}
		if i < len(field) && field[i] == '.' {
			i++
			if i == len(field) {
				return compiledPath{raw: field, singleIndex: -1, syntaxErr: "trailing dot in field path"}
			}
		}
	}
	return compiledPath{raw: field, singleIndex: -1, segments: segments}
}

func (p compiledPath) read(item any) (any, bool, string) {
	if p.raw == "" {
		return item, true, ""
	}
	if obj, ok := item.(*openuilang.Object); ok && obj != nil {
		if value, found := obj.Get(p.raw); found {
			return value, true, ""
		}
		if p.simple {
			return nil, false, ""
		}
	}
	if p.simple {
		switch v := item.(type) {
		case nil:
			return nil, false, ""
		case *openuilang.Object:
			return nil, false, ""
		case []any:
			if p.raw == "length" {
				return float64(len(v)), true, ""
			}
			if p.singleIndex < 0 {
				return nil, false, "invalid array access"
			}
			if p.singleIndex >= len(v) {
				return nil, false, ""
			}
			return v[p.singleIndex], true, ""
		default:
			return nil, false, "cannot traverse non-container"
		}
	}
	if p.syntaxErr != "" {
		return nil, false, p.syntaxErr
	}
	current := item
	for _, seg := range p.segments {
		switch v := current.(type) {
		case nil:
			return nil, false, ""
		case *openuilang.Object:
			if v == nil {
				return nil, false, ""
			}
			if seg.bracket {
				return nil, false, "cannot apply array index to object"
			}
			if seg.offset > 0 {
				if value, found := v.Get(p.raw[seg.offset:]); found {
					return value, true, ""
				}
			}
			next, found := v.Get(seg.key)
			if !found {
				return nil, false, ""
			}
			current = next
		case []any:
			if !seg.bracket && seg.key == "length" {
				current = float64(len(v))
				continue
			}
			if seg.index < 0 {
				return nil, false, "invalid array access"
			}
			if seg.index >= len(v) {
				return nil, false, ""
			}
			current = v[seg.index]
		default:
			return nil, false, "cannot traverse non-container"
		}
	}
	return current, true, ""
}

func read(item any, field string) any {
	value, _, _ := compilePath(field).read(item)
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

func (p compiledPath) set(row any, value any, createMissing bool) (any, string) {
	if p.raw == "" {
		return value, ""
	}
	if obj, ok := row.(*openuilang.Object); ok && obj != nil {
		if _, found := obj.Get(p.raw); found {
			out := cloneObject(obj)
			out.Set(p.raw, value)
			return out, ""
		}
		if p.simple {
			out := cloneObject(obj)
			out.Set(p.raw, value)
			return out, ""
		}
	}
	if p.simple {
		switch v := row.(type) {
		case *openuilang.Object:
			return nil, "cannot update nil object"
		case []any:
			if p.raw == "length" {
				return nil, "cannot modify read-only array length"
			}
			if p.singleIndex < 0 {
				return nil, "invalid array index"
			}
			if p.singleIndex >= len(v) {
				return nil, "array index out of bounds"
			}
			out := slices.Clone(v)
			out[p.singleIndex] = value
			return out, ""
		default:
			return nil, "cannot update non-container"
		}
	}
	if p.syntaxErr != "" {
		return nil, p.syntaxErr
	}
	return setPathSegments(row, p.raw, p.segments, value, createMissing)
}

func setPathSegments(current any, raw string, segments []pathSegment, value any, createMissing bool) (any, string) {
	if len(segments) == 0 {
		return value, ""
	}
	seg := segments[0]
	rest := segments[1:]
	switch v := current.(type) {
	case *openuilang.Object:
		if v == nil {
			return nil, "cannot update nil object"
		}
		if seg.bracket {
			return nil, "cannot apply array index to object"
		}
		out := cloneObject(v)
		if seg.offset > 0 {
			literal := raw[seg.offset:]
			if _, found := v.Get(literal); found {
				out.Set(literal, value)
				return out, ""
			}
		}
		if len(rest) == 0 {
			out.Set(seg.key, value)
			return out, ""
		}
		existing, found := out.Get(seg.key)
		if !found || existing == nil {
			if !createMissing {
				return nil, "missing parent field"
			}
			if rest[0].bracket {
				return nil, "cannot create array along missing path"
			}
			existing = openuilang.NewObject()
		}
		updated, reason := setPathSegments(existing, raw, rest, value, createMissing)
		if reason != "" {
			return nil, reason
		}
		out.Set(seg.key, updated)
		return out, ""
	case []any:
		if !seg.bracket && seg.key == "length" {
			return nil, "cannot modify read-only array length"
		}
		if seg.index < 0 {
			return nil, "invalid array index"
		}
		if seg.index >= len(v) {
			return nil, "array index out of bounds"
		}
		out := slices.Clone(v)
		if len(rest) == 0 {
			out[seg.index] = value
			return out, ""
		}
		updated, reason := setPathSegments(out[seg.index], raw, rest, value, createMissing)
		if reason != "" {
			return nil, reason
		}
		out[seg.index] = updated
		return out, ""
	default:
		return nil, "cannot update non-container"
	}
}

func setObjectField(obj *openuilang.Object, path compiledPath, value any) (any, string) {
	if obj == nil {
		return nil, "cannot update nil object"
	}
	if _, found := obj.Get(path.raw); found {
		out := cloneObject(obj)
		out.Set(path.raw, value)
		return out, ""
	}
	if path.raw == "" {
		return nil, "setField cannot be empty"
	}
	return path.set(obj, value, true)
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

func parseStrictInt(value any) (int64, string) {
	raw, ok := value.(float64)
	if !ok {
		return 0, "expected integer"
	}
	if math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 0, "expected finite integer"
	}
	if math.Trunc(raw) != raw {
		return 0, "expected whole integer"
	}
	if math.Abs(raw) > maxSafeInt {
		return 0, "integer exceeds safe exact range"
	}
	return int64(raw), ""
}

func recordNumberIssue(issues *issueCollector, field string, row int, value any, status numberStatus) {
	switch status {
	case numNull:
		issues.add(field, "null numeric value", row, "null")
	case numNonFinite:
		issues.add(field, "non-finite numeric value", row, valueKind(value))
	default:
		issues.add(field, "unparseable numeric value", row, valueKind(value))
	}
}

type scaledFloat struct {
	frac float64
	exp  int
}

func makeScaled(v float64, baseExp int) scaledFloat {
	if v == 0 {
		return scaledFloat{}
	}
	frac, exp := math.Frexp(v)
	return scaledFloat{frac: frac, exp: baseExp + exp}
}

func toScaled(v float64) scaledFloat {
	return makeScaled(v, 0)
}

func (s scaledFloat) negate() scaledFloat {
	return scaledFloat{frac: -s.frac, exp: s.exp}
}

func (s scaledFloat) toFloat64() (float64, bool) {
	if s.frac == 0 {
		return 0, true
	}
	val := math.Ldexp(s.frac, s.exp)
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, false
	}
	return normalizeZero(val), true
}

func addScaledFloat(a, b scaledFloat) (scaledFloat, scaledFloat) {
	if a.frac == 0 {
		return b, scaledFloat{}
	}
	if b.frac == 0 {
		return a, scaledFloat{}
	}
	if a.exp < b.exp {
		a, b = b, a
	}
	diff := a.exp - b.exp
	if diff > 54 {
		return a, b
	}
	x := a.frac
	y := math.Ldexp(b.frac, -diff)
	s := x + y
	v := s - x
	e := (x - (s - v)) + (y - v)
	return makeScaled(s, a.exp), makeScaled(e, a.exp)
}

func mulScaledFloat(a, b scaledFloat) scaledFloat {
	if a.frac == 0 || b.frac == 0 {
		return scaledFloat{}
	}
	return makeScaled(a.frac*b.frac, a.exp+b.exp)
}

func sqrtScaledFloat(a scaledFloat) (float64, bool) {
	if a.frac <= 0 {
		return 0, true
	}
	frac, exp := a.frac, a.exp
	if exp&1 != 0 {
		frac *= 2
		exp--
	}
	val := math.Ldexp(math.Sqrt(frac), exp/2)
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, false
	}
	return normalizeZero(val), true
}

type scaledSum struct {
	hi    scaledFloat
	lo    scaledFloat
	count int
	min   float64
	max   float64
}

func newScaledSum(v float64) scaledSum {
	v = normalizeZero(v)
	return scaledSum{hi: toScaled(v), count: 1, min: v, max: v}
}

func (s *scaledSum) addScaled(x scaledFloat) {
	if x.frac == 0 {
		return
	}
	s1, e1 := addScaledFloat(s.hi, x)
	s2, _ := addScaledFloat(s.lo, e1)
	s.hi, s.lo = addScaledFloat(s1, s2)
}

func (s *scaledSum) add(v float64) {
	v = normalizeZero(v)
	if s.count == 0 {
		*s = newScaledSum(v)
		return
	}
	s.addScaled(toScaled(v))
	s.count++
	if v < s.min {
		s.min = v
	}
	if v > s.max {
		s.max = v
	}
}

func mergeScaledSum(a, b scaledSum) scaledSum {
	if a.count == 0 {
		return b
	}
	if b.count == 0 {
		return a
	}
	out := a
	out.addScaled(b.hi)
	out.addScaled(b.lo)
	out.count += b.count
	if b.min < out.min {
		out.min = b.min
	}
	if b.max > out.max {
		out.max = b.max
	}
	return out
}

func (s scaledSum) sumScaled() scaledFloat {
	total, _ := addScaledFloat(s.hi, s.lo)
	return total
}

func (s scaledSum) sumFloat() (float64, bool) {
	return s.sumScaled().toFloat64()
}

func (s scaledSum) meanScaled() scaledFloat {
	if s.count == 0 {
		return scaledFloat{}
	}
	if s.min == s.max {
		return toScaled(s.min)
	}
	total := s.sumScaled()
	if total.frac == 0 {
		return scaledFloat{}
	}
	return makeScaled(total.frac/float64(s.count), total.exp)
}

func (s scaledSum) mean() (float64, bool) {
	if s.count == 0 {
		return 0, true
	}
	if s.min == s.max {
		return normalizeZero(s.min), true
	}
	m := s.meanScaled()
	if m.frac == 0 {
		return 0, true
	}
	val, ok := m.toFloat64()
	if !ok {
		if m.frac > 0 {
			val = s.max
		} else {
			val = s.min
		}
	}
	if val < s.min {
		val = s.min
	} else if val > s.max {
		val = s.max
	}
	return normalizeZero(val), true
}

func safeStats(values []float64) (minVal, maxVal, mean, median, stdev float64, ok bool) {
	count := len(values)
	if count == 0 {
		return 0, 0, 0, 0, 0, true
	}
	sorted := slices.Clone(values)
	sort.Float64s(sorted)
	minVal, maxVal = normalizeZero(sorted[0]), normalizeZero(sorted[count-1])
	if minVal == maxVal {
		return minVal, maxVal, minVal, minVal, 0, true
	}
	if count%2 == 0 {
		var midAcc scaledSum
		midAcc.add(sorted[count/2-1])
		midAcc.add(sorted[count/2])
		median, _ = midAcc.mean()
	} else {
		median = normalizeZero(sorted[count/2])
	}
	var meanAcc scaledSum
	for _, value := range values {
		meanAcc.add(value)
	}
	mean, ok = meanAcc.mean()
	if !ok {
		return 0, 0, 0, 0, 0, false
	}
	meanScaled := meanAcc.meanScaled()
	var sqAcc scaledSum
	for _, value := range sorted {
		diff, _ := addScaledFloat(toScaled(value), meanScaled.negate())
		sqAcc.addScaled(mulScaledFloat(diff, diff))
	}
	sqTotal := sqAcc.sumScaled()
	variance := makeScaled(sqTotal.frac/float64(count), sqTotal.exp)
	stdev, ok = sqrtScaledFloat(variance)
	if !ok {
		return 0, 0, 0, 0, 0, false
	}
	return minVal, maxVal, mean, median, stdev, true
}

func object(pairs ...any) *openuilang.Object {
	out := openuilang.NewObject()
	for i := 0; i+1 < len(pairs); i += 2 {
		out.Set(pairs[i].(string), pairs[i+1])
	}
	return out
}
