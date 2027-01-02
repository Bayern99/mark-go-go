package nativeeditor

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func focusTestUTF16Pos(src, needle string) int {
	i := strings.Index(src, needle)
	if i < 0 {
		return -1
	}
	return utf8.RuneCountInString(src[:i])
}

func focusTestPointIn(t *testing.T, d *Document, src, needle string) ui.Point {
	t.Helper()
	pos := focusTestUTF16Pos(src, needle)
	if pos < 0 {
		t.Fatalf("needle %q missing from source", needle)
	}
	r, ok := d.RectUTF16(pos)
	if !ok {
		t.Fatalf("no rect for %q", needle)
	}
	return ui.Point{X: r.X + 2, Y: r.Y + r.H/2}
}

func focusTestRectFor(t *testing.T, d *Document, src, sub string) ui.Rect {
	t.Helper()
	pos := focusTestUTF16Pos(src, sub)
	if pos < 0 || sub == "" {
		t.Fatalf("bad sub %q", sub)
	}
	a, ok := d.RectUTF16(pos)
	if !ok {
		t.Fatalf("no start rect for %q", sub)
	}
	z, ok := d.RectUTF16(pos + utf8.RuneCountInString(sub) - 1)
	if !ok {
		t.Fatalf("no end rect for %q", sub)
	}
	x0, y0 := a.X, a.Y
	x1 := z.X + z.W
	y1 := z.Y + z.H
	if x1 < x0 {
		x1 = x0 + 2
	}
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func focusTestAvgPaperDist(img *image.RGBA, r ui.Rect, paper s.Color) float64 {
	var sum float64
	var count float64
	x0, y0 := max(0, int(math.Floor(float64(r.X)))), max(0, int(math.Floor(float64(r.Y))))
	x1, y1 := min(img.Bounds().Dx()-1, int(math.Ceil(float64(r.X+r.W)))), min(img.Bounds().Dy()-1, int(math.Ceil(float64(r.Y+r.H))))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			px := img.RGBAAt(x, y)
			dr, dg, db := float64(int(px.R)-int(paper.R)), float64(int(px.G)-int(paper.G)), float64(int(px.B)-int(paper.B))
			sum += math.Sqrt(dr*dr + dg*dg + db*db)
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / count
}

func TestFocusNormalizeModeAndReadModeContract(t *testing.T) {
	cases := map[string]Mode{
		"read": Read, "READ": Read, "markdown": Markdown, "source": Source, "SOURCE": Markdown,
		"preview": Preview, "edit": Edit, "richtext": Preview, "": Preview, "unknown": Preview,
	}
	for raw, want := range cases {
		if got := NormalizeMode(raw); got != want {
			t.Fatalf("NormalizeMode(%q) = %q, want %q", raw, got, want)
		}
	}
	if Edit != Preview || Source != Markdown {
		t.Fatal("Edit and Source aliases do not match Preview and Markdown")
	}

	src := "# Read title\n\nAlpha paragraph words to select and copy.\n\nBeta paragraph words follow here.\n\nGamma words near bottom.\n"
	d := New(src)
	tt := ui.NewTester(func() {
		d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus()
	}, 800, 600)
	tt.Frame()
	if d.Mode() != Preview || d.state.CursorShape != editor.CursorBar {
		t.Fatal("initial mode or cursor is not Preview / CursorBar")
	}
	needles := []string{"Read title", "Alpha", "select", "Beta", "Gamma"}
	before := make([]ui.Rect, len(needles))
	for i, n := range needles {
		r, ok := d.RectUTF16(focusTestUTF16Pos(src, n))
		if !ok {
			t.Fatalf("missing rect for %q", n)
		}
		before[i] = r
	}
	d.SetScrollY(12)
	tt.Frame()
	scrollBefore := d.ScrollY()

	if !d.SetMode(Mode("read")) {
		t.Fatal("SetMode(read) reported no change")
	}
	tt.Frame()
	if d.Mode() != Read || d.state.Label != "Markdown reader" {
		t.Fatalf("mode = %q label = %q", d.Mode(), d.state.Label)
	}
	if _, ok := tt.AccessNamed("Markdown reader"); !ok {
		t.Fatal("accessibility label Markdown reader missing")
	}
	if !d.state.ReadOnly || d.state.CursorShape != editor.CursorNone {
		t.Fatalf("Read state ReadOnly=%v cursor=%v, want ReadOnly and CursorNone", d.state.ReadOnly, d.state.CursorShape)
	}
	if d.ScrollY() != scrollBefore {
		t.Fatalf("ScrollY changed on Read switch: %v -> %v", scrollBefore, d.ScrollY())
	}
	for i, n := range needles {
		r, ok := d.RectUTF16(focusTestUTF16Pos(src, n))
		if !ok || math.Abs(float64(r.X-before[i].X)) > 0.01 || math.Abs(float64(r.Y-before[i].Y)) > 0.01 || math.Abs(float64(r.H-before[i].H)) > 0.01 {
			t.Fatalf("rect of %q reflowed on Read switch: %v -> %v (ok=%v)", n, before[i], r, ok)
		}
	}

	clickP := focusTestPointIn(t, d, src, "select")
	tt.ClickAt(clickP)
	tt.Frame()
	tt.Type("XYZ")
	tt.Key(0, ui.KeyBackspace)
	tt.SetClipboard("PASTED")
	tt.Command("paste")
	tt.Frame()
	if d.Source() != src {
		t.Fatalf("Read mode user typing or paste mutated source: %q", d.Source())
	}

	ap := focusTestUTF16Pos(src, "Alpha")
	rev := d.Version()
	if err := d.Apply(rev, ap, ap+5, "Alpha", "ALPHX"); err != nil {
		t.Fatalf("programmatic Apply in Read on writable doc failed: %v", err)
	}
	d.SetReadOnly(true)
	if err := d.Apply(d.Version(), ap, ap+5, "ALPHX", "Alpha"); err != ErrReadOnly {
		t.Fatalf("Apply on read-only file returned %v, want ErrReadOnly", err)
	}
	d.SetReadOnly(false)
	d.Reload(src)
	tt.Frame()

	pBegin := focusTestPointIn(t, d, src, "Alpha")
	pEnd := focusTestPointIn(t, d, src, "select")
	tt.Press(pBegin, 0)
	tt.MoveTo(pEnd)
	tt.Release(pEnd)
	tt.Command("copy")
	if got := tt.Clipboard(); !strings.Contains(src, got) || !strings.Contains(got, "Alpha") {
		t.Fatalf("drag selection copy in Read = %q", got)
	}
	if d.Source() != src {
		t.Fatal("drag selection changed Read source")
	}

	if !d.SetMode(Edit) {
		t.Fatal("SetMode(Edit) from Read reported no change")
	}
	tt.Frame()
	if d.Mode() != Preview || d.state.ReadOnly || d.state.CursorShape != editor.CursorBar {
		t.Fatalf("Edit mode state wrong: mode=%q ro=%v cursor=%v", d.Mode(), d.state.ReadOnly, d.state.CursorShape)
	}
	if _, ok := tt.AccessNamed("Markdown Preview"); !ok {
		t.Fatal("Edit mode did not restore Markdown Preview label")
	}
	tt.ClickAt(focusTestPointIn(t, d, src, "Beta"))
	tt.Type("Q")
	if d.Source() == src {
		t.Fatal("typing after returning to Edit did not change source")
	}
	if !d.SetMode(Source) || d.state.Label != "Markdown source" {
		t.Fatalf("SetMode(Source) label = %q", d.state.Label)
	}
	if d.SetMode(Markdown) {
		t.Fatal("SetMode(Markdown) while in Source should report no change")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestReadModeSuppressesBlockActionsAndTableHandles(t *testing.T) {
	src := "Plain copy text here.\n\n<div>raw html card</div>\n\n| ColA | ColB |\n| --- | --- |\n| one | two |\n"
	d := New(src)
	tt := ui.NewTester(func() {
		d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus()
	}, 900, 640)
	tt.Frame()
	if _, ok := tt.Find("Edit HTML"); !ok {
		t.Fatal("Preview should mount Edit HTML block action")
	}
	if _, ok := tt.AccessNamed("Resize table column 1"); !ok {
		t.Fatal("Preview should expose column resize handle")
	}
	if !d.SetMode(Read) {
		t.Fatal("switch to Read failed")
	}
	tt.Frame()
	if _, ok := tt.Find("Edit HTML"); ok {
		t.Fatal("Read mode still exposes Edit HTML block action")
	}
	for _, name := range []string{"Resize table column 1", "Insert table row below row 1", "Insert table column right of column 1"} {
		if _, ok := tt.Find(name); ok {
			t.Fatalf("Read mode exposes structural table control %q", name)
		}
	}
	if _, ok := tt.AccessNamed("Table row 1 column 1"); !ok {
		t.Fatal("table cell missing in Read mode")
	}
	tt.Scroll(ui.Point{X: 300, Y: 300}, 20, 0)
	tt.Frame()

	p1 := focusTestPointIn(t, d, src, "Plain copy")
	p2 := focusTestPointIn(t, d, src, "here.")
	tt.Press(p1, 0)
	tt.MoveTo(p2)
	tt.Release(p2)
	tt.Command("copy")
	if got := tt.Clipboard(); !strings.Contains(got, "Plain copy text") {
		t.Fatalf("paragraph drag copy in Read got %q", got)
	}
	uitest.NoRepeatedActions(t, tt, ui.Rect{W: 900, H: 640})
	uitest.NoRepeatedText(t, tt, ui.Rect{W: 900, H: 640})
	uitest.AssertReactiveClean(t, tt)
}

func TestFocusNormalizeAndSentenceSegmentation(t *testing.T) {
	if NormalizeFocusScope("") != FocusParagraph || NormalizeFocusScope("sentence") != FocusSentence || NormalizeFocusScope("SENTENCE") != FocusSentence || NormalizeFocusScope("other") != FocusParagraph {
		t.Fatal("NormalizeFocusScope mapping wrong")
	}
	type segCase struct {
		text  string
		wants []string
	}
	cases := []segCase{
		{"Alpha beta. Gamma delta? Third one! Last", []string{"Alpha beta.", "Gamma delta?", "Third one!", "Last"}},
		{"Pi is 3.14 exactly. Next point.", []string{"Pi is 3.14 exactly.", "Next point."}},
		{"Dr. Smith paid 3.14 and left. Bye!", []string{"Dr. Smith paid 3.14 and left.", "Bye!"}},
		{"你好。世界！这是问题？没错。", []string{"你好。", "世界！", "这是问题？", "没错。"}},
		{"她说“你好。”然后离开了。", []string{"她说“你好。”", "然后离开了。"}},
		{"「いいです。」次です", []string{"「いいです。」", "次です"}},
		{"e.g. this stays whole. Next line.", []string{"e.g. this stays whole.", "Next line."}},
		{"First hard break  \nSecond after break.", []string{"First hard break", "Second after break."}},
	}
	for _, tc := range cases {
		spans := segmentSentences(tc.text, 0)
		if len(spans) != len(tc.wants) {
			t.Fatalf("segmentSentences(%q) got %d spans %v, want %d", tc.text, len(spans), spans, len(tc.wants))
		}
		for i, w := range tc.wants {
			got := tc.text[spans[i][0]:spans[i][1]]
			if got != w {
				t.Fatalf("segmentSentences(%q)[%d] = %q, want %q", tc.text, i, got, w)
			}
		}
	}
}

func TestFocusUnitResolutionASTScopes(t *testing.T) {
	src := "# Heading one\n\nFirst paragraph text.\n\n- Item one alpha\n- Item two beta. Item two second sentence.\n\n> Quote inner paragraph text.\n\n```go\ncode block line\n```\n\n| A | B |\n|---|---|\n| 1 | 2 |\n"
	d := New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 900, 800)
	tt.Frame()

	paraAt := func(needle string) focusUnit {
		return d.focusUnitAt(strings.Index(src, needle)+2, FocusParagraph)
	}
	if u := paraAt("First paragraph"); src[u.start:u.end] != "First paragraph text." || !u.prose {
		t.Fatalf("paragraph unit = %q (%+v)", src[u.start:u.end], u)
	}
	itemU := paraAt("Item two beta")
	if itemS := src[itemU.start:itemU.end]; !strings.HasPrefix(itemS, "- Item two beta") || strings.Contains(itemS, "Item one") {
		t.Fatalf("paragraph item unit = %q, want individual second item", itemS)
	}
	quoteU := paraAt("Quote inner")
	if src[quoteU.start:quoteU.end] != "Quote inner paragraph text." {
		t.Fatalf("quote paragraph unit = %q", src[quoteU.start:quoteU.end])
	}
	for _, needle := range []string{"Heading", "code block", "| 1 | 2 |"} {
		u := paraAt(needle)
		if u.prose {
			t.Fatalf("non-prose block %q marked prose", needle)
		}
	}

	sentAt := func(needle string) focusUnit {
		return d.focusUnitAt(strings.Index(src, needle)+1, FocusSentence)
	}
	if u := sentAt("Item two second"); src[u.start:u.end] != "Item two second sentence." || !u.sentence {
		t.Fatalf("item second sentence unit = %q", src[u.start:u.end])
	}
	if u := sentAt("Item one"); src[u.start:u.end] != "Item one alpha" || !u.sentence {
		t.Fatalf("item first sentence unit = %q", src[u.start:u.end])
	}
	for _, needle := range []string{"Heading", "code block", "| 1 |"} {
		u := sentAt(needle)
		if u.sentence || u.prose {
			t.Fatalf("sentence scope on non-prose %q did not fall back to block: %+v", needle, u)
		}
	}

	d2 := New("First sentence wraps\nacross soft lines. Second part here.\n")
	d2.SetMode(Read)
	d2.SetMode(Preview)
	tt2 := ui.NewTester(func() { d2.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 900, 400)
	tt2.Frame()
	off := strings.Index(d2.Source(), "across") + 2
	u := d2.focusUnitAt(off, FocusSentence)
	if got := d2.Source()[u.start:u.end]; got != "First sentence wraps\nacross soft lines." {
		t.Fatalf("soft-wrapped sentence unit = %q", got)
	}
}

func TestFocusPriorityHysteresisPinUnpinAndSelection(t *testing.T) {
	src := "Paragraph one alpha content here.\n\nParagraph two beta content here.\n\nParagraph three gamma content here.\n\nParagraph four delta content here.\n"
	d := New(src)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 800, 700)
	tt.Frame()
	d.SetFocusMode(true)
	d.SetFocusScope(FocusParagraph)
	tt.Frame()

	p3 := focusTestPointIn(t, d, src, "three gamma")
	tt.MoveTo(p3)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	p3Start := strings.Index(src, "Paragraph three")
	if d.focus.curStart != p3Start {
		t.Fatalf("hover target start = %d, want paragraph 3 start %d", d.focus.curStart, p3Start)
	}
	scrollBefore := d.ScrollY()
	hyst := d.editorTokensPeek().FocusHysteresis
	tt.MoveTo(ui.Point{X: p3.X, Y: d.focus.unitBotC - float32(d.state.ScrollY()) + hyst - 1})
	tt.Frame()
	if d.focus.curStart != p3Start {
		t.Fatal("hover within FocusHysteresis deadband flickered away from current unit")
	}
	tt.MoveTo(ui.Point{X: p3.X, Y: d.focus.unitBotC - float32(d.state.ScrollY()) + hyst + 40})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	p4Start := strings.Index(src, "Paragraph four")
	if d.focus.curStart != p4Start {
		t.Fatalf("hover beyond deadband did not move to paragraph 4: curStart=%d want %d", d.focus.curStart, p4Start)
	}
	if d.ScrollY() != scrollBefore {
		t.Fatalf("focus hover changed ScrollY: %v -> %v", scrollBefore, d.ScrollY())
	}

	p2pt := focusTestPointIn(t, d, src, "two beta")
	tt.ClickAt(p2pt)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	p2Start := strings.Index(src, "Paragraph two")
	if !d.focus.pinned || d.focus.curStart != p2Start {
		t.Fatalf("click did not pin paragraph 2: pinned=%v curStart=%d want %d", d.focus.pinned, d.focus.curStart, p2Start)
	}
	tt.MoveTo(focusTestPointIn(t, d, src, "three gamma"))
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if d.focus.curStart != p2Start {
		t.Fatal("hover overrode pinned unit")
	}
	if d.ScrollY() != scrollBefore {
		t.Fatal("pin and hover moved ScrollY")
	}

	if d.state.Selection().Anchor != d.state.Selection().Head {
		t.Fatal("expected empty selection after click")
	}
	a := focusTestUTF16Pos(src, "Paragraph two")
	b := focusTestUTF16Pos(src, "Paragraph three") + len("Paragraph three")
	if err := d.SelectUTF16(a, b); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	ua := d.focusUnitAt(a, FocusParagraph)
	uz := d.focusUnitAt(b, FocusParagraph)
	if d.focus.curStart != ua.start || d.focus.curEnd != uz.end || !d.focus.curBand {
		t.Fatalf("selection envelope = [%d,%d], want [%d,%d] band", d.focus.curStart, d.focus.curEnd, ua.start, uz.end)
	}
	if err := d.SelectUTF16(a, a); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.focus.curStart != p2Start {
		t.Fatal("clearing selection did not return to pinned unit")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if d.focus.pinned || !d.FocusMode() {
		t.Fatalf("Escape after pin: pinned=%v focusMode=%v", d.focus.pinned, d.FocusMode())
	}
	if d.focus.curStart != p3Start {
		t.Fatalf("after unpin focus did not return to hover paragraph 3: curStart=%d want %d", d.focus.curStart, p3Start)
	}

	tt.ClickAt(focusTestPointIn(t, d, src, "Paragraph one"))
	tt.Frame()
	headBefore := d.state.Selection().Head
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if !d.focus.pinned || d.focus.pinOff != headBefore+1 {
		t.Fatalf("keyboard caret move did not update pin: pinned=%v pinOff=%d want %d", d.focus.pinned, d.focus.pinOff, headBefore+1)
	}

	d.SetFocusScope(FocusSentence)
	if d.FocusScope() != FocusSentence {
		t.Fatal("SetFocusScope did not update scope")
	}
	d.SetFocusMode(false)
	if d.state.PaintContentOverlay != nil {
		t.Fatal("disabling focus left PaintContentOverlay hook installed")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestFocusPixelsDimSurroundingsAndKeepTargetContrast(t *testing.T) {
	src := "Surrounding alpha paragraph with several words here.\n\nTarget beta paragraph one sentence. Second target sentence wraps across a soft line with extra words to keep it wide.\n\nTrailing gamma paragraph with more words at the end.\n"
	d := New(src)
	tt := ui.NewTesterWith(func() {
		d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus()
	}, 900, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	paper := tok.Colors.Paper
	d.SetFocusMode(true)
	d.SetFocusScope(FocusParagraph)
	tt.Frame()

	bandRect := func(sub string) ui.Rect { return focusTestRectFor(t, d, src, sub) }
	surroundRect := bandRect("Surrounding alpha")
	targetRect := bandRect("Target beta")
	trailRect := bandRect("Trailing gamma")

	tt.ClickAt(focusTestPointIn(t, d, src, "Target beta"))
	tt.Frame()
	if !d.focus.pinned {
		t.Fatal("click did not pin target paragraph")
	}
	img := tt.Image()
	targetDist := focusTestAvgPaperDist(img, targetRect, paper)
	surroundDist := focusTestAvgPaperDist(img, surroundRect, paper)
	trailDist := focusTestAvgPaperDist(img, trailRect, paper)
	if targetDist < 30 || surroundDist > targetDist*0.75 || trailDist > targetDist*0.75 {
		t.Fatalf("paragraph scrim contrast: target=%.1f surround=%.1f trail=%.1f (want surroundings strongly dimmed toward Paper)", targetDist, surroundDist, trailDist)
	}

	d.SetFocusScope(FocusSentence)
	tt.Frame()
	idx := strings.Index(src, "Second target")
	d.focus.pinOff = idx + 1
	d.state.Refresh()
	tt.Frame()
	s1 := focusTestRectFor(t, d, src, "Target beta")
	s2Head := focusTestRectFor(t, d, src, "Second target")
	s3 := bandRect("Trailing gamma")
	img = tt.Image()
	if d.focus.curBand {
		t.Fatal("prose sentence focus used band fallback instead of 4-rect mask")
	}
	d2 := focusTestAvgPaperDist(img, s2Head, paper)
	ds1 := focusTestAvgPaperDist(img, s1, paper)
	ds3 := focusTestAvgPaperDist(img, s3, paper)
	if d2 < 30 || ds1 > d2*0.75 || ds3 > d2*0.75 {
		t.Fatalf("sentence scrim contrast: target=%.1f s1=%.1f s3=%.1f", d2, ds1, ds3)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestFocusScrollMotionLiftAndHighContrastAlpha(t *testing.T) {
	src := strings.Repeat("A long paragraph for scrolling and focus motion lift.\n\n", 30)
	d := New(src)
	tt := ui.NewTester(func() {
		d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus()
	}, 800, 500)
	tt.Frame()
	d.SetFocusMode(true)
	tt.Frame()
	edTok := d.editorTokensPeek()
	if math.Abs(float64(d.focus.currentAlpha-edTok.FocusScrimLight)) > 0.005 {
		t.Fatalf("initial alpha = %v, want %v", d.focus.currentAlpha, edTok.FocusScrimLight)
	}
	tt.Scroll(ui.Point{X: 300, Y: 250}, 0, 60)
	tt.Advance(portrait.Motion.Morph + 40*time.Millisecond)
	if math.Abs(float64(d.focus.currentAlpha-edTok.FocusScrimScroll)) > 0.02 {
		t.Fatalf("scroll-lift alpha = %v, want %v", d.focus.currentAlpha, edTok.FocusScrimScroll)
	}
	tt.Advance(focusScrollHold)
	if math.Abs(float64(d.focus.currentAlpha-edTok.FocusScrimLight)) > 0.02 {
		t.Fatalf("alpha after scroll idle = %v, want %v", d.focus.currentAlpha, edTok.FocusScrimLight)
	}

	now := d.focusNow()
	d.focus.lastScrollAt = time.Time{}
	d.focus.alphaAniming = false
	d.advanceFocusAlpha(now, true, false, true, false, edTok)
	if math.Abs(float64(d.focus.currentAlpha-edTok.FocusScrimDark)) > 0.001 {
		t.Fatalf("dark alpha = %v, want %v", d.focus.currentAlpha, edTok.FocusScrimDark)
	}
	d.advanceFocusAlpha(now, true, true, true, false, edTok)
	if math.Abs(float64(d.focus.currentAlpha-0.78)) > 0.001 {
		t.Fatalf("dark high-contrast alpha = %v, want 0.78", d.focus.currentAlpha)
	}
	d.advanceFocusAlpha(now, false, true, true, false, edTok)
	if math.Abs(float64(d.focus.currentAlpha-0.74)) > 0.001 {
		t.Fatalf("light high-contrast alpha = %v, want 0.74", d.focus.currentAlpha)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestFocusSentenceFourRectMaskDimsNeighborOnSameRow(t *testing.T) {
	src := "Alpha one. Beta two stays lit.\n\nNext paragraph here.\n"
	d := New(src)
	tt := ui.NewTesterWith(func() {
		d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus()
	}, 900, 400, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	d.SetFocusMode(true)
	d.SetFocusScope(FocusSentence)
	tt.Frame()
	idx := strings.Index(src, "Beta")
	u := d.focusUnitAt(idx+1, FocusSentence)
	d.focus.pinned = true
	d.focus.pinOff = idx + 1
	d.state.Refresh()
	tt.Frame()
	if u.start != strings.Index(src, "Beta") || src[u.start:u.end] != "Beta two stays lit." {
		t.Fatalf("unexpected sentence unit %q", src[u.start:u.end])
	}
	if d.focus.curBand {
		t.Fatal("expected 4-rect cutout for mid-row sentence")
	}
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	img := tt.Image()
	alphaOneRect := focusTestRectFor(t, d, src, "Alpha one")
	betaRect := focusTestRectFor(t, d, src, "Beta two")
	nextRect := focusTestRectFor(t, d, src, "Next paragraph")
	dAlpha := focusTestAvgPaperDist(img, alphaOneRect, tok.Colors.Paper)
	dBeta := focusTestAvgPaperDist(img, betaRect, tok.Colors.Paper)
	dNext := focusTestAvgPaperDist(img, nextRect, tok.Colors.Paper)
	if dBeta < 30 || dAlpha > dBeta*0.8 || dNext > dBeta*0.8 {
		t.Fatalf("4-rect mask contrast: alpha=%.1f beta=%.1f next=%.1f", dAlpha, dBeta, dNext)
	}
}

func TestReadModeRejectsTaskAndCellEdits(t *testing.T) {
	src := "- [ ] Task one\n\n| Name | Value |\n| --- | --- |\n| alpha | 42 |\n"
	d := New(src)
	tt := ui.NewTester(func() {
		d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill))
	}, 900, 640)
	tt.Frame()
	if err := tt.Click("Task: Task one"); err != nil {
		t.Fatal(err)
	}
	if d.Source() != "- [x] Task one\n\n| Name | Value |\n| --- | --- |\n| alpha | 42 |\n" {
		t.Fatalf("Preview task click did not toggle: %q", d.Source())
	}
	d.Undo()
	tt.Frame()
	d.SetMode(Read)
	tt.Frame()
	_ = tt.Click("Task: Task one")
	tt.Frame()
	if !strings.Contains(d.Source(), "- [ ] Task one") {
		t.Fatalf("Read mode task checkbox mutated source: %q", d.Source())
	}
	if err := tt.Click("Table row 2 column 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("ZZ")
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if !strings.Contains(d.Source(), "| alpha | 42 |") {
		t.Fatalf("Read mode table cell typing mutated source: %q", d.Source())
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestFocusScrimDimsStandInBlocksAboveOverlay(t *testing.T) {
	src := "Focused paragraph stays crisp and readable.\n\n$$x^2 + y^2 = z^2$$\n"
	d := New(src)
	tt := ui.NewTesterWith(func() {
		d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus()
	}, 900, 500, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	cardNode, ok := tt.AccessNamed("math block")
	if !ok || cardNode.Bounds.W <= 0 || cardNode.Bounds.H <= 0 {
		t.Fatalf("math card node not found: %+v %v", cardNode, ok)
	}
	cardRect := cardNode.Bounds
	imgBefore := tt.Image()
	beforeDist := focusTestAvgPaperDist(imgBefore, cardRect, tok.Colors.Paper)

	d.SetFocusMode(true)
	d.SetFocusScope(FocusParagraph)
	tt.Frame()
	p := focusTestPointIn(t, d, src, "Focused paragraph")
	tt.ClickAt(p)
	tt.Frame()
	imgAfter := tt.Image()
	afterDist := focusTestAvgPaperDist(imgAfter, cardRect, tok.Colors.Paper)
	paraRect := focusTestRectFor(t, d, src, "Focused paragraph")
	paraDist := focusTestAvgPaperDist(imgAfter, paraRect, tok.Colors.Paper)
	if afterDist >= beforeDist*0.7 || paraDist < 30 {
		t.Fatalf("stand-in block was not dimmed by content overlay: before=%.1f after=%.1f focusedPara=%.1f", beforeDist, afterDist, paraDist)
	}
}

func TestFocusScrimRespectsViewportOffsetAndWrappedSentences(t *testing.T) {
	const leftRail = float32(240)
	const topBar = float32(48)
	s1 := "第一句包含完整中文句号与跨行排版内容，用于检验句子级聚光灯遮罩边界。"
	s2 := "第二句继续延伸到下一折行，包含英文单词 FocusMode 与数字 3.14 而不应在小数点处被误切分！"
	s3 := "第三句位于最后一行并检验问号边界？"
	p1 := s1 + s2 + s3
	p2 := "第二段内容应当在第一段或其中一句聚焦时被纸色蒙版明显弱化。"
	src := p1 + "\n\n" + p2 + "\n"
	d := New(src)
	d.SetMode(Read)
	d.SetFocusMode(true)
	d.SetFocusScope(FocusParagraph)
	tt := ui.NewTesterWith(func() {
		ui.Row().Style(s.Size(s.Fill, s.Fill)).Children(func() {
			ui.Box().Style(s.Width(leftRail), s.Height(s.Fill))
			ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
				ui.Box().Style(s.Height(topBar), s.Width(s.Fill))
				d.View(false).Style(s.Grow(1), s.Width(s.Fill))
			})
		})
	}, 1100, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	shiftRect := func(r ui.Rect) ui.Rect {
		return ui.Rect{X: r.X + leftRail, Y: r.Y + topBar, W: r.W, H: r.H}
	}
	rS1 := shiftRect(focusTestRectFor(t, d, src, "第一句"))
	rS2Start := shiftRect(focusTestRectFor(t, d, src, "第二句"))
	rS2Mid := shiftRect(focusTestRectFor(t, d, src, "3.14"))
	rS3 := shiftRect(focusTestRectFor(t, d, src, "第三句"))
	rP2 := shiftRect(focusTestRectFor(t, d, src, "第二段内容"))
	if rS3.Y <= rS1.Y {
		t.Fatalf("expected wrapped paragraph rows: s1=%+v s3=%+v", rS1, rS3)
	}
	if rS2Mid.Y <= rS2Start.Y {
		t.Fatalf("expected sentence 2 to wrap across rows: s2start=%+v s2mid=%+v", rS2Start, rS2Mid)
	}
	imgPara := tt.Image()
	d1 := focusTestAvgPaperDist(imgPara, rS1, tok.Colors.Paper)
	d2 := focusTestAvgPaperDist(imgPara, rS2Mid, tok.Colors.Paper)
	d3 := focusTestAvgPaperDist(imgPara, rS3, tok.Colors.Paper)
	dP2 := focusTestAvgPaperDist(imgPara, rP2, tok.Colors.Paper)
	if min(d1, min(d2, d3)) < 30 || dP2 > min(d1, min(d2, d3))*0.75 {
		t.Fatalf("offset FocusParagraph contrast mismatch: s1=%.1f s2=%.1f s3=%.1f p2=%.1f", d1, d2, d3, dP2)
	}

	d.SetFocusScope(FocusSentence)
	d.focus.pinned = true
	d.focus.pinOff = strings.Index(src, "第三句")
	d.focus.dirtyTarget = true
	d.state.Refresh()
	tt.Frame()
	tt.Frame()
	imgS3 := tt.Image()
	d1 = focusTestAvgPaperDist(imgS3, rS1, tok.Colors.Paper)
	d2 = focusTestAvgPaperDist(imgS3, rS2Mid, tok.Colors.Paper)
	d3 = focusTestAvgPaperDist(imgS3, rS3, tok.Colors.Paper)
	if d3 < 30 || d1 > d3*0.75 || d2 > d3*0.75 {
		t.Fatalf("wrapped FocusSentence 3 contrast mismatch: s1=%.1f s2=%.1f s3=%.1f (rS1=%+v rS2=%+v rS3=%+v f=%+v)", d1, d2, d3, rS1, rS2Mid, rS3, d.focus)
	}

	d.focus.pinned = true
	d.focus.pinOff = strings.Index(src, "3.14")
	d.focus.dirtyTarget = true
	d.state.Refresh()
	tt.Frame()
	tt.Frame()
	imgS2 := tt.Image()
	d1 = focusTestAvgPaperDist(imgS2, rS1, tok.Colors.Paper)
	d2a := focusTestAvgPaperDist(imgS2, rS2Start, tok.Colors.Paper)
	d2b := focusTestAvgPaperDist(imgS2, rS2Mid, tok.Colors.Paper)
	d3 = focusTestAvgPaperDist(imgS2, rS3, tok.Colors.Paper)
	if min(d2a, d2b) < 30 || d1 > min(d2a, d2b)*0.75 || d3 > min(d2a, d2b)*0.75 {
		t.Fatalf("wrapped FocusSentence 2 contrast mismatch: s1=%.1f s2start=%.1f s2mid=%.1f s3=%.1f", d1, d2a, d2b, d3)
	}
}
