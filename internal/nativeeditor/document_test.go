package nativeeditor_test

import (
	"bytes"
	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestSourceTransactionsAndUTF16Anchors(t *testing.T) {
	const source = "甲🎵e\u0301\r\n_two_ **two**\n"
	d := nativeeditor.New(source)
	if err := d.SelectUTF16(8, 3); err != nil {
		t.Fatal(err)
	}
	if a, z := d.SelectionUTF16(); a != 8 || z != 3 {
		t.Fatalf("backwards selection %d,%d", a, z)
	}
	for _, bad := range []int{-1, 2, 6, 100} {
		if d.SelectUTF16(0, bad) == nil {
			t.Errorf("accepted invalid anchor %d", bad)
		}
	}
	rev := d.Version()
	start := len("甲🎵e\u0301\r\n_two_ **")
	if err := d.Apply(rev, start, start+3, "two", "乙"); err != nil {
		t.Fatal(err)
	}
	want := "甲🎵e\u0301\r\n_two_ **乙**\n"
	if d.Source() != want {
		t.Fatalf("edit changed other bytes %q", d.Source())
	}
	for _, run := range []func() error{
		func() error { return d.Apply(rev, start, start+3, "乙", "A") },
		func() error { return d.Apply(d.Version(), start, start+3, "two", "A") },
		func() error { return d.Apply(d.Version(), 1, 2, d.Source()[1:2], "B") },
	} {
		if run() == nil || d.Source() != want {
			t.Fatal("unexpected successful write")
		}
	}
	if !d.Undo() || d.Source() != source || d.CanUndo() {
		t.Fatal("proposal did not undo in one step")
	}
	if !d.Redo() || d.Source() != want {
		t.Fatal("redo did not restore exact bytes")
	}
}

func TestContinuousEditingAcrossModes(t *testing.T) {
	d := nativeeditor.New("**甲🎵乙** and _two_\r\n")
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 560, 320)
	tt.Frame()
	if d.Mode() != nativeeditor.Preview {
		t.Fatal("expected Preview initially")
	}
	if err := d.SelectUTF16(3, 5); err != nil {
		t.Fatal(err)
	}
	tt.Type("新")
	tt.Frame()
	const first = "**甲新乙** and _two_\r\n"
	if d.Source() != first {
		t.Fatalf("preview changed %q", d.Source())
	}
	d.SetMode(nativeeditor.Markdown)
	tt.Frame()
	tt.Type("加")
	tt.Frame()
	const second = "**甲新加乙** and _two_\r\n"
	if d.Source() != second {
		t.Fatalf("source changed %q", d.Source())
	}
	d.SetMode(nativeeditor.Preview)
	tt.Frame()
	for _, want := range []string{first, "**甲🎵乙** and _two_\r\n"} {
		tt.Command("undo")
		tt.Frame()
		if d.Source() != want {
			t.Fatalf("undo got %q; want %q", d.Source(), want)
		}
	}
	for _, want := range []string{first, second} {
		tt.Command("redo")
		tt.Frame()
		if d.Source() != want {
			t.Fatalf("redo got %q; want %q", d.Source(), want)
		}
	}
}

func TestPasteKeepsMixedEndingsInMarkdown(t *testing.T) {
	d := nativeeditor.New("left\r\nright\n")
	d.SetMode(nativeeditor.Markdown)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 480, 260)
	tt.Frame()
	if err := d.SelectUTF16(6, 6); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboard("a\nb\rc\r\n")
	tt.Command("paste")
	if want := "left\r\na\nb\rc\r\nright\n"; d.Source() != want {
		t.Fatalf("pasted %q, want %q", d.Source(), want)
	}
	if !d.Undo() || d.Source() != "left\r\nright\n" {
		t.Fatal("Undo failed to restore paste")
	}
}

func TestRawEditsSpliceBytesAcrossLineEndings(t *testing.T) {
	for _, src := range []string{"\r\n\n\r", "a\rX\n\rb\nc", "\r\n\r\n", "\rQ\nR\n"} {
		for a := 0; a <= len(src); a++ {
			for z := a; z <= len(src); z++ {
				for _, insert := range []string{"", "X", "\n", "\r", "\r\n", "\r\n\r", "Q\r\nR\n"} {
					d := nativeeditor.New(src)
					want := src[:a] + insert + src[z:]
					if err := d.Apply(d.Version(), a, z, src[a:z], insert); err != nil || d.Source() != want {
						t.Fatalf("%q[%d:%d] + %q produced %q instead of %q: %v", src, a, z, insert, d.Source(), want, err)
					}
					if want != src && (!d.Undo() || d.Source() != src || !d.Redo() || d.Source() != want) {
						t.Fatalf("history %q[%d:%d] + %q -> %q", src, a, z, insert, d.Source())
					}
				}
			}
		}
	}
}

func TestSelectionUTF16CacheInvalidatesOnEditSelectionAndReload(t *testing.T) {
	d := nativeeditor.New("abcd tail")
	if err := d.SelectUTF16(5, 5); err != nil {
		t.Fatal(err)
	}
	a1, z1 := d.SelectionUTF16()
	a2, z2 := d.SelectionUTF16()
	if a1 != 5 || z1 != 5 || a2 != 5 || z2 != 5 {
		t.Fatalf("initial selection = (%d,%d), cached = (%d,%d); want (5,5)", a1, z1, a2, z2)
	}
	if err := d.SelectUTF16(2, 7); err != nil {
		t.Fatal(err)
	}
	if a, z := d.SelectionUTF16(); a != 2 || z != 7 {
		t.Fatalf("updated selection = (%d,%d); want (2,7)", a, z)
	}
	if err := d.SelectUTF16(5, 5); err != nil {
		t.Fatal(err)
	}
	if a, z := d.SelectionUTF16(); a != 5 || z != 5 {
		t.Fatalf("pre-edit selection = (%d,%d); want (5,5)", a, z)
	}
	if err := d.Apply(d.Version(), 0, 4, "abcd", "😀"); err != nil {
		t.Fatal(err)
	}
	if a, z := d.SelectionUTF16(); a != 3 || z != 3 {
		t.Fatalf("post-surrogate-edit selection = (%d,%d); want (3,3)", a, z)
	}
	d.Reload("😀xy")
	if err := d.SelectUTF16(3, 4); err != nil {
		t.Fatal(err)
	}
	if a, z := d.SelectionUTF16(); a != 3 || z != 4 {
		t.Fatalf("post-reload selection = (%d,%d); want (3,4)", a, z)
	}
}

func TestDocumentReloadInMarkdownRepaintsPixels(t *testing.T) {
	doc := nativeeditor.New("# Alpha\n\nFirst file body text before reload.\n\nMore original content.\n")
	doc.SetMode(nativeeditor.Markdown)
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 380)
	for range 4 {
		app.Frame()
	}
	before := app.Image()
	doc.Reload("# Completely Reloaded Title\n\nBrand new body content after external reload with wider lines.\n")
	for range 4 {
		app.Frame()
	}
	if bytes.Equal(before.Pix, app.Image().Pix) {
		t.Fatal("Document.Reload in Markdown mode kept the old pixels")
	}
}

func TestDocumentApplyFollowedByRectUTF16RepaintsPixels(t *testing.T) {
	const source = "# Alpha\n\nFirst body paragraph text.\n\nSecond block.\n"
	doc := nativeeditor.New(source)
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 380)
	for range 4 {
		app.Frame()
	}
	before := app.Image()
	start := len("# Alpha\n\n")
	const expected = "First body paragraph text."
	if err := doc.Apply(doc.Version(), start, start+len(expected), expected, "Replaced paragraph with much wider content for pixel refresh."); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.RectUTF16(start); !ok {
		t.Fatal("RectUTF16 returned no rect after Apply")
	}
	for range 4 {
		app.Frame()
	}
	if bytes.Equal(before.Pix, app.Image().Pix) {
		t.Fatal("Document.Apply followed by RectUTF16 kept the old pixels")
	}
}
