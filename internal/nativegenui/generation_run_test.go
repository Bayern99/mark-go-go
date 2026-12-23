package nativegenui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
)

func TestGenerationRunTransitions(t *testing.T) {
	cancelled := 0
	r := generationRun{}
	if !r.finish() {
		t.Fatal("finish before start was refused")
	}
	if !r.fail(&genui.GenerateFailure{}, "codex") {
		t.Fatal("fail before start was refused")
	}
	if !r.failed() {
		t.Fatalf("fail before start phase = %v, want failed", r.phase)
	}
	r.finish()
	if r.start(nil) {
		t.Fatal("start with a nil cancel succeeded")
	}
	if r.phase != runIdle || r.cancel != nil {
		t.Fatalf("nil start changed state = %+v", r)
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
	if !r.finish() {
		t.Fatal("finish after reset was refused")
	}
	if !r.fail(failure, "codex") {
		t.Fatal("stale failure after reset was refused")
	}
	if !r.failed() || r.failure != failure {
		t.Fatalf("late failure state = %+v", r)
	}
	if !r.fail(nil, "codex") {
		t.Fatal("nil failure was refused")
	}
	if r.phase != runIdle || r.failure != nil || r.backend != "" || r.cancel != nil {
		t.Fatalf("nil failure state = %+v, want a finish", r)
	}
	if !r.start(func() { cancelled++ }) {
		t.Fatal("start after nil failure was refused")
	}
	if !r.fail(nil, "") || r.phase != runIdle {
		t.Fatalf("nil failure while active state = %+v, want idle", r)
	}
}

func TestGenerationRunIDRejectsStaleCallbacks(t *testing.T) {
	r := generationRun{}
	if r.currentID() != 0 || r.is(0) || r.is(1) {
		t.Fatalf("idle run matched id: %+v", r)
	}
	if !r.start(func() {}) {
		t.Fatal("first start refused")
	}
	first := r.currentID()
	if first == 0 || !r.is(first) {
		t.Fatalf("active run did not match its own id %d: %+v", first, r)
	}
	r.finish()
	if r.currentID() != 0 || r.is(first) {
		t.Fatalf("finished run still matched old id %d: %+v", first, r)
	}
	if !r.start(func() {}) {
		t.Fatal("second start refused")
	}
	second := r.currentID()
	if second <= first || !r.is(second) || r.is(first) {
		t.Fatalf("second run id = %d (first = %d), stale match = %t", second, first, r.is(first))
	}
	r.fail(&genui.GenerateFailure{Message: "boom"}, "codex")
	if r.currentID() != 0 || r.is(second) {
		t.Fatalf("failed run still matched id %d: %+v", second, r)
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
