package portrait

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Skeleton struct {
	Period      time.Duration
	Base, Glint s.Color
}

type Shimmer = Skeleton

const SkeletonPeriod = 1300 * time.Millisecond

func skeletonFor(p Palette, dark bool) Skeleton {
	glint := s.RGBA(253, 253, 253, 0.828)
	if dark {
		glint = white(0.07)
	}
	return Skeleton{Period: SkeletonPeriod, Base: p.Fill, Glint: glint}
}

const (
	shimmerTile          = 2.4
	shimmerPeak          = 0.46 * shimmerTile
	shimmerStartPosition = 1.0
	shimmerEndPosition   = -1.4
)

func premultipliedMix(a, b s.Color, t float32) s.Color {
	aa, ba := float32(a.A)/255, float32(b.A)/255
	alpha := aa*(1-t) + ba*t
	if alpha == 0 {
		return s.Transparent
	}
	ch := func(x, y uint8) uint8 {
		return uint8((float32(x)*aa*(1-t)+float32(y)*ba*t)/alpha + 0.5)
	}
	return s.RGBA(ch(a.R, b.R), ch(a.G, b.G), ch(a.B, b.B), alpha)
}

func (sk Skeleton) Gradient(progress float32) ui.LinearGradient {
	pos := shimmerStartPosition + (shimmerEndPosition-shimmerStartPosition)*progress
	left := -(shimmerTile - 1) * pos
	var centers []float32
	for k := -1; k <= 1; k++ {
		c := left + shimmerPeak + float32(k)*shimmerTile
		if c+shimmerPeak > 0 && c-shimmerPeak < 1 {
			centers = append(centers, c)
		}
	}
	at := func(x float32) s.Color {
		for _, c := range centers {
			if d := float32(math.Abs(float64(x - c))); d < shimmerPeak {
				return premultipliedMix(sk.Glint, sk.Base, d/shimmerPeak)
			}
		}
		return sk.Base
	}
	stops := []ui.GradientStop{{Color: at(0), At: 0}}
	for _, c := range centers {
		for _, x := range []float32{c - shimmerPeak, c, c + shimmerPeak} {
			if x > 0 && x < 1 {
				stops = append(stops, ui.GradientStop{Color: at(x), At: x})
			}
		}
	}
	stops = append(stops, ui.GradientStop{Color: at(1), At: 1})
	return ui.LinearGradient{Angle: 90, Stops: stops}
}

func (sk Skeleton) Apply(e ui.Element) ui.Element {
	c := ui.Current()
	loop := ui.Loop(sk.Period, ui.Linear)
	return e.Style(s.Dynamic(func() s.Attr {
		if !loopsFor(c) {
			return s.Of(ui.GradientFill(nil), s.Background(sk.Base))
		}
		return ui.GradientFill(sk.Gradient(loop.Get()))
	}))
}

func (sk Skeleton) View(label string) ui.Element {
	e := ui.Box().Key("skeleton:"+label).Style(s.Height(Sizes.Regular), s.Radius(Radii.M)).
		Role(ui.RoleProgress).Label(label)
	return sk.Apply(e)
}

func SkeletonView(label string) ui.Element {
	c := ui.Current()
	loop := ui.Loop(SkeletonPeriod, ui.Linear)
	return ui.Box().Key("skeleton:"+label).
		Style(s.Height(Sizes.Regular), s.Radius(Radii.M), s.Dynamic(func() s.Attr {
			sk := TokensOf(c).Skeleton
			if !loopsFor(c) {
				return s.Of(ui.GradientFill(nil), s.Background(sk.Base))
			}
			return ui.GradientFill(sk.Gradient(loop.Get()))
		})).
		Role(ui.RoleProgress).Label(label)
}
