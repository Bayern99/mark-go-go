package portrait

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type CardMotion struct {
	Duration, Stagger time.Duration
	MaxStagger        int
	Rise, Blur        float32
	Ease              CubicBezier
}

func (m CardMotion) Delay(i int) time.Duration {
	return time.Duration(min(max(i, 0), m.MaxStagger)) * m.Stagger
}

type Halo struct {
	Duration time.Duration
	Ease     CubicBezier
	From, To float32
	Center   ui.Point
	Inset    float32
	Fill     ui.RadialGradient
}

func (h Halo) Opacity() []ui.Keyframe {
	e := h.Ease.Easing()
	return []ui.Keyframe{{At: 0, Value: 0}, {At: h.Duration * 18 / 100, Value: 1, Ease: e}, {At: h.Duration, Value: 0, Ease: e}}
}

type GenUITokens struct {
	Card                             Surface
	CardRadius, CardPadding          float32
	CardGap, SkeletonRadius          float32
	StatusDot, BackendCardHeight     float32
	BackendCardBorder                float32
	SelectionBorder                  float32
	BackendCardSelectedInset         float32
	CommandWidth, CommandMenuWidth   float32
	ReadingBottom                    float32
	NoteRule                         float32
	MenuPad, MenuRow                 float32
	Replacing                        ui.Color
	Enter                            CardMotion
	Shimmer                          Shimmer
	Halo                             Halo
	Source, SourceHover, SourcePress Surface
}

var GenUI GenUITokens

func genUIFor(p Palette, materials MaterialSet, shimmer Skeleton) GenUITokens {
	return GenUITokens{
		Card:                     materials.Sheet,
		CardRadius:               Radii.L,
		CardPadding:              12,
		CardGap:                  14,
		SkeletonRadius:           8,
		StatusDot:                6,
		BackendCardHeight:        56,
		BackendCardBorder:        Editor.Hairline,
		SelectionBorder:          1.5,
		BackendCardSelectedInset: 1.5 - Editor.Hairline,
		CommandWidth:             540,
		CommandMenuWidth:         240,
		ReadingBottom:            96,
		NoteRule:                 2,
		MenuPad:                  4,
		MenuRow:                  Sizes.Regular,
		Replacing:                p.Code,
		Enter:                    CardMotion{Duration: 220 * time.Millisecond, Stagger: 36 * time.Millisecond, MaxStagger: 6, Rise: 5, Blur: 2, Ease: Motion.EaseOut},
		Shimmer:                  shimmer,
		Halo: Halo{Duration: 950 * time.Millisecond, Ease: Motion.EaseOut, From: 0.32, To: 2.15, Center: ui.Point{X: 0.86, Y: 0.24}, Inset: 24,
			Fill: ui.RadialGradient{Center: ui.Point{X: 0.86, Y: 0.24}, Stops: []ui.GradientStop{
				{Color: ui.Transparent, At: 0}, {Color: ui.Transparent, At: 0.24},
				{Color: p.Accent.Alpha(0.11), At: 0.38},
				{Color: p.Accent.Mix(p.Paper, 0.45).Alpha(0.19), At: 0.50},
				{Color: ui.Transparent, At: 0.68}}}},
		Source:      Surface{From: p.Paper, To: p.Paper, Shadows: Shadows{out(0, 0, 0, 0.5, p.LineStrong)}},
		SourceHover: Surface{From: p.Code, To: p.Code, Shadows: Shadows{out(0, 0, 0, 0.5, p.LineStrong)}},
		SourcePress: Surface{From: materials.RaisedPress.From, To: materials.RaisedPress.To, Shadows: Shadows{out(0, 0, 0, 0.5, p.LineStrong)}},
	}
}
