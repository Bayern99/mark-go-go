package nativeeditor

import (
	"image"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestPaintOpeningSkipsOffscreenLineGeometry(t *testing.T) {
	doc := New("# Title\n\n" + strings.Repeat("Paragraph line.\n\n", 80))
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	doc.SetOpeningImage(true, ui.NewBitmap(img))
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 380)
	for range 3 {
		app.Frame()
	}
	doc.SetScrollY(800)
	for range 3 {
		app.Frame()
	}

	heading := doc.preview.document.Block(doc.preview.openingBlock)
	startLine := doc.state.Buffer.Pos(heading.Start).Line
	first, last := doc.state.VisibleLines()
	if startLine+16 >= first || startLine > last {
		t.Fatalf("opening line %d not beyond coarse offscreen range for visible %d..%d", startLine, first, last)
	}
	if doc.preview.documentStale {
		t.Fatal("preview document still marked stale after idle frames")
	}

	doc.state.SetDiagnostics(doc.state.Buffer.Version(), []editor.Diagnostic{{Start: 400, End: 410}})
	doc.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "inserted line\n"})
	if got := doc.state.Diagnostics()[0].Start; got != 400 {
		t.Fatalf("diagnostic mapped before paintOpening = %d, want unsynced 400", got)
	}
	doc.paintOpening(nil, ui.Rect{W: 760, H: 380}, 800)
	if got := doc.state.Diagnostics()[0].Start; got != 400 {
		t.Fatalf("paintOpening synced editor geometry for offscreen opening image: diagnostic start moved to %d", got)
	}
}

func TestPaintOpeningSkipsBelowViewportOpeningLine(t *testing.T) {
	doc := New(strings.Repeat("\n", 30) + "# Title\n\nBody text.\n")
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	doc.SetOpeningImage(true, ui.NewBitmap(img))
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 380)
	for range 3 {
		app.Frame()
	}

	heading := doc.preview.document.Block(doc.preview.openingBlock)
	line := doc.preview.lastSnap.LineOf(heading.Start)
	_, last := doc.state.VisibleLines()
	if line <= last {
		t.Fatalf("opening line %d is not below visible last line %d", line, last)
	}
	if doc.preview.documentStale {
		t.Fatal("preview document still marked stale after idle frames")
	}

	doc.state.SetDiagnostics(doc.state.Buffer.Version(), []editor.Diagnostic{{Start: 400, End: 410}})
	doc.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "inserted line\n"})
	doc.paintOpening(nil, ui.Rect{W: 760, H: 380}, 0)
	if got := doc.state.Diagnostics()[0].Start; got != 400 {
		t.Fatalf("paintOpening synced editor geometry for below-viewport opening image: diagnostic start moved to %d", got)
	}
}

func TestPageMarginTracksWindowWithFixedEditorWidth(t *testing.T) {
	doc := New("Paragraph.\n")
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(500), s.Height(300)) }, 700, 380)
	top := func(width float32) float64 {
		app.Resize(width, 380)
		for range 4 {
			app.Frame()
		}
		r, ok := doc.state.Rect(0)
		if !ok {
			t.Fatal("missing caret")
		}
		return float64(r.Y)
	}
	wide, compact, again := top(700), top(640), top(641)
	if wide-compact != 44-float64(compactPageTopMargin) || again != wide {
		t.Fatalf("first line positions %v, %v, %v", wide, compact, again)
	}
}
