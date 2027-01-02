package openuilang

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type Object struct {
	Keys   []string
	Values map[string]any
}

func NewObject() *Object { return &Object{Values: map[string]any{}} }

func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	value, ok := o.Values[key]
	return value, ok
}

func (o *Object) Set(key string, value any) {
	if _, ok := o.Values[key]; !ok {
		o.Keys = append(o.Keys, key)
	}
	o.Values[key] = value
}

func (o *Object) Delete(key string) {
	if _, ok := o.Values[key]; !ok {
		return
	}
	delete(o.Values, key)
	for i, existing := range o.Keys {
		if existing == key {
			o.Keys = append(o.Keys[:i:i], o.Keys[i+1:]...)
			return
		}
	}
}

func (o *Object) clone() *Object {
	out := NewObject()
	for _, key := range o.Keys {
		out.Set(key, o.Values[key])
	}
	return out
}

type Element struct {
	Type        string
	StatementID string
	Props       *Object
	dynamic     bool
	formSite    int
}

func (e *Element) FormSite() int {
	if e == nil {
		return 0
	}
	return e.formSite
}

type lexicalBinding struct {
	name   string
	value  any
	parent *lexicalBinding
}

func (b *lexicalBinding) lookup(name string) (any, bool) {
	for cur := b; cur != nil; cur = cur.parent {
		if cur.name == name {
			return cur.value, true
		}
	}
	return nil, false
}

type Binding struct {
	Target string
	expr   *node
	locals *lexicalBinding
}

type ActionStep struct {
	Type        string
	Message     string
	Context     any
	URL         string
	Target      string
	Targets     []string
	StatementID string
	RefType     string
	Name        string
	Params      *Object
	value       *node
	locals      *lexicalBinding
	custom      bool
}

type ActionPlan struct {
	Steps     []ActionStep
	Submit    bool
	Invalid   bool
	malformed bool
	empty     bool
	skipped   bool
}

func (p *ActionPlan) Malformed() bool {
	return p != nil && p.malformed
}

func (p *ActionPlan) Empty() bool {
	return p != nil && p.empty
}

func (p *ActionPlan) HasToAssistant() bool {
	if p == nil {
		return false
	}
	for _, step := range p.Steps {
		if step.Type == "continue_conversation" {
			return true
		}
	}
	return false
}

type undefinedValue struct{}

var undefined = undefinedValue{}

func isNullish(value any) bool {
	if value == nil {
		return true
	}
	_, ok := value.(undefinedValue)
	return ok
}

func orNull(value any) any {
	if isNullish(value) {
		return nil
	}
	return value
}

func decodeOrdered(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := decodeOrderedValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err == nil {
		return nil, fmt.Errorf("unexpected data after JSON value")
	}
	return value, nil
}

func decodeOrderedValue(decoder *json.Decoder) (any, error) {
	tok, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch v := tok.(type) {
	case json.Delim:
		if v == '{' {
			out := NewObject()
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				value, err := decodeOrderedValue(decoder)
				if err != nil {
					return nil, err
				}
				out.Set(key.(string), value)
			}
			_, err := decoder.Token()
			return out, err
		}
		out := []any{}
		for decoder.More() {
			value, err := decodeOrderedValue(decoder)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
		_, err := decoder.Token()
		return out, err
	case json.Number:
		return v.Float64()
	}
	return tok, nil
}

func truthy(value any) bool {
	switch v := value.(type) {
	case nil, undefinedValue:
		return false
	case bool:
		return v
	case float64:
		return v != 0 && !math.IsNaN(v)
	case string:
		return v != ""
	}
	return true
}

var decimalLiteral = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

func isNumberSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\v' || r == '\f' || r == 0xa0 || r == 0xfeff || r == 0x2028 || r == 0x2029
}

func stringToNumber(s string) float64 {
	s = strings.TrimFunc(s, isNumberSpace)
	switch s {
	case "":
		return 0
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			if strings.ContainsAny(s[2:], "_+-") {
				return math.NaN()
			}
			value, err := strconv.ParseUint(s[2:], base, 64)
			if err != nil {
				return math.NaN()
			}
			return float64(value)
		}
	}
	if !decimalLiteral.MatchString(s) {
		return math.NaN()
	}
	value, _ := strconv.ParseFloat(s, 64)
	return value
}

func toNumber(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case string:
		n := stringToNumber(v)
		if math.IsNaN(n) {
			return 0
		}
		return n
	case bool:
		if v {
			return 1
		}
	}
	return 0
}

func numberString(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case f == 0:
		return "0"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	sign := ""
	if f < 0 {
		sign = "-"
		f = -f
	}
	sci := strconv.FormatFloat(f, 'e', -1, 64)
	mantissa, exponent, _ := strings.Cut(sci, "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	exp, _ := strconv.Atoi(exponent)
	k, n := len(digits), exp+1
	switch {
	case k <= n && n <= 21:
		return sign + digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return sign + digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		return sign + "0." + strings.Repeat("0", -n) + digits
	}
	e := strconv.Itoa(n - 1)
	if n-1 > 0 {
		e = "+" + e
	}
	if k == 1 {
		return sign + digits + "e" + e
	}
	return sign + digits[:1] + "." + digits[1:] + "e" + e
}

func toString(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case undefinedValue:
		return "undefined"
	case string:
		return v
	case float64:
		return numberString(v)
	case bool:
		if v {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			if !isNullish(item) {
				parts[i] = toString(item)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

func stringOrEmpty(value any) string {
	if isNullish(value) {
		return ""
	}
	return toString(value)
}

func isPrimitive(value any) bool {
	switch value.(type) {
	case string, float64, bool:
		return true
	}
	return false
}

func sameReference(a, b any) bool {
	switch x := a.(type) {
	case []any:
		y, ok := b.([]any)
		return ok && len(x) == len(y) && len(x) > 0 && &x[0] == &y[0]
	case *Object:
		y, ok := b.(*Object)
		return ok && x == y
	case *Element:
		y, ok := b.(*Element)
		return ok && x == y
	}
	return false
}

func looseEqual(a, b any) bool {
	if isNullish(a) || isNullish(b) {
		return isNullish(a) && isNullish(b)
	}
	switch x := a.(type) {
	case float64:
		switch y := b.(type) {
		case float64:
			return x == y
		case string:
			return x == stringToNumber(y)
		case bool:
			return x == toNumber(y)
		}
		return looseEqual(a, toString(b))
	case string:
		switch y := b.(type) {
		case string:
			return x == y
		case float64:
			return stringToNumber(x) == y
		case bool:
			return stringToNumber(x) == toNumber(y)
		}
		return x == toString(b)
	case bool:
		if y, ok := b.(bool); ok {
			return x == y
		}
		return looseEqual(toNumber(x), b)
	}
	if isPrimitive(b) {
		return looseEqual(b, a)
	}
	return sameReference(a, b)
}

func strictEqual(a, b any) bool {
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	}
	return false
}

func UTF16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func ParseArrayIndex(raw string, maxIndex int) (int, bool) {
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
	if err != nil || index < 0 || (maxIndex > 0 && index > maxIndex) {
		return -1, false
	}
	return index, true
}

type FieldSegment struct {
	Key     string
	Index   int
	Bracket bool
	Offset  int
}

type FieldPath struct {
	Raw         string
	Simple      bool
	SingleIndex int
	Segments    []FieldSegment
	SyntaxErr   string
}

func CompileFieldPath(field string, maxDepth, maxIndex int) FieldPath {
	if field == "" {
		return FieldPath{Raw: "", Simple: true, SingleIndex: -1}
	}
	if !strings.ContainsAny(field, ".[]") {
		idx, _ := ParseArrayIndex(field, maxIndex)
		return FieldPath{Raw: field, Simple: true, SingleIndex: idx}
	}
	var segments []FieldSegment
	i := 0
	for i < len(field) {
		if field[i] == '.' {
			return FieldPath{Raw: field, SingleIndex: -1, SyntaxErr: "invalid field path syntax"}
		}
		if field[i] == '[' {
			end := strings.IndexByte(field[i+1:], ']')
			if end < 0 {
				return FieldPath{Raw: field, SingleIndex: -1, SyntaxErr: "unclosed array bracket in field path"}
			}
			inner := field[i+1 : i+1+end]
			idx, ok := ParseArrayIndex(inner, maxIndex)
			if !ok {
				return FieldPath{Raw: field, SingleIndex: -1, SyntaxErr: "invalid array index in field path"}
			}
			segments = append(segments, FieldSegment{Key: inner, Index: idx, Bracket: true, Offset: i})
			if maxDepth > 0 && len(segments) > maxDepth {
				return FieldPath{Raw: field, SingleIndex: -1, SyntaxErr: fmt.Sprintf("field path exceeds maximum depth of %d", maxDepth)}
			}
			i += end + 2
			if i < len(field) {
				if field[i] == '.' {
					i++
					if i == len(field) {
						return FieldPath{Raw: field, SingleIndex: -1, SyntaxErr: "trailing dot in field path"}
					}
				} else if field[i] != '[' {
					return FieldPath{Raw: field, SingleIndex: -1, SyntaxErr: "expected '.' or '[' after ']'"}
				}
			}
			continue
		}
		start := i
		for i < len(field) && field[i] != '.' && field[i] != '[' && field[i] != ']' {
			i++
		}
		if i < len(field) && field[i] == ']' {
			return FieldPath{Raw: field, SingleIndex: -1, SyntaxErr: "unexpected ']' in field path"}
		}
		part := field[start:i]
		idx, _ := ParseArrayIndex(part, maxIndex)
		segments = append(segments, FieldSegment{Key: part, Index: idx, Offset: start})
		if maxDepth > 0 && len(segments) > maxDepth {
			return FieldPath{Raw: field, SingleIndex: -1, SyntaxErr: fmt.Sprintf("field path exceeds maximum depth of %d", maxDepth)}
		}
		if i < len(field) && field[i] == '.' {
			i++
			if i == len(field) {
				return FieldPath{Raw: field, SingleIndex: -1, SyntaxErr: "trailing dot in field path"}
			}
		}
	}
	return FieldPath{Raw: field, SingleIndex: -1, Segments: segments}
}

func readFieldStep(object any, field string, index int, bracket bool) (any, bool, string) {
	switch v := object.(type) {
	case nil, undefinedValue:
		return nil, false, ""
	case *Object:
		if v == nil {
			return nil, false, ""
		}
		if bracket {
			return nil, false, "cannot apply array index to object"
		}
		value, found := v.Get(field)
		if !found {
			return nil, false, ""
		}
		return value, true, ""
	case string:
		if !bracket && field == "length" {
			return float64(UTF16Len(v)), true, ""
		}
		return nil, false, "cannot traverse non-container"
	case []any:
		if !bracket && field == "length" {
			return float64(len(v)), true, ""
		}
		if index < 0 {
			return nil, false, "invalid array access"
		}
		if index >= len(v) {
			return nil, false, ""
		}
		return v[index], true, ""
	default:
		return nil, false, "cannot traverse non-container"
	}
}

func (p FieldPath) Read(item any) (any, bool, string) {
	if p.Raw == "" {
		return orNull(item), true, ""
	}
	if p.Simple {
		return readFieldStep(item, p.Raw, p.SingleIndex, false)
	}
	if obj, ok := item.(*Object); ok && obj != nil {
		if value, found := obj.Get(p.Raw); found {
			return value, true, ""
		}
	}
	if p.SyntaxErr != "" {
		return nil, false, p.SyntaxErr
	}
	current := item
	for _, seg := range p.Segments {
		if obj, ok := current.(*Object); ok && obj != nil && !seg.Bracket && seg.Offset > 0 {
			if value, found := obj.Get(p.Raw[seg.Offset:]); found {
				return value, true, ""
			}
		}
		next, found, reason := readFieldStep(current, seg.Key, seg.Index, seg.Bracket)
		if !found || reason != "" {
			return nil, false, reason
		}
		current = next
	}
	return current, true, ""
}
