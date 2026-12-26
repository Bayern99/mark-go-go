package nativeeditor

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func cjkPreviewUTF16At(t *testing.T, src, before string) int {
	t.Helper()
	i := strings.Index(src, before)
	if i < 0 {
		t.Fatalf("%q not in source", before)
	}
	return len(utf16.Encode([]rune(src[:i])))
}

func cjkPreviewSliceUTF16(src string, a, z int) string {
	u := utf16.Encode([]rune(src))
	a, z = max(0, min(a, len(u))), max(0, min(z, len(u)))
	return string(utf16.Decode(u[a:z]))
}

func cjkPreviewRender(t *testing.T, src string, enabled bool, width, height float32) (*Document, *ui.Tester) {
	t.Helper()
	prev := previewCJKSpacing
	t.Cleanup(func() { previewCJKSpacing = prev })
	previewCJKSpacing = enabled
	d := New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, width, height)
	tt.Frame()
	tt.Frame()
	previewCJKSpacing = prev
	return d, tt
}

func TestPreviewCJKSpacingScopeAndCopyUnchanged(t *testing.T) {
	if portrait.CJKLatinSpacingEm < 1.0/8 || portrait.CJKLatinSpacingEm > 1.0/6 {
		t.Fatalf("CJKLatinSpacingEm = %v, want within 1/8..1/6 em", portrait.CJKLatinSpacingEm)
	}
	prev := previewCJKSpacing
	t.Cleanup(func() { previewCJKSpacing = prev })
	previewCJKSpacing = false
	if got := previewCJKSpacingDIPs(16); got != 0 {
		t.Fatalf("default CJK spacing DIP = %v, want 0", got)
	}
	if runtime.GOOS != "darwin" {
		previewCJKSpacing = true
		if got := previewCJKSpacingDIPs(16); got != 0 {
			t.Fatalf("non-darwin CJK spacing DIP = %v, want 0", got)
		}
		t.Skip("Preview CJK spacing prototype runs on macOS only")
	}

	const src = "## 标题Heading测试\n\n使用Go语言与`code`混排，共12项。\n\n第二段English正文。\n"
	previewCJKSpacing = true
	on := New(src)
	onTT := ui.NewTester(func() { on.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 900, 700)
	onTT.Frame()
	previewCJKSpacing = false
	off := New(src)
	offTT := ui.NewTester(func() { off.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 900, 700)
	offTT.Frame()
	previewCJKSpacing = true

	wantGap := portrait.CJKLatinSpacingEm * 16
	if on.state.Font.CJKSpacing != wantGap {
		t.Fatalf("preview body Font.CJKSpacing = %v, want %v", on.state.Font.CJKSpacing, wantGap)
	}
	if off.state.Font.CJKSpacing != 0 {
		t.Fatalf("off preview body Font.CJKSpacing = %v, want 0", off.state.Font.CJKSpacing)
	}
	for _, ls := range on.state.LineStyles() {
		if ls.Font.CJKSpacing != 0 {
			t.Errorf("LineStyle %d has CJKSpacing %v, want 0", ls.Line, ls.Font.CJKSpacing)
		}
	}
	on.SetMode(Markdown)
	onTT.Frame()
	if on.state.Font.CJKSpacing != 0 {
		t.Errorf("source mode Font.CJKSpacing = %v, want 0", on.state.Font.CJKSpacing)
	}
	on.SetMode(Preview)
	onTT.Frame()
	previewCJKSpacing = false
	offTT.Frame()

	ranges := [][2]int{
		{0, len(utf16.Encode([]rune(src)))},
		{cjkPreviewUTF16At(t, src, "使用"), cjkPreviewUTF16At(t, src, "第二段")},
		{cjkPreviewUTF16At(t, src, "Go"), cjkPreviewUTF16At(t, src, "正文")},
	}
	for _, r := range ranges {
		if err := on.SelectUTF16(r[0], r[1]); err != nil {
			t.Fatal(err)
		}
		if err := off.SelectUTF16(r[0], r[1]); err != nil {
			t.Fatal(err)
		}
		if onSel, offSel := on.state.SelectedText(), off.state.SelectedText(); onSel != offSel {
			t.Errorf("SelectedText differs:\non  %q\noff %q", onSel, offSel)
		}
	}

	full := [2]int{0, len(utf16.Encode([]rune(src)))}
	previewCJKSpacing = true
	onTT.Frame()
	if err := on.SelectUTF16(full[0], full[1]); err != nil {
		t.Fatal(err)
	}
	onTT.Command("copy")
	plainOn, err1 := onTT.ClipboardData().Read(transfer.Text)
	mdOn, err2 := onTT.ClipboardData().Read(transfer.Markdown)

	previewCJKSpacing = false
	offTT.Frame()
	if err := off.SelectUTF16(full[0], full[1]); err != nil {
		t.Fatal(err)
	}
	offTT.Command("copy")
	plainOff, err3 := offTT.ClipboardData().Read(transfer.Text)
	mdOff, err4 := offTT.ClipboardData().Read(transfer.Markdown)

	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		t.Fatalf("clipboard read errors: %v %v %v %v", err1, err2, err3, err4)
	}
	if string(plainOn) != string(plainOff) || string(mdOn) != string(mdOff) {
		t.Fatalf("clipboard differs on=%q off=%q", plainOn, plainOff)
	}
	if string(mdOn) != src {
		t.Errorf("markdown copy = %q, want %q", string(mdOn), src)
	}
	if strings.ContainsRune(string(plainOn), '\u2009') {
		t.Fatal("plain text copy contains U+2009 thin space")
	}
}

func TestPreviewCJKSpacingClickDragAndSearch(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS Preview geometry")
	}
	const line = "使用Go语言共12项，中English混排"
	src := line + "\n"
	on, tt := cjkPreviewRender(t, src, true, 900, 400)
	previewCJKSpacing = true
	defer func() { previewCJKSpacing = false }()

	gap := portrait.CJKLatinSpacingEm * 16
	for _, mark := range []string{"G", "语", "1", "项", "E", "混"} {
		pos := cjkPreviewUTF16At(t, src, mark)
		r, ok := on.RectUTF16(pos)
		if !ok {
			t.Fatalf("no rect for %q", mark)
		}
		y := r.Y + r.H/2
		for _, dx := range []float32{-gap / 2, 0.2} {
			tt.ClickAt(ui.Point{X: r.X + dx, Y: y})
			_, head := on.SelectionUTF16()
			if head != pos {
				t.Errorf("%q click at r.X%+v (%v) put caret at UTF-16 %d, want %d", mark, dx, r.X+dx, head, pos)
			}
		}
	}

	from := cjkPreviewUTF16At(t, src, "使")
	to := cjkPreviewUTF16At(t, src, "言") + 1
	ra, _ := on.RectUTF16(from)
	rz, _ := on.RectUTF16(to)
	tt.Drag(ui.Point{X: ra.X + 0.2, Y: ra.Y + ra.H/2}, ui.Point{X: rz.X - 0.2, Y: rz.Y + rz.H/2})
	tt.Frame()
	a, z := on.SelectionUTF16()
	got := cjkPreviewSliceUTF16(src, min(a, z), max(a, z))
	if got != "使用Go语言" {
		t.Fatalf("cross-gap drag selected %q (UTF-16 %d..%d), want 使用Go语言", got, a, z)
	}
	if on.Source() != src {
		t.Fatalf("source modified by selection: %q", on.Source())
	}

	on.state.Find("English")
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	count, _ := on.state.FindMatches()
	if count != 1 {
		t.Fatalf("Find English matches = %d, want 1", count)
	}
	qPos := cjkPreviewUTF16At(t, src, "English")
	on.SelectUTF16(qPos, qPos+len("English"))
	if sel := on.state.SelectedText(); sel != "English" {
		t.Fatalf("selected match text = %q, want English", sel)
	}
}

const cjkSampleDoc = "## 中西文微距样张（16 pt / 624 pt）\n\n使用Go语言与Markdown写文档，让English单词自然融入中文段落。\n\n共12项更新，延迟降到18ms，峰值内存约4.5MB，命中率提升97%。\n\n在`preview`模式里混排 `inlineCode` 与 **BoldEnglish** 以及 **中文加粗**。\n\n详情见[设计提案](https://example.com/design)与[Go文档](https://go.dev)的中英混排。\n\n中文（Go）与「English」，以及（12项）的标点旁不多加空隙。\n\n使用 Go 语言处理 12 个项目，已有空格的位置不再叠加间距。\n\n在一次完整的排版检查里，我们让 Preview 同时渲染中文段落、English 单词、连续数字 2026 以及 inlineCode 片段，观察长句在 624 pt 阅读宽度下折行之后，每一行的光标位置、选区范围和点击命中仍然准确落在原文边界上。\n"

func renderCJKSample(t *testing.T, enabled bool, scale float32) (*image.RGBA, float32) {
	t.Helper()
	d, tt := cjkPreviewRender(t, cjkSampleDoc, enabled, 900, 1000)
	tt.SetScale(scale)
	tt.SetFocused(false)
	tt.Frame()
	tt.Frame()
	first, okA := d.RectUTF16(cjkPreviewUTF16At(t, cjkSampleDoc, "使用"))
	last, okB := d.RectUTF16(len(utf16.Encode([]rune(cjkSampleDoc))))
	if !okA || !okB {
		t.Fatal("missing sample rects")
	}
	left := float64(first.X) - 8
	right := left + float64(portrait.DefaultReadingWidth) + 16
	top := float64(first.Y) - 12
	bottom := float64(last.Y+last.H) + 16
	img := tt.Image()
	bounds := image.Rect(int(left*float64(scale)), int(top*float64(scale)), int(right*float64(scale)), int(bottom*float64(scale))).Intersect(img.Bounds())
	out := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(out, out.Bounds(), img, bounds.Min, draw.Src)

	endProbe := cjkPreviewUTF16At(t, cjkSampleDoc, "与Markdown")
	a, _ := d.RectUTF16(cjkPreviewUTF16At(t, cjkSampleDoc, "使用"))
	b, _ := d.RectUTF16(endProbe)
	return out, b.X - a.X
}

func TestExportPreviewCJKSpacingComparison(t *testing.T) {
	dir := os.Getenv("MGG_CJK_SPACING_OUT_DIR")
	if dir == "" {
		t.Skip("set MGG_CJK_SPACING_OUT_DIR to export comparison PNGs")
	}
	if runtime.GOOS != "darwin" {
		t.Skip("comparison images are rendered on macOS")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	offImg, offW := renderCJKSample(t, false, 2)
	onImg, onW := renderCJKSample(t, true, 2)
	for name, img := range map[string]*image.RGBA{
		"preview-cjk-spacing-off.png": offImg,
		"preview-cjk-spacing-on.png":  onImg,
	} {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s %v", filepath.Join(dir, name), img.Bounds())
	}
	t.Logf("first line advance to 与Markdown: off %.2f on %.2f delta %.2f pt (%.1f%%)", offW, onW, onW-offW, (onW-offW)/offW*100)
}
