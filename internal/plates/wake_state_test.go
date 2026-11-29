package plates

import "testing"

func TestWakeStateTransitions(t *testing.T) {
	w := wakeState{}
	if !w.request() || w.phase != wakeRunning {
		t.Fatalf("first request state = %+v", w)
	}
	if w.request() || w.phase != wakeRerun {
		t.Fatalf("concurrent request state = %+v", w)
	}
	if w.request() || w.phase != wakeRerun {
		t.Fatalf("repeated concurrent request state = %+v", w)
	}
	if !w.rerun() {
		t.Fatal("rerun was not latched")
	}
	w.consumeRerun()
	if w.phase != wakeRunning || w.rerun() {
		t.Fatalf("consumeRerun state = %+v", w)
	}
	w.consumeRerun()
	if w.phase != wakeRunning {
		t.Fatalf("stale consume changed state = %+v", w)
	}
	w.finish()
	if w.phase != wakeIdle {
		t.Fatalf("finish state = %+v", w)
	}
	w.finish()
	if w.phase != wakeIdle {
		t.Fatalf("finish after reset state = %+v", w)
	}
	if !w.request() || w.phase != wakeRunning {
		t.Fatalf("request after reset state = %+v", w)
	}
}

func TestWakePhaseStrings(t *testing.T) {
	words := map[wakePhase]string{wakeIdle: "idle", wakeRunning: "running", wakeRerun: "rerun"}
	for phase, want := range words {
		if got := phase.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", phase, got, want)
		}
	}
}
