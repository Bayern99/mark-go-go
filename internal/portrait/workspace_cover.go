package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type WorkspacePlate struct {
	space        Space
	full, thumb  *ui.Bitmap
	veil, chrome ui.LinearGradient
}

func NewWorkspacePlate(space Space, dark bool, full, thumb *ui.Bitmap) WorkspacePlate {
	sc := space.In(dark)
	base := sc.Paper.Mix(sc.From, 0.28)
	strength := float32(0.62)
	if dark {
		strength = 0.74
	}
	return WorkspacePlate{
		space: space, full: full, thumb: thumb,
		veil: ui.LinearGradient{Angle: 98, Stops: []ui.GradientStop{
			{Color: base.Alpha(strength)},
			{At: .30, Color: base.Alpha(strength * .74)},
			{At: .56, Color: base.Alpha(strength * .33)},
			{At: .83, Color: s.Transparent},
		}},
		chrome: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: base.Alpha(.58)},
			{At: .18, Color: base.Alpha(.13)},
			{At: .62, Color: s.Transparent},
		}},
	}
}

func (art WorkspacePlate) Paint(p *ui.Painter, r ui.Rect) *ui.Bitmap {
	if r.W <= 0 || r.H <= 0 {
		return nil
	}
	image := art.full
	if image == nil {
		image = art.thumb
	} else if art.thumb != nil {
		w, h := image.Size()
		if 2*r.W*p.Scale() <= float32(w) && 2*r.H*p.Scale() <= float32(h) {
			image = art.thumb
		}
	}
	if image == nil {
		return nil
	}
	w, h := image.Size()
	scale := max(r.W/float32(w), r.H/float32(h))
	src := ui.Rect{W: r.W / scale, H: r.H / scale}
	src.X = (float32(w) - src.W) * art.space.WelcomeFocalX()
	src.Y = (float32(h) - src.H) * art.space.FocalY
	p.ImageRegion(image, src, r, ui.ImageOptions{})
	p.FillGradient(r, art.veil, 0)
	p.FillGradient(r, art.chrome, 0)
	return image
}

func WorkspaceType(width, height float32) (title, lede TypeStyle) {
	title, lede = Shell.WelcomeTitle, Shell.WelcomeSubtitle
	scale := min(1, max(.68, min(width/910, height/640)))
	title.Size *= scale
	title.Leading *= scale
	title.Tracking *= scale
	lede.Size *= max(.84, scale)
	lede.Leading *= max(.84, scale)
	return
}
