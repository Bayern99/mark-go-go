package nativegenui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	mygostyle "github.com/egoist/mygo/style"
)

const (
	rowFlexColBasis      = 170
	rowFlexDenseColBasis = 140
)

func isZeroLength(value any) bool {
	switch v := value.(type) {
	case float64:
		return v == 0
	case string:
		v = strings.TrimSpace(v)
		if share, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 32); err == nil && strings.HasSuffix(v, "%") {
			return share == 0
		}
		if size, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 32); err == nil {
			return size == 0
		}
	}
	return false
}

func ignorePositionalZeroBoxSize(p props, items []any) bool {
	if len(items) == 0 {
		return false
	}
	grow, hasFlex := p.number("flex")
	if !hasFlex || grow <= 0 {
		return false
	}
	return isZeroLength(p.value("width")) && isZeroLength(p.value("height"))
}

func rowInteractiveCount(items []any) int {
	budget := maxLayoutInspectNodes
	hasInteractiveOrAction := func(name string) bool {
		return isInteractiveFieldKind(name) || isInlineActionKind(name) || name == "Popover"
	}
	var countHorizontal func(any, int) int
	countHorizontal = func(cur any, depth int) int {
		if depth > maxStatementDepth || budget <= 0 {
			return 0
		}
		total := 0
		for _, item := range flatten(cur, nil) {
			if budget <= 0 || total >= 3 {
				return total
			}
			e, ok := item.(*openuilang.Element)
			if !ok || e == nil {
				continue
			}
			budget--
			if hasInteractiveOrAction(e.Type) {
				total++
				continue
			}
			switch e.Type {
			case "Row", "Source":
				total += countHorizontal((props{e.Props}).value("children"), depth+1)
			case "Box":
				p := props{e.Props}
				if p.text("direction") == "row" {
					total += countHorizontal(p.value("children"), depth+1)
				} else if containsElementKind(p.value("children"), hasInteractiveOrAction) {
					total++
				}
			case "Col":
				if containsElementKind((props{e.Props}).value("children"), hasInteractiveOrAction) {
					total++
				}
			}
		}
		return total
	}
	return countHorizontal(items, 0)
}

func shouldAutoWrapRow(p props, items []any) bool {
	if _, set := p.value("wrap").(bool); set || hasExplicitWidth(p, items) {
		return false
	}
	if len(items) == 0 {
		return false
	}
	if slices.ContainsFunc(items, isTitleBlock) {
		return true
	}
	if rigid(items) || wide(items) || holds(items, "Col", wide) || holds(items, "Source", wide) || containsWide(items) {
		return true
	}
	if containsInteractiveField(items) {
		return true
	}
	return rowInteractiveCount(items) >= 2
}

func boxFlexAttrs(p props, at place, items []any) []mygostyle.Attr {
	omitZeroSize := ignorePositionalZeroBoxSize(p, items)
	grow, hasFlex := p.number("flex")
	if !hasFlex || grow <= 0 {
		if at.row {
			if _, hasWidth := parseLength(p.value("width")); !hasWidth {
				if containsStretchField(items) {
					if at.tableCell {
						return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowFieldBasis), mygostyle.MaxWidth(mygostyle.Percent(100))}
					}
					return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowFieldBasis), mygostyle.MinWidth(rowFieldMinWidth), mygostyle.MaxWidth(mygostyle.Percent(100))}
				}
				if containsWide(items) {
					return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.MaxWidth(mygostyle.Percent(100))}
				}
			}
		}
		return nil
	}
	if !at.row {
		if !omitZeroSize {
			if h, hasHeight := parseLength(p.value("height")); hasHeight {
				return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(h), mygostyle.NoShrink(true)}
			}
		}
		return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(mygostyle.Fit), mygostyle.NoShrink(true)}
	}
	if !omitZeroSize {
		if w, hasWidth := parseLength(p.value("width")); hasWidth {
			return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(w)}
		}
	}
	if containsInteractiveField(items) {
		if at.tableCell {
			return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(rowFieldBasis), mygostyle.MaxWidth(mygostyle.Percent(100))}
		}
		return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(rowFieldBasis), mygostyle.MinWidth(rowFieldMinWidth), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	if containsWide(items) {
		if at.tableCell {
			return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(rowShare), mygostyle.MaxWidth(mygostyle.Percent(100))}
		}
		return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(rowShare), mygostyle.MinWidth(rowFieldMinWidth), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	if containsControl(items) {
		return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(mygostyle.Fit), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	return []mygostyle.Attr{mygostyle.Grow(grow), mygostyle.Basis(0)}
}

func colRowShareAttrs(at place, children any) []mygostyle.Attr {
	if !at.row {
		return nil
	}
	if wide(children) || containsWide(children) {
		return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	if containsStretchField(children) {
		if at.tableCell {
			return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowFieldBasis), mygostyle.MaxWidth(mygostyle.Percent(100))}
		}
		return []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Basis(rowFieldBasis), mygostyle.MinWidth(rowFieldMinWidth), mygostyle.MaxWidth(mygostyle.Percent(100))}
	}
	return nil
}

func containerSurfaceAttrs(tok *portrait.Tokens, p props) []mygostyle.Attr {
	var attrs []mygostyle.Attr
	if _, ok := p.number("padding"); ok {
		attrs = append(attrs, mygostyle.Padding(p.space("padding", 0)))
	}
	if color, ok := fillIn(tok, p.text("background")); ok {
		attrs = append(attrs, mygostyle.Background(color))
	}
	if radius, ok := containerRadius(p); ok {
		attrs = append(attrs, mygostyle.Radius(radius), mygostyle.Overflow(mygostyle.Clip))
	}
	if p.on("border") {
		attrs = append(attrs, mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Text.Alpha(0.08)))
	}
	return attrs
}

func containerSizeAttrs(p props, at place, items []any) []mygostyle.Attr {
	if ignorePositionalZeroBoxSize(p, items) {
		return nil
	}
	var attrs []mygostyle.Attr
	if w, ok := widthAttr(p.value("width")); ok {
		attrs = append(attrs, w)
		if !at.tableCell {
			attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)))
		}
	}
	if h, ok := heightAttr(p.value("height")); ok {
		attrs = append(attrs, h)
	}
	return attrs
}

func hasExplicitWidth(p props, items []any) bool {
	if ignorePositionalZeroBoxSize(p, items) {
		return false
	}
	_, ok := parseLength(p.value("width"))
	return ok
}

func hasPositiveFlex(p props) bool {
	grow, ok := p.number("flex")
	return ok && grow > 0
}

func isFlexShareCol(p props, items []any) bool {
	return hasPositiveFlex(p) && !hasExplicitWidth(p, items) &&
		!containsInteractiveField(items) && !containsWide(items) && !containsControl(items)
}

func rowFlexShareBasis(p props, at place, items []any) float32 {
	if _, set := p.value("wrap").(bool); set || hasExplicitWidth(p, items) || at.tableCell {
		return 0
	}
	count := 0
	for _, item := range items {
		e, ok := item.(*openuilang.Element)
		if !ok || e == nil || e.Type != "Col" {
			continue
		}
		cp := props{e.Props}
		if isFlexShareCol(cp, flatten(cp.value("children"), nil)) {
			count++
		}
	}
	if count == 0 {
		return 0
	}
	if count >= 4 {
		return rowFlexDenseColBasis
	}
	return rowFlexColBasis
}

func colStyleAttr(tok *portrait.Tokens, e *openuilang.Element, p props, at place) mygostyle.Attr {
	items := flatten(p.value("children"), nil)
	var attrs []mygostyle.Attr
	if at.row && isTitleBlock(e) {
		attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)), arrangeAttr(p))
	} else {
		attrs = append(attrs, flexAttr(p))
	}
	attrs = append(attrs, containerSurfaceAttrs(tok, p)...)
	attrs = append(attrs, containerSizeAttrs(p, at, items)...)
	if !at.tableCell {
		attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)))
	}
	if hasPositiveFlex(p) {
		attrs = append(attrs, boxFlexAttrs(p, at, items)...)
		if at.row && !at.tableCell && at.colShareBasis > 0 && isFlexShareCol(p, items) {
			attrs = append(attrs, mygostyle.Basis(at.colShareBasis))
		}
	} else if !hasExplicitWidth(p, items) {
		attrs = append(attrs, colRowShareAttrs(at, p.value("children"))...)
	}
	return mygostyle.Of(attrs...)
}

func boxStyleAttr(tok *portrait.Tokens, p props, at place) mygostyle.Attr {
	items := flatten(p.value("children"), nil)
	isRow := p.text("direction") == "row"
	attrs := []mygostyle.Attr{flexAttr(p), mygostyle.Padding(p.space("padding", 0))}
	if !isRow {
		attrs = append(attrs, mygostyle.Align(mygostyle.Stretch))
		if a, ok := crossAlign[p.text("align")]; ok {
			attrs = append(attrs, mygostyle.Align(a))
		}
	}
	if color, ok := fillIn(tok, p.text("background")); ok {
		attrs = append(attrs, mygostyle.Background(color))
	}
	if name, ok := p.value("radius").(string); ok {
		attrs = append(attrs, mygostyle.Radius(radii[name]), mygostyle.Overflow(mygostyle.Clip))
	} else if radius, ok := p.number("radius"); ok {
		attrs = append(attrs, mygostyle.Radius(radius), mygostyle.Overflow(mygostyle.Clip))
	}
	if p.on("border") {
		attrs = append(attrs, mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Text.Alpha(0.08)))
	}
	if !at.tableCell {
		attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)))
	}
	if !ignorePositionalZeroBoxSize(p, items) {
		if w, ok := widthAttr(p.value("width")); ok {
			attrs = append(attrs, w)
		}
		if h, ok := parseLength(p.value("height")); ok {
			if len(items) == 0 {
				attrs = append(attrs, mygostyle.Height(h))
			} else {
				attrs = append(attrs, mygostyle.MinHeight(h))
			}
		}
	}
	if singleImageInRow := at.row && len(items) == 1 && kind(items[0]) == "Image"; singleImageInRow {
		attrs = append(attrs, mygostyle.Width(mygostyle.Percent(33)), mygostyle.MinWidth(120), mygostyle.MaxWidth(200), mygostyle.NoShrink(true))
	} else {
		attrs = append(attrs, boxFlexAttrs(p, at, items)...)
	}
	if isRow {
		attrs = append(attrs, mygostyle.Gap(p.space("gap", 0)))
		if shouldAutoWrapRow(p, items) || rowFlexShareBasis(p, at, items) > 0 {
			attrs = append(attrs, mygostyle.Wrap(true))
		}
	}
	return mygostyle.Of(attrs...)
}

func rowStyleAttr(tok *portrait.Tokens, p props, at place) mygostyle.Attr {
	gap := p.space("gap", innerGap)
	items := flatten(p.value("children"), nil)
	attrs := []mygostyle.Attr{flexAttr(p), mygostyle.Gap(gap)}
	if p.text("align") == "" {
		attrs = append(attrs, mygostyle.Align(mygostyle.Center))
	}
	if shouldAutoWrapRow(p, items) || rowFlexShareBasis(p, at, items) > 0 {
		attrs = append(attrs, mygostyle.Wrap(true))
	}
	attrs = append(attrs, containerSurfaceAttrs(tok, p)...)
	attrs = append(attrs, containerSizeAttrs(p, at, items)...)
	if !at.tableCell {
		attrs = append(attrs, mygostyle.MaxWidth(mygostyle.Percent(100)))
	}
	if hasPositiveFlex(p) {
		attrs = append(attrs, boxFlexAttrs(p, at, items)...)
	}
	return mygostyle.Of(attrs...)
}
