package openuilang

import (
	"math"
	"strconv"
	"strings"
	"time"
)

const ISODateLayout = "2006-01-02"

const (
	sliderStepRelTol  = 1e-9
	sliderStepULPMult = 64
	sliderFloat64Eps  = 0x1p-52
)

func ParseISODate(v string) (time.Time, bool) {
	parsed, err := time.Parse(ISODateLayout, v)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

func CanonicalISODate(v string) (string, time.Time, bool) {
	parsed, ok := ParseISODate(v)
	if !ok {
		return "", time.Time{}, false
	}
	return parsed.Format(ISODateLayout), parsed, true
}

func EmptyDateValue(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case *Object:
		if v == nil {
			return true
		}
		if inner, ok := v.Get("value"); ok {
			return EmptyDateValue(inner)
		}
		return len(v.Keys) == 0
	}
	return false
}

func ValidateDateValue(value any, low, high string, rules any, formatRangeBound func(string) string) string {
	if EmptyDateValue(value) {
		return ValidateField("", rules)
	}
	raw, isText := value.(string)
	if !isText {
		return "Choose a valid date"
	}
	iso, parsed, ok := CanonicalISODate(raw)
	if !ok {
		return "Choose a valid date"
	}
	y, m, d := parsed.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	fmtBound := formatRangeBound
	if fmtBound == nil {
		fmtBound = func(s string) string { return s }
	}
	if lowDate, ok := ParseISODate(low); ok && day.Before(lowDate) {
		return "Choose " + fmtBound(low) + " or later"
	}
	if highDate, ok := ParseISODate(high); ok && day.After(highDate) {
		return "Choose " + fmtBound(high) + " or earlier"
	}
	if rules != nil {
		return ValidateField(iso, rules)
	}
	return ""
}

func NormalizeChoiceFieldValue(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func ValidateFormControlValue(compType string, value any, low, high string, rules any, formatRangeBound func(string) string) (string, bool) {
	switch compType {
	case "Input", "TextArea":
		return ValidateField(value, rules), true
	case "Select", "RadioGroup":
		return ValidateField(NormalizeChoiceFieldValue(value), rules), true
	case "Checkbox":
		var held any = ""
		if value == true {
			held = true
		}
		return ValidateField(held, rules), true
	case "DatePicker":
		return ValidateDateValue(value, low, high, rules, formatRangeBound), true
	default:
		return "", false
	}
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

func normalizeSliderZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func clampSliderValue(v, lo, hi float64) float64 {
	return normalizeSliderZero(min(max(v, lo), hi))
}

func sliderDecimals(v float64) int {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	s := strconv.FormatFloat(math.Abs(v), 'e', -1, 64)
	mant, expStr, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expStr)
	digits := 0
	if _, frac, ok := strings.Cut(mant, "."); ok {
		digits = len(frac)
	}
	return max(digits-exp, 0)
}

func cleanSliderFloat(v, lo, step float64) float64 {
	d := max(sliderDecimals(step), sliderDecimals(lo))
	if d < 15 && math.Abs(v) < 1e15 {
		if r, err := strconv.ParseFloat(strconv.FormatFloat(v, 'f', d, 64), 64); err == nil {
			v = r
		}
	}
	return normalizeSliderZero(v)
}

func SnapSliderValue(v, lo, hi, step float64) float64 {
	v = clampSliderValue(v, lo, hi)
	if !(step > 0) || !(hi > lo) {
		return v
	}
	tol := SliderStepTolerance(v, lo, hi, step)
	if math.Abs(v-lo) <= tol {
		return normalizeSliderZero(lo)
	}
	if math.Abs(v-hi) <= tol {
		return normalizeSliderZero(hi)
	}
	if tol >= 0.5*step {
		return v
	}
	spanSteps := (hi - lo) / step
	if math.IsNaN(spanSteps) || math.IsInf(spanSteps, 0) || spanSteps >= 1<<52 {
		return v
	}
	maxIdx := math.Floor(spanSteps + tol/step)
	lastGrid := cleanSliderFloat(lo+maxIdx*step, lo, step)
	if lastGrid > hi {
		lastGrid = hi
	}
	if v > lastGrid {
		if hi-v <= v-lastGrid {
			return normalizeSliderZero(hi)
		}
		return lastGrid
	}
	k := math.Round((v - lo) / step)
	return clampSliderValue(cleanSliderFloat(lo+k*step, lo, step), lo, hi)
}

func StepSliderValue(cur, lo, hi, step float64, delta int) float64 {
	cur = clampSliderValue(cur, lo, hi)
	if !(step > 0) || !(hi > lo) || delta == 0 {
		return cur
	}
	tol := SliderStepTolerance(cur, lo, hi, step)
	if tol >= 0.5*step {
		return clampSliderValue(cur+float64(delta)*step, lo, hi)
	}
	k := (cur - lo) / step
	if math.IsNaN(k) || math.IsInf(k, 0) || math.Abs(k) >= 1<<52 {
		return clampSliderValue(cur+float64(delta)*step, lo, hi)
	}
	nearest := math.Round(k)
	onGrid := math.Abs(cur-(lo+nearest*step)) <= tol
	var target float64
	switch {
	case onGrid:
		target = nearest + float64(delta)
	case delta > 0:
		target = math.Ceil(k) + float64(delta-1)
	default:
		target = math.Floor(k) + float64(delta+1)
	}
	if target <= 0 {
		return normalizeSliderZero(lo)
	}
	return clampSliderValue(cleanSliderFloat(lo+target*step, lo, step), lo, hi)
}
