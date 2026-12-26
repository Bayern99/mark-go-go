package editor

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const cjkTestGap float32 = 2.0

func cjkGeometryState(source string, width, gap float32) *State {
	st := &State{
		Buffer: NewBuffer(source), SoftWrap: true,
		LineNumbers: LineNumbersOff, NoFolding: true, NoActiveLine: true,
		NoScrollbars: true, NoScrollPastEnd: true,
		ReadingColumn: ReadingColumn{Width: width},
		Font:          Font{Family: "system-ui", Size: 16, CJKSpacing: gap}, LineHeight: 1.75,
		Theme: &Theme{
			Background: style.Hex("#ffffff"), Text: style.Hex("#000000"),
			Selection: style.Hex("#0000ff"), InactiveSelection: style.Hex("#0000ff"),
			Cursor: style.Hex("#ff0000"), Match: style.Hex("#ffee00"), CurrentMatch: style.Hex("#ffaa00"),
		},
	}
	st.Theme.Tokens[TokenStrong].Bold = true
	st.Theme.Tokens[TokenCode].Family = "monospace"
	return st
}

func cjkGeometryEditor(t *testing.T, source string, width, gap float32, lang *Language) (*State, *ui.Tester) {
	t.Helper()
	st := cjkGeometryState(source, width, gap)
	if lang != nil {
		st.Buffer.SetLanguage(lang)
	}
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, width+80, 480)
	tt.Frame()
	return st, tt
}

func TestCJKSpacingShapingCaretsAndHitsAgree(t *testing.T) {
	const source = "使用Go语言共12项"
	spaced, _ := cjkGeometryEditor(t, source, 624, cjkTestGap, nil)
	plain, _ := cjkGeometryEditor(t, source, 624, 0, nil)

	if spaced.Buffer.String() != source || plain.Buffer.String() != source {
		t.Fatalf("buffer text changed: %q vs %q", spaced.Buffer.String(), plain.Buffer.String())
	}
	l := spaced.ed.view.line(0)
	pl := plain.ed.view.line(0)
	if len(l.rows) != 1 || len(pl.rows) != 1 {
		t.Fatalf("rows = %d and %d, want 1", len(l.rows), len(pl.rows))
	}
	lay := spaced.ed.view.piece(l, &l.rows[0].pieces[0])
	play := plain.ed.view.piece(pl, &pl.rows[0].pieces[0])
	const boundaries = 4
	if delta := lay.Width - play.Width; math.Abs(float64(delta-boundaries*cjkTestGap)) > 0.05 {
		t.Fatalf("shaped width delta %v, want %v (shaped %v vs %v, row %v)", delta, boundaries*cjkTestGap, lay.Width, play.Width, l.rows[0].width)
	}
	if math.Abs(float64(l.rows[0].width-lay.Width)) > 0.05 {
		t.Fatalf("row width %v differs from shaped width %v", l.rows[0].width, lay.Width)
	}
	glyphs := lay.Lines[0].Glyphs
	pglyphs := play.Lines[0].Glyphs
	if len(glyphs) != len(pglyphs) || len(glyphs) == 0 {
		t.Fatalf("glyph count %d vs %d", len(glyphs), len(pglyphs))
	}

	start, _ := spaced.Rect(0)
	pstart, _ := plain.Rect(0)
	byteOffsets := runeBoundaries(source)
	for k, off := range byteOffsets {
		r, ok := spaced.Rect(off)
		if !ok {
			t.Fatalf("no rect at byte %d", off)
		}
		pr, _ := plain.Rect(off)
		x, _, _ := lay.Caret(k)
		px, _, _ := play.Caret(k)
		if math.Abs(float64(r.X-start.X-x)) > 0.05 || math.Abs(float64(pr.X-pstart.X-px)) > 0.05 {
			t.Errorf("caret byte %d dx %v, shaped caret %v (plain %v vs %v)", off, r.X-start.X, x, pr.X-pstart.X, px)
		}
		if hit, ok := spaced.OffsetAt(ui.Point{X: r.X + 0.1, Y: r.Y + r.H/2}); !ok || hit != off {
			t.Errorf("OffsetAt caret of byte %d = (%d, %v)", off, hit, ok)
		}
	}

	caretX0, _, _ := lay.Caret(0)
	for _, mark := range []string{"G", "语", "1", "项"} {
		idx := strings.Index(source, mark)
		runeIdx := 0
		for pos := range source {
			if pos < idx {
				runeIdx++
			}
		}
		var prevG, nextG *text.Glyph
		for gi := range glyphs {
			if glyphs[gi].Cluster == runeIdx {
				prevG = &glyphs[gi-1]
				nextG = &glyphs[gi]
				break
			}
		}
		if nextG == nil || prevG == nil {
			t.Fatalf("no glyphs around %q", mark)
		}
		leftEdge := start.X - caretX0 + prevG.X + prevG.Advance
		rightEdge := start.X - caretX0 + nextG.X
		if math.Abs(float64(rightEdge-leftEdge-cjkTestGap)) > 0.05 {
			t.Errorf("glyph gap before %q = %v, want %v", mark, rightEdge-leftEdge, cjkTestGap)
		}
		mid := (leftEdge + rightEdge) / 2
		if got, ok := spaced.OffsetAt(ui.Point{X: mid, Y: start.Y + l.rowHeight/2}); !ok || got != idx {
			t.Errorf("click at gap midpoint %v before %q = (%d, %v), want %d", mid, mark, got, ok, idx)
		}
	}
}

func TestCJKSpacingFacesWrapDragAndSearch(t *testing.T) {
	const source = "中English混排 **Bold英** 共12项 code里，Go 空间"
	b0 := strings.Index(source, "**")
	b1 := strings.LastIndex(source, "**")
	lang := &Language{
		Name: "CJKSpacingTest",
		Tokenizer: TokenizerFunc(func(line string, _ uint64, tokens []Token) ([]Token, uint64) {
			bA := strings.Index(source, "Bold")
			bZ := bA + len("Bold")
			cA := strings.Index(source, "code")
			cZ := cA + len("code")
			return append(tokens,
				Token{End: bA, Kind: TokenText},
				Token{End: bZ, Kind: TokenStrong},
				Token{End: cA, Kind: TokenText},
				Token{End: cZ, Kind: TokenCode},
				Token{End: len(line), Kind: TokenText},
			), 0
		}),
	}
	spaced, tt := cjkGeometryEditor(t, source, 150, cjkTestGap, lang)
	plain, _ := cjkGeometryEditor(t, source, 150, 0, lang)
	for _, st := range []*State{spaced, plain} {
		st.SetReplacements([]Replacement{{Start: b0, End: b0 + 2, Text: ""}, {Start: b1, End: b1 + 2, Text: ""}})
	}
	tt.Frame()
	spaced.ed.update()
	plain.ed.update()

	l := spaced.ed.view.line(0)
	v := l.owner
	if v == nil || v.font.CJKSpacing != cjkTestGap {
		t.Fatalf("body owner CJKSpacing = %v, want %v", v, cjkTestGap)
	}
	spans := text.DecodeSpans(v.spansIn(l.disp, l.faces, 0, len(l.disp)))
	monoSpans, margins := 0, 0
	for _, sp := range spans {
		if sp.Family == "monospace" {
			monoSpans++
		}
		if sp.MarginLeft != 0 {
			if sp.MarginLeft != cjkTestGap {
				t.Errorf("span margin %v, want %v", sp.MarginLeft, cjkTestGap)
			}
			margins++
		}
	}
	if monoSpans == 0 || margins == 0 {
		t.Fatalf("decoded spans have %d mono and %d margins: %+v", monoSpans, margins, spans)
	}

	for ri, row := range l.rows {
		indent := row.indent
		endX := indent
		for pi := range row.pieces {
			pc := &row.pieces[pi]
			lay := v.piece(l, pc)
			pend := indent + pc.x + lay.Width
			if pend > endX {
				endX = pend
			}
			if pend > v.wrapWidth+0.5 {
				t.Errorf("row %d piece %d ends at %v past wrap width %v", ri, pi, pend, v.wrapWidth)
			}
		}
		if math.Abs(float64(row.width-(endX-indent))) > 0.05 {
			t.Errorf("row %d width %v differs from placed pieces end %v", ri, row.width, endX-indent)
		}
	}

	from := strings.Index(source, "E")
	to := strings.Index(source, "混")
	a, _ := spaced.Rect(from)
	b, _ := spaced.Rect(to)
	tt.Drag(ui.Point{X: a.X + 0.2, Y: a.Y + a.H/2}, ui.Point{X: b.X + 0.2, Y: b.Y + b.H/2})
	tt.Frame()
	if sel := spaced.Selection(); sel.Anchor != from || sel.Head != to {
		t.Fatalf("drag selected %+v, want %d..%d", sel, from, to)
	}
	if got := spaced.SelectedText(); got != source[from:to] {
		t.Fatalf("SelectedText = %q, want %q", got, source[from:to])
	}
	if spaced.Buffer.String() != source {
		t.Fatalf("buffer mutated by drag selection: %q", spaced.Buffer.String())
	}

	qStart := strings.Index(source, "English")
	qEnd := qStart + len("English")
	spaced.Find("English")
	spaced.ed.update()
	tt.Frame()
	var match diffRange
	found := false
	for _, m := range spaced.ed.find.matches {
		if m.start == qStart && m.end == qEnd {
			match, found = m, true
		}
	}
	if !found {
		t.Fatalf("find matches %+v, want %d..%d", spaced.ed.find.matches, qStart, qEnd)
	}
	l = spaced.ed.view.line(0)
	v = l.owner
	da, dz := l.toDisp(match.start-l.start, false), l.toDisp(match.end-l.start, false)
	checked := false
	for ri := range l.rows {
		row := &l.rows[ri]
		if da >= row.to || dz <= row.from {
			continue
		}
		pa, pb := max(da, row.from), min(dz, row.to)
		rects := v.rangeRects(l, row, da, pb, nil)
		if len(rects) == 0 {
			continue
		}
		pc := &row.pieces[0]
		lay := v.piece(l, pc)
		ra := utf8.RuneCountInString(l.disp[pc.from:max(pa, pc.from)])
		rb := ra + utf8.RuneCountInString(l.disp[max(pa, pc.from):min(pb, pc.to)])
		var gx0, gx1 float32
		first := true
		for _, g := range lay.Lines[0].Glyphs {
			if g.Cluster < ra || g.Cluster >= rb {
				continue
			}
			if first {
				gx0 = g.X
				first = false
			}
			gx1 = max(gx1, g.X+g.Advance)
		}
		if math.Abs(float64(rects[0].X-(row.startX()+pc.x+gx0))) > 0.05 || math.Abs(float64(rects[0].X+rects[0].W-(row.startX()+pc.x+gx1))) > 0.05 {
			t.Errorf("search highlight rect %v, want glyph bounds %v..%v", rects[0], row.startX()+pc.x+gx0, row.startX()+pc.x+gx1)
		}
		checked = true
	}
	if !checked {
		t.Fatal("search highlight not checked on any row")
	}
	_ = plain
}

func TestCJKSpacingOffAndLineStyleScope(t *testing.T) {
	const source = "# 标题Heading测试\n正文Body中文"
	st := cjkGeometryState(source, 624, 4)
	st.SetLineStyles([]LineStyle{{Line: 0, Font: Font{Size: 24, Weight: 600}, LineHeight: 1.5}})
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 720, 400)
	tt.Frame()

	heading := st.ed.view.line(0)
	body := st.ed.view.line(1)
	if heading.owner.font.CJKSpacing != 0 {
		t.Errorf("styled heading inherited CJKSpacing %v, want 0", heading.owner.font.CJKSpacing)
	}
	if body.owner.font.CJKSpacing != 4 {
		t.Errorf("body line CJKSpacing = %v, want 4", body.owner.font.CJKSpacing)
	}
	for _, sp := range text.DecodeSpans(heading.owner.spansIn(heading.disp, heading.faces, 0, len(heading.disp))) {
		if sp.MarginLeft != 0 {
			t.Errorf("heading span has MarginLeft %v, want 0", sp.MarginLeft)
		}
	}

	off := cjkGeometryState("正文Body中文", 624, 0)
	ttOff := ui.NewTester(func() { View(off).Style(style.Size(style.Fill, style.Fill)) }, 704, 400)
	ttOff.Frame()
	ol := off.ed.view.line(0)
	for _, sp := range text.DecodeSpans(ol.owner.spansIn(ol.disp, ol.faces, 0, len(ol.disp))) {
		if sp.MarginLeft != 0 {
			t.Errorf("off-state span has MarginLeft %v", sp.MarginLeft)
		}
	}
	if got := ol.owner.spansIn("plain ascii", nil, 0, len("plain ascii")); got != "" {
		t.Errorf("off-state ascii spans = %q, want empty", got)
	}
}
