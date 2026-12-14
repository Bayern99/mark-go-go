package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type paperFades struct{ edge, side ui.LinearGradient }

var sidebarPaperFades = paperFades{
	edge: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: s.Transparent},
		{Color: white(0.08), At: 0.16},
		{Color: white(0.65), At: 0.37},
		{Color: white(1), At: 0.58},
		{Color: white(0.90), At: 1},
	}},
	side: ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: white(0.10)},
		{Color: white(0.67), At: 0.06},
		{Color: white(1), At: 0.15},
		{Color: white(1), At: 0.85},
		{Color: white(0.67), At: 0.94},
		{Color: white(0.10), At: 1},
	}},
}

var (
	sidebarSceneryFrameStyle = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.AspectRatio(1.5), s.MaxHeight(166), s.ZIndex(-1))
	sidebarSceneryPaperStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill))
)

func sidebarPaperFrame() ui.Element {
	frame := ui.Box().Key("sidebar-scenery").Style(sidebarSceneryFrameStyle).IgnoreInput(true).AccessHidden(true).
		Mask(ui.Mask{Image: sidebarPaperFades.edge})
	var paper ui.Element
	frame.Children(func() {
		paper = ui.Box().Style(sidebarSceneryPaperStyle).Mask(ui.Mask{Image: sidebarPaperFades.side})
	})
	return paper
}

func paperCrop(space Space, width, height, aspect float32) ui.Rect {
	src := ui.Rect{W: width, H: height}
	switch space.Name {
	case DefaultSpace.Name:
		src.Y = height * 0.17
		src.H -= src.Y
		return src
	case "YiWood":
		src.W = width * 0.72
		src.H = min(height*0.75, src.W/aspect)
		src.Y = height*0.75 - src.H
		return src
	case "JiaWood", "DingFire":
		src.W = width * 0.76
	case "BingFire", "GuiWater", "XinMetal", "WoodFire":
		src.W = width * 0.76
		src.X = width - src.W
	}
	src.H = min(height, src.W/aspect)
	src.Y = (height - src.H) * 0.56
	return src
}

func SidebarScenery(space Space, relief *ui.Bitmap, list ui.Element) {
	sidebarPaperFrame().Draw(func(p *ui.Painter, r ui.Rect) {
		rows := list.LayoutBounds()
		overlap := max(0, rows.Y+rows.H-r.Y)
		strength := 1 - overlap/48
		if strength <= 0 || r.W <= 0 || r.H <= overlap || relief == nil {
			return
		}
		opacity := float32(0.88)
		if TokensIn(p).Dark {
			opacity = 0.82
		}
		r.Y += overlap
		r.H -= overlap
		w, h := relief.Size()
		src := paperCrop(space, float32(w), float32(h), r.W/r.H)
		p.ImageRegion(relief, src, r, ui.ImageOptions{Tint: white(strength * opacity)})
	})
}
