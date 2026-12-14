//go:build premerge && !race

package nativeui_test

import (
	"image"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestSplitterFeedbackStaysCenteredAlongItsBoundary(t *testing.T) {
	for _, tc := range []struct {
		name   string
		dark   bool
		drawer bool
		prefs  ui.Preferences
	}{
		{name: "light"},
		{name: "dark", dark: true},
		{name: "accessible", prefs: ui.Preferences{HighContrast: true, ReduceMotion: true}},
		{name: "drawer", drawer: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := nativeui.NewShell()
			m := libraryModel()
			width, wantSplitters := 1360, 3
			if tc.drawer {
				width, wantSplitters = 570, 1
			} else {
				m.Feynman = true
			}
			if tc.dark {
				m.Appearance = portrait.Dark
			}
			app := ui.NewTesterWith(func() { shell.MountModel(m, nativeui.Actions{}, nativeui.Slots{}) }, float32(width), 820, ui.TesterOptions{Preferences: tc.prefs})
			if tc.drawer {
				if err := app.Click("Show navigation"); err != nil {
					t.Fatal(err)
				}
				app.Resize(510, 690)
			} else {
				app.Key(ui.Cmd|ui.Alt, ui.Key0)
			}
			app.Advance(time.Second)
			n := 0
			for _, info := range app.AccessAll() {
				if info.Role != ui.RoleSplitter {
					continue
				}
				n++
				r := info.Bounds
				centerX, centerY := r.X+r.W/2, r.Y+r.H/2
				x1, y1, x2, y2 := centerX, r.Y+r.H/4, centerX, r.Y+3*r.H/4
				awayX, awayY := centerX+32, centerY
				strip := image.Rect(int(centerX)-2, int(r.Y)+3, int(centerX)+3, int(r.Y+r.H)-3)
				if r.W > r.H {
					x1, y1, x2, y2 = r.X+r.W/4, centerY, r.X+3*r.W/4, centerY
					awayX, awayY = centerX, centerY-32
					strip = image.Rect(int(r.X)+3, int(centerY)-2, int(r.X+r.W)-3, int(centerY)+3)
				}
				app.MoveTo(ui.Point{X: awayX, Y: awayY})
				app.Advance(time.Second)
				rest := app.Image()
				delta := func() image.Rectangle {
					img := app.Image()
					var area image.Rectangle
					for pt := strip.Min; pt.Y < strip.Max.Y; pt.Y++ {
						for pt.X = strip.Min.X; pt.X < strip.Max.X; pt.X++ {
							if rest.RGBAAt(pt.X, pt.Y) != img.RGBAAt(pt.X, pt.Y) {
								area = area.Union(image.Rect(pt.X, pt.Y, pt.X+1, pt.Y+1))
							}
						}
					}
					return area
				}
				app.MoveTo(ui.Point{X: x1, Y: y1})
				app.Advance(100 * time.Millisecond)
				if got := delta(); !got.Empty() {
					t.Fatalf("passing over %v painted %v", r, got)
				}
				app.MoveTo(ui.Point{X: awayX, Y: awayY})
				app.Advance(time.Second)
				if got := delta(); !got.Empty() {
					t.Fatalf("stale hover at %v", got)
				}
				checkGrip := func(phase string) image.Rectangle {
					t.Helper()
					got := delta()
					x := float32(got.Min.X+got.Max.X) / 2
					y := float32(got.Min.Y+got.Max.Y) / 2
					if got.Empty() || x < centerX-1 || x > centerX+1 || y < centerY-1 || y > centerY+1 || max(got.Dx(), got.Dy()) > 30 {
						t.Fatalf("%s changed %v, want a short grip centered at (%.1f, %.1f) on divider %v", phase, got, centerX, centerY, r)
					}
					return got
				}
				app.MoveTo(ui.Point{X: x1, Y: y1})
				app.Advance(170 * time.Millisecond)
				app.MoveTo(ui.Point{X: x2, Y: y2})
				app.Advance(50 * time.Millisecond)
				checkGrip("dwell after moving along the divider")
				firstInk := app.Image().RGBAAt(int(centerX), int(centerY))
				app.Advance(400 * time.Millisecond)
				shown := checkGrip("settled dwell")
				center := app.Image().RGBAAt(int(centerX), int(centerY))
				if (firstInk == center) != tc.prefs.ReduceMotion {
					t.Fatalf("grip center went from %v to %v, reduced motion %v", firstInk, center, tc.prefs.ReduceMotion)
				}
				app.MoveTo(ui.Point{X: x1, Y: y1})
				if got := checkGrip("after moving with the grip visible"); got != shown || app.Image().RGBAAt(int(centerX), int(centerY)) != center {
					t.Fatalf("moving along the divider changed the settled grip at %v", shown)
				}
				app.MoveTo(ui.Point{X: awayX, Y: awayY})
				app.Press(ui.Point{X: x2, Y: y2}, 0)
				checkGrip("immediate press")
				app.Release(ui.Point{X: x2, Y: y2})
				app.MoveTo(ui.Point{X: awayX, Y: awayY})
				app.Advance(time.Second)
				if got := delta(); !got.Empty() {
					t.Fatalf("divider retained %v after release", got)
				}
			}
			if n != wantSplitters {
				t.Fatalf("saw %d splitters, want %d", n, wantSplitters)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}
