package plates

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const (
	openingThumbW, openingThumbH = 8, 5
	openingFullW, openingFullH   = 32, 18
)

type openingFixture struct {
	store   *Store
	gate    chan struct{}
	gated   atomic.Bool
	started chan struct{}
	thumbs  atomic.Int32
	fulls   atomic.Int32
	broken  atomic.Int32
	active  atomic.Int32
	peak    atomic.Int32
	release func()
}

func encodeFixtureJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 11), B: 90, A: 255})
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func newOpeningFixture(t *testing.T) *openingFixture {
	t.Helper()
	thumb, full := encodeFixtureJPEG(t, openingThumbW, openingThumbH), encodeFixtureJPEG(t, openingFullW, openingFullH)
	files := make(fstest.MapFS)
	for _, space := range portrait.Spaces {
		for _, appearance := range []string{"light", "dark"} {
			files[space.PlateBase+"_"+appearance+".jpg"] = &fstest.MapFile{Data: bytes.Clone(full)}
			files[space.PlateBase+"_"+appearance+"_thumb.jpg"] = &fstest.MapFile{Data: bytes.Clone(thumb)}
		}
	}
	f := &openingFixture{store: New(files), gate: make(chan struct{}), started: make(chan struct{}, 64)}
	f.gated.Store(true)
	f.release = sync.OnceFunc(func() { close(f.gate) })
	t.Cleanup(func() {
		f.release()
		f.store.loading.Wait()
	})
	f.store.decode = func(data []byte) (*ui.Bitmap, error) {
		bitmap, err := ui.DecodeBitmap(data)
		if err != nil {
			f.broken.Add(1)
			return nil, err
		}
		if w, _ := bitmap.Size(); w == openingThumbW {
			f.thumbs.Add(1)
			return bitmap, nil
		}
		f.fulls.Add(1)
		if n := f.active.Add(1); n > f.peak.Load() {
			f.peak.Store(n)
		}
		defer f.active.Add(-1)
		f.started <- struct{}{}
		if f.gated.Load() {
			<-f.gate
		}
		return bitmap, nil
	}
	return f
}

func (f *openingFixture) breakFull(space portrait.Space, dark bool) {
	appearance := "light"
	if dark {
		appearance = "dark"
	}
	f.store.fsys.(fstest.MapFS)[space.PlateBase+"_"+appearance+".jpg"] = &fstest.MapFile{Data: []byte("damaged full JPEG")}
}

func (f *openingFixture) waitStarted(t *testing.T) {
	t.Helper()
	select {
	case <-f.started:
	case <-waitTimeout():
		t.Fatal("no high-resolution decode started")
	}
}

func (f *openingFixture) open() {
	f.gated.Store(false)
	f.release()
}

func openingImages() WorkspaceImages { return WorkspaceImages{Title: true, Opening: true} }

func bitmapWidth(b *ui.Bitmap) int {
	if b == nil {
		return 0
	}
	w, _ := b.Size()
	return w
}

func TestOpeningShowsTheThumbnailFirstAndUpgradesWithoutTheWelcomeCache(t *testing.T) {
	f := newOpeningFixture(t)
	var notices atomic.Int32
	load := f.store.PrefetchWorkspace("reader", portrait.DefaultSpace, false, openingImages(), func() { notices.Add(1) })
	waitForArtwork(t, load.Done())
	f.waitStarted(t)
	title, _ := load.Images()
	if bitmapWidth(title) != openingThumbW || load.Opening() != nil || load.OpeningStatus().Phase != ArtworkLoading {
		t.Fatalf("before the full decode: title width %d, opening %v, status %+v", bitmapWidth(title), load.Opening(), load.OpeningStatus())
	}
	f.open()
	waitForArtwork(t, load.OpeningDone())
	f.store.loading.Wait()
	if bitmapWidth(load.Opening()) != openingFullW || load.OpeningStatus().Phase != ArtworkReady {
		t.Fatalf("after the full decode: opening width %d, status %+v", bitmapWidth(load.Opening()), load.OpeningStatus())
	}
	if title, _ := load.Images(); bitmapWidth(title) != openingThumbW {
		t.Fatal("the upgrade replaced the thumbnail that landing and gallery use")
	}
	if notices.Load() != 2 || f.store.FullCount() != 0 || f.store.ReservedFullCount() != 0 || f.store.OpeningCount() != 1 || f.store.ThumbCount() != 1 {
		t.Fatalf("notices=%d welcome fulls=%d reserved=%d openings=%d thumbs=%d",
			notices.Load(), f.store.FullCount(), f.store.ReservedFullCount(), f.store.OpeningCount(), f.store.ThumbCount())
	}
}

func TestOpeningIsNotDecodedForTitleOrSidebarOnlyRequests(t *testing.T) {
	f := newOpeningFixture(t)
	f.open()
	for i, images := range []WorkspaceImages{{Title: true}, {Relief: true}, {Title: true, Relief: true}} {
		load := f.store.PrefetchWorkspace("landing", portrait.Spaces[i], false, images, nil)
		f.store.loading.Wait()
		if load.Opening() != nil || load.OpeningStatus().Phase != ArtworkCanceled {
			t.Fatalf("%+v produced opening art %v, status %+v", images, load.Opening(), load.OpeningStatus())
		}
	}
	if f.fulls.Load() != 0 || f.store.OpeningCount() != 0 {
		t.Fatalf("title and sidebar requests decoded %d full images", f.fulls.Load())
	}
}

func TestOpeningSharesOneDecodeAndReusesWarmArt(t *testing.T) {
	f := newOpeningFixture(t)
	first := f.store.PrefetchWorkspace("one", portrait.DefaultSpace, false, openingImages(), nil)
	f.waitStarted(t)
	second := f.store.PrefetchWorkspace("two", portrait.DefaultSpace, false, openingImages(), nil)
	f.open()
	waitForArtwork(t, first.OpeningDone())
	waitForArtwork(t, second.OpeningDone())
	f.store.loading.Wait()
	if first.Opening() == nil || first.Opening() != second.Opening() || f.fulls.Load() != 1 {
		t.Fatalf("two windows on one theme decoded %d full images", f.fulls.Load())
	}
	f.store.CancelWorkspace("one")
	again := f.store.PrefetchWorkspace("one", portrait.DefaultSpace, false, openingImages(), nil)
	f.store.loading.Wait()
	if again.Opening() != first.Opening() || again.OpeningStatus().Phase != ArtworkReady || f.fulls.Load() != 1 {
		t.Fatalf("warm re-request decoded %d full images, status %+v", f.fulls.Load(), again.OpeningStatus())
	}
}

func TestOpeningKeepsTwoDecodedImagesAndOneDecodeInFlight(t *testing.T) {
	f := newOpeningFixture(t)
	a := f.store.PrefetchWorkspace("a", portrait.Spaces[0], false, openingImages(), nil)
	f.waitStarted(t)
	b := f.store.PrefetchWorkspace("b", portrait.Spaces[1], false, openingImages(), nil)
	c := f.store.PrefetchWorkspace("c", portrait.Spaces[2], true, openingImages(), nil)
	f.open()
	waitForArtwork(t, a.OpeningDone())
	waitForArtwork(t, b.OpeningDone())
	f.store.loading.Wait()
	if f.peak.Load() != 1 {
		t.Fatalf("%d high-resolution decodes ran at once", f.peak.Load())
	}
	if c.Opening() != nil || c.OpeningStatus().Phase != ArtworkLoading || f.store.OpeningCount() != 2 || f.fulls.Load() != 2 {
		t.Fatalf("third window: opening %v status %+v, cached %d, decoded %d", c.Opening(), c.OpeningStatus(), f.store.OpeningCount(), f.fulls.Load())
	}
	if title, _ := c.Images(); bitmapWidth(title) != openingThumbW {
		t.Fatal("the window over budget lost its thumbnail fallback")
	}
	f.store.ReleaseWindow("a")
	waitForArtwork(t, c.OpeningDone())
	f.store.loading.Wait()
	if bitmapWidth(c.Opening()) != openingFullW || f.store.OpeningCount() != 2 || b.Opening() == nil {
		t.Fatalf("after a window closed: third opening %v, cached %d", c.Opening(), f.store.OpeningCount())
	}
	if _, cached := f.store.openings[keyFor(portrait.Spaces[0], false)]; cached {
		t.Fatal("the closed window's image stayed cached over budget")
	}
}

func TestOpeningDropsObsoleteRequestsAcrossThemesAndWindows(t *testing.T) {
	f := newOpeningFixture(t)
	a, b := portrait.Spaces[0], portrait.Spaces[1]
	first := f.store.PrefetchWorkspace("reader", a, false, openingImages(), nil)
	f.waitStarted(t)
	other := f.store.PrefetchWorkspace("reader", b, false, openingImages(), nil)
	dark := f.store.PrefetchWorkspace("reader", a, true, openingImages(), nil)
	back := f.store.PrefetchWorkspace("reader", a, false, openingImages(), nil)
	for _, load := range []*WorkspaceLoad{first, other, dark} {
		waitForArtwork(t, load.OpeningDone())
		if load.OpeningStatus().Phase != ArtworkCanceled {
			t.Fatalf("superseded request status %+v", load.OpeningStatus())
		}
	}
	f.open()
	waitForArtwork(t, back.OpeningDone())
	f.store.loading.Wait()
	for _, load := range []*WorkspaceLoad{first, other, dark} {
		if load.Opening() != nil {
			t.Fatal("an obsolete request received a high-resolution image")
		}
	}
	if back.Opening() == nil || f.fulls.Load() != 1 {
		t.Fatalf("A→B→A decoded %d images and the current request has %v", f.fulls.Load(), back.Opening())
	}
	closed := f.store.PrefetchWorkspace("closing", b, true, openingImages(), nil)
	f.store.ReleaseWindow("closing")
	waitForArtwork(t, closed.OpeningDone())
	f.store.loading.Wait()
	if closed.Opening() != nil || closed.OpeningStatus().Phase != ArtworkCanceled {
		t.Fatalf("closed window request %+v", closed.OpeningStatus())
	}
}

func TestOpeningFailureKeepsTheThumbnailAndRetriesOnlyOnANewRequest(t *testing.T) {
	f := newOpeningFixture(t)
	f.open()
	f.breakFull(portrait.DefaultSpace, false)
	load := f.store.PrefetchWorkspace("reader", portrait.DefaultSpace, false, openingImages(), nil)
	waitForArtwork(t, load.Done())
	waitForArtwork(t, load.OpeningDone())
	f.store.loading.Wait()
	status := load.OpeningStatus()
	if status.Phase != ArtworkFailed || status.Err == nil || !strings.Contains(status.Err.Error(), "decode") {
		t.Fatalf("corrupt full image status %+v", status)
	}
	if title, _ := load.Images(); bitmapWidth(title) != openingThumbW || load.Opening() != nil {
		t.Fatal("failure lost the same-theme thumbnail")
	}
	for range 60 {
		f.store.PrefetchWorkspace("other", portrait.Spaces[1], true, WorkspaceImages{Title: true}, nil)
		f.store.CancelWorkspace("other")
	}
	f.store.loading.Wait()
	if f.broken.Load() != 1 || f.store.OpeningCount() != 0 || load.OpeningStatus().Phase != ArtworkFailed {
		t.Fatalf("failed image was decoded %d times and cached %d times", f.broken.Load(), f.store.OpeningCount())
	}
	f.store.fsys.(fstest.MapFS)[portrait.DefaultSpace.PlateBase+"_light.jpg"] = &fstest.MapFile{Data: encodeFixtureJPEG(t, openingFullW, openingFullH)}
	f.store.CancelWorkspace("reader")
	retry := f.store.PrefetchWorkspace("reader", portrait.DefaultSpace, false, openingImages(), nil)
	waitForArtwork(t, retry.OpeningDone())
	if retry.OpeningStatus().Phase != ArtworkReady || bitmapWidth(retry.Opening()) != openingFullW {
		t.Fatalf("explicit retry status %+v", retry.OpeningStatus())
	}
}

func TestOpeningMissingFullImageFailsSoftly(t *testing.T) {
	f := newOpeningFixture(t)
	f.open()
	delete(f.store.fsys.(fstest.MapFS), portrait.DefaultSpace.PlateBase+"_dark.jpg")
	load := f.store.PrefetchWorkspace("reader", portrait.DefaultSpace, true, openingImages(), nil)
	waitForArtwork(t, load.Done())
	waitForArtwork(t, load.OpeningDone())
	if status := load.OpeningStatus(); status.Phase != ArtworkFailed || !errors.Is(status.Err, fs.ErrNotExist) {
		t.Fatalf("missing full image status %+v", status)
	}
	if title, _ := load.Images(); bitmapWidth(title) != openingThumbW {
		t.Fatal("missing full image lost the thumbnail")
	}
}

func TestOpeningCallbackCanRequestAgainForTheSameWindow(t *testing.T) {
	f := newOpeningFixture(t)
	f.open()
	f.store.PrefetchWorkspace("thumbs", portrait.DefaultSpace, false, WorkspaceImages{Title: true}, nil)
	f.store.loading.Wait()
	ran := make(chan *WorkspaceLoad, 1)
	var once sync.Once
	f.store.PrefetchWorkspace("reader", portrait.DefaultSpace, false, openingImages(), func() {
		once.Do(func() {
			ran <- f.store.PrefetchWorkspace("reader", portrait.DefaultSpace, true, openingImages(), nil)
		})
	})
	var next *WorkspaceLoad
	select {
	case next = <-ran:
	case <-waitTimeout():
		t.Fatal("the high-resolution callback did not run")
	}
	waitForArtwork(t, next.OpeningDone())
	if next.Opening() == nil {
		t.Fatal("the request made from inside the callback did not load")
	}
}

func waitTimeout() <-chan time.Time { return time.After(2 * time.Second) }
