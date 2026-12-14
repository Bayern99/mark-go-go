package portrait_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestScrollEdgeMaskXShowsOnlyTheOverflowingSide(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	if _, ok := portrait.ScrollEdgeMaskX(tok, nil, true); ok {
		t.Fatal("nil scroll state should not show left mask")
	}
	if _, ok := portrait.ScrollEdgeMaskX(tok, nil, false); ok {
		t.Fatal("nil scroll state should not show right mask")
	}
	unlaid := ui.NewScrollState()
	if _, ok := portrait.ScrollEdgeMaskX(tok, unlaid, true); ok {
		t.Fatal("unlaid scroll state should not show left mask")
	}
	if _, ok := portrait.ScrollEdgeMaskX(tok, unlaid, false); ok {
		t.Fatal("unlaid scroll state should not show right mask")
	}

	childWidth := ui.NewSignal[float32](80)
	state := ui.NewScrollState()
	tt := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Box().Style(s.Width(100), s.Height(20), s.Overflow(s.ScrollX)).TrackScroll(state).Children(func() {
			ui.Box().Style(s.Height(20), s.Dynamic(func() s.Attr { return s.Width(childWidth.Get()) }))
		})
	}, 120, 40)
	tt.Frame()

	assertSides := func(name string, wantLeft, wantRight bool) {
		t.Helper()
		left, gotLeft := portrait.ScrollEdgeMaskX(tok, state, true)
		right, gotRight := portrait.ScrollEdgeMaskX(tok, state, false)
		if gotLeft != wantLeft || gotRight != wantRight {
			t.Fatalf("%s: left / right visibility = %v / %v, want %v / %v (x=%v maxX=%v)", name, gotLeft, gotRight, wantLeft, wantRight, state.X(), state.MaxX())
		}
		if gotLeft && (left.Angle != 90 || left.From != tok.Colors.Paper || left.To != s.Transparent) {
			t.Errorf("%s: left fade = %+v, want paper fading rightward to transparent", name, left)
		}
		if gotRight && (right.Angle != 90 || right.From != s.Transparent || right.To != tok.Colors.Paper) {
			t.Errorf("%s: right fade = %+v, want transparent fading rightward to paper", name, right)
		}
	}

	assertSides("no overflow", false, false)

	childWidth.Set(300)
	tt.Frame()
	assertSides("overflow at start", false, true)

	state.ScrollTo(40, 0)
	tt.Frame()
	assertSides("overflow on both sides", true, true)

	state.ScrollTo(200, 0)
	tt.Frame()
	assertSides("end", true, false)

	uitest.AssertReactiveClean(t, tt)
}
