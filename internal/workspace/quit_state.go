package workspace

import (
	"time"

	"github.com/egoist/mygo"
)

type quitPhase uint8

const (
	quitIdle quitPhase = iota
	quitFlushing
	quitSaving
	quitCommitted
)

func (p quitPhase) String() string {
	switch p {
	case quitFlushing:
		return "flushing"
	case quitSaving:
		return "saving"
	case quitCommitted:
		return "committed"
	default:
		return "idle"
	}
}

type quitState struct {
	phase         quitPhase
	attempt       int
	sequence      int
	keyboard      bool
	sessionEnding bool
	pending       map[*mygo.Window]bool
	timer         *time.Timer
}

func (q quitState) active() bool {
	return q.phase == quitFlushing || q.phase == quitSaving
}

func (q quitState) quitting() bool {
	return q.phase == quitCommitted || q.sessionEnding
}

func (q quitState) committed() bool {
	return q.phase == quitCommitted
}

func (q quitState) saving() bool {
	return q.phase == quitSaving
}

func (q *quitState) start(keyboard bool, pending map[*mygo.Window]bool) (int, bool) {
	if q.active() || q.committed() {
		return 0, false
	}
	q.sequence++
	if q.sequence == 0 {
		q.sequence++
	}
	q.phase = quitFlushing
	q.attempt = q.sequence
	q.keyboard = keyboard
	q.pending = pending
	return q.attempt, true
}

func (q *quitState) flushing(attempt int) bool {
	return attempt != 0 && attempt == q.attempt && q.phase == quitFlushing
}

func (q *quitState) ack(win *mygo.Window, attempt int) bool {
	if !q.flushing(attempt) || !q.pending[win] {
		return false
	}
	q.pending[win] = false
	return true
}

func (q *quitState) finishFlush(attempt int) bool {
	if !q.flushing(attempt) {
		return false
	}
	for _, pending := range q.pending {
		if pending {
			return false
		}
	}
	q.phase = quitSaving
	if q.timer != nil {
		q.timer.Stop()
		q.timer = nil
	}
	return true
}

func (q *quitState) commit(attempt int) bool {
	if attempt == 0 || attempt != q.attempt || q.phase != quitSaving {
		return false
	}
	q.phase = quitCommitted
	q.attempt = 0
	q.keyboard = false
	q.pending = nil
	return true
}

func (q *quitState) abort(attempt int, allowSaving bool) (aborted, keyboard bool) {
	if attempt == 0 || attempt != q.attempt || !q.active() || (q.phase == quitSaving && !allowSaving) {
		return false, false
	}
	keyboard = q.keyboard
	if q.timer != nil {
		q.timer.Stop()
		q.timer = nil
	}
	q.phase = quitIdle
	q.attempt = 0
	q.keyboard = false
	q.sessionEnding = false
	q.pending = nil
	return true, keyboard
}

func (q *quitState) endSession() {
	q.sessionEnding = true
}
