package portrait

import (
	"time"

	s "github.com/egoist/mygo/style"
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

type GenUILayout struct {
	CardRadius, CardPadding        float32
	CardGap, SkeletonRadius        float32
	StatusDot, BackendCardHeight   float32
	BackendCardBorder              float32
	SelectionBorder                float32
	BackendCardSelectedInset       float32
	CommandWidth, CommandMenuWidth float32
	ReadingBottom                  float32
	NoteRule                       float32
	MenuPad, MenuRow               float32
	Enter                          CardMotion
}

var GenUI = GenUILayout{
	CardRadius:               Radii.L,
	CardPadding:              12,
	CardGap:                  14,
	SkeletonRadius:           8,
	StatusDot:                6,
	BackendCardHeight:        56,
	BackendCardBorder:        Hairline,
	SelectionBorder:          1.5,
	BackendCardSelectedInset: 1.5 - Hairline,
	CommandWidth:             540,
	CommandMenuWidth:         240,
	ReadingBottom:            96,
	NoteRule:                 2,
	MenuPad:                  4,
	MenuRow:                  Sizes.Regular,
	Enter:                    CardMotion{Duration: 220 * time.Millisecond, Stagger: 36 * time.Millisecond, MaxStagger: 6, Rise: 5, Blur: 2, Ease: Motion.EaseOut},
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
	Replacing                        s.Color
	Enter                            CardMotion
	Shimmer                          Shimmer
	Halo                             Halo
	Source, SourceHover, SourcePress Surface
}

func genUIFor(p Palette, materials MaterialSet, shimmer Skeleton) GenUITokens {
	return GenUITokens{
		Card:                     materials.Sheet,
		CardRadius:               GenUI.CardRadius,
		CardPadding:              GenUI.CardPadding,
		CardGap:                  GenUI.CardGap,
		SkeletonRadius:           GenUI.SkeletonRadius,
		StatusDot:                GenUI.StatusDot,
		BackendCardHeight:        GenUI.BackendCardHeight,
		BackendCardBorder:        GenUI.BackendCardBorder,
		SelectionBorder:          GenUI.SelectionBorder,
		BackendCardSelectedInset: GenUI.BackendCardSelectedInset,
		CommandWidth:             GenUI.CommandWidth,
		CommandMenuWidth:         GenUI.CommandMenuWidth,
		ReadingBottom:            GenUI.ReadingBottom,
		NoteRule:                 GenUI.NoteRule,
		MenuPad:                  GenUI.MenuPad,
		MenuRow:                  GenUI.MenuRow,
		Replacing:                p.Code,
		Enter:                    GenUI.Enter,
		Shimmer:                  shimmer,
		Halo: Halo{Duration: 950 * time.Millisecond, Ease: Motion.EaseOut, From: 0.32, To: 2.15, Center: ui.Point{X: 0.86, Y: 0.24}, Inset: 24,
			Fill: ui.RadialGradient{Center: ui.Point{X: 0.86, Y: 0.24}, Stops: []ui.GradientStop{
				{Color: s.Transparent, At: 0}, {Color: s.Transparent, At: 0.24},
				{Color: p.Accent.Alpha(0.11), At: 0.38},
				{Color: p.Accent.Mix(p.Paper, 0.45).Alpha(0.19), At: 0.50},
				{Color: s.Transparent, At: 0.68}}}},
		Source:      Surface{From: p.Paper, To: p.Paper, Shadows: Shadows{out(0, 0, 0, 0.5, p.LineStrong)}},
		SourceHover: Surface{From: p.Code, To: p.Code, Shadows: Shadows{out(0, 0, 0, 0.5, p.LineStrong)}},
		SourcePress: Surface{From: materials.RaisedPress.From, To: materials.RaisedPress.To, Shadows: Shadows{out(0, 0, 0, 0.5, p.LineStrong)}},
	}
}
