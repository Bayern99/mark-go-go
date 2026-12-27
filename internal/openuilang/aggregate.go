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

func jsRound(x float64) float64 {
	if math.Abs(x) >= 1<<52 {
		return x
	}
	f := math.Floor(x)
	if x-f >= 0.5 {
		return f + 1
	}
	return f
}

func roundDecimal(n, decimals float64) (float64, bool) {
	if !isFiniteNumber(n) || !isFiniteNumber(decimals) {
		return 0, false
	}
	if n == 0 {
		return 0, true
	}
	d := math.Trunc(decimals)
	if d == 0 {
		return jsRound(n), true
	}
	if d > 0 {
		if n == math.Trunc(n) || d >= 325 {
			return n, true
		}
		if d > 308 {
			const halfStep = 160
			s1 := n * 1e160
			if !isFiniteNumber(s1) || math.Abs(s1) >= 1<<52 {
				return n, true
			}
			factor2 := math.Pow10(int(d) - halfStep)
			scaled := s1 * factor2
			if !isFiniteNumber(scaled) || math.Abs(scaled) >= 1<<52 {
				return n, true
			}
			return (jsRound(scaled) / factor2) / 1e160, true
		}
		factor := math.Pow10(int(d))
		scaled := n * factor
		if !isFiniteNumber(scaled) || math.Abs(scaled) >= 1<<52 {
			return n, true
		}
		return jsRound(scaled) / factor, true
	}
	p := -d
	if p > 308 {
		return 0, true
	}
	unit := math.Pow10(int(p))
	result := jsRound(n/unit) * unit
	if !isFiniteNumber(result) {
		return 0, false
	}
	return result, true
}

type builtinOutcome struct {
	value    any
	warn     string
	err      string
	failKind CallFailureKind
	failPath string
	detail   string
}

func elementwiseFinite(value any, fn func(float64) (float64, bool)) (any, string) {
	if list, ok := value.([]any); ok {
		out := make([]any, len(list))
		for i, item := range list {
			next, detail := elementwiseFinite(item, fn)
			if detail != "" {
				return nil, detail
			}
			out[i] = next
		}
		return out, ""
	}
	n := toNumber(value)
	if !isFiniteNumber(n) {
		return nil, "input is not a finite number"
	}
	out, ok := fn(n)
	if !ok || !isFiniteNumber(out) {
		return nil, "overflowed to a non-finite number"
	}
	return out, ""
}

func numericBuiltin(name string, args []any) builtinOutcome {
	var first, second any
	if len(args) > 0 {
		first = args[0]
	}
	if len(args) > 1 {
		second = args[1]
	}
	run := func(fn func(float64) (float64, bool)) builtinOutcome {
		value, detail := elementwiseFinite(first, fn)
		if detail != "" {
			return builtinOutcome{
				err:      fmt.Sprintf("@%s %s", name, detail),
				failKind: CallFailureEvalError,
				detail:   detail,
			}
		}
		return builtinOutcome{value: value}
	}
	switch name {
	case "Round":
		decimals := toNumber(second)
		if !isFiniteNumber(decimals) {
			detail := "decimals is not a finite number"
			return builtinOutcome{
				err:      "@Round " + detail,
				failKind: CallFailureEvalError,
				detail:   detail,
			}
		}
		return run(func(n float64) (float64, bool) { return roundDecimal(n, decimals) })
	case "Abs":
		return run(func(n float64) (float64, bool) { return math.Abs(n), true })
	case "Floor":
		return run(func(n float64) (float64, bool) { return math.Floor(n), true })
	case "Ceil":
		return run(func(n float64) (float64, bool) { return math.Ceil(n), true })
	}
	return builtinOutcome{}
}

func aggregateNumber(index int, value any) (float64, bool, string, CallFailureKind) {
	if isNullish(value) {
		return 0, false, "", ""
	}
	switch v := value.(type) {
	case float64:
		if !isFiniteNumber(v) {
			return 0, false, fmt.Sprintf("item %d is not a finite number", index), CallFailureEvalError
		}
		return v, true, "", ""
	case string:
		if strings.TrimFunc(v, isNumberSpace) == "" {
			return 0, false, fmt.Sprintf("item %d is not a finite number", index), CallFailureTypeMismatch
		}
		n := stringToNumber(v)
		if !isFiniteNumber(n) {
			return 0, false, fmt.Sprintf("item %d is not a finite number", index), CallFailureTypeMismatch
		}
		return n, true, "", ""
	case bool:
		if v {
			return 1, true, "", ""
		}
		return 0, true, "", ""
	default:
		return 0, false, fmt.Sprintf("item %d expects a finite number, got %s", index, valueKind(value)), CallFailureTypeMismatch
	}
}

func avgScaled(list []any, count int, low, high float64) float64 {
	if low == high {
		return low
	}
	shift := bits.Len(uint(count))
	var sum, comp float64
	for _, item := range list {
		n, present, _, _ := aggregateNumber(0, item)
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

func aggregateNumeric(name string, args []any) builtinOutcome {
	if len(args) == 0 {
		detail := "expects an array of numbers, got missing argument"
		return builtinOutcome{
			err:      fmt.Sprintf("@%s %s", name, detail),
			failKind: CallFailureMissingRequired,
			failPath: "/numbers",
			detail:   detail,
		}
	}
	list, isList := args[0].([]any)
	if !isList {
		kind := CallFailureTypeMismatch
		if isNullish(args[0]) {
			kind = ""
		}
		detail := fmt.Sprintf("expects an array of numbers, got %s", valueKind(args[0]))
		return builtinOutcome{
			err:      fmt.Sprintf("@%s %s", name, detail),
			failKind: kind,
			failPath: "/numbers",
			detail:   detail,
		}
	}
	if len(list) == 0 {
		return builtinOutcome{value: 0.0}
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
		n, present, itemDetail, itemKind := aggregateNumber(i, item)
		if itemDetail != "" {
			return builtinOutcome{
				err:      fmt.Sprintf("@%s %s", name, itemDetail),
				failKind: itemKind,
				failPath: fmt.Sprintf("/numbers/%d", i),
				detail:   itemDetail,
			}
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
				detail := "overflowed to a non-finite number"
				return builtinOutcome{
					err:      fmt.Sprintf("@%s %s", name, detail),
					failKind: CallFailureEvalError,
					detail:   detail,
				}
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
		detail := "received no numeric values"
		return builtinOutcome{
			err:      fmt.Sprintf("@%s %s", name, detail),
			failPath: "/numbers",
			detail:   detail,
		}
	}
	warnMsg := missingWarning(name, missing, len(list))
	if name != "Avg" {
		return builtinOutcome{value: acc, warn: warnMsg}
	}
	if !overflow {
		result := acc / float64(count)
		if isFiniteNumber(result) {
			return builtinOutcome{value: result, warn: warnMsg}
		}
	}
	result := avgScaled(list, count, low, high)
	if !isFiniteNumber(result) {
		detail := "overflowed to a non-finite number"
		return builtinOutcome{
			err:      fmt.Sprintf("@%s %s", name, detail),
			failKind: CallFailureEvalError,
			detail:   detail,
		}
	}
	return builtinOutcome{value: result, warn: warnMsg}
}
