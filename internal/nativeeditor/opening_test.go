package nativeeditor_test

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func openingTestPlate() *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 24, 16))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 122, G: 178, B: 158, A: 255}), image.Point{}, draw.Src)
	return ui.NewBitmap(img)
}

func TestOpeningImageLoadsWithoutMovingTheEditableTitleAndBody(t *testing.T) {
	const title = "The Sound of a Room 山间回声"
	source := "# " + title + "\n\nFirst paragraph.\n\n" + strings.Repeat("More notes from the room.\n\n", 20)
	doc := nativeeditor.New(source)
	doc.SetOpeningImage(true, nil)
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 760, 380)
	app.Frame()
	app.Frame()
	heading := previewRectBefore(t, doc, source, title)
	body := previewRectBefore(t, doc, source, "First paragraph.")
	if heading.Y <= 0 || heading.Y+heading.H >= 150 || body.Y < 150 {
		t.Fatalf("opening heading %v and body %v should sit inside and below the image", heading, body)
	}
	plain := app.Image().RGBAAt(8, 75)
	doc.SetOpeningImage(true, openingTestPlate())
	app.Frame()
	if got := app.Image().RGBAAt(8, 75); got == plain {
		t.Fatal("the image did not appear behind the opening title")
	}
	if got := previewRectBefore(t, doc, source, title); got != heading {
		t.Errorf("loading moved the title from %v to %v", heading, got)
	}
	if got := previewRectBefore(t, doc, source, "First paragraph."); got != body {
		t.Errorf("loading moved the body from %v to %v", body, got)
	}
	if got := app.Image().RGBAAt(8, int(body.Y)); got != plain {
		t.Errorf("image extends behind the first paragraph: %v, want paper %v", got, plain)
	}

	doc.SetScrollY(170)
	app.Frame()
	if got := app.Image().RGBAAt(8, 75); got != plain {
		t.Fatalf("scrolled illustration remains on screen: %v, want %v", got, plain)
	}
	doc.SetScrollY(0)
	app.Frame()
	if err := app.Click("Fold " + title); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Expand " + title); err != nil {
		t.Fatal(err)
	}
	if err := doc.SelectUTF16(2, 5); err != nil {
		t.Fatal(err)
	}
	app.Type("甲")
	app.Frame()
	if want := strings.Replace(source, "# The", "# 甲", 1); doc.Source() != want {
		t.Fatalf("typing in the opening changed the buffer to %q, want %q", doc.Source(), want)
	}
	if !doc.Undo() || doc.Source() != source {
		t.Fatal("undo did not restore the title's Markdown")
	}
	doc.SetMode(nativeeditor.Markdown)
	app.Frame()
	if got := app.Image().RGBAAt(8, 75); got != plain {
		t.Errorf("Markdown mode painted the opening image: %v, want paper %v", got, plain)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestOpeningImageOnlyDecoratesAnInitialTopLevelTitle(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         bool
	}{
		{"atx heading", "# Title\n\nBody.", true},
		{"setext heading", "Title\n=====\n\nBody.", true},
		{"leading blank", "\n# Title\n\nBody.", true},
		{"second level", "## Title\n\nBody.", false},
		{"quoted title", "> # Title\n\nBody.", false},
		{"after paragraph", "Lead.\n\n# Title\n\nBody.", false},
		{"after metadata card", "---\nstatus: draft\n---\n\n# Title\n\nBody.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := nativeeditor.New(tc.source)
			app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 360)
			app.Frame()
			before := app.Image().RGBAAt(8, 75)
			doc.SetOpeningImage(true, openingTestPlate())
			app.Frame()
			if changed := app.Image().RGBAAt(8, 75) != before; changed != tc.want {
				t.Errorf("opening image present = %t, want %t", changed, tc.want)
			}
			if tc.want {
				if got := previewRectBefore(t, doc, tc.source, "Body."); got.Y < 150 {
					t.Errorf("body at %v overlaps opening image", got)
				}
			}
		})
	}
}

func TestOpeningImageLeavesRoomForTheFirstLineWhenTheTitleWraps(t *testing.T) {
	const source = "# 工作空间的声音：从一间空屋开始\n\nNotes."
	doc := nativeeditor.New(source)
	doc.SetOpeningImage(true, openingTestPlate())
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 1120, 380)
	sample := func(width int, wrapped bool) uint8 {
		t.Helper()
		app.Resize(float32(width), 380)
		app.Frame()
		first := previewRectBefore(t, doc, source, "工作")
		last := previewRectBefore(t, doc, source, "始")
		if (last.Y > first.Y) != wrapped {
			t.Fatalf("at width %d the title runs from %v to %v, want wrapped = %t", width, first, last, wrapped)
		}
		return app.Image().RGBAAt(width*4/5, int(first.Y)-4).R
	}
	wide := sample(1120, false)
	narrow := sample(480, true)
	if narrow <= wide {
		t.Fatalf("the plate did not fade behind the wrapped heading: red channel %d, originally %d", narrow, wide)
	}
	if restored := sample(1120, false); restored != wide {
		t.Errorf("the plate stayed faded after widening: got %d, want %d", restored, wide)
	}
}

func TestOpeningImageFollowsTheWholeSetextTitleAfterBlankLines(t *testing.T) {
	source := strings.Repeat("\n", 9) + "Title line\nTitle continuation\n=====\n\nBody text.\n"
	doc := nativeeditor.New(source)
	doc.SetOpeningImage(true, nil)
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 600)
	first := previewRectBefore(t, doc, source, "Title line")
	last := previewRectBefore(t, doc, source, "Title continuation")
	if first.Y <= 150 || last.Y <= first.Y || first.H != last.H {
		t.Fatalf("the title must follow the blank lines with equal line heights, got %v and %v", first, last)
	}
	y := int(first.Y + 8)
	paper := app.Image().RGBAAt(8, y)
	doc.SetOpeningImage(true, openingTestPlate())
	app.Frame()
	if got := app.Image().RGBAAt(8, y); got == paper {
		t.Fatal("the image stayed at the top of the document instead of following the title")
	}
	if got := previewRectBefore(t, doc, source, "Title continuation"); got != last {
		t.Fatalf("loading the image moved the title continuation from %v to %v", last, got)
	}
}

func TestOpeningImageStopsRequestingFramesWhenIdle(t *testing.T) {
	for _, tc := range []struct {
		name    string
		source  string
		enabled bool
		scrollY float32
	}{
		{"art_off", "# Title\n\nBody.\n", false, 0},
		{"no_h1_art_on", "## Subtitle\n\nBody.\n", true, 0},
		{"h1_art_on_visible", "# Title\n\nBody.\n", true, 0},
		{"h1_art_on_scrolled_offscreen", "# Title\n\n" + strings.Repeat("Paragraph line.\n\n", 80), true, 800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := nativeeditor.New(tc.source)
			if tc.enabled {
				doc.SetOpeningImage(true, openingTestPlate())
			}
			app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 380)
			app.Frame()
			if tc.scrollY > 0 {
				doc.SetScrollY(tc.scrollY)
			}
			for range 4 {
				app.Frame()
			}
			for i := range 8 {
				if app.FrameRequested() {
					t.Fatalf("idle frame %d after settling still requested another frame", i)
				}
				app.Frame()
			}
		})
	}
}

func TestOpeningImageBottomFadeSurvivesDeepFoldScroll(t *testing.T) {
	makeView := func(hiddenLines int, art bool) (*nativeeditor.Document, *ui.Tester) {
		source := "# Title\n\n" + strings.Repeat("Hidden section line.\n", hiddenLines) + "\n# Second\n\n" +
			strings.Repeat("Paragraph after the second heading.\n\n", 40)
		doc := nativeeditor.New(source)
		doc.SetOpeningImage(art, openingTestPlate())
		app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 380)
		for range 3 {
			app.Frame()
		}
		if err := app.Click("Fold Title"); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			app.Frame()
		}
		doc.SetScrollY(141)
		for range 3 {
			app.Frame()
		}
		if got := doc.ScrollY(); got != 141 {
			t.Fatalf("scrollY = %v, want 141", got)
		}
		return doc, app
	}
	_, shortFold := makeView(3, true)
	_, deepFold := makeView(30, true)
	_, plain := makeView(30, false)
	for _, y := range []int{1, 3, 6} {
		for _, x := range []int{4, 12, 24} {
			want := shortFold.Image().RGBAAt(x, y)
			if want == plain.Image().RGBAAt(x, y) {
				t.Fatalf("short fold reference has no opening image at (%d,%d): %v", x, y, want)
			}
			if got := deepFold.Image().RGBAAt(x, y); got != want {
				t.Fatalf("deep fold opening fade at (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestHasOpeningHeadingTracksPreviewTitleWithoutSelfWake(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   bool
	}{
		{"yaml frontmatter", "---\ntitle: Note\n---\n\n# Inner\n", false},
		{"h2 first", "## Subtitle\n\nBody.\n", false},
		{"empty", "", false},
		{"opening h1", "# Title\n\nBody.\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := nativeeditor.New(tc.source)
			doc.SetOpeningImage(true, nil)
			app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 380)
			app.Frame()
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("HasOpeningHeading() = %v, want %v", got, tc.want)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}

	doc := nativeeditor.New("")
	doc.SetOpeningImage(true, nil)
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 760, 380)
	app.Frame()
	app.Type("# 标题")
	app.Frame()
	if !doc.HasOpeningHeading() {
		t.Fatalf("typing a title left HasOpeningHeading false, source %q", doc.Source())
	}
	for range 4 {
		app.Frame()
	}
	for i := range 5 {
		if app.FrameRequested() {
			t.Fatalf("idle frame %d after HasOpeningHeading settled still requested a frame", i)
		}
		app.Frame()
	}
	src := doc.Source()
	if err := doc.Apply(doc.Version(), 0, len(src), src, ""); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if doc.HasOpeningHeading() {
		t.Fatal("clearing the title kept HasOpeningHeading true")
	}
}

func TestHasOpeningHeadingIsStructuralBeforeMountAndAcrossModes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   bool
	}{
		{"atx heading", "# Title\n\nBody.", true},
		{"setext heading", "Title\n=====\n\nBody.", true},
		{"wrapped setext heading", "Title line\nTitle continuation\n=====\n\nBody.", true},
		{"leading blanks", "\n  \n\t\n# Title\n\nBody.", true},
		{"hash alone", "#\n", false},
		{"second level", "## Title\n\nBody.", false},
		{"quoted title", "> # Title\n\nBody.", false},
		{"after paragraph", "Lead.\n\n# Title\n\nBody.", false},
		{"yaml frontmatter", "---\nstatus: draft\n---\n\n# Title\n", false},
		{"yaml frontmatter with inner blank line", "---\nstatus: draft\n\ntitle: x\n---\n\n# Title\n", false},
		{"toml frontmatter", "+++\ntitle = 1\n+++\n\n# Title\n", false},
		{"toml delimiter without closing fence", "+++\n\n# Title\n", false},
		{"dashes without closing fence", "---\n\n# Title\n", false},
		{"empty", "", false},
		{"only blanks", "\n\n  \n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := nativeeditor.New(tc.source)
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("unmounted HasOpeningHeading() = %v, want %v", got, tc.want)
			}
			doc.SetOpeningImage(false, nil)
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("SetOpeningImage(false) before mount changed HasOpeningHeading to %v, want %v", got, tc.want)
			}
			app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 360)
			app.Frame()
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("mounted HasOpeningHeading() = %v, want %v", got, tc.want)
			}
			doc.SetOpeningImage(false, nil)
			app.Frame()
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("mounted SetOpeningImage(false) changed HasOpeningHeading to %v, want %v", got, tc.want)
			}
			doc.SetMode(nativeeditor.Markdown)
			app.Frame()
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("Markdown mode reset HasOpeningHeading to %v, want %v", got, tc.want)
			}
			doc.SetMode(nativeeditor.Preview)
			app.Frame()
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("returning to Preview left HasOpeningHeading %v, want %v", got, tc.want)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestHasOpeningHeadingReloadBeforeMount(t *testing.T) {
	doc := nativeeditor.New("Lead paragraph.\n\n# Later\n")
	if doc.HasOpeningHeading() {
		t.Fatal("document with a later H1 reported an opening heading")
	}
	doc.Reload("# Reloaded\n\nBody.\n")
	if !doc.HasOpeningHeading() {
		t.Fatal("Reload with an H1 before mount did not set HasOpeningHeading")
	}
	doc.Reload("## Second\n\nBody.\n")
	if doc.HasOpeningHeading() {
		t.Fatal("Reload with an H2 kept HasOpeningHeading true")
	}
}
