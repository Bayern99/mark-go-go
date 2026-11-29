package plates

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestResourcesContainAll64DecodablePlates(t *testing.T) {
	if len(portrait.Spaces) != 16 {
		t.Fatalf("portrait.Spaces has %d entries, want 16", len(portrait.Spaces))
	}
	dir := os.DirFS(filepath.Join("..", "..", "resources", "plates"))
	entries, err := fs.ReadDir(dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 64 {
		t.Fatalf("resources/plates has %d entries, want 64", len(entries))
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			t.Fatalf("unexpected directory in resources/plates: %s", entry.Name())
		}
		seen[entry.Name()] = true
	}

	for _, space := range portrait.Spaces {
		if space.PlateBase == "" {
			t.Fatalf("%s has no plate base", space.Name)
		}
		for _, dark := range []bool{false, true} {
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			for _, thumb := range []bool{false, true} {
				name := fmt.Sprintf("%s_%s", space.PlateBase, appearance)
				width, height := 1672, 941
				if space.Name == "DingFire" {
					width, height = 1536, 864
				}
				if thumb {
					name += "_thumb"
					width, height = 640, 360
				}
				name += ".jpg"
				if !seen[name] {
					t.Errorf("missing expected resource %s", name)
					continue
				}
				delete(seen, name)
				assertJPEG(t, dir, name, width, height)
			}
		}
	}
	for name := range seen {
		t.Errorf("unexpected resource %s", name)
	}
}

func assertJPEG(t *testing.T, fsys fs.FS, name string, width, height int) {
	t.Helper()
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Errorf("read %s: %v", name, err)
		return
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Errorf("Go JPEG decoder rejects %s: %v", name, err)
		return
	}
	if config.Width != width || config.Height != height {
		t.Errorf("%s is %dx%d, want %dx%d", name, config.Width, config.Height, width, height)
	}
	// 1672x941 is the nearest integral-pixel representation of 16:9 at
	// that width; DingFire and the thumbnails are exactly 16:9.
	if height != (width*9+8)/16 {
		t.Errorf("%s has non-16:9 dimensions %dx%d", name, width, height)
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		t.Errorf("MyGo decoder rejects %s: %v", name, err)
		return
	}
	w, h := bitmap.Size()
	if w != width || h != height {
		t.Errorf("MyGo reports %s as %dx%d, want %dx%d", name, w, h, width, height)
	}
	bitmap.ReleasePixels()
}

func TestMissingAndCorruptPlatesFailSafely(t *testing.T) {
	space := portrait.Spaces[0]
	base := space.PlateBase
	store := New(fstest.MapFS{
		base + "_light.jpg":       {Data: []byte("damaged full JPEG")},
		base + "_light_thumb.jpg": {Data: []byte("damaged thumbnail JPEG")},
	})
	if bitmap, ok := store.Thumb(space, true); ok || bitmap != nil {
		t.Fatalf("missing thumbnail returned (%v, %v), want (nil, false)", bitmap, ok)
	}
	if bitmap, ok := store.Full("win", space, true); ok || bitmap != nil {
		t.Fatalf("missing full plate returned (%v, %v), want (nil, false)", bitmap, ok)
	}
	if bitmap, ok := store.Thumb(space, false); ok || bitmap != nil {
		t.Fatalf("corrupt thumbnail returned (%v, %v), want (nil, false)", bitmap, ok)
	}
	if bitmap, ok := store.Full("win", space, false); ok || bitmap != nil {
		t.Fatalf("corrupt full plate returned (%v, %v), want (nil, false)", bitmap, ok)
	}
	if store.ThumbCount() != 0 || store.FullCount() != 0 {
		t.Fatalf("failed decodes populated caches: thumbs=%d fulls=%d", store.ThumbCount(), store.FullCount())
	}

	callback := make(chan struct {
		bitmap *ui.Bitmap
		ok     bool
	}, 1)
	store.Prefetch("win", space, false, func(bitmap *ui.Bitmap, ok bool) {
		callback <- struct {
			bitmap *ui.Bitmap
			ok     bool
		}{bitmap, ok}
	})
	store.loading.Wait()
	result := <-callback
	if result.ok || result.bitmap != nil {
		t.Fatalf("corrupt prefetch returned (%v, %v), want (nil, false)", result.bitmap, result.ok)
	}
}

func TestThumbnailLRUBudget(t *testing.T) {
	store := newFixtureStore(t)
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			if bitmap, ok := store.Thumb(space, dark); !ok || bitmap == nil {
				t.Fatalf("Thumb(%s, dark=%v) failed", space.Name, dark)
			}
			if count := store.ThumbCount(); count > thumbLimit {
				t.Fatalf("ThumbCount=%d after %s dark=%v, limit=%d", count, space.Name, dark, thumbLimit)
			}
		}
	}
	if count := store.ThumbCount(); count != thumbLimit {
		t.Fatalf("ThumbCount=%d after requesting all appearances, want %d", count, thumbLimit)
	}
	// Cache hits and another appearance may reorder or replace entries, but
	// neither can grow the cache beyond the fixed decoded-bitmap budget.
	for _, space := range portrait.Spaces {
		store.Thumb(space, true)
		if count := store.ThumbCount(); count > thumbLimit {
			t.Fatalf("ThumbCount=%d after repeated requests, limit=%d", count, thumbLimit)
		}
	}
}

func TestCachedFullNeverDecodesOnAMiss(t *testing.T) {
	store := newFixtureStore(t)
	space := portrait.DefaultSpace
	if bitmap, ok := store.CachedFull("win", space, false); ok || bitmap != nil {
		t.Fatalf("empty cache returned (%v, %v), want (nil, false)", bitmap, ok)
	}
	if store.FullCount() != 0 {
		t.Fatal("a cache miss populated the full-size cache")
	}
	loaded, ok := store.Full("win", space, false)
	if !ok {
		t.Fatal("failed to load fixture")
	}
	if cached, ok := store.CachedFull("win", space, false); !ok || cached != loaded {
		t.Fatalf("cache hit = (%p, %v), want the loaded bitmap %p", cached, ok, loaded)
	}
}

func TestFullBitmapWindowAndProcessBudgets(t *testing.T) {
	store := newFixtureStore(t)
	windows := []string{"winA", "winB", "winC"}
	for round := 0; round < 4; round++ {
		for i, windowID := range windows {
			space := portrait.Spaces[(round*len(windows)+i)%len(portrait.Spaces)]
			dark := round%2 == 1
			if bitmap, ok := store.Full(windowID, space, dark); !ok || bitmap == nil {
				t.Fatalf("Full(%s, %s, dark=%v) failed", windowID, space.Name, dark)
			}
			if count := store.WindowFullCount(windowID); count > windowFullLimit {
				t.Fatalf("WindowFullCount(%s)=%d, limit=%d", windowID, count, windowFullLimit)
			}
			if count := store.FullCount(); count > processFullLimit {
				t.Fatalf("FullCount=%d, limit=%d", count, processFullLimit)
			}
		}
	}
	if count := store.FullCount(); count != processFullLimit {
		t.Fatalf("FullCount=%d after multi-window pressure, want %d", count, processFullLimit)
	}
	for _, windowID := range windows {
		if count := store.WindowFullCount(windowID); count > windowFullLimit {
			t.Fatalf("WindowFullCount(%s)=%d, limit=%d", windowID, count, windowFullLimit)
		}
	}

	// Releasing displayed pixels does not release the bitmap's cache slot.
	for _, windowID := range windows {
		for _, space := range portrait.Spaces {
			store.ReleaseDisplayed(windowID, keyFor(space, false))
		}
		if store.WindowFullCount(windowID) > windowFullLimit {
			t.Fatalf("ReleaseDisplayed changed %s beyond its budget", windowID)
		}
	}
	store.ReleaseWindow("winA")
	if count := store.WindowFullCount("winA"); count != 0 {
		t.Fatalf("WindowFullCount(winA)=%d after ReleaseWindow, want 0", count)
	}
	store.ReleaseWindow("winB")
	store.ReleaseWindow("winC")
	if count := store.FullCount(); count != 0 {
		t.Fatalf("FullCount=%d after releasing every window, want 0", count)
	}
}

func TestPrefetchDiscardsOutOfOrderGeneration(t *testing.T) {
	oldSpace, newSpace := portrait.Spaces[0], portrait.Spaces[1]
	store := New(fstest.MapFS{
		oldSpace.PlateBase + "_light.jpg": {Data: []byte("old")},
		newSpace.PlateBase + "_light.jpg": {Data: []byte("new")},
	})
	started := make(chan string, 2)
	releaseOld := make(chan struct{})
	oldBitmap := ui.NewBitmap(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	newBitmap := ui.NewBitmap(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	store.decode = func(data []byte) (*ui.Bitmap, error) {
		switch string(data) {
		case "old":
			started <- "old"
			<-releaseOld
			return oldBitmap, nil
		case "new":
			started <- "new"
			return newBitmap, nil
		default:
			return nil, fmt.Errorf("unexpected fixture %q", data)
		}
	}
	type result struct {
		name   string
		bitmap *ui.Bitmap
		ok     bool
	}
	callbacks := make(chan result, 2)
	oldGeneration := store.Prefetch("win", oldSpace, false, func(bitmap *ui.Bitmap, ok bool) {
		callbacks <- result{name: "old", bitmap: bitmap, ok: ok}
	})
	if start := <-started; start != "old" {
		t.Fatalf("first decode=%q, want old", start)
	}
	newGeneration := store.Prefetch("win", newSpace, false, func(bitmap *ui.Bitmap, ok bool) {
		callbacks <- result{name: "new", bitmap: bitmap, ok: ok}
	})
	if newGeneration <= oldGeneration {
		t.Fatalf("generations did not advance: old=%d new=%d", oldGeneration, newGeneration)
	}
	if start := <-started; start != "new" {
		t.Fatalf("second decode=%q, want new", start)
	}
	current := <-callbacks
	if current.name != "new" || !current.ok || current.bitmap != newBitmap {
		t.Fatalf("current callback=%+v, want the new bitmap", current)
	}

	// Let the older decoder finish last. Waiting for both loader goroutines,
	// rather than sleeping, makes the absence of a stale callback deterministic.
	close(releaseOld)
	store.loading.Wait()
	select {
	case stale := <-callbacks:
		t.Fatalf("stale callback was delivered: %+v", stale)
	default:
	}
	if bitmap, ok := store.Full("win", newSpace, false); !ok || bitmap != newBitmap {
		t.Fatalf("new target was not retained: bitmap=%p ok=%v, want %p", bitmap, ok, newBitmap)
	}
	if count := store.FullCount(); count != 1 {
		t.Fatalf("FullCount=%d after stale completion, want only the new target", count)
	}
}

func TestCachedFullHitCancelsInFlightPrefetch(t *testing.T) {
	spaceA, spaceB := portrait.Spaces[0], portrait.Spaces[1]
	store := New(fstest.MapFS{
		spaceA.PlateBase + "_light.jpg": {Data: []byte("a")},
		spaceB.PlateBase + "_light.jpg": {Data: []byte("b")},
	})
	startedB := make(chan struct{}, 1)
	releaseB := make(chan struct{})
	bitmapA := ui.NewBitmap(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	bitmapB := ui.NewBitmap(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	store.decode = func(data []byte) (*ui.Bitmap, error) {
		switch string(data) {
		case "a":
			return bitmapA, nil
		case "b":
			startedB <- struct{}{}
			<-releaseB
			return bitmapB, nil
		default:
			return nil, fmt.Errorf("unexpected fixture %q", data)
		}
	}
	if got, ok := store.Full("win", spaceA, false); !ok || got != bitmapA {
		t.Fatalf("Full(A) = (%p, %v), want %p", got, ok, bitmapA)
	}
	callbacks := make(chan bool, 1)
	store.Prefetch("win", spaceB, false, func(_ *ui.Bitmap, ok bool) {
		callbacks <- ok
	})
	<-startedB

	// Switching back to cached A before B completes must supersede B.
	if got, ok := store.CachedFull("win", spaceA, false); !ok || got != bitmapA {
		t.Fatalf("CachedFull(A) = (%p, %v), want %p", got, ok, bitmapA)
	}
	close(releaseB)
	store.loading.Wait()
	select {
	case ok := <-callbacks:
		t.Fatalf("superseded prefetch B invoked callback (ok=%v)", ok)
	default:
	}
	if store.FullCount() != 1 || store.WindowFullCount("win") != 1 {
		t.Fatalf("counts after A->B->A = full %d window %d, want 1 and 1", store.FullCount(), store.WindowFullCount("win"))
	}
	if got, ok := store.CachedFull("win", spaceB, false); ok || got != nil {
		t.Fatalf("superseded B entered cache: (%p, %v)", got, ok)
	}
}

func TestPinnedFullBudgetRefusesFifthWindowReservesAtomicallyAndWakesWaiters(t *testing.T) {
	store := newFixtureStore(t)
	windows := []string{"w1", "w2", "w3", "w4"}
	for i, win := range windows {
		space := portrait.Spaces[i]
		if bitmap, ok := store.Full(win, space, false); !ok || bitmap == nil {
			t.Fatalf("Full(%s) failed", win)
		}
		store.SetWindowActive(win, keyFor(space, false))
	}
	if store.FullCount() != processFullLimit || store.ReservedFullCount() != 0 {
		t.Fatalf("counts = full %d reserved %d, want 4 and 0", store.FullCount(), store.ReservedFullCount())
	}

	// A 5th welcome window cannot evict any of the 4 pinned windows or exceed 4.
	if bitmap, ok := store.Full("w5", portrait.Spaces[4], false); ok || bitmap != nil {
		t.Fatalf("5th window bypassed pinned budget: (%p, %v)", bitmap, ok)
	}
	woke := make(chan struct{}, 2)
	_, busy := store.TryPrefetch("w5", portrait.Spaces[4], false, func(*ui.Bitmap, bool) {
		t.Error("busy TryPrefetch should not invoke done")
	}, func() {
		woke <- struct{}{}
	})
	if !busy {
		t.Fatal("5th window TryPrefetch should report busy when all 4 slots are pinned")
	}
	for i, win := range windows {
		if _, ok := store.CachedFull(win, portrait.Spaces[i], false); !ok {
			t.Fatalf("pinned window %s was evicted", win)
		}
	}

	// Unpinning w1 wakes w5. When w5 reserves a slot, w1's unused entry is
	// evicted and released synchronously before decode begins so FullCount +
	// ReservedFullCount never exceeds 4 even during concurrent prefetches.
	store.SetWindowActive("w1")
	select {
	case <-woke:
	default:
		t.Fatal("unpinning w1 did not wake waiting window w5")
	}
	started := make(chan struct{}, 1)
	releaseDecode := make(chan struct{})
	baseDecode := store.decode
	store.decode = func(data []byte) (*ui.Bitmap, error) {
		started <- struct{}{}
		<-releaseDecode
		return baseDecode(data)
	}
	result := make(chan bool, 1)
	_, busy = store.TryPrefetch("w5", portrait.Spaces[4], false, func(bitmap *ui.Bitmap, ok bool) {
		result <- ok && bitmap != nil
	}, nil)
	if busy {
		t.Fatal("w5 TryPrefetch stayed busy after w1 unpinned")
	}
	<-started
	if store.FullCount()+store.ReservedFullCount() != processFullLimit {
		t.Fatalf("live slots during decode = full %d + reserved %d, want %d", store.FullCount(), store.ReservedFullCount(), processFullLimit)
	}
	// While w5 holds the 4th slot as an in-flight reservation, a 6th window
	// must see busy rather than over-committing a 5th concurrent decode.
	if _, busy6 := store.TryPrefetch("w6", portrait.Spaces[5], false, nil, nil); !busy6 {
		t.Fatal("w6 over-committed a 5th concurrent full-plate decode")
	}
	close(releaseDecode)
	store.loading.Wait()
	if !<-result {
		t.Fatal("w5 TryPrefetch failed after slot reservation")
	}
	if store.FullCount() != processFullLimit || store.ReservedFullCount() != 0 {
		t.Fatalf("settled counts = full %d reserved %d, want 4 and 0", store.FullCount(), store.ReservedFullCount())
	}
	// CachedFull hit atomically pins w5 so w6 cannot evict it before SetWindowActive.
	if _, ok := store.CachedFull("w5", portrait.Spaces[4], false); !ok {
		t.Fatal("w5 plate missing from cache")
	}
	if _, busy6 := store.TryPrefetch("w6", portrait.Spaces[5], false, nil, nil); !busy6 {
		t.Fatal("CachedFull hit did not atomically pin w5 against eviction")
	}
}

func TestWaiterReleasedDuringEarlierNotificationIsNotInvokedAndSuccessWakesWaiter(t *testing.T) {
	store := newFixtureStore(t)
	// Pin 3 windows, leave 4th slot occupied by an in-flight decode.
	for i, win := range []string{"w1", "w2", "w3"} {
		space := portrait.Spaces[i]
		if _, ok := store.Full(win, space, false); !ok {
			t.Fatalf("Full(%s) failed", win)
		}
		store.SetWindowActive(win, keyFor(space, false))
	}
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	baseDecode := store.decode
	store.decode = func(data []byte) (*ui.Bitmap, error) {
		started <- struct{}{}
		<-release
		return baseDecode(data)
	}
	done4 := make(chan bool, 1)
	if _, busy := store.TryPrefetch("w4", portrait.Spaces[3], false, func(b *ui.Bitmap, ok bool) {
		done4 <- ok && b != nil
	}, nil); busy {
		t.Fatal("w4 should have reserved the 4th slot")
	}
	<-started

	// Register two waiting windows (w5, w6). Whichever wakes first releases
	// the other synchronously; the released window must NEVER be invoked.
	woke := make(chan string, 2)
	_, busy5 := store.TryPrefetch("w5", portrait.Spaces[4], false, nil, func() {
		woke <- "w5"
		store.ReleaseWindow("w6")
	})
	_, busy6 := store.TryPrefetch("w6", portrait.Spaces[5], false, nil, func() {
		woke <- "w6"
		store.ReleaseWindow("w5")
	})
	if !busy5 || !busy6 {
		t.Fatalf("expected both w5 and w6 busy, got busy5=%v busy6=%v", busy5, busy6)
	}

	// Completing w4's decode successfully commits an unpinned entry and must
	// wake waiting windows, while respecting ReleaseWindow on the second waiter.
	close(release)
	store.loading.Wait()
	if !<-done4 {
		t.Fatal("w4 decode failed")
	}
	select {
	case first := <-woke:
		select {
		case second := <-woke:
			t.Fatalf("released waiter %s was invoked after %s called ReleaseWindow", second, first)
		default:
		}
	default:
		t.Fatal("completing w4's decode did not wake waiting windows")
	}
}

func TestConcurrentWakeupsCrossReleasingWaitersNeverDeadlock(t *testing.T) {
	for iter := 0; iter < 30; iter++ {
		store := newFixtureStore(t)
		// Pin 2 windows; occupy the remaining 2 slots with 2 concurrent decodes.
		for i, win := range []string{"w1", "w2"} {
			space := portrait.Spaces[i]
			if _, ok := store.Full(win, space, false); !ok {
				t.Fatalf("Full(%s) failed", win)
			}
			store.SetWindowActive(win, keyFor(space, false))
		}
		started := make(chan struct{}, 2)
		release := make(chan struct{})
		baseDecode := store.decode
		store.decode = func(data []byte) (*ui.Bitmap, error) {
			started <- struct{}{}
			<-release
			return baseDecode(data)
		}
		if _, busy := store.TryPrefetch("w3", portrait.Spaces[2], false, nil, nil); busy {
			t.Fatal("w3 should have reserved slot 3")
		}
		if _, busy := store.TryPrefetch("w4", portrait.Spaces[3], false, nil, nil); busy {
			t.Fatal("w4 should have reserved slot 4")
		}
		<-started
		<-started

		woke := make(chan string, 2)
		_, busy5 := store.TryPrefetch("w5", portrait.Spaces[4], false, nil, func() {
			woke <- "w5"
			store.ReleaseWindow("w6")
		})
		_, busy6 := store.TryPrefetch("w6", portrait.Spaces[5], false, nil, func() {
			woke <- "w6"
			store.ReleaseWindow("w5")
		})
		if !busy5 || !busy6 {
			t.Fatalf("iter %d: expected w5 and w6 busy, got %v %v", iter, busy5, busy6)
		}

		// Releasing both decodes simultaneously enters wakeWaiters concurrently.
		close(release)
		store.loading.Wait()
		select {
		case first := <-woke:
			select {
			case second := <-woke:
				t.Fatalf("iter %d: both %s and %s woke despite cross-ReleaseWindow", iter, first, second)
			default:
			}
		default:
			t.Fatalf("iter %d: no waiter woke after concurrent decode completions", iter)
		}
	}
}

func newFixtureStore(t *testing.T) *Store {
	t.Helper()
	var encoded bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(30 + x*40), G: uint8(50 + y*30), B: 120, A: 255})
		}
	}
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	files := make(fstest.MapFS, 64)
	for _, space := range portrait.Spaces {
		for _, appearance := range []string{"light", "dark"} {
			data := bytes.Clone(encoded.Bytes())
			files[space.PlateBase+"_"+appearance+".jpg"] = &fstest.MapFile{Data: data}
			files[space.PlateBase+"_"+appearance+"_thumb.jpg"] = &fstest.MapFile{Data: data}
		}
	}
	return New(files)
}
