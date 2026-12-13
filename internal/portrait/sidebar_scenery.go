package portrait

import "github.com/egoist/mygo/ui"

type paperFades struct{ edge, side ui.LinearGradient }

func newPaperFades() paperFades {
	return paperFades{edge: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.Transparent},
		{Color: white(0.08), At: 0.16},
		{Color: white(0.65), At: 0.37},
		{Color: white(1), At: 0.58},
		{Color: white(0.90), At: 1},
	}}, side: ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: white(0.10)},
		{Color: white(0.67), At: 0.06},
		{Color: white(1), At: 0.15},
		{Color: white(1), At: 0.85},
		{Color: white(0.67), At: 0.94},
		{Color: white(0.10), At: 1},
	}}}
}

func sidebarPaperFrame(c *ui.Context) ui.Element {
	frame := ui.Box(c.Key("sidebar-scenery")).Absolute().Left(0).Right(0).Bottom(0).AspectRatio(1.5).MaxHeight(166).
		IgnoreInput(true).AccessHidden(true).ZIndex(-1)
	fades := ui.Local(frame, "paper fades", newPaperFades)
	frame.MaskLinearGradient(fades.edge)
	var paper ui.Element
	frame.Children(func() {
		paper = ui.Box(c).Fill().MaskLinearGradient(fades.side)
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

func SidebarScenery(c *ui.Context, space Space, relief *ui.Bitmap, list ui.Element) {
	opacity := float32(0.88)
	if IsDark() {
		opacity = 0.82
	}
	sidebarPaperFrame(c).Draw(func(p *ui.Painter, r ui.Rect) {
		rows := list.LayoutBounds()
		overlap := max(0, rows.Y+rows.H-r.Y)
		strength := 1 - overlap/48
		if strength <= 0 || r.W <= 0 || r.H <= overlap || relief == nil {
			return
		}
		r.Y += overlap
		r.H -= overlap
		w, h := relief.Size()
		src := paperCrop(space, float32(w), float32(h), r.W/r.H)
		p.ImageRegion(relief, src, r, ui.ImageOptions{Tint: white(strength * opacity)})
	})
}
