package workspace

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestQuitStateTransitions(t *testing.T) {
	win := &mygo.Window{}
	q := quitState{sequence: -1}
	attempt, started := q.start(true, map[*mygo.Window]bool{win: true})
	if !started || attempt != 1 || q.phase != quitFlushing || q.attempt != 1 || !q.keyboard || !q.active() {
		t.Fatalf("start = attempt %d started %v state %+v", attempt, started, q)
	}
	if again, started := q.start(false, nil); started || again != 0 || q.attempt != attempt {
		t.Fatalf("active start = attempt %d started %v, want ignored", again, started)
	}
	if aborted, _ := q.abort(attempt+1, true); aborted || q.phase != quitFlushing {
		t.Fatalf("stale abort = %v phase %v, want ignored", aborted, q.phase)
	}
	if q.finishFlush(attempt) {
		t.Fatal("finishFlush succeeded with a pending window")
	}
	q.pending[win] = false
	if q.finishFlush(attempt + 1) {
		t.Fatal("finishFlush succeeded for a stale attempt")
	}
	if !q.finishFlush(attempt) {
		t.Fatal("finishFlush was refused once every window acknowledged")
	}
	if q.phase != quitSaving || !q.saving() {
		t.Fatalf("finishFlush phase = %v, want saving", q.phase)
	}
	if q.commit(attempt + 1) {
		t.Fatal("stale commit succeeded")
	}
	if !q.commit(attempt) {
		t.Fatal("current commit was ignored")
	}
	if q.phase != quitCommitted || !q.quitting() || q.attempt != 0 || q.pending != nil || q.keyboard {
		t.Fatalf("commit state = %+v", q)
	}
	if again, started := q.start(false, nil); started || again != 0 {
		t.Fatalf("committed start = attempt %d started %v, want ignored", again, started)
	}
}

func TestQuitStateAbortAndReset(t *testing.T) {
	tests := []struct {
		name        string
		phase       quitPhase
		allowSaving bool
		wantPhase   quitPhase
		wantAbort   bool
	}{
		{name: "flushing aborts", phase: quitFlushing, wantPhase: quitIdle, wantAbort: true},
		{name: "saving aborts when allowed", phase: quitSaving, allowSaving: true, wantPhase: quitIdle, wantAbort: true},
		{name: "saving refuses when disallowed", phase: quitSaving, wantPhase: quitSaving},
		{name: "committed ignores abort", phase: quitCommitted, allowSaving: true, wantPhase: quitCommitted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			win := &mygo.Window{}
			q := quitState{phase: tt.phase, attempt: 7, keyboard: true, pending: map[*mygo.Window]bool{win: true}}
			aborted, keyboard := q.abort(7, tt.allowSaving)
			if aborted != tt.wantAbort || q.phase != tt.wantPhase {
				t.Fatalf("abort = %v phase %v, want abort %v phase %v", aborted, q.phase, tt.wantAbort, tt.wantPhase)
			}
			if tt.wantAbort {
				if !keyboard || q.attempt != 0 || q.pending != nil || q.keyboard {
					t.Fatalf("abort cleared state = %+v keyboard %v", q, keyboard)
				}
				if q.finishFlush(7) {
					t.Fatal("finishFlush after reset succeeded")
				}
				if q.phase != quitIdle {
					t.Fatalf("finish after reset phase = %v, want idle", q.phase)
				}
			}
		})
	}
}

func TestQuitStateEndSessionKeepsAttempt(t *testing.T) {
	win := &mygo.Window{}
	q := quitState{}
	attempt, started := q.start(false, map[*mygo.Window]bool{win: true})
	if !started {
		t.Fatal("start was refused")
	}
	q.endSession()
	if !q.sessionEnding || !q.quitting() || q.phase != quitFlushing || q.attempt != attempt {
		t.Fatalf("endSession state = %+v", q)
	}
	q.pending[win] = false
	if !q.finishFlush(attempt) {
		t.Fatal("finishFlush after session end was refused")
	}
	if q.phase != quitSaving || q.attempt != attempt {
		t.Fatalf("finishFlush after session end = %+v", q)
	}
	if !q.commit(attempt) {
		t.Fatal("commit after session end was ignored")
	}
	if q.phase != quitCommitted || !q.quitting() {
		t.Fatalf("commit state = %+v", q)
	}
}

func TestQuitStateStartAfterEndSession(t *testing.T) {
	q := quitState{}
	q.endSession()
	attempt, started := q.start(false, map[*mygo.Window]bool{})
	if !started || attempt == 0 || q.phase != quitFlushing || !q.sessionEnding {
		t.Fatalf("start after endSession = attempt %d started %v state %+v", attempt, started, q)
	}
}

func TestQuitStateAbortClearsSessionEnding(t *testing.T) {
	q := quitState{}
	attempt, started := q.start(true, map[*mygo.Window]bool{})
	if !started {
		t.Fatal("start was refused")
	}
	q.endSession()
	aborted, _ := q.abort(attempt, true)
	if !aborted || q.sessionEnding || q.quitting() || q.phase != quitIdle {
		t.Fatalf("abort after session end = %v state %+v", aborted, q)
	}
}

func TestQuitStateFinishFlush(t *testing.T) {
	win := &mygo.Window{}
	tests := []struct {
		name     string
		phase    quitPhase
		pending  map[*mygo.Window]bool
		attempt  int
		wantDone bool
	}{
		{name: "all windows acknowledged", phase: quitFlushing, pending: map[*mygo.Window]bool{win: false}, attempt: 3, wantDone: true},
		{name: "pending window refuses", phase: quitFlushing, pending: map[*mygo.Window]bool{win: true}, attempt: 3},
		{name: "stale attempt refuses", phase: quitFlushing, pending: map[*mygo.Window]bool{win: false}, attempt: 4},
		{name: "zero attempt refuses", phase: quitFlushing, pending: map[*mygo.Window]bool{win: false}, attempt: 0},
		{name: "idle phase refuses", phase: quitIdle, pending: map[*mygo.Window]bool{win: false}, attempt: 3},
		{name: "saving phase refuses", phase: quitSaving, pending: map[*mygo.Window]bool{win: false}, attempt: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := quitState{phase: tt.phase, attempt: 3, pending: tt.pending}
			if done := q.finishFlush(tt.attempt); done != tt.wantDone {
				t.Fatalf("finishFlush = %v, want %v", done, tt.wantDone)
			}
			wantPhase := tt.phase
			if tt.wantDone {
				wantPhase = quitSaving
			}
			if q.phase != wantPhase {
				t.Fatalf("phase = %v, want %v", q.phase, wantPhase)
			}
		})
	}
}

func TestQuitStateAckRejectsBeforeMarking(t *testing.T) {
	win, other := &mygo.Window{}, &mygo.Window{}
	tests := []struct {
		name    string
		phase   quitPhase
		attempt int
		win     *mygo.Window
		wantAck bool
	}{
		{name: "current attempt marks the window", phase: quitFlushing, attempt: 3, win: win, wantAck: true},
		{name: "stale attempt leaves the window pending", phase: quitFlushing, attempt: 2, win: win},
		{name: "saving phase leaves the window pending", phase: quitSaving, attempt: 3, win: win},
		{name: "unknown window is refused", phase: quitFlushing, attempt: 3, win: other},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := quitState{phase: tt.phase, attempt: 3, pending: map[*mygo.Window]bool{win: true}}
			if got := q.ack(tt.win, tt.attempt); got != tt.wantAck {
				t.Fatalf("ack = %v, want %v", got, tt.wantAck)
			}
			if q.pending[win] == tt.wantAck {
				t.Fatalf("pending[win] = %v after ack %v", q.pending[win], tt.wantAck)
			}
		})
	}
}

func TestQuitStateStrings(t *testing.T) {
	words := map[quitPhase]string{
		quitIdle:      "idle",
		quitFlushing:  "flushing",
		quitSaving:    "saving",
		quitCommitted: "committed",
	}
	for phase, want := range words {
		if got := phase.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", phase, got, want)
		}
	}
}
