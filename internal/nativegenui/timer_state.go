package nativegenui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type timerPhase uint8

const (
	timerIdle timerPhase = iota
	timerPaused
	timerRunning
)

type timerState struct {
	phase timerPhase
	sig   *ui.Signal[bool]
}

func (t timerState) running() bool {
	return t.phase == timerRunning
}

func (t *timerState) setPhase(p timerPhase) {
	t.phase = p
	if t.sig != nil {
		t.sig.Set(p == timerRunning)
	}
}

func (st *componentState) initTimer(left float64) {
	if st.timer.phase == timerIdle {
		st.timer.phase = timerPaused
		st.number = left
	}
}

func (st *componentState) startTimer(now time.Time, nowFn func() time.Time) {
	st.date = now
	st.now = nowFn
	st.timer.setPhase(timerRunning)
}
