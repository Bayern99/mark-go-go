package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type MenuItemSpec struct {
	Label, Detail string
	Icon          Icon
	Shortcut      []string
	Danger        bool
	Disabled      bool
}

type MenuBuilder struct {
	parts *ui.MenuParts
}

type MenuSpec struct {
	TopOffset float32
}

type ContextMenuHandle struct {
	popup func(func(*MenuBuilder))
}

var (
	menuPanelBaseStyle = s.Of(s.MinWidth(Form.PopupMenuMin), s.MaxWidth(Form.MenuMax), s.Padding(Form.MenuPad), s.Gap(Form.PopoverGap), s.Radius(Radii.L))
	menuItemBaseStyle  = s.Of(s.Height(Form.MenuRow), s.Padding(0, Form.PadX), s.Gap(Form.Gap), s.Radius(Form.MenuRadius), s.Align(s.Center))
	menuItemColStyle   = s.Of(s.Grow(1), s.MinWidth(0))
	menuTitleBaseStyle = s.Of(Type.UI.Attr(), s.MaxLines(1), s.Ellipsis("…"))
	menuDetailStyle    = s.Of(Type.Meta.Attr(), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Ellipsis("…"))
	menuSectionStyle   = s.Of(s.MinHeight(Form.MenuRow), s.Padding(0, Form.PadX), s.Align(s.Center))
	menuSepBaseStyle   = s.Of(s.Width(s.Fill), s.Height(Hairline), s.Margin(Form.MenuPad, 0))
	menuFooterBase     = s.Of(s.Width(s.Fill), s.Padding(Form.MenuPad, Form.PadX, 0, Form.PadX), s.BorderWidth(Hairline, 0, 0, 0))
)

func OpenContextMenu(target ui.Element, open *ui.Signal[bool]) ContextMenuHandle {
	parts := ui.ContextMenuBase(target, open)
	return ContextMenuHandle{
		popup: func(build func(*MenuBuilder)) {
			parts.Popup(func(panel ui.Element) {
				c := ui.Current()
				panel.Style(menuPanelBaseStyle, popoverPopAttr(), Overlays.Popup.AttrFunc(c.KeyboardInput))
				builder := MenuBuilder{parts: parts}
				build(&builder)
			})
		},
	}
}

func (h ContextMenuHandle) Popup(build func(*MenuBuilder)) {
	if h.popup != nil {
		h.popup(build)
	}
}

func Menu(open *ui.Signal[bool], build func(*MenuBuilder)) ui.Element {
	return MenuWithSpec(open, MenuSpec{}, build)
}

func MenuWithSpec(open *ui.Signal[bool], spec MenuSpec, build func(*MenuBuilder)) ui.Element {
	parts := ui.MenuBase(open)
	place := ui.Placement{Offset: spec.TopOffset}
	parts.Popup(func(panel ui.Element) {
		c := ui.Current()
		panel.Style(menuPanelBaseStyle, popoverPopAttr(), Overlays.Popup.AttrFunc(c.KeyboardInput))
		builder := MenuBuilder{parts: parts}
		build(&builder)
	}, place)
	return parts.Trigger
}

func ContextMenu(target ui.Element, open *ui.Signal[bool], build func(*MenuBuilder)) ui.Element {
	OpenContextMenu(target, open).Popup(build)
	return target
}

func (m *MenuBuilder) Close() {
	if m.parts != nil {
		m.parts.Close()
	}
}

func (m *MenuBuilder) Item(spec MenuItemSpec) ui.Element {
	return m.item(m.parts.Item(), spec, false)
}

func (m *MenuBuilder) Check(spec MenuItemSpec, checked bool) ui.Element {
	return m.item(m.parts.Item().Role(ui.RoleMenuItemCheckBox).Checked(checked), spec, checked)
}

func (m *MenuBuilder) CheckSignal(spec MenuItemSpec, checked *ui.Signal[bool]) ui.Element {
	return m.itemSignal(m.parts.CheckItem(checked), spec, checked.Get)
}

func (m *MenuBuilder) Radio(spec MenuItemSpec, selected bool) ui.Element {
	return m.item(m.parts.Item().Role(ui.RoleMenuItemRadio).Checked(selected), spec, selected)
}

func (m *MenuBuilder) item(item ui.Element, spec MenuItemSpec, checked bool) ui.Element {
	return m.itemSignal(item, spec, func() bool { return checked })
}

func (m *MenuBuilder) itemSignal(item ui.Element, spec MenuItemSpec, checked func() bool) ui.Element {
	ink := s.Palette.Text
	if spec.Danger {
		ink = s.Palette.Danger
	}
	item.Label(spec.Label).Disabled(spec.Disabled).Style(
		menuItemBaseStyle,
		s.TextColor(ink),
		DynamicStyle(func(tok *Tokens) s.Attr {
			return s.Focused(tok.glassCapsuleAttr)
		}),
	)
	item.Children(func() {
		if spec.Icon.Glyph != "" {
			if spec.Danger {
				GlyphWith(spec.Icon, IconSizes.M, GlyphSpec{Color: s.Palette.Danger, Disabled: spec.Disabled}).Style(s.NoShrink(true))
			} else {
				icon := GlyphWith(spec.Icon, IconSizes.M, GlyphSpec{Color: s.Palette.Text, Disabled: spec.Disabled}).Style(s.NoShrink(true))
				icon.Style(s.TextColor(func() s.Color {
					if item.Focused() {
						return s.Palette.Accent
					}
					return s.Palette.Text
				}))
			}
		}
		ui.Column().Style(menuItemColStyle).Children(func() {
			ui.Text(spec.Label).Style(menuTitleBaseStyle, s.TextColor(ink), s.FontWeight(func() s.Weight {
				if item.Focused() {
					return s.Medium
				}
				return s.Regular
			}))
			if spec.Detail != "" {
				ui.Text(spec.Detail).Style(menuDetailStyle)
			}
		})
		if len(spec.Shortcut) != 0 {
			Kbd(spec.Shortcut...).Style(s.NoShrink(true))
		}
		ui.Show(checked, func() {
			Glyph(IconCheck, IconSizes.S, s.Palette.Accent).Style(s.NoShrink(true))
		})
	})
	return item
}

func (m *MenuBuilder) Separator() {
	ui.Box().Style(menuSepBaseStyle, BackgroundStyle(func(t *Tokens) s.Color { return t.Colors.Line })).AccessHidden(true)
}

func (m *MenuBuilder) Section(title string) {
	ui.Row().Style(menuSectionStyle).Children(func() {
		SectionLabel(title)
	})
}

func (m *MenuBuilder) Footer(build func()) {
	ui.Row().Style(menuFooterBase, BorderColorStyle(func(t *Tokens) s.Color { return t.Colors.Line })).Children(build)
}
