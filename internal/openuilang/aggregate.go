package openuilang

import (
	"fmt"
	"math"
	"strings"
)

func isFiniteNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func isScriptSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\v' || r == '\f' || r == 0xa0 || r == 0xfeff || r == 0x2028 || r == 0x2029
}

func valueKind(value any) string {
	switch value.(type) {
	case nil, undefinedValue:
		return "null"
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case []any:
		return "array"
	case *Element:
		return "component"
	case *ActionPlan:
		return "action"
	case *Binding:
		return "binding"
	default:
		return "object"
	}
}

func aggregateNumber(name string, index int, value any) (float64, bool, string) {
	if isNullish(value) {
		return 0, false, ""
	}
	switch v := value.(type) {
	case float64:
		if !isFiniteNumber(v) {
			return 0, false, fmt.Sprintf("@%s item %d is not a finite number", name, index)
		}
		return v, true, ""
	case string:
		if strings.TrimFunc(v, isScriptSpace) == "" {
			return 0, false, fmt.Sprintf("@%s item %d is not a finite number", name, index)
		}
		n := stringToNumber(v)
		if !isFiniteNumber(n) {
			return 0, false, fmt.Sprintf("@%s item %d is not a finite number", name, index)
		}
		return n, true, ""
	case bool:
		if v {
			return 1, true, ""
		}
		return 0, true, ""
	default:
		return 0, false, fmt.Sprintf("@%s item %d expects a finite number, got %s", name, index, valueKind(value))
	}
}

func aggregateNumeric(name string, args []any) (any, string) {
	if len(args) == 0 {
		return nil, fmt.Sprintf("@%s expects an array of numbers, got missing argument", name)
	}
	list, isList := args[0].([]any)
	if !isList {
		return nil, fmt.Sprintf("@%s expects an array of numbers, got %s", name, valueKind(args[0]))
	}
	if len(list) == 0 {
		return 0.0, ""
	}
	values := make([]float64, 0, len(list))
	for i, item := range list {
		n, present, errMsg := aggregateNumber(name, i, item)
		if errMsg != "" {
			return nil, errMsg
		}
		if present {
			values = append(values, n)
		}
	}
	if len(values) == 0 {
		return nil, fmt.Sprintf("@%s received no numeric values", name)
	}
	switch name {
	case "Min":
		best := values[0]
		for _, v := range values[1:] {
			if v < best {
				best = v
			}
		}
		return best, ""
	case "Max":
		best := values[0]
		for _, v := range values[1:] {
			if v > best {
				best = v
			}
		}
		return best, ""
	case "Sum":
		total := values[0]
		for _, v := range values[1:] {
			total += v
			if !isFiniteNumber(total) {
				return nil, fmt.Sprintf("@%s overflowed to a non-finite number", name)
			}
		}
		return total, ""
	case "Avg":
		total := values[0]
		overflow := false
		for _, v := range values[1:] {
			total += v
			if !isFiniteNumber(total) {
				overflow = true
				break
			}
		}
		if !overflow {
			result := total / float64(len(values))
			if isFiniteNumber(result) {
				return result, ""
			}
		}
		mean := 0.0
		scale := 2.0 * float64(len(values))
		for _, v := range values {
			mean += v / scale
		}
		result := mean * 2.0
		if !isFiniteNumber(result) {
			return nil, fmt.Sprintf("@%s overflowed to a non-finite number", name)
		}
		return result, ""
	}
	return nil, ""
}
