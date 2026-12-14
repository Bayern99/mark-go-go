package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type DialogSpec struct {
	Label         string
	Width, Height float32
	Margin        float32
	Radius        float32
	Glass         bool
	PlainScrim    bool
	Nested        bool
	Instant       bool
	Drawer        bool
	DrawerRight   bool
	DrawerMotion  OverlayMotion
	Keyboard      bool
	Pointer       bool
	OriginX       float32
	Align         s.Alignment
	Top           float32
	Role          ui.AccessRole
	OnPanel       func(ui.Element)
}

var (
	dialogScrimPosStyle = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
	dialogCenterStyle   = s.Of(s.Align(s.Center), s.Justify(s.Center))
	dialogDrawerBack    = s.Of(s.Align(s.Start), s.Justify(s.Start))
)

func DialogShell(key string, open *ui.Signal[bool], spec DialogSpec, build func()) {
	c := ui.Current()
	winSize := c.Size()
	if spec.Width == 0 {
		spec.Width = Form.DialogWidth
	}
	if spec.Radius == 0 {
		spec.Radius = Radii.L
	}
	if spec.Margin == 0 {
		spec.Margin = Form.DialogPad + 4
	}
	applyScrim := func(e ui.Element) {
		switch {
		case spec.Nested || spec.PlainScrim:
			e.Style(BackgroundStyle(func(t *Tokens) s.Color { return t.Colors.Scrim }))
		case spec.Glass:
			ApplyGlass(e, func(t *Tokens) Glass { return t.Materials.Backdrop })
		default:
			e.Style(BackgroundStyle(func(t *Tokens) s.Color { return t.Colors.ModalScrim }))
		}
	}
	if spec.Drawer {
		ui.Show(open, func() {
			ui.Overlay(func() {
				scrim := ui.Box().Key(key + " scrim").Style(dialogScrimPosStyle).IgnoreInput(true).AccessHidden(true)
				applyScrim(scrim)
				if !spec.Instant {
					scrim.Style(Overlays.Scrim.Attr(spec.Keyboard))
				}
			})
		})
	}
	ui.DialogBase(open, func(back, panel ui.Element) {
		panel.Key(key)
		if !spec.Drawer {
			applyScrim(back)
		}
		back.Style(dialogCenterStyle)
		if spec.Drawer {
			back.Style(dialogDrawerBack, s.Origin(spec.OriginX, 0.5), spec.DrawerMotion.Attr(spec.Keyboard))
			panel.Style(s.Position(s.Absolute), s.Top(spec.Top))
			if spec.DrawerRight {
				panel.Style(s.Right(spec.Margin))
			} else {
				panel.Style(s.Left(spec.Margin))
			}
		}
		if spec.Align == s.End {
			back.Style(s.Justify(s.End))
		}
		if spec.Top > 0 && !spec.Drawer {
			back.Style(s.Justify(s.Start))
			panel.Style(s.Margin(spec.Top, 0, 0, 0))
		}
		panel.Style(
			s.Width(func() s.Length { return s.Px(min(spec.Width, max(0, winSize.Get().Width-2*spec.Margin))) }),
			s.Radius(spec.Radius),
			s.Overflow(s.Clip),
			s.Origin(0.5, 0.5),
			popoverPopAttr(),
		).Label(spec.Label)
		if spec.Role != 0 {
			panel.Role(spec.Role)
		} else {
			panel.Role(ui.RoleDialog)
		}
		if !spec.Drawer && !spec.Instant {
			back.Style(Overlays.Scrim.AttrFunc(func() bool {
				return spec.Keyboard || !spec.Pointer && c.KeyboardInput()
			}))
		}
		if spec.Height != 0 {
			panel.Style(s.Height(func() s.Length { return s.Px(min(spec.Height, max(0, winSize.Get().Height-2*spec.Margin))) }))
		}
		if spec.OnPanel != nil {
			spec.OnPanel(panel)
		}
		panel.Children(build)
	})
}
