package editor

import (
	"bytes"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func rawBufferBytes(t *testing.T, b *Buffer) string {
	t.Helper()
	var out bytes.Buffer
	if _, err := b.WriteTo(&out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestSourceBufferPreservesEndingsAndJoinSourceCRLF(t *testing.T) {
	src := "a\rx\nb\r\nc\n"
	b := NewSourceBuffer(src)
	if got := rawBufferBytes(t, b); got != src {
		t.Fatalf("initial raw bytes = %q, want %q", got, src)
	}

	if got := b.Snapshot().RawSlice(0, b.Snapshot().Len()); got != src {
		t.Fatalf("RawSlice = %q, want %q", got, src)
	}

	if !b.ReplaceAtVersion(b.Version(), 2, 3, "") {
		t.Fatal("ReplaceAtVersion failed for current version")
	}
	if got := rawBufferBytes(t, b); got != "a\r\nb\r\nc\n" {
		t.Fatalf("after joining CR and LF raw bytes = %q, want %q", got, "a\r\nb\r\nc\n")
	}
	if !b.Undo() {
		t.Fatal("Undo failed")
	}
	if got := rawBufferBytes(t, b); got != src {
		t.Fatalf("after Undo of joined CRLF raw bytes = %q, want %q", got, src)
	}

	b.Set("a\nb\r\nc\n")
	if got := rawBufferBytes(t, b); got != "a\nb\r\nc\n" {
		t.Fatalf("Set on NewSourceBuffer raw bytes = %q, want %q", got, "a\nb\r\nc\n")
	}
	if !b.Undo() {
		t.Fatal("Undo after Set failed")
	}
	if got := rawBufferBytes(t, b); got != src {
		t.Fatalf("after Undo of Set raw bytes = %q, want %q", got, src)
	}
}

func TestSourceBufferReplaceAtVersionCompositionAndUndoStateID(t *testing.T) {
	b := NewSourceBuffer("hello")
	if b.UndoStateID() != 0 {
		t.Fatalf("initial UndoStateID = %d, want 0", b.UndoStateID())
	}
	if b.ReplaceAtVersion(b.Version()+1, 0, 0, "x") {
		t.Fatal("ReplaceAtVersion accepted stale version")
	}
	if b.ReplaceAtVersion(b.Version(), -1, 0, "x") || b.ReplaceAtVersion(b.Version(), 3, 2, "x") {
		t.Fatal("ReplaceAtVersion accepted invalid offsets")
	}

	owner := new(int)
	if !b.ReplaceCompositionAtVersion(b.Version(), 5, 5, "a", owner) {
		t.Fatal("ReplaceCompositionAtVersion insert failed")
	}
	if !b.ReplaceCompositionAtVersion(b.Version(), 5, 6, "", owner) {
		t.Fatal("ReplaceCompositionAtVersion revert failed")
	}
	b.EndComposition(owner)
	if b.CanUndo() {
		t.Fatal("EndComposition did not drop no-op composition transaction")
	}

	if !b.ReplaceCompositionAtVersion(b.Version(), 5, 5, "!", owner) {
		t.Fatal("ReplaceCompositionAtVersion commit failed")
	}
	b.EndComposition(owner)
	id1 := b.UndoStateID()
	if id1 == 0 {
		t.Fatal("UndoStateID stayed 0 after edit")
	}

	b.EndTyping()
	if !b.ReplaceAtVersion(b.Version(), 6, 6, "?") {
		t.Fatal("second ReplaceAtVersion failed")
	}
	id2 := b.UndoStateID()
	if id2 <= id1 {
		t.Fatalf("UndoStateID did not advance: id1=%d id2=%d", id1, id2)
	}
	b.Undo()
	if got := b.UndoStateID(); got != id1 {
		t.Fatalf("UndoStateID after Undo = %d, want %d", got, id1)
	}

	for range undoMax + 5 {
		b.EndTyping()
		b.ReplaceAtVersion(b.Version(), 0, 0, "x")
	}
	for b.Undo() {
	}
	if got := b.UndoStateID(); got == 0 {
		t.Fatal("UndoStateID fell back to 0 instead of evicted baseTxID")
	}

	b.Reset("fresh")
	if got := b.UndoStateID(); got != 0 {
		t.Fatalf("UndoStateID after Reset = %d, want 0", got)
	}

	st := &State{Buffer: b}
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)).AutoFocus() }, 240, 120)
	tt.Frame()
	if st.Composing() {
		t.Fatal("Composing() started true")
	}
	st.ed.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
	if !st.Composing() {
		t.Fatal("Composing() = false during marked text")
	}
	st.ed.UnmarkText()
	if st.Composing() {
		t.Fatal("Composing() = true after UnmarkText")
	}
}

func TestSourceBufferCopyPastePreservesRawLineEndings(t *testing.T) {
	b := NewSourceBuffer("one\r\ntwo\r\n")
	st := &State{Buffer: b, LineNumbers: LineNumbersOff, NoFolding: true}
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)).AutoFocus() }, 300, 140)
	tt.Frame()

	st.Select(0, b.Snapshot().Len())
	st.ed.copy(false)
	if got := tt.Clipboard(); got != "one\r\ntwo\r\n" {
		t.Fatalf("copied clipboard = %q, want CRLF preserved", got)
	}

	st.Select(b.Snapshot().Len(), b.Snapshot().Len())
	st.ed.paste("three\r\nfour\r", false)
	if got := rawBufferBytes(t, b); got != "one\r\ntwo\r\nthree\r\nfour\r" {
		t.Fatalf("pasted raw bytes = %q, want %q", got, "one\r\ntwo\r\nthree\r\nfour\r")
	}
}

func TestTextProjectionAccessibilityClipboardAndInputSelect(t *testing.T) {
	src := "**bold**"
	b := NewSourceBuffer(src)
	st := &State{
		Buffer:      b,
		LineNumbers: LineNumbersOff,
		NoFolding:   true,
		Projection: &TextProjection{
			Text: func(start, end int) string {
				return strings.ReplaceAll(src[start:end], "*", "")
			},
			SourceOffset: func(displayRune int) int {
				return min(len(src), displayRune+2)
			},
			Markdown: func(start, end int) string {
				return src[start:end]
			},
		},
	}
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)).AutoFocus() }, 300, 120)
	tt.Frame()

	st.ed.SetTextSelection(ui.TextInputRange{Start: 1, End: 3})
	sel := st.Selection()
	if sel.Anchor != 3 || sel.Head != 5 {
		t.Fatalf("projected SetTextSelection = %d..%d, want 3..5", sel.Anchor, sel.Head)
	}

	st.Select(0, len(src))
	tt.Frame()
	var node platform.AccessNode
	st.ed.accessibility(&node)
	if node.Value != "bold" || node.SelStart != 0 || node.SelEnd != 4 {
		t.Fatalf("projected accessibility = Value:%q Sel:%d..%d, want bold 0..4", node.Value, node.SelStart, node.SelEnd)
	}

	st.ed.copy(false)
	clip := tt.ClipboardData()
	plainBytes, _ := clip.Read(transfer.Text)
	mdBytes, _ := clip.Read(transfer.Markdown)
	if string(plainBytes) != "bold" || string(mdBytes) != "**bold**" {
		t.Fatalf("projected clipboard plain=%q md=%q, want bold and **bold**", string(plainBytes), string(mdBytes))
	}
}

func TestReadingColumnWideBlockAndMeasureBlockInvalidates(t *testing.T) {
	blockH := ui.NewSignal[float32](24)
	st := &State{
		Buffer:          NewBuffer("line 0\nline 1"),
		SoftWrap:        true,
		LineNumbers:     LineNumbersOff,
		NoFolding:       true,
		NoScrollbars:    true,
		NoScrollPastEnd: true,
		ReadingColumn:   ReadingColumn{Width: 160, Left: 20, Right: 20},
		Font:            Font{Size: 16},
		LineHeight:      1.5,
	}
	st.SetBlocks([]Block{{
		Line:   0,
		Above:  true,
		Height: 24,
		Width:  300,
		Content: func(e ui.Element, _ Block) {
			e.Style(style.Height(blockH))
		},
	}})

	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 400, 240)
	tt.Frame()

	if got := st.ed.textWidth(); got != 160 {
		t.Fatalf("ReadingColumn textWidth = %v, want 160", got)
	}
	placed := st.ed.placeBlocks(0, 240, nil)
	if len(placed) != 1 || placed[0].rect.W != 300 || placed[0].rect.X != -70 {
		t.Fatalf("wide block placement = %+v, want W=300 X=-70", placed)
	}

	topBefore := st.LineTop(1)
	blockH.Set(80)
	tt.Frame()
	tt.Frame()
	if topAfter := st.LineTop(1); topAfter != topBefore+(80-24) {
		t.Fatalf("line 1 top after taller block = %v, want %v", topAfter, topBefore+(80-24))
	}

	offH := ui.NewSignal[float32](24)
	offState := &State{
		Buffer:          NewBuffer("line 0\nline 1"),
		FitContent:      true,
		LineNumbers:     LineNumbersOff,
		NoFolding:       true,
		NoScrollbars:    true,
		NoScrollPastEnd: true,
		Font:            Font{Size: 16},
		LineHeight:      1.5,
	}
	offState.SetBlocks([]Block{{
		Line:   0,
		Above:  true,
		Height: 24,
		Content: func(e ui.Element, _ Block) {
			e.Style(style.Height(offH))
		},
	}})
	offTester := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Box().Style(style.Size(300, 500))
			View(offState).Style(style.Width(300))
		})
	}, 400, 240)
	offTester.Frame()
	offTopBefore := offState.LineTop(1)
	offH.Set(80)
	offTester.Frame()
	offTester.Frame()
	if got, want := offState.LineTop(1), offTopBefore+(80-24); got != want {
		t.Fatalf("offscreen line 1 top = %v, want %v", got, want)
	}
}

func TestTokenStyleFamilyAppliesToFaceStyleAndSpans(t *testing.T) {
	st := &State{
		Buffer:      NewBuffer("code"),
		LineNumbers: LineNumbersOff,
		NoFolding:   true,
		Font:        Font{Family: "Inter", Size: 14},
		Theme: &Theme{
			Background: style.Hex("#ffffff"),
			Text:       style.Hex("#000000"),
			Tokens: [tokenKinds]TokenStyle{
				TokenString: {Family: "IBM Plex Mono", Color: style.Hex("#111111")},
			},
		},
	}
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 240, 100)
	tt.Frame()

	v := &st.ed.view
	face := v.faces[TokenString]
	if face>>2 == 0 {
		t.Fatalf("TokenString face = %#x, want non-zero family slot", face)
	}
	if got := v.faceStyle(face).Family; got != "IBM Plex Mono" {
		t.Fatalf("faceStyle Family = %q, want IBM Plex Mono", got)
	}

	nextTheme := *st.Theme
	nextTheme.Tokens[TokenString].Family = "JetBrains Mono"
	v.setTheme(&nextTheme)
	if got := v.faceStyle(v.faces[TokenString]).Family; got != "JetBrains Mono" {
		t.Fatalf("updated faceStyle Family = %q, want JetBrains Mono", got)
	}
}

type wrappedTestHighlighter struct {
	Highlighter
}

func (w *wrappedTestHighlighter) Unwrap() Highlighter {
	return w.Highlighter
}

func TestMarkdownFencedUnwrapsTokenHighlighterAndContinuesEnter(t *testing.T) {
	base := LanguageNamed("Markdown")
	if base == nil || base.Tokenizer == nil {
		t.Fatal("Markdown language missing tokenizer")
	}

	for _, tc := range []struct {
		name         string
		body         string
		wantContinue bool
	}{
		{
			name:         "outside fence",
			body:         "```go\nx := 1\n```\n" + strings.Repeat("plain\n", 120) + "- item",
			wantContinue: true,
		},
		{
			name:         "inside fence",
			body:         strings.Repeat("plain\n", 120) + "```markdown\n- item",
			wantContinue: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lang := *base
			lang.Tokenizer = HighlighterFunc(func(s Snapshot, _ func()) Highlighter {
				return &wrappedTestHighlighter{Highlighter: NewTokenHighlighter(base.Tokenizer, s)}
			})
			b := NewBuffer(tc.body)
			b.SetLanguage(&lang)
			st := &State{Buffer: b, LineNumbers: LineNumbersOff, NoFolding: true}
			tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)).AutoFocus() }, 400, 240)
			for range 5 {
				tt.Frame()
			}
			if _, ok := unwrapTokenHighlighter(st.ed.highlighter()); !ok {
				t.Fatal("unwrapTokenHighlighter failed to unwrap wrappedTestHighlighter")
			}

			st.Select(len(tc.body), len(tc.body))
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			tt.Frame()

			want := tc.body + "\n"
			if tc.wantContinue {
				want = tc.body + "\n- "
			}
			if got := b.Snapshot().String(); got != want {
				t.Fatalf("Enter result suffix = %q, want %q", got[len(tc.body):], want[len(tc.body):])
			}
		})
	}
}
