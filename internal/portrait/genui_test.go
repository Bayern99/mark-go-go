package portrait_test

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestGenUICardIsASheetOnTheCardRadius(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	g := tok.GenUI
	if g.Card.From != tok.Colors.Paper || g.Card.To != tok.Colors.Paper {
		t.Fatalf("card fill %+v, want paper", g.Card)
	}
	want := tok.Materials.Sheet.Shadows
	if len(g.Card.Shadows) != len(want) || g.Card.Shadows[0] != want[0] || g.Card.Shadows[1] != want[1] {
		t.Fatalf("card shadows %+v, want the sheet's hairline and drop", g.Card.Shadows)
	}
	if g.CardRadius != portrait.Radii.L || g.CardPadding != 12 || g.CardGap != 14 || g.Replacing != tok.Colors.Code {
		t.Fatalf("card radius %v padding %v gap %v replacing %v", g.CardRadius, g.CardPadding, g.CardGap, g.Replacing)
	}
	if g.SkeletonRadius != 8 {
		t.Fatalf("skeleton radius %v, want 8", g.SkeletonRadius)
	}
	if g.StatusDot != 6 || g.BackendCardHeight != 56 {
		t.Fatalf("status dot %v backend card height %v, want 6 and 56", g.StatusDot, g.BackendCardHeight)
	}
	if g.BackendCardBorder != portrait.Hairline || g.SelectionBorder != 1.5 || g.BackendCardSelectedInset != g.SelectionBorder-g.BackendCardBorder {
		t.Fatalf("backend borders %v/%v with selected inset %v do not preserve card geometry", g.BackendCardBorder, g.SelectionBorder, g.BackendCardSelectedInset)
	}
	if g.CommandWidth != 540 || g.CommandMenuWidth != 240 || g.ReadingBottom != 96 || g.NoteRule != 2 {
		t.Fatalf("command width %v menu width %v reading bottom %v note rule %v, want 540, 240, 96 and 2", g.CommandWidth, g.CommandMenuWidth, g.ReadingBottom, g.NoteRule)
	}
	if g.MenuPad != 4 || g.MenuRow != portrait.Sizes.Regular {
		t.Fatalf("options menu pad %v row %v, want 4 and Regular %v", g.MenuPad, g.MenuRow, portrait.Sizes.Regular)
	}
}

func TestGenUICardsEnterStaggeredUpToTheSeventh(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	e := tok.GenUI.Enter
	if e.Duration != 220*time.Millisecond || e.Ease != portrait.Motion.EaseOut || e.Rise != 5 || e.Blur != 2 {
		t.Fatalf("card entry %+v, want 220ms ease-out from 5px down, blurred 2px", e)
	}
	for i, want := range []time.Duration{0, 36, 72, 108, 144, 180, 216, 216, 216} {
		if got := e.Delay(i); got != want*time.Millisecond {
			t.Errorf("delay of card %d = %v, want %vms", i, got, want)
		}
	}
}

func TestGenUIHaloFollowsItsKeyframes(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	h := tok.GenUI.Halo
	if h.Duration != 950*time.Millisecond || h.Ease != portrait.Motion.EaseOut || h.From != 0.32 || h.To != 2.15 || h.Center != (ui.Point{X: 0.86, Y: 0.24}) || h.Inset != 24 {
		t.Fatalf("halo %+v", h)
	}
	wantHaloStops := []ui.GradientStop{
		{Color: style.Transparent, At: 0},
		{Color: style.Transparent, At: 0.24},
		{Color: tok.Colors.Accent.Alpha(0.11), At: 0.38},
		{Color: tok.Colors.Accent.Mix(tok.Colors.Paper, 0.45).Alpha(0.19), At: 0.50},
		{Color: style.Transparent, At: 0.68},
	}
	if h.Fill.Center != h.Center || len(h.Fill.Stops) != len(wantHaloStops) {
		t.Fatalf("halo fill %+v", h.Fill)
	}
	for i, st := range h.Fill.Stops {
		if st != wantHaloStops[i] {
			t.Fatalf("halo stop %d = %+v, want %+v", i, st, wantHaloStops[i])
		}
	}
	frames := h.Opacity()
	want := []ui.Keyframe{{At: 0, Value: 0}, {At: 171 * time.Millisecond, Value: 1}, {At: 950 * time.Millisecond, Value: 0}}
	if len(frames) != len(want) {
		t.Fatalf("halo opacity = %+v", frames)
	}
	for i, f := range frames {
		if f.At != want[i].At || !near(f.Value, want[i].Value) || (i > 0 && f.Ease == nil) {
			t.Errorf("halo opacity frame %d = %+v, want %+v eased", i, f, want[i])
		}
	}
}

func TestShimmerGlintSweepsAcrossOnceAPeriod(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	s := tok.GenUI.Shimmer
	if s.Period != 1300*time.Millisecond || s.Base != tok.Colors.Fill {
		t.Fatalf("shimmer %+v, want 1.3s over fill", s)
	}
	if s.Glint.A < 209 || s.Glint.A > 214 || s.Glint.R < 250 {
		t.Fatalf("glint %+v", s.Glint)
	}
	brightest := func(p float32) float32 {
		g := s.Gradient(p)
		if g.Angle != 90 || len(g.Stops) < 2 || g.Stops[0].At != 0 || g.Stops[len(g.Stops)-1].At != 1 {
			t.Fatalf("gradient at %v = %+v, want stops across the box left to right", p, g)
		}
		at, alpha := float32(-1), s.Base.A
		for _, st := range g.Stops {
			if st.Color.A > alpha {
				at, alpha = st.At, st.Color.A
			}
		}
		return at
	}
	early, mid := brightest(0.2), brightest(0.4)
	if early < 0 || mid < 0 || !(early < mid) {
		t.Fatalf("glint at 20%% = %v, 40%% = %v; want moving right", early, mid)
	}
	if g := s.Gradient(0); g.Stops[0].Color.A <= s.Base.A || g.Stops[len(g.Stops)-1].Color.A > s.Base.A+1 {
		t.Fatalf("at the start the glint's trailing half covers the left: %+v", g.Stops)
	}
}

func TestGenUISourceButtonsRestOnPaperAndWashOnHover(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	g := tok.GenUI
	if g.Source.From != tok.Colors.Paper || len(g.Source.Shadows) != 1 || g.Source.Shadows[0].Spread != 0.5 || g.Source.Shadows[0].Color != tok.Colors.LineStrong {
		t.Fatalf("source button %+v, want paper with a 0.5px line-strong ring", g.Source)
	}
	if g.SourceHover.From != tok.Colors.Code || g.SourceHover.To != tok.Colors.Code || len(g.SourceHover.Shadows) != 1 || g.SourceHover.Shadows[0] != g.Source.Shadows[0] {
		t.Fatalf("hovered source button %+v, want the code wash inside the same ring", g.SourceHover)
	}
	if g.SourcePress.From != tok.Materials.RaisedPress.From || g.SourcePress.To != tok.Materials.RaisedPress.To {
		t.Fatalf("pressed source button %+v, want raised-press", g.SourcePress)
	}
}
