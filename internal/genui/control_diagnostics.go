package genui

import (
	"fmt"
	"math"
	"strconv"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	maxControlDiagDepth    = 64
	maxControlDiagElements = 4096
	maxControlDiagSteps    = 65536
	maxControlDiagOptions  = 1024
	maxControlDiagnostics  = 32
	sliderStepRelTol       = 1e-9
	sliderStepULPMult      = 64
	sliderFloat64Eps       = 0x1p-52
)

type controlVisitKey struct {
	el    *openuilang.Element
	owner string
}

type primitiveKind string

const (
	primNone   primitiveKind = ""
	primString primitiveKind = "string"
	primNumber primitiveKind = "number"
	primBool   primitiveKind = "boolean"
)

type primitiveKey struct {
	kind primitiveKind
	text string
	num  float64
	flag bool
}

func appendControlValueDiagnostics(degraded []DegradedProperty, root *openuilang.Element, session *openuilang.Session) []DegradedProperty {
	if root == nil {
		return degraded
	}
	seenDiag := make(map[DegradedProperty]struct{}, len(degraded))
	for _, item := range degraded {
		seenDiag[item] = struct{}{}
	}
	added := 0
	emit := func(prop DegradedProperty) {
		if added >= maxControlDiagnostics {
			return
		}
		if prop.Statement == "" {
			prop.Statement = "root"
		}
		if _, dup := seenDiag[prop]; dup {
			return
		}
		seenDiag[prop] = struct{}{}
		degraded = append(degraded, prop)
		added++
	}

	seen := map[controlVisitKey]bool{}
	elements := 0
	steps := 0

	var walk func(value any, owner string, depth int)
	walk = func(value any, owner string, depth int) {
		if depth > maxControlDiagDepth || elements >= maxControlDiagElements || steps >= maxControlDiagSteps || added >= maxControlDiagnostics {
			return
		}
		steps++
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				if elements >= maxControlDiagElements || steps >= maxControlDiagSteps || added >= maxControlDiagnostics {
					return
				}
				steps++
				switch item.(type) {
				case *openuilang.Element, []any:
					walk(item, owner, depth+1)
				}
			}
		case *openuilang.Element:
			if v == nil {
				return
			}
			if v.StatementID != "" {
				owner = v.StatementID
			}
			key := controlVisitKey{el: v, owner: owner}
			if seen[key] {
				return
			}
			seen[key] = true
			elements++
			if v.Props == nil {
				return
			}
			switch v.Type {
			case "Select", "RadioGroup", "SegmentedControl":
				checkChoiceControl(v, owner, session, emit)
			case "Slider":
				checkSliderControl(v, owner, session, emit)
			case "Chart", "Svg", "G":
				return
			case "Popover":
				walk(propValue(v.Props, "trigger"), owner, depth+1)
				walk(propValue(v.Props, "content"), owner, depth+1)
			case "Flashcard":
				walk(propValue(v.Props, "front"), owner, depth+1)
				walk(propValue(v.Props, "back"), owner, depth+1)
			case "List":
				walk(propValue(v.Props, "items"), owner, depth+1)
			case "Table":
				walk(propValue(v.Props, "rows"), owner, depth+1)
			case "Text":
				textVal := propValue(v.Props, "text")
				switch textVal.(type) {
				case *openuilang.Element, []any:
					walk(textVal, owner, depth+1)
				}
			default:
				if children := propValue(v.Props, "children"); children != nil {
					walk(children, owner, depth+1)
				}
			}
		}
	}

	walk(root, "", 0)
	return degraded
}

func propValue(props *openuilang.Object, name string) any {
	if props == nil {
		return nil
	}
	v, _ := props.Get(name)
	return v
}

func resolveControlValue(el *openuilang.Element, prop string, session *openuilang.Session) any {
	raw := propValue(el.Props, prop)
	if binding, ok := raw.(*openuilang.Binding); ok {
		if session == nil {
			return nil
		}
		v, _ := session.Get(binding.Target)
		return v
	}
	return raw
}

func classifyPrimitive(value any) (primitiveKey, bool) {
	switch v := value.(type) {
	case string:
		return primitiveKey{kind: primString, text: v}, true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return primitiveKey{}, false
		}
		if v == 0 {
			v = 0
		}
		return primitiveKey{kind: primNumber, text: strconv.FormatFloat(v, 'f', -1, 64), num: v}, true
	case bool:
		return primitiveKey{kind: primBool, text: strconv.FormatBool(v), flag: v}, true
	default:
		return primitiveKey{}, false
	}
}

func samePrimitive(a, b primitiveKey) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case primString:
		return a.text == b.text
	case primNumber:
		return a.num == b.num
	case primBool:
		return a.flag == b.flag
	default:
		return false
	}
}

func orderedKinds(a, b primitiveKind) (primitiveKind, primitiveKind) {
	if a <= b {
		return a, b
	}
	return b, a
}

func extractChoiceValues(raw any, limit int) ([]any, bool) {
	var out []any
	steps := 0
	truncated := false
	var walk func(any, int)
	walk = func(value any, depth int) {
		if value == nil {
			return
		}
		if depth > maxControlDiagDepth || steps >= maxControlDiagSteps {
			truncated = true
			return
		}
		steps++
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				if item == nil {
					continue
				}
				if len(out) >= limit || steps >= maxControlDiagSteps {
					truncated = true
					return
				}
				walk(item, depth+1)
			}
		case *openuilang.Object:
			if v == nil {
				return
			}
			labelVal, _ := v.Get("label")
			optVal, _ := v.Get("value")
			textVal := labelVal
			if textVal == nil {
				textVal = optVal
			}
			if textVal == nil {
				return
			}
			if len(out) >= limit {
				truncated = true
				return
			}
			if optVal == nil {
				if pk, ok := classifyPrimitive(textVal); ok {
					optVal = pk.text
				} else {
					optVal = ""
				}
			}
			out = append(out, optVal)
		case string, float64, bool:
			if len(out) >= limit {
				truncated = true
				return
			}
			out = append(out, v)
		}
	}
	walk(raw, 0)
	return out, truncated
}

func checkChoiceControl(el *openuilang.Element, owner string, session *openuilang.Session, emit func(DegradedProperty)) {
	optionValues, truncated := extractChoiceValues(propValue(el.Props, "options"), maxControlDiagOptions)
	if len(optionValues) == 0 {
		return
	}
	seenKeyKind := make(map[string]primitiveKind, len(optionValues))
	var collisionA, collisionB primitiveKind

	valKey, hasVal := classifyPrimitive(resolveControlValue(el, "value", session))
	exactMatch := false
	var mismatchOptKind primitiveKind

	for _, optVal := range optionValues {
		optKey, ok := classifyPrimitive(optVal)
		if !ok {
			continue
		}
		if prevKind, exists := seenKeyKind[optKey.text]; exists {
			if prevKind != optKey.kind && collisionA == primNone {
				collisionA, collisionB = orderedKinds(prevKind, optKey.kind)
			}
		} else {
			seenKeyKind[optKey.text] = optKey.kind
		}
		if hasVal && optKey.text == valKey.text {
			if samePrimitive(valKey, optKey) {
				exactMatch = true
			} else if mismatchOptKind == primNone {
				mismatchOptKind = optKey.kind
			}
		}
	}

	if hasVal && !truncated && !exactMatch && mismatchOptKind != primNone {
		emit(DegradedProperty{
			Statement: owner,
			Component: el.Type,
			Property:  "value",
			Message:   fmt.Sprintf("%s value (%s) matches a %s option only as text. Match their primitive types.", el.Type, valKey.kind, mismatchOptKind),
		})
	}
	if collisionA != primNone {
		emit(DegradedProperty{
			Statement: owner,
			Component: el.Type,
			Property:  "options",
			Message:   fmt.Sprintf("%s mixes %s and %s options with the same UI key. Use one type or distinct values.", el.Type, collisionA, collisionB),
		})
	}
}

func finiteFloat(value any) (float64, bool) {
	v, ok := value.(float64)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if v == 0 {
		return 0, true
	}
	return v, true
}

func checkSliderControl(el *openuilang.Element, owner string, session *openuilang.Session, emit func(DegradedProperty)) {
	lo, okLo := finiteFloat(propValue(el.Props, "min"))
	hi, okHi := finiteFloat(propValue(el.Props, "max"))
	if !okLo || !okHi || !(hi > lo) {
		return
	}
	step, okStep := finiteFloat(propValue(el.Props, "step"))
	if !okStep || !(step > 0) {
		return
	}
	val, okVal := finiteFloat(resolveControlValue(el, "value", session))
	if !okVal {
		return
	}
	tol := SliderStepTolerance(val, lo, hi, step)
	if val < lo-tol || val > hi+tol || SliderValueOnStep(val, lo, hi, step) {
		return
	}
	emit(DegradedProperty{
		Statement: owner,
		Component: "Slider",
		Property:  "value",
		Message:   "Slider initial value is not reachable by step. Align value, min, or step.",
	})
}

func SliderStepTolerance(v, lo, hi, step float64) float64 {
	scale := max(math.Abs(v), math.Abs(lo), math.Abs(hi), step)
	return max(step*sliderStepRelTol, sliderStepULPMult*sliderFloat64Eps*scale)
}

func SliderValueOnStep(v, lo, hi, step float64) bool {
	if !(step > 0) || !(hi > lo) {
		return true
	}
	tol := SliderStepTolerance(v, lo, hi, step)
	if math.Abs(v-lo) <= tol || math.Abs(v-hi) <= tol {
		return true
	}
	if tol >= 0.5*step {
		return true
	}
	steps := (v - lo) / step
	if math.IsNaN(steps) || math.IsInf(steps, 0) || math.Abs(steps) >= 1<<52 {
		return true
	}
	nearest := math.Round(steps)
	snapped := lo + nearest*step
	if math.IsNaN(snapped) || math.IsInf(snapped, 0) {
		return true
	}
	return snapped >= lo-tol && snapped <= hi+tol && math.Abs(v-snapped) <= tol
}
