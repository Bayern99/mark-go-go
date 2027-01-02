package nativeeditor

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

type FocusScope string

const (
	FocusParagraph FocusScope = "paragraph"
	FocusSentence  FocusScope = "sentence"
)

const focusScrollHold = 180 * time.Millisecond

var focusAbbreviations = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "dr": true, "prof": true,
	"sr": true, "jr": true, "st": true, "vs": true, "etc": true,
	"e.g": true, "i.e": true, "fig": true, "no": true, "vol": true, "ca": true,
}

func NormalizeFocusScope(raw string) FocusScope {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(FocusSentence):
		return FocusSentence
	default:
		return FocusParagraph
	}
}

type focusUnit struct {
	start, end int
	prose      bool
	sentence   bool
}

type focusGeom struct {
	start, end    int
	prose         bool
	sentence      bool
	band          bool
	topC, botC    float32
	leftX, rightX float32
	row1BotC      float32
	lastRowTopC   float32
}

type focusState struct {
	hasTarget       bool
	dirtyTarget     bool
	pinned          bool
	pinOff          int
	hasHover        bool
	hoverVX         float32
	hoverVY         float32
	caretPinPending bool

	curStart, curEnd int
	curProse         bool
	curSentence      bool
	curBand          bool

	unitTopC, unitBotC float32

	topC, botC            float32
	anchorTopC, anchorBot float32
	targetTopC, targetBot float32
	bandAnimAt            time.Time
	bandAnimating         bool

	leftX, rightX float32
	row1BotC      float32
	lastRowTopC   float32

	currentAlpha float32
	alphaFrom    float32
	alphaTo      float32
	alphaAnimAt  time.Time
	alphaAniming bool

	lastScrollAt time.Time
}

func (d *Document) SetFocusMode(on bool) {
	if d.focusMode == on {
		return
	}
	d.focusMode = on
	d.focus.pinned = false
	d.focus.hasTarget = false
	d.focus.dirtyTarget = false
	d.focus.caretPinPending = false
	d.focus.lastScrollAt = time.Time{}
	d.focus.currentAlpha = 0
	d.focus.alphaTo = 0
	d.updateFocusOverlay()
	d.bump()
	d.state.Refresh()
	if on {
		d.startFocusLoop()
	}
}

func (d *Document) FocusMode() bool { return d.focusMode }

func (d *Document) SetFocusScope(scope FocusScope) {
	next := NormalizeFocusScope(string(scope))
	if d.focusScope == next {
		return
	}
	d.focusScope = next
	d.focus.hasTarget = false
	d.focus.dirtyTarget = d.focusActive()
	d.bump()
	if d.focusActive() {
		d.updateFocusOverlay()
		d.state.Refresh()
		d.startFocusLoop()
	}
}

func (d *Document) FocusScope() FocusScope {
	if d.focusScope == "" {
		return FocusParagraph
	}
	return d.focusScope
}

func (d *Document) focusActive() bool {
	return d.focusMode && d.isProjectedMode() && !d.inlineOnly
}

func (d *Document) updateFocusOverlay() {
	if d.focusActive() {
		d.state.PaintContentOverlay = d.paintFocusScrim
	} else {
		d.state.PaintContentOverlay = nil
	}
}

func (d *Document) startFocusLoop() {
	if d.focusCtx != nil {
		d.ensureFrameLoop(d.focusCtx)
	}
}

func (d *Document) focusNow() time.Time {
	if d.focusCtx != nil {
		return d.focusCtx.Now()
	}
	return time.Now()
}

func (d *Document) focusMotionActive() bool {
	if !d.focusActive() {
		return false
	}
	f := &d.focus
	if !f.hasTarget || f.dirtyTarget {
		return true
	}
	now := d.focusNow()
	return f.bandAnimating || f.alphaAniming || (!f.lastScrollAt.IsZero() && now.Sub(f.lastScrollAt) < focusScrollHold+portrait.Motion.Morph)
}

func (d *Document) focusInput(ev editor.InputEvent) bool {
	if !d.focusActive() {
		return false
	}
	switch ev.Kind {
	case editor.InputPointerMove:
		d.focus.hoverVX, d.focus.hoverVY = ev.X, ev.Y
		d.focus.hasHover = true
		d.focus.dirtyTarget = true
		d.state.Refresh()
		d.startFocusLoop()
	case editor.InputPointerLeave:
		if d.focus.hasHover {
			d.focus.hasHover = false
			d.focus.dirtyTarget = true
			d.state.Refresh()
			d.startFocusLoop()
		}
	case editor.InputPointerDown:
		if ev.Button == 0 {
			if off, ok := d.focusOffsetAt(ui.Point{X: ev.X, Y: ev.Y}); ok {
				d.focus.pinned = true
				d.focus.pinOff = off
				d.focus.dirtyTarget = true
				d.state.Refresh()
				d.startFocusLoop()
			}
		}
	case editor.InputScroll:
		if ev.DY != 0 {
			now := ev.Time
			if now.IsZero() {
				now = d.focusNow()
			}
			d.focus.lastScrollAt = now
			d.state.Refresh()
			d.startFocusLoop()
		}
	case editor.InputKeyDown:
		if ev.Key == ui.KeyEscape {
			if d.focus.pinned {
				d.focus.pinned = false
				d.focus.dirtyTarget = true
				d.state.Refresh()
				d.startFocusLoop()
				return true
			}
			return false
		}
		switch ev.Key {
		case ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown:
			d.focus.caretPinPending = true
			d.focus.dirtyTarget = true
			d.startFocusLoop()
		}
	}
	return false
}

func (d *Document) focusOffsetAt(p ui.Point) (int, bool) {
	if off, ok := d.state.OffsetAt(p); ok {
		return off, true
	}
	vh := d.state.ViewportHeight()
	if vh <= 0 {
		return 0, false
	}
	snap := d.state.Buffer.Snapshot()
	n := snap.LineCount()
	if n == 0 {
		return 0, false
	}
	scrollY := float32(d.state.ScrollY())
	lo, hi := 0, n-1
	for lo < hi {
		m := (lo + hi + 1) / 2
		if float32(d.state.LineTop(m))-scrollY <= p.Y {
			lo = m
		} else {
			hi = m - 1
		}
	}
	startOff, endOff := snap.LineStart(lo), snap.LineEnd(lo)
	if endOff <= startOff {
		return startOff, true
	}
	lo, hi = startOff, endOff
	for lo < hi {
		mid := (lo + hi + 1) / 2
		r, ok := d.state.Rect(mid)
		if !ok {
			hi = mid - 1
			continue
		}
		if r.X <= p.X {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo, true
}

func isSentenceCloser(r rune) bool {
	switch r {
	case '”', '’', '」', '』', '）', ')', '"', '\'', '】', ']':
		return true
	}
	return false
}

func dotIsSentenceEnd(text string, i, sz int) bool {
	j := i + sz
	if j >= len(text) {
		return true
	}
	next, _ := utf8.DecodeRuneInString(text[j:])
	if unicode.IsDigit(next) {
		return false
	}
	if !unicode.IsSpace(next) && !isSentenceCloser(next) {
		return false
	}
	ws := i
	for ws > 0 {
		r, sz := utf8.DecodeLastRuneInString(text[:ws])
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '.' {
			ws -= sz
			continue
		}
		break
	}
	word := strings.ToLower(text[ws:i])
	if utf8.RuneCountInString(word) <= 1 {
		return false
	}
	return !focusAbbreviations[word]
}

func segmentSentences(text string, base int) [][2]int {
	var spans [][2]int
	n := len(text)
	segStart := 0
	flush := func(z int) {
		a := segStart
		for a < z {
			r, sz := utf8.DecodeRuneInString(text[a:z])
			if !unicode.IsSpace(r) {
				break
			}
			a += sz
		}
		for z > a {
			r, sz := utf8.DecodeLastRuneInString(text[a:z])
			if !unicode.IsSpace(r) {
				break
			}
			z -= sz
		}
		if z > a {
			spans = append(spans, [2]int{base + a, base + z})
		}
	}
	for i := 0; i < n; {
		r, sz := utf8.DecodeRuneInString(text[i:])
		if r == '\n' || r == '\r' {
			flush(i)
			i += sz
			segStart = i
			continue
		}
		isTerm := false
		switch r {
		case '。', '！', '？', '!', '?':
			isTerm = true
		case '.':
			if dotIsSentenceEnd(text, i, sz) {
				isTerm = true
			}
		}
		if !isTerm {
			i += sz
			continue
		}
		j := i + sz
		for j < n {
			r2, sz2 := utf8.DecodeRuneInString(text[j:])
			switch r2 {
			case '.', '!', '?', '。', '！', '？':
				j += sz2
				continue
			}
			if isSentenceCloser(r2) {
				j += sz2
				continue
			}
			break
		}
		flush(j)
		i = j
		segStart = i
	}
	flush(n)
	return spans
}

func sentenceUnitFor(spans [][2]int, off int, fallback focusUnit) focusUnit {
	if len(spans) == 0 {
		return fallback
	}
	best := spans[0]
	bestDist := -1
	for _, s := range spans {
		if off >= s[0] && off < s[1] {
			return focusUnit{start: s[0], end: s[1], prose: true, sentence: true}
		}
		dist := 0
		if off < s[0] {
			dist = s[0] - off
		} else if off > s[1] {
			dist = off - s[1]
		}
		if bestDist < 0 || dist < bestDist {
			bestDist, best = dist, s
		}
	}
	return focusUnit{start: best[0], end: best[1], prose: true, sentence: true}
}

func (d *Document) proseSentenceSpans(bi int, b *parser.Block, src string) [][2]int {
	doc := d.preview.document
	var out [][2]int
	hasPara := false
	for child := range doc.Children(bi) {
		cb := doc.Block(child)
		if cb.Kind != parser.Paragraph || cb.End <= cb.Start {
			continue
		}
		hasPara = true
		out = append(out, d.paragraphSentenceSpans(child, cb, src)...)
	}
	if !hasPara {
		raw := src[b.Start:b.End]
		buf := []byte(raw)
		for _, in := range doc.Inlines(bi) {
			if in.Kind != parser.SoftBreak {
				continue
			}
			for k := max(in.Start, b.Start); k < min(in.End, b.End); k++ {
				buf[k-b.Start] = ' '
			}
		}
		return segmentSentences(string(buf), b.Start)
	}
	return out
}

func (d *Document) paragraphSentenceSpans(bi int, b *parser.Block, src string) [][2]int {
	buf := []byte(src[b.Start:b.End])
	for _, in := range d.preview.document.Inlines(bi) {
		if in.Kind != parser.SoftBreak {
			continue
		}
		for k := max(in.Start, b.Start); k < min(in.End, b.End); k++ {
			buf[k-b.Start] = ' '
		}
	}
	return segmentSentences(string(buf), b.Start)
}

func (d *Document) focusUnitAt(off int, scope FocusScope) focusUnit {
	d.refreshProjection()
	d.preview.ensureDocument()
	doc := d.preview.document
	if doc == nil || doc.Len() == 0 {
		return focusUnit{start: off, end: max(off, off+1)}
	}
	snap := d.state.Buffer.Snapshot()
	maxOff := snap.Len()
	off = max(0, min(off, maxOff))
	u, ok := d.findFocusUnit(0, off, scope, srcString(snap))
	if !ok {
		return focusUnit{start: off, end: off, prose: false}
	}
	return u
}

func srcString(snap editor.Snapshot) string { return snap.String() }

func childContains(b *parser.Block, off int) bool {
	return off >= b.Start && off < b.End
}

func (d *Document) findFocusUnit(parent, off int, scope FocusScope, src string) (focusUnit, bool) {
	doc := d.preview.document
	var bestIdx = -1
	var bestDist = -1
	children := 0
	for j := range doc.Children(parent) {
		children++
		b := doc.Block(j)
		if childContains(b, off) {
			bestIdx = j
			break
		}
	}
	if bestIdx < 0 {
		if children == 0 {
			return focusUnit{}, false
		}
		for j := range doc.Children(parent) {
			b := doc.Block(j)
			dist := 0
			if off < b.Start {
				dist = b.Start - off
			} else if off > b.End {
				dist = off - b.End
			}
			if bestDist < 0 || dist < bestDist {
				bestDist, bestIdx = dist, j
			}
		}
	}
	b := doc.Block(bestIdx)
	whole := func() focusUnit { return focusUnit{start: b.Start, end: b.End, prose: false} }
	switch b.Kind {
	case parser.List:
		for item := range doc.Children(bestIdx) {
			ib := doc.Block(item)
			if ib.Kind == parser.Item && off >= ib.Start && off <= ib.End {
				return d.itemFocusUnit(item, off, scope, src), true
			}
		}
		for item := range doc.Children(bestIdx) {
			ib := doc.Block(item)
			if ib.Kind == parser.Item {
				return d.itemFocusUnit(item, off, scope, src), true
			}
		}
		return whole(), true
	case parser.Item:
		return d.itemFocusUnit(bestIdx, off, scope, src), true
	case parser.Quote:
		if b.Alert != parser.NoAlert {
			return whole(), true
		}
		if u, ok := d.findFocusUnit(bestIdx, off, scope, src); ok {
			return u, true
		}
		return whole(), true
	case parser.Paragraph:
		u := focusUnit{start: b.Start, end: b.End, prose: true}
		if scope == FocusSentence {
			return sentenceUnitFor(d.paragraphSentenceSpans(bestIdx, b, src), off, u), true
		}
		return u, true
	case parser.Heading, parser.CodeBlock, parser.Table, parser.ThematicBreak, parser.HTMLBlock, parser.MathBlock, parser.FootnoteDefinition, parser.Frontmatter:
		return whole(), true
	default:
		if u, ok := d.findFocusUnit(bestIdx, off, scope, src); ok {
			return u, true
		}
		return whole(), true
	}
}

func (d *Document) itemFocusUnit(bi int, off int, scope FocusScope, src string) focusUnit {
	b := d.preview.document.Block(bi)
	if scope == FocusSentence {
		fallback := focusUnit{start: b.Start, end: b.End, prose: true}
		return sentenceUnitFor(d.proseSentenceSpans(bi, b, src), off, fallback)
	}
	for child := range d.preview.document.Children(bi) {
		cb := d.preview.document.Block(child)
		if cb.Kind == parser.List {
			for item := range d.preview.document.Children(child) {
				ib := d.preview.document.Block(item)
				if ib.Kind == parser.Item && off >= ib.Start && off <= ib.End {
					return d.itemFocusUnit(item, off, scope, src)
				}
			}
		}
	}
	return focusUnit{start: b.Start, end: b.End, prose: true}
}

func (d *Document) bandGeomFor(start, end int, padY float32) (float32, float32, bool) {
	snap := d.state.Buffer.Snapshot()
	n := snap.Len()
	if n == 0 {
		return 0, 0, false
	}
	start = max(0, min(start, n))
	end = max(start, min(end, n))
	scrollY := float32(d.state.ScrollY())
	firstLine := snap.LineOf(start)
	r1, ok := d.state.Rect(snap.LineStart(firstLine))
	if !ok {
		r1, ok = d.state.Rect(start)
	}
	if !ok {
		return 0, 0, false
	}
	topC := r1.Y + scrollY - padY
	probeEnd := start
	if end > start {
		probeEnd = end - 1
	}
	lastLine := snap.LineOf(min(probeEnd, max(0, n-1)))
	botC := float32(d.state.LineTop(lastLine+1)) + padY
	if r2, ok2 := d.state.Rect(min(probeEnd, n)); ok2 {
		botC = r2.Y + r2.H + scrollY + padY
	}
	if botC < topC {
		botC = topC
	}
	return topC, botC, true
}

func (d *Document) focusGeomFor(u focusUnit, forceBand bool, edTok portrait.EditorTokens) (focusGeom, bool) {
	g := focusGeom{
		start: u.start, end: u.end, prose: u.prose, sentence: u.sentence, band: true,
	}
	topC, botC, ok := d.bandGeomFor(u.start, u.end, edTok.FocusPadY)
	if !ok {
		return g, false
	}
	g.topC, g.botC = topC, botC
	if u.sentence && u.prose && !forceBand {
		scrollY := float32(d.state.ScrollY())
		rS, okS := d.state.Rect(u.start)
		rLast, okL := d.state.Rect(max(u.start, u.end-1))
		if okS && okL {
			g.topC = rS.Y + scrollY - edTok.FocusPadY
			g.botC = rLast.Y + rLast.H + scrollY + edTok.FocusPadY
			endX := rLast.X + rLast.W
			if rAfter, okA := d.state.Rect(u.end); okA && rAfter.Y == rLast.Y {
				endX = rAfter.X
			}
			g.leftX = max(0, rS.X-2)
			g.rightX = endX + 2
			if rLast.Y <= rS.Y+0.5 {
				g.row1BotC = g.botC
				g.lastRowTopC = g.topC
			} else {
				g.row1BotC = rS.Y + rS.H + scrollY
				g.lastRowTopC = rLast.Y + scrollY
			}
			g.band = false
		}
	}
	return g, true
}

func (d *Document) resolveFocusGeom(edTok portrait.EditorTokens) (focusGeom, bool) {
	f := &d.focus
	if f.caretPinPending {
		f.caretPinPending = false
		sel := d.state.Selection()
		if sel.Anchor == sel.Head {
			f.pinned = true
			f.pinOff = sel.Head
		}
	}
	sel := d.state.Selection()
	if sel.Anchor != sel.Head {
		ua := d.focusUnitAt(sel.Start(), d.focusScope)
		uz := d.focusUnitAt(sel.End(), d.focusScope)
		a := min(ua.start, uz.start)
		z := max(ua.end, uz.end)
		if z <= a {
			z = a + 1
		}
		topC, botC, ok := d.bandGeomFor(a, z, edTok.FocusPadY)
		return focusGeom{start: a, end: z, band: true, topC: topC, botC: botC}, ok
	}
	if f.pinned {
		u := d.focusUnitAt(f.pinOff, d.focusScope)
		if g, ok := d.focusGeomFor(u, false, edTok); ok {
			return g, true
		}
	}
	if f.hasHover {
		scrollY := float32(d.state.ScrollY())
		hoverContentY := f.hoverVY + scrollY
		hyst := edTok.FocusHysteresis
		if f.hasTarget && hoverContentY >= f.unitTopC-hyst && hoverContentY <= f.unitBotC+hyst {
			u := focusUnit{start: f.curStart, end: f.curEnd, prose: f.curProse, sentence: f.curSentence}
			if g, ok := d.focusGeomFor(u, f.curBand, edTok); ok {
				return g, true
			}
		}
		if off, ok := d.focusOffsetAt(ui.Point{X: f.hoverVX, Y: f.hoverVY}); ok {
			u := d.focusUnitAt(off, d.focusScope)
			if g, ok := d.focusGeomFor(u, false, edTok); ok {
				return g, true
			}
		}
	}
	u := d.focusUnitAt(d.state.Cursor(), d.focusScope)
	return d.focusGeomFor(u, false, edTok)
}

func easeFocusT(now, at time.Time, d time.Duration) float32 {
	if now.Sub(at) >= d {
		return 1
	}
	el := now.Sub(at)
	if el <= 0 {
		return 0
	}
	t := float32(el) / float32(d)
	return t * t * (3 - 2*t)
}

func (f *focusState) evalBand(now time.Time, dur time.Duration) (float32, float32) {
	if !f.bandAnimating {
		return f.targetTopC, f.targetBot
	}
	t := easeFocusT(now, f.bandAnimAt, dur)
	top := f.anchorTopC + (f.targetTopC-f.anchorTopC)*t
	bot := f.anchorBot + (f.targetBot-f.anchorBot)*t
	return top, bot
}

func (f *focusState) evalAlpha(now time.Time, dur time.Duration) float32 {
	if !f.alphaAniming {
		return f.alphaTo
	}
	t := easeFocusT(now, f.alphaAnimAt, dur)
	return f.alphaFrom + (f.alphaTo-f.alphaFrom)*t
}

func (d *Document) advanceFocusAlpha(now time.Time, dark, highContrast, reduceMotion bool, initial bool, edTok portrait.EditorTokens) {
	f := &d.focus
	morph := portrait.Motion.Morph
	restAlpha := edTok.FocusScrimLight
	if dark {
		restAlpha = edTok.FocusScrimDark
	}
	if highContrast {
		restAlpha = min(0.82, restAlpha+0.10)
	}
	targetAlpha := restAlpha
	if !f.lastScrollAt.IsZero() && now.Sub(f.lastScrollAt) < focusScrollHold {
		targetAlpha = edTok.FocusScrimScroll
	}
	if reduceMotion || initial {
		f.currentAlpha, f.alphaFrom, f.alphaTo = targetAlpha, targetAlpha, targetAlpha
		f.alphaAniming = false
		return
	}
	if targetAlpha != f.alphaTo {
		f.alphaFrom = f.evalAlpha(now, morph)
		f.alphaTo = targetAlpha
		f.alphaAnimAt = now
		f.alphaAniming = f.alphaFrom != f.alphaTo
	}
	f.currentAlpha = f.evalAlpha(now, morph)
	if f.alphaAniming && now.Sub(f.alphaAnimAt) >= morph {
		f.currentAlpha, f.alphaAniming = f.alphaTo, false
	}
}

func (d *Document) advanceFocusState(now time.Time, dark, highContrast, reduceMotion bool, g focusGeom, hasGeom bool, edTok portrait.EditorTokens) {
	f := &d.focus
	morph := portrait.Motion.Morph
	d.advanceFocusAlpha(now, dark, highContrast, reduceMotion, !f.hasTarget, edTok)
	f.dirtyTarget = false
	if !hasGeom {
		return
	}
	if !f.hasTarget || reduceMotion || !g.band || !f.curBand {
		f.topC, f.botC = g.topC, g.botC
		f.anchorTopC, f.anchorBot = g.topC, g.botC
		f.targetTopC, f.targetBot = g.topC, g.botC
		f.bandAnimAt = now
		f.bandAnimating = false
	} else if g.topC != f.targetTopC || g.botC != f.targetBot {
		curT, curB := f.evalBand(now, morph)
		f.anchorTopC, f.anchorBot = curT, curB
		f.targetTopC, f.targetBot = g.topC, g.botC
		f.bandAnimAt = now
		f.bandAnimating = curT != g.topC || curB != g.botC
	}
	f.topC, f.botC = f.evalBand(now, morph)
	if f.bandAnimating && now.Sub(f.bandAnimAt) >= morph {
		f.topC, f.botC = f.targetTopC, f.targetBot
		f.bandAnimating = false
	}
	f.leftX, f.rightX = g.leftX, g.rightX
	f.row1BotC, f.lastRowTopC = g.row1BotC, g.lastRowTopC
	f.curStart, f.curEnd = g.start, g.end
	f.curProse, f.curSentence = g.prose, g.sentence
	f.curBand = g.band
	f.unitTopC, f.unitBotC = g.topC, g.botC
	f.hasTarget = true
}

func (d *Document) stepFocusFrame(c *ui.Context) {
	if !d.focusActive() {
		return
	}
	d.focusCtx = c
	edTok := d.editorTokensPeek()
	dark := ui.Untrack(func() bool { return portrait.TokensOf(c).Dark })
	prefs := ui.Untrack(c.Preferences)
	d.advanceFocusAlpha(c.Now(), dark, prefs.HighContrast, prefs.ReduceMotion, !d.focus.hasTarget, edTok)
	d.state.Refresh()
}

func (d *Document) paintFocusScrim(p *ui.Painter, viewport ui.Rect, scrollY float64) {
	if !d.focusActive() {
		return
	}
	tok := portrait.TokensIn(p)
	edTok := d.editorTokensPeek()
	prefs := p.Preferences()
	now := p.Now()
	g, ok := d.resolveFocusGeom(edTok)
	d.advanceFocusState(now, tok.Dark, prefs.HighContrast, prefs.ReduceMotion, g, ok, edTok)
	if !d.focus.hasTarget {
		return
	}
	scrim := tok.Colors.Paper.Alpha(d.focus.currentAlpha)
	vx, vy := float64(viewport.X), float64(viewport.Y)
	vw, vh := float64(viewport.W), float64(viewport.H)
	vRight, vBottom := vx+vw, vy+vh
	fill := func(x0, y0, x1, y1 float64) {
		w, h := x1-x0, y1-y0
		if w <= 0 || h <= 0 {
			return
		}
		p.Fill(ui.Rect{X: float32(x0), Y: float32(y0), W: float32(w), H: float32(h)}, scrim, 0)
	}
	clampY := func(v float64) float64 { return max(vy, min(vBottom, v)) }
	f := &d.focus
	y0 := clampY(vy + float64(f.topC-float32(scrollY)))
	y1 := clampY(vy + float64(f.botC-float32(scrollY)))
	if y1 < y0 {
		y1 = y0
	}
	p.Clip(viewport, 0, func() {
		if f.curBand {
			fill(vx, vy, vRight, y0)
			fill(vx, y1, vRight, vBottom)
			return
		}
		x0 := max(vx, min(vRight, vx+float64(f.leftX)))
		x1 := max(x0, min(vRight, vx+float64(f.rightX)))
		r1b := clampY(vy + float64(f.row1BotC-float32(scrollY)))
		r2t := clampY(vy + float64(f.lastRowTopC-float32(scrollY)))
		r1b = max(y0, min(y1, r1b))
		r2t = max(y0, min(y1, r2t))
		if r2t < r1b {
			r2t = r1b
		}
		fill(vx, vy, vRight, y0)
		fill(vx, y0, x0, r1b)
		fill(x1, r2t, vRight, y1)
		fill(vx, y1, vRight, vBottom)
	})
}
