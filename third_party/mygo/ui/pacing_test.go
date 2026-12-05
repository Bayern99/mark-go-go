package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/transfer"
)

type stubPacedSurface struct {
	w, h, scale float64
	refreshHz   float64
	frameNow    func()
}

func (s *stubPacedSurface) Native() platform.SurfaceNative           { return platform.SurfaceNative{Layer: 1} }
func (s *stubPacedSurface) Size() (float64, float64, float64)        { return s.w, s.h, s.scale }
func (s *stubPacedSurface) RequestFrame()                            {}
func (s *stubPacedSurface) RefreshRate() float64                     { return s.refreshHz }
func (s *stubPacedSurface) PresentPixels([]byte, int, int, int)      {}
func (s *stubPacedSurface) SetCursor(platform.Cursor)                {}
func (s *stubPacedSurface) SetTextInput(platform.TextInputState)     {}
func (s *stubPacedSurface) UpdateAccessibility(*platform.AccessTree) {}
func (s *stubPacedSurface) StartDataDrag(platform.DragRequest)       {}
func (s *stubPacedSurface) CancelDataDrag()                          {}
func (s *stubPacedSurface) SetDropFormats([]transfer.Format)         {}
func (s *stubPacedSurface) NewWebView(*platform.WindowOptions, platform.WindowHandler) (platform.WebView, error) {
	return nil, nil
}
func (s *stubPacedSurface) PlaceWebViews([]platform.WebViewPlacement) {}
func (s *stubPacedSurface) FrameNow() {
	if s.frameNow != nil {
		s.frameNow()
	}
}

type stubPacedGPU struct {
	ready       bool
	wake        func()
	lastPacing  time.Duration
	pacingCalls []time.Duration
}

func (g *stubPacedGPU) Render(*scene.Scene) error { return nil }
func (g *stubPacedGPU) Release()                  {}
func (g *stubPacedGPU) SetFramePacing(d time.Duration) {
	g.lastPacing = d
	g.pacingCalls = append(g.pacingCalls, d)
}
func (g *stubPacedGPU) Ready(wake func()) bool {
	if g.ready {
		return true
	}
	g.wake = wake
	return false
}

func TestPresentationTimestampDrivesSpringAndFrameStats(t *testing.T) {
	origLog := frameLog
	origNewGPU := newGPU
	defer func() {
		frameLog = origLog
		newGPU = origNewGPU
	}()

	var logs []string
	frameLog = func(v ...any) {
		if len(v) > 0 {
			if s, ok := v[0].(string); ok {
				logs = append(logs, s)
			}
		}
	}

	gpuStub := &stubPacedGPU{ready: true}
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return gpuStub, nil }

	var queued []func()
	surf := &stubPacedSurface{w: 200, h: 120, scale: 2, refreshHz: 120}
	conn := &surface.Conn{
		Surface: surf,
		Post:    func(fn func()) { queued = append(queued, fn) },
	}
	surf.frameNow = func() {
		conn.Event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, FrameSource: "deferred"})
	}

	target := float32(0)
	var samples []float32
	var seenTimes []time.Time
	v := View(func(c *Context) {
		seenTimes = append(seenTimes, c.rt.c.now)
		val := Box(c.Key("anim")).Size(40, 40).Spring("x", target, SpringOptions{Duration: 200 * time.Millisecond, Bounce: 0})
		samples = append(samples, val)
	})
	v.AttachContent(conn)

	// Enable MYGO_FRAME_STATS=all behavior directly on this engine.
	// Find engine via windowHost by triggering initial frame first, or verify
	// default nil stats when unset.
	t0 := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	refresh := time.Second / 120

	// Frame 1: initialize channel at t0.
	conn.Event(platform.SurfaceEvent{
		Kind:          platform.SurfaceFrame,
		Paced:         true,
		PresentTime:   t0,
		FrameDuration: refresh,
		FrameSource:   "link",
	})
	if len(seenTimes) != 1 || !seenTimes[0].Equal(t0) {
		t.Fatalf("frame 1 time = %v, want %v", seenTimes, t0)
	}
	if gpuStub.lastPacing != refresh {
		t.Fatalf("frame 1 Metal pacing = %v, want %v", gpuStub.lastPacing, refresh)
	}

	// Enable stats on the engine to verify pacing log fields on subsequent frames.
	// Attach a second Content with MYGO_FRAME_STATS=all via t.Setenv.
	t.Setenv("MYGO_FRAME_STATS", "all")
	logs = nil
	samples = nil
	seenTimes = nil
	gpuStub.pacingCalls = nil
	v.AttachContent(conn)

	// Frame 1 at t0 (channel created at 0).
	conn.Event(platform.SurfaceEvent{
		Kind:          platform.SurfaceFrame,
		Paced:         true,
		PresentTime:   t0,
		FrameDuration: refresh,
		FrameSource:   "link",
	})
	// Start animation target=100 at t0 + refresh.
	target = 100
	t1 := t0.Add(refresh)
	conn.Event(platform.SurfaceEvent{
		Kind:          platform.SurfaceFrame,
		Paced:         true,
		PresentTime:   t1,
		FrameDuration: refresh,
		FrameSource:   "link",
	})
	// Advance exactly one 120Hz presentation tick to t2 = t1 + refresh.
	t2 := t1.Add(refresh)
	conn.Event(platform.SurfaceEvent{
		Kind:          platform.SurfaceFrame,
		Paced:         true,
		PresentTime:   t2,
		FrameDuration: refresh,
		FrameSource:   "link",
	})
	if len(seenTimes) < 3 || !seenTimes[2].Equal(t2) {
		t.Fatalf("frame 3 time = %v, want %v", seenTimes, t2)
	}
	wantPos := float32(100 * (SpringOptions{Duration: 200 * time.Millisecond, Bounce: 0}).Progress(refresh))
	if got := samples[len(samples)-1]; got < wantPos-0.05 || got > wantPos+0.05 {
		t.Fatalf("spring position after 1 targetTimestamp tick = %v, want ~%v", got, wantPos)
	}
	if len(logs) < 3 {
		t.Fatalf("expected >= 3 frameStats logs, got %d", len(logs))
	}
	lastLog := logs[len(logs)-1]
	for _, want := range []string{"pacing src=link", "dt=", "targetDt=8.3ms", "refresh=8.3ms"} {
		if !strings.Contains(lastLog, want) {
			t.Fatalf("frameStats log missing %q:\n%s", want, lastLog)
		}
	}

	// Deferred frame path: GPU busy on t3, newer tick t4 arrives while still busy,
	// then GPU becomes ready -> must animate at t4 and preserve refresh pacing.
	gpuStub.ready = false
	t3 := t2.Add(refresh)
	t4 := t3.Add(refresh)
	if !conn.Event(platform.SurfaceEvent{
		Kind:          platform.SurfaceFrame,
		Paced:         true,
		PresentTime:   t3,
		FrameDuration: refresh,
		FrameSource:   "link",
	}) {
		t.Fatalf("expected tick t3 to defer while GPU busy")
	}
	if !conn.Event(platform.SurfaceEvent{
		Kind:          platform.SurfaceFrame,
		Paced:         true,
		PresentTime:   t4,
		FrameDuration: refresh,
		FrameSource:   "link",
	}) {
		t.Fatalf("expected tick t4 to stay deferred while GPU busy")
	}
	gpuStub.ready = true
	queued = nil
	gpuStub.wake()
	if len(queued) != 1 {
		t.Fatalf("expected 1 queued displayReady callback, got %d", len(queued))
	}
	queued[0]()
	if !seenTimes[len(seenTimes)-1].Equal(t4) {
		t.Fatalf("deferred frame time = %v, want latest scanout %v", seenTimes[len(seenTimes)-1], t4)
	}
	if gpuStub.lastPacing != refresh {
		t.Fatalf("deferred frame Metal pacing = %v, want %v", gpuStub.lastPacing, refresh)
	}
	if !strings.Contains(logs[len(logs)-1], "pacing src=deferred") {
		t.Fatalf("deferred frameStats log missing src=deferred:\n%s", logs[len(logs)-1])
	}

	// Unpaced immediate updateLayer frame must pass 0 pacing duration to Metal.
	t5 := t4.Add(refresh)
	conn.Event(platform.SurfaceEvent{
		Kind:          platform.SurfaceFrame,
		Paced:         false,
		PresentTime:   t5,
		FrameDuration: refresh,
		FrameSource:   "updateLayer",
	})
	if gpuStub.lastPacing != 0 {
		t.Fatalf("unpaced updateLayer Metal pacing = %v, want 0", gpuStub.lastPacing)
	}
	if !strings.Contains(logs[len(logs)-1], "pacing src=updateLayer") {
		t.Fatalf("updateLayer frameStats log missing src=updateLayer:\n%s", logs[len(logs)-1])
	}
}
