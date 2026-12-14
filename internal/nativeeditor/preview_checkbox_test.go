package nativeeditor

import (
	"image/color"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPreviewTaskCheckboxKeyboardToggleAndFocusRing(t *testing.T) {
	checked := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		previewTaskCheckbox(checked).Label("Task")
	}, 100, 80)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	node, ok := tt.AccessByRole(ui.RoleCheckBox, "Task")
	if !ok || !node.Focused || !node.Checked {
		t.Fatalf("keyboard-focused task accessibility = %+v, %v", node, ok)
	}
	theme := ui.LightTheme()
	focus := theme.Focus
	blend := func(front, back uint8) uint8 {
		return uint8((int(front)*int(focus.A) + int(back)*(255-int(focus.A)) + 127) / 255)
	}
	ringColor := color.RGBA{R: blend(focus.R, theme.Background.R), G: blend(focus.G, theme.Background.G), B: blend(focus.B, theme.Background.B), A: 255}
	foundRing := false
	r := node.Bounds
	img := tt.Image()
	for y := max(0, int(r.Y)-5); y < int(r.Y+r.H)+5; y++ {
		for x := max(0, int(r.X)-5); x < int(r.X+r.W)+5; x++ {
			px := img.RGBAAt(x, y)
			distance := abs(int(px.R)-int(ringColor.R)) + abs(int(px.G)-int(ringColor.G)) + abs(int(px.B)-int(ringColor.B))
			foundRing = foundRing || distance < 12
		}
	}
	if !foundRing {
		t.Fatal("keyboard focus did not draw the task checkbox focus ring")
	}
	tt.Key(0, ui.KeySpace)
	if checked.Peek() {
		t.Fatal("Space did not uncheck the focused task checkbox")
	}
	if node, _ := tt.AccessByRole(ui.RoleCheckBox, "Task"); node.Checked {
		t.Fatal("assistive technology still sees the task checked after Space")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestPreviewAndPortraitCheckboxPixelsMatch(t *testing.T) {
	previewChecked, portraitChecked := ui.NewSignal(true), ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Gap(20)).Children(func() {
			previewTaskCheckbox(previewChecked).Key("preview").Label("Preview task")
			portrait.Checkbox(portraitChecked, "").Key("portrait").Label("Portrait task")
		})
	}, 120, 60)
	tt.Frame()
	preview, previewOK := tt.AccessNamed("Preview task")
	standard, standardOK := tt.AccessNamed("Portrait task")
	if !previewOK || !standardOK || preview.Bounds.W != standard.Bounds.W || preview.Bounds.H != standard.Bounds.H {
		t.Fatalf("checkbox bounds differ: preview=%+v portrait=%+v", preview.Bounds, standard.Bounds)
	}
	img := tt.Image()
	for y := 0; y < int(preview.Bounds.H); y++ {
		for x := 0; x < int(preview.Bounds.W); x++ {
			a := img.RGBAAt(int(preview.Bounds.X)+x, int(preview.Bounds.Y)+y)
			b := img.RGBAAt(int(standard.Bounds.X)+x, int(standard.Bounds.Y)+y)
			if a != b {
				t.Fatalf("checkbox pixel (%d,%d) differs: preview=%v portrait=%v", x, y, a, b)
			}
		}
	}
	uitest.AssertReactiveClean(t, tt)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func TestPreviewBulletAndTaskTextShareOneColumn(t *testing.T) {
	const src = "- Alpha\n- [ ] Beta\n- [x] Gamma\n"
	d := New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 480, 240)
	tt.Frame()
	x := func(source string) float32 {
		t.Helper()
		at := strings.Index(src, source)
		if at < 0 {
			t.Fatalf("%q is not in the fixture", source)
		}
		r, ok := d.RectUTF16(at)
		if !ok {
			t.Fatalf("no position for %q", source)
		}
		return r.X
	}
	bullet := x("Alpha")
	if task := x("Beta"); task != bullet {
		t.Fatalf("task text starts at x=%.2f, bullet text at x=%.2f: the marker columns differ", task, bullet)
	}
	if done := x("Gamma"); done != bullet {
		t.Fatalf("completed task text starts at x=%.2f, bullet text at x=%.2f", done, bullet)
	}
	uitest.AssertReactiveClean(t, tt)
}
