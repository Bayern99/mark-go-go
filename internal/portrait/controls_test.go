package portrait_test

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func onChrome(build func()) func() {
	return onChromeLook(portrait.Resolve(portrait.DefaultSpace, false), build)
}

func onChromeLook(tok *portrait.Tokens, build func()) func() {
	return func() {
		portrait.SetTheme(tok.Space, tok.Dark)
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Chrome }),
			style.Padding(40),
			style.Align(style.Start),
		).Children(func() { build() })
	}
}

func region(img *image.RGBA, r ui.Rect) []uint32 {
	var px []uint32
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			px = append(px, cr+cg+cb)
		}
	}
	return px
}

func differs(a, b []uint32) int {
	n := 0
	for i := range a {
		if a[i] != b[i] {
			n++
		}
	}
	return n
}

func TestRaisedButtonsAreLitFromAboveAndSinkWhilePressed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		build func() ui.Element
	}{
		{"raised", func() ui.Element { return portrait.SecondaryButton("Checkpoints", "Checkpoints") }},
		{"accent", func() ui.Element { return portrait.PrimaryButton("Open Folder", "Open Folder") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTester(onChrome(func() { tc.build() }), 240, 160)
			tt.Frame()
			info, ok := tt.AccessByRole(ui.RoleButton, map[string]string{"raised": "Checkpoints", "accent": "Open Folder"}[tc.name])
			if !ok {
				t.Fatal("button missing from the accessibility tree")
			}
			b := info.Bounds
			if b.H != 28 {
				t.Fatalf("height %v, want 28", b.H)
			}
			x := int(b.X + 3)
			if top, bottom := luma(tt, x, int(b.Y)+1), luma(tt, x, int(b.Y+b.H)-2); top <= bottom {
				t.Fatalf("top %d not lighter than bottom %d", top, bottom)
			}
			cx := int(b.X + b.W/2)
			if below, chrome := luma(tt, cx, int(b.Y+b.H)+1), luma(tt, cx, int(b.Y+b.H)+20); below >= chrome {
				t.Fatalf("no shadow under the button: %d vs chrome %d", below, chrome)
			}
			rest := region(tt.Image(), b)
			mid := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
			tt.Press(mid, 0)
			tt.Advance(300 * time.Millisecond)
			pressed := region(tt.Image(), b)
			if n := differs(rest, pressed); n < len(rest)/4 {
				t.Fatalf("pressed look changes %d of %d pixels", n, len(rest))
			}
			tt.Release(mid)
			tt.MoveTo(ui.Point{})
			tt.Advance(300 * time.Millisecond)
			if n := differs(rest, region(tt.Image(), b)); n != 0 {
				t.Fatalf("released button did not return to rest: %d pixels differ", n)
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestPressedLookEasesInOverThePressDuration(t *testing.T) {
	tt := ui.NewTester(onChrome(func() { portrait.SecondaryButton("Checkpoints", "Checkpoints") }), 240, 160)
	tt.Frame()
	info, _ := tt.AccessByRole(ui.RoleButton, "Checkpoints")
	b := info.Bounds
	probe := func() uint32 { return luma(tt, int(b.X+3), int(b.Y+b.H/2)) }
	rest := probe()
	tt.Press(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, 0)
	mid := probe()
	tt.Advance(300 * time.Millisecond)
	end := probe()
	if !(end < mid && mid < rest) {
		t.Fatalf("press fill rest %d, mid %d, end %d: want a gradual darkening", rest, mid, end)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestHeldButtonRecoversWhenThePointerLeavesAndReturns(t *testing.T) {
	clicked := 0
	tt := ui.NewTester(onChrome(func() {
		portrait.SecondaryButton("Checkpoints", "Checkpoints").OnClick(func() {
			clicked++
		})
	}), 240, 160)
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleButton, "Checkpoints")
	if !ok {
		t.Fatal("button missing from the accessibility tree")
	}
	b := info.Bounds
	pt := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	rest := region(tt.Image(), b)
	tt.Press(pt, 0)
	tt.Advance(portrait.Motion.Press + 10*time.Millisecond)
	if differs(rest, region(tt.Image(), b)) == 0 {
		t.Fatal("button did not show its pressed state")
	}
	tt.MoveTo(ui.Point{})
	if n := differs(rest, region(tt.Image(), b)); n != 0 {
		t.Fatalf("the button kept %d changed pixels after the held pointer left", n)
	}
	tt.MoveTo(pt)
	if differs(rest, region(tt.Image(), b)) == 0 {
		t.Fatal("the returning pointer did not depress the button before release")
	}
	tt.MoveTo(ui.Point{})
	tt.Release(ui.Point{})
	if clicked != 0 {
		t.Fatalf("releasing outside activated the button %d times", clicked)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestHoverDeepensTheRaisedShadow(t *testing.T) {
	tt := ui.NewTester(onChrome(func() { portrait.SecondaryButton("Checkpoints", "Checkpoints") }), 240, 160)
	tt.Frame()
	info, _ := tt.AccessByRole(ui.RoleButton, "Checkpoints")
	b := info.Bounds
	under := func() uint32 { return luma(tt, int(b.X+b.W/2), int(b.Y+b.H)+3) }
	rest := under()
	tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Advance(300 * time.Millisecond)
	if hover := under(); hover >= rest {
		t.Fatalf("shadow under hovered button %d not darker than at rest %d", hover, rest)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestIconButtonsKeepTheirNameAndTooltip(t *testing.T) {
	tt := ui.NewTester(onChrome(func() {
		ui.Row().Style(style.Gap(8)).Children(func() {
			portrait.QuietIconButton(portrait.IconSidebar.Mirrored(), "Toggle research")
			portrait.QuietIconButton(portrait.IconX, "Close Paper.md")
		})
	}), 240, 160)
	tt.Frame()
	for _, name := range []string{"Toggle research", "Close Paper.md"} {
		info, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || info.Description != name {
			t.Fatalf("%s: %+v (found %v), want its name as tooltip", name, info, ok)
		}
	}
	for _, a := range tt.AccessAll() {
		for _, s := range []string{a.Name, a.Value, a.Description} {
			if strings.Contains(s, portrait.IconX.Glyph) || strings.Contains(s, portrait.IconSidebar.Glyph) {
				t.Fatalf("icon glyph exposed to assistive technology: %+v", a)
			}
		}
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestQuietIconButtonIsFlatUntilHovered(t *testing.T) {
	tt := ui.NewTester(onChrome(func() { portrait.QuietIconButton(portrait.IconX, "Close") }), 240, 160)
	tt.Frame()
	info, _ := tt.AccessByRole(ui.RoleButton, "Close")
	b := info.Bounds
	chrome := luma(tt, 10, 10)
	if corner := luma(tt, int(b.X+2), int(b.Y+2)); corner != chrome {
		t.Fatalf("quiet button paints a fill at rest: %d vs chrome %d", corner, chrome)
	}
	tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Advance(300 * time.Millisecond)
	if corner := luma(tt, int(b.X+3), int(b.Y+3)); corner == chrome {
		t.Fatal("hovered quiet button stays flat")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestQuietIconButtonPressContinuesFromHover(t *testing.T) {
	for _, selected := range []bool{false, true} {
		name := "ordinary"
		if selected {
			name = "selected"
		}
		t.Run(name, func(t *testing.T) {
			tt := ui.NewTester(onChrome(func() {
				portrait.ButtonWith("", "Close", portrait.ButtonSpec{Look: portrait.Quiet, Leading: portrait.IconX, Selected: selected})
			}), 240, 160)
			tt.Frame()
			info, _ := tt.AccessByRole(ui.RoleButton, "Close")
			b := info.Bounds
			probe := func() uint32 { return luma(tt, int(b.X+4), int(b.Y+b.H/2)) }
			pt := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}

			tt.MoveTo(pt)
			hover := probe()
			tt.Press(pt, 0)
			first := probe()
			tt.Advance(portrait.Motion.Press)
			held := probe()
			if !(held < first && first < hover) {
				t.Fatalf("press fill hover %d, first %d, held %d: want immediate, continuous darkening", hover, first, held)
			}
			tt.Release(pt)
			if probe() != hover {
				t.Fatal("release did not restore the hover fill")
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

type segments struct{ selected *ui.Signal[int] }

func newSegments(initial int) *segments {
	return &segments{selected: ui.NewSignal(initial)}
}

func (s *segments) view() {
	portrait.SetTheme(portrait.DefaultSpace, false)
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Hex("#000000")), style.Padding(40), style.Align(style.Start)).Children(func() {
		portrait.Track("views", func(t *portrait.Segments) {
			for i, title := range []string{"Preview", "Markdown", "GenUI"} {
				idx := i
				b := t.Segment(title, title, func() bool { return s.selected.Get() == idx }).Style(style.Width(90))
				b.OnClick(func() { s.selected.Set(idx) })
				b.OnKey(func(k ui.KeyEvent) bool {
					switch k.Key {
					case ui.KeyRight:
						s.selected.Set((idx + 1) % 3)
						return true
					case ui.KeyLeft:
						s.selected.Set((idx + 2) % 3)
						return true
					}
					return false
				})
			}
		}).Label("Document views")
	})
}

func capsuleLeft(t *testing.T, tt *ui.Tester) float32 {
	t.Helper()
	track, ok := tt.AccessNamed("Document views")
	if !ok {
		t.Fatal("track missing")
	}
	img := tt.Image()
	y := int(track.Bounds.Y) + 4
	for x := int(track.Bounds.X); x < int(track.Bounds.X+track.Bounds.W); x++ {
		r, g, b, _ := img.At(x, y).RGBA()
		if r+g+b > 3*0xd000 {
			return float32(x)
		}
	}
	t.Fatal("no capsule in the track")
	return 0
}

func TestTrackTabsExposeSelectionAndMoveFocusWithArrows(t *testing.T) {
	selected := ui.NewSignal(0)
	tt := ui.NewTester(onChrome(func() {
		portrait.Track("documents", func(track *portrait.Segments) {
			track.SegmentKey("preview-key", "Preview", "Preview tab", func() bool { return selected.Get() == 0 })
			track.SegmentKey("markdown-key", "Markdown", "Markdown tab", func() bool { return selected.Get() == 1 })
		})
	}), 320, 160)
	tt.Frame()
	preview, ok := tt.AccessByRole(ui.RoleTab, "Preview tab")
	if !ok || !preview.Selected {
		t.Fatalf("selected tab = %+v, found %v", preview, ok)
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Preview tab") {
		t.Fatal("Tab did not enter the track at its selected tab")
	}
	tt.Key(0, ui.KeyRight)
	if !tt.Focused("Markdown tab") {
		t.Fatal("Right did not move focus to the next tab")
	}
	tt.Key(0, ui.KeyLeft)
	if !tt.Focused("Preview tab") {
		t.Fatal("Left did not move focus back to the previous tab")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestSegmentPressHasImmediateFeedback(t *testing.T) {
	tt := ui.NewTester(onChrome(func() {
		portrait.Track("views", func(track *portrait.Segments) {
			track.Segment("Preview", "Preview", func() bool { return true })
			track.Segment("Markdown", "Markdown", func() bool { return false })
		})
	}), 320, 160)
	tt.Frame()
	info, _ := tt.AccessByRole(ui.RoleTab, "Markdown")
	rest := region(tt.Image(), info.Bounds)
	tt.Press(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}, 0)
	tt.Advance(portrait.Motion.Press + 20*time.Millisecond)
	if n := differs(rest, region(tt.Image(), info.Bounds)); n == 0 {
		t.Fatal("holding an unselected segment changed no pixels")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestSegmentTextMeetsAAOnTrack(t *testing.T) {
	eachLook(t, func(t *testing.T, tok *portrait.Tokens) {
		paper := wcagColor(tok.Colors.Paper)
		track := wcagOver(wcagColor(tok.Materials.Track.From), paper)
		if ratio := wcagContrast(wcagColor(tok.Colors.Ink2), track); ratio < 4.5 {
			t.Errorf("unselected segment contrast %.3f, want >= 4.5", ratio)
		}
	})
}

func TestRevealForIsVisibleWithoutHover(t *testing.T) {
	render := func(on bool, preferences ui.Preferences) []uint32 {
		tt := ui.NewTesterWith(onChrome(func() {
			portrait.RevealFor(ui.Box().Style(style.Width(40), style.Height(40), style.Radius(portrait.Radii.M), style.Background(style.Palette.Accent)), func() bool { return on })
		}), 160, 120, ui.TesterOptions{Preferences: preferences})
		tt.Frame()
		uitest.AssertReactiveClean(t, tt)
		return region(tt.Image(), ui.Rect{X: 40, Y: 40, W: 40, H: 40})
	}
	visible := render(true, ui.Preferences{})
	if differs(visible, render(false, ui.Preferences{NoHover: true})) != 0 {
		t.Fatal("no-hover RevealFor is not visible at rest")
	}
	if differs(visible, render(false, ui.Preferences{})) == 0 {
		t.Fatal("ordinary hidden RevealFor unexpectedly paints its contents")
	}
}

func TestCapsuleSlidesToTheNewSegment(t *testing.T) {
	s := newSegments(0)
	tt := ui.NewTester(s.view, 480, 160)
	tt.Frame()
	from := capsuleLeft(t, tt)
	if err := tt.Click("GenUI"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(portrait.Motion.Switch / 3)
	mid := capsuleLeft(t, tt)
	tt.Advance(time.Second)
	to := capsuleLeft(t, tt)
	if !(from < mid && mid < to) {
		t.Fatalf("capsule at %v → %v → %v, want it between while moving", from, mid, to)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestCapsuleLandsAtOnceForKeyboardOrReducedMotion(t *testing.T) {
	target := func() float32 {
		s := newSegments(1)
		tt := ui.NewTester(s.view, 480, 160)
		tt.Frame()
		return capsuleLeft(t, tt)
	}()

	t.Run("reduced motion", func(t *testing.T) {
		s := newSegments(0)
		tt := ui.NewTesterWith(s.view, 480, 160, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
		tt.Frame()
		if err := tt.Click("Markdown"); err != nil {
			t.Fatal(err)
		}
		if got := capsuleLeft(t, tt); got != target {
			t.Fatalf("capsule at %v on frame 0, want %v", got, target)
		}
		uitest.AssertReactiveClean(t, tt)
	})
	t.Run("keyboard", func(t *testing.T) {
		s := newSegments(0)
		tt := ui.NewTester(s.view, 480, 160)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		if !tt.Focused("Preview") {
			t.Fatal("Tab did not focus the first segment")
		}
		tt.Key(0, ui.KeyRight)
		if s.selected.Peek() != 1 {
			t.Fatalf("selected %d after Right", s.selected.Peek())
		}
		if got := capsuleLeft(t, tt); got != target {
			t.Fatalf("capsule at %v on frame 0, want %v", got, target)
		}
		uitest.AssertReactiveClean(t, tt)
	})
	t.Run("pointer then backward keyboard", func(t *testing.T) {
		s := newSegments(0)
		tt := ui.NewTester(s.view, 480, 160)
		tt.Frame()
		if err := tt.Click("GenUI"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !tt.Focused("GenUI") {
			t.Fatal("pointer click did not focus GenUI")
		}
		tt.Key(0, ui.KeyLeft)
		if s.selected.Peek() != 1 {
			t.Fatalf("selected %d after Left", s.selected.Peek())
		}
		if !tt.Focused("GenUI") {
			t.Fatal("Left unexpectedly moved focus instead of only the selection")
		}
		if got := capsuleLeft(t, tt); got != target {
			t.Fatalf("capsule at %v on frame 0, want %v", got, target)
		}
		uitest.AssertReactiveClean(t, tt)
	})
}

func TestTrackIsARecessedWashUnderItsRaisedSegment(t *testing.T) {
	tt := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background), style.Padding(40), style.Align(style.Start)).Children(func() {
			portrait.Track("", func(t *portrait.Segments) {
				t.Segment("One", "One", func() bool { return true }).Style(style.Width(60))
				t.Segment("Two", "Two", func() bool { return false }).Style(style.Width(60))
			}).Label("Views")
		})
	}, 240, 160)
	tt.Frame()
	track, _ := tt.AccessNamed("Views")
	b := track.Bounds
	y := int(b.Y + b.H/2)
	paper, wash, segment := luma(tt, 10, 10), luma(tt, int(b.X+b.W-6), y), luma(tt, int(b.X+8), y)
	if wash >= paper {
		t.Fatalf("track wash %d is not darker than the paper %d around it", wash, paper)
	}
	if segment <= wash {
		t.Fatalf("selected segment %d is not lighter than the track %d", segment, wash)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestPopoverPanelFloatsOnARaisedShadow(t *testing.T) {
	open := ui.NewSignal(true)
	tt := ui.NewTester(onChrome(func() {
		anchor := portrait.SecondaryButton("More", "More documents")
		portrait.Popover(anchor, open, func() { ui.Text("Hidden.md").Style(style.Padding(8)) })
	}), 320, 240)
	tt.Frame()
	pop, ok := tt.AccessByRole(ui.RolePopup, "")
	if !ok {
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RolePopup {
				pop, ok = a, true
			}
		}
	}
	if !ok {
		t.Fatal("popover panel missing")
	}
	b := pop.Bounds
	cx := int(b.X + b.W/2)
	if inside, chrome := luma(tt, cx, int(b.Y+b.H/2)-12), luma(tt, 10, 230); inside <= chrome {
		t.Fatalf("panel fill %d not lighter than the chrome %d behind its overlay glass", inside, chrome)
	}
	if below, chrome := luma(tt, cx, int(b.Y+b.H)+4), luma(tt, 10, 230); below >= chrome {
		t.Fatalf("no shadow under the panel: %d vs %d", below, chrome)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestHoverAndPressReleaseLeaveZeroGhostTrail(t *testing.T) {
	t.Run("hover out settles immediately", func(t *testing.T) {
		tt := ui.NewTester(onChrome(func() { portrait.QuietIconButton(portrait.IconX, "Close") }), 240, 160)
		tt.Frame()
		info, _ := tt.AccessByRole(ui.RoleButton, "Close")
		b := info.Bounds
		probe := func() uint32 { return luma(tt, int(b.X+3), int(b.Y+3)) }
		rest := probe()

		tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		if hovered := probe(); hovered == rest {
			t.Fatalf("hover IN did not paint immediately: luma %d == rest %d", hovered, rest)
		}

		tt.MoveTo(ui.Point{})
		if afterLeave := probe(); afterLeave != rest {
			t.Fatalf("hover OUT left ghost trail on frame 0: luma %d != rest %d", afterLeave, rest)
		}
		if tt.FrameRequested() {
			t.Fatal("hover OUT left animation pending")
		}
		uitest.AssertReactiveClean(t, tt)
	})

	t.Run("button press release snaps cleanly to rest", func(t *testing.T) {
		tt := ui.NewTester(onChrome(func() { portrait.SecondaryButton("Checkpoints", "Checkpoints") }), 240, 160)
		tt.Frame()
		info, _ := tt.AccessByRole(ui.RoleButton, "Checkpoints")
		b := info.Bounds
		rest := region(tt.Image(), b)
		pt := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}

		tt.Press(pt, 0)
		tt.Advance(portrait.Motion.Press + 10*time.Millisecond)
		if differs(rest, region(tt.Image(), b)) == 0 {
			t.Fatal("held button did not depress")
		}

		tt.Release(pt)
		tt.MoveTo(ui.Point{})
		if n := differs(rest, region(tt.Image(), b)); n != 0 {
			t.Fatalf("released button left %d ghost pixels on frame 0", n)
		}
		if tt.FrameRequested() {
			t.Fatal("released button left rebound animation pending")
		}
		uitest.AssertReactiveClean(t, tt)
	})

	t.Run("segment click leaves zero RaisedPress ghost and keeps unselected text above gliding capsule", func(t *testing.T) {
		s := newSegments(0)
		tt := ui.NewTester(s.view, 480, 160)
		tt.Frame()
		genui, _ := tt.AccessByRole(ui.RoleTab, "GenUI")
		preview, _ := tt.AccessByRole(ui.RoleTab, "Preview")
		restCorner := luma(tt, int(genui.Bounds.X+genui.Bounds.W-4), int(genui.Bounds.Y+4))
		pt := ui.Point{X: genui.Bounds.X + genui.Bounds.W/2, Y: genui.Bounds.Y + genui.Bounds.H/2}

		tt.Press(pt, 0)
		tt.Advance(portrait.Motion.Press + 10*time.Millisecond)
		tt.Release(pt)
		if s.selected.Peek() != 2 {
			t.Fatalf("selected = %d, want 2", s.selected.Peek())
		}
		if afterReleaseCorner := luma(tt, int(genui.Bounds.X+genui.Bounds.W-4), int(genui.Bounds.Y+4)); afterReleaseCorner != restCorner {
			t.Fatalf("segment left RaisedPress ghost on release frame 0: luma %d != track rest %d", afterReleaseCorner, restCorner)
		}

		tt.Advance(16 * time.Millisecond)
		img := tt.Image()
		darkTextPixels := 0
		for y := int(preview.Bounds.Y + 4); y < int(preview.Bounds.Y+preview.Bounds.H-4); y++ {
			for x := int(preview.Bounds.X + 8); x < int(preview.Bounds.X+preview.Bounds.W-8); x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r+g+b < 3*0x8000 {
					darkTextPixels++
				}
			}
		}
		if darkTextPixels == 0 {
			t.Fatal("gliding capsule occluded unselected Preview label text")
		}
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Fatal("segment transition did not settle")
		}
		uitest.AssertReactiveClean(t, tt)
	})

	t.Run("row press darkens subtly instead of flashing an opaque white capsule", func(t *testing.T) {
		tt := ui.NewTester(onChrome(func() {
			row := ui.ButtonBase().Key("nav-item").Label("Plugins").Style(style.Width(160), style.Height(32), style.Radius(portrait.Radii.M))
			portrait.RowHover(row)
		}), 240, 140)
		tt.Frame()
		info, _ := tt.AccessByRole(ui.RoleButton, "Plugins")
		b := info.Bounds
		chrome := luma(tt, int(b.X+b.W/2), int(b.Y+b.H/2))
		pt := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}

		tt.MoveTo(pt)
		hovered := luma(tt, int(b.X+b.W/2), int(b.Y+b.H/2))
		if hovered >= chrome {
			t.Fatalf("hovered row luma %d >= chrome %d, want subtle darkening", hovered, chrome)
		}

		tt.Press(pt, 0)
		tt.Advance(portrait.Motion.Press + 10*time.Millisecond)
		pressed := luma(tt, int(b.X+b.W/2), int(b.Y+b.H/2))
		if pressed >= hovered {
			t.Fatalf("pressed row luma %d >= hovered %d (flashed light instead of darkening)", pressed, hovered)
		}
		uitest.AssertReactiveClean(t, tt)
	})
}

func TestButtonSelectedFuncFollowsItsSignalAsSelectedDoes(t *testing.T) {
	face := func(tt *ui.Tester, label string) []uint32 {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("no button %q", label)
		}
		r := info.Bounds
		return region(tt.Image(), ui.Rect{X: r.X + 2, Y: r.Y + 2, W: 4, H: r.H - 4})
	}
	static := func(selected bool) []uint32 {
		tt := ui.NewTester(onChrome(func() {
			portrait.ButtonWith("", "Toggle", portrait.ButtonSpec{Look: portrait.Quiet, Leading: portrait.IconSidebar, Selected: selected})
		}), 200, 120)
		tt.Frame()
		return face(tt, "Toggle")
	}
	on := ui.NewSignal(false)
	tt := ui.NewTester(onChrome(func() {
		portrait.ButtonWith("", "Toggle", portrait.ButtonSpec{Look: portrait.Quiet, Leading: portrait.IconSidebar, SelectedFunc: on.Get})
	}), 200, 120)
	tt.Frame()
	for _, selected := range []bool{false, true, false} {
		on.Set(selected)
		tt.Frame()
		info, _ := tt.AccessByRole(ui.RoleButton, "Toggle")
		if info.Checked != selected {
			t.Fatalf("selected=%v: accessible Checked = %v", selected, info.Checked)
		}
		if got, want := face(tt, "Toggle"), static(selected); !slices.Equal(got, want) {
			t.Errorf("selected=%v: SelectedFunc face differs from Selected's", selected)
		}
	}
}

func TestGlyphDynamicPaintsVectorIconsInItsTokenColor(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tok := portrait.Resolve(portrait.DefaultSpace, dark)
		want := tok.Tones.Danger.Ink
		tt := ui.NewTesterWith(onChromeLook(tok, func() {
			portrait.GlyphDynamic(portrait.IconGear, 48, func(t *portrait.Tokens) style.Color { return t.Tones.Danger.Ink })
		}), 160, 160, ui.TesterOptions{Dark: dark})
		tt.Frame()
		img := tt.Image()
		near := 0
		for y := 40; y < 88; y++ {
			for x := 40; x < 88; x++ {
				c := img.RGBAAt(x, y)
				if absDiff(c.R, want.R)+absDiff(c.G, want.G)+absDiff(c.B, want.B) < 24 {
					near++
				}
			}
		}
		if near < 20 {
			t.Errorf("dark=%v: only %d pixels in the danger ink %v", dark, near, want)
		}
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
