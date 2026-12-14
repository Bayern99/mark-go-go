package portrait_test

import (
	"image"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestChangesAnimateUnlessReducedMotionOrKeyboard(t *testing.T) {
	for _, tc := range []struct {
		name           string
		reduce         bool
		keyboard       bool
		animates, loop bool
	}{
		{"pointer", false, false, true, true},
		{"keyboard", false, true, false, true},
		{"reduced motion", true, false, false, false},
		{"reduced motion and keyboard", true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var animates, loops bool
			view := func() {
				ui.Effect(func() {
					animates, loops = portrait.Animates(tc.keyboard), portrait.Loops()
				})
				ui.Text("x")
			}
			tt := ui.NewTesterWith(view, 100, 100, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: tc.reduce}})
			tt.Frame()
			if animates != tc.animates || loops != tc.loop {
				t.Fatalf("animates %v loops %v, want %v %v", animates, loops, tc.animates, tc.loop)
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestTransitionSettlesInstantlyWhenItShouldNotAnimate(t *testing.T) {
	base := ui.Transition{Animation: ui.Animation{Duration: portrait.Motion.Switch}, Match: "capsule"}
	view := func(keyboard bool, reduce bool) ui.Transition {
		var got ui.Transition
		tt := ui.NewTesterWith(func() {
			got = ui.Untrack(func() ui.Transition { return portrait.Transition(keyboard, base) })
			ui.Text("x")
		}, 100, 100, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduce}})
		tt.Frame()
		uitest.AssertReactiveClean(t, tt)
		return got
	}
	if got := view(false, false); got.Animation.Duration != portrait.Motion.Switch || got.Match != "capsule" {
		t.Fatalf("pointer transition %+v", got)
	}
	for _, got := range []ui.Transition{view(true, false), view(false, true)} {
		if got.Animation.Duration >= 0 || got.Match != "capsule" {
			t.Fatalf("instant transition %+v, want negative duration keeping identity", got)
		}
	}
}

func TestOverlayMotionsMatchTheWebUIKeyframes(t *testing.T) {
	m := portrait.Motion
	for _, tc := range []struct {
		name         string
		got          portrait.OverlayMotion
		duration     time.Duration
		exitDuration time.Duration
		spring       ui.SpringOptions
		ease         portrait.CubicBezier
		from         portrait.OverlayPose
		exits        bool
	}{
		{"drawer-left", portrait.Overlays.DrawerLeft, 190 * time.Millisecond, 120 * time.Millisecond, ui.SpringOptions{Duration: 190 * time.Millisecond, Bounce: 0, Precision: 0.001}, m.EaseInOut, portrait.OverlayPose{X: -16, Opacity: 1}, true},
		{"drawer-right", portrait.Overlays.DrawerRight, 190 * time.Millisecond, 120 * time.Millisecond, ui.SpringOptions{Duration: 190 * time.Millisecond, Bounce: 0, Precision: 0.001}, m.EaseInOut, portrait.OverlayPose{X: 16, Opacity: 1}, true},
		{"scrim", portrait.Overlays.Scrim, 100 * time.Millisecond, 0, ui.SpringOptions{}, m.EaseOut, portrait.OverlayPose{}, true},
		{"popup", portrait.Overlays.Popup, 110 * time.Millisecond, 80 * time.Millisecond, ui.SpringOptions{}, m.EaseOut, portrait.OverlayPose{Y: -6, Flip: true, Opacity: 1}, true},
		{"tooltip", portrait.Overlays.Tooltip, 80 * time.Millisecond, 0, ui.SpringOptions{}, m.EaseOut, portrait.OverlayPose{}, false},
	} {
		if tc.got.Duration != tc.duration || tc.got.ExitDuration != tc.exitDuration || tc.got.Spring != tc.spring || tc.got.Ease != tc.ease || tc.got.From != tc.from || tc.got.Exits != tc.exits {
			t.Errorf("%s = %+v, want %v/%v spring %+v %+v from %+v exits %v", tc.name, tc.got, tc.duration, tc.exitDuration, tc.spring, tc.ease, tc.from, tc.exits)
		}
	}
}

func TestOverlayTransitionEntersAndExitsUnlessItShouldNotAnimate(t *testing.T) {
	d := portrait.Overlays.DrawerLeft
	if d.Spring.Duration != 190*time.Millisecond || d.Spring.Bounce != 0 || d.Spring.Precision != 0.001 || d.ExitDuration != 120*time.Millisecond || d.From.X != -16 || d.From.Opacity != 1 || d.Exit == nil || d.Exit.X != -16 || d.Exit.Opacity != 0 {
		t.Fatalf("drawer overlay %+v, want critically-damped 190ms unscaled spring enter and 120ms fade-out exit", d)
	}
	pop := portrait.Overlays.Popup
	if pop.Duration != 110*time.Millisecond || pop.ExitDuration != 80*time.Millisecond || pop.From.Opacity != 1 || pop.From.Y != -6 || !pop.From.Flip || pop.Exit == nil || pop.Exit.Y != -4 || pop.Exit.Opacity != 0 || !pop.Exit.Flip {
		t.Fatalf("popup overlay %+v, want crisp 110ms unscaled slide enter and 80ms fade-out exit", pop)
	}
	if tip := portrait.Overlays.Tooltip; tip.Exits || tip.Exit != nil {
		t.Fatalf("tooltip overlay %+v, want enter only", tip)
	}
}

func changedPixels(a, b *image.RGBA) int {
	n := 0
	for i := 0; i+3 < len(a.Pix) && i+3 < len(b.Pix); i += 4 {
		if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] {
			n++
		}
	}
	return n
}

func changingFrames(frames []*image.RGBA) int {
	n := 0
	for i := 1; i < len(frames); i++ {
		if changedPixels(frames[i-1], frames[i]) > 0 {
			n++
		}
	}
	return n
}

func sampleFrames(app *ui.Tester) []*image.RGBA {
	frames := []*image.RGBA{app.Image()}
	for range 30 {
		app.Frame()
		frames = append(frames, app.Image())
	}
	return frames
}

func entering(t *testing.T, app *ui.Tester, bounds func() (ui.Rect, bool)) ui.Rect {
	t.Helper()
	b, ok := bounds()
	if !ok {
		t.Fatal("the element is not showing")
	}
	samples := []ui.Rect{b}
	for range 60 {
		app.Advance(8 * time.Millisecond)
		b, ok = bounds()
		if !ok {
			t.Fatal("the element went away while entering")
		}
		samples = append(samples, b)
	}
	app.Advance(time.Second)
	settled, ok := bounds()
	if !ok {
		t.Fatal("the element went away")
	}
	if samples[0] == settled {
		t.Fatalf("the element opened at its settled bounds %v", settled)
	}
	distinct := map[ui.Rect]bool{}
	for i := 1; i <= 20; i++ {
		if samples[i] != samples[0] && samples[i] != settled {
			distinct[samples[i]] = true
		}
	}
	if len(distinct) < 3 {
		t.Fatalf("only %d distinct intermediate bounds in the first 160ms, want at least 3", len(distinct))
	}
	if samples[60] != settled {
		t.Fatalf("bounds at 480ms %v, settled %v", samples[60], settled)
	}
	return settled
}

func exiting(t *testing.T, app *ui.Tester) {
	t.Helper()
	frames := sampleFrames(app)
	if n := changingFrames(frames); n < 3 {
		t.Fatalf("the exit painted %d new frames in 200ms, want at least 3", n)
	}
	rest := app.Image()
	app.Advance(400 * time.Millisecond)
	if changedPixels(rest, app.Image()) != 0 {
		t.Fatal("the element kept animating after its exit")
	}
}

func landsAtOnce(t *testing.T, app *ui.Tester, bounds func() (ui.Rect, bool), close func()) {
	t.Helper()
	first, ok := bounds()
	if !ok {
		t.Fatal("the element is not showing")
	}
	app.Advance(time.Second)
	settled, ok := bounds()
	if !ok {
		t.Fatal("the element went away")
	}
	if first != settled {
		t.Fatalf("the element moved with reduced motion: %v then %v", first, settled)
	}
	close()
	frames := sampleFrames(app)
	if n := changingFrames(frames); n != 0 {
		t.Fatalf("the close painted %d new frames with reduced motion", n)
	}
}

func TestPopoverBasePanelEntersAndExitsWithItsTransition(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "normal motion"
		if reduced {
			name = "reduced motion"
		}
		t.Run(name, func(t *testing.T) {
			open := ui.NewSignal(false)
			app := ui.NewTesterWith(func() {
				portrait.SetTheme(portrait.DefaultSpace, false)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					anchor := ui.Button("Anchor")
					anchor.OnClick(func() {
						open.Set(true)
					})
					ui.PopoverBase(anchor, open, func(panel ui.Element) {
						panel.Style(s.Width(140), s.Height(90), s.Background(s.RGB(40, 40, 48)), portrait.Overlays.Popup.Attr(false)).Label("Panel")
						panel.Children(func() { ui.Text("Pop") })
					})
				})
			}, 400, 360, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
			if err := app.Click("Anchor"); err != nil {
				t.Fatal(err)
			}
			panel := func() (ui.Rect, bool) {
				p, ok := app.AccessByRole(ui.RolePopup, "Panel")
				return p.Bounds, ok
			}
			close := func() { app.ClickAt(ui.Point{X: 390, Y: 350}) }
			if reduced {
				landsAtOnce(t, app, panel, close)
				if _, ok := app.AccessByRole(ui.RolePopup, "Panel"); ok {
					t.Fatal("the popover is still in the access tree after the outside click")
				}
				uitest.AssertReactiveClean(t, app)
				return
			}
			settled := entering(t, app, panel)
			if settled.W < 139.5 || settled.W > 140.5 || settled.H < 89.5 || settled.H > 90.5 {
				t.Fatalf("settled popover bounds %v, want 140x90", settled)
			}
			close()
			if _, ok := app.AccessByRole(ui.RolePopup, "Panel"); ok {
				t.Fatal("the popover is still in the access tree after the outside click")
			}
			exiting(t, app)
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestDialogBaseBackdropEntersAndExitsWithItsTransition(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "normal motion"
		if reduced {
			name = "reduced motion"
		}
		t.Run(name, func(t *testing.T) {
			open := ui.NewSignal(false)
			app := ui.NewTesterWith(func() {
				portrait.SetTheme(portrait.DefaultSpace, false)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Button("Open dialog").OnClick(func() {
						open.Set(true)
					})
				})
				ui.DialogBase(open, func(back, panel ui.Element) {
					back.Style(s.Background(s.RGBA(0, 0, 0, 0.3)), portrait.Overlays.DrawerLeft.Attr(false))
					panel.Style(s.Width(160), s.Height(100), s.Background(s.RGB(245, 245, 245))).Label("Dialog")
					panel.Children(func() { ui.Text("Body") })
				})
			}, 400, 360, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
			if err := app.Click("Open dialog"); err != nil {
				t.Fatal(err)
			}
			panel := func() (ui.Rect, bool) {
				p, ok := app.AccessByRole(ui.RoleDialog, "Dialog")
				return p.Bounds, ok
			}
			close := func() { app.ClickAt(ui.Point{X: 10, Y: 10}) }
			if reduced {
				landsAtOnce(t, app, panel, close)
				if _, ok := app.AccessByRole(ui.RoleDialog, "Dialog"); ok {
					t.Fatal("the dialog is still in the access tree after the backdrop click")
				}
				uitest.AssertReactiveClean(t, app)
				return
			}
			settled := entering(t, app, panel)
			if settled.W < 159.5 || settled.W > 160.5 || settled.H < 99.5 || settled.H > 100.5 {
				t.Fatalf("settled dialog bounds %v, want 160x100", settled)
			}
			close()
			if _, ok := app.AccessByRole(ui.RoleDialog, "Dialog"); ok {
				t.Fatal("the dialog is still in the access tree after the backdrop click")
			}
			exiting(t, app)
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestTooltipBaseTipFadesInWithItsTransition(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "normal motion"
		if reduced {
			name = "reduced motion"
		}
		t.Run(name, func(t *testing.T) {
			app := ui.NewTesterWith(func() {
				portrait.SetTheme(portrait.DefaultSpace, false)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center)).Children(func() {
					anchor := ui.Button("Anchor")
					ui.TooltipBase(anchor, "Hint", func(tip ui.Element) {
						tip.Style(s.Padding(4, 8), s.Radius(6), s.Background(s.RGB(20, 20, 24)), s.TextColor(s.RGB(255, 255, 255)), portrait.Overlays.Tooltip.Attr(false))
						tip.Children(func() { ui.Text("Hint") })
					})
				})
			}, 400, 360, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
			a, ok := app.AccessNamed("Anchor")
			if !ok {
				t.Fatal("the anchor is not showing")
			}
			app.MoveTo(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			shown := false
			for range 150 {
				app.Advance(8 * time.Millisecond)
				if _, ok := app.AccessByRole(ui.RoleTooltip, ""); ok {
					shown = true
					break
				}
			}
			if !shown {
				t.Fatal("the tooltip never showed")
			}
			first := app.Image()
			if reduced {
				app.Advance(200 * time.Millisecond)
				if changedPixels(first, app.Image()) != 0 {
					t.Fatal("the tooltip faded in with reduced motion")
				}
				uitest.AssertReactiveClean(t, app)
				return
			}
			frames := []*image.RGBA{first}
			for range 25 {
				app.Advance(8 * time.Millisecond)
				frames = append(frames, app.Image())
			}
			if n := changingFrames(frames); n < 3 {
				t.Fatalf("the tooltip's enter painted %d new frames in 200ms, want at least 3", n)
			}
			rest := app.Image()
			app.Advance(400 * time.Millisecond)
			if changedPixels(rest, app.Image()) != 0 {
				t.Fatal("the tooltip kept animating after its enter")
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestPopoverWithSpecEntersCrispWithoutGrayWash(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(appearanceName(dark), func(t *testing.T) {
			tok := portrait.Resolve(portrait.DefaultSpace, dark)
			open := ui.NewSignal(false)
			app := ui.NewTesterWith(func() {
				portrait.SetTheme(portrait.DefaultSpace, dark)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Chrome), s.Padding(24)).Children(func() {
					anchor := portrait.SecondaryButton("Open", "Open")
					anchor.OnClick(func() { open.Set(true) })
					portrait.PopoverWithSpec(anchor, open, portrait.PopoverSpec{Width: 220, Title: "Model"}, func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(120))
					})
				})
			}, 360, 320, ui.TesterOptions{Dark: dark})
			app.Frame()
			if err := app.Click("Open"); err != nil {
				t.Fatal(err)
			}
			want := tok.Materials.Pop.From
			check := func(at time.Duration) {
				t.Helper()
				var pop ui.AccessInfo
				ok := false
				for _, a := range app.AccessAll() {
					if a.Role == ui.RolePopup {
						pop, ok = a, true
						break
					}
				}
				if !ok {
					t.Fatalf("at %v: popover missing from access tree", at)
				}
				x := int(pop.Bounds.X + pop.Bounds.W/2)
				y := int(pop.Bounds.Y + pop.Bounds.H*0.65)
				got := app.Image().RGBAAt(x, y)
				closeEnough := func(a, b uint8) bool {
					d := int(a) - int(b)
					return d >= -2 && d <= 2
				}
				if !closeEnough(got.R, want.R) || !closeEnough(got.G, want.G) || !closeEnough(got.B, want.B) {
					t.Errorf("at %v: popover interior rgb(%d,%d,%d) washed out, want crisp Pop fill rgb(%d,%d,%d)", at, got.R, got.G, got.B, want.R, want.G, want.B)
				}
			}
			elapsed := time.Duration(0)
			for _, target := range []time.Duration{8 * time.Millisecond, 24 * time.Millisecond, 48 * time.Millisecond, 200 * time.Millisecond} {
				app.Advance(target - elapsed)
				elapsed = target
				check(elapsed)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}
