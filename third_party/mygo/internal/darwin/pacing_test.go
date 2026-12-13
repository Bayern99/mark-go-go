//go:build darwin && !ios

package darwin

import (
	"math"
	"testing"
	"time"
)

func TestPresentClockMonotonicAndJitterFree(t *testing.T) {
	var clk presentClock
	base := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	frame := time.Second / 120 // 8.333333ms

	// Tick 1: on-time wake, targetTimestamp 8.333ms ahead of CACurrentMediaTime.
	t1 := clk.sampleFromLink(base, 100.0, 100.0+frame.Seconds())
	if got := t1.Sub(base); math.Abs(float64(got-frame)) > float64(2*time.Microsecond) {
		t.Fatalf("tick 1 offset = %v, want ~%v", got, frame)
	}

	// Tick 2: CPU wakes 0.7ms late, but targetTimestamp is still exact next scanout.
	wake2 := base.Add(frame + 700*time.Microsecond)
	t2 := clk.sampleFromLink(wake2, 100.0+(frame+700*time.Microsecond).Seconds(), 100.0+(2*frame).Seconds())
	if got := t2.Sub(t1); math.Abs(float64(got-frame)) > float64(2*time.Microsecond) {
		t.Fatalf("tick 2 delta = %v, want ~%v (CPU wake jitter should cancel)", got, frame)
	}

	// Immediate updateLayer 2ms after wake2 (still before t2 scanout): must clamp to >= t2.
	imm := clk.sampleImmediate(wake2.Add(2 * time.Millisecond))
	if imm.Before(t2) {
		t.Fatalf("immediate frame rewound clock: %v < %v", imm, t2)
	}
	if !imm.Equal(t2) {
		t.Fatalf("immediate frame before scanout = %v, want clamped %v", imm, t2)
	}

	// Regressing targetTimestamp must never move backwards.
	regressed := clk.sampleFromLink(wake2.Add(3*time.Millisecond), 100.012, 100.005)
	if regressed.Before(t2) {
		t.Fatalf("regressed targetTimestamp moved clock backwards: %v < %v", regressed, t2)
	}

	// Invalid / sleep-wake discontinuity falls back to wall time while remaining monotonic.
	afterSleep := base.Add(5 * time.Second)
	tSleep := clk.sampleFromLink(afterSleep, 105.0, 110.0)
	if !tSleep.Equal(afterSleep) {
		t.Fatalf("discontinuity fallback = %v, want %v", tSleep, afterSleep)
	}
	tNaN := clk.sampleFromLink(afterSleep.Add(time.Millisecond), math.NaN(), 105.0)
	if !tNaN.Equal(afterSleep.Add(time.Millisecond)) {
		t.Fatalf("NaN fallback = %v, want %v", tNaN, afterSleep.Add(time.Millisecond))
	}
}

func TestDesiredFrameRateRangeAndDuration(t *testing.T) {
	if got := desiredFrameRateRange(false, 0, 120); got != (caFrameRateRange{}) {
		t.Fatalf("idle range = %+v, want CAFrameRateRangeDefault", got)
	}
	if got := desiredFrameRateRange(false, 30, 120); got != (caFrameRateRange{}) {
		t.Fatalf("idle range with explicitFPS = %+v, want CAFrameRateRangeDefault", got)
	}
	if got, want := desiredFrameRateRange(true, 0, 120), (caFrameRateRange{Minimum: 80, Maximum: 120, Preferred: 120}); got != want {
		t.Fatalf("120Hz ProMotion range = %+v, want %+v", got, want)
	}
	if got, want := desiredFrameRateRange(true, 0, 60), (caFrameRateRange{Minimum: 60, Maximum: 60, Preferred: 60}); got != want {
		t.Fatalf("60Hz range = %+v, want %+v", got, want)
	}
	if got, want := desiredFrameRateRange(true, 0, 0), (caFrameRateRange{Minimum: 60, Maximum: 60, Preferred: 60}); got != want {
		t.Fatalf("0Hz fallback range = %+v, want %+v", got, want)
	}
	if got, want := desiredFrameRateRange(true, 0, 144), (caFrameRateRange{Minimum: 80, Maximum: 144, Preferred: 144}); got != want {
		t.Fatalf("144Hz range = %+v, want %+v", got, want)
	}
	if got, want := desiredFrameRateRange(true, 30, 120), (caFrameRateRange{Minimum: 30, Maximum: 30, Preferred: 30}); got != want {
		t.Fatalf("explicit 30fps range = %+v, want %+v", got, want)
	}
	if got, want := desiredFrameDuration(0, 120), time.Second/120; got != want {
		t.Fatalf("120Hz duration = %v, want %v", got, want)
	}
	if got, want := desiredFrameDuration(0, 0), time.Second/60; got != want {
		t.Fatalf("fallback duration = %v, want %v", got, want)
	}
	if got, want := desiredFrameDuration(30, 120), time.Second/30; got != want {
		t.Fatalf("explicit 30fps duration = %v, want %v", got, want)
	}
}

func TestQueuedRedrawUsesTheLatestRequest(t *testing.T) {
	now := time.Unix(100, 0)
	resized := now.Add(time.Millisecond)
	for _, tc := range []struct {
		name            string
		first, second   frameRequest
		next, delivered time.Time
		want            frameRequest
	}{
		{"hidden before dispatch", framePaced, frameImmediate, now, now, frameImmediate},
		{"visible before dispatch", frameImmediate, framePaced, now, now, framePaced},
		{"resize consumes both requests", framePaced, framePaced, now, resized, frameNone},
		{"new request after resize", framePaced, frameImmediate, resized, resized, frameImmediate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var queue pendingFrame
			if !queue.request(tc.first, now) || queue.request(tc.second, tc.next) {
				t.Fatal("expected one posted callback")
			}
			if got := queue.take(tc.delivered); got != tc.want {
				t.Fatalf("callback mode = %d, want %d", got, tc.want)
			}
			if queue.take(tc.delivered) != frameNone || !queue.request(framePaced, tc.delivered) {
				t.Fatal("stale frame survived dispatch")
			}
		})
	}
}

func TestLinkStateFirstRedrawAfterPause(t *testing.T) {
	for _, tc := range []struct {
		name            string
		maxFPS, rate    float64
		displayInterval time.Duration
	}{
		{"60 Hz display", 60, 0, time.Second / 60},
		{"120 Hz display", 120, 0, time.Second / 120},
		{"120 Hz display with 30 fps animation", 120, 30, time.Second / 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var link linkState
			link.setExplicitFPS(tc.rate, tc.maxFPS, nil)
			link.request(tc.maxFPS, nil, nil)
			idleAfter := 2 * tc.displayInterval
			if link.canDrawAfterPause(idleAfter+time.Millisecond, tc.maxFPS) {
				t.Fatal("late running link must handle its own request")
			}
			if !link.tick(nil, nil) {
				t.Fatal("requested tick must draw")
			}
			link.deferred = true
			link.pause(nil, nil)
			if link.canDrawAfterPause(idleAfter+time.Millisecond, tc.maxFPS) {
				t.Fatal("a deferred redraw must finish before taking the idle path")
			}
			link.deferred = false
			if link.canDrawAfterPause(idleAfter, tc.maxFPS) {
				t.Fatal("a recent redraw must remain paced")
			}
			if !link.canDrawAfterPause(idleAfter+time.Nanosecond, tc.maxFPS) {
				t.Fatal("the first request after idle must draw without waking the link")
			}
			if link.canDrawAfterPause(0, tc.maxFPS) {
				t.Fatal("the follow-up redraw must use the link")
			}
		})
	}
}

func TestLinkStateActiveIdleTransitions(t *testing.T) {
	var l linkState
	var events []string
	var lastRange caFrameRateRange
	paused := true

	setRange := func(r caFrameRateRange) {
		lastRange = r
		if r == (caFrameRateRange{}) {
			events = append(events, "range:default")
		} else {
			events = append(events, "range:set")
		}
	}
	setPaused := func(p bool) {
		paused = p
		if p {
			events = append(events, "pause")
		} else {
			events = append(events, "unpause")
		}
	}

	// Setting explicit FPS while idle must not lock range or unpause link.
	l.setExplicitFPS(30, 120, setRange)
	if !paused || len(events) != 0 {
		t.Fatalf("idle SetFrameRate touched link: paused=%v events=%v", paused, events)
	}
	l.setExplicitFPS(0, 120, setRange)

	// Waking from idle must apply ProMotion range BEFORE unpausing.
	l.request(120, setRange, setPaused)
	if paused || !l.running {
		t.Fatalf("expected running link after request")
	}
	if want := (caFrameRateRange{Minimum: 80, Maximum: 120, Preferred: 120}); lastRange != want {
		t.Fatalf("active range = %+v, want %+v", lastRange, want)
	}
	if len(events) != 2 || events[0] != "range:set" || events[1] != "unpause" {
		t.Fatalf("expected [range:set unpause], got %v", events)
	}

	// Tick 1 draws; animation continues by requesting next frame (no redundant IPC).
	events = nil
	if !l.tick(setRange, setPaused) {
		t.Fatalf("tick 1 should draw")
	}
	l.request(120, setRange, setPaused)
	if len(events) != 0 {
		t.Fatalf("steady-state request emitted redundant calls: %v", events)
	}

	// Moving window from 120Hz to 60Hz monitor updates range dynamically.
	l.syncMaxFPS(60, setRange)
	if want := (caFrameRateRange{Minimum: 60, Maximum: 60, Preferred: 60}); lastRange != want {
		t.Fatalf("synced 60Hz range = %+v, want %+v", lastRange, want)
	}

	// Tick 2 draws, and frame is deferred waiting for drawable (due=false, deferred=true).
	events = nil
	if !l.tick(setRange, setPaused) {
		t.Fatalf("tick 2 should draw")
	}
	l.deferred = true
	if !l.tick(setRange, setPaused) {
		t.Fatalf("tick while deferred must keep link running")
	}
	if paused {
		t.Fatalf("link paused while deferred")
	}

	// Animation settles (due=false, deferred=false): VERY NEXT tick must reset
	// CAFrameRateRangeDefault AND pause link so idle wakeups = 0.
	l.deferred = false
	events = nil
	if l.tick(setRange, setPaused) {
		t.Fatalf("settled tick should pause instead of drawing")
	}
	if !paused || l.running {
		t.Fatalf("link failed to pause on settled tick: paused=%v running=%v", paused, l.running)
	}
	if lastRange != (caFrameRateRange{}) {
		t.Fatalf("idle range = %+v, want CAFrameRateRangeDefault", lastRange)
	}
	if len(events) != 2 || events[0] != "range:default" || events[1] != "pause" {
		t.Fatalf("expected [range:default pause], got %v", events)
	}
}
