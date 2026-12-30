package nativegenui

import (
	"math"
	"strconv"
	"strings"
)

const (
	sliderGridRelTol = 1e-9
	sliderULPMult    = 64
	sliderFloat64Eps = 0x1p-52
	sliderMaxPlaces  = 4
)

func normalizeSliderZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func clampSliderValue(v, lo, hi float64) float64 {
	return normalizeSliderZero(min(max(v, lo), hi))
}

func sliderStepTolerance(v, lo, hi, step float64) float64 {
	scale := max(math.Abs(v), math.Abs(lo), math.Abs(hi), step)
	return max(step*sliderGridRelTol, sliderULPMult*sliderFloat64Eps*scale)
}

func sliderValueOnStep(v, lo, hi, step float64) bool {
	if !(step > 0) || !(hi > lo) {
		return true
	}
	tol := sliderStepTolerance(v, lo, hi, step)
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

func snapSliderValue(v, lo, hi, step float64) float64 {
	v = clampSliderValue(v, lo, hi)
	if !(step > 0) || !(hi > lo) {
		return v
	}
	tol := sliderStepTolerance(v, lo, hi, step)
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

func stepSliderValue(cur, lo, hi, step float64, delta int) float64 {
	cur = clampSliderValue(cur, lo, hi)
	if !(step > 0) || !(hi > lo) || delta == 0 {
		return cur
	}
	tol := sliderStepTolerance(cur, lo, hi, step)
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

func sliderStepPlaces(step float64) int {
	if !(step > 0) || step >= 1 {
		return 0
	}
	mag := max(0, int(math.Ceil(-math.Log10(step))))
	if sd := sliderDecimals(step); sd <= mag+2 {
		return sd
	}
	return mag + 1
}

func formatSliderValue(value, step float64, unit string) string {
	return formatUnit(formatSliderNumber(value, step), unit)
}

func formatSliderNumber(value, step float64) string {
	value = normalizeSliderZero(value)
	if value == 0 {
		return "0"
	}
	stepPlaces := sliderStepPlaces(step)
	places := max(2, stepPlaces)
	if step > 0 {
		if vd := sliderDecimals(value); vd > places && vd <= sliderMaxPlaces {
			places = vd
		}
	}
	absVal := math.Abs(value)
	if places <= sliderMaxPlaces && absVal < 1e13 && (places > 2 || absVal >= 0.01) {
		text := strconv.FormatFloat(value, 'f', places, 64)
		if rounded, err := strconv.ParseFloat(text, 64); err == nil && rounded != 0 && (step <= 0 || math.Abs(value-rounded) < 0.25*step) {
			if places == 2 {
				return grouped(value)
			}
			if strings.Contains(text, ".") {
				text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
			}
			return groupSliderText(text)
		}
	}
	valExp := int(math.Floor(math.Log10(absVal)))
	sig := 4
	if step > 0 {
		sig = min(12, max(sig, valExp+stepPlaces+2))
	}
	text := strconv.FormatFloat(value, 'g', sig, 64)
	text = strings.Replace(text, "e-0", "e-", 1)
	text = strings.Replace(text, "e+0", "e+", 1)
	return groupSliderText(text)
}

func groupSliderText(text string) string {
	if text == "-0" || text == "" {
		return "0"
	}
	if !strings.ContainsAny(text, "eE") {
		whole, frac, hasFrac := strings.Cut(text, ".")
		if w, err := strconv.ParseFloat(whole, 64); err == nil && math.Abs(w) >= 1000 && math.Abs(w) < 1e13 {
			formatted := grouped(w)
			if hasFrac {
				return formatted + "." + frac
			}
			return formatted
		}
	}
	if strings.HasPrefix(text, "-") {
		return "−" + text[1:]
	}
	return text
}
