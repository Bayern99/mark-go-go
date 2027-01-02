package editor

import (
	"bytes"
	"math"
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
	st.Refresh()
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
	offState.Refresh()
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

func TestBlockControlsReceiveRightClickScrollAndKeyboardActivation(t *testing.T) {
	menuOpen := ui.NewSignal(false)
	scroll := ui.NewScrollState()
	clicked := 0
	st := &State{Buffer: NewBuffer("head\nbody\n"), LineNumbers: LineNumbersOff, NoFolding: true}
	st.SetBlocks([]Block{{
		Line:        0,
		Height:      120,
		Interactive: true,
		Label:       "Interactive block",
		Content: func(e ui.Element, _ Block) {
			e.Style(style.Width(style.Fill)).Children(func() {
				btn := ui.ButtonBase().Label("Block action").Style(style.Width(100), style.Height(30)).OnClick(func() {
					clicked++
				})
				parts := ui.ContextMenuBase(btn, menuOpen)
				parts.Popup(func(panel ui.Element) {
					parts.Item().Label("Block menu item")
				})
				ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(120), style.Height(40)).TrackScroll(scroll).Children(func() {
					ui.Box().Label("Wide inner").Style(style.Width(600), style.Height(30), style.NoShrink(true))
				})
			})
		},
	}})
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 400, 300)
	tt.Frame()

	btn, ok := tt.Find("Block action")
	if !ok {
		t.Fatal("missing Block action button")
	}
	tt.RightClickAt(ui.Point{X: btn.X + btn.W/2, Y: btn.Y + btn.H/2})
	tt.Frame()
	if !menuOpen.Peek() {
		t.Fatal("right-clicking control inside editor.Block did not open its context menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	inner, ok := tt.Find("Wide inner")
	if !ok {
		t.Fatal("missing Wide inner scroll content")
	}
	tt.Scroll(ui.Point{X: inner.X + 20, Y: inner.Y + 10}, 150, 0)
	tt.Frame()
	if scroll.X() <= 0 {
		t.Fatalf("horizontal wheel over block ScrollView did not scroll: x=%v maxX=%v", scroll.X(), scroll.MaxX())
	}

	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("Block action") {
		t.Fatal("Shift+Tab did not focus Block action")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if clicked != 2 {
		t.Fatalf("Space/Enter on focused block button activated %d times, want 2", clicked)
	}
}

func TestFitContentRelayoutsHeightWhenWidthNarrows(t *testing.T) {
	width := ui.NewSignal[float32](320)
	st := &State{
		Buffer:      NewBuffer(strings.Repeat("word ", 24)),
		SoftWrap:    true,
		FitContent:  true,
		LineNumbers: LineNumbersOff,
		NoFolding:   true,
	}
	var view ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Size(style.Fill, style.Fill)).Children(func() {
			view = View(st).Style(style.Width(width.Get))
		})
	}, 400, 400)
	tt.Frame()
	wideH := view.Bounds().H
	width.Set(120)
	tt.Frame()
	tt.Frame()
	narrowH := view.Bounds().H
	if narrowH <= wideH {
		t.Fatalf("FitContent editor height did not grow after narrowing: wide=%v narrow=%v", wideH, narrowH)
	}
}

func TestSameLineEditPreservesLineStylesAndReMeasuresOnlyEditedWrap(t *testing.T) {
	var b strings.Builder
	b.WriteString("plain line zero\n")
	for i := 1; i <= 40; i++ {
		b.WriteString("styled heading line\n")
	}
	buf := NewBuffer(b.String())
	st := &State{
		Buffer:      buf,
		SoftWrap:    true,
		LineNumbers: LineNumbersOff,
		NoFolding:   true,
	}
	styles := make([]LineStyle, 0, 40)
	for i := 1; i <= 40; i++ {
		styles = append(styles, LineStyle{Line: i, Font: Font{Size: 24}, LineHeight: 1.4})
	}
	st.SetLineStyles(styles)

	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 220, 400)
	tt.Frame()

	v := &st.ed.view
	v.refreshLineHeights()
	if v.stylesDirty {
		t.Fatal("stylesDirty remained true after refreshLineHeights")
	}
	genBefore := v.styleGen
	line1TopBefore := st.LineTop(1)

	buf.Edit(Edit{Start: 5, End: 5, Text: " extra"})
	tt.Frame()
	if v.styleGen != genBefore {
		t.Fatalf("same-line edit rebuilt styled line heights: styleGen %d -> %d", genBefore, v.styleGen)
	}
	if got := st.LineTop(1); got != line1TopBefore {
		t.Fatalf("line 1 top changed on short same-line edit: got %v, want %v", got, line1TopBefore)
	}

	buf.Edit(Edit{Start: 0, End: 0, Text: strings.Repeat("wrappingword ", 12)})
	tt.Frame()
	if got := st.LineTop(1); got <= line1TopBefore {
		t.Fatalf("line 1 top did not grow after line 0 wrapped: before=%v after=%v", line1TopBefore, got)
	}

	buf.Edit(Edit{Start: 0, End: 0, Text: "new first line\n"})
	tt.Frame()
	if v.styleGen == genBefore {
		t.Fatal("newline insertion above styled lines did not refresh line style heights")
	}
	if v.lineStyle(2) == nil || v.lineStyle(2).Font.Size != 24 {
		t.Fatalf("styled line did not shift to line 2 after newline insert: %+v", v.lineStyle(2))
	}
}

func TestDetachClearsElementsForRemount(t *testing.T) {
	st := &State{
		Buffer:      NewBuffer("hello\n"),
		LineNumbers: LineNumbersOff,
		NoFolding:   true,
	}
	mounts := 0
	st.SetBlocks([]Block{{
		Line:   0,
		Above:  true,
		Height: 24,
		Content: func(e ui.Element, _ Block) {
			mounts++
			e.Children(func() { ui.Text("Remounted block") })
		},
	}})

	show := ui.NewSignal(true)
	first := ui.NewTester(func() {
		ui.Show(show.Get, func() { View(st).Style(style.Size(style.Fill, style.Fill)) })
	}, 240, 120)
	first.Frame()
	if mounts != 1 {
		t.Fatalf("initial mount count = %d, want 1", mounts)
	}
	show.Set(false)
	first.Frame()

	second := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 240, 120)
	second.Frame()
	if mounts != 2 || !second.HasText("Remounted block") {
		t.Fatalf("remounted block count=%d visible=%v, want 2 and true", mounts, second.HasText("Remounted block"))
	}
}

func TestReadOnlyStateQueriesDoNotRelayoutOrRequestFrames(t *testing.T) {
	st := &State{
		Buffer:      NewBuffer("# Title\n\nBody text\n"),
		LineNumbers: LineNumbersOff,
		NoFolding:   true,
	}
	st.PaintContentBackground = func(_ *ui.Painter, _ ui.Rect, _ float64) {
		st.LineTop(1)
		st.Rect(2)
		st.Version()
	}
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 320, 200)
	for range 4 {
		tt.Frame()
	}
	if tt.FrameRequested() {
		t.Fatal("PaintContentBackground reading LineTop/Rect/Version kept FrameRequested true")
	}

	queries := []func(){
		func() { st.LineTop(1) },
		func() { st.Rect(2) },
		func() { st.Version() },
		func() { st.OffsetAt(ui.Point{X: 20, Y: 10}) },
		func() { st.FindMatches() },
		func() { st.Blocks() },
		func() { st.LineStyles() },
		func() { st.Selections() },
		func() { st.Selection() },
		func() { st.CursorPos() },
		func() { st.SelectedText() },
	}
	for i, q := range queries {
		q()
		if tt.FrameRequested() {
			t.Fatalf("read-only query %d requested a frame on an idle mounted editor", i)
		}
	}

	st.Refresh()
	if !tt.FrameRequested() {
		t.Fatal("Refresh() did not request layout on a mounted editor")
	}
	for range 3 {
		tt.Frame()
	}
	if tt.FrameRequested() {
		t.Fatal("editor did not settle after Refresh()")
	}
}

func TestExternalBufferEditAfterReadOnlyQueryNotifiesAndRepaints(t *testing.T) {
	queries := []struct {
		name string
		run  func(*State)
	}{
		{"LineTop", func(st *State) { st.LineTop(1) }},
		{"Rect", func(st *State) { st.Rect(2) }},
		{"Version", func(st *State) { st.Version() }},
		{"OffsetAt", func(st *State) { st.OffsetAt(ui.Point{X: 20, Y: 10}) }},
		{"FindMatches", func(st *State) { st.FindMatches() }},
		{"Blocks", func(st *State) { st.Blocks() }},
		{"LineStyles", func(st *State) { st.LineStyles() }},
		{"Selections", func(st *State) { st.Selections() }},
		{"Selection", func(st *State) { st.Selection() }},
		{"CursorPos", func(st *State) { st.CursorPos() }},
		{"SelectedText", func(st *State) { st.SelectedText() }},
	}
	for _, q := range queries {
		t.Run(q.name, func(t *testing.T) {
			st := &State{
				Buffer:      NewBuffer("# Title\n\nBody text\n"),
				LineNumbers: LineNumbersOff,
				NoFolding:   true,
			}
			var watched []uint64
			tt := ui.NewTester(func() {
				ui.Watch(func() uint64 { return st.Version() }, func(v, _ uint64) {
					watched = append(watched, v)
				})
				View(st).Style(style.Size(style.Fill, style.Fill))
			}, 320, 200)
			for range 4 {
				tt.Frame()
			}
			before := tt.Image()
			watchCount := len(watched)
			st.Buffer.Edit(Edit{Start: 9, End: 18, Text: "Completely replaced text\nwith another line\n"})
			q.run(st)
			for range 3 {
				tt.Frame()
			}
			if len(watched) == watchCount {
				t.Fatalf("Version watch did not run after external edit and %s", q.name)
			}
			if got := watched[len(watched)-1]; got != st.Buffer.Version() {
				t.Fatalf("Version watch saw %d, want buffer version %d", got, st.Buffer.Version())
			}
			if bytes.Equal(before.Pix, tt.Image().Pix) {
				t.Fatalf("pixels did not repaint after external edit and %s", q.name)
			}
		})
	}
}

func TestExternalEditsBeforeFrame(t *testing.T) {
	st := &State{Buffer: NewBuffer("abc")}
	var heads []int
	tt := ui.NewTester(func() {
		ui.Watch(st.Cursor, func(v, _ int) { heads = append(heads, v) })
		View(st).Style(style.Size(style.Fill, style.Fill))
	}, 320, 200)
	tt.Frame()
	st.Select(3, 3)
	tt.Frame()
	heads = nil
	st.Buffer.Edit(Edit{Text: "x"})
	var firstUpdate uint64
	st.ed.c.Post(func() { firstUpdate = st.ed.updatedVersion })
	st.Buffer.Edit(Edit{Text: "y"})
	tt.Frame()
	if firstUpdate != st.Buffer.Version() {
		t.Fatalf("first update recorded version %d, want %d", firstUpdate, st.Buffer.Version())
	}
	if st.ed.updatedVersion != st.Buffer.Version() || len(heads) != 1 || heads[0] != 5 {
		t.Fatalf("updated version %d, buffer %d, cursor notifications %v", st.ed.updatedVersion, st.Buffer.Version(), heads)
	}
}

func TestExternalEditAfterBufferSwapAtSameVersion(t *testing.T) {
	st := &State{Buffer: NewBuffer("abc")}
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 320, 200)
	tt.Frame()
	st.Buffer.Edit(Edit{Text: "x"})
	tt.Frame()
	before := tt.Image()
	st.Buffer = NewBuffer("abc")
	st.Version()
	st.Buffer.Edit(Edit{Text: "a different line"})
	if st.ed.updatedVersion != st.Buffer.Version() {
		t.Fatal("expected equal versions across buffers")
	}
	tt.Frame()
	if st.ed.updatedBuf != st.Buffer || bytes.Equal(before.Pix, tt.Image().Pix) {
		t.Fatal("replacement buffer edit did not repaint")
	}
}

func newReadingGapTestEditor(t *testing.T, text string, blocks []Block) (*State, *ui.Tester) {
	t.Helper()
	buf := NewBuffer(text)
	st := &State{
		Buffer:          buf,
		SoftWrap:        true,
		LineNumbers:     LineNumbersOff,
		NoFolding:       true,
		NoScrollbars:    true,
		NoScrollPastEnd: true,
		ReadingColumn:   ReadingColumn{Width: 220, Left: 24, Right: 24},
		Font:            Font{Size: 16},
		LineHeight:      1.5,
		Projection: &TextProjection{
			Text:         func(a, z int) string { return buf.String()[a:z] },
			SourceOffset: func(n int) int { return n },
			Markdown:     func(a, z int) string { return buf.String()[a:z] },
		},
	}
	st.SetBlocks(blocks)
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 480, 400)
	tt.Frame()
	return st, tt
}

func TestReadingDragAcrossAboveBelowAndBlankLines(t *testing.T) {
	const text = "Alpha paragraph\n\nBeta heading\n\nGamma end\n"
	blocks := []Block{
		{Line: 0, Above: true, Height: 30, Content: func(e ui.Element, _ Block) { e.Style(style.Height(30)) }},
		{Line: 0, Above: false, Height: 20, Content: func(e ui.Element, _ Block) { e.Style(style.Height(20)) }},
		{Line: 2, Above: true, Height: 45, Content: func(e ui.Element, _ Block) { e.Style(style.Height(45)) }},
		{Line: 2, Above: false, Height: 18, Content: func(e ui.Element, _ Block) { e.Style(style.Height(18)) }},
		{Line: 4, Above: true, Height: 32, Content: func(e ui.Element, _ Block) { e.Style(style.Height(32)) }},
	}
	st, _ := newReadingGapTestEditor(t, text, blocks)
	ed := &st.ed
	tb := &ed.view.text
	g0 := ed.view.heights.geometry(0)
	g1 := ed.view.heights.geometry(1)
	g2 := ed.view.heights.geometry(2)
	g3 := ed.view.heights.geometry(3)
	g4 := ed.view.heights.geometry(4)
	prevEnd0 := tb.LineEnd(0)
	nextStart2 := tb.LineStart(2)
	nextStart4 := tb.LineStart(4)
	x := float32(12)

	for _, y := range []float64{g1.rows + 1, (g1.rows + g1.below) / 2, g1.below - 1, (g2.top + g2.rows) / 2, g2.rows - 2, g2.below + 4} {
		got := ed.dragOffsetAt(x, y, prevEnd0)
		if got != prevEnd0 && got != tb.LineEnd(2) {
			t.Fatalf("downward drag at y=%v in gap: got %d, want clamped paragraph end (%d or %d)", y, got, prevEnd0, tb.LineEnd(2))
		}
	}
	if got := ed.dragOffsetAt(x, (g1.rows+g1.below)/2, prevEnd0); got != prevEnd0 {
		t.Fatalf("downward drag on blank separator line got %d, want prevEnd %d", got, prevEnd0)
	}
	if got := ed.dragOffsetAt(x, g2.rows+1, prevEnd0); got < nextStart2 || got > tb.LineEnd(2) {
		t.Fatalf("downward drag touching first row of B got %d, want offset in line 2 [%d,%d]", got, nextStart2, tb.LineEnd(2))
	}

	anchorInGamma := nextStart4 + 3
	if got := ed.dragOffsetAt(x, g3.rows+2, anchorInGamma); got != nextStart4 {
		t.Fatalf("upward drag on blank line 3 got %d, want nextStart %d", got, nextStart4)
	}
	if got := ed.dragOffsetAt(x, g2.below+8, anchorInGamma); got != nextStart4 {
		t.Fatalf("upward drag below B got %d, want nextStart %d", got, nextStart4)
	}
	if got := ed.dragOffsetAt(x, g2.rows+2, anchorInGamma); got < nextStart2 || got > tb.LineEnd(2) {
		t.Fatalf("upward drag touching B's rows got %d, want offset in line 2", got)
	}
	if got := ed.dragOffsetAt(x, g0.top+5, nextStart2); got != tb.LineStart(0) {
		t.Fatalf("drag above first content line got %d, want %d", got, tb.LineStart(0))
	}
	if got := ed.dragOffsetAt(x, g4.bottom+20, nextStart4+2); got != tb.LineEnd(4) {
		t.Fatalf("drag below last content line got %d, want %d", got, tb.LineEnd(4))
	}

	emptyStart := tb.LineStart(1)
	if got := ed.offsetAt(x, (g1.rows+g1.below)/2); got != emptyStart {
		t.Fatalf("direct offsetAt on blank line = %d, want l.start %d", got, emptyStart)
	}
	ed.scrollY = 0
	evX, evY := x+ed.textX, float32((g1.rows+g1.below)/2)
	if !ed.pointerDown(InputEvent{Button: 0, Clicks: 1, X: evX, Y: evY}) {
		t.Fatal("pointerDown on blank line not handled")
	}
	if p := ed.primary(); p.anchor != emptyStart || p.head != emptyStart {
		t.Fatalf("direct click on blank line selection = %+v, want caret at l.start %d", p, emptyStart)
	}
	ed.gesture.active = false

	if got := ed.offsetAt(x, g2.top+3); got != prevEnd0 {
		t.Fatalf("direct click near top of Above margin = %d, want prevEnd %d", got, prevEnd0)
	}
	if got := ed.offsetAt(x, g2.rows-3); got != nextStart2 {
		t.Fatalf("direct click near bottom of Above margin = %d, want nextStart %d", got, nextStart2)
	}
}

func TestReadingSelectionOmitsEmptySeparatorPill(t *testing.T) {
	const text = "Alpha paragraph\n\nBeta paragraph\n"
	st, _ := newReadingGapTestEditor(t, text, nil)
	ed := &st.ed
	tb := &ed.view.text
	blankLine := 1
	lBlank := ed.view.line(blankLine)
	s := ed.newSel(tb.LineStart(0)+2, tb.LineStart(2)+3)
	rects := ed.selectionRects(lBlank, 0, s, nil)
	if len(rects) != 0 {
		t.Fatalf("reading mode blank separator selectionRects = %+v, want none", rects)
	}
	nonBlank := ed.view.line(0)
	if r := ed.selectionRects(nonBlank, 0, s, nil); len(r) == 0 {
		t.Fatal("non-blank first line lost its selection rects")
	}

	st.Projection = nil
	st.ReadingColumn = ReadingColumn{}
	st.Refresh()
	ed.layout(480, 400, 1)
	lBlank = ed.view.line(blankLine)
	if r := ed.selectionRects(lBlank, 0, s, nil); len(r) != 1 {
		t.Fatalf("non-reading blank separator selectionRects = %+v, want newline tick", r)
	}
}

func TestStandInSelectionWidthAndLastLineLookup(t *testing.T) {
	const text = "header\nrow one\nrow two\n"
	first := len("header\n")
	end := len("header\nrow one\nrow two\n")
	repl := Replacement{Start: first, End: end}
	st := &State{
		Buffer:        NewBuffer(text),
		SoftWrap:      true,
		LineNumbers:   LineNumbersOff,
		NoFolding:     true,
		NoScrollbars:  true,
		ReadingColumn: ReadingColumn{Width: 160, Left: 20, Right: 20},
		Font:          Font{Size: 16},
	}
	st.SetReplacements([]Replacement{repl})
	st.SetBlocks([]Block{
		{Line: 1, Height: 80, Width: 300, Content: func(e ui.Element, _ Block) { e.Style(style.Size(300, 80)) }},
	})
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 480, 400)
	tt.Frame()
	ed := &st.ed
	r, ok := ed.standIn(1)
	if !ok {
		t.Fatal("expected stand-in on line 1")
	}
	placed := ed.placeBlocks(0, 400, nil)
	if len(placed) != 1 {
		t.Fatalf("placed blocks = %+v, want 1", placed)
	}
	selX, selW := ed.standInSelectionXW(r)
	if wantX := ed.textX + placed[0].rect.X; selX != wantX || selW != placed[0].rect.W {
		t.Fatalf("wide stand-in selection span = (%v, %v), want placed block (%v, %v)", selX, selW, wantX, placed[0].rect.W)
	}

	st.SetBlocks([]Block{
		{Line: 1, Height: 80, Content: func(e ui.Element, _ Block) { e.Style(style.Size(160, 80)) }},
	})
	tt.Frame()
	selX, selW = ed.standInSelectionXW(r)
	if selX != ed.textX || selW != ed.textWidth() {
		t.Fatalf("narrow stand-in selection span = (%v, %v), want (%v, %v)", selX, selW, ed.textX, ed.textWidth())
	}
	if selW >= 480-10 {
		t.Fatalf("stand-in selection width %v spans full viewport", selW)
	}

	h := heights{lh: 20}
	h.setLines(4)
	h.setHidden([]lineSpan{{from: 3, to: 3}})
	h.setBlocks([]block{{line: 3, height: 80, kind: blockApp, sticky: true}})
	if got := h.lineAt(h.top(3) + 40); got != 3 {
		t.Fatalf("lineAt inside last-line stand-in block = %d, want 3", got)
	}
	if got := h.lineAt(h.top(3) + 200); got == 3 {
		t.Fatalf("lineAt below last-line stand-in block = %d, want preceding line", got)
	}
}

func TestSelectSilentUpdatesSelectionWithoutRevealOrScroll(t *testing.T) {
	lines := make([]byte, 0, 4096)
	for i := 0; i < 120; i++ {
		lines = append(lines, "line of text\n"...)
	}
	st := &State{
		Buffer:          NewBuffer(string(lines)),
		SoftWrap:        true,
		LineNumbers:     LineNumbersOff,
		NoFolding:       true,
		NoScrollPastEnd: false,
		Font:            Font{Size: 16},
		LineHeight:      1.5,
	}
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 400, 200)
	tt.Frame()
	st.SetScrollY(600)
	tt.Frame()
	beforeY := st.ScrollY()
	st.ed.reveal = revealNone
	st.SelectSilent(5, st.Buffer.Len()-3)
	if got := st.Selection(); got.Anchor != 5 || got.Head != st.Buffer.Len()-3 {
		t.Fatalf("SelectSilent selection = %+v", got)
	}
	if st.ed.reveal != revealNone {
		t.Fatalf("SelectSilent set reveal = %v, want revealNone", st.ed.reveal)
	}
	tt.Frame()
	if afterY := st.ScrollY(); afterY != beforeY {
		t.Fatalf("SelectSilent scrolled from %v to %v", beforeY, afterY)
	}
	st.Select(5, st.Buffer.Len()-3)
	if st.ed.reveal != revealFit {
		t.Fatalf("Select should set revealFit, got %v", st.ed.reveal)
	}
}

func TestReadingWidthAndFitWidthLocalPatch(t *testing.T) {
	st := &State{
		Buffer:          NewBuffer("line 0\nline 1"),
		SoftWrap:        true,
		LineNumbers:     LineNumbersOff,
		NoFolding:       true,
		NoScrollbars:    true,
		NoScrollPastEnd: true,
		ReadingColumn:   ReadingColumn{Width: 300, Left: 20, Right: 20},
		Font:            Font{Size: 16},
		LineHeight:      1.5,
	}
	if got := st.ReadingWidth(); got != 300 {
		t.Fatalf("ReadingWidth before layout = %v, want fallback 300", got)
	}
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 500, 300)
	tt.Frame()
	if got := st.ReadingWidth(); got != st.ed.textWidth() || got != 300 {
		t.Fatalf("ReadingWidth after layout = %v, textWidth = %v", got, st.ed.textWidth())
	}
	tt.Resize(250, 300)
	tt.Frame()
	if got := st.ReadingWidth(); got != st.ed.textWidth() || got >= 300 {
		t.Fatalf("ReadingWidth after resize = %v, textWidth = %v", got, st.ed.textWidth())
	}

	targetW := float32(420)
	cell := &State{
		Buffer:       NewBuffer(strings.Repeat("wrap this cell text ", 12)),
		SoftWrap:     true,
		LineNumbers:  LineNumbersOff,
		NoFolding:    true,
		NoScrollbars: true,
		FitContent:   true,
		Font:         Font{Size: 14},
		LineHeight:   1.5,
		FitWidth:     func() float32 { return targetW },
	}
	cellTt := ui.NewTester(func() { View(cell).Style(style.Width(style.Fill)) }, 420, 400)
	cellTt.Frame()
	_, wideH := cell.ed.ContentSize()
	targetW = 140
	_, narrowH := cell.ed.ContentSize()
	if narrowH <= wideH*2 {
		t.Fatalf("ContentSize with FitWidth before Place: narrow %v vs wide %v", narrowH, wideH)
	}
	cellTt.Resize(140, 400)
	cellTt.Frame()
	cellTt.Frame()
	if got := float32(cell.ed.view.heights.total()); math.Abs(float64(got-narrowH)) > 0.5 {
		t.Fatalf("placed height %v differs from ContentSize height %v after FitWidth change", got, narrowH)
	}
}
