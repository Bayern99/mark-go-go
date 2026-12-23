package nativeui

import "github.com/Bayern99/mark-go-go/internal/plates"

type platePhase uint8

const (
	plateIdle platePhase = iota
	plateLoading
	plateSlotsBusy
	plateFailed
	plateReady
)

func (p platePhase) String() string {
	switch p {
	case plateLoading:
		return "loading"
	case plateSlotsBusy:
		return "slots busy"
	case plateFailed:
		return "failed"
	case plateReady:
		return "ready"
	default:
		return "idle"
	}
}

type plateState struct {
	phase  platePhase
	key    plates.Key
	done   chan welcomePlateResult
	posted chan struct{}
}

func (p *plateState) resetKey(key plates.Key) {
	if p.key == key {
		return
	}
	p.key = key
	p.phase = plateIdle
	p.done = nil
	p.posted = nil
}

func (p *plateState) start(key plates.Key, done chan welcomePlateResult) bool {
	if done == nil || p.phase == plateLoading || p.phase == plateFailed {
		return false
	}
	p.phase = plateLoading
	p.key = key
	p.done = done
	p.posted = nil
	return true
}

func (p *plateState) finish(result welcomePlateResult) bool {
	if p.phase != plateLoading || result.key != p.key {
		return false
	}
	p.done = nil
	p.posted = nil
	if result.ok {
		p.phase = plateReady
	} else {
		p.phase = plateFailed
	}
	return true
}

func (p *plateState) ready(key plates.Key) {
	p.phase = plateReady
	p.key = key
	p.done = nil
	p.posted = nil
}

func (p *plateState) slotsBusy(key plates.Key) {
	p.phase = plateSlotsBusy
	p.key = key
	p.done = nil
	p.posted = nil
}

func (p *plateState) reset() {
	p.phase = plateIdle
	p.key = plates.Key{}
	p.done = nil
	p.posted = nil
}
