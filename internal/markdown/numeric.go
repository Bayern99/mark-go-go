package markdown

import (
	"regexp"
	"strings"
)

var (
	numericCell    = regexp.MustCompile(`^[-+−]?[$€£¥₹]?\s?\d[\d,]*(\.\d+)?\s?(%|[kKmMbB]|bn)?$`)
	numericMeasure = regexp.MustCompile(`^[-+−]?[$€£¥₹]?\s?\d[\d,]*(\.\d+)?(\s*(?:%|‰|bp|bps|[A-Za-z°℃℉/]{1,6}|[\p{Han}]{1,4}))?$`)
	missingMeasure = regexp.MustCompile(`(?i)^(n/a|—|–|-|待核|待定|未列|未列金额)?$`)
)

func NumericCell(text string) (filled bool, numeric bool) {
	text = strings.TrimSpace(text)
	if missingMeasure.MatchString(text) {
		return false, true
	}
	if strings.ContainsAny(text, "\r\n") {
		return true, false
	}
	return true, numericCell.MatchString(text) || numericMeasure.MatchString(text)
}

func NumericColumn(cells []string) bool {
	filled := 0
	for _, text := range cells {
		got, numeric := NumericCell(text)
		if !numeric {
			return false
		}
		if got {
			filled++
		}
	}
	return filled > 0
}
