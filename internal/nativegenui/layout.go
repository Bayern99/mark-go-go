package nativegenui

import (
	"regexp"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func sourceNeedsGroup(value any) bool {
	return sourceNeedsGroupWalk(value, map[*openuilang.Element]bool{}, 0)
}

func sourceNeedsGroupWalk(value any, seen map[*openuilang.Element]bool, depth int) bool {
	if depth > maxStatementDepth {
		return false
	}
	items := flatten(value, nil)
	if len(items) == 0 {
		if e, ok := value.(*openuilang.Element); ok {
			items = []any{e}
		} else {
			return false
		}
	}
	cards, figures, controls, comparisons := 0, 0, 0, 0
	for _, item := range items {
		if e, ok := item.(*openuilang.Element); ok && e != nil {
			if seen[e] {
				continue
			}
			seen[e] = true
		}
		switch kind(item) {
		case "Card":
			cards++
		case "Grid", "Carousel", "Form":
			comparisons++
		case "Table", "Chart", "Image", "Svg":
			figures++
		case "Input", "TextArea", "Select", "SegmentedControl", "Slider",
			"Checkbox", "RadioGroup", "DatePicker", "Timer", "Flashcard",
			"Button", "IconButton", "Pressable":
			controls++
		case "Row":
			if rowNeedsGroup(item) {
				comparisons++
			} else if sourceNeedsGroupWalk(childProp(item, "children"), seen, depth+1) {
				return true
			}
		case "Col", "Box", "Source", "Quote":
			if sourceNeedsGroupWalk(childProp(item, "children"), seen, depth+1) {
				return true
			}
		case "List":
			if sourceNeedsGroupWalk(childProp(item, "items"), seen, depth+1) {
				return true
			}
		case "ListItem":
			if sourceNeedsGroupWalk(childProp(item, "children"), seen, depth+1) {
				return true
			}
		}
	}
	pieces := cards + figures + controls + comparisons
	return comparisons > 0 || cards >= 2 || controls >= 2 || figures >= 2 || pieces >= 2
}

func rowNeedsGroup(value any) bool {
	children := flatten(childProp(value, "children"), nil)
	cards, controls := 0, 0
	for _, child := range children {
		switch kind(child) {
		case "Card", "Table", "Chart", "Image", "Svg", "Grid":
			cards++
		case "Form", "Input", "TextArea", "Select", "SegmentedControl", "Slider",
			"Checkbox", "RadioGroup", "DatePicker", "Timer", "Flashcard",
			"Button", "IconButton", "Pressable":
			controls++
		}
	}
	return cards >= 2 || controls >= 2
}

func childProp(value any, name string) any {
	e, ok := value.(*openuilang.Element)
	if !ok || e == nil {
		return nil
	}
	return props{e.Props}.value(name)
}

func sourceFramed(hasFooter, inCard, directCard bool, items []any) bool {
	return hasFooter && !inCard && !directCard && sourceNeedsGroup(items)
}

func sourceUnframed(value any) bool {
	e, ok := value.(*openuilang.Element)
	if !ok || e == nil || e.Type != "Source" {
		return false
	}
	p := props{e.Props}
	if len(flatten(p.value("sources"), nil)) == 0 {
		return false
	}
	kids := flatten(p.value("children"), nil)
	direct := len(kids) == 1 && kind(kids[0]) == "Card"
	return !direct && !sourceNeedsGroup(kids)
}

func sourceHangsFramed(value any) bool {
	return sourceHangsFramedWalk(value, map[*openuilang.Element]bool{}, 0)
}

func sourceHangsFramedWalk(value any, seen map[*openuilang.Element]bool, depth int) bool {
	if depth > maxStatementDepth {
		return false
	}
	items := flatten(value, nil)
	if len(items) == 0 {
		if e, ok := value.(*openuilang.Element); ok && e != nil {
			items = []any{e}
		} else {
			return false
		}
	}
	for _, item := range items {
		e, ok := item.(*openuilang.Element)
		if !ok || e == nil {
			continue
		}
		if seen[e] {
			continue
		}
		seen[e] = true
		p := props{e.Props}
		if e.Type == "Source" {
			if len(flatten(p.value("sources"), nil)) > 0 && !sourceUnframed(e) {
				return true
			}
			if sourceHangsFramedWalk(p.value("children"), seen, depth+1) {
				return true
			}
			continue
		}
		switch e.Type {
		case "Card", "Grid", "Row", "Col", "Box", "Quote", "ListItem":
			if sourceHangsFramedWalk(p.value("children"), seen, depth+1) {
				return true
			}
		case "List":
			if sourceHangsFramedWalk(p.value("items"), seen, depth+1) {
				return true
			}
		}
	}
	return false
}

var (
	numericMeasure = regexp.MustCompile(`^[-+−]?[$€£¥₹]?\s?\d[\d,]*(\.\d+)?(\s*(?:%|‰|bp|bps|[A-Za-z°℃℉/]{1,6}|[\p{Han}]{1,4}))?$`)
	missingMeasure = regexp.MustCompile(`(?i)^(n/a|—|–|-|待核|待定|未列|未列金额)?$`)
)

func tableCellLabel(value any) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", true
	case string:
		return v, true
	case float64:
		return grouped(v), true
	case []any:
		if len(v) == 1 {
			return tableCellLabel(v[0])
		}
	case *openuilang.Element:
		if v == nil {
			return "", true
		}
		p := props{v.Props}
		switch v.Type {
		case "Text", "Caption", "Label":
			if _, ok := p.value("text").([]any); ok {
				return "", false
			}
			return p.text("text"), true
		case "Badge":
			if _, ok := p.value("text").([]any); ok {
				return "", false
			}
			return p.text("text"), true
		case "Popover":
			return tableCellLabel(p.value("trigger"))
		case "Source":
			return tableCellLabel(p.value("children"))
		}
	}
	return "", false
}

func unwrapTableCellSource(value any) any {
	for {
		e, ok := value.(*openuilang.Element)
		if !ok || e == nil || e.Type != "Source" {
			return value
		}
		kids := flatten(props{e.Props}.value("children"), nil)
		if len(kids) != 1 {
			return value
		}
		value = kids[0]
	}
}

func tableTextElement(value any) (string, bool) {
	e, ok := value.(*openuilang.Element)
	if !ok || e == nil || e.Type != "Text" {
		return "", false
	}
	text, ok := props{e.Props}.value("text").(string)
	return text, ok
}

func numericColumnCell(text string) (filled bool, numeric bool) {
	text = strings.TrimSpace(text)
	if text == "" || missingMeasure.MatchString(text) || emptyCell.MatchString(text) {
		return false, true
	}
	return true, numericCell.MatchString(text) || numericMeasure.MatchString(text)
}
