package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/pacing"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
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

func TestPresentationTimestampDrivesSpringAndMetalPacing(t *testing.T) {
	origNewGPU := newGPU
	origPrepareGPU := prepareGPU
	origUncapped := pacing.Uncapped
	defer func() {
		newGPU = origNewGPU
		prepareGPU = origPrepareGPU
		pacing.Uncapped = origUncapped
	}()

	t.Setenv("MYGO_GPU", "")
	pacing.Uncapped = false
	prepareGPU = nil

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

	refresh := time.Second / 120
	t0 := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	target := NewSignal[float32](0)
	var samples []float32
	var seenTimes []time.Time
	var anim *Animated
	var box Element
	v := View(func() {
		anim = Spring(target.Get, SpringOptions{Duration: 200 * time.Millisecond, Bounce: 0})
		box = Box().Style(style.Size(40, 40)).Draw(func(p *Painter, r Rect) {
			seenTimes = append(seenTimes, p.Now())
			samples = append(samples, anim.Peek())
		})
		Effect(func() {
			_ = anim.Get()
			box.Repaint()
		})
	})
	v.AttachContent(conn)
	defer conn.Detach()

	// Frame 1: initialize at t0.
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

	// Start animation target=100 at t1 = t0 + refresh.
	t1 := t0.Add(refresh)
	target.Set(100)
	anim.tr.at = t1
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
	if len(seenTimes) < 2 || !seenTimes[len(seenTimes)-1].Equal(t2) {
		t.Fatalf("frame 3 time = %v, want %v", seenTimes, t2)
	}
	wantPos := float32(100 * (SpringOptions{Duration: 200 * time.Millisecond, Bounce: 0}).Progress(refresh))
	if got := samples[len(samples)-1]; got < wantPos-0.05 || got > wantPos+0.05 {
		t.Fatalf("spring position after 1 targetTimestamp tick = %v, want ~%v", got, wantPos)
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
}
