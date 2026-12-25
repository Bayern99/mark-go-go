package editor

import (
	"image"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	trackingSpacing = -0.56
	trackingHeading = "office affine waffle 汉字回退 fjord"
)

func trackingState(source string, width float32) *State {
	return &State{
		Buffer: NewBuffer(source), SoftWrap: true,
		LineNumbers: LineNumbersOff, NoFolding: true, NoActiveLine: true,
		NoScrollbars: true, NoScrollPastEnd: true,
		ReadingColumn: ReadingColumn{Width: width},
		Font:          Font{Family: "system-ui", Size: 16}, LineHeight: 1.5,
		Theme: &Theme{
			Background: style.Hex("#ffffff"), Text: style.Hex("#000000"),
			Selection: style.Hex("#0000ff"), InactiveSelection: style.Hex("#0000ff"),
			Cursor: style.Hex("#ff0000"),
		},
	}
}

func trackingHeadingStyle(spacing float32) LineStyle {
	return LineStyle{Line: 0, Font: Font{Size: 28, Weight: 600, LetterSpacing: spacing}, LineHeight: 36.0 / 28}
}

func trackingEditor(t *testing.T, source string, width, spacing float32) (*State, *ui.Tester) {
	t.Helper()
	st := trackingState(source, width)
	st.SetLineStyles([]LineStyle{trackingHeadingStyle(spacing)})
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, width+80, 360)
	tt.Frame()
	return st, tt
}

func runeBoundaries(s string) []int {
	out := make([]int, 0, utf8.RuneCountInString(s)+1)
	for i := range s {
		out = append(out, i)
	}
	return append(out, len(s))
}

func TestLineStyleLetterSpacingReachesShapingCaretsAndHits(t *testing.T) {
	source := trackingHeading + "\nplain"
	st, tt := trackingEditor(t, source, 640, trackingSpacing)
	plain, _ := trackingEditor(t, source, 640, 0)

	l := st.ed.view.line(0)
	owner := l.owner
	if owner == nil || owner.style.LetterSpacing != trackingSpacing || owner.widths.style.LetterSpacing != trackingSpacing {
		t.Fatalf("styled line laid out without its letter spacing: owner %v", owner)
	}
	if len(l.rows) != 1 {
		t.Fatalf("heading wrapped into %d rows at 640, want 1", len(l.rows))
	}
	if body := st.ed.view.style.LetterSpacing; body != 0 {
		t.Fatalf("unstyled lines took letter spacing %v, want 0", body)
	}

	want := shapeText(orShared(owner.sys), text.Params{Text: trackingHeading, Style: owner.style, NoWrap: true, KeepSpaces: true})
	start, _ := st.Rect(0)
	for k, off := range runeBoundaries(trackingHeading) {
		r, ok := st.Rect(off)
		if !ok {
			t.Fatalf("no caret at %d", off)
		}
		wx, _, _ := want.Caret(k)
		if got := r.X - start.X; math.Abs(float64(got-wx)) > 0.01 {
			t.Errorf("caret %d at %v, want the tracked shaping's %v", off, got, wx)
		}
		if off == len(trackingHeading) {
			continue
		}
		if got, hit := st.OffsetAt(ui.Point{X: r.X + 0.1, Y: r.Y + r.H/2}); !hit || got != off {
			t.Errorf("OffsetAt the caret of %d = (%d, %v)", off, got, hit)
		}
	}

	end, _ := st.Rect(len(trackingHeading))
	plainStart, _ := plain.Rect(0)
	plainEnd, _ := plain.Rect(len(trackingHeading))
	tracked, untracked := end.X-start.X, plainEnd.X-plainStart.X
	plainStyle := owner.style
	plainStyle.LetterSpacing = 0
	plainShape := shapeText(orShared(owner.sys), text.Params{Text: trackingHeading, Style: plainStyle, NoWrap: true, KeepSpaces: true})
	shapedDelta := plainShape.Width - want.Width
	if shapedDelta <= 0 || untracked-tracked <= 0 {
		t.Fatalf("tracked heading advances %v vs untracked %v (shaped %v vs %v), want tracked narrower", tracked, untracked, want.Width, plainShape.Width)
	}
	if delta := (untracked - tracked) - shapedDelta; math.Abs(float64(delta)) > 0.5 {
		t.Fatalf("editor advance reduction %v (tracked %v, untracked %v) differs from shaped %v (untracked %v, tracked %v) by %v", untracked-tracked, tracked, untracked, shapedDelta, plainShape.Width, want.Width, delta)
	}

	han := strings.Index(trackingHeading, "回")
	r, _ := st.Rect(han)
	tt.ClickAt(ui.Point{X: r.X + 0.1, Y: r.Y + r.H/2})
	if got := st.Selection().Head; got != han {
		t.Errorf("click before 回 put the caret at %d, want %d", got, han)
	}

	from, to := strings.Index(trackingHeading, "affine"), strings.Index(trackingHeading, " fjord")
	a, _ := st.Rect(from)
	b, _ := st.Rect(to)
	tt.Drag(ui.Point{X: a.X + 0.1, Y: a.Y + a.H/2}, ui.Point{X: b.X + 0.1, Y: b.Y + b.H/2})
	tt.Frame()
	if sel := st.Selection(); sel.Anchor != from || sel.Head != to {
		t.Fatalf("drag selected %d..%d, want %d..%d", sel.Anchor, sel.Head, from, to)
	}
	l = st.ed.view.line(0)
	rects := owner.rangeRects(l, &l.rows[0], from, to, nil)
	if len(rects) != 1 || math.Abs(float64(rects[0].W-(b.X-a.X))) > 0.01 {
		t.Errorf("selection rects %v, want one as wide as the tracked carets %v..%v", rects, a.X, b.X)
	}
	lo, hi := selectedExtent(tt.Image(), int(a.Y+2))
	if lo < 0 || math.Abs(float64(float32(lo)-a.X)) > 3 || math.Abs(float64(float32(hi)-b.X)) > 3 {
		t.Errorf("selection painted %d..%d, want the tracked carets %v..%v", lo, hi, a.X, b.X)
	}
}

func TestFamilyTokenSpanDropsLineLetterSpacing(t *testing.T) {
	const source = "# Heading `iW` tail `ab`"
	st := trackingState(source, 640)
	firstOpen := strings.IndexByte(source, '`')
	firstClose := strings.IndexByte(source[firstOpen+1:], '`') + firstOpen + 1
	secondOpen := strings.IndexByte(source[firstClose+1:], '`') + firstClose + 1
	secondClose := strings.IndexByte(source[secondOpen+1:], '`') + secondOpen + 1
	tick1, tick2, tick3, tick4 := firstOpen, firstClose+1, secondOpen, secondClose+1
	st.Buffer.SetLanguage(&Language{
		Name: "CodeSpanTest",
		Tokenizer: TokenizerFunc(func(line string, _ uint64, tokens []Token) ([]Token, uint64) {
			return append(tokens,
				Token{End: tick1, Kind: TokenHeading},
				Token{End: tick2, Kind: TokenCode},
				Token{End: tick3, Kind: TokenHeading},
				Token{End: tick4, Kind: TokenCode},
				Token{End: len(line), Kind: TokenText},
			), 0
		}),
	})
	st.Theme.Tokens[TokenCode].Family = "monospace"
	st.SetLineStyles([]LineStyle{trackingHeadingStyle(trackingSpacing)})
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 720, 360)
	tt.Frame()

	l := st.ed.view.line(0)
	owner := l.owner
	if owner == nil || owner.style.LetterSpacing != trackingSpacing {
		t.Fatalf("line owner style letter spacing %v, want %v", owner, trackingSpacing)
	}
	if face := st.ed.view.faces[TokenCode]; face>>2 == 0 || st.ed.view.faceStyle(face).LetterSpacing != 0 {
		t.Fatalf("code face %d letter spacing %v, want 0", face, st.ed.view.faceStyle(face).LetterSpacing)
	}

	decoded := text.DecodeSpans(owner.spansIn(source, l.faces, 0, len(source)))
	codeSpans := 0
	for k, sp := range decoded {
		if sp.Family == "monospace" {
			codeSpans++
			if !sp.SpacingSet || sp.LetterSpacing != 0 {
				t.Errorf("code span %+v, want letter spacing 0 with SpacingSet in monospace", sp)
			}
		} else if k == 0 && sp.SpacingSet {
			t.Errorf("plain heading span %+v set letter spacing explicitly", sp)
		}
	}
	if codeSpans != 2 {
		t.Fatalf("monospace code spans = %d (%+v), want 2", codeSpans, decoded)
	}

	for _, word := range []string{"iW", "ab"} {
		off := strings.Index(source, word)
		a, okA := st.Rect(off)
		b, okB := st.Rect(off + 1)
		c, okC := st.Rect(off + 2)
		if !okA || !okB || !okC || b.X <= a.X || math.Abs(float64((b.X-a.X)-(c.X-b.X))) > 0.1 {
			t.Errorf("code %q characters in a tracked heading are not monospaced: %v %v %v", word, a, b, c)
		}
	}
}

func selectedExtent(img *image.RGBA, y int) (lo, hi int) {
	lo, hi = -1, -1
	for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
		c := img.RGBAAt(x, y)
		if c.B > 0x80 && c.B > c.R && c.B > c.G {
			if lo < 0 {
				lo = x
			}
			hi = x
		}
	}
	return lo, hi
}

func TestLineStyleLetterSpacingWrapsNarrowRows(t *testing.T) {
	heading := trackingHeading + " " + trackingHeading
	source := heading + "\nplain"
	wide, _ := trackingEditor(t, source, 1200, trackingSpacing)
	wideUntracked, _ := trackingEditor(t, source, 1200, 0)
	tracked, untracked := wide.ed.view.line(0).rows[0].width, wideUntracked.ed.view.line(0).rows[0].width
	width := float32(math.Round(float64(tracked+untracked) / 2))
	if untracked-width < 4 || width-tracked < 4 {
		t.Fatalf("tracked %v and untracked %v widths too close to split at %v", tracked, untracked, width)
	}
	st, _ := trackingEditor(t, source, width, trackingSpacing)
	plain, _ := trackingEditor(t, source, width, 0)
	if n := len(st.ed.view.line(0).rows); n != 1 {
		t.Errorf("tracked heading %v wide took %d rows at %v, want 1", tracked, n, width)
	}
	if n := len(plain.ed.view.line(0).rows); n < 2 {
		t.Errorf("untracked heading %v wide took %d rows at %v, want it to wrap", untracked, n, width)
	}

	for _, pure := range []string{strings.Repeat("H", 40), strings.Repeat("汉字回退", 8)} {
		pureSource := pure + "\nplain"
		pureWide, _ := trackingEditor(t, pureSource, 1200, trackingSpacing)
		pureUntracked, _ := trackingEditor(t, pureSource, 1200, 0)
		trackedW := pureWide.ed.view.line(0).rows[0].width
		untrackedW := pureUntracked.ed.view.line(0).rows[0].width
		mid := float32(math.Round(float64(trackedW+untrackedW) / 2))
		if untrackedW-mid < 4 || mid-trackedW < 4 {
			t.Fatalf("pure heading %q tracked %v and untracked %v widths too close to split at %v", pure, trackedW, untrackedW, mid)
		}
		trackedMid, _ := trackingEditor(t, pureSource, mid, trackingSpacing)
		untrackedMid, _ := trackingEditor(t, pureSource, mid, 0)
		if n := len(trackedMid.ed.view.line(0).rows); n != 1 {
			t.Errorf("pure tracked heading %q %v wide took %d rows at %v, want 1", pure, trackedW, n, mid)
		}
		if n := len(untrackedMid.ed.view.line(0).rows); n < 2 {
			t.Errorf("pure untracked heading %q %v wide took %d rows at %v, want it to wrap", pure, untrackedW, n, mid)
		}
	}

	narrow, _ := trackingEditor(t, source, 180, trackingSpacing)
	v := &narrow.ed.view
	l := v.line(0)
	if len(l.rows) < 3 {
		t.Fatalf("heading took %d rows at 180, want it wrapped", len(l.rows))
	}
	owner := l.owner
	for i := range l.rows {
		row := &l.rows[i]
		width := float32(0)
		for j := range row.pieces {
			width += owner.piece(l, &row.pieces[j]).Width
		}
		if row.indent-owner.leftInset+width > owner.wrapWidth+0.5 {
			t.Errorf("row %d is %v wide past the wrap width %v", i, width, owner.wrapWidth)
		}
		off := l.start + l.fromDisp(row.from)
		r, ok := narrow.Rect(off)
		if !ok {
			t.Fatalf("no caret at row %d start %d", i, off)
		}
		if got, hit := narrow.OffsetAt(ui.Point{X: r.X + 0.1, Y: r.Y + r.H/2}); !hit || got != off {
			t.Errorf("OffsetAt row %d start = (%d, %v), want %d", i, got, hit, off)
		}
	}
	if got := l.start + l.fromDisp(l.rows[len(l.rows)-1].to); got != len(heading) {
		t.Errorf("rows end at %d, want the heading's %d bytes", got, len(heading))
	}
}

func sameImage(a, b *image.RGBA) bool {
	return a.Bounds() == b.Bounds() && string(a.Pix) == string(b.Pix)
}

func TestFontLetterSpacingRepaintsWarmRows(t *testing.T) {
	source := trackingHeading + "\nplain"
	st := trackingState(source, 400)
	st.SetLineStyles([]LineStyle{{Line: 0, Font: Font{Size: 28}}})
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 480, 120)
	tt.Frame()
	before := image.NewRGBA(tt.Image().Bounds())
	copy(before.Pix, tt.Image().Pix)

	st.Font.LetterSpacing = trackingSpacing
	st.Refresh()
	tt.Frame()

	if got := st.ed.view.line(0).owner.style.LetterSpacing; got != trackingSpacing {
		t.Errorf("styled line without its own letter spacing took %v, want the editor's %v", got, trackingSpacing)
	}

	cold := trackingState(source, 400)
	cold.Font.LetterSpacing = trackingSpacing
	cold.SetLineStyles([]LineStyle{{Line: 0, Font: Font{Size: 28}}})
	ct := ui.NewTester(func() { View(cold).Style(style.Size(style.Fill, style.Fill)) }, 480, 120)
	ct.Frame()
	if sameImage(before, ct.Image()) {
		t.Fatal("letter spacing painted nothing different")
	}
	if !sameImage(tt.Image(), ct.Image()) {
		t.Fatal("warm rows kept painting the old letter spacing")
	}
}

func TestLineStyleLetterSpacingRepaintsWarmRows(t *testing.T) {
	source := trackingHeading + "\nplain"
	st, tt := trackingEditor(t, source, 640, 0)
	before := image.NewRGBA(tt.Image().Bounds())
	copy(before.Pix, tt.Image().Pix)

	st.SetLineStyles([]LineStyle{trackingHeadingStyle(trackingSpacing)})
	tt.Frame()

	_, ct := trackingEditor(t, source, 640, trackingSpacing)
	if sameImage(before, ct.Image()) {
		t.Fatal("letter spacing painted nothing different")
	}
	if !sameImage(tt.Image(), ct.Image()) {
		t.Fatal("warm styled rows kept painting the old letter spacing")
	}
}
