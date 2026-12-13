//go:build darwin && !ios

package darwin

import (
	"math"
	"time"
)

// presentClock maps CADisplayLink target timestamps onto Go's monotonic clock
// and enforces strict monotonicity across display-link and immediate frames.
type presentClock struct {
	last time.Time
}

func (c *presentClock) sampleFromLink(now time.Time, caNow, targetTS float64) time.Time {
	ts := now
	if caNow > 0 && targetTS > 0 && !math.IsNaN(caNow) && !math.IsNaN(targetTS) && !math.IsInf(caNow, 0) && !math.IsInf(targetTS, 0) {
		delta := targetTS - caNow
		if delta >= -1 && delta <= 1 {
			ts = now.Add(time.Duration(delta * float64(time.Second)))
		}
	}
	return c.clamp(ts)
}

func (c *presentClock) sampleImmediate(now time.Time) time.Time {
	return c.clamp(now)
}

func (c *presentClock) clamp(ts time.Time) time.Time {
	if !c.last.IsZero() && ts.Before(c.last) {
		ts = c.last
	}
	c.last = ts
	return ts
}

// desiredFrameRateRange returns the CAFrameRateRange to apply to CADisplayLink:
// CAFrameRateRangeDefault while idle, an explicit lower rate when requested by
// Painter.AnimationFrameRate, or a ProMotion-locking high-rate range while
// active (80..maxFPS on 120Hz+ displays, maxFPS..maxFPS on 60Hz displays).
func desiredFrameRateRange(active bool, explicitFPS, maxFPS float64) caFrameRateRange {
	if !active {
		return caFrameRateRange{}
	}
	if maxFPS <= 0 {
		maxFPS = 60
	}
	maxFPS = max(maxFPS, 30)
	if explicitFPS > 0 {
		f := float32(min(explicitFPS, maxFPS))
		return caFrameRateRange{Minimum: f, Maximum: f, Preferred: f}
	}
	lo := float32(min(80, maxFPS))
	hi := float32(maxFPS)
	return caFrameRateRange{Minimum: lo, Maximum: hi, Preferred: hi}
}

// desiredFrameDuration returns the target frame interval for the active rate.
func desiredFrameDuration(explicitFPS, maxFPS float64) time.Duration {
	if maxFPS <= 0 {
		maxFPS = 60
	}
	fps := max(maxFPS, 30)
	if explicitFPS > 0 {
		fps = min(explicitFPS, fps)
	}
	return time.Duration(float64(time.Second) / fps)
}

type frameRequest uint8

const (
	frameNone frameRequest = iota
	frameImmediate
	framePaced
)

type pendingFrame struct {
	mode  frameRequest
	after time.Time
}

func (p *pendingFrame) request(mode frameRequest, last time.Time) bool {
	post := p.mode == frameNone
	*p = pendingFrame{mode, last}
	return post
}

func (p *pendingFrame) take(last time.Time) frameRequest {
	request := *p
	*p = pendingFrame{}
	if request.after != last {
		return frameNone
	}
	return request.mode
}

// linkState tracks CADisplayLink scheduling and ProMotion rate-range transitions.
type linkState struct {
	running     bool
	due         bool
	deferred    bool
	explicitFPS float64
	rateRange   caFrameRateRange
}

func (l *linkState) canDrawAfterPause(elapsed time.Duration, maxFPS float64) bool {
	return !l.running && !l.due && !l.deferred && elapsed > 2*desiredFrameDuration(l.explicitFPS, maxFPS)
}

func (l *linkState) applyRange(want caFrameRateRange, setRange func(caFrameRateRange)) {
	if want == l.rateRange {
		return
	}
	l.rateRange = want
	if setRange != nil {
		setRange(want)
	}
}

func (l *linkState) request(maxFPS float64, setRange func(caFrameRateRange), setPaused func(bool)) {
	l.due = true
	l.applyRange(desiredFrameRateRange(true, l.explicitFPS, maxFPS), setRange)
	if !l.running {
		l.running = true
		if setPaused != nil {
			setPaused(false)
		}
	}
}

func (l *linkState) setExplicitFPS(fps, maxFPS float64, setRange func(caFrameRateRange)) {
	l.explicitFPS = fps
	if !l.running {
		return
	}
	l.applyRange(desiredFrameRateRange(true, l.explicitFPS, maxFPS), setRange)
}

func (l *linkState) syncMaxFPS(maxFPS float64, setRange func(caFrameRateRange)) {
	if !l.running {
		return
	}
	l.applyRange(desiredFrameRateRange(true, l.explicitFPS, maxFPS), setRange)
}

func (l *linkState) tick(setRange func(caFrameRateRange), setPaused func(bool)) bool {
	if !l.due && !l.deferred {
		l.pause(setRange, setPaused)
		return false
	}
	l.due = false
	return true
}

func (l *linkState) pause(setRange func(caFrameRateRange), setPaused func(bool)) {
	l.applyRange(caFrameRateRange{}, setRange)
	if l.running {
		l.running = false
		if setPaused != nil {
			setPaused(true)
		}
	}
}

func (l *linkState) reset() {
	*l = linkState{}
}
