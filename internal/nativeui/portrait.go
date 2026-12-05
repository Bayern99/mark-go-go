package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const (
	collapsible        float32 = 0
	scrollContentInset float32 = 3
)

func panel(c *ui.Context, docked bool) ui.Element {
	e := ui.Column(c).Fill().Padding(portrait.Shell.PageInset).Gap(6).Radius(portrait.Shell.PageRadius).Clip()
	if docked {
		e.Padding(hairlineHeight, portrait.Shell.PageInset, portrait.Shell.PageInset, portrait.Shell.PageInset)
		portrait.Materials.Page.Apply(e)
	}
	return e
}

func paperPage(c *ui.Context) ui.Element {
	return portrait.Materials.Page.Apply(ui.Column(c).Fill().MinWidth(0).Radius(portrait.Shell.PageRadius).Clip())
}

const scrollEdgeFade float32 = 0.02

func applyScrollEdgeMask(el ui.Element, angle float32, scroll *ui.ScrollState) ui.Element {
	if scroll != nil && (scroll.Y > 1 || scroll.MaxY-scroll.Y > 1) {
		el.MaskLinearGradient(scrollEdgeMask(angle, scroll))
	}
	return el
}

func scrollEdgeMask(angle float32, scroll *ui.ScrollState) ui.LinearGradient {
	top, bottom := float32(0), float32(1)
	if scroll != nil {
		if scroll.Y > 1 {
			top = scrollEdgeFade
		}
		if scroll.MaxY-scroll.Y > 1 {
			bottom = 1 - scrollEdgeFade
		}
	}
	return ui.LinearGradient{Angle: angle, Stops: []ui.GradientStop{
		{Color: ui.Transparent, At: 0},
		{Color: portrait.Colors.Paper, At: top},
		{Color: portrait.Colors.Paper, At: bottom},
		{Color: ui.Transparent, At: 1},
	}}
}
