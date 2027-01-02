package nativegenui

import (
	"math"
	"strconv"
	"strings"
)

const sliderMaxPlaces = 4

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
