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
	seq     uint64
	id      uint64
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

func (r generationRun) currentID() uint64 {
	return r.id
}

func (r generationRun) is(id uint64) bool {
	return r.phase == runActive && id != 0 && r.id == id
}

func (r *generationRun) start(cancel context.CancelFunc) bool {
	if cancel == nil || r.phase == runActive {
		return false
	}
	r.seq++
	r.id = r.seq
	r.phase = runActive
	r.cancel = cancel
	r.failure = nil
	r.backend = ""
	return true
}

func (r *generationRun) finish() bool {
	r.id = 0
	r.phase = runIdle
	r.cancel = nil
	r.failure = nil
	r.backend = ""
	return true
}

func (r *generationRun) fail(failure *genui.GenerateFailure, backend string) bool {
	if failure == nil {
		return r.finish()
	}
	r.id = 0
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
