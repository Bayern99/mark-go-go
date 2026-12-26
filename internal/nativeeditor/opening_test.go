package nativeeditor_test

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"runtime"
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

func TestHasOpeningHeadingMatchesPreviewLayoutOnBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   bool
	}{
		{"yaml closed", "---\ntitle: Note\n---\n\n# Inner\n", false},
		{"yaml closed ellipsis", "---\ntitle: Note\n...\n# Inner\n", false},
		{"yaml unclosed", "---\n\n# Title\n", false},
		{"yaml inner blank", "---\na: 1\n\nb: 2\n---\n\n# After\n", false},
		{"toml plus closed", "+++\ntitle = 1\n+++\n\n# Inner\n", false},
		{"toml dash closed", "---toml\ntitle = 1\n---\n\n# Inner\n", false},
		{"toml dash closed with plus fence", "---toml\n=====\n+++\n", true},
		{"toml plus setext fake closed", "+++\n=====\n+++\n", false},
		{"toml plus setext fake closed dots", "+++\n=====\n...\n", true},
		{"toml plus setext fake unclosed", "+++\n=====\n", true},
		{"toml plus inner blank eq closed", "+++\n=====\n\ntitle = 1\n+++\n\n# Section\n", false},
		{"toml dash inner blank eq closed", "---toml\n=====\n\ntitle = 1\n---\n\n# Section\n", false},
		{"toml dash inner blank eq cr", "---toml\r=====\r\rtitle = 1\r---\r\r# Section\r", false},
		{"toml plus cr fake closed", "+++\r=====\r+++\r\r# Section\r", false},
		{"toml plus cr closed", "+++\rtitle = 1\r+++\r\r# Section\r", false},
		{"fw space multi setext", "Title\n\u3000\n=====\n\nBody.\n", true},
		{"nbsp multi setext", "Title\n\u00a0\n=====\n\nBody.\n", true},
		{"fw space only setext", "\u3000\n=====\n\nBody.\n", false},
		{"fw space dashes eq", "\u3000---\n=\n\nBody\n", true},
		{"fw space toml opener closed", "\u3000+++\n=====\n+++\n", false},
		{"atx then fence no blank", "# Title\n```\ncode\n```\n", true},
		{"atx then table no blank", "# Title\n| a | b |\n| - | - |\n", true},
		{"atx then list no blank", "# Title\n- one\n- two\n", true},
		{"atx then paragraph no blank", "# Title\nbody without blank\n", true},
		{"crlf atx", "# Title\r\n\r\nBody\r\n", true},
		{"crlf setext", "Title\r\n=====\r\n\r\n", true},
		{"cr setext", "Title\r=\r\rBody\r", true},
		{"cr atx", "# Title\r\rBody\r", true},
		{"bom atx", "\xef\xbb\xbf# Title\n", false},
		{"bom setext", "\xef\xbb\xbfTitle\n=====\n", false},
		{"bom then blank atx", "\xef\xbb\xbf\n# Title\n", false},
		{"bom line two setext", "\n\xef\xbb\xbf# Title\n===\n", true},
		{"leading ascii blanks", "\n  \n\t\n# Title\n\nBody.", true},
		{"ref def then h1 no blank", "[foo]: https://example.com\n# Title\n", false},
		{"ref def dashes setext", "[a]: /b\n---\n", false},
		{"ref def blank h1", "[foo]: https://example.com\n\n# Title\n", false},
		{"h1 with reference link", "# [Title][ref]\n\n[ref]: https://example.com\n", true},
		{"blockquote h1", "> # Title\n\nBody.", false},
		{"code block h1", "```\n# Title\n```\n", false},
		{"hash alone", "#\n", false},
		{"hash space alone", "# \n", false},
		{"indented code", "    # Title\n", false},
		{"multi line link def before underline", "[foo]: /url\n\"title\nline\"\n=====\n", false},
		{"toml dash closed ellipsis", "---toml\n=====\n...\n", false},
		{"fw space dashes closed ellipsis", "\u3000---\n=====\n...\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := nativeeditor.New(tc.source)
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("unmounted HasOpeningHeading() = %v, want %v", got, tc.want)
			}
			doc.SetOpeningImage(true, nil)
			app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 380)
			app.Frame()
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("mounted HasOpeningHeading() = %v, want %v", got, tc.want)
			}
			uitest.AssertReactiveClean(t, app)
			doc.SetMode(nativeeditor.Markdown)
			app.Frame()
			if !doc.SetMode(nativeeditor.Preview) {
				t.Fatal("SetMode(Preview) from Markdown reported no change")
			}
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("HasOpeningHeading() right after SetMode(Preview) = %v, want %v", got, tc.want)
			}
			app.Frame()
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("HasOpeningHeading() after Preview frame = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHasOpeningHeadingLargeDocumentScansOnlyOpeningPrefix(t *testing.T) {
	warm := nativeeditor.New("warm\n")
	warm.SetMode(nativeeditor.Markdown)
	warm.SetMode(nativeeditor.Preview)
	for _, tc := range []struct {
		name   string
		source string
		want   bool
	}{
		{"atx with blank and many paragraphs", "# Title\n\n" + strings.Repeat("Paragraph line with text.\n\n", 60000), true},
		{"atx followed by code fence without blank line", "# Title\n```\n" + strings.Repeat("log line without blank separators\n", 60000) + "```\n", true},
		{"setext followed by single multi-megabyte line", "Title\n=====\n" + strings.Repeat("x", 3<<20), true},
		{"atx followed by single multi-megabyte line without blank line", "# Title\n" + strings.Repeat("x", 3<<20), true},
		{"pure cr line endings atx without blank line", "# Title\r" + strings.Repeat("body line after cr\r", 150000), true},
		{"pure cr closed toml frontmatter with inner underline", "+++\r=====\r+++\r\r" + strings.Repeat("body line after frontmatter\r\r", 100000), false},
		{"large fenced block without heading", "```\n" + strings.Repeat("log output line\n", 150000), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.source) < 1<<20 {
				t.Fatalf("fixture size = %d, want >= 1 MiB", len(tc.source))
			}
			doc := nativeeditor.New(tc.source)
			doc.SetMode(nativeeditor.Markdown)
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			doc.SetMode(nativeeditor.Preview)
			runtime.ReadMemStats(&after)
			if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 64<<10 {
				t.Fatalf("SetMode(Preview) allocated %d bytes on a %d-byte document, want <= %d (prefix-only scan)", allocated, len(tc.source), 64<<10)
			}
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("HasOpeningHeading() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHasOpeningHeadingAdversarialLongPrefixesAvoidQuadraticAppends(t *testing.T) {
	var refs strings.Builder
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&refs, "[ref%d]: https://example.com/path/%d\n", i, i)
	}
	for _, tc := range []struct {
		name      string
		source    string
		maxAllocs float64
	}{
		{"ten thousand line paragraph without blanks", strings.Repeat("plain log line without blank separators between entries\n", 10000), 2000},
		{"three thousand consecutive link reference definitions", refs.String(), 30000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(5, func() {
				doc := nativeeditor.New(tc.source)
				if doc.HasOpeningHeading() {
					t.Fatal("document without an opening H1 reported HasOpeningHeading true")
				}
			})
			if allocs > tc.maxAllocs {
				t.Fatalf("New allocated %.0f objects, want <= %.0f (linear prefix scan)", allocs, tc.maxAllocs)
			}
		})
	}
}

func TestHasOpeningHeadingMountedCommandEditsSyncBeforeFrame(t *testing.T) {
	t.Run("markdown mounted apply undo redo", func(t *testing.T) {
		doc := nativeeditor.New("Lead paragraph.\n")
		doc.SetOpeningImage(true, nil)
		app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 380)
		app.Frame()
		if !doc.SetMode(nativeeditor.Markdown) {
			t.Fatal("SetMode(Markdown) reported no change")
		}
		app.Frame()
		if err := doc.Apply(doc.Version(), 0, 0, "", "# Title\n\n"); err != nil {
			t.Fatal(err)
		}
		if !doc.HasOpeningHeading() {
			t.Fatal("Apply in mounted Markdown mode left HasOpeningHeading stale before frame")
		}
		if !doc.Undo() {
			t.Fatal("Undo returned false")
		}
		if doc.HasOpeningHeading() {
			t.Fatal("Undo in mounted Markdown mode left HasOpeningHeading true before frame")
		}
		if !doc.Redo() {
			t.Fatal("Redo returned false")
		}
		if !doc.HasOpeningHeading() {
			t.Fatal("Redo in mounted Markdown mode left HasOpeningHeading false before frame")
		}
	})

	t.Run("preview undo and redo inside one update", func(t *testing.T) {
		doc := nativeeditor.New("# Alpha\n")
		run := ui.NewSignal(false)
		ran := false
		app := ui.NewTester(func() {
			doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill))
			ui.Watch(run.Get, func(active, _ bool) {
				if !active {
					return
				}
				ran = true
				if !doc.Undo() || !doc.HasOpeningHeading() {
					t.Error("Undo did not restore heading before layout")
				}
				if !doc.Redo() || doc.HasOpeningHeading() {
					t.Error("Redo did not remove heading before layout")
				}
			})
		}, 760, 380)
		app.Frame()
		if err := doc.Apply(doc.Version(), 0, 2, "# ", ""); err != nil {
			t.Fatal(err)
		}
		app.Frame()
		if doc.HasOpeningHeading() {
			t.Fatal("expected plain text")
		}
		run.Set(true)
		app.Frame()
		if !ran {
			t.Fatal("did not run history commands")
		}
		uitest.AssertReactiveClean(t, app)
	})

	t.Run("preview apply then immediate unmount and remount", func(t *testing.T) {
		doc := nativeeditor.New("# Alpha\n\nBody.\n")
		doc.SetOpeningImage(true, nil)
		show := ui.NewSignal(true)
		app := ui.NewTester(func() {
			ui.Show(show, func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) })
		}, 760, 380)
		app.Frame()
		if !doc.HasOpeningHeading() {
			t.Fatal("expected opening H1 before edit")
		}
		src := doc.Source()
		if err := doc.Apply(doc.Version(), 0, len(src), src, "Plain paragraph.\n"); err != nil {
			t.Fatal(err)
		}
		if doc.HasOpeningHeading() {
			t.Fatal("Apply in mounted Preview mode left HasOpeningHeading stale before frame")
		}
		show.Set(false)
		app.Frame()
		if doc.HasOpeningHeading() {
			t.Fatal("unmounting after Apply reverted HasOpeningHeading to stale true")
		}
		show.Set(true)
		app.Frame()
		if doc.HasOpeningHeading() {
			t.Fatal("remounting after Apply showed stale HasOpeningHeading true")
		}
		uitest.AssertReactiveClean(t, app)
	})
}

func TestHasOpeningHeadingRefreshesAfterMarkdownTypingBeforeFrame(t *testing.T) {
	for _, tc := range []struct {
		name      string
		source    string
		end       int
		typed     string
		stale     bool
		want      bool
		unmounted bool
	}{
		{"typing new h1 in markdown mounted", "Lead paragraph.\n", 0, "# Title\n\n", false, true, false},
		{"removing h1 in markdown mounted", "# Title\n\nBody.\n", len("# Title"), "Plain", true, false, false},
		{"typing new h1 in markdown then unmounted switch", "Lead paragraph.\n", 0, "# Title\n\n", false, true, true},
		{"removing h1 in markdown then unmounted switch", "# Title\n\nBody.\n", len("# Title"), "Plain", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := nativeeditor.New(tc.source)
			doc.SetOpeningImage(true, nil)
			show := ui.NewSignal(true)
			app := ui.NewTester(func() {
				ui.Show(show, func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() })
			}, 760, 380)
			app.Frame()
			doc.SetMode(nativeeditor.Markdown)
			app.Frame()
			if err := doc.SelectUTF16(0, tc.end); err != nil {
				t.Fatal(err)
			}
			app.Type(tc.typed)
			app.Frame()
			if got := doc.HasOpeningHeading(); got != tc.stale {
				t.Fatalf("Markdown mode HasOpeningHeading() before switching back = %v, want stale value %v", got, tc.stale)
			}
			if tc.unmounted {
				show.Set(false)
				app.Frame()
			}
			if !doc.SetMode(nativeeditor.Preview) {
				t.Fatal("SetMode(Preview) reported no change")
			}
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("HasOpeningHeading() immediately after SetMode(Preview) = %v, want %v", got, tc.want)
			}
			app.Frame()
			if got := doc.HasOpeningHeading(); got != tc.want {
				t.Fatalf("HasOpeningHeading() after Preview frame = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHasOpeningHeadingUnmountedApplyUndoRedoAndRemount(t *testing.T) {
	doc := nativeeditor.New("")
	if err := doc.Apply(doc.Version(), 0, 0, "", "# Title\n\nBody.\n"); err != nil {
		t.Fatal(err)
	}
	if !doc.HasOpeningHeading() {
		t.Fatal("unmounted Apply inserting an H1 left HasOpeningHeading false")
	}
	if !doc.Undo() {
		t.Fatal("Undo after Apply returned false")
	}
	if doc.HasOpeningHeading() {
		t.Fatal("unmounted Undo of an inserted H1 kept HasOpeningHeading true")
	}
	if !doc.Redo() {
		t.Fatal("Redo after Undo returned false")
	}
	if !doc.HasOpeningHeading() {
		t.Fatal("unmounted Redo of an inserted H1 left HasOpeningHeading false")
	}

	src := doc.Source()
	if err := doc.Apply(doc.Version(), 0, len(src), src, "Plain paragraph.\n"); err != nil {
		t.Fatal(err)
	}
	if doc.HasOpeningHeading() {
		t.Fatal("unmounted Apply removing the H1 kept HasOpeningHeading true")
	}

	mounted := nativeeditor.New("Lead paragraph.\n")
	mounted.SetOpeningImage(true, nil)
	show := ui.NewSignal(true)
	app := ui.NewTester(func() {
		ui.Show(show, func() {
			mounted.View(false).Style(s.Width(s.Fill), s.Height(s.Fill))
		}, func() {
			ui.Text("GenUI view")
		})
	}, 760, 380)
	app.Frame()
	if mounted.HasOpeningHeading() {
		t.Fatal("expected Lead paragraph to have no H1")
	}
	show.Set(false)
	app.Frame()
	if err := mounted.Apply(mounted.Version(), 0, 0, "", "# Title\n\n"); err != nil {
		t.Fatal(err)
	}
	if !mounted.HasOpeningHeading() {
		t.Fatal("Apply while document field is unmounted (mode stays Preview) left HasOpeningHeading stale")
	}
	if !mounted.Undo() {
		t.Fatal("Undo while document field is unmounted returned false")
	}
	if mounted.HasOpeningHeading() {
		t.Fatal("Undo while document field is unmounted left HasOpeningHeading true")
	}
	show.Set(true)
	app.Frame()
	if mounted.HasOpeningHeading() {
		t.Fatal("remounting after unmounted Undo flipped HasOpeningHeading to true")
	}
}
