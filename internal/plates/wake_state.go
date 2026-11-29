package plates

type wakePhase uint8

const (
	wakeIdle wakePhase = iota
	wakeRunning
	wakeRerun
)

func (p wakePhase) String() string {
	switch p {
	case wakeRunning:
		return "running"
	case wakeRerun:
		return "rerun"
	default:
		return "idle"
	}
}

type wakeState struct {
	phase wakePhase
}

func (w *wakeState) request() bool {
	switch w.phase {
	case wakeIdle:
		w.phase = wakeRunning
		return true
	case wakeRunning:
		w.phase = wakeRerun
	}
	return false
}

func (w *wakeState) consumeRerun() {
	if w.phase == wakeRerun {
		w.phase = wakeRunning
	}
}

func (w *wakeState) rerun() bool {
	return w.phase == wakeRerun
}

func (w *wakeState) finish() {
	w.phase = wakeIdle
}
