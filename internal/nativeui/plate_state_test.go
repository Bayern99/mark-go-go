package nativeui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/plates"
)

func TestPlateStateTransitions(t *testing.T) {
	key := plates.Key{Base: "wood", Dark: true}
	other := plates.Key{Base: "fire"}
	done := make(chan welcomePlateResult, 1)
	p := plateState{}
	p.resetKey(key)
	if p.phase != plateIdle || p.key != key {
		t.Fatalf("resetKey state = %+v", p)
	}
	if !p.start(key, done) || p.phase != plateLoading || p.done != done {
		t.Fatalf("start state = %+v", p)
	}
	if p.start(key, make(chan welcomePlateResult, 1)) {
		t.Fatal("a second load started while loading")
	}
	if p.start(key, nil) {
		t.Fatal("a load started without a result channel")
	}
	if p.finish(welcomePlateResult{key: other, ok: true}) {
		t.Fatal("a stale load result finished the current key")
	}
	if !p.finish(welcomePlateResult{key: key, ok: false}) || p.phase != plateFailed || p.done != nil {
		t.Fatalf("failed finish state = %+v", p)
	}
	if p.start(key, done) {
		t.Fatal("a failed key started again without a key reset")
	}
	p.reset()
	if p.start(key, nil) {
		t.Fatal("a nil-channel load started from idle")
	}
	if p.finish(welcomePlateResult{key: key, ok: true}) {
		t.Fatal("finish after reset succeeded")
	}
	if p.phase != plateIdle || p.done != nil || p.key != (plates.Key{}) {
		t.Fatalf("reset state = %+v", p)
	}
}

func TestPlateStateReadySlotsBusyAndStrings(t *testing.T) {
	key := plates.Key{Base: "wood"}
	p := plateState{}
	p.slotsBusy(key)
	if p.phase != plateSlotsBusy || p.key != key || p.done != nil {
		t.Fatalf("slotsBusy state = %+v", p)
	}
	p.ready(key)
	if p.phase != plateReady || p.key != key {
		t.Fatalf("ready state = %+v", p)
	}
	p.resetKey(plates.Key{Base: "fire"})
	if p.phase != plateIdle {
		t.Fatalf("changed key phase = %v, want idle", p.phase)
	}
	words := map[platePhase]string{
		plateIdle:      "idle",
		plateLoading:   "loading",
		plateSlotsBusy: "slots busy",
		plateFailed:    "failed",
		plateReady:     "ready",
	}
	for phase, want := range words {
		if got := phase.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", phase, got, want)
		}
	}
}
