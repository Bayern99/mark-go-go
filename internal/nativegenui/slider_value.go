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
	sliderMaxPlaces  = 6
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

func formatSliderValue(value, step float64, unit string) string {
	value = normalizeSliderZero(value)
	places := 2
	if step > 0 {
		if sd := sliderDecimals(step); sd > places && sd <= sliderMaxPlaces {
			places = sd
		}
		if vd := sliderDecimals(value); vd > places && vd <= sliderMaxPlaces {
			places = vd
		}
	}
	if places == 2 {
		return measure(value, unit)
	}
	return attachSliderUnit(groupedAt(value, places), unit)
}

func attachSliderUnit(text, unit string) string {
	switch unit {
	case "":
		return text
	case "$", "€", "£", "¥":
		return unit + text
	case "%":
		return text + unit
	}
	return text + " " + unit
}

func groupedAt(value float64, places int) string {
	text := strconv.FormatFloat(value, 'f', places, 64)
	if strings.Contains(text, ".") {
		text = strings.TrimRight(text, "0")
		text = strings.TrimRight(text, ".")
	}
	if text == "-0" || text == "" {
		text = "0"
	}
	whole, fraction, _ := strings.Cut(text, ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "−", whole[1:]
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if fraction != "" {
		whole += "." + fraction
	}
	return sign + whole
}
