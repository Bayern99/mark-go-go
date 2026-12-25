package plates

import (
	"errors"
	"io/fs"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestWorkspacePrefetchLoadsOnlySelectedThumbnail(t *testing.T) {
	space := portrait.DefaultSpace
	store := newFixtureStore(t)
	var decodes, notices int
	store.decode = func(data []byte) (*ui.Bitmap, error) {
		decodes++
		return ui.DecodeBitmap(data)
	}
	ready := func() { notices++ }

	store.PrefetchWorkspace("reading", space, false, WorkspaceImages{Title: true}, ready)
	store.loading.Wait()
	if decodes != 1 || notices != 1 || store.ThumbCount() != 1 || store.FullCount() != 0 {
		t.Fatalf("plain workspace decoded %d images, notified %d times, cached %d thumbs and %d full plates", decodes, notices, store.ThumbCount(), store.FullCount())
	}
	store.PrefetchWorkspace("reading", space, true, WorkspaceImages{Title: true}, ready)
	store.loading.Wait()
	store.PrefetchWorkspace("reading", space, false, WorkspaceImages{Title: true}, ready)
	store.loading.Wait()
	if decodes != 2 || notices != 2 || store.ThumbCount() != 2 || store.FullCount() != 0 {
		t.Fatalf("changing appearance decoded %d images, notified %d times and cached %d thumbs", decodes, notices, store.ThumbCount())
	}
	for _, dark := range []bool{false, true} {
		if _, ok := store.CachedThumb(space, dark); !ok {
			t.Fatalf("workspace thumbnail unavailable, dark=%v", dark)
		}
	}
}

func TestWorkspacePrefetchDropsObsoleteRequestsAndSharesThumbnails(t *testing.T) {
	store := newFixtureStore(t)
	oldSpace, currentSpace, canceledSpace, supersededSpace := portrait.Spaces[0], portrait.Spaces[1], portrait.Spaces[2], portrait.Spaces[3]
	started, release := make(chan struct{}), make(chan struct{})
	allowDecode := sync.OnceFunc(func() { close(release) })
	t.Cleanup(func() {
		allowDecode()
		store.loading.Wait()
	})
	var decodes atomic.Int32
	store.decode = func(data []byte) (*ui.Bitmap, error) {
		if decodes.Add(1) == 1 {
			close(started)
			<-release
		}
		return ui.DecodeBitmap(data)
	}
	finished := make(chan string, 8)
	notify := func(name string) func() { return func() { finished <- name } }
	closed := store.PrefetchWorkspace("reopened", oldSpace, false, WorkspaceImages{Title: true}, notify("closed"))
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("the first workspace decode did not start")
	}
	store.ReleaseWindow("reopened")
	store.PrefetchWorkspace("reopened", currentSpace, true, WorkspaceImages{Title: true}, notify("reopened"))
	store.PrefetchWorkspace("other", supersededSpace, false, WorkspaceImages{Title: true}, notify("old theme"))
	store.PrefetchWorkspace("other", currentSpace, true, WorkspaceImages{Title: true}, notify("superseded"))
	store.PrefetchWorkspace("other", currentSpace, true, WorkspaceImages{Title: true}, notify("other"))
	store.ReleaseWelcome("other")
	canceled := store.PrefetchWorkspace("canceled", canceledSpace, false, WorkspaceImages{Title: true}, notify("canceled"))
	store.CancelWorkspace("canceled")
	for _, load := range []*WorkspaceLoad{closed, canceled} {
		waitForArtwork(t, load.Done())
		if status := load.Status(); status.Phase != ArtworkCanceled {
			t.Fatalf("canceled workspace request = %+v", status)
		}
	}
	allowDecode()
	store.loading.Wait()
	close(finished)
	notices := make(map[string]int)
	for name := range finished {
		notices[name]++
	}
	if len(notices) != 2 || notices["reopened"] != 1 || notices["other"] != 1 {
		t.Fatalf("workspace notifications = %v", notices)
	}
	if got := decodes.Load(); got != 2 {
		t.Fatalf("decoded %d thumbnails, want one interrupted decode and one shared thumbnail", got)
	}
	if _, ok := store.CachedThumb(oldSpace, false); ok {
		t.Fatal("the closed window published an obsolete thumbnail")
	}
	if _, ok := store.CachedThumb(currentSpace, true); !ok || store.ThumbCount() != 1 {
		t.Fatal("the current theme did not leave exactly one shared thumbnail cached")
	}
}

func TestWorkspacePrefetchSharesWorkerWithGallery(t *testing.T) {
	store := newFixtureStore(t)
	space := portrait.Spaces[0]
	started, release := make(chan struct{}), make(chan struct{})
	allowDecode := sync.OnceFunc(func() { close(release) })
	t.Cleanup(func() {
		allowDecode()
		store.loading.Wait()
	})
	var decodes atomic.Int32
	store.decode = func(data []byte) (*ui.Bitmap, error) {
		if decodes.Add(1) == 1 {
			close(started)
			<-release
		}
		return ui.DecodeBitmap(data)
	}
	type completion struct {
		name    string
		decodes int32
	}
	finished := make(chan completion, 4)
	notify := func(name string) func() {
		return func() { finished <- completion{name: name, decodes: decodes.Load()} }
	}
	store.PrefetchThumbnails("gallery", false, notify("gallery"))
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("the first gallery decode did not start")
	}
	store.PrefetchWorkspace("reading", space, true, WorkspaceImages{Title: true}, notify("first workspace"))
	store.PrefetchWorkspace("another", portrait.Spaces[1], true, WorkspaceImages{Title: true}, notify("second workspace"))
	allowDecode()
	store.loading.Wait()
	close(finished)
	first, second, third := <-finished, <-finished, <-finished
	if first != (completion{"first workspace", 2}) || second != (completion{"second workspace", 4}) || third.name != "gallery" || len(finished) != 0 {
		t.Fatalf("completion order and decode counts = %+v, %+v, %+v", first, second, third)
	}
	if got := decodes.Load(); got != int32(len(portrait.Spaces)+2) {
		t.Fatalf("decoded %d images, want a full gallery and two workspace thumbnails", got)
	}
}

func TestWorkspaceRetainsItsOwnReliefUntilTheWindowPaints(t *testing.T) {
	store := NewFromResources("../../resources/plates")
	var pending []*WorkspaceLoad
	for i, space := range portrait.Spaces[:6] {
		pending = append(pending, store.PrefetchWorkspace(space.Name, space, i%2 != 0, WorkspaceImages{Relief: true}, nil))
	}
	store.loading.Wait()
	if store.ThumbCount() != 0 || store.FullCount() != 0 {
		t.Fatal("a sidebar-only request loaded a reading image")
	}
	seen := map[*ui.Bitmap]bool{}
	for i, load := range pending {
		title, sheet := load.Images()
		if title != nil || sheet == nil || seen[sheet] {
			t.Fatalf("workspace %d lost its relief or reused another theme after cache eviction", i)
		}
		seen[sheet] = true
	}
}

func TestArtworkCompletionAndRetry(t *testing.T) {
	type completion interface {
		Done() <-chan struct{}
		Status() ArtworkStatus
	}
	for _, tc := range []struct {
		name string
		load func(*Store, func()) completion
	}{
		{"workspace", func(s *Store, ready func()) completion {
			return s.PrefetchWorkspace("reader", portrait.DefaultSpace, false, WorkspaceImages{Title: true}, ready)
		}},
		{"gallery", func(s *Store, ready func()) completion {
			return s.PrefetchThumbnails("reader", false, ready)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newFixtureStore(t)
			var fail atomic.Bool
			fail.Store(true)
			read := store.decode
			decodeStarted := make(chan struct{})
			allow := make(chan struct{})
			allowDecode := sync.OnceFunc(func() { close(allow) })
			t.Cleanup(allowDecode)
			started := sync.OnceFunc(func() { close(decodeStarted) })
			store.decode = func(data []byte) (*ui.Bitmap, error) {
				started()
				<-allow
				if fail.Load() {
					return nil, fs.ErrInvalid
				}
				return read(data)
			}
			initial := tc.load(store, nil)
			waitForArtwork(t, decodeStarted)
			if status := initial.Status(); status.Phase != ArtworkLoading || status.Err != nil {
				t.Fatalf("blocked decode status = %+v", status)
			}
			if joined := tc.load(store, nil); joined != initial {
				t.Fatal("repeating the pending request started another decode")
			}
			allowDecode()
			waitForArtwork(t, initial.Done())
			if status := initial.Status(); status.Phase != ArtworkFailed || !errors.Is(status.Err, fs.ErrInvalid) {
				t.Fatalf("completed failure = %+v", status)
			}
			if _, cached := store.CachedThumb(portrait.DefaultSpace, false); cached {
				t.Fatal("failed thumbnail was cached as an image")
			}
			fail.Store(false)
			retry := tc.load(store, nil)
			waitForArtwork(t, retry.Done())
			if status := retry.Status(); retry == initial || status.Phase != ArtworkReady || status.Err != nil {
				t.Fatalf("retry completion = %+v", status)
			}
			if _, cached := store.CachedThumb(portrait.DefaultSpace, false); !cached {
				t.Fatal("retry did not cache the decoded image")
			}
		})
	}
}

func TestArtworkCallbacksCanStartARequestForTheSameWindow(t *testing.T) {
	const reader = "reader"
	for _, tc := range []struct {
		name  string
		start func(*Store, func())
	}{
		{"workspace", func(s *Store, ready func()) {
			s.PrefetchWorkspace(reader, portrait.DefaultSpace, false, WorkspaceImages{Title: true}, ready)
		}},
		{"gallery", func(s *Store, ready func()) {
			s.PrefetchThumbnails(reader, false, ready)
		}},
		{"cover", func(s *Store, ready func()) {
			s.TryPrefetch(reader, portrait.DefaultSpace, false, func(*ui.Bitmap, bool) { ready() }, nil)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newFixtureStore(t)
			callbackRan := make(chan struct{})
			tc.start(store, func() {
				store.ReleaseWindow(reader)
				store.PrefetchWorkspace(reader, portrait.DefaultSpace, true, WorkspaceImages{Title: true}, func() {
					close(callbackRan)
				})
			})
			waitForArtwork(t, callbackRan)
			if _, cached := store.CachedThumb(portrait.DefaultSpace, true); !cached {
				t.Fatal("request from inside the callback did not decode its own appearance")
			}
		})
	}
}

func waitForArtwork(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("image request did not finish")
	}
}

func TestWorkspacePrefetchDeduplicatesInFlightOpening(t *testing.T) {
	t.Run("thumbnails cached while opening decodes", func(t *testing.T) {
		f := newOpeningFixture(t)
		space := portrait.DefaultSpace
		if _, ok := f.store.Thumb(space, false); !ok {
			t.Fatal("missing fixture thumbnail")
		}
		var notices atomic.Int32
		first := f.store.PrefetchWorkspace("reader", space, false, openingImages(), nil)
		f.waitStarted(t)
		second := f.store.PrefetchWorkspace("reader", space, false, openingImages(), func() { notices.Add(1) })
		if second != first {
			t.Fatal("repeating a cached-thumbnail request created a new load")
		}
		if status := first.OpeningStatus(); status.Phase != ArtworkLoading {
			t.Fatalf("repeating the request changed the in-flight decode to %+v", status)
		}
		if title, _ := first.Images(); bitmapWidth(title) != openingThumbW {
			t.Fatal("reusing the load lost its ready thumbnail")
		}
		f.open()
		waitForArtwork(t, first.OpeningDone())
		f.store.Wait()
		if first.Opening() == nil || notices.Load() != 1 || f.fulls.Load() != 1 {
			t.Fatalf("opening=%v notices=%d full decodes=%d", first.Opening(), notices.Load(), f.fulls.Load())
		}
	})

	t.Run("opening only requests share their load", func(t *testing.T) {
		f := newOpeningFixture(t)
		images := WorkspaceImages{Opening: true}
		first := f.store.PrefetchWorkspace("reader", portrait.DefaultSpace, false, images, nil)
		f.waitStarted(t)
		second := f.store.PrefetchWorkspace("reader", portrait.DefaultSpace, false, images, nil)
		if second != first || first.OpeningStatus().Phase != ArtworkLoading {
			t.Fatalf("opening-only repeat load=%p want %p status=%+v", second, first, first.OpeningStatus())
		}
		f.open()
		waitForArtwork(t, first.OpeningDone())
		f.store.Wait()
		if first.Opening() == nil || f.fulls.Load() != 1 {
			t.Fatalf("opening-only repeat decoded %d full images", f.fulls.Load())
		}
	})

	t.Run("repeating does not reset queue order", func(t *testing.T) {
		f := newOpeningFixture(t)
		spaces := portrait.Spaces[:3]
		first := f.store.PrefetchWorkspace("first", spaces[0], false, WorkspaceImages{Opening: true}, nil)
		f.waitStarted(t)
		ready := make(chan string, 4)
		second := f.store.PrefetchWorkspace("second", spaces[1], false, WorkspaceImages{Opening: true}, func() { ready <- "second" })
		third := f.store.PrefetchWorkspace("third", spaces[2], false, WorkspaceImages{Opening: true}, func() { ready <- "third" })
		repeat := f.store.PrefetchWorkspace("second", spaces[1], false, WorkspaceImages{Opening: true}, func() { ready <- "second" })
		if repeat != second {
			t.Fatal("queued repeat replaced the waiting load")
		}
		for _, load := range []*WorkspaceLoad{first, second, third} {
			if status := load.OpeningStatus(); status.Phase != ArtworkLoading {
				t.Fatalf("queued request was disturbed: %+v", status)
			}
		}
		f.store.CancelWorkspace("first")
		f.open()
		for _, load := range []*WorkspaceLoad{repeat, third} {
			waitForArtwork(t, load.OpeningDone())
		}
		f.store.Wait()
		var order []string
		for range 2 {
			select {
			case name := <-ready:
				order = append(order, name)
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for opening callbacks")
			}
		}
		if len(order) != 2 || order[0] != "second" || order[1] != "third" || len(ready) != 0 {
			t.Fatalf("completion order after repeat = %v (extra %d)", order, len(ready))
		}
	})
}
