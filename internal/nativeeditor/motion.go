package nativeeditor

import (
	"math"
	"slices"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type jumpHighlight struct {
	active  bool
	at      int
	version uint64
	start   time.Time
}

type revealPhase uint8

const (
	revealIdle revealPhase = iota
	revealSeek
	revealSettle
)

func (p revealPhase) active() bool {
	return p != revealIdle
}

type revealScroll struct {
	phase          revealPhase
	at             int
	version        uint64
	budget         int
	stable         int
	lastTotal      float64
	lastRectY      float64
	appliedScrollY float64
}

func (d *Document) Reveal(offset int) error {
	if err := d.SelectUTF16(offset, offset); err != nil {
		return err
	}
	head := d.state.Selection().Head
	if d.isProjectedMode() {
		d.landing = jumpHighlight{active: true, at: head, version: d.Version()}
	}
	d.revealScroll = revealScroll{phase: revealSeek, at: head, version: d.Version(), budget: 24}
	d.bump()
	return nil
}

func (d *Document) cancelReveal() {
	hadLanding := d.landing.active
	d.revealScroll = revealScroll{}
	d.landing = jumpHighlight{}
	if hadLanding && d.isProjectedMode() {
		d.state.LineBackgrounds = d.preview.backgrounds
		d.state.Refresh()
	}
}

func (d *Document) applyRevealScroll() {
	r := &d.revealScroll
	if !r.phase.active() {
		return
	}
	if r.version != d.Version() || d.state.Selection().Head != r.at {
		d.cancelReveal()
		return
	}
	vh := d.state.ViewportHeight()
	if vh <= 0 {
		return
	}
	snap := d.state.Buffer.Snapshot()
	total := d.state.LineTop(snap.LineCount())
	if r.phase == revealSettle && math.Abs(total-r.lastTotal) <= 0.5 && math.Abs(d.state.ScrollY()-r.appliedScrollY) > 1.0 {
		d.cancelReveal()
		return
	}
	rect, ok := d.state.Rect(r.at)
	if !ok {
		r.budget--
		if r.budget <= 0 {
			r.phase = revealIdle
		}
		return
	}
	line := snap.LineOf(min(r.at, snap.Len()))
	target := 0.0
	if line > 0 {
		inset := min(float64(portrait.Sizes.Large), vh/4)
		target = max(0, d.state.ScrollY()+float64(rect.Y)-inset)
	}
	d.state.SetScrollY(target)
	gotScroll := d.state.ScrollY()
	rectY := float64(rect.Y)
	if settledRect, ok := d.state.Rect(r.at); ok {
		rectY = float64(settledRect.Y)
	}
	if r.phase == revealSettle &&
		math.Abs(total-r.lastTotal) <= 0.5 &&
		math.Abs(gotScroll-r.appliedScrollY) <= 0.5 &&
		math.Abs(rectY-r.lastRectY) <= 0.5 {
		r.stable++
	} else {
		r.stable = 0
	}
	r.phase = revealSettle
	r.lastTotal = total
	r.lastRectY = rectY
	r.appliedScrollY = gotScroll
	r.budget--
	if r.stable >= 3 || r.budget <= 0 {
		r.phase = revealIdle
	}
}

func (d *Document) decorate(c *ui.Context, tok *portrait.Tokens) bool {
	if !d.isProjectedMode() {
		return false
	}
	d.state.LineBackgrounds = d.preview.backgrounds
	return d.jumpFill(c, tok)
}

func (d *Document) jumpFill(c *ui.Context, tok *portrait.Tokens) bool {
	j := &d.landing
	if !j.active {
		return false
	}
	if j.version != d.Version() || !portrait.Animates(false) {
		j.active = false
		d.state.LineBackgrounds = d.preview.backgrounds
		return true
	}
	if j.start.IsZero() {
		j.start = c.Now()
	}
	h := tok.Highlights.Jump
	elapsed := c.Now().Sub(j.start)
	if elapsed >= h.Duration {
		j.active = false
		d.state.LineBackgrounds = d.preview.backgrounds
		return true
	}
	snap := d.state.Buffer.Snapshot()
	line := snap.LineOf(min(j.at, snap.Len()))
	d.preview.backgrounds = slices.Grow(d.preview.backgrounds, 1)
	d.state.LineBackgrounds = append(d.preview.backgrounds, editor.LineBackground{
		First: line, Last: line,
		Color: h.At(elapsed), Radius: h.Radius,
		ReadingColumn: true, PaddingLeft: 8, PaddingRight: 8,
	})
	return true
}

func (d *Document) hasActiveMotion() bool {
	return d.hasPendingScroll || d.revealScroll.phase.active() || d.landing.active || d.focusMotionActive()
}

func (d *Document) ensureFrameLoop(c *ui.Context) {
	if !d.hasActiveMotion() {
		return
	}
	if d.frameLoop == nil {
		d.frameLoop = ui.OnFrame(func(_ ui.Frame) bool {
			return d.stepFrame(c)
		})
		return
	}
	d.frameLoop.Start()
}

func (d *Document) stepFrame(c *ui.Context) bool {
	if d.hasPendingScroll && d.state.ViewportHeight() > 0 {
		d.hasPendingScroll = false
		d.state.SetScrollY(float64(d.pendingScrollY))
	}
	if d.revealScroll.phase.active() {
		d.applyRevealScroll()
	}
	if d.landing.active {
		tok := ui.Untrack(func() *portrait.Tokens { return portrait.TokensOf(c) })
		if d.decorate(c, tok) {
			d.state.Refresh()
		}
	}
	d.stepFocusFrame(c)
	return d.hasActiveMotion()
}
