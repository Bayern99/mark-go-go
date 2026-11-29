package nativegenui

import (
	"context"

	"github.com/Bayern99/mark-go-go/internal/genui"
)

type runPhase uint8

const (
	runIdle runPhase = iota
	runActive
	runFailed
)

func (p runPhase) String() string {
	switch p {
	case runActive:
		return "active"
	case runFailed:
		return "failed"
	default:
		return "idle"
	}
}

type generationRun struct {
	phase   runPhase
	cancel  context.CancelFunc
	failure *genui.GenerateFailure
	backend string
}

func (r generationRun) active() bool {
	return r.phase == runActive
}

func (r generationRun) failed() bool {
	return r.phase == runFailed
}

func (r *generationRun) start(cancel context.CancelFunc) bool {
	if r.phase == runActive {
		return false
	}
	r.phase = runActive
	r.cancel = cancel
	r.failure = nil
	r.backend = ""
	return true
}

func (r *generationRun) finish() bool {
	if r.phase != runActive {
		return false
	}
	r.phase = runIdle
	r.cancel = nil
	r.failure = nil
	r.backend = ""
	return true
}

func (r *generationRun) fail(failure *genui.GenerateFailure, backend string) bool {
	if r.phase != runActive {
		return false
	}
	r.phase = runFailed
	r.cancel = nil
	r.failure = failure
	r.backend = backend
	return true
}

func (r *generationRun) cancelActive() {
	if r.phase == runActive && r.cancel != nil {
		r.cancel()
	}
}
