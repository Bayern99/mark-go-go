package portrait

import "github.com/egoist/mygo/ui"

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
	Align         ui.Align
	Top           float32
	Role          ui.Role
}

func DialogShell(c *ui.Context, key string, open *bool, spec DialogSpec, build func()) ui.Element {
	if !*open {
		return ui.Element{}
	}
	windowWidth, windowHeight := c.Size()
	if spec.Width == 0 {
		spec.Width = Form.DialogWidth
	}
	if spec.Radius == 0 {
		spec.Radius = Radii.L
	}
	if spec.Margin == 0 {
		spec.Margin = Form.DialogPad + 4
	}
	if spec.Role == ui.RoleAuto {
		spec.Role = ui.RoleDialog
	}
	applyScrim := func(e ui.Element) {
		if spec.Nested {
			e.Background(Colors.Scrim)
		} else if spec.Glass {
			Materials.Backdrop.Apply(e)
		} else if spec.PlainScrim {
			e.Background(Colors.Scrim)
		} else {
			e.Background(Colors.ModalScrim)
		}
	}
	if spec.Drawer {
		ui.Overlay(c, func() {
			scrim := ui.Box(c.Key(key + " scrim")).Absolute().Left(0).Top(0).Right(0).Bottom(0).IgnoreInput(true).AccessHidden(true)
			applyScrim(scrim)
			if !spec.Instant {
				scrim.Transition(Overlays.Scrim.Transition(c, spec.Keyboard))
			}
		})
	}
	return ui.DialogBase(c.Key(key), open, func(back, panel ui.Element) {
		if !spec.Drawer {
			applyScrim(back)
		}
		back.AlignItems(ui.Center).Justify(ui.Center)
		if spec.Drawer {
			back.AlignItems(ui.Start).Justify(ui.Start)
			back.TransformOrigin(spec.OriginX, 0.5).Transition(spec.DrawerMotion.Transition(c, spec.Keyboard))
			panel.Absolute().Top(spec.Top)
			if spec.DrawerRight {
				panel.Right(spec.Margin)
			} else {
				panel.Left(spec.Margin)
			}
		}
		if spec.Align == ui.End {
			back.Justify(ui.End)
		}
		if spec.Top > 0 && !spec.Drawer {
			back.Justify(ui.Start)
			panel.Margin(spec.Top, 0, 0, 0)
		}
		panel.Width(min(spec.Width, max(0, windowWidth-2*spec.Margin))).
			Radius(spec.Radius).Clip().Role(spec.Role).Label(spec.Label).
			TransformOrigin(0.5, 0.5)
		if !spec.Drawer && !spec.Instant {
			back.Transition(Overlays.Scrim.Transition(c, spec.Keyboard || !spec.Pointer && c.KeyboardInput()))
		}
		if spec.Height != 0 {
			panel.Height(min(spec.Height, max(0, windowHeight-2*spec.Margin)))
		}
		Materials.Pop.Apply(panel)
		panel.Children(build)
	})
}
