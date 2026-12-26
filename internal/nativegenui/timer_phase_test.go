package nativegenui

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/egoist/mygo/ui"
)

func TestTimerPhaseTransitionsAndExternalZero(t *testing.T) {
	preview := genui.StatementPreview{Statements: []string{
		`$left = 5`,
		`root = Col([Timer($left, "Rest"), Button("Zero", @Set($left, 0))])`,
	}}
	var v documentView
	v.progressed(genui.GenerateProgress{Preview: &preview})
	if v.preview == nil {
		t.Fatal("timer preview did not load")
	}
	app := ui.NewTesterWith(func() {
		v.preview.View()
	}, 600, 400, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	app.Frame()

	var ts *componentState
	for _, st := range v.preview.states {
		if st != nil && st.timer.phase != timerIdle {
			ts = st
			break
		}
	}
	if ts == nil {
		t.Fatal("no initialized timer component state found")
	}
	if ts.timer.phase != timerPaused || ts.timer.running() || ts.timer.sig.Peek() {
		t.Fatalf("initial timer = phase %v running=%v sig=%v, want paused", ts.timer.phase, ts.timer.running(), ts.timer.sig.Peek())
	}

	if err := app.Click("Start"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if ts.timer.phase != timerRunning || !ts.timer.sig.Peek() {
		t.Fatalf("after Start = phase %v sig=%v, want running", ts.timer.phase, ts.timer.sig.Peek())
	}
	app.Advance(time.Second)
	app.Frame()
	app.Frame()
	if got := ts.numSig.Peek(); got != 4 {
		t.Fatalf("after 1s remaining = %v, want 4", got)
	}
	if err := app.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if ts.timer.phase != timerPaused || ts.timer.sig.Peek() {
		t.Fatal("Pause did not enter timerPaused")
	}
	app.Advance(3 * time.Second)
	app.Frame()
	if got := ts.numSig.Peek(); got != 4 {
		t.Fatalf("paused timer advanced to %v, want 4", got)
	}

	if err := app.Click("Reset timer"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if ts.numSig.Peek() != ts.number || ts.timer.phase != timerPaused {
		t.Fatalf("Reset = remaining %v total %v phase %v", ts.numSig.Peek(), ts.number, ts.timer.phase)
	}

	if err := app.Click("Start"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("Zero"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if ts.timer.running() || ts.timer.sig.Peek() || ts.numSig.Peek() != 0 || ts.timer.phase != timerPaused {
		t.Fatalf("external zero = phase %v running %v sig %v left %v, want timerPaused at 0", ts.timer.phase, ts.timer.running(), ts.timer.sig.Peek(), ts.numSig.Peek())
	}

	surf := v.preview.surface
	v.preview.Load(surf)
	if ts.timer.phase != timerPaused || ts.timer.running() || ts.timer.sig == nil || ts.timer.sig.Peek() {
		t.Fatalf("reload left timer phase=%v running=%v, want stopped timerPaused", ts.timer.phase, ts.timer.running())
	}
}
