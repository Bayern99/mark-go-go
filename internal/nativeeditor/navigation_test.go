package nativeeditor_test

import (
	"image/color"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const navigationFoldSource = "# Heading\n\nBody text.\n"

func TestSetextFoldHidesTheBodyAndLeavesTheNextHeadingVisible(t *testing.T) {
	for _, tail := range []string{"", "\n", "\n\n# Next\n\nLater."} {
		source := "Title\n=====\n\nBody." + tail
		d := nativeeditor.New(source)
		app := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 420)
		if err := app.Click("Fold Title"); err != nil {
			t.Fatal(err)
		}
		preview, ok := app.AccessNamed("Markdown Preview")
		if !ok || strings.Contains(preview.Value, "Body.") || strings.Contains(preview.Value, "=====") {
			t.Fatalf("folded Setext reading contains the hidden source: %q", preview.Value)
		}
		if strings.Contains(tail, "Next") && !strings.Contains(preview.Value, "Later.") {
			t.Fatalf("fold hid the following section: %q", preview.Value)
		}
		if err := app.Click("Expand Title"); err != nil {
			t.Fatal(err)
		}
		preview, _ = app.AccessNamed("Markdown Preview")
		if !strings.Contains(preview.Value, "Body.") || strings.Contains(preview.Value, "=====") || d.Source() != source {
			t.Fatalf("expanding did not restore the body with source intact: %q / %q", preview.Value, d.Source())
		}
		uitest.AssertReactiveClean(t, app)
	}
}

func TestFoldedHeadingIdentityAndRevealSurviveHiddenAncestors(t *testing.T) {
	const source = "# A\n\n## Repeat\n\nAlpha body.\n\n# B\n\n## Repeat\n\nBeta body.\n"
	var saved string
	open := func() (*nativeeditor.Document, *ui.Tester) {
		d := nativeeditor.New(source)
		d.SetReadingPreferences(saved, "", func(key, value string) {
			if key == "folds" {
				saved = value
			}
		})
		return d, ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 760, 560)
	}
	d, app := open()
	alpha, beta := strings.Index(source, "Alpha body."), strings.Index(source, "Beta body.")
	for _, body := range []int{alpha, beta} {
		if err := d.SelectUTF16(body, body); err != nil {
			t.Fatal(err)
		}
		app.Key(ui.Cmd|ui.Alt, ui.KeyLeft)
	}
	if err := app.Click("Fold A"); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"folded", "reopened"} {
		if stage == "reopened" {
			d, app = open()
		}
		if _, visible := d.RectUTF16(beta); visible {
			t.Fatalf("%s document showed the wrong Repeat body", stage)
		}
	}
	if err := d.Reveal(alpha); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if r, visible := d.RectUTF16(alpha); !visible || r.Y < 0 || r.Y >= 560 {
		t.Fatalf("one Reveal did not land inside both folded ancestors: %v, %v", r, visible)
	}
	if _, visible := d.RectUTF16(beta); visible {
		t.Fatal("Reveal expanded the unrelated section with the same title")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestBackspaceKeepsASelectionAtAFoldBoundary(t *testing.T) {
	const source = "# First\n\nHidden.\n\n# Next\n\nBody.\n"
	d := nativeeditor.New(source)
	app := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 760, 420)
	if err := app.Click("Fold First"); err != nil {
		t.Fatal(err)
	}
	start := strings.Index(source, "# Next")
	if err := d.SelectUTF16(start+len("# Next"), start); err != nil {
		t.Fatal(err)
	}
	app.Key(0, ui.KeyBackspace)
	if want := strings.Replace(source, "# Next", "", 1); d.Source() != want {
		t.Fatalf("Backspace at the boundary did not delete the selected text: %q", d.Source())
	}
}

func navigationFoldPreview(preferences ui.Preferences, autoFocus bool) (*nativeeditor.Document, *ui.Tester) {
	return navigationFoldPreviewMode(preferences, autoFocus, false)
}

func navigationFoldPreviewMode(preferences ui.Preferences, autoFocus, readOnly bool) (*nativeeditor.Document, *ui.Tester) {
	d := nativeeditor.New(navigationFoldSource)
	body := strings.Index(navigationFoldSource, "Body")
	if err := d.SelectUTF16(body, body); err != nil {
		panic(err)
	}
	tt := ui.NewTesterWith(func() {
		view := d.View(readOnly).Style(s.Width(s.Fill), s.Height(s.Fill))
		if autoFocus {
			view.AutoFocus()
		}
	}, 740, 420, ui.TesterOptions{Preferences: preferences})
	tt.Frame()
	return d, tt
}

func navigationFoldMarkVisible(t *testing.T, tt *ui.Tester, label string) bool {
	t.Helper()
	button, ok := tt.AccessNamed(label)
	if !ok {
		t.Fatalf("missing fold control %q", label)
	}
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	ink := color.RGBA{R: tok.Colors.Ink.R, G: tok.Colors.Ink.G, B: tok.Colors.Ink.B, A: 255}
	ink3 := color.RGBA{R: tok.Colors.Ink3.R, G: tok.Colors.Ink3.G, B: tok.Colors.Ink3.B, A: 255}
	cx, cy := button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2
	img := tt.Image()
	for y := int(cy - 6); y <= int(cy+6); y++ {
		for x := int(cx - 6); x <= int(cx+6); x++ {
			pixel := img.RGBAAt(x, y)
			if pixel == ink || pixel == ink3 {
				return true
			}
		}
	}
	return false
}

func navigationFoldButtonCenter(t *testing.T, tt *ui.Tester, label string) (float32, float32) {
	t.Helper()
	button, ok := tt.AccessNamed(label)
	if !ok {
		t.Fatalf("missing fold control %q", label)
	}
	return button.Bounds.X + button.Bounds.W/2, button.Bounds.Y + button.Bounds.H/2
}

func TestFoldMarkRestingVisibilityPreservesGeometryAndHitTarget(t *testing.T) {
	d, tt := navigationFoldPreview(ui.Preferences{}, false)
	headingBefore, ok := d.RectUTF16(2)
	if !ok {
		t.Fatal("missing heading rectangle")
	}
	buttonBefore, ok := tt.AccessNamed("Fold Heading")
	if !ok {
		t.Fatal("missing expanded fold control")
	}
	if navigationFoldMarkVisible(t, tt, "Fold Heading") {
		t.Fatal("expanded fold mark is visible while the caret is outside its heading")
	}

	x, y := navigationFoldButtonCenter(t, tt, "Fold Heading")
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	if !navigationFoldMarkVisible(t, tt, "Fold Heading") {
		t.Fatal("hovering the fold hit target did not reveal its mark")
	}
	headingHovered, _ := d.RectUTF16(2)
	buttonHovered, _ := tt.AccessNamed("Fold Heading")
	if headingHovered != headingBefore || buttonHovered.Bounds != buttonBefore.Bounds {
		t.Fatalf("revealing the mark moved the heading or hit target: heading %v -> %v, button %v -> %v", headingBefore, headingHovered, buttonBefore.Bounds, buttonHovered.Bounds)
	}

	tt.Press(ui.Point{X: x, Y: y}, 0)
	if !navigationFoldMarkVisible(t, tt, "Fold Heading") {
		t.Fatal("pressing the fold hit target did not reveal its mark")
	}
	tt.Release(ui.Point{X: x, Y: y})
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Frame()
	if !navigationFoldMarkVisible(t, tt, "Expand Heading") {
		t.Fatal("collapsed fold mark is not permanently visible")
	}
	headingFolded, _ := d.RectUTF16(2)
	buttonFolded, ok := tt.AccessNamed("Expand Heading")
	if !ok {
		t.Fatal("clicking the hidden-at-rest control did not fold the section")
	}
	if headingFolded != headingBefore || buttonFolded.Bounds != buttonBefore.Bounds {
		t.Fatalf("folding moved the heading or hit target: heading %v -> %v, button %v -> %v", headingBefore, headingFolded, buttonBefore.Bounds, buttonFolded.Bounds)
	}
	if err := tt.Click("Expand Heading"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Fold Heading"); !ok {
		t.Fatal("clicking the collapsed control did not expand the section")
	}
}

func TestFoldMarkAppearsForKeyboardFocusAndActivates(t *testing.T) {
	_, tt := navigationFoldPreviewMode(ui.Preferences{}, false, true)
	if navigationFoldMarkVisible(t, tt, "Fold Heading") {
		t.Fatal("expanded fold mark is visible before keyboard focus")
	}
	focused := false
	for range 8 {
		button, _ := tt.AccessNamed("Fold Heading")
		focused = button.Focused
		if focused {
			break
		}
		tt.Key(0, ui.KeyTab)
	}
	if !focused {
		t.Fatal("Tab never focused the fold control")
	}
	if !navigationFoldMarkVisible(t, tt, "Fold Heading") {
		button, _ := tt.AccessNamed("Fold Heading")
		t.Fatalf("keyboard-focused fold control did not reveal its mark: %+v", button)
	}
	tt.Key(0, ui.KeySpace)
	if _, ok := tt.Find("Expand Heading"); !ok {
		t.Fatal("Space did not fold the keyboard-focused section")
	}
	if !navigationFoldMarkVisible(t, tt, "Expand Heading") {
		t.Fatal("keyboard-folded section has no visible mark")
	}
	tt.Key(0, ui.KeySpace)
	if _, ok := tt.Find("Fold Heading"); !ok {
		t.Fatal("Space did not expand the keyboard-focused section")
	}
}

func TestFoldMarkAppearsWithoutHoverCapability(t *testing.T) {
	_, tt := navigationFoldPreview(ui.Preferences{NoHover: true}, false)
	if !navigationFoldMarkVisible(t, tt, "Fold Heading") {
		t.Fatal("expanded fold mark is hidden on a device without hover")
	}
}

func TestFoldMarkFollowsKeyboardCaretAndSelectionOnHeading(t *testing.T) {
	t.Run("keyboard caret", func(t *testing.T) {
		_, tt := navigationFoldPreview(ui.Preferences{}, true)
		if navigationFoldMarkVisible(t, tt, "Fold Heading") {
			t.Fatal("expanded fold mark is visible while the caret is in the body")
		}
		tt.Key(0, ui.KeyUp)
		tt.Frame()
		if navigationFoldMarkVisible(t, tt, "Fold Heading") {
			t.Fatal("expanded fold mark is visible while the caret is on the intervening blank line")
		}
		tt.Key(0, ui.KeyUp)
		tt.Frame()
		if !navigationFoldMarkVisible(t, tt, "Fold Heading") {
			t.Fatal("moving the keyboard caret onto the heading did not reveal its mark")
		}
		tt.Key(ui.Cmd|ui.Alt, ui.KeyLeft)
		tt.Frame()
		if _, ok := tt.Find("Expand Heading"); !ok {
			t.Fatal("fold shortcut did not collapse the section")
		}
		tt.Key(ui.Cmd|ui.Alt, ui.KeyRight)
		tt.Frame()
		if _, ok := tt.Find("Fold Heading"); !ok {
			t.Fatal("expand shortcut did not reopen the section")
		}
	})

	t.Run("selection", func(t *testing.T) {
		d, tt := navigationFoldPreview(ui.Preferences{}, false)
		if err := d.SelectUTF16(2, 5); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !navigationFoldMarkVisible(t, tt, "Fold Heading") {
			t.Fatal("selecting heading text did not reveal its expanded fold mark")
		}
	})
}
