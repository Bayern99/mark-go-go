package nativegenui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
)

func TestGenerationRunTransitions(t *testing.T) {
	cancelled := 0
	r := generationRun{}
	if r.finish() {
		t.Fatal("finish before start succeeded")
	}
	if r.fail(&genui.GenerateFailure{}, "codex") {
		t.Fatal("fail before start succeeded")
	}
	if !r.start(func() { cancelled++ }) {
		t.Fatal("start from idle was refused")
	}
	if !r.active() || r.phase != runActive {
		t.Fatalf("start state = %+v", r)
	}
	if r.start(func() {}) {
		t.Fatal("a second start succeeded while active")
	}
	r.cancelActive()
	if cancelled != 1 || !r.active() {
		t.Fatalf("cancelActive cancelled %d times in phase %v", cancelled, r.phase)
	}
	failure := &genui.GenerateFailure{Message: "stopped"}
	if !r.fail(failure, "codex") {
		t.Fatal("active run did not fail")
	}
	if !r.failed() || r.failure != failure || r.backend != "codex" || r.cancel != nil {
		t.Fatalf("failed state = %+v", r)
	}
	if !r.start(func() { cancelled++ }) {
		t.Fatal("start from failed was refused")
	}
	if r.failure != nil || r.backend != "" || !r.active() {
		t.Fatalf("restart state = %+v", r)
	}
	if !r.finish() || r.phase != runIdle || r.cancel != nil {
		t.Fatalf("finish state = %+v", r)
	}
	if r.finish() {
		t.Fatal("finish after reset succeeded")
	}
	if r.fail(failure, "codex") {
		t.Fatal("stale failure after reset succeeded")
	}
}

func TestGenerationRunPhaseStrings(t *testing.T) {
	words := map[runPhase]string{runIdle: "idle", runActive: "active", runFailed: "failed"}
	for phase, want := range words {
		if got := phase.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", phase, got, want)
		}
	}
}
