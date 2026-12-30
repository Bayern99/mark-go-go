package nativegenui

import (
	"cmp"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	md "github.com/Bayern99/mark-go-go/internal/markdown"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/usererror"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

var iconSizes = map[string]float32{"sm": 16, "md": 20, "lg": 24, "xl": 32}

func (r *Reading) glyph(name string, size float32, color mygostyle.Color) {
	name = strings.ToLower(strings.TrimSpace(name))
	if glyph, ok := genuikit.IconGlyph(name); ok {
		ui.Text(glyph).Key("icon:"+name).Style(mygostyle.Font(portrait.FontIcons), mygostyle.FontSize(size), mygostyle.FixedLineHeight(size), mygostyle.TextColor(color), mygostyle.NoShrink(true)).AccessHidden(true)
	}
}

func (r *Reading) mediaSlot(k slotKey, slot *slotState, depth int, at place) {
	c := ui.Current()
	path := k.path
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	switch initEl.Type {
	case "Icon":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			tok := portrait.TokensOf(c)
			size, ok := iconSizes[p.text("size")]
			if !ok {
				size = 20
			}
			color := mygostyle.Palette.Text
			if named, ok := inkIn(tok, p.text("color")); ok {
				color = named
			}
			r.glyph(p.text("name"), size, color)
		})
	case "Image":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			r.image(p, at)
		})
	case "Svg":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			r.svg(p, path, at)
		})
	case "Table":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			r.table(p, path, depth, at)
		})
	case "Chart":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			r.chart(p, path, at)
		})
	case "Carousel":
		strip := ui.ScrollView().Key(path).Style(mygostyle.Dynamic(func() mygostyle.Attr {
			_, p := elemProps(slot.val.Get())
			attrs := []mygostyle.Attr{
				mygostyle.Direction(mygostyle.Horizontal),
				mygostyle.Overflow(mygostyle.ScrollX),
				mygostyle.MinWidth(0),
				mygostyle.Gap(p.space("gap", groupGap)),
				mygostyle.Align(mygostyle.Stretch),
			}
			if at.row {
				attrs = append(attrs, mygostyle.Grow(1), mygostyle.Basis(rowShare))
			}
			return mygostyle.Of(attrs...)
		}))
		strip.Children(func() {
			inner := at.inner()
			inner.compact, inner.nested = true, true
			ui.For(slot.childKeys, func(ck slotKey) slotKey { return ck }, func(ck slotKey) {
				ui.Column().Key(ck.path+"#slide").Style(
					mygostyle.NoShrink(true),
					mygostyle.Width(func() mygostyle.Length {
						_, p := elemProps(slot.val.Get())
						width, ok := p.number("itemWidth")
						if !ok || width < 80 {
							width = 240
						}
						return mygostyle.Px(width)
					}),
				).Children(func() {
					r.pieceSlot(ck, depth, inner, treatment{})
				})
			})
		})
	case "Popover":
		state := r.state(path)
		if state.openSig == nil {
			state.openSig = ui.NewSignal(state.open)
		}
		openSig := state.openSig
		ui.Watch(openSig.Get, func(open, _ bool) {
			state.open = open
		})
		triggerDisabled := func() bool {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return false
			}
			return popoverTriggerDisabled(p.value("trigger"))
		}
		anchor := ui.Row().Key(path).Style(mygostyle.MinWidth(0), mygostyle.AlignSelf(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer)).
			Focusable().Role(ui.RoleButton).Expanded(openSig.Get).Disabled(triggerDisabled).DimDisabled(false)
		if at.end {
			anchor.Style(mygostyle.AlignSelf(mygostyle.End))
		}
		togglePopover := func() {
			if triggerDisabled() {
				return
			}
			next := !openSig.Peek()
			state.open = next
			openSig.Set(next)
		}
		triggerSlot := r.slots[path+"/trigger"]
		triggerAt := at.inner()
		triggerAt.compact, triggerAt.row = true, true
		triggerAt.pressable = at.pressable + 1
		triggerAt.popoverToggle = togglePopover
		anchor.Children(func() {
			if triggerSlot != nil {
				r.spanSlots(triggerSlot, depth, triggerAt, func() float32 { return 0 }, func() bool { return false }, treatment{})
			} else {
				r.stack(initP.value("trigger"), path+"/trigger", depth, triggerAt, 0, false)
			}
		})
		anchor.OnClick(togglePopover)
		contentSlot := r.slots[path+"/content"]
		portrait.Popover(anchor, openSig, func() {
			ui.Column().Style(mygostyle.Padding(14), mygostyle.MaxWidth(320), mygostyle.MinWidth(0)).Children(func() {
				contentAt := at.inner()
				contentAt.compact, contentAt.nested = true, true
				contentAt.tableCell = false
				contentAt.popoverToggle = nil
				if contentSlot != nil {
					r.spanSlots(contentSlot, depth, contentAt, func() float32 { return groupGap }, func() bool { return true }, treatment{})
				} else {
					r.stack(initP.value("content"), path+"/content", depth, contentAt, groupGap, true)
				}
			})
		})
	}
}

func (r *Reading) mediaStatic(e *openuilang.Element, p props, path string, depth int, at place) bool {
	c := ui.Current()
	switch e.Type {
	case "Icon":
		tok := portrait.TokensOf(c)
		size, ok := iconSizes[p.text("size")]
		if !ok {
			size = 20
		}
		color := mygostyle.Palette.Text
		if named, ok := inkIn(tok, p.text("color")); ok {
			color = named
		}
		r.glyph(p.text("name"), size, color)
	case "Image":
		r.image(p, at)
	case "Svg":
		r.svg(p, path, at)
	case "Table":
		r.table(p, path, depth, at)
	case "Chart":
		r.chart(p, path, at)
	case "Carousel":
		width, ok := p.number("itemWidth")
		if !ok || width < 80 {
			width = 240
		}
		strip := ui.ScrollView().Key(path).Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Overflow(mygostyle.ScrollX), mygostyle.MinWidth(0), mygostyle.Gap(p.space("gap", groupGap)), mygostyle.Align(mygostyle.Stretch))
		if at.row {
			strip.Style(mygostyle.Grow(1), mygostyle.Basis(rowShare))
		}
		strip.Children(func() {
			inner := at.inner()
			inner.compact, inner.nested = true, true
			for i, item := range flatten(p.value("children"), nil) {
				itemPath := path + "/" + strconv.Itoa(i)
				ui.Column().Key(itemPath+"#slide").Style(mygostyle.Width(width), mygostyle.NoShrink(true)).Children(func() {
					r.piece(item, itemPath, depth, inner, treatment{})
				})
			}
		})
	case "Popover":
		state := r.state(path)
		if state.openSig == nil {
			state.openSig = ui.NewSignal(state.open)
		}
		openSig := state.openSig
		ui.Watch(openSig.Get, func(open, _ bool) { state.open = open })
		disabled := popoverTriggerDisabled(p.value("trigger"))
		anchor := ui.Row().Key(path).Style(mygostyle.MinWidth(0), mygostyle.AlignSelf(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer)).Focusable().Role(ui.RoleButton).Expanded(openSig.Get).Disabled(disabled).DimDisabled(false)
		if at.end {
			anchor.Style(mygostyle.AlignSelf(mygostyle.End))
		}
		togglePopover := func() {
			if disabled {
				return
			}
			next := !openSig.Peek()
			state.open = next
			openSig.Set(next)
		}
		triggerAt := at.inner()
		triggerAt.compact, triggerAt.row = true, true
		triggerAt.pressable = at.pressable + 1
		triggerAt.popoverToggle = togglePopover
		anchor.Children(func() {
			r.stack(p.value("trigger"), path+"/trigger", depth, triggerAt, 0, false)
		})
		anchor.OnClick(togglePopover)
		portrait.Popover(anchor, openSig, func() {
			ui.Column().Style(mygostyle.Padding(14), mygostyle.MaxWidth(320), mygostyle.MinWidth(0)).Children(func() {
				contentAt := at.inner()
				contentAt.compact, contentAt.nested = true, true
				contentAt.tableCell = false
				contentAt.popoverToggle = nil
				r.stack(p.value("content"), path+"/content", depth, contentAt, groupGap, true)
			})
		})
	default:
		return false
	}
	return true
}

func popoverTriggerDisabled(trigger any) bool {
	cur := trigger
	for depth := 0; depth <= maxStatementDepth; depth++ {
		items := flatten(cur, nil)
		if len(items) != 1 {
			return false
		}
		e, ok := items[0].(*openuilang.Element)
		if !ok || e == nil {
			return false
		}
		if e.Type == "Source" {
			cur = (props{e.Props}).value("children")
			continue
		}
		return (e.Type == "Button" || e.Type == "IconButton") && (props{e.Props}).on("disabled")
	}
	return false
}

func DocumentImages(source, directory string) func(src string) (ui.ImageSource, error) {
	known := map[string]bool{}
	document := parser.Parse(source)
	for block := range document.Len() {
		for _, inline := range document.Inlines(block) {
			if inline.Kind == parser.Image {
				known[inline.Dest] = true
			}
		}
	}
	load := markdown.FileImages(directory)
	return func(src string) (ui.ImageSource, error) {
		if !known[src] {
			return nil, usererror.New("The original document does not contain this image.")
		}
		if parsed, err := url.Parse(src); err != nil || parsed.Scheme != "" || directory == "" {
			return nil, usererror.New("Only image files beside the original document are shown.")
		}
		return load(src)
	}
}

type loadedImage struct {
	sig *ui.Signal[ui.ImageSource]
}

func (r *Reading) image(p props, at place) {
	c := ui.Current()
	src, alt := p.text("src"), p.text("alt")
	baseRatio, ok := p.number("aspectRatio")
	if !ok || baseRatio < 0.2 || baseRatio > 8 {
		baseRatio = 0
	}
	radius := float32(12)
	if name, ok := p.value("radius").(string); ok {
		radius = radii[name]
	} else if n, ok := p.number("radius"); ok {
		radius = n
	}
	fit := ui.Cover
	if p.text("fit") == "contain" {
		fit = ui.Contain
	}
	var entry *loadedImage
	if r.LoadImage != nil && src != "" {
		fresh := &loadedImage{sig: ui.NewSignalFunc[ui.ImageSource](nil, nil)}
		value, loaded := r.images.LoadOrStore(src, fresh)
		entry = value.(*loadedImage)
		if !loaded {
			load := r.LoadImage
			go func() {
				img, err := load(src)
				if err != nil {
					img = nil
				}
				c.Post(func() {
					entry.sig.Set(img)
				})
			}()
		}
	}
	ui.Dynamic(func() {
		var source ui.ImageSource
		if entry != nil {
			source = entry.sig.Get()
		}
		ratio := baseRatio
		sized := func(picture ui.Element) {
			if at.row {
				ratio = 4.0 / 3
				picture.Style(mygostyle.Width(mygostyle.Percent(33)), mygostyle.MinWidth(120), mygostyle.MaxWidth(200), mygostyle.NoShrink(true))
			}
			if ratio > 0 {
				picture.Style(mygostyle.AspectRatio(ratio))
			}
		}
		if source == nil {
			empty := ui.Column().Style(
				mygostyle.MinWidth(0), mygostyle.Radius(radius),
				mygostyle.Background(mygostyle.Palette.Text.Alpha(0.04)),
				mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Padding(16),
			).Role(ui.RoleImage).Label(alt)
			if sized(empty); ratio == 0 {
				empty.Style(mygostyle.MinHeight(96))
			}
			empty.Children(func() {
				r.glyph("image", 24, mygostyle.Palette.Text.Alpha(0.25))
				if alt != "" {
					ui.Text(alt).Style(mygostyle.FontSize(r.fonts.Caption), mygostyle.TextColor(mygostyle.Palette.TextMuted), mygostyle.TextAlign(mygostyle.Center)).AccessHidden(true)
				}
			})
			return
		}
		if ratio == 0 {
			if w, h := ui.ImageSize(source); w > 0 && h > 0 {
				ratio = w / h
			}
		}
		sized(ui.Image(func() ui.ImageSource { return source }).Fit(fit).Style(mygostyle.Radius(radius), mygostyle.MinWidth(0)).Label(alt))
	})
}

func grouped(value float64) string {
	text := strconv.FormatFloat(math.Round(value*100)/100, 'f', -1, 64)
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

const (
	cellInset     = 14
	noWrapEms     = 8
	widestInCell  = 240
	fitCacheLimit = 1 << 15
)

type cellContent int

const (
	blankCell cellContent = iota
	writtenCell
	rigidCell
	flowingCell
)

type measuredText struct {
	content  string
	size     float32
	weight   int
	italic   bool
	features string
}

type textFit struct {
	least, natural float32
	lines          int
	whole          bool
}

func (s textStyle) shapeAttr() mygostyle.Attr {
	attrs := []mygostyle.Attr{
		mygostyle.Font(portrait.FontSans),
		mygostyle.FontSize(s.size),
	}
	if s.weight > 0 {
		attrs = append(attrs, mygostyle.FontWeight(mygostyle.Weight(s.weight)))
	}
	if s.italic {
		attrs = append(attrs, mygostyle.Italic(true))
	}
	if s.features != "" {
		attrs = append(attrs, mygostyle.FontFeatures(s.features))
	}
	return mygostyle.Of(attrs...)
}

func (r *Reading) fitted(content string, st textStyle) textFit {
	key := measuredText{content: content, size: st.size, weight: st.weight, italic: st.italic, features: st.features}
	if known, ok := r.fits[key]; ok {
		return known
	}
	shown := inlineMark.ReplaceAllStringFunc(content, func(mark string) string {
		for _, part := range inlineMark.FindStringSubmatch(mark)[1:7] {
			if part != "" {
				return part
			}
		}
		return mark
	})
	shapeStyle := st.shapeAttr()
	natural := ui.ShapeText(shown, shapeStyle, 0).Width
	result := textFit{least: natural, whole: true}
	if floor := noWrapEms * st.size; natural > floor {
		word := ui.ShapeRichTextWith([]ui.Span{{Text: shown}}, shapeStyle, ui.TextShape{Width: 1, NoBreakWords: true}).Width
		result = textFit{least: max(word, floor)}
	}
	result.least = float32(math.Ceil(float64(result.least))) + 1
	result.natural, result.lines = natural, 1+strings.Count(strings.TrimSpace(shown), "\n")
	if r.fits == nil || len(r.fits) >= fitCacheLimit {
		r.fits = map[measuredText]textFit{}
	}
	r.fits[key] = result
	return result
}

func tableRigidCell(value any) bool {
	return tableRigidCellWalk(value, 0)
}

func tableRigidCellWalk(value any, depth int) bool {
	if depth > maxStatementDepth {
		return false
	}
	items := flatten(value, nil)
	if len(items) == 0 {
		return false
	}
	for _, item := range items {
		unwrapped := unwrapTableCellSource(item)
		e, ok := unwrapped.(*openuilang.Element)
		if !ok || e == nil {
			return false
		}
		switch e.Type {
		case "Badge", "Link", "Label", "Button", "IconButton":
		case "Row":
			if !tableRigidCellWalk((props{e.Props}).value("children"), depth+1) {
				return false
			}
		case "Box":
			p := props{e.Props}
			if p.text("direction") != "row" || !tableRigidCellWalk(p.value("children"), depth+1) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (r *Reading) rigidCellWidth(value any, head, body textStyle) float32 {
	return r.rigidCellWidthWalk(value, head, body, 0)
}

func (r *Reading) rigidCellWidthWalk(value any, head, body textStyle, depth int) float32 {
	if depth > maxStatementDepth {
		return 0
	}
	items := flatten(value, nil)
	if len(items) == 0 {
		return 0
	}
	var widest float32
	for _, item := range items {
		unwrapped := unwrapTableCellSource(item)
		e, ok := unwrapped.(*openuilang.Element)
		if !ok || e == nil {
			continue
		}
		p := props{e.Props}
		var w float32
		switch e.Type {
		case "Badge":
			textW := r.fitted(p.text("text"), head).natural
			w = float32(math.Floor(float64(textW))) + 18
			if p.text("icon") != "" {
				w += r.fonts.Field + 5
			}
		case "Button":
			btnStyle := textStyle{size: r.fonts.Style(portrait.Type.UI).Size, weight: 500}
			pad := float32(22)
			switch p.text("size") {
			case "sm":
				btnStyle.size = r.fonts.Style(portrait.Type.Meta).Size
				pad = 16
			case "lg":
				pad = 24
			}
			textW := r.fitted(p.text("label"), btnStyle).natural
			w = float32(math.Floor(float64(textW))) + pad
			if p.text("icon") != "" {
				w += portrait.IconSizes.M*r.fonts.Scale + 6
			}
		case "IconButton":
			w = portrait.Sizes.Regular * r.fonts.Scale
		case "Label":
			w = r.fitted(p.text("text"), head).natural
		case "Link":
			w = r.fitted(p.text("text"), body).natural
		case "Row", "Box":
			gap := p.space("gap", innerGap)
			if e.Type == "Box" {
				gap = p.space("gap", 0)
			}
			kids := flatten(p.value("children"), nil)
			var sum, maxChild float32
			for idx, child := range kids {
				cw := r.rigidCellWidthWalk(child, head, body, depth+1)
				if idx > 0 {
					sum += gap
				}
				sum += cw
				maxChild = max(maxChild, cw)
			}
			pad := 2 * p.space("padding", 0)
			if sum+pad <= widestInCell {
				w = sum + pad
			} else {
				w = min(maxChild+pad, widestInCell)
			}
		}
		widest = max(widest, min(w, widestInCell))
	}
	return widest
}

func (r *Reading) table(p props, path string, depth int, at place) {
	c := ui.Current()
	var columns []string
	for _, column := range flatten(p.value("columns"), nil) {
		columns = append(columns, (props{}).show(column))
	}
	var rows [][]any
	list, _ := p.value("rows").([]any)
	for _, row := range list {
		if cells, ok := row.([]any); ok {
			rows = append(rows, cells)
		}
	}
	if len(columns) == 0 {
		return
	}
	cell := func(row []any, column int) any {
		if column < len(row) {
			return row[column]
		}
		return nil
	}
	contentOf := func(value any) (cellContent, string) {
		switch value := unwrapTableCellSource(value).(type) {
		case nil:
			return blankCell, ""
		case float64:
			return writtenCell, grouped(value)
		case string:
			return writtenCell, value
		case *openuilang.Element, []any:
			if tableRigidCell(value) {
				return rigidCell, ""
			}
			return flowingCell, ""
		}
		text := (props{}).show(value)
		if text == "" {
			return blankCell, ""
		}
		return writtenCell, text
	}
	cellAt := func(row, column int) string {
		return path + "/" + strconv.Itoa(row) + "/" + strconv.Itoa(column)
	}
	numeric := make([]bool, len(columns))
	sortable := make([]bool, len(columns))
	weights := make([]float32, len(columns))
	for i, name := range columns {
		filled, widest := 0, len([]rune(name))
		numeric[i], sortable[i] = true, true
		for _, row := range rows {
			value := cell(row, i)
			if text, ok := tableCellLabel(value); ok {
				widest = max(widest, len([]rune(text)))
				got, isNumeric := md.NumericCell(text)
				if got {
					filled++
				}
				numeric[i] = numeric[i] && isNumeric
				unwrapped := unwrapTableCellSource(value)
				switch unwrapped.(type) {
				case string, float64, nil:
				default:
					if _, ok := tableTextElement(unwrapped); !ok {
						sortable[i] = false
					}
				}
				continue
			}
			switch value.(type) {
			case *openuilang.Element, []any:
				widest = max(widest, 14)
				sortable[i] = false
				numeric[i] = false
			default:
				filled++
				numeric[i], sortable[i] = false, false
			}
		}
		numeric[i] = numeric[i] && filled > 0
		weights[i] = float32(min(max(widest, 6), 28))
	}
	head := textStyle{size: r.fonts.Label, weight: 500, color: mygostyle.Palette.TextMuted}
	body := func(column int) textStyle {
		st := textStyle{size: r.fonts.Field, line: 1.5, color: mygostyle.Palette.Text}
		if numeric[column] {
			st.features = "tnum"
		}
		return st
	}

	inset := float32(cellInset)
	if len(columns) >= 5 {
		inset = 12
	}
	hasRigidCol := make([]bool, len(columns))
	baseWidths := make([]float32, len(columns))
	for i, name := range columns {
		least := r.fitted(name, head).least
		for _, row := range rows {
			value := cell(row, i)
			switch content, text := contentOf(value); content {
			case writtenCell:
				least = max(least, r.fitted(text, body(i)).least)
			case rigidCell:
				hasRigidCol[i] = true
				least = max(least, r.rigidCellWidth(value, head, body(i)))
			case flowingCell:
				if text, ok := tableCellLabel(value); ok && strings.TrimSpace(text) != "" {
					least = max(least, r.fitted(text, body(i)).least)
				} else {
					least = max(least, noWrapEms*body(i).size)
				}
			}
		}
		baseWidths[i] = least
	}
	colRigid := make([]*ui.Signal[float32], len(columns))
	for i := range columns {
		if hasRigidCol[i] {
			colRigid[i] = ui.NewSignal(baseWidths[i])
		}
	}

	computeWidths := func() ([]float32, float32) {
		widths := make([]float32, len(columns))
		total := float32(0)
		for i := range columns {
			least := baseWidths[i]
			if sig := colRigid[i]; sig != nil {
				least = max(least, sig.Get())
			}
			widths[i] = least + 2*inset
			total += widths[i]
		}
		return widths, total
	}
	widthsMemo := ui.NewMemoFunc(func() []float32 {
		widths, _ := computeWidths()
		return widths
	}, slices.Equal)
	totalMemo := ui.NewMemo(func() float32 {
		_, total := computeWidths()
		return total
	})

	line := func(key string) {
		ui.Column().Key(key).Style(mygostyle.Height(1), mygostyle.NoShrink(true), mygostyle.Background(mygostyle.Palette.Text.Alpha(0.08))).AccessHidden(true)
	}
	state := r.state(path)
	if state.columnSig == nil {
		state.columnSig = ui.NewSignal(state.column)
	}
	if state.orderSig == nil {
		state.orderSig = ui.NewSignal(state.order)
	}
	colSig, ordSig := state.columnSig, state.orderSig

	initialRoom := float32(0)
	if state.frame.Valid() {
		initialRoom = state.frame.LayoutBounds().W
	}

	frame := ui.Column().Key(path).Ref(&state.frame).Style(
		mygostyle.MinWidth(0), mygostyle.Radius(12), mygostyle.Overflow(mygostyle.Clip),
		mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Text.Alpha(0.08)),
	)
	if at.row {
		frame.Style(mygostyle.Grow(1), mygostyle.Basis(rowShare), mygostyle.MaxWidth(mygostyle.Percent(100)))
	} else {
		frame.Style(mygostyle.AlignSelf(mygostyle.Stretch), mygostyle.Width(mygostyle.Percent(100)))
	}
	frameSize := frame.Size()

	buildTableContent := func(sortCol, sortOrd int) {
		strip := func(key string, role ui.AccessRole, build func(column int)) {
			ui.Row().Key(key).Style(mygostyle.Align(mygostyle.Stretch)).Role(ui.RoleRow).Children(func() {
				for i := range columns {
					colIdx := i
					sortableHeader := role == ui.RoleColumnHeader && sortable[i]
					var slot ui.Element
					if sortableHeader {
						slot = ui.ButtonBase().Key(i).Role(role).Description("Sort by " + columns[i] + ": ascending, descending, then original order.")
					} else {
						slot = ui.Column().Key(i).Role(role)
					}
					slot.Style(
						mygostyle.Grow(weights[i]),
						mygostyle.Basis(func() mygostyle.Length { return mygostyle.Px(widthsMemo.Get()[colIdx]) }),
						mygostyle.NoShrink(true),
						mygostyle.MinWidth(0), mygostyle.Padding(10, inset), mygostyle.Justify(mygostyle.Center),
					)
					if sortableHeader {
						direction := ui.SortNone
						if sortCol == i {
							if sortOrd == 1 {
								direction = ui.SortAscending
							} else if sortOrd == 2 {
								direction = ui.SortDescending
							}
						}
						slot.Sort(direction).Style(mygostyle.Justify(mygostyle.Start), mygostyle.Radius(portrait.Radii.M))
						portrait.Press(slot, portrait.ActionSecondary)
						if numeric[i] {
							slot.Style(mygostyle.Justify(mygostyle.End))
						}
						slot.OnClick(func() {
							if state.column != colIdx {
								state.order = 0
							}
							state.column = colIdx
							state.order = (state.order + 1) % 3
							colSig.Set(state.column)
							ordSig.Set(state.order)
						})
					} else if numeric[i] {
						slot.Style(mygostyle.Align(mygostyle.End))
					}
					slot.Children(func() { build(i) })
				}
			})
		}
		order := make([]int, len(rows))
		for i := range order {
			order[i] = i
		}
		if sortOrd != 0 && sortCol >= 0 && sortCol < len(columns) && sortable[sortCol] {
			collator := collate.New(language.English, collate.Numeric, collate.IgnoreCase)
			slices.SortStableFunc(order, func(a, b int) int {
				x, y := unwrapTableCellSource(cell(rows[a], sortCol)), unwrapTableCellSource(cell(rows[b], sortCol))
				if text, ok := tableTextElement(x); ok {
					x = text
				}
				if text, ok := tableTextElement(y); ok {
					y = text
				}
				left, leftNumber := x.(float64)
				right, rightNumber := y.(float64)
				result := 0
				if leftNumber && rightNumber {
					result = cmp.Compare(left, right)
				} else {
					xText, yText := (props{}).show(x), (props{}).show(y)
					left, leftNumber := number(xText)
					right, rightNumber := number(yText)
					if leftNumber && rightNumber {
						result = cmp.Compare(left, right)
					} else {
						result = collator.CompareString(xText, yText)
					}
				}
				if sortOrd == 2 {
					return -result
				}
				return result
			})
		}
		ui.Column().Key("head").Style(mygostyle.Background(mygostyle.Palette.Text.Alpha(0.03))).Children(func() {
			strip("header", ui.RoleColumnHeader, func(i int) {
				if !sortable[i] {
					name := head.apply(ui.Text(columns[i]))
					if r.fitted(columns[i], head).whole {
						name.Style(mygostyle.NoWrap(true))
					} else {
						name.Style(mygostyle.Wrap(true))
					}
					return
				}
				mark := "↕"
				if sortCol == i && sortOrd != 0 {
					if sortOrd == 1 {
						mark = "↑"
					} else {
						mark = "↓"
					}
				}
				content := ui.Row().Style(mygostyle.Gap(4), mygostyle.MinWidth(0), mygostyle.MaxWidth(mygostyle.Percent(100)))
				content.Children(func() {
					name := head.apply(ui.Text(columns[i]))
					if r.fitted(columns[i], head).whole {
						name.Style(mygostyle.NoWrap(true))
					} else {
						name.Style(mygostyle.Wrap(true))
					}
					head.apply(ui.Text(mark)).AccessHidden(true)
				})
			})
		})
		for _, n := range order {
			row := rows[n]
			line("line" + strconv.Itoa(n))
			strip("row"+strconv.Itoa(n), ui.RoleCell, func(i int) {
				colIdx := i
				atPath, value := cellAt(n, i), cell(row, i)
				switch content, text := contentOf(value); content {
				case writtenCell:
					st := body(i)
					st.whole = r.fitted(text, st).whole
					r.prose(text, st, at.pressable)
				case flowingCell:
					cellPlace := at.inner()
					cellPlace.compact, cellPlace.nested, cellPlace.tableCell, cellPlace.end = true, true, true, numeric[i]
					r.piece(value, atPath, depth, cellPlace, treatment{})
				case rigidCell:
					side := ui.Row().Key(atPath + "#side").Style(mygostyle.Align(mygostyle.Center))
					if numeric[i] {
						side.Style(mygostyle.Justify(mygostyle.End))
					}
					side.Children(func() {
						fitKey := atPath + "#fit"
						fitEl := ui.Row().Key(fitKey).Style(mygostyle.NoShrink(true), mygostyle.MaxWidth(widestInCell), mygostyle.Align(mygostyle.Center))
						if sig := colRigid[colIdx]; sig != nil {
							fitSz := fitEl.Size()
							ui.Watch(func() float32 { return fitSz.Get().Width }, func(w, _ float32) {
								if cw := float32(math.Ceil(float64(w))); cw > sig.Peek() {
									sig.Set(cw)
								}
							})
						}
						fitEl.Children(func() {
							cellPlace := at.inner()
							cellPlace.compact, cellPlace.nested, cellPlace.tableCell, cellPlace.row, cellPlace.end = true, true, true, true, numeric[i]
							r.piece(value, atPath, depth, cellPlace, treatment{})
						})
					})
				}
			})
		}
	}

	overflows := ui.NewMemo(func() bool {
		total := totalMemo.Get()
		room := frameSize.Get().Width
		if room <= 0 {
			room = initialRoom
		}
		return room > 2 && total > room-2
	})

	frame.Children(func() {
		ui.Dynamic(func() {
			sortCol, sortOrd := colSig.Get(), ordSig.Get()
			grid := func(box ui.Element) {
				box.Role(ui.RoleTable).RowCount(len(rows) + 1).ColumnCount(len(columns)).Children(func() {
					buildTableContent(sortCol, sortOrd)
				})
			}
			if overflows.Get() {
				bar := ui.ScrollbarStyle{}.Resolve(c.Theme()).TrackWidth
				scroll := state.scrollState()
				ui.Column().Style(mygostyle.Width(mygostyle.Percent(100)), mygostyle.MinWidth(0)).Children(func() {
					ui.ScrollView().TrackScroll(scroll).KeepScrollbars(true).Style(
						mygostyle.Direction(mygostyle.Horizontal), mygostyle.Overflow(mygostyle.ScrollX),
						mygostyle.Width(mygostyle.Percent(100)), mygostyle.MinWidth(0), mygostyle.Padding(0, 0, bar, 0),
					).Scrollbars(true).Children(func() {
						grid(ui.Column().Style(
							mygostyle.Width(func() mygostyle.Length { return mygostyle.Px(totalMemo.Get()) }),
							mygostyle.NoShrink(true),
						))
					})
					fade := func(left bool) {
						ui.Show(func() bool {
							_, ok := portrait.ScrollEdgeMaskX(portrait.TokensOf(c), scroll, left)
							return ok
						}, func() {
							edgePos := mygostyle.Right(0)
							if left {
								edgePos = mygostyle.Left(0)
							}
							ui.Box().Style(
								mygostyle.Position(mygostyle.Absolute),
								mygostyle.Top(0),
								mygostyle.Bottom(bar),
								mygostyle.Width(24),
								edgePos,
								mygostyle.Dynamic(func() mygostyle.Attr {
									mask, ok := portrait.ScrollEdgeMaskX(portrait.TokensOf(c), scroll, left)
									if !ok {
										return ui.GradientFill(nil)
									}
									return ui.GradientFill(mask)
								}),
							).IgnoreInput(true).AccessHidden(true)
						})
					}
					fade(true)
					fade(false)
				})
				return
			}
			grid(ui.Column().Style(mygostyle.Width(mygostyle.Percent(100)), mygostyle.MinWidth(0)))
		})
	})
}

func (props) show(value any) string {
	return showValue(value, 0)
}

func showValue(value any, depth int) string {
	if depth > maxStatementDepth {
		return ""
	}
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return ""
		}
		return grouped(v)
	case int:
		return grouped(float64(v))
	case int64:
		return grouped(float64(v))
	case bool:
		return strconv.FormatBool(v)
	case *openuilang.Object, *openuilang.Element, *openuilang.ActionPlan, *openuilang.Binding:
		return ""
	case []any:
		var parts []string
		for _, item := range v {
			if s := showValue(item, depth+1); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	default:
		return ""
	}
}

type series struct {
	name   string
	values []float64
	color  mygostyle.Color
}

func palette(tok *portrait.Tokens, count int) []mygostyle.Color {
	if tok == nil {
		tok = portrait.CurrentTokens()
	}
	colors := make([]mygostyle.Color, max(count, 1))
	for i := range colors {
		colors[i] = tok.Reader.Charts[i%len(tok.Reader.Charts)]
	}
	if len(colors) > 2 && len(colors)%2 == 0 {
		colors = append(colors[len(colors)-1:], colors[:len(colors)-1]...)
	}
	return colors
}

func (r *Reading) chart(p props, path string, at place) {
	var rows []*openuilang.Object
	for _, row := range flatten(p.value("data"), nil) {
		if object, ok := row.(*openuilang.Object); ok && object != nil {
			rows = append(rows, object)
		}
	}
	if len(rows) == 0 {
		return
	}
	category := p.text("x")
	if category == "" {
		for _, key := range rows[0].Keys {
			if _, ok := rows[0].Values[key].(string); ok {
				category = key
				break
			}
		}
		if category == "" && len(rows[0].Keys) > 0 {
			category = rows[0].Keys[0]
		}
	}
	var names []string
	for _, name := range flatten(p.value("series"), nil) {
		if text, ok := name.(string); ok {
			names = append(names, text)
		}
	}
	if len(names) == 0 {
		for _, key := range rows[0].Keys {
			if _, ok := rows[0].Values[key].(float64); ok && key != category {
				names = append(names, key)
			}
		}
	}
	if category == "" || len(names) == 0 {
		return
	}
	names = names[:min(len(names), 12)]
	rows = rows[:min(len(rows), 400)]
	labels := make([]string, len(rows))
	for i, row := range rows {
		labels[i] = (props{}).show(row.Values[category])
	}
	kind := chartKindOf(p.text("type"))
	all := make([]series, len(names))
	colors := palette(portrait.CurrentTokens(), len(names))
	named, _ := p.value("seriesLabels").(*openuilang.Object)
	for s, name := range names {
		all[s] = series{name: name, color: colors[s], values: make([]float64, len(rows))}
		if named != nil {
			if label := strings.TrimSpace(words(named.Values[name])); label != "" {
				all[s].name = label
			}
		}
		for i, row := range rows {
			if value, ok := row.Values[name].(float64); ok && !math.IsNaN(value) && !math.IsInf(value, 0) {
				all[s].values[i] = value
			}
		}
	}
	var summary strings.Builder
	for i, label := range labels[:min(len(labels), 40)] {
		if i > 0 {
			summary.WriteString("; ")
		}
		summary.WriteString(label)
		for _, one := range all {
			summary.WriteString(", " + one.name + " " + grouped(one.values[i]))
		}
	}
	height, ok := p.number("height")
	if !ok || height < 80 {
		height = 240
	}
	height = min(height, 640)
	state := r.state(path)
	frame := ui.Column().Key(path).Ref(&state.frame).Style(mygostyle.Gap(groupGap), mygostyle.MinWidth(0)).Role(ui.RoleImage).Label(strings.ToUpper(kind[:1]) + kind[1:] + " chart").Description(summary.String())
	if at.row {
		frame.Style(mygostyle.Grow(1), mygostyle.Basis(rowShare))
	}
	frameSize := frame.Size()
	frame.Children(func() {
		switch kind {
		case "pie", "donut":
			r.pie(labels, all[0], kind == "donut", p.text("format") == "percent", min(height, 220))
			return
		case "scatter":
			r.scatter(rows, category, all, height)
		default:
			r.cartesian(kind, labels, all, p.on("stacked"), height, frameSize)
		}
		if len(all) > 1 {
			ui.Row().Key("legend").Style(mygostyle.Wrap(true), mygostyle.GapY(6), mygostyle.GapX(16), mygostyle.Justify(mygostyle.Center)).AccessHidden(true).Children(func() {
				for i, one := range all {
					r.swatch(i, one.name, one.color)
				}
			})
		}
	})
}

func (r *Reading) swatch(key int, name string, color mygostyle.Color) {
	ui.Row().Key(key).Style(mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.MinWidth(0)).Children(func() {
		ui.Column().Style(mygostyle.Width(8), mygostyle.Height(8), mygostyle.Radius(2), mygostyle.NoShrink(true), mygostyle.Background(color))
		ui.Text(name).Style(mygostyle.Font(portrait.FontSans), mygostyle.FontSize(r.fonts.Caption), mygostyle.TextColor(mygostyle.Palette.TextMuted))
	})
}

func (r *Reading) tickStyle() mygostyle.Attr {
	return mygostyle.Of(mygostyle.Font(portrait.FontSans), mygostyle.FontSize(r.fonts.Tick), mygostyle.FontFeatures("tnum"), mygostyle.NoWrap(true))
}

func (r *Reading) tickLabel() func(chart.Side, chart.Tick) {
	return func(_ chart.Side, t chart.Tick) {
		ui.Text(t.Label).Style(r.tickStyle(), mygostyle.TextColor(mygostyle.Palette.TextMuted))
	}
}

func abbreviate(ticks []chart.Tick) {
	largest := 0.0
	for _, tick := range ticks {
		largest = max(largest, math.Abs(tick.Value))
	}
	divisor, unit := 1.0, ""
	switch {
	case largest >= 1e9:
		divisor, unit = 1e9, "B"
	case largest >= 1e6:
		divisor, unit = 1e6, "M"
	case largest >= 1e4:
		divisor, unit = 1e3, "k"
	}
	for i, tick := range ticks {
		ticks[i].Label = grouped(tick.Value / divisor)
		if tick.Value != 0 {
			ticks[i].Label += unit
		}
	}
}

func valueScale(lo, hi float64) (chart.Linear, []chart.Tick) {
	lo, hi = min(lo, 0), max(hi, 0)
	if lo == hi {
		hi = lo + 1
	}
	scale := chart.NewLinear(lo, hi).Nice(5)
	ticks := scale.Ticks(5)
	abbreviate(ticks)
	return scale, ticks
}

func (r *Reading) cartesian(kind string, labels []string, all []series, stacked bool, height float32, frameSize ui.Reader[ui.Size]) {
	stacked = stacked && kind != "line" && len(all) > 1
	var piles [][]chart.Segment
	lo, hi := 0.0, 0.0
	if stacked {
		values := make([][]float64, len(all))
		for s, one := range all {
			values[s] = one.values
		}
		piles = chart.Stack(values, chart.StackStandard)
		for _, pile := range piles {
			for _, part := range pile {
				lo, hi = min(lo, part.Lo, part.Hi), max(hi, part.Lo, part.Hi)
			}
		}
	} else {
		for _, one := range all {
			for _, value := range one.values {
				lo, hi = min(lo, value), max(hi, value)
			}
		}
	}
	y, yTicks := valueScale(lo, hi)
	band := chart.NewBand(labels...)
	if kind == "bar" {
		band = band.Padding(0.28, 0.14)
	}
	rawXTicks := band.Ticks()
	for i := range rawXTicks {
		if text := []rune(rawXTicks[i].Label); len(text) > 14 {
			rawXTicks[i].Label = string(text[:13]) + "…"
		}
	}
	tickStyle := r.tickStyle()
	var widest float32
	for _, tick := range rawXTicks {
		widest = max(widest, ui.ShapeText(tick.Label, tickStyle, 0).Width)
	}
	xs := make([]float32, len(labels))
	for i := range labels {
		xs[i] = band.At(i)
	}
	axes := chart.Axes{
		Ticks: func(side chart.Side) []chart.Tick {
			switch side {
			case chart.Left:
				return yTicks
			case chart.Bottom:
				width := frameSize.Get().Width
				room := max(1, int(max(width-48, 120)/(widest+r.fonts.Field)))
				step := (len(rawXTicks) + room - 1) / room
				if step <= 1 {
					return rawXTicks
				}
				kept := make([]chart.Tick, 0, (len(rawXTicks)+step-1)/step)
				for i := 0; i < len(rawXTicks); i += step {
					kept = append(kept, rawXTicks[i])
				}
				return kept
			}
			return nil
		},
		Label: r.tickLabel(),
		Gap:   8,
	}
	chart.Plot(axes, func(area ui.Element) {
		area.Draw(func(p *ui.Painter, box ui.Rect) {
			for _, tick := range yTicks {
				p.Line(box.X, chart.Y(box, tick.At), box.X+box.W, chart.Y(box, tick.At), 1, mygostyle.Palette.Text.Alpha(0.07))
			}
			for s, one := range all {
				switch kind {
				case "bar":
					for i, value := range one.values {
						slot := band.Band(i)
						from, to := y.At(0), y.At(value)
						left, right := slot.Lo, slot.Hi
						if stacked {
							from, to = y.At(piles[s][i].Lo), y.At(piles[s][i].Hi)
						} else {
							share := (slot.Hi - slot.Lo) / float32(len(all))
							left = slot.Lo + share*float32(s)
							right = left + share - min(share*0.12, 0.004)
						}
						top, bottom := chart.Y(box, max(from, to)), chart.Y(box, min(from, to))
						bar := ui.Rect{X: chart.X(box, left), Y: top, W: (right - left) * box.W, H: bottom - top}
						radius := min(4, bar.W/2, bar.H/2)
						if stacked && s < len(all)-1 {
							radius = 0
						}
						p.Fill(bar, one.color, radius)
					}
				default:
					ys := make([]float32, len(one.values))
					floor := make([]float32, len(one.values))
					for i, value := range one.values {
						ys[i], floor[i] = y.At(value), y.At(0)
						if stacked {
							ys[i], floor[i] = y.At(piles[s][i].Hi), y.At(piles[s][i].Lo)
						}
					}
					if kind == "area" {
						p.FillPath(chart.Area(box, xs, floor, ys, chart.CurveMonotone), one.color.Alpha(0.16))
					}
					if len(xs) == 1 {
						p.Fill(ui.Rect{X: chart.X(box, xs[0]) - 3, Y: chart.Y(box, ys[0]) - 3, W: 6, H: 6}, one.color, 3)
						continue
					}
					p.StrokePath(chart.Line(box, xs, ys, chart.CurveMonotone), 2, one.color)
				}
			}
		})
	}).Style(mygostyle.Height(height), mygostyle.MinWidth(0)).AccessHidden(true)
}

func (r *Reading) scatter(rows []*openuilang.Object, key string, all []series, height float32) {
	xs := make([]float64, len(rows))
	xLo, xHi, yLo, yHi := math.Inf(1), math.Inf(-1), 0.0, 0.0
	for i, row := range rows {
		xs[i], _ = row.Values[key].(float64)
		xLo, xHi = min(xLo, xs[i]), max(xHi, xs[i])
		for _, one := range all {
			yLo, yHi = min(yLo, one.values[i]), max(yHi, one.values[i])
		}
	}
	if xLo == xHi {
		xLo, xHi = xLo-1, xHi+1
	}
	x := chart.NewLinear(xLo, xHi).Nice(6)
	xTicks := x.Ticks(6)
	abbreviate(xTicks)
	y, yTicks := valueScale(yLo, yHi)
	chart.Plot(chart.Axes{Left: yTicks, Bottom: xTicks, Label: r.tickLabel(), Gap: 8}, func(area ui.Element) {
		area.Draw(func(p *ui.Painter, box ui.Rect) {
			for _, tick := range yTicks {
				p.Line(box.X, chart.Y(box, tick.At), box.X+box.W, chart.Y(box, tick.At), 1, mygostyle.Palette.Text.Alpha(0.07))
			}
			for _, one := range all {
				for i, value := range one.values {
					p.Fill(ui.Rect{X: chart.X(box, x.At(xs[i])) - 4, Y: chart.Y(box, y.At(value)) - 4, W: 8, H: 8}, one.color.Alpha(0.8), 4)
				}
			}
		})
	}).Style(mygostyle.Height(height), mygostyle.MinWidth(0)).AccessHidden(true)
}

func (r *Reading) pie(labels []string, one series, ring, share bool, size float32) {
	total := 0.0
	for _, value := range one.values {
		total += max(value, 0)
	}
	colors := palette(portrait.CurrentTokens(), len(labels))
	slices := chart.Pie(one.values, 0.02)
	ui.Row().Style(mygostyle.Wrap(true), mygostyle.GapY(16), mygostyle.GapX(28), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.MinWidth(0)).AccessHidden(true).Children(func() {
		ui.Column().Style(mygostyle.Width(size), mygostyle.Height(size), mygostyle.NoShrink(true)).Draw(func(p *ui.Painter, box ui.Rect) {
			outer := min(box.W, box.H) / 2
			inner := float32(0)
			if ring {
				inner = outer * 0.62
			}
			for i, slice := range slices {
				if slice.End > slice.Start {
					p.FillPath(chart.Sector(box.X+box.W/2, box.Y+box.H/2, inner, outer, slice), colors[i])
				}
			}
		})
		ui.Column().Style(mygostyle.Gap(8), mygostyle.MinWidth(0)).Children(func() {
			for i, label := range labels {
				ui.Row().Key(i).Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.MinWidth(0)).Children(func() {
					ui.Column().Style(mygostyle.Width(8), mygostyle.Height(8), mygostyle.Radius(2), mygostyle.NoShrink(true), mygostyle.Background(colors[i]))
					ui.Text(label).Style(mygostyle.Font(portrait.FontSans), mygostyle.FontSize(r.fonts.Label), mygostyle.TextColor(mygostyle.Palette.Text), mygostyle.MinWidth(0))
					value := grouped(one.values[i])
					if share && total > 0 {
						value = grouped(math.Round(max(one.values[i], 0)/total*1000)/10) + "%"
					}
					ui.Text(value).Style(mygostyle.FontSize(r.fonts.Label), mygostyle.TextColor(mygostyle.Palette.TextMuted), mygostyle.FontFeatures("tnum"), mygostyle.NoShrink(true))
				})
			}
		})
	})
}
