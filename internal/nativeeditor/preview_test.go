package nativeeditor_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestRenderedPreviewAcceptsPointerInputAndCrossBlockSelection(t *testing.T) {
	const src = "# Read\r\n\r\n- **音乐** and _echo_ &amp; \\*\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 600, 400)
	tt.Frame()
	node, ok := tt.AccessNamed("Markdown Preview")
	if !ok || node.Value != "Read\n\n• 音乐 and echo & *\n" {
		t.Fatalf("accessible Preview %q %v", node.Value, ok)
	}
	at := func(before string) ui.Rect {
		p := strings.Index(src, before)
		if p < 0 {
			t.Fatal(before)
		}
		r, ok := d.RectUTF16(utf8.RuneCountInString(src[:p]))
		if !ok {
			t.Fatalf("position missing for %q", before)
		}
		return r
	}
	begin, end := at("Read"), at("乐")
	tt.Press(ui.Point{X: begin.X + .1, Y: begin.Y + begin.H/2}, 0)
	tt.MoveTo(ui.Point{X: end.X + .1, Y: end.Y + end.H/2})
	tt.Release(ui.Point{X: end.X + .1, Y: end.H/2 + end.Y})
	tt.Command("copy")
	if got := tt.Clipboard(); got != "Read\n\n• 音" {
		t.Fatalf("copied %q", got)
	}
	md, err := tt.ClipboardData().Read(transfer.Markdown)
	if err != nil || !strings.Contains(string(md), "\r\n\r\n- **音") {
		t.Fatalf("source flavor %q %v", md, err)
	}
	tt.ClickAt(ui.Point{X: end.X + .1, Y: end.Y + end.H/2})
	tt.Type("新")
	if got := d.Source(); got != strings.Replace(src, "音乐", "音新乐", 1) {
		t.Fatalf("inserted at wrong character %q", got)
	}
	d.SetMode(nativeeditor.Markdown)
	tt.Frame()
	if node, ok := tt.AccessNamed("Markdown source"); !ok || !strings.Contains(node.Value, "**音新乐**") {
		t.Fatalf("accessible Markdown %q", node.Value)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestPreviewReadingColumnAdaptsWhenTheWindowResizes(t *testing.T) {
	const source = "# Portrait report\r\n\nThe first line identifies this reading sample.\n"
	d := nativeeditor.New(source)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 1280, 820)
	for _, tc := range []struct {
		width, height int
		left, top     float32
	}{{1280, 820, 336, 45}, {480, 360, 56, 13}, {640, 600, 56, 13}, {641, 600, 56, 45}, {1280, 820, 336, 45}} {
		tt.Resize(float32(tc.width), float32(tc.height))
		tt.Frame()
		title, hasTitle := d.RectUTF16(2)
		firstLine, hasFirstLine := d.RectUTF16(strings.Index(source, "The first line"))
		wantFirstY := title.Y + title.H + portrait.EditorFor(16, 13, portrait.DefaultReadingWidth).ParagraphGap
		if !hasTitle || !hasFirstLine || title.X != tc.left || title.Y != tc.top || firstLine.X != tc.left || firstLine.Y != wantFirstY {
			t.Errorf("%d × %d places title at %v and first paragraph at %v; want x %.0f and y %.0f, %.0f", tc.width, tc.height, title, firstLine, tc.left, tc.top, wantFirstY)
		}
	}
	if d.Source() != source || d.Modified() || d.CanUndo() {
		t.Fatal("resizing changed document content or history")
	}
}

func TestPreviewEditsAtHiddenDelimiters(t *testing.T) {
	d := nativeeditor.New("**汉字**。\r\n")
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 510, 300)
	tt.Frame()
	if err := d.SelectUTF16(6, 6); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyBackspace)
	if got := d.Source(); got != "**汉**。\r\n" {
		t.Fatalf("backspace through bold delimiter %q", got)
	}
	tt.Command("undo")
	r, ok := d.RectUTF16(2)
	if !ok {
		t.Fatal("missing glyph")
	}
	tt.ClickAt(ui.Point{X: r.X + .15, Y: r.Y + r.H/2})
	tt.Type("新")
	if got := d.Source(); got != "**新汉字**。\r\n" {
		t.Fatalf("click at first bold character inserted outside its run: %q", got)
	}
}

func TestPreviewTaskCheckboxEditsSourceAndSharesUndo(t *testing.T) {
	const src = "- [ ] Finish task\r\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 560, 300)
	tt.Frame()
	if err := tt.Click("Task: Finish task"); err != nil {
		t.Fatal(err)
	}
	if got, want := d.Source(), "- [x] Finish task\r\n"; got != want {
		t.Fatalf("checking task wrote %q; want %q", got, want)
	}
	if node, ok := tt.AccessNamed("Task: Finish task"); !ok || !node.Checked {
		t.Fatalf("checked task is not exposed as a checked control: %+v", node)
	}
	if !d.CanUndo() || !d.Undo() || d.Source() != src {
		t.Fatalf("Undo did not restore task source bytes: %q", d.Source())
	}
	if !d.Redo() || d.Source() != "- [x] Finish task\r\n" {
		t.Fatal("Redo did not restore the task toggle")
	}
}

func TestPreviewTaskCheckboxUsesAccentCheckedColors(t *testing.T) {
	d := nativeeditor.New("- [X] Done\r\n- [ ] Next\r\n")
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	theme := ui.NewSignal(tok.Theme)
	tt := ui.NewTester(func() {
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) })
	}, 560, 300)
	tt.Frame()

	checked, ok := tt.AccessByRole(ui.RoleCheckBox, "Task: Done")
	if !ok || !checked.Checked || checked.Disabled {
		t.Fatalf("checked task accessibility = %+v, %v", checked, ok)
	}
	unchecked, ok := tt.AccessByRole(ui.RoleCheckBox, "Task: Next")
	if !ok || unchecked.Checked || unchecked.Disabled {
		t.Fatalf("unchecked task accessibility = %+v, %v", unchecked, ok)
	}

	rgba := func(c s.Color) color.RGBA { return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A} }
	over := func(front, back s.Color) color.RGBA {
		blend := func(a, b uint8) uint8 {
			return uint8((int(a)*int(front.A) + int(b)*(255-int(front.A)) + 127) / 255)
		}
		return color.RGBA{R: blend(front.R, back.R), G: blend(front.G, back.G), B: blend(front.B, back.B), A: 255}
	}
	img := tt.Image()
	pixel := func(r ui.Rect, x, y float32) color.RGBA {
		return img.RGBAAt(int(r.X+x), int(r.Y+y))
	}
	if got, want := pixel(checked.Bounds, checked.Bounds.W/2, 3), rgba(tok.Tones.Accent.Solid); got != want {
		t.Errorf("checked task fill = %v; want accent color %v", got, want)
	}
	if got, want := pixel(checked.Bounds, 0, checked.Bounds.H/2), rgba(tok.Tones.Accent.Solid); got != want {
		t.Errorf("checked task border = %v; want accent color %v", got, want)
	}
	mark := rgba(tok.Tones.Accent.OnSolid)
	foundMark := false
	for y := int(checked.Bounds.Y); y < int(checked.Bounds.Y+checked.Bounds.H); y++ {
		for x := int(checked.Bounds.X); x < int(checked.Bounds.X+checked.Bounds.W); x++ {
			px := img.RGBAAt(x, y)
			if x < int(checked.Bounds.X+ui.LightTheme().Space(4)) {
				foundMark = foundMark || px == mark
			}
		}
	}
	if !foundMark {
		t.Error("checked task has no paper-colored check mark")
	}

	if got, want := pixel(unchecked.Bounds, unchecked.Bounds.W/2, unchecked.Bounds.H/2), rgba(tok.Theme.Background); got != want {
		t.Errorf("unchecked task fill = %v; want %v", got, want)
	}
	if got, want := pixel(unchecked.Bounds, 0, unchecked.Bounds.H/2), over(tok.Colors.Ink3, tok.Colors.Paper); got != want {
		t.Errorf("unchecked task border = %v; want %v", got, want)
	}
	tt.MoveTo(ui.Point{X: unchecked.Bounds.X + unchecked.Bounds.W/2, Y: unchecked.Bounds.Y + unchecked.Bounds.H/2})
	tt.Frame()
	img = tt.Image()
	if got, want := pixel(unchecked.Bounds, 0, unchecked.Bounds.H/2), rgba(tok.Theme.Accent); got != want {
		t.Errorf("hovered unchecked task border = %v; want %v", got, want)
	}

	if glyph, ok := d.RectUTF16(6); ok {
		boxCenter := checked.Bounds.Y + checked.Bounds.H/2
		textCenter := glyph.Y + glyph.H/2
		if delta := float32(math.Abs(float64(boxCenter - textCenter))); delta > 4 {
			t.Errorf("checkbox center %.1f is %.1f points from text center %.1f", boxCenter, delta, textCenter)
		}
	}

	if d.Source() != "- [X] Done\r\n- [ ] Next\r\n" || d.Modified() {
		t.Fatal("drawing or hovering task checkboxes changed the source")
	}
}

func TestPreviewTaskCheckboxReadOnlyKeepsStateAndSource(t *testing.T) {
	const src = "- [x] Locked\r\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(true).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 560, 300)
	tt.Frame()
	node, ok := tt.AccessByRole(ui.RoleCheckBox, "Task: Locked")
	if !ok || !node.Checked || !node.Disabled {
		t.Fatalf("read-only task accessibility = %+v, %v", node, ok)
	}
	tt.ClickAt(ui.Point{X: node.Bounds.X + node.Bounds.W/2, Y: node.Bounds.Y + node.Bounds.H/2})
	tt.Key(0, ui.KeySpace)
	if d.Source() != src || d.CanUndo() {
		t.Fatalf("read-only task changed source or history: %q, undo %v", d.Source(), d.CanUndo())
	}
}

func TestCodeFenceLanguageLabelsPreserveSourceCase(t *testing.T) {
	for _, tc := range []struct {
		name, info, label string
	}{
		{name: "lowercase", info: "bash", label: "bash"},
		{name: "mixed case", info: "Go", label: "Go"},
		{name: "metadata", info: `TypeScript title="demo.ts"`, label: "TypeScript"},
		{name: "empty", label: "Code"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "```" + tc.info + "\r\nMixedCase()\r\n```\r\n"
			d := nativeeditor.New(src)
			tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 680, 300)
			tt.Frame()
			if _, ok := tt.Find(tc.label); !ok {
				t.Fatalf("code fence language %q was not shown", tc.label)
			}
			if upper := strings.ToUpper(tc.label); upper != tc.label {
				if _, ok := tt.Find(upper); ok {
					t.Fatalf("code fence language was forced to %q", upper)
				}
			}
			if d.Source() != src || d.Modified() {
				t.Fatal("presenting a code fence changed its source")
			}
			if tc.info == "bash" {
				if err := tt.Click("Copy code"); err != nil {
					t.Fatal(err)
				}
				if got := tt.Clipboard(); got != "MixedCase()" {
					t.Fatalf("copied code %q; want original body", got)
				}
			}
		})
	}
}

func TestOrdinaryCodeFenceKeepsItsSourceCaretInPreview(t *testing.T) {
	const src = "Before\r\n\r\n```go\r\nfmt.Println(\"iW\")\r\nsecond()\r\n```  \r\nAfter\r\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 760, 420)
	tt.Frame()
	if _, ok := tt.Find("Edit code"); ok {
		t.Fatal("ordinary code fence opened the special-block editor")
	}
	if _, ok := tt.Find("Code block: go"); !ok {
		t.Fatal("Preview did not show the code language")
	}
	if err := tt.Click("Copy code"); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Clipboard(), "fmt.Println(\"iW\")\nsecond()"; got != want {
		t.Fatalf("copied code %q; want %q", got, want)
	}
	if d.Source() != src || d.Modified() {
		t.Fatal("presenting code changed its source")
	}
	firstCodeRune := utf8.RuneCountInString(src[:strings.Index(src, "iW")])
	i, hasI := d.RectUTF16(firstCodeRune)
	w, hasW := d.RectUTF16(firstCodeRune + 1)
	afterW, hasAfterW := d.RectUTF16(firstCodeRune + 2)
	if !hasI || !hasW || !hasAfterW || math.Abs(float64((w.X-i.X)-(afterW.X-w.X))) > 0.1 {
		t.Fatalf("code glyphs are not laid out in equal monospace cells: %v %v %v", i, w, afterW)
	}
	pos := utf8.RuneCountInString(src[:strings.Index(src, "Print")])
	r, ok := d.RectUTF16(pos)
	if !ok {
		t.Fatal("missing Preview caret inside code")
	}
	tt.ClickAt(ui.Point{X: r.X + .1, Y: r.Y + r.H/2})
	tt.Type("Log")
	tt.Frame()
	if want := strings.Replace(src, "Print", "LogPrint", 1); d.Source() != want {
		t.Fatalf("code edit changed bytes outside the caret: %q", d.Source())
	}
	if d.Mode() != nativeeditor.Preview {
		t.Fatal("editing code switched out of Preview")
	}
}

func TestPreviewCodeFenceUsesNativeLanguageTokenColors(t *testing.T) {
	const src = "```go\nfunc main() { return 42 }\n```\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 680, 360)
	tt.Frame()
	start := utf8.RuneCountInString(src[:strings.Index(src, "func")])
	first, ok := d.RectUTF16(start)
	if !ok {
		t.Fatal("missing code keyword bounds")
	}
	last, ok := d.RectUTF16(start + len("func"))
	if !ok {
		t.Fatal("missing code keyword end bounds")
	}
	image := tt.Image()
	accent := ui.LightTheme().Accent
	for y := int(first.Y); y < int(first.Y+first.H); y++ {
		for x := int(first.X); x <= int(last.X+2); x++ {
			px := image.RGBAAt(x, y)
			if colorNear(px, accent) {
				return
			}
		}
	}
	t.Fatal("Preview did not color the language keyword")
}

func TestOpenCodeFenceKeepsItsLastLineEditable(t *testing.T) {
	const src = "Before\n\n```go\nunfinished()\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 640, 340)
	tt.Frame()
	preview, ok := tt.AccessNamed("Markdown Preview")
	if !ok || !strings.Contains(preview.Value, "unfinished()") {
		t.Fatalf("open fence body disappeared from Preview: %q", preview.Value)
	}
	pos := utf8.RuneCountInString(src[:strings.Index(src, "unfinished")])
	r, ok := d.RectUTF16(pos)
	if !ok {
		t.Fatal("missing caret in an open code fence")
	}
	tt.ClickAt(ui.Point{X: r.X + .1, Y: r.Y + r.H/2})
	tt.Type("keep")
	tt.Frame()
	if want := strings.Replace(src, "unfinished", "keepunfinished", 1); d.Source() != want {
		t.Fatalf("editing an open fence changed another byte: %q", d.Source())
	}
}

func TestCodeFenceWithMetadataKeepsItsEditLayer(t *testing.T) {
	const src = "~~~python title=\"demo.py\"\ndef f():\n    return \"~~~ inside\"\n~~~\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 720, 360)
	tt.Frame()
	if _, ok := tt.Find("Edit code"); !ok {
		t.Fatal("code fence metadata lost its in-place Markdown editor")
	}
	if _, ok := tt.Find("python"); !ok {
		t.Fatal("code fence language was not shown separately with its original case")
	}
	if _, ok := tt.Find("PYTHON"); ok {
		t.Fatal("code fence language was forced to uppercase")
	}
	if _, ok := tt.Find(`title="demo.py"`); !ok {
		t.Fatal("code fence metadata was not shown separately")
	}
	if d.Source() != src || d.Modified() {
		t.Fatal("presenting code metadata changed the source")
	}
	if err := tt.Click("Edit code"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if draft, ok := tt.AccessNamed("Markdown block editor"); !ok || draft.Value != strings.TrimSuffix(src, "\n") {
		t.Fatalf("metadata fence edit draft did not preserve the raw fence: %q", draft.Value)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.Source() != src || d.Modified() {
		t.Fatal("canceling code metadata edit changed the source")
	}
}

func TestInlineImageLoadsFromItsDocumentFolderAndKeepsFollowingTextEditable(t *testing.T) {
	dir := t.TempDir()
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><rect width="16" height="16" fill="#e11d48"/></svg>`
	if err := os.WriteFile(filepath.Join(dir, "chart.svg"), []byte(svg), 0600); err != nil {
		t.Fatal(err)
	}
	const src = "Before ![Chart alt](chart.svg \"title\") after."
	d := nativeeditor.New(src)
	d.SetImageDirectory(dir)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 680, 320)
	inlinePixel := func() color.RGBA {
		tt.Frame()
		nativeeditor.WaitForPreviewImages(t, d)
		tt.Frame()
		r, ok := tt.Find("Chart alt")
		if !ok || r.W < 8 || r.H < 8 {
			t.Fatalf("missing inline image: %v", r)
		}
		return tt.Image().RGBAAt(int(r.X+8), int(r.Y+8))
	}
	if px := inlinePixel(); px.R <= 200 || px.G >= 80 || px.B >= 160 {
		t.Fatalf("local image rendered with pixel %v, want red", px)
	}
	pos := utf8.RuneCountInString(src[:strings.Index(src, "after")])
	r, ok := d.RectUTF16(pos)
	if !ok {
		t.Fatal("missing source caret after inline image")
	}
	tt.ClickAt(ui.Point{X: r.X + .1, Y: r.Y + r.H/2})
	tt.Type("new ")
	tt.Frame()
	if want := strings.Replace(src, "after", "new after", 1); d.Source() != want {
		t.Fatalf("edit after image changed other source bytes: %q", d.Source())
	}

	otherDir := t.TempDir()
	const blueSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><rect width="16" height="16" fill="#2563eb"/></svg>`
	if err := os.WriteFile(filepath.Join(otherDir, "chart.svg"), []byte(blueSVG), 0600); err != nil {
		t.Fatal(err)
	}
	d.SetImageDirectory(otherDir)
	if px := inlinePixel(); px.B <= 200 || px.R >= 100 {
		t.Fatalf("changing the image directory drew pixel %v, want blue", px)
	}
}

func TestStandaloneImagesUseReadingWidthAndKeepSourceCopyAndCaret(t *testing.T) {
	dir := t.TempDir()
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="180" viewBox="0 0 320 180"><rect width="320" height="180" fill="#e11d48"/></svg>`
	if err := os.WriteFile(filepath.Join(dir, "figure.svg"), []byte(svg), 0600); err != nil {
		t.Fatal(err)
	}
	const src = "![Chart alt](figure.svg \"figure title\")\r\n\r\nAfter text.\r\n"
	d := nativeeditor.New(src)
	d.SetImageDirectory(dir)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 820, 560)
	tt.Frame()
	figure := waitForImage(t, d, tt, "Chart alt", func(px color.RGBA) bool {
		return px.R > 200 && px.G < 80 && px.B < 160
	})
	if figure.W < 300 || figure.H < 170 || figure.W > 624 {
		t.Fatalf("standalone image bounds %v; expected reading-size image within 624 DIPs", figure)
	}
	if err := d.SelectUTF16(0, utf8.RuneCountInString(src)); err != nil {
		t.Fatal(err)
	}
	tt.Command("copy")
	md, err := tt.ClipboardData().Read(transfer.Markdown)
	if err != nil || string(md) != src {
		t.Fatalf("copy changed image Markdown %q: %v", md, err)
	}
	pos := utf8.RuneCountInString(src[:strings.Index(src, "After text")])
	r, ok := d.RectUTF16(pos)
	if !ok {
		t.Fatal("missing source caret after standalone image")
	}
	tt.ClickAt(ui.Point{X: r.X + .1, Y: r.Y + r.H/2})
	tt.Type("Next ")
	tt.Frame()
	if want := strings.Replace(src, "After text", "Next After text", 1); d.Source() != want {
		t.Fatalf("typing after the figure changed other source bytes: %q", d.Source())
	}
}

func TestRemoteAndDataImagesLoadWithinLimits(t *testing.T) {
	const remoteSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="160" height="90" viewBox="0 0 160 90"><rect width="160" height="90" fill="#2563eb"/></svg>`
	const largeHead = `<svg xmlns="http://www.w3.org/2000/svg" width="160" height="90" viewBox="0 0 160 90"><rect width="160" height="90" fill="#e11d48"/><!--`
	largeSVG := largeHead + strings.Repeat(" ", 5<<20) + "--></svg>"
	pngImage := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := range 80 {
		for x := range 120 {
			pngImage.SetRGBA(x, y, color.RGBA{R: 22, G: 163, B: 74, A: 255})
		}
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, pngImage); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "image/svg+xml")
		if r.URL.Path == "/large.svg" {
			w.(http.Flusher).Flush()
			_, _ = w.Write([]byte(largeSVG))
			return
		}
		_, _ = w.Write([]byte(remoteSVG))
	}))
	defer server.Close()
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData.Bytes())
	src := "![Remote figure](" + server.URL + "/remote.svg)\n\n![Data figure](<" + dataURL + ">)\n\n![Large fallback](" + server.URL + "/large.svg)\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 820, 700)
	tt.Frame()
	blue := waitForImage(t, d, tt, "Remote figure", func(px color.RGBA) bool {
		return px.B > 200 && px.R < 100
	})
	if blue.W < 150 || blue.W > 624 {
		t.Fatalf("remote figure bounds %v", blue)
	}
	green := waitForImage(t, d, tt, "Data figure", func(px color.RGBA) bool {
		return px.G > 150 && px.R < 80
	})
	if green.W < 110 || green.W > 624 {
		t.Fatalf("data image bounds %v", green)
	}
	if requests.Load() != 2 {
		t.Fatalf("remote image requests %d; want only the two local test-server requests", requests.Load())
	}
	large, ok := tt.Find("Large fallback")
	if !ok || large.H > 40 {
		t.Fatalf("oversized remote image did not fall back to its alt text: %v %v", large, ok)
	}
	if d.Source() != src {
		t.Fatal("loading image URLs changed the Markdown source")
	}
}

func TestLinkHoverOffersOnlySafeOpenAndKeepsLabelEditable(t *testing.T) {
	const src = "Read [Example](https://example.com/docs) and [script](javascript:alert(1))."
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 680, 320)
	tt.Frame()
	label := strings.Index(src, "Example")
	r, ok := d.RectUTF16(utf8.RuneCountInString(src[:label]))
	if !ok {
		t.Fatal("missing linked text caret")
	}
	tt.ClickAt(ui.Point{X: r.X + .1, Y: r.Y + r.H/2})
	tt.Type("Sample")
	tt.Frame()
	current := strings.Replace(src, "Example", "SampleExample", 1)
	if d.Source() != current {
		t.Fatalf("link label edit changed delimiters or neighboring bytes: %q", d.Source())
	}
	if _, ok := tt.Find("Open https://example.com/docs"); !ok {
		t.Fatal("safe link has no accessible open control")
	}
	if err := tt.Click("Open https://example.com/docs"); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com/docs" {
		t.Fatalf("opened links %q", got)
	}
	label = strings.Index(current, "Example")
	r, ok = d.RectUTF16(utf8.RuneCountInString(current[:label]))
	if !ok {
		t.Fatal("missing edited link caret")
	}
	tt.MoveTo(ui.Point{X: r.X + .1, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("Open link"); !ok {
		t.Fatal("Preview did not expose a safe link action on hover")
	}
	if _, ok := tt.Find("Copy link"); !ok {
		t.Fatal("link hover did not expose an accessible copy action")
	}
	if err := tt.Click("Copy link"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "https://example.com/docs" {
		t.Fatalf("copied link %q", got)
	}
	if err := tt.Click("Open link"); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); len(got) != 2 || got[0] != "https://example.com/docs" || got[1] != "https://example.com/docs" {
		t.Fatalf("opened links %q", got)
	}

	unsafe := strings.Index(current, "script")
	unsafeRect, ok := d.RectUTF16(utf8.RuneCountInString(current[:unsafe]))
	if !ok {
		t.Fatal("missing unsafe link caret")
	}
	tt.MoveTo(ui.Point{X: unsafeRect.X + .1, Y: unsafeRect.Y + unsafeRect.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("Open link"); ok {
		t.Fatal("Preview offered to open a script URL")
	}
}

func TestLinkDestinationCanBeEditedWithExactBytesAndSharedUndo(t *testing.T) {
	const src = "Before [label](https://old.example/a \"title\") after.\r\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 700, 360)
	tt.Frame()
	position := utf8.RuneCountInString(src[:strings.Index(src, "label")])
	r, ok := d.RectUTF16(position)
	if !ok {
		t.Fatal("missing link label")
	}
	tt.MoveTo(ui.Point{X: r.X + .1, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Edit link"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Link destination"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Type("javascript:alert(1)")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	want := "Before [label](javascript:alert(1) \"title\") after.\r\n"
	if d.Source() != want {
		t.Fatalf("destination edit changed surrounding Markdown: %q", d.Source())
	}
	unsafePosition := utf8.RuneCountInString(want[:strings.Index(want, "label")])
	unsafeRect, ok := d.RectUTF16(unsafePosition)
	if !ok {
		t.Fatal("missing edited unsafe link label")
	}
	tt.MoveTo(ui.Point{X: unsafeRect.X + .1, Y: unsafeRect.Y + unsafeRect.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("Open link"); ok {
		t.Fatal("editing a link to an unsafe URL made it openable")
	}
	if _, ok := tt.Find("Edit link"); !ok {
		t.Fatal("unsafe URL lost its link edit action")
	}
	if !d.Undo() || d.Source() != src {
		t.Fatalf("Undo did not restore link destination bytes: %q", d.Source())
	}
	if !d.Redo() || d.Source() != want {
		t.Fatalf("Redo did not restore the unsafe URL edit: %q", d.Source())
	}
}

func TestLinkHoverAndEditorUsePortraitActionLayout(t *testing.T) {
	const src = "Before [label](https://example.com/docs) after."
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 700, 360)
	tt.Frame()
	position := utf8.RuneCountInString(src[:strings.Index(src, "label")])
	r, ok := d.RectUTF16(position)
	if !ok {
		t.Fatal("missing link label")
	}
	tt.MoveTo(ui.Point{X: r.X + 0.1, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	tt.Frame()

	if _, ok := tt.Find("https://example.com/docs"); !ok {
		t.Fatal("link destination caption missing")
	}
	editRow, ok := tt.Find("Edit link")
	if !ok || editRow.W <= 0 || editRow.H <= 0 {
		t.Fatalf("Edit link row = %+v, %v", editRow, ok)
	}
	midY := int(editRow.Y + editRow.H/2)
	img := tt.Image()
	background := img.RGBAAt(int(editRow.X+editRow.W-6), midY)
	differs := func(x, y int) bool {
		px := img.RGBAAt(x, y)
		delta := func(a, b uint8) int {
			if a > b {
				return int(a) - int(b)
			}
			return int(b) - int(a)
		}
		return delta(px.R, background.R) > 8 || delta(px.G, background.G) > 8 || delta(px.B, background.B) > 8
	}
	iconPixels := 0
	for y := int(editRow.Y) + 2; y < int(editRow.Y+editRow.H)-2; y++ {
		for x := int(editRow.X) + 2; x < int(editRow.X)+30; x++ {
			if differs(x, y) {
				iconPixels++
			}
		}
	}
	if iconPixels == 0 {
		t.Error("Edit link does not render the Portrait pencil icon")
	}
	if err := tt.Click("Edit link"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	hover, _ := tt.AccessByRole(ui.RoleTooltip, "")
	cancel, _ := tt.Find("Cancel")
	save, _ := tt.Find("Save")
	if save.X+save.W < hover.Bounds.X+hover.Bounds.W-2*portrait.Form.PadX || save.X+save.W <= cancel.X+cancel.W {
		t.Fatalf("link editor actions are not right-aligned: hover %v, Cancel %v, Save %v", hover.Bounds, cancel, save)
	}
}

func TestLinkCanBeRemovedWithoutChangingItsLabelOrSurroundingBytes(t *testing.T) {
	const src = "Before [**bold**](https://example.com/path \"title\") after.\r\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 700, 360)
	tt.Frame()
	position := utf8.RuneCountInString(src[:strings.Index(src, "bold")])
	r, ok := d.RectUTF16(position)
	if !ok {
		t.Fatal("missing link label")
	}
	tt.MoveTo(ui.Point{X: r.X + .1, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Remove link"); err != nil {
		t.Fatal(err)
	}
	want := "Before **bold** after.\r\n"
	if d.Source() != want {
		t.Fatalf("removing link changed label or surrounding Markdown: %q", d.Source())
	}
	if !d.Undo() || d.Source() != src {
		t.Fatalf("Undo did not restore link markup: %q", d.Source())
	}
}

func TestReferenceLinkDestinationCanBeEditedAtItsDefinition(t *testing.T) {
	const src = "Read [guide][docs].\r\n\r\n[docs]: <https://old.example/a> \"title\"\r\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 700, 360)
	tt.Frame()
	position := utf8.RuneCountInString(src[:strings.Index(src, "guide")])
	r, ok := d.RectUTF16(position)
	if !ok {
		t.Fatal("missing reference link label")
	}
	tt.MoveTo(ui.Point{X: r.X + .1, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Edit link"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Link destination"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Type("https://new.example/b")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	want := "Read [guide][docs].\r\n\r\n[docs]: <https://new.example/b> \"title\"\r\n"
	if d.Source() != want {
		t.Fatalf("reference link edit changed bytes outside its definition destination: %q", d.Source())
	}
	if !d.Undo() || d.Source() != src {
		t.Fatalf("Undo did not restore reference definition: %q", d.Source())
	}
}

func TestLinkEditRejectsAnEmptyDestinationFromTheKeyboard(t *testing.T) {
	const source = "Read [a guide](https://example.com)."
	d := nativeeditor.New(source)
	app := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 700, 360)
	at := strings.Index(source, "guide")
	if err := d.SelectUTF16(at, at); err != nil {
		t.Fatal(err)
	}
	app.Key(0, ui.KeyContextMenu)
	if err := app.ChooseMenuItem("Edit link"); err != nil {
		t.Fatal(err)
	}
	app.Command("selectAll")
	app.Key(0, ui.KeyBackspace)
	if draft, ok := app.AccessNamed("Link destination"); !ok || draft.Value != "" {
		t.Fatalf("the link draft was not cleared: %q, %v", draft.Value, ok)
	}
	app.Key(ui.Cmd, ui.KeyEnter)
	if d.Source() != source {
		t.Fatalf("the keyboard submitted an empty destination: %q", d.Source())
	}
	app.Type("https://example.org")
	app.Key(ui.Cmd, ui.KeyEnter)
	if want := strings.Replace(source, "https://example.com", "https://example.org", 1); d.Source() != want {
		t.Fatalf("the draft did not stay open for a valid edit: %q", d.Source())
	}
}

func TestInlineHTMLRemainsLiteralInPreview(t *testing.T) {
	const src = `Paragraph with <span class="hl">inline HTML</span> and <br> break.`
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 600, 280)
	tt.Frame()
	preview, ok := tt.AccessNamed("Markdown Preview")
	if !ok || !strings.Contains(preview.Value, `<span class="hl">inline HTML</span>`) || !strings.Contains(preview.Value, "<br>") {
		t.Fatalf("inline HTML no longer appears as literal text: %q", preview.Value)
	}
	if d.Source() != src {
		t.Fatal("presenting inline HTML changed the source")
	}
}

func TestPreviewSoftBreaksJoinParagraphLines(t *testing.T) {
	const src = "Short lines join\nhere at 560 points.\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 560, 320)
	tt.Frame()
	preview, ok := tt.AccessNamed("Markdown Preview")
	if want := "Short lines join here at 560 points.\n"; !ok || preview.Value != want {
		t.Fatalf("Preview reads %q, want the paragraph joined: %q", preview.Value, want)
	}
	if err := d.SelectUTF16(0, utf8.RuneCountInString(src)); err != nil {
		t.Fatal(err)
	}
	tt.Command("copy")
	if got, want := tt.Clipboard(), "Short lines join here at 560 points.\n"; got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
	markdown, err := tt.ClipboardData().Read(transfer.Markdown)
	if err != nil || string(markdown) != src {
		t.Fatalf("copied Markdown %q, %v; want the source's own line endings", markdown, err)
	}
	here, hasHere := d.RectUTF16(utf8.RuneCountInString(src[:strings.Index(src, "here")]))
	if !hasHere {
		t.Fatal("missing the second line of the paragraph")
	}
	tt.ClickAt(ui.Point{X: here.X + .1, Y: here.Y + here.H/2})
	tt.Type("own ")
	tt.Frame()
	if want := strings.Replace(src, "here", "own here", 1); d.Source() != want {
		t.Fatalf("editing across a soft break wrote %q; want %q", d.Source(), want)
	}
}

func TestPreviewSoftBreaksJoinCJKWithoutASpace(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{name: "ideographs", source: "中文换行不加空格\n内容紧随其后\n", want: "中文换行不加空格内容紧随其后\n"},
		{name: "latin and CJK", source: "中文\nlatin\n", want: "中文 latin\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := nativeeditor.New(tc.source)
			tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 560, 320)
			tt.Frame()
			preview, ok := tt.AccessNamed("Markdown Preview")
			if !ok || preview.Value != tc.want {
				t.Fatalf("Preview reads %q, want %q", preview.Value, tc.want)
			}
		})
	}
}

func TestPreviewHardBreaksKeepTheirBreaks(t *testing.T) {
	const src = "Two spaces keep  \ntheir break and\\\nthe backslash goes.\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 560, 320)
	tt.Frame()
	preview, ok := tt.AccessNamed("Markdown Preview")
	if want := "Two spaces keep\ntheir break and\nthe backslash goes.\n"; !ok || preview.Value != want {
		t.Fatalf("Preview reads %q, want the hard breaks kept: %q", preview.Value, want)
	}
	keep, hasKeep := d.RectUTF16(utf8.RuneCountInString(src[:strings.Index(src, "keep")]))
	their, hasTheir := d.RectUTF16(utf8.RuneCountInString(src[:strings.Index(src, "their")]))
	if !hasKeep || !hasTheir || their.Y <= keep.Y {
		t.Fatalf("a hard break did not start a new line: %v and %v", keep, their)
	}
}

func TestLinkActionsAreReachableFromTheContextMenu(t *testing.T) {
	const src = "Before [guide](https://example.com/docs) after.\r\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 700, 360)
	tt.Frame()
	caret := utf8.RuneCountInString(src[:strings.Index(src, "guide")]) + 2
	if err := d.SelectUTF16(caret, caret); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyContextMenu)
	tt.Frame()
	for _, label := range []string{"Open link", "Copy link", "Edit link", "Remove link"} {
		if !slices.Contains(tt.Menu(), label) {
			t.Fatalf("the context menu has no %q: %v", label, tt.Menu())
		}
	}
	if err := tt.ChooseMenuItem("Copy link"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "https://example.com/docs" {
		t.Fatalf("copied link %q from the context menu", got)
	}
	tt.Key(0, ui.KeyContextMenu)
	tt.Frame()
	if err := tt.ChooseMenuItem("Edit link"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	destination, ok := tt.AccessByRole(ui.RoleTextField, "Link destination")
	if !ok || destination.Value != "https://example.com/docs" {
		t.Fatalf("Edit link from the context menu opened %+v, %v; want the destination draft", destination, ok)
	}
	if d.Source() != src || d.Modified() {
		t.Fatal("opening the link draft changed the source")
	}
}

func TestUnsafeAndReadOnlyLinksOfferOnlyKeyboardActionsTheyTake(t *testing.T) {
	const src = "Before [script](javascript:alert(1)) after.\r\n"
	for _, tc := range []struct {
		name     string
		readOnly bool
		menu     []string
	}{
		{name: "writable", menu: []string{"Copy link", "Edit link", "Remove link"}},
		{name: "read only", readOnly: true, menu: []string{"Copy link"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := nativeeditor.New(src)
			tt := ui.NewTester(func() { d.View(tc.readOnly).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 700, 360)
			tt.Frame()
			caret := utf8.RuneCountInString(src[:strings.Index(src, "script")]) + 1
			if err := d.SelectUTF16(caret, caret); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Key(0, ui.KeyContextMenu)
			tt.Frame()
			if slices.Contains(tt.Menu(), "Open link") {
				t.Fatalf("the context menu opens a script URL: %v", tt.Menu())
			}
			for _, label := range tc.menu {
				if !slices.Contains(tt.Menu(), label) {
					t.Fatalf("the context menu has no %q: %v", label, tt.Menu())
				}
			}
			tt.CloseMenu()
		})
	}
}

func TestThematicBreakCentersInItsLine(t *testing.T) {
	const src = "Before the rule.\n\n---\n\nAfter the rule.\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 820, 560)
	tt.Frame()
	before, hasBefore := d.RectUTF16(0)
	after, hasAfter := d.RectUTF16(utf8.RuneCountInString(src[:strings.Index(src, "After")]))
	if !hasBefore || !hasAfter {
		t.Fatal("missing paragraph bounds around the rule")
	}
	rule := paperRuleY(t, tt, before.Y+before.H, after.Y)
	above, below := rule-(before.Y+before.H), after.Y-(rule+portrait.EditorFor(16, 13, portrait.DefaultReadingWidth).Hairline)
	if math.Abs(float64(above-below)) > 1 {
		t.Errorf("the rule sits %v above and %v below its neighbors; want it centered in its line", above, below)
	}
}

func TestStandaloneImageTakesTheRoomOfItsOwnLines(t *testing.T) {
	dir := t.TempDir()
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="180" viewBox="0 0 320 180"><rect width="320" height="180" fill="#e11d48"/></svg>`
	if err := os.WriteFile(filepath.Join(dir, "figure.svg"), []byte(svg), 0600); err != nil {
		t.Fatal(err)
	}
	const src = "Before text.\n\n![Chart alt](figure.svg)\n\nAfter text.\n"
	d := nativeeditor.New(src)
	d.SetImageDirectory(dir)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 820, 560)
	tt.Frame()
	figure := waitForImage(t, d, tt, "Chart alt", func(px color.RGBA) bool {
		return px.R > 200 && px.G < 80 && px.B < 160
	})
	after, ok := d.RectUTF16(utf8.RuneCountInString(src[:strings.Index(src, "After")]))
	if !ok {
		t.Fatal("missing the paragraph after the image")
	}
	if gap := after.Y - (figure.Y + figure.H); math.Abs(float64(gap-portrait.EditorFor(16, 13, portrait.DefaultReadingWidth).ParagraphGap)) > 1 {
		t.Errorf("the image leaves %v below it; want the paragraph gap, %v", gap, portrait.EditorFor(16, 13, portrait.DefaultReadingWidth).ParagraphGap)
	}
}

func TestPreviewSoftBreaksJoinCJKAroundInlineEmphasisWithoutASpace(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want string
	}{
		{"emphasis", "中文**结束**\n中文继续\n", "中文结束中文继续\n"},
		{"literal unmatched asterisk", "中文*\n中文继续\n", "中文* 中文继续\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := nativeeditor.New(tc.src)
			tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 680, 240)
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Key(ui.Cmd, ui.KeyC)
			if got := tt.Clipboard(); got != tc.want {
				t.Fatalf("copied CJK soft break = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestThematicBreakStaysWithinTheReadingColumn(t *testing.T) {
	const src = "Before.\n\n---\n\nAfter.\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 1200, 320)
	tt.Frame()
	before, _ := d.RectUTF16(0)
	after, _ := d.RectUTF16(strings.Index(src, "After"))
	ruleY := int(paperRuleY(t, tt, before.Y+before.H, after.Y))
	img := tt.Image()
	rightEdge := 0
	for x := 1199; x >= 0; x-- {
		px := img.RGBAAt(x, ruleY)
		if px != (color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}) {
			rightEdge = x
			break
		}
	}
	if float32(rightEdge) > before.X+portrait.EditorFor(16, 13, portrait.DefaultReadingWidth).Column+2 {
		t.Fatalf("thematic break extends to x=%d, beyond reading column %v+%v", rightEdge, before.X, portrait.EditorFor(16, 13, portrait.DefaultReadingWidth).Column)
	}
}

func paperRuleY(t *testing.T, tt *ui.Tester, top, bottom float32) float32 {
	t.Helper()
	image := tt.Image()
	for y := int(top); y < int(bottom); y++ {
		px := image.RGBAAt(400, y)
		if px != (color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}) {
			return float32(y)
		}
	}
	t.Fatalf("no rule is drawn between y %v and y %v", top, bottom)
	return 0
}

func waitForImage(t *testing.T, d *nativeeditor.Document, tt *ui.Tester, label string, matches func(color.RGBA) bool) ui.Rect {
	t.Helper()
	tt.Frame()
	nativeeditor.WaitForPreviewImages(t, d)
	tt.Frame()
	r, ok := tt.Find(label)
	if ok && r.W > 0 && r.H > 0 {
		pixel := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
		if matches(pixel) {
			return r
		}
	}
	t.Fatalf("image %q did not render: %v %v", label, r, ok)
	return ui.Rect{}
}

func colorNear(px color.RGBA, target s.Color) bool {
	distance := absInt(int(px.R)-int(target.R)) + absInt(int(px.G)-int(target.G)) + absInt(int(px.B)-int(target.B))
	return distance < 100 && px.A > 200
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func TestPreviewDockedReadingOffset(t *testing.T) {
	for _, tc := range []struct{ window, left, right, edges, shift float32 }{
		{1019, 249, 0, 12, 7.6}, {1280, 249, 0, 12, 59.8}, {1728, 249, 0, 12, 60}, {1280, 0, 0, 16, 0}, {1500, 249, 377, 8, 0}, {1280, 249, 201, 8, 12},
	} {
		d := nativeeditor.New("Reading")
		d.OpticalLimit = func() float32 { return portrait.ReadingOffsetLimit(tc.left, tc.right) }
		width := tc.window - tc.left - tc.right - tc.edges
		tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, width, 400)
		tt.Frame()
		r, ok := d.RectUTF16(0)
		if got := (width-624)/2 + 8 - r.X; !ok || math.Abs(float64(got-tc.shift)) > .001 {
			t.Errorf("%+v: shift %v, rect %v", tc, got, r)
		}
	}
}

func TestPreviewHeadingFoldChevronIgnoresRangeSelection(t *testing.T) {
	const src = "# First\n\nbody one\n\n# Second\n\nbody two\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 720, 460)
	tt.Frame()

	inkPixels := func() int {
		info, ok := tt.AccessNamed("Fold First")
		if !ok {
			t.Fatal("missing Fold First button")
		}
		img := tt.Image()
		b := info.Bounds
		bg := img.RGBAAt(int(b.X+1), int(b.Y+1))
		count := 0
		for y := int(b.Y + b.H/2 - 5); y <= int(b.Y+b.H/2+5); y++ {
			for x := int(b.X + b.W/2 - 5); x <= int(b.X+b.W/2+5); x++ {
				c := img.RGBAAt(x, y)
				dr := int(c.R) - int(bg.R)
				dg := int(c.G) - int(bg.G)
				db := int(c.B) - int(bg.B)
				if dr < 0 {
					dr = -dr
				}
				if dg < 0 {
					dg = -dg
				}
				if db < 0 {
					db = -db
				}
				if dr+dg+db > 30 {
					count++
				}
			}
		}
		return count
	}

	if err := d.SelectUTF16(3, 3); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := inkPixels(); n == 0 {
		t.Fatal("collapsed caret inside heading did not reveal fold chevron")
	}

	if err := d.SelectUTF16(3, len(src)-2); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := inkPixels(); n != 0 {
		t.Fatalf("range selection across heading revealed fold chevron (%d ink pixels)", n)
	}
	if err := d.SelectUTF16(3, 3); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := inkPixels(); n == 0 {
		t.Fatal("fold chevron did not return for collapsed caret")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestPreviewPointerDragAcrossBlockGapsClampsCleanly(t *testing.T) {
	const src = "Alpha paragraph\n\n# Beta heading\n\nGamma paragraph\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 720, 520)
	tt.Frame()

	alphaR, ok := d.RectUTF16(strings.Index(src, "Alpha") + 2)
	if !ok {
		t.Fatal("missing Alpha rect")
	}
	betaR, ok := d.RectUTF16(strings.Index(src, "Beta") + 2)
	if !ok {
		t.Fatal("missing Beta rect")
	}
	start := ui.Point{X: alphaR.X + alphaR.W/2, Y: alphaR.Y + alphaR.H/2}
	tt.Press(start, 0)
	alphaBottom := strings.Index(src, "\n")
	for y := alphaR.Y + alphaR.H + 2; y < betaR.Y-2; y += 7 {
		tt.MoveTo(ui.Point{X: betaR.X + 6, Y: y})
		_, head := d.SelectionUTF16()
		if head != alphaBottom {
			tt.Release(ui.Point{X: betaR.X + 6, Y: y})
			t.Fatalf("drag in gap at y=%.1f jumped head to %d, want paragraph end %d", y, head, alphaBottom)
		}
	}
	tt.MoveTo(ui.Point{X: betaR.X + 6, Y: betaR.Y + betaR.H/2})
	_, headInBeta := d.SelectionUTF16()
	if headInBeta <= strings.Index(src, "# Beta")+2 {
		t.Fatalf("drag onto Beta row got head %d, want inside Beta", headInBeta)
	}
	tt.Release(ui.Point{X: betaR.X + 6, Y: betaR.Y + betaR.H/2})
	if d.Source() != src {
		t.Fatal("drag selection modified source")
	}
	uitest.AssertReactiveClean(t, tt)
}
