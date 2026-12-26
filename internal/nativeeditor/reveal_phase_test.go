package nativeeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestRevealScrollPhaseLifecycle(t *testing.T) {
	if revealIdle.active() || !revealSeek.active() || !revealSettle.active() {
		t.Fatal("revealPhase.active truth table is wrong")
	}
	var zero revealScroll
	if zero.phase != revealIdle || zero.phase.active() {
		t.Fatal("zero revealScroll must be idle")
	}
	src := strings.Repeat("Paragraph text for reveal phase test.\n\n", 120)
	d := New(src)
	app := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 800, 400)
	app.Frame()

	mid := len(src) / 2
	target := mid + strings.Index(src[mid:], "Paragraph text for reveal phase test.")
	if err := d.Reveal(target); err != nil {
		t.Fatal(err)
	}
	if !d.revealScroll.phase.active() || !d.hasActiveMotion() {
		t.Fatalf("after Reveal phase = %v activeMotion=%v, want active", d.revealScroll.phase, d.hasActiveMotion())
	}

	seen := map[revealPhase]bool{}
	for range 40 {
		seen[d.revealScroll.phase] = true
		if !d.revealScroll.phase.active() {
			break
		}
		app.Frame()
	}
	if d.revealScroll.phase != revealIdle || !seen[revealSettle] {
		t.Fatalf("reveal did not pass through settle into idle: phase=%v seen=%v", d.revealScroll.phase, seen)
	}

	app.Advance(portrait.Motion.Jump + time.Second)
	app.Frame()
	if d.hasActiveMotion() {
		t.Fatal("hasActiveMotion still true after reveal and highlight finished")
	}

	if err := d.Reveal(target); err != nil {
		t.Fatal(err)
	}
	d.cancelReveal()
	if d.revealScroll.phase != revealIdle {
		t.Fatal("cancelReveal did not return to revealIdle")
	}
	if err := d.Reveal(target); err != nil {
		t.Fatal(err)
	}
	d.SetScrollY(120)
	if d.revealScroll.phase != revealIdle {
		t.Fatal("SetScrollY did not cancel reveal phase")
	}
}
