package nativeeditor_test

import (
	"image"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func utf16At(t *testing.T, src, before string) int {
	t.Helper()
	p := strings.Index(src, before)
	if p < 0 {
		t.Fatalf("missing %q", before)
	}
	return utf8.RuneCountInString(src[:p])
}

func TestMarkdownSourceIsSetInCodeLeading(t *testing.T) {
	const src = "first line\nsecond line\nthird line\n"
	d := nativeeditor.New(src)
	d.SetMode(nativeeditor.Markdown)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 600, 300)
	tt.Frame()
	a, _ := d.RectUTF16(utf16At(t, src, "second"))
	b, _ := d.RectUTF16(utf16At(t, src, "third"))
	if got := b.Y - a.Y; got != 22 {
		t.Fatalf("Markdown source lines are %v apart, want 22 (IBM Plex Mono 13/22)", got)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestPreviewCodeBlockIsSetInCodeLeading(t *testing.T) {
	const src = "Before\n\n```go\nalpha()\nbeta()\n```\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 800, 400)
	tt.Frame()
	a, _ := d.RectUTF16(utf16At(t, src, "alpha"))
	b, _ := d.RectUTF16(utf16At(t, src, "beta"))
	if got := b.Y - a.Y; got != 22 {
		t.Fatalf("code lines are %v apart, want 22 (IBM Plex Mono 13/22)", got)
	}
	uitest.AssertReactiveClean(t, tt)
}

const glyphScale = 4

func inkBox(img *image.RGBA, r ui.Rect) (image.Rectangle, int) {
	box, ink := image.Rectangle{}, 0
	for y := int(r.Y * glyphScale); y < int((r.Y+r.H)*glyphScale); y++ {
		for x := int(r.X * glyphScale); x < int((r.X+r.W)*glyphScale); x++ {
			c := img.RGBAAt(x, y)
			if int(c.R)+int(c.G)+int(c.B) < 3*160 {
				ink += 255*3 - int(c.R) - int(c.G) - int(c.B)
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box.Sub(box.Min), ink
}

func referenceGlyph(t *testing.T, family, glyph string, size float32) (image.Rectangle, int) {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff")), s.Padding(20)).Children(func() {
			ui.Text(glyph).Style(s.Font(family), s.FontSize(size), s.TextColor(s.Hex("#1d1d1f")))
		})
	}, 200, 120)
	tt.SetScale(glyphScale)
	tt.Frame()
	r, ok := tt.Find(glyph)
	if !ok {
		t.Fatal("reference glyph missing")
	}
	return inkBox(tt.Image(), ui.Rect{X: r.X - 2, Y: r.Y - 2, W: r.W + 4, H: r.H + 4})
}

func TestPreviewSetsHanInTheStackHanFamilyBesideLatin(t *testing.T) {
	const src = "Portrait 写作 sample.\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 800, 300)
	tt.SetScale(glyphScale)
	tt.Frame()
	at := utf16At(t, src, "写")
	a, _ := d.RectUTF16(at)
	b, _ := d.RectUTF16(at + 1)
	got, gotInk := inkBox(tt.Image(), ui.Rect{X: a.X, Y: a.Y, W: b.X - a.X, H: a.H})
	han := strings.Split(portrait.FontHan, ", ")[0]
	want, wantInk := referenceGlyph(t, han, "写", 16)
	system, _ := referenceGlyph(t, "sans-serif", "写", 16)
	if !similar(got, want) || (!similar(want, system) && similar(got, system)) || gotInk < wantInk*9/10 || gotInk > wantInk*11/10 {
		t.Fatalf("写 in Preview has ink box %v (%d), want the stack's Han family %q %v (%d); system fallback %v", got, gotInk, han, want, wantInk, system)
	}
}

func TestPreviewDisplayHeadingsUseInterDisplayAtTheirOwnSize(t *testing.T) {
	for _, tc := range []struct {
		src            string
		size, tracking float32
	}{{"# HHHHHHHHHH\n", 28, portrait.Type.Display.Tracking}, {"## HHHHHHHHHH\n", 20, portrait.Type.Title.Tracking}} {
		d := nativeeditor.New(tc.src)
		tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 900, 300)
		tt.Frame()
		start := utf16At(t, tc.src, "H")
		a, _ := d.RectUTF16(start)
		b, _ := d.RectUTF16(start + 10)
		ref := ui.NewTester(func() {
			ui.Row().Children(func() {
				ui.Text("HHHHHHHHHH").Style(s.Font("Inter Display"), s.FontSize(tc.size), s.FontWeight(600), s.LetterSpacing(tc.tracking))
			})
		}, 900, 100)
		ref.Frame()
		r, _ := ref.Find("HHHHHHHHHH")
		if got := b.X - a.X; got < r.W-0.5 || got > r.W+0.5 {
			t.Errorf("%q advances %v, want %v (Inter Display at %v)", strings.TrimSpace(tc.src), got, r.W, tc.size)
		}
	}
}

func similar(a, b image.Rectangle) bool {
	dx, dy := a.Dx()-b.Dx(), a.Dy()-b.Dy()
	return dx*dx <= 4 && dy*dy <= 4
}

const trackedHeading = "office affine 汉字回退 fjord"

func referenceAdvance(t *testing.T, text string, size, tracking float32) float32 {
	t.Helper()
	ref := ui.NewTester(func() {
		ui.Row().Children(func() {
			ui.Text(text).Style(s.Font(portrait.FontDisplay), s.FontSize(size), s.FontWeight(600), s.LetterSpacing(tracking))
		})
	}, 1200, 100)
	ref.Frame()
	r, ok := ref.Find(text)
	if !ok {
		t.Fatalf("reference %q missing", text)
	}
	return r.W
}

func TestPreviewHeadingsCarryTheirTrackingThroughLigaturesHanAndHits(t *testing.T) {
	for _, tc := range []struct {
		marks string
		style portrait.TypeStyle
	}{{"#", portrait.Type.Display}, {"##", portrait.Type.Title}} {
		src := "Lead.\n\n" + tc.marks + " " + trackedHeading + "\n\nBody.\n"
		d := nativeeditor.New(src)
		tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 900, 400)
		tt.Frame()
		start := utf16At(t, src, "office")
		end := start + utf8.RuneCountInString(trackedHeading)
		advance := func() float32 {
			a, _ := d.RectUTF16(start)
			b, _ := d.RectUTF16(end)
			return b.X - a.X
		}
		got := advance()
		tracked := referenceAdvance(t, trackedHeading, tc.style.Size, tc.style.Tracking)
		plain := referenceAdvance(t, trackedHeading, tc.style.Size, 0)
		if got < tracked-0.5 || got > tracked+0.5 {
			t.Errorf("%s %q advances %v, want the tracked %v (untracked %v)", tc.marks, trackedHeading, got, tracked, plain)
		}
		if plain-tracked <= 0 || plain-got < plain-tracked-0.5 || plain-got > plain-tracked+0.5 {
			t.Errorf("%s advance reduction %v (tracked %v, untracked %v), want shaped reference reduction %v", tc.marks, plain-got, got, plain, plain-tracked)
		}
		for _, at := range []string{"ffine", "汉", "回", "fjord"} {
			pos := utf16At(t, src, at)
			r, _ := d.RectUTF16(pos)
			tt.ClickAt(ui.Point{X: r.X + 0.1, Y: r.Y + r.H/2})
			if _, head := d.SelectionUTF16(); head != pos {
				t.Errorf("%s click before %q put the caret at %d, want %d", tc.marks, at, head, pos)
			}
		}
		d.SetMode(nativeeditor.Markdown)
		tt.Frame()
		d.SetMode(nativeeditor.Preview)
		tt.Frame()
		if again := advance(); again != got {
			t.Errorf("%s advances %v after a round trip through Markdown, want %v", tc.marks, again, got)
		}
		uitest.AssertReactiveClean(t, tt)
	}
}

func TestPreviewTrackedHeadingWrapsInANarrowWindowWithHits(t *testing.T) {
	heading := strings.Repeat(trackedHeading+" ", 3) + "end"
	src := "Lead.\n\n# " + heading + "\n\nBody.\n"
	d := nativeeditor.New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 420, 600)
	tt.Frame()
	start := utf16At(t, src, "office")
	first, _ := d.RectUTF16(start)
	rows, prevY := 1, first.Y
	for k := range utf8.RuneCountInString(heading) {
		r, ok := d.RectUTF16(start + k)
		if !ok {
			t.Fatalf("no caret at heading rune %d", k)
		}
		if r.X+1 > 420 {
			t.Errorf("heading rune %d at %v runs past the 420 window", k, r.X)
		}
		if r.Y == prevY {
			continue
		}
		rows++
		prevY = r.Y
		tt.ClickAt(ui.Point{X: r.X + 0.1, Y: r.Y + r.H/2})
		if _, head := d.SelectionUTF16(); head != start+k {
			t.Errorf("click at the start of row %d put the caret at %d, want %d", rows, head, start+k)
		}
	}
	if rows < 2 {
		t.Fatalf("tracked heading took %d rows at 420, want it wrapped", rows)
	}
	uitest.AssertReactiveClean(t, tt)
}
