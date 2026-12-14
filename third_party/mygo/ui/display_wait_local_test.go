package ui

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
)

type pacedSurface struct {
	platform.Surface
	h                  *windowHost
	pixels, now, asked int
	hidden             bool
}

func (s *pacedSurface) Native() platform.SurfaceNative           { return platform.SurfaceNative{HWND: 1} }
func (s *pacedSurface) Size() (float64, float64, float64)        { return 200, 100, 1 }
func (s *pacedSurface) RequestFrame()                            { s.asked++ }
func (s *pacedSurface) RefreshRate() float64                     { return 60 }
func (s *pacedSurface) PresentPixels([]byte, int, int, int)      { s.pixels++ }
func (s *pacedSurface) SetCursor(platform.Cursor)                {}
func (s *pacedSurface) SetTextInput(platform.TextInputState)     {}
func (s *pacedSurface) UpdateAccessibility(*platform.AccessTree) {}
func (s *pacedSurface) SetFrameRate(float64)                     {}
func (s *pacedSurface) Occluded() bool                           { return s.hidden }

func (s *pacedSurface) FrameNow() {
	s.now++
	s.h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
}

func pacedHost(t *testing.T, s platform.Surface, view func()) (h *windowHost, frame, paced func()) {
	t.Setenv("MYGO_GPU", "0")
	saved := prepareGPU
	prepareGPU = nil
	t.Cleanup(func() { prepareGPU = saved })
	h = &windowHost{conn: &surface.Conn{Surface: s}}
	h.e = newEngine(h)
	if view == nil {
		view = func() { Text("Hello") }
	}
	h.view = view
	draw := func(paced bool) func() {
		return func() {
			if !h.detached && h.e.root != 0 {
				h.e.markAll(dirtyPaint)
			}
			h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: paced})
		}
	}
	return h, draw(false), draw(true)
}

type waitingGPU struct {
	ready, fail bool
	wake        func()
	frames      int
}

func (g *waitingGPU) Render(*scene.Scene) error {
	if g.fail {
		return errors.New("the device was removed")
	}
	g.frames++
	return nil
}

func (g *waitingGPU) Release() {}

func (g *waitingGPU) Ready(wake func()) bool {
	if g.ready {
		return true
	}
	g.wake = wake
	return false
}

// TestPacedFrameWaitsForTheDisplay mirrors upstream ui/display_wait_test.go,
// adjusted for our ProMotion displaywait.go patch: when a newer refresh arrives
// while a paced frame waits for a drawable, wait.at advances to the latest
// refresh time so animations advance to the upcoming scanout instead of a
// stale past tick.
func TestPacedFrameWaitsForTheDisplay(t *testing.T) {
	var gpus []*waitingGPU
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) {
		g := &waitingGPU{ready: true}
		gpus = append(gpus, g)
		return g, nil
	}
	t.Cleanup(func() { newGPU = newGPURenderer })
	s := &pacedSurface{}
	h, frame, paced := pacedHost(t, s, nil)
	t.Setenv("MYGO_GPU", "")
	s.h = h
	var posted []func()
	h.conn.Post = func(fn func()) { posted = append(posted, fn) }
	runPosted := func() {
		fns := posted
		posted = nil
		for _, fn := range fns {
			fn()
		}
	}
	frame()
	g := gpus[0]
	paced()
	if g.frames != 2 {
		t.Fatalf("a paced frame the renderer is ready for: %d frames, want 2", g.frames)
	}

	// Not ready: the frame waits.
	g.ready = false
	paced()
	if g.frames != 2 || g.wake == nil || h.wait == nil || !h.wait.waiting {
		t.Fatalf("waiting: %d frames, wake %v", g.frames, g.wake != nil)
	}
	// The renderer wakes the window through the main thread, which draws
	// the frame at once.
	g.ready = true
	g.wake()
	if g.frames != 2 || len(posted) != 1 {
		t.Fatalf("woken off the main thread: %d frames, %d posted", g.frames, len(posted))
	}
	h.e.markAll(dirtyPaint)
	runPosted()
	if g.frames != 3 || s.now != 1 || h.wait.waiting {
		t.Fatalf("woken: %d frames, %d drawn at once, waiting %v", g.frames, s.now, h.wait.waiting)
	}

	// Refreshes passing while a frame waits advance the target scanout time
	// to the latest refresh so the frame animates to the upcoming scanout
	// rather than a stale past tick.
	g.ready = false
	firstTick := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	secondTick := firstTick.Add(time.Second / 120)
	h.e.markAll(dirtyPaint)
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: true, PresentTime: firstTick, FrameDuration: time.Second / 120})
	asked := h.wait.at
	if !asked.Equal(firstTick) {
		t.Fatalf("first waiting time = %v, want %v", asked, firstTick)
	}
	h.e.markAll(dirtyPaint)
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: true, PresentTime: secondTick, FrameDuration: time.Second / 120})
	if !h.wait.at.Equal(secondTick) {
		t.Fatalf("a later refresh did not advance the waiting frame time: got %v, want %v", h.wait.at, secondTick)
	}
	g.ready = true
	g.wake()
	h.e.markAll(dirtyPaint)
	runPosted()
	if g.frames != 4 || s.now != 2 || h.wait.waiting || !h.e.now.Equal(secondTick) {
		t.Fatalf("waited across refreshes: %d frames, %d drawn at once, waiting %v, frame time %v (latest %v)", g.frames, s.now, h.wait.waiting, h.e.now, secondTick)
	}

	// A frame the surface draws for another reason, as a resize's, draws
	// the waiting one: a wake after it draws nothing more.
	g.ready = false
	g.wake = nil
	paced()
	frame()
	if g.frames != 5 || h.wait.waiting {
		t.Fatalf("drawn meanwhile: %d frames, waiting %v", g.frames, h.wait.waiting)
	}
	g.wake()
	runPosted()
	if g.frames != 5 || s.now != 2 {
		t.Fatalf("a late wake: %d frames, %d drawn at once", g.frames, s.now)
	}

	// A renderer let go while a frame waits for it never wakes the window:
	// the next paced frame asks the renderer taking its place.
	paced()
	if !h.wait.waiting {
		t.Fatal("not waiting")
	}
	g.fail = true
	frame()
	h.retryAt = time.Now().Add(-time.Second)
	frame()
	if len(gpus) != 2 || h.gpu != gpus[1] || h.wait.waiting {
		t.Fatalf("after a failure: %d renderers, waiting %v", len(gpus), h.wait.waiting)
	}
	gpus[1].ready = false
	paced()
	if !h.wait.waiting || h.wait.on != gpus[1] {
		t.Fatal("the paced frame did not wait for the new renderer")
	}
	h.gpu = &waitingGPU{ready: true}
	paced()
	if h.wait.waiting {
		t.Fatal("a paced frame still waits for a renderer let go")
	}
}
