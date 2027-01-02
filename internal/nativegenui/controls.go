package nativegenui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	controlHeight    = 40
	controlRadius    = 10
	dateLayout       = "2006-01-02"
	sliderThumbInset = 8
)

func (r *Reading) selectable(text ui.Element, pressable int) ui.Element {
	if pressable > 0 {
		return text
	}
	return text.Selectable()
}

func words(value any) string {
	return openuilang.NormalizeChoiceFieldValue(value)
}

func amount(value any) float64 {
	switch v := value.(type) {
	case float64:
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v
		}
	case string:
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n
		}
	}
	return 0
}

type choice struct {
	value              any
	label, description string
}

func choices(value any) []choice {
	var out []choice
	for _, item := range flatten(value, nil) {
		switch v := item.(type) {
		case *openuilang.Object:
			if v == nil {
				continue
			}
			text := v.Values["label"]
			if text == nil {
				text = v.Values["value"]
			}
			if text == nil {
				continue
			}
			one := choice{value: v.Values["value"], label: words(text), description: words(v.Values["description"])}
			if v.Values["value"] == nil {
				one.value = one.label
			}
			out = append(out, one)
		case string, float64, bool:
			out = append(out, choice{value: v, label: words(v)})
		}
	}
	return out
}

func chosenOptionValue(options []choice, text string) any {
	for _, option := range options {
		if words(option.value) == text {
			return option.value
		}
	}
	return text
}

func (r *Reading) invalidationText(field bound) string {
	if r.invalidations == nil {
		return ""
	}
	if field.binding != nil {
		return r.invalidations[field.binding.Target]
	}
	return r.invalidations["field:"+field.form+"\x00"+field.name]
}

func (r *Reading) resetNotice(field bound) {
	noticeRev := r.noticeRevision()
	ui.Show(func() bool {
		_ = noticeRev.Get()
		return r.invalidationText(field) != ""
	}, func() {
		ui.Text(func() string {
			_ = noticeRev.Get()
			return r.invalidationText(field)
		}).Key("reset").Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.Warning), s.MinWidth(0)).Role(ui.RoleAlert)
	})
}

func (r *Reading) fieldLabelRow(children func()) {
	ui.Row().Key("label").Style(s.Gap(4), s.MinWidth(0)).AccessHidden(true).Children(children)
}

func (r *Reading) fieldLabelText(el ui.Element) {
	el.Style(s.FontSize(r.fonts.Field), s.FontWeight(500), s.TextColor(s.Palette.Text), s.MinWidth(0))
}

func (r *Reading) fieldRequiredMark() {
	ui.Text("*").Style(s.FontSize(r.fonts.Field), s.TextColor(s.Palette.Danger))
}

func rowFieldLayoutAttr(at place) s.Attr {
	if !at.row {
		return s.Of(s.MinWidth(0), s.AlignSelf(s.Stretch), s.Width(s.Percent(100)))
	}
	if at.tableCell {
		return s.Of(s.Grow(1), s.Basis(rowFieldBasis), s.MinWidth(0), s.MaxWidth(s.Percent(100)))
	}
	return s.Of(s.Grow(1), s.Basis(rowFieldBasis), s.MinWidth(rowFieldMinWidth), s.MaxWidth(s.Percent(100)))
}

func (r *Reading) fieldFrame(field bound, at place, labelHeader func(), problemFn func() string, control func()) {
	ui.Column().Style(rowFieldLayoutAttr(at), s.Gap(6), s.Align(s.Stretch)).Children(func() {
		if labelHeader != nil {
			labelHeader()
		}
		control()
		ui.Show(func() bool { return problemFn() != "" }, func() {
			ui.Text(problemFn).Key("problem").Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.Danger), s.MinWidth(0)).Role(ui.RoleAlert)
		})
		r.resetNotice(field)
	})
}

func (r *Reading) labelled(field bound, at place, label string, required bool, problemFn func() string, control func()) {
	var header func()
	if label != "" {
		header = func() {
			r.fieldLabelRow(func() {
				r.fieldLabelText(ui.Text(label))
				if required {
					r.fieldRequiredMark()
				}
			})
		}
	}
	r.fieldFrame(field, at, header, problemFn, control)
}

func (r *Reading) labelledReactive(field bound, at place, labelFn func() string, requiredFn func() bool, problemFn func() string, control func()) {
	hasLabel := ui.NewMemo(func() bool { return labelFn() != "" })
	r.fieldFrame(field, at, func() {
		ui.Show(hasLabel.Get, func() {
			r.fieldLabelRow(func() {
				r.fieldLabelText(ui.Text(labelFn))
				ui.Show(requiredFn, r.fieldRequiredMark)
			})
		})
	}, problemFn, control)
}

func named(el ui.Element, label, fallback string, required bool) ui.Element {
	if name := fieldAccessName(label, fallback, required); name != "" {
		el.Label(name)
	}
	return el
}

func (r *Reading) button(p props, at place) {
	c := ui.Current()
	tok := portrait.TokensOf(c)
	size := portrait.Sizes.Regular
	switch p.text("size") {
	case "sm":
		size = portrait.Sizes.Compact
	case "lg":
		size = portrait.Sizes.Large
	}
	label, disabled := p.text("label"), p.on("disabled")
	color := p.text("color")
	spec := portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: size, DangerText: color == "danger"}
	if color == "success" {
		spec.Ink = tok.Tones.Success.Ink
	}
	button := r.fonts.ButtonWith(label, label, spec).Disabled(disabled).Style(s.NoShrink(true))
	if !at.tableCell {
		button.Style(s.MaxWidth(s.Percent(100)))
	}
	if p.on("block") {
		button.Style(s.AlignSelf(s.Stretch))
		if at.row {
			button.Style(s.Grow(1))
		}
	} else if !at.row {
		button.Style(s.AlignSelf(s.Start))
	}
	if name := p.text("icon"); name != "" {
		iconInk := tok.Colors.Ink
		if spec.DangerText {
			iconInk = tok.Tones.Danger.Ink
		} else if color == "success" {
			iconInk = tok.Tones.Success.Ink
		}
		button.Children(func() { r.glyph(name, portrait.IconSizes.M*r.fonts.Scale, iconInk) })
	}
	action := p.value("action")
	button.OnClick(func() {
		if disabled {
			return
		}
		r.pressTrigger(label, at, action)
	})
}

func (r *Reading) controlSlot(k slotKey, slot *slotState, depth int, at place) {
	c := ui.Current()
	path := k.path
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	state := r.state(path)
	switch initEl.Type {
	case "Button":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			r.button(p, at)
		})
	case "IconButton":
		ui.Dynamic(func() {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return
			}
			tok := portrait.TokensOf(c)
			label, disabled := p.text("label"), p.on("disabled")
			if label == "" {
				label = p.text("icon")
			}
			look := portrait.ActionSecondary
			if p.text("variant") == "ghost" {
				look = portrait.Quiet
			}
			button := r.fonts.ButtonWith("", label, portrait.ButtonSpec{
				Look:     look,
				Size:     portrait.Sizes.Regular,
				Hint:     p.text("label"),
				Disabled: disabled,
			}).Disabled(disabled).Style(s.Radius(portrait.Radii.Pill), s.NoShrink(true), s.AlignSelf(s.Start))
			iconInk := tok.Colors.Ink
			if look == portrait.Quiet {
				iconInk = tok.Colors.Ink2
			}
			if disabled {
				iconInk = tok.Colors.Ink3
			}
			button.Children(func() { r.glyph(p.text("icon"), portrait.IconSizes.L*r.fonts.Scale, iconInk) })
			action := p.value("action")
			button.OnClick(func() {
				if disabled {
					return
				}
				r.pressTrigger(label, at, action)
			})
		})
	case "Pressable":
		_, hasInitialAct := initP.value("action").(*openuilang.ActionPlan)
		interactive := hasInitialAct || !slot.static || at.popoverToggle != nil
		tile := ui.Column().Key(path).Style(s.Dynamic(func() s.Attr {
			tok := portrait.TokensOf(c)
			_, p := elemProps(slot.val.Get())
			attrs := []s.Attr{s.MinWidth(0), s.Padding(p.space("padding", 0)), s.Align(s.Stretch)}
			if !at.tableCell {
				attrs = append(attrs, s.MaxWidth(s.Percent(100)))
			}
			if color, ok := fillIn(tok, p.text("background")); ok {
				attrs = append(attrs, s.Background(color))
			}
			if name, ok := p.value("radius").(string); ok {
				attrs = append(attrs, s.Radius(radii[name]), s.Overflow(s.Clip))
			} else if radius, ok := p.number("radius"); ok {
				attrs = append(attrs, s.Radius(radius), s.Overflow(s.Clip))
			}
			if at.row && wide(p.value("children")) {
				attrs = append(attrs, s.Grow(1), s.Basis(rowShare))
			}
			if p.on("selected") {
				attrs = append(attrs, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
			}
			if _, hasAct := p.value("action").(*openuilang.ActionPlan); hasAct || at.popoverToggle != nil {
				attrs = append(attrs, s.Cursor(s.CursorPointer))
			}
			return s.Of(attrs...)
		}))
		if interactive {
			tile.Focusable().Role(ui.RoleButton).Selected(func() bool {
				_, p := elemProps(slot.val.Get())
				return p.on("selected")
			})
			tile.OnClick(func() {
				_, p := elemProps(slot.val.Peek())
				if act, ok := p.value("action").(*openuilang.ActionPlan); ok {
					r.pressTrigger("", at, act)
				} else if at.popoverToggle != nil {
					r.pressTrigger("", at, nil)
				}
			})
		}
		inner := at
		inner.row = false
		if interactive {
			inner.pressable++
		}
		tile.Children(func() {
			if slot.static {
				r.stack(initP.value("children"), path, depth, inner, groupGap, true)
				return
			}
			r.spanSlots(slot, depth, inner, func() float32 { return groupGap }, func() bool { return true }, treatment{})
		})
	case "Form":
		formID := formIdentity(initEl, path)
		inner := at
		inner.row, inner.nested, inner.form, inner.formScope = false, true, formID, formScopeID(initEl, path)
		form := ui.Column().Key(path).Ref(&state.frame).Style(s.Dynamic(func() s.Attr {
			_, p := elemProps(slot.val.Get())
			return formStyleAttr(portrait.TokensOf(c), p, at)
		})).Role(ui.RoleGroup)
		form.Children(func() {
			if slot.static {
				r.stack(initP.value("children"), path, depth, inner, initP.space("gap", 16), false)
				return
			}
			r.spanSlots(slot, depth, inner, func() float32 {
				_, p := elemProps(slot.val.Get())
				return p.space("gap", 16)
			}, func() bool { return false }, treatment{})
		})
	case "Input":
		field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
		numeric := initP.text("type") == "number"
		required := field.required(initP.value("rules"))
		problemFn := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
		initialText := words(field.get())
		mountKey := k.kind + "\x00" + at.formScope
		mount, textSig := claimTextFieldMount(state, mountKey, initialText)
		ui.OnCleanup(func() { releaseTextFieldMount(state, mount) })
		meta := r.newTextFieldMeta(slot, k.kind, path, at.form, at.formScope, initP, required)
		r.labelledReactive(field, at, meta.label.Get, meta.required.Get, problemFn, func() {
			portraitField := r.fonts.TextField(textSig, portrait.FieldSpec{
				InvalidFunc: func() bool { return problemFn() != "" },
			})
			portraitField.Input().Placeholder(meta.placeholder.Get)
			input := portraitField.Input().Element.Label(meta.accessName.Get).Style(s.MinWidth(0))
			portraitField.Frame().Style(s.MinWidth(0))
			input.OnFocus(func(focused bool) {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				state.editing = focused
			})
			input.OnChange(func() {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				cur := textSig.Peek()
				state.text, state.shown = cur, cur
				e, p, ok := r.peekMatchingElement(slot, k.kind)
				if !ok {
					return
				}
				f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
				switch parsed, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(cur), ",", ""), 64); {
				case !numeric:
					f.set(cur)
					r.settle()
				case strings.TrimSpace(cur) == "":
					f.set(nil)
					r.settle()
				case err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0):
					f.set(parsed)
					r.settle()
				}
			})
			input.OnFocusLeave(func() {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				state.editing = false
				e, p, ok := r.peekMatchingElement(slot, k.kind)
				if !ok {
					return
				}
				f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
				shown := words(f.get())
				state.text, state.shown = shown, shown
				if textSig.Peek() != shown {
					textSig.Set(shown)
				}
				f.validateOnBlur(p.value("rules"), f.get())
				r.bumpProblems()
			})
		})
		ui.Watch(func() slotTextValue {
			e, p, ok := r.slotMatchingElement(slot, k.kind)
			if !ok {
				return slotTextValue{}
			}
			return slotTextValue{valid: true, text: words(r.bindScoped(e, p, "value", path, at.form, at.formScope).get())}
		}, func(next, _ slotTextValue) {
			if !next.valid || !isCurrentTextFieldMount(state, mount) {
				return
			}
			if numeric && state.editing {
				return
			}
			if next.text != state.shown {
				state.text, state.shown = next.text, next.text
				if textSig.Peek() != next.text {
					textSig.Set(next.text)
				}
			}
		})
	case "TextArea":
		field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
		required := field.required(initP.value("rules"))
		problemFn := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
		initialText := words(field.get())
		mountKey := k.kind + "\x00" + at.formScope
		mount, textSig := claimTextFieldMount(state, mountKey, initialText)
		ui.OnCleanup(func() { releaseTextFieldMount(state, mount) })
		meta := r.newTextFieldMeta(slot, k.kind, path, at.form, at.formScope, initP, required)
		lastRows := textAreaRows(initP)
		rowsMemo := ui.NewMemo(func() int {
			if _, p, ok := r.slotMatchingElement(slot, k.kind); ok {
				lastRows = textAreaRows(p)
			}
			return lastRows
		})
		r.labelledReactive(field, at, meta.label.Get, meta.required.Get, problemFn, func() {
			area := r.fonts.TextArea(textSig, portrait.AreaSpec{
				RowsFunc:    rowsMemo.Get,
				InvalidFunc: func() bool { return problemFn() != "" },
			})
			area.Placeholder(meta.placeholder.Get)
			area.Element.Label(meta.accessName.Get).Style(s.MinWidth(0))
			area.OnFocus(func(focused bool) {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				state.editing = focused
			})
			area.OnChange(func() {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				cur := textSig.Peek()
				state.text, state.shown = cur, cur
				e, p, ok := r.peekMatchingElement(slot, k.kind)
				if !ok {
					return
				}
				r.bindScoped(e, p, "value", path, at.form, at.formScope).set(cur)
				r.settle()
			})
			area.OnFocusLeave(func() {
				if !isCurrentTextFieldMount(state, mount) {
					return
				}
				state.editing = false
				e, p, ok := r.peekMatchingElement(slot, k.kind)
				if !ok {
					return
				}
				f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
				f.validateOnBlur(p.value("rules"), f.get())
				r.bumpProblems()
			})
		})
		ui.Watch(func() slotTextValue {
			e, p, ok := r.slotMatchingElement(slot, k.kind)
			if !ok {
				return slotTextValue{}
			}
			return slotTextValue{valid: true, text: words(r.bindScoped(e, p, "value", path, at.form, at.formScope).get())}
		}, func(next, _ slotTextValue) {
			if !next.valid || !isCurrentTextFieldMount(state, mount) {
				return
			}
			if next.text != state.shown {
				state.text, state.shown = next.text, next.text
				if textSig.Peek() != next.text {
					textSig.Set(next.text)
				}
			}
		})
	case "Select":
		field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
		value := words(field.get())
		required := field.required(initP.value("rules"))
		problemFn := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
		options := choices(initP.value("options"))
		if state.textSig == nil {
			state.text = value
			state.textSig = ui.NewSignal(value)
		} else if state.textSig.Peek() != value {
			state.text = value
			state.textSig.Set(value)
		}
		selSig := state.textSig
		r.labelled(field, at, initP.text("label"), required, problemFn, func() {
			placeholder := initP.text("placeholder")
			if placeholder == "" {
				placeholder = "Choose…"
			}
			portraitOptions := make([]portrait.Option, len(options))
			for i, option := range options {
				portraitOptions[i] = portrait.Option{Value: words(option.value), Label: option.label}
			}
			named(r.fonts.Select(selSig, portraitOptions, portrait.SelectSpec{Label: initP.text("label"), Placeholder: placeholder}), initP.text("label"), placeholder, required).Style(s.Grow(1), s.MinWidth(0)).Invalid(func() bool { return problemFn() != "" })
		})
		mounted := false
		ui.Watch(selSig.Get, func(next, prev string) {
			if !mounted {
				mounted = true
				return
			}
			if next == prev {
				return
			}
			e, p := elemProps(slot.val.Peek())
			if e == nil {
				return
			}
			f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
			if words(f.get()) != next {
				state.text = next
				f.set(chosenOptionValue(choices(p.value("options")), next))
				r.settle()
			}
		})
		ui.Watch(func() string {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return ""
			}
			return words(r.bindScoped(e, p, "value", path, at.form, at.formScope).get())
		}, func(v, _ string) {
			if selSig.Peek() != v {
				state.text = v
				selSig.Set(v)
			}
		})
	case "SegmentedControl":
		field := r.bind(initEl, initP, "value", path, at.form)
		value := words(field.get())
		options := choices(initP.value("options"))
		if len(options) == 0 {
			return
		}
		labels := make([]string, len(options))
		current := -1
		for i, option := range options {
			labels[i] = option.label
			if words(option.value) == value && current < 0 {
				current = i
			}
		}
		if state.tabSig == nil {
			state.tab = current
			state.tabSig = ui.NewSignal(current)
		} else if state.tabSig.Peek() != current {
			state.tab = current
			state.tabSig.Set(current)
		}
		tabSig := state.tabSig
		block := initP.on("block")
		segCol := ui.Column().Key(path).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Gap(6), s.Align(s.Stretch), s.AlignSelf(s.Stretch))
		if at.row && block {
			basis := max(float32(rowFieldBasis), min(float32(len(labels))*56, 320))
			segCol.Style(s.Grow(1), s.Basis(basis))
		} else if at.row {
			_, naturalW := r.measureSegmentLabels(labels)
			segCol.Style(s.Basis(naturalW))
		} else if block {
			segCol.Style(s.AlignSelf(s.Stretch), s.Width(s.Percent(100)))
		}
		room := segCol.Size()
		segCol.Children(func() {
			r.segments(tabSig, labels, block, chosenSegment(path), room)
			r.resetNotice(field)
		})
		mounted := false
		ui.Watch(tabSig.Get, func(next, prev int) {
			if !mounted {
				mounted = true
				return
			}
			if next == prev || next < 0 || next >= len(options) {
				return
			}
			e, p := elemProps(slot.val.Peek())
			if e == nil {
				return
			}
			f := r.bind(e, p, "value", path, at.form)
			if words(f.get()) != words(options[next].value) {
				state.tab = next
				f.set(options[next].value)
				r.settle()
			}
		})
		ui.Watch(func() int {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return -1
			}
			v := words(r.bind(e, p, "value", path, at.form).get())
			for i, option := range options {
				if words(option.value) == v {
					return i
				}
			}
			return -1
		}, func(idx, _ int) {
			if tabSig.Peek() != idx {
				state.tab = idx
				tabSig.Set(idx)
			}
		})
	case "Slider":
		r.sliderSlot(slot, path, at, state)
	case "Checkbox":
		field := r.bindScoped(initEl, initP, "checked", path, at.form, at.formScope)
		checked := field.get() == true
		required := field.required(initP.value("rules"))
		problemFn := r.slotProblemFn(slot, "checked", path, at.form, at.formScope)
		if state.boolSig == nil {
			state.expanded = checked
			state.boolSig = ui.NewSignal(checked)
		} else if state.boolSig.Peek() != checked {
			state.expanded = checked
			state.boolSig.Set(checked)
		}
		boolSig := state.boolSig
		label := initP.text("label")
		lineThrough := initP.on("lineThrough")
		checkCol := ui.Column().Key(path).Style(s.MinWidth(0), s.Gap(4))
		if at.row {
			checkCol.Style(s.MaxWidth(s.Percent(100)))
		}
		checkCol.Children(func() {
			box := named(portrait.Checkbox(boolSig, ""), label, "", required).Style(s.MinWidth(0)).Invalid(func() bool { return problemFn() != "" })
			box.Children(func() {
				ui.Text(label).Style(
					s.FontSize(r.fonts.Body), s.MinWidth(0),
					s.Dynamic(func() s.Attr {
						if boolSig.Get() && lineThrough {
							return s.Of(s.Strikethrough(true), s.TextColor(s.Palette.TextMuted))
						}
						return s.TextColor(s.Palette.Text)
					}),
				).AccessHidden(true)
			})
			box.OnChange(func() {
				next := boolSig.Peek()
				state.expanded = next
				e, p := elemProps(slot.val.Peek())
				if e == nil {
					return
				}
				r.bindScoped(e, p, "checked", path, at.form, at.formScope).set(next)
				r.settle()
			})
			ui.Show(func() bool { return problemFn() != "" }, func() {
				ui.Text(problemFn).Key("problem").Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
			})
			r.resetNotice(field)
		})
		ui.Watch(func() bool {
			e, p := elemProps(slot.val.Get())
			if e == nil {
				return false
			}
			return r.bindScoped(e, p, "checked", path, at.form, at.formScope).get() == true
		}, func(v, _ bool) {
			if boolSig.Peek() != v {
				state.expanded = v
				boolSig.Set(v)
			}
		})
	case "RadioGroup":
		r.radiosSlot(slot, path, at, state)
	case "DatePicker":
		r.dateSlot(slot, path, at, state)
	case "Timer":
		r.timerSlot(slot, path, at.form, state)
	case "Flashcard":
		r.flashcardSlot(slot, path, depth, at, state)
	case "Celebration":
		r.celebrationSlot(slot, state)
	}
}

func (r *Reading) controlStatic(e *openuilang.Element, p props, path string, depth int, at place) bool {
	switch e.Type {
	case "Button", "IconButton", "Pressable", "Form", "Input", "TextArea", "Select", "SegmentedControl", "Slider", "Checkbox", "RadioGroup", "DatePicker", "Timer", "Flashcard", "Celebration":
		slot := &slotState{
			static:    true,
			val:       ui.NewSignalFunc[any](e, nil),
			childKeys: ui.NewSignalFunc([]slotKey(nil), slices.Equal),
			leading:   ui.NewSignal(0),
			prevVal:   ui.NewSignalFunc[any](nil, nil),
			firstVal:  ui.NewSignalFunc[any](nil, nil),
		}
		r.controlSlot(r.slotKeyFor(e, path), slot, depth, at)
		return true
	}
	return false
}

func formatUnit(text, unit string) string {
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

func (r *Reading) sliderSlot(slot *slotState, path string, at place, state *componentState) {
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	field := r.bind(initEl, initP, "value", path, at.form)
	lo, hi := amount(initP.value("min")), amount(initP.value("max"))
	if hi <= lo {
		hi = lo + 1
	}
	step := amount(initP.value("step"))
	current := clampSliderValue(amount(field.get()), lo, hi)
	if state.numSig == nil {
		state.number = current
		state.numSig = ui.NewSignal(current)
	} else if state.numSig.Peek() != current {
		state.number = current
		state.numSig.Set(current)
	}
	numSig := state.numSig
	label := initP.text("label")
	unit := initP.text("unit")
	commit := func(next float64) {
		next = normalizeSliderZero(next)
		if next != numSig.Peek() {
			numSig.Set(next)
		}
		state.number = next
		e, p := elemProps(slot.val.Peek())
		if e == nil {
			return
		}
		f := r.bind(e, p, "value", path, at.form)
		if cur, ok := f.get().(float64); !ok || normalizeSliderZero(cur) != next {
			f.set(next)
			r.settle()
		}
	}

	ui.Column().Key(path).Style(rowFieldLayoutAttr(at), s.Gap(8), s.Align(s.Stretch)).Children(func() {
		ui.Row().Style(s.Gap(12), s.MinWidth(0), s.Justify(s.SpaceBetween), s.Align(s.Center)).AccessHidden(true).Children(func() {
			ui.Text(label).Style(s.FontSize(r.fonts.Field), s.FontWeight(500), s.TextColor(s.Palette.Text), s.MinWidth(0))
			ui.Text(func() string { return formatSliderValue(numSig.Get(), step, unit) }).Style(s.FontSize(r.fonts.Field), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.NoShrink(true))
		})
		slider := portrait.Slider(numSig, lo, hi).Style(s.MinWidth(0))
		if label != "" {
			slider.Label(label)
		} else {
			slider.Label("Value")
		}
		if step > 0 {
			slider.Step(step)
			slider.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Mods != 0 {
					return false
				}
				cur := numSig.Peek()
				var next float64
				switch ev.Key {
				case ui.KeyLeft, ui.KeyDown:
					next = openuilang.StepSliderValue(cur, lo, hi, step, -1)
				case ui.KeyRight, ui.KeyUp:
					next = openuilang.StepSliderValue(cur, lo, hi, step, 1)
				case ui.KeyPageDown:
					next = openuilang.StepSliderValue(cur, lo, hi, step, -10)
				case ui.KeyPageUp:
					next = openuilang.StepSliderValue(cur, lo, hi, step, 10)
				case ui.KeyHome:
					next = normalizeSliderZero(lo)
				case ui.KeyEnd:
					next = normalizeSliderZero(hi)
				default:
					return false
				}
				commit(next)
				return true
			})
		}
		slider.OnChange(func() {
			commit(openuilang.SnapSliderValue(numSig.Peek(), lo, hi, step))
		})
		r.marks(initP.value("marks"), lo, hi, sliderThumbInset)
		r.resetNotice(field)
	})

	ui.Watch(func() float64 {
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return normalizeSliderZero(lo)
		}
		return clampSliderValue(amount(r.bind(e, p, "value", path, at.form).get()), lo, hi)
	}, func(v, _ float64) {
		if numSig.Peek() != v {
			state.number = v
			numSig.Set(v)
		}
	})
}

type chosenSegment string

type segmentGrid struct {
	cols int
	wrap bool
}

func (r *Reading) measureSegmentLabels(labels []string) (maxLabelW, naturalRowW float32) {
	segStyle := textStyle{size: r.fonts.Style(portrait.Type.UI).Size, weight: 500}
	naturalRowW = 4 + float32(max(0, len(labels)-1))*2
	for _, label := range labels {
		w := float32(math.Ceil(float64(r.fitted(label, segStyle).natural)))
		maxLabelW = max(maxLabelW, w)
		naturalRowW += w + 20
	}
	return maxLabelW, naturalRowW
}

func (r *Reading) segments(chosen *ui.Signal[int], labels []string, block bool, group chosenSegment, room ui.Reader[ui.Size]) {
	maxLabelW, naturalRowW := r.measureSegmentLabels(labels)
	n := len(labels)
	grid := ui.NewMemo(func() segmentGrid {
		g := segmentGrid{cols: n}
		if !block {
			g.cols = 0
		}
		if n > 1 && room != nil {
			if availW := room.Get().Width; availW > 0 {
				if !block && availW >= naturalRowW {
					return segmentGrid{cols: 0}
				}
				startRow := 1
				if !block {
					startRow = 2
				}
				g.cols, g.wrap = 1, true
				for rows := startRow; rows <= n; rows++ {
					candidate := (n + rows - 1) / rows
					colW := (availW - 4 - float32(candidate-1)*2) / float32(candidate)
					if colW >= maxLabelW+22 {
						g.cols, g.wrap = candidate, false
						break
					}
				}
			}
		}
		return g
	})
	r.fonts.SegmentedWithSpec(chosen, labels, "Choice", portrait.SegmentedSpec{
		Group: string(group),
		Track: func(tok *portrait.Tokens) portrait.Surface {
			return portrait.Surface{From: s.Palette.Text.Alpha(0.08), To: s.Palette.Text.Alpha(0.08), Shadows: portrait.Shadows{{Inset: true, Y: 1, Blur: 2, Color: tok.Reader.TrackShade}}}
		},
		Capsule: func(tok *portrait.Tokens) portrait.Surface {
			return portrait.Surface{From: s.Palette.Background, To: s.Palette.Background, Shadows: portrait.Shadows{{Y: 1, Blur: 2, Color: tok.Reader.RaisedShade}, {Spread: 0.5, Color: s.Palette.Text.Alpha(0.10)}}}
		},
		Wrap: func() bool { return grid.Get().wrap },
	}).Style(s.MinWidth(0), s.Align(s.Stretch), s.Dynamic(func() s.Attr {
		if cols := grid.Get().cols; cols > 0 {
			return s.Of(s.AlignSelf(s.Stretch), s.Width(s.Percent(100)), s.MaxWidth(s.Percent(100)), s.Columns(s.Repeat(cols, s.Fr(1))))
		}
		return s.Of(s.AlignSelf(s.Start), s.MaxWidth(s.Percent(100)))
	}))
}

const (
	markLabelGap = 4
)

type sliderMark struct {
	at          float32
	label       string
	left, right float32
	drawn       bool
}

func (r *Reading) marks(listed any, lo, hi float64, thumbInset float32) {
	var rawMarks []sliderMark
	for _, item := range flatten(listed, nil) {
		object, ok := item.(*openuilang.Object)
		if !ok || object == nil {
			continue
		}
		value, ok := object.Values["value"].(float64)
		if label := words(object.Values["label"]); ok && value >= lo && value <= hi && label != "" {
			rawMarks = append(rawMarks, sliderMark{at: float32((value - lo) / (hi - lo)), label: label})
		}
	}
	if len(rawMarks) == 0 {
		return
	}
	slices.SortStableFunc(rawMarks, func(a, b sliderMark) int { return cmp.Compare(a.at, b.at) })
	box := ui.Column().Style(s.MinWidth(0), s.Height(16), s.MinHeight(r.fonts.Regular), s.Margin(0, thumbInset, 0, thumbInset)).AccessHidden(true)
	boxSize := box.Size()
	box.Children(func() {
		ui.Dynamic(func() {
			width := boxSize.Get().Width
			marks := slices.Clone(rawMarks)
			first, last := &marks[0], &marks[len(marks)-1]
			first.drawn, last.drawn = true, true
			if width > 0 {
				for i := range marks {
					mark := &marks[i]
					labelWidth := ui.ShapeText(mark.label, s.FontSize(r.fonts.Tick), 0).Width
					switch mark.at {
					case 0:
						mark.left = -thumbInset
					case 1:
						mark.left = width + thumbInset - labelWidth
					default:
						mark.left = mark.at*width - labelWidth/2
					}
					mark.right = mark.left + labelWidth
				}
				before := first
				for i := 1; i < len(marks)-1; i++ {
					if mark := &marks[i]; mark.left >= before.right+markLabelGap && mark.right+markLabelGap <= last.left {
						mark.drawn, before = true, mark
					}
				}
			}
			for i, mark := range marks {
				if !mark.drawn {
					continue
				}
				label := ui.Text(mark.label).Key("mark"+strconv.Itoa(i)).Style(s.FontSize(r.fonts.Tick), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.Position(s.Absolute))
				switch mark.at {
				case 0:
					label.Style(s.Left(-thumbInset))
				case 1:
					label.Style(s.Right(-thumbInset))
				default:
					label.Style(s.Left(s.Percent(mark.at*100)), s.TranslatePercent(-50, 0))
				}
			}
		})
	})
}

func (r *Reading) radiosSlot(slot *slotState, path string, at place, state *componentState) {
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
	value := words(field.get())
	required := field.required(initP.value("rules"))
	problemFn := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
	options := choices(initP.value("options"))
	variant := initP.text("variant")
	if state.textSig == nil {
		state.text = value
		state.textSig = ui.NewSignal(value)
	} else if state.textSig.Peek() != value {
		state.text = value
		state.textSig.Set(value)
	}
	selSig := state.textSig
	r.labelled(field, at, initP.text("label"), required, problemFn, func() {
		group := named(ui.RadioGroup(func() {
			for i, option := range options {
				opt := option
				key := "option" + strconv.Itoa(i)
				optText := words(opt.value)
				if variant != "pills" && variant != "cards" {
					r.fonts.Radio(selSig, optText, opt.label).Key(key)
					continue
				}
				name := opt.label
				if opt.description != "" {
					name += ", " + opt.description
				}
				item := ui.RadioBase(selSig, optText).Key(key).Label(name).
					Style(
						s.Direction(s.Vertical), s.Cursor(s.CursorPointer), s.BorderWidth(1), s.MinWidth(0), s.MaxWidth(s.Percent(100)),
						s.Dynamic(func() s.Attr {
							if selSig.Get() == optText {
								return s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.10)))
							}
							return s.Of(s.BorderColor(s.Palette.Text.Alpha(0.14)), s.Background(s.Transparent))
						}),
					)
				if variant == "pills" {
					item.Style(s.Radius(999), s.Padding(6, 14))
				} else {
					item.Style(s.Radius(12), s.Padding(12, 14), s.Gap(2), s.AlignSelf(s.Stretch))
				}
				item.Children(func() {
					ui.Text(opt.label).Style(s.FontSize(r.fonts.Field), s.FontWeight(500), s.TextColor(s.Palette.Text), s.MinWidth(0), s.Wrap(true)).AccessHidden(true)
					if opt.description != "" && variant == "cards" {
						ui.Text(opt.description).Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.TextMuted), s.MinWidth(0), s.Wrap(true)).AccessHidden(true)
					}
				})
			}
		}), initP.text("label"), "Choice", required).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)))
		if variant == "pills" {
			group.Style(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))
		} else {
			group.Style(s.Gap(8))
		}
	})
	mounted := false
	ui.Watch(selSig.Get, func(next, prev string) {
		if !mounted {
			mounted = true
			return
		}
		if next == prev {
			return
		}
		e, p := elemProps(slot.val.Peek())
		if e == nil {
			return
		}
		f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
		if words(f.get()) != next {
			state.text = next
			f.set(chosenOptionValue(choices(p.value("options")), next))
			r.settle()
		}
	})
	ui.Watch(func() string {
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return ""
		}
		return words(r.bindScoped(e, p, "value", path, at.form, at.formScope).get())
	}, func(v, _ string) {
		if selSig.Peek() != v {
			state.text = v
			selSig.Set(v)
		}
	})
}

func spoken(day string) string {
	if parsed, err := time.Parse(dateLayout, day); err == nil {
		return parsed.Format("Jan 2, 2006")
	}
	return day
}

func (r *Reading) dateSlot(slot *slotState, path string, at place, state *componentState) {
	c := ui.Current()
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	field := r.bindScoped(initEl, initP, "value", path, at.form, at.formScope)
	iso, parsed, _ := canonicalISODate(words(field.get()))
	required := field.required(initP.value("rules"))
	baseProblem := r.slotProblemFn(slot, "value", path, at.form, at.formScope)
	curReset := r.targetResetSeq(field)
	curValidate := r.scopeValidateSeqOf(field.scope)
	if state.note != "" && (state.resetSeq != curReset || state.validateSeq != curValidate) {
		state.note = ""
	}
	state.resetSeq = curReset
	state.validateSeq = curValidate
	if state.textSig == nil || state.textSig.Peek() != iso {
		state.text = iso
		state.date = parsed
		state.textSig = ui.NewSignal(iso)
	}
	if state.noteSig == nil || state.noteSig.Peek() != state.note {
		state.noteSig = ui.NewSignal(state.note)
	}
	daySig := state.textSig
	noteSig := state.noteSig
	problemFn := func() string {
		if note := noteSig.Get(); note != "" {
			return note
		}
		return baseProblem()
	}
	syncSelected := func(raw string) {
		nextISO, nextDate, _ := canonicalISODate(raw)
		state.text = nextISO
		state.date = nextDate
		if daySig.Peek() != nextISO {
			daySig.Set(nextISO)
		}
	}
	open := ui.NewSignal(false)
	label := initP.text("label")
	r.labelled(field, at, label, required, problemFn, func() {
		trigger := r.dateTrigger(c, daySig, open, problemFn)
		named(trigger, label, "Date", required).Invalid(func() bool { return problemFn() != "" })
		portrait.PopoverWithSpec(trigger, open, portrait.PopoverSpec{
			Placement: ui.Placement{
				Side:   ui.SideBottom,
				Align:  s.Start,
				Offset: portrait.Form.PopoverPad,
			},
			OnPanel: func(panel ui.Element) {
				panel.Style(s.MinWidth(0), s.Align(s.Start))
			},
		}, func() {
			e, p := elemProps(slot.val.Peek())
			low, high := "", ""
			if e != nil {
				low, high = p.text("min"), p.text("max")
			}
			selected, hasSelected := parseISODate(daySig.Peek())
			pickerDate := ui.NewSignal(calendarStartDate(selected, hasSelected, low, high, c.Now()))
			calMounted := false
			ui.Watch(daySig.Get, func(nextISO, _ string) {
				if !calMounted {
					calMounted = true
					return
				}
				if d, ok := parseISODate(nextISO); ok && !pickerDate.Peek().Equal(d) {
					pickerDate.Set(d)
				}
			})
			ui.Calendar(pickerDate).Browse().OnChoose(func(picked time.Time) {
				open.Set(false)
				e, p := elemProps(slot.val.Peek())
				if e == nil {
					return
				}
				f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
				day := normalizedCalendarDay(picked)
				if problem := dateRangeProblem(day, p.text("min"), p.text("max")); problem != "" {
					state.note = problem
					state.resetSeq = r.targetResetSeq(f)
					state.validateSeq = r.scopeValidateSeqOf(f.scope)
					noteSig.Set(problem)
					return
				}
				nextISO := day.Format(dateLayout)
				if _, ok := parseISODate(nextISO); !ok {
					state.note = "Choose a valid date"
					state.resetSeq = r.targetResetSeq(f)
					state.validateSeq = r.scopeValidateSeqOf(f.scope)
					noteSig.Set(state.note)
					return
				}
				state.note = ""
				state.resetSeq = r.targetResetSeq(f)
				state.validateSeq = r.scopeValidateSeqOf(f.scope)
				noteSig.Set("")
				f.set(nextISO)
				r.settle()
				if nextEl, nextP := elemProps(slot.val.Peek()); nextEl != nil {
					syncSelected(words(r.bindScoped(nextEl, nextP, "value", path, at.form, at.formScope).get()))
				} else {
					syncSelected(words(f.get()))
				}
			}).Focus()
		})
	})
	problemRev := r.problemRevision()
	slotMounted := false
	ui.Watch(func() dateSlotSnapshot {
		_ = problemRev.Get()
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return dateSlotSnapshot{}
		}
		f := r.bindScoped(e, p, "value", path, at.form, at.formScope)
		return dateSlotSnapshot{
			raw:         words(f.get()),
			low:         p.text("min"),
			high:        p.text("max"),
			resetSeq:    r.targetResetSeq(f),
			validateSeq: r.scopeValidateSeqOf(f.scope),
		}
	}, func(next, prev dateSlotSnapshot) {
		if !slotMounted {
			slotMounted = true
			return
		}
		syncSelected(next.raw)
		if next != prev {
			state.resetSeq = next.resetSeq
			state.validateSeq = next.validateSeq
			if state.note != "" || noteSig.Peek() != "" {
				state.note = ""
				noteSig.Set("")
			}
		}
	})
}

func (r *Reading) timerSlot(slot *slotState, path, form string, state *componentState) {
	c := ui.Current()
	initEl, initP := elemProps(slot.val.Peek())
	if initEl == nil {
		return
	}
	field := r.bind(initEl, initP, "seconds", path, form)
	left := math.Max(0, math.Round(amount(field.get())))
	state.initTimer(left)
	if left > state.number {
		state.number = left
	}
	if state.timer.sig == nil {
		state.timer.sig = ui.NewSignal(state.timer.running())
	}
	if state.numSig == nil {
		state.numSig = ui.NewSignal(left)
	}
	timerSig := state.timer.sig
	leftSig := state.numSig
	var cancel func()
	stopTimer := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stopTimer)
	var scheduleTick func()
	scheduleTick = func() {
		stopTimer()
		if !state.timer.running() {
			return
		}
		cur := leftSig.Peek()
		if cur <= 0 {
			state.timer.setPhase(timerPaused)
			return
		}
		delay := max(time.Millisecond, time.Second-c.Now().Sub(state.date))
		cancel = c.After(delay, func() {
			cancel = nil
			if !state.timer.running() {
				return
			}
			now := c.Now()
			passed := math.Floor(now.Sub(state.date).Seconds())
			if passed >= 1 {
				next := math.Max(0, leftSig.Peek()-passed)
				state.date = state.date.Add(time.Duration(passed) * time.Second)
				leftSig.Set(next)
				if next == 0 {
					state.timer.setPhase(timerPaused)
				}
				e, p := elemProps(slot.val.Peek())
				if e != nil {
					r.bind(e, p, "seconds", path, form).set(next)
					r.settle()
				}
			}
			if state.timer.running() && leftSig.Peek() > 0 {
				scheduleTick()
			}
		})
	}

	label := initP.text("label")
	ui.Column().Key(path).Style(s.MinWidth(0), s.Gap(8)).Role(ui.RoleGroup).Label(strings.TrimSpace(label + " timer")).Children(func() {
		if label != "" {
			ui.Text(label).Style(s.FontSize(r.fonts.Field), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.MinWidth(0))
		}
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true), s.MinWidth(0)).Children(func() {
			ui.Text(func() string {
				sec := int(leftSig.Get())
				return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
			}).Style(s.Font(portrait.FontMono), s.FontSize(r.fonts.Clock), s.FontWeight(600), s.TextColor(s.Palette.Text), s.NoShrink(true))
			ui.Show(timerSig.Get, func() {
				r.fonts.ButtonWith("Pause", "Pause", portrait.ButtonSpec{Look: portrait.ActionSecondary}).Key("toggle").
					Disabled(func() bool { return leftSig.Get() == 0 }).
					OnClick(func() {
						stopTimer()
						state.timer.setPhase(timerPaused)
					})
			}, func() {
				r.fonts.ButtonWith("Start", "Start", portrait.ButtonSpec{Look: portrait.ActionSecondary}).Key("toggle").
					Disabled(func() bool { return leftSig.Get() == 0 }).
					OnClick(func() {
						if leftSig.Peek() <= 0 {
							return
						}
						state.startTimer(c.Now(), c.Now)
						scheduleTick()
					})
			})
			r.fonts.ButtonWith("Reset", "Reset timer", portrait.ButtonSpec{Look: portrait.ActionSecondary}).Key("reset").
				Disabled(func() bool { return leftSig.Get() == state.number && !timerSig.Get() }).
				OnClick(func() {
					stopTimer()
					state.timer.setPhase(timerPaused)
					leftSig.Set(state.number)
					e, p := elemProps(slot.val.Peek())
					if e != nil {
						r.bind(e, p, "seconds", path, form).set(state.number)
						r.settle()
					}
				})
		})
		r.resetNotice(field)
	})

	ui.Watch(func() float64 {
		e, p := elemProps(slot.val.Get())
		if e == nil {
			return 0
		}
		return math.Max(0, math.Round(amount(r.bind(e, p, "seconds", path, form).get())))
	}, func(v, _ float64) {
		if v > state.number {
			state.number = v
		}
		if leftSig.Peek() != v {
			leftSig.Set(v)
		}
		if v == 0 && state.timer.running() {
			stopTimer()
			state.timer.setPhase(timerPaused)
		}
	})
}

func (r *Reading) flashcardSlot(slot *slotState, path string, depth int, at place, state *componentState) {
	if state.flippedSig == nil {
		state.flippedSig = ui.NewSignal(state.flipped)
	}
	flippedSig := state.flippedSig
	card := ui.Column().Key(path).Style(
		s.MinWidth(0), s.MinHeight(160), s.Padding(20), s.Gap(8),
		s.Radius(portrait.Radii.L), s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.08)),
		s.Background(s.Palette.Surface), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
	).Focusable().Role(ui.RoleButton).Label(func() string {
		_, p := elemProps(slot.val.Get())
		side, other := "front", "back"
		if flippedSig.Get() {
			side, other = other, side
		}
		return strings.TrimSpace(p.text(side) + " Flashcard, " + side + " side. Press to show the " + other + ".")
	})
	if at.row {
		card.Style(s.Grow(1), s.Basis(rowShare))
	}
	inner := at.inner()
	inner.compact, inner.nested = true, true
	inner.pressable = at.pressable + 1
	renderSide := func(side string) {
		ui.Dynamic(func() {
			_, p := elemProps(slot.val.Get())
			if text, ok := p.value(side).(string); ok {
				ui.Text(text).Key(side).Style(s.Font(portrait.FontSans), s.FontSize(r.fonts.Flip), s.FontWeight(600), s.TextColor(s.Palette.Text), s.TextAlign(s.Center), s.MinWidth(0))
			} else {
				var sideSlot *slotState
				if !slot.static {
					sideSlot = r.slots[path+"/"+side]
				}
				ui.Column().Key(side).Style(s.MinWidth(0), s.AlignSelf(s.Stretch)).Children(func() {
					if sideSlot != nil {
						r.spanSlots(sideSlot, depth, inner, func() float32 { return groupGap }, func() bool { return true }, treatment{})
					} else {
						r.stack(p.value(side), path+"/"+side, depth, inner, groupGap, true)
					}
				})
			}
			if side == "front" {
				if hint := p.text("hint"); hint != "" {
					ui.Text(hint).Key("hint").Style(s.FontSize(r.fonts.Label), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MinWidth(0))
				}
			}
		})
	}
	card.Children(func() {
		ui.Show(flippedSig.Get, func() {
			renderSide("back")
		}, func() {
			renderSide("front")
		})
	})
	card.OnClick(func() {
		next := !flippedSig.Peek()
		state.flipped = next
		flippedSig.Set(next)
	})
}

func (r *Reading) celebrationSlot(slot *slotState, state *componentState) {
	c := ui.Current()
	if state.runningSig == nil {
		state.runningSig = ui.NewSignal(false)
	}
	runningSig := state.runningSig
	duration := portrait.Motion.Celebration

	ui.Watch(func() bool {
		_, p := elemProps(slot.val.Get())
		return p.on("when")
	}, func(when, _ bool) {
		turned := when && !state.flipped && state.started
		state.flipped, state.started = when, true
		if c.Preferences().ReduceMotion || !when {
			state.running = false
			if runningSig.Peek() {
				runningSig.Set(false)
			}
			return
		}
		if turned {
			state.running, state.date = true, c.Now()
			runningSig.Set(true)
		}
	})

	ui.Show(runningSig.Get, func() {
		ui.Column().Style(s.Height(0), s.AlignSelf(s.Stretch)).AccessHidden(true).Draw(func(painter *ui.Painter, box ui.Rect) {
			if !state.running || painter.ReduceMotion() {
				state.running = false
				return
			}
			passed := painter.Now().Sub(state.date)
			if passed >= duration {
				state.running = false
				return
			}
			painter.RepaintNext()
			progress := float32(passed) / float32(duration)
			colors := portrait.TokensIn(painter).Reader.Charts
			for i := range 48 {
				seed := float64(i)
				spread := float32(math.Sin(seed*12.9898)*0.5 + 0.5)
				speed := float32(math.Sin(seed*78.233)*0.5+0.5)*0.6 + 0.4
				sway := float32(math.Sin(seed+float64(progress)*8)) * 10
				x := box.X + box.W*spread + sway
				y := box.Y + progress*speed*260 - 20
				painter.Fill(ui.Rect{X: x, Y: y, W: 6, H: 10}, colors[i%len(colors)].Alpha(1-progress), 2)
			}
		})
	})
}
