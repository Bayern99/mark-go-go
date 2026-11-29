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
	q.finishFlush()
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
		{name: "session ending ignores abort", phase: quitSessionEnding, allowSaving: true, wantPhase: quitSessionEnding},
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
				q.finishFlush()
				if q.phase != quitIdle {
					t.Fatalf("finish after reset phase = %v, want idle", q.phase)
				}
			}
		})
	}
}

func TestQuitStateEndSessionAndStrings(t *testing.T) {
	q := quitState{}
	q.endSession()
	if q.phase != quitSessionEnding || !q.quitting() || q.active() {
		t.Fatalf("endSession state = %+v", q)
	}
	words := map[quitPhase]string{
		quitIdle:          "idle",
		quitFlushing:      "flushing",
		quitSaving:        "saving",
		quitCommitted:     "committed",
		quitSessionEnding: "session ending",
	}
	for phase, want := range words {
		if got := phase.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", phase, got, want)
		}
	}
}
