package nativeeditor

import (
	"math"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestOnlyPlainPreviewH1AndH2AreTracked(t *testing.T) {
	tok := portrait.EditorFor(16, 13, 640)
	want := [6]float32{portrait.Type.Display.Tracking, portrait.Type.Title.Tracking}
	for level := 1; level <= 6; level++ {
		if got := headingStyle(0, level, tok).Font.LetterSpacing; got != want[level-1] {
			t.Errorf("H%d letter spacing %v, want %v", level, got, want[level-1])
		}
	}
	if got := openingTitleStyle(0).Font.LetterSpacing; got != 0 {
		t.Errorf("opening title letter spacing %v, want 0", got)
	}
}

func TestPreviewHeadingInlineCodeKeepsMonoAdvance(t *testing.T) {
	const source = "# Heading `iWX` tail `iWX`\n\n## Sub `iWX` tail `iWX`\n"
	d := New(source)
	d.SetMode(Preview)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 900, 400)
	tt.Frame()

	monoAdvance := func(size float32) float32 {
		ref := ui.NewTester(func() {
			ui.Row().Children(func() {
				ui.Text("iWX").Style(s.Font(portrait.FontMono), s.FontSize(size), s.FontWeight(600), s.LetterSpacing(0))
			})
		}, 600, 100)
		ref.Frame()
		r, ok := ref.Find("iWX")
		if !ok {
			t.Fatal("reference mono text missing")
		}
		return r.W / 3
	}

	text := d.state.Buffer.Snapshot().String()
	for _, h := range []struct {
		mark string
		size float32
	}{{"# ", portrait.Type.Display.Size}, {"## ", portrait.Type.Title.Size}} {
		lineStart := strings.Index(text, h.mark)
		lineEnd := lineStart + strings.IndexByte(text[lineStart:], '\n')
		wantMono := monoAdvance(h.size)
		for pos := lineStart; ; {
			i := strings.Index(text[pos:lineEnd], "iWX")
			if i < 0 {
				break
			}
			off := pos + i
			a, okA := d.state.Rect(off)
			b, okB := d.state.Rect(off + 1)
			c, okC := d.state.Rect(off + 2)
			if !okA || !okB || !okC || math.Abs(float64((b.X-a.X)-(c.X-b.X))) > 0.1 || math.Abs(float64((b.X-a.X)-wantMono)) > 0.05 {
				t.Errorf("%s inline code at %d rects %v %v %v, want mono advance %v", strings.TrimSpace(h.mark), off, a, b, c, wantMono)
			}
			pos = off + 2
		}
	}
}
