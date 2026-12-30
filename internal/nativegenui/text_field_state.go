package nativegenui

import (
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/egoist/mygo/ui"
)

type textFieldMount struct {
	key     string
	textSig *ui.Signal[string]
}

func inputTypeKey(p props) string {
	if p.text("type") == "number" {
		return "number"
	}
	return "text"
}

func claimTextFieldMount(state *componentState, key, initialText string) (*textFieldMount, *ui.Signal[string]) {
	prev := state.textMount
	var mount *textFieldMount
	if prev != nil && prev.key == key && state.textSig != nil && state.textSig == prev.textSig && (state.editing || state.textSig.Peek() == initialText) {
		mount = &textFieldMount{key: key, textSig: state.textSig}
		if !state.editing {
			state.text, state.shown = initialText, initialText
		}
	} else {
		state.editing = false
		state.text, state.shown = initialText, initialText
		sig := ui.NewSignal(initialText)
		state.textSig = sig
		mount = &textFieldMount{key: key, textSig: sig}
	}
	state.textMount = mount
	return mount, mount.textSig
}

func isCurrentTextFieldMount(state *componentState, mount *textFieldMount) bool {
	return state.textMount == mount
}

func releaseTextFieldMount(state *componentState, mount *textFieldMount) {
	if state.textMount == mount {
		state.textMount = nil
		state.editing = false
	}
}

func fieldAccessName(label, fallback string, required bool) string {
	name := label
	if name == "" {
		name = fallback
	}
	if required {
		name += ", required"
	}
	return name
}

func textAreaRows(p props) int {
	rows, ok := p.number("rows")
	if !ok || rows < 2 {
		return 4
	}
	return min(int(rows), 20)
}

type slotTextValue struct {
	valid bool
	text  string
}

func (r *Reading) slotMatchingElement(slot *slotState, expectedKind string) (*openuilang.Element, props, bool) {
	e, p := elemProps(slot.val.Get())
	if e == nil || slotKindOf(e) != expectedKind {
		return nil, props{}, false
	}
	return e, p, true
}

func (r *Reading) peekMatchingElement(slot *slotState, expectedKind string) (*openuilang.Element, props, bool) {
	e, p := elemProps(slot.val.Peek())
	if e == nil || slotKindOf(e) != expectedKind {
		return nil, props{}, false
	}
	return e, p, true
}

type textFieldMeta struct {
	label       *ui.Memo[string]
	placeholder *ui.Memo[string]
	required    *ui.Memo[bool]
	accessName  *ui.Memo[string]
}

func (r *Reading) newTextFieldMeta(slot *slotState, expectedKind, path, form, formScope string, initP props, initRequired bool) textFieldMeta {
	lastLabel := initP.text("label")
	label := ui.NewMemo(func() string {
		if _, p, ok := r.slotMatchingElement(slot, expectedKind); ok {
			lastLabel = p.text("label")
		}
		return lastLabel
	})
	lastPlaceholder := initP.text("placeholder")
	placeholder := ui.NewMemo(func() string {
		if _, p, ok := r.slotMatchingElement(slot, expectedKind); ok {
			lastPlaceholder = p.text("placeholder")
		}
		return lastPlaceholder
	})
	lastRequired := initRequired
	required := ui.NewMemo(func() bool {
		if e, p, ok := r.slotMatchingElement(slot, expectedKind); ok {
			lastRequired = r.bindScoped(e, p, "value", path, form, formScope).required(p.value("rules"))
		}
		return lastRequired
	})
	accessName := ui.NewMemo(func() string {
		return fieldAccessName(label.Get(), placeholder.Get(), required.Get())
	})
	return textFieldMeta{label: label, placeholder: placeholder, required: required, accessName: accessName}
}
