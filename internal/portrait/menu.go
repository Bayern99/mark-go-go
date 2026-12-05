package portrait

import "github.com/egoist/mygo/ui"

type MenuItemSpec struct {
	Label, Detail string
	Icon          Icon
	Shortcut      []string
	Danger        bool
	Disabled      bool
}

type MenuBuilder struct {
	c     *ui.Context
	parts ui.MenuParts
}

type MenuSpec struct {
	TopOffset float32
}

type ContextMenuHandle struct {
	c     *ui.Context
	parts ui.MenuParts
}

func OpenContextMenu(c *ui.Context, target ui.Element, open *bool) (ContextMenuHandle, bool) {
	parts := ui.ContextMenuBase(c, target, open)
	if !parts.Open() {
		return ContextMenuHandle{}, false
	}
	return ContextMenuHandle{c: c, parts: parts}, true
}

func (h ContextMenuHandle) Popup(build func(*MenuBuilder)) {
	h.parts.Popup(func(panel ui.Element) {
		panel.MinWidth(Form.PopupMenuMin).MaxWidth(Form.MenuMax).Padding(Form.MenuPad).Gap(Form.PopoverGap).Radius(Radii.L)
		Materials.Pop.Apply(panel)
		panel.Transition(Overlays.Popup.Transition(h.c, h.c.KeyboardInput()))
		builder := MenuBuilder{c: h.c, parts: h.parts}
		build(&builder)
	})
}

func Menu(c *ui.Context, open *bool, build func(*MenuBuilder)) ui.Element {
	return MenuWithSpec(c, open, MenuSpec{}, build)
}

func MenuWithSpec(c *ui.Context, open *bool, spec MenuSpec, build func(*MenuBuilder)) ui.Element {
	parts := ui.MenuBase(c, open)
	if !parts.Open() {
		return parts.Trigger
	}
	parts.Popup(func(panel ui.Element) {
		if spec.TopOffset != 0 {
			panel.Margin(spec.TopOffset, 0, 0, 0)
		}
		panel.MinWidth(Form.PopupMenuMin).MaxWidth(Form.MenuMax).Padding(Form.MenuPad).Gap(Form.PopoverGap).Radius(Radii.L)
		Materials.Pop.Apply(panel)
		panel.AttachedOrigin().Transition(Overlays.Popup.Transition(c, c.KeyboardInput()))
		builder := MenuBuilder{c: c, parts: parts}
		build(&builder)
	})
	return parts.Trigger
}

func ContextMenu(c *ui.Context, target ui.Element, open *bool, build func(*MenuBuilder)) ui.Element {
	if h, ok := OpenContextMenu(c, target, open); ok {
		h.Popup(build)
	}
	return target
}

func (m *MenuBuilder) Item(spec MenuItemSpec) ui.Element {
	return m.item(m.parts.Item(), spec, false)
}

func (m *MenuBuilder) Check(spec MenuItemSpec, checked bool) ui.Element {
	return m.item(m.parts.CheckItem(checked), spec, checked)
}

func (m *MenuBuilder) Radio(spec MenuItemSpec, selected bool) ui.Element {
	return m.item(m.parts.RadioItem(selected), spec, selected)
}

func (m *MenuBuilder) item(item ui.Element, spec MenuItemSpec, checked bool) ui.Element {
	ink := Colors.Ink
	if spec.Danger {
		ink = Colors.Danger
	}
	item.Label(spec.Label).Height(Form.MenuRow).Padding(0, Form.PadX).Gap(Form.Gap).Radius(Form.MenuRadius).
		AlignItems(ui.Center).Disabled(spec.Disabled)
	highlighted := item.Highlighted()
	iconInk := ink
	if highlighted {
		Materials.GlassCapsule.Apply(item)
		if !spec.Danger {
			iconInk = Colors.Accent
		}
	}
	c := m.c
	item.Children(func() {
		if spec.Icon.Glyph != "" {
			GlyphWith(c, spec.Icon, IconSizes.M, GlyphSpec{Color: iconInk, Disabled: spec.Disabled}).Shrink(0)
		}
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			title := Type.UI.Apply(ui.Text(c, spec.Label)).TextColor(ink).MaxLines(1).Ellipsis("…")
			if highlighted {
				title.FontWeight(500)
			}
			if spec.Detail != "" {
				Type.Meta.Apply(ui.Text(c, spec.Detail)).TextColor(Colors.Ink3).MaxLines(1).Ellipsis("…")
			}
		})
		if len(spec.Shortcut) != 0 {
			Kbd(c, spec.Shortcut...).Shrink(0)
		}
		if checked {
			Glyph(c, IconCheck, IconSizes.S, Colors.Accent).Shrink(0)
		}
	})
	return item
}

func (m *MenuBuilder) Separator() {
	ui.Box(m.c).FillWidth().Height(Editor.Hairline).Margin(Form.MenuPad, 0).Background(Colors.Line).AccessHidden(true)
}

func (m *MenuBuilder) Section(title string) {
	ui.Row(m.c).MinHeight(Form.MenuRow).Padding(0, Form.PadX).AlignItems(ui.Center).Children(func() {
		SectionLabel(m.c, title)
	})
}

func (m *MenuBuilder) Footer(build func()) {
	ui.Row(m.c).FillWidth().Padding(Form.MenuPad, Form.PadX, 0, Form.PadX).BorderWidth(Editor.Hairline, 0, 0, 0).BorderColor(Colors.Line).Children(build)
}
