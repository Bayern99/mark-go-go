package openuilang

import (
	"fmt"
	"math"
	"math/bits"
	"strings"
)

func isFiniteNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func valueKind(value any) string {
	switch value.(type) {
	case nil, undefinedValue:
		return "null"
	case *Element:
		return "component"
	case *ActionPlan:
		return "action"
	case *Binding:
		return "binding"
	default:
		return jsType(value)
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
		if strings.TrimFunc(v, isNumberSpace) == "" {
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

func avgScaled(list []any, count int, low, high float64) float64 {
	if low == high {
		return low
	}
	shift := bits.Len(uint(count))
	var sum, comp float64
	for _, item := range list {
		n, present, _ := aggregateNumber("Avg", 0, item)
		if !present {
			continue
		}
		s := math.Ldexp(n, -shift)
		t := sum + s
		if math.Abs(sum) >= math.Abs(s) {
			comp += (sum - t) + s
		} else {
			comp += (s - t) + sum
		}
		sum = t
	}
	denom := float64(count)
	result := math.Ldexp(sum/denom+comp/denom, shift)
	if result < low {
		return low
	}
	if result > high {
		return high
	}
	return result
}

func missingWarning(name string, missing, total int) string {
	if missing == 0 {
		return ""
	}
	if missing == 1 {
		return fmt.Sprintf("@%s skipped 1 missing item out of %d", name, total)
	}
	return fmt.Sprintf("@%s skipped %d missing items out of %d", name, missing, total)
}

func aggregateNumeric(name string, args []any) (any, string, string) {
	if len(args) == 0 {
		return nil, "", fmt.Sprintf("@%s expects an array of numbers, got missing argument", name)
	}
	list, isList := args[0].([]any)
	if !isList {
		return nil, "", fmt.Sprintf("@%s expects an array of numbers, got %s", name, valueKind(args[0]))
	}
	if len(list) == 0 {
		return 0.0, "", ""
	}
	var (
		count    int
		missing  int
		acc      float64
		low      float64
		high     float64
		overflow bool
	)
	for i, item := range list {
		n, present, errMsg := aggregateNumber(name, i, item)
		if errMsg != "" {
			return nil, "", errMsg
		}
		if !present {
			missing++
			continue
		}
		count++
		if count == 1 {
			acc, low, high = n, n, n
			continue
		}
		if n < low {
			low = n
		}
		if n > high {
			high = n
		}
		switch name {
		case "Min":
			acc = low
		case "Max":
			acc = high
		case "Sum":
			acc += n
			if !isFiniteNumber(acc) {
				return nil, "", fmt.Sprintf("@%s overflowed to a non-finite number", name)
			}
		case "Avg":
			if !overflow {
				acc += n
				if !isFiniteNumber(acc) {
					overflow = true
				}
			}
		}
	}
	if count == 0 {
		return nil, "", fmt.Sprintf("@%s received no numeric values", name)
	}
	warnMsg := missingWarning(name, missing, len(list))
	if name != "Avg" {
		return acc, warnMsg, ""
	}
	if !overflow {
		result := acc / float64(count)
		if isFiniteNumber(result) {
			return result, warnMsg, ""
		}
	}
	result := avgScaled(list, count, low, high)
	if !isFiniteNumber(result) {
		return nil, "", fmt.Sprintf("@%s overflowed to a non-finite number", name)
	}
	return result, warnMsg, ""
}
