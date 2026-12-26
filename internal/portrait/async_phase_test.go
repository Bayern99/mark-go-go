package portrait

import (
	"errors"
	"testing"
	"time"
)

func TestAsyncOperationPhaseTransitions(t *testing.T) {
	now := time.Date(2026, time.March, 8, 12, 0, 0, 0, time.UTC)
	var o AsyncOperation
	if o.Running() || o.Shown() || o.phase != asyncIdle {
		t.Fatalf("zero value = phase %v running=%v shown=%v, want idle hidden", o.phase, o.Running(), o.Shown())
	}
	o.Finish("", nil, now)
	if o.Running() || !o.Shown() || o.phase != asyncSucceeded || o.line() != "Completed" {
		t.Fatalf("Finish without Start = phase %v line %q, want succeeded Completed", o.phase, o.line())
	}
	o.Reset()
	if o.phase != asyncIdle || o.Shown() || o.Running() {
		t.Fatalf("Reset from succeeded = phase %v", o.phase)
	}
	if !o.Start() {
		t.Fatal("Start from idle refused")
	}
	if !o.Running() || o.Shown() || o.phase != asyncRunning {
		t.Fatalf("after Start = phase %v running=%v shown=%v", o.phase, o.Running(), o.Shown())
	}
	if o.result != "" || o.line() != "" {
		t.Fatalf("Start kept previous result text %q", o.result)
	}
	if o.Start() {
		t.Fatal("Start while running accepted a second concurrent run")
	}
	o.Finish("", errors.New(""), now)
	if o.Running() || !o.Shown() || o.phase != asyncFailed || o.line() != "Completed" {
		t.Fatalf("empty message error = phase %v line %q, want failed with Completed fallback", o.phase, o.line())
	}
	tok := Resolve(DefaultSpace, false)
	if got := o.ink(tok); got != tok.Tones.Danger.Ink {
		t.Fatal("failed phase did not use danger ink")
	}
	o.Start()
	o.Finish("ok", nil, now)
	o.Start()
	o.Finish("ok", nil, now.Add(time.Second))
	if !o.repeat || o.line() != "ok · 12:00:01" {
		t.Fatalf("repeated result line = %q, want repeat timestamp suffix", o.line())
	}
	o.Reset()
	o.Start()
	o.Finish("ok", nil, now.Add(2*time.Second))
	if o.repeat || o.line() != "ok" {
		t.Fatalf("result after Reset line = %q, want no repeat comparison", o.line())
	}
}
