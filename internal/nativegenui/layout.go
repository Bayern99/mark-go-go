package nativegenui

import (
	"os"
	"regexp"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func layoutVariant() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MARKGOGO_GENUI_LAYOUT"))) {
	case "v1":
		return "v1"
	case "v2":
		return "v2"
	default:
		return "v0"
	}
}

func layoutConvergesSource() bool {
	v := layoutVariant()
	return v == "v1" || v == "v2"
}

func layoutTunesTable() bool {
	return layoutVariant() == "v2"
}

func sourceNeedsGroup(value any) bool {
	switch v := value.(type) {
	case []any:
		cards := 0
		for _, item := range v {
			if sourceNeedsGroup(item) {
				return true
			}
			if kind(item) == "Card" {
				cards++
			}
		}
		return cards >= 2
	case *openuilang.Element:
		if v == nil {
			return false
		}
		switch v.Type {
		case "Table", "Chart", "Grid", "Carousel",
			"Form", "Input", "TextArea", "Select", "SegmentedControl", "Slider",
			"Checkbox", "RadioGroup", "DatePicker", "Timer", "Flashcard",
			"Button", "IconButton", "Pressable":
			return true
		case "Card", "Col", "Row", "Box", "Source", "List", "ListItem", "Quote":
			return sourceNeedsGroup(props{v.Props}.value("children"))
		}
	}
	return false
}

var numericCellWithUnit = regexp.MustCompile(`^[-+−]?[$€£¥₹]?\s?\d[\d,]*(\.\d+)?\s?(%|[kKmMbB]|bn|元|秒|格)?$`)

func tableNumericPattern() *regexp.Regexp {
	if layoutTunesTable() {
		return numericCellWithUnit
	}
	return numericCell
}

func tableHeaderLabel(name string, rows [][]any, column int) string {
	if !layoutTunesTable() {
		return name
	}
	unit := sharedColumnUnit(rows, column)
	if unit == "" || strings.Contains(name, unit) {
		return name
	}
	return name + "（" + unit + "）"
}

func cellDisplayText(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return (props{}).show(v)
	case *openuilang.Element:
		if v != nil && v.Type == "Text" {
			return props{v.Props}.text("text")
		}
	}
	return strings.TrimSpace((props{}).show(value))
}

func tableCellText(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case *openuilang.Element:
		if layoutTunesTable() && v != nil && v.Type == "Text" {
			return props{v.Props}.text("text"), true
		}
	}
	return "", false
}

func sharedColumnUnit(rows [][]any, column int) string {
	unit := ""
	filled := 0
	for _, row := range rows {
		if column >= len(row) {
			continue
		}
		text := strings.TrimSpace(cellDisplayText(row[column]))
		if text == "" || emptyCell.MatchString(text) {
			continue
		}
		filled++
		got := cellUnit(text)
		if got == "" {
			return ""
		}
		if unit == "" {
			unit = got
			continue
		}
		if unit != got {
			return ""
		}
	}
	if filled == 0 {
		return ""
	}
	return unit
}

func cellUnit(text string) string {
	text = strings.TrimSpace(text)
	for _, unit := range []string{"元", "秒", "格", "%"} {
		if strings.HasSuffix(text, unit) {
			stem := strings.TrimSpace(strings.TrimSuffix(text, unit))
			if numericCell.MatchString(stem) || numericCellWithUnit.MatchString(text) {
				return unit
			}
		}
	}
	return ""
}

func tableHeaderWraps(name string, fit textFit, compact bool) bool {
	if layoutTunesTable() && (compact || len([]rune(name)) > 6) {
		return true
	}
	return !fit.whole
}
