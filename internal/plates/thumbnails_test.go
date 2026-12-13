package plates

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestThumbnailBatchSharesDecodesAfterAnAppearanceChange(t *testing.T) {
	store := newFixtureStore(t)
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
	finished := make(chan string, 4)
	done := func(window string) func() { return func() { finished <- window } }

	old := store.PrefetchThumbnails("gallery", false, done("old appearance"))
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("the initial thumbnail decode did not start")
	}
	if _, ok := store.CachedThumb(portrait.DefaultSpace, false); ok {
		t.Fatal("the cache returned a thumbnail before its decode finished")
	}
	closed := store.PrefetchThumbnails("closed", false, done("closed window"))
	store.ReleaseWindow("closed")
	store.PrefetchThumbnails("gallery", true, done("new appearance"))
	store.PrefetchThumbnails("other gallery", true, done("other gallery"))
	for _, load := range []*ThumbnailLoad{old, closed} {
		waitForArtwork(t, load.Done())
		if status := load.Status(); status.Phase != ArtworkCanceled {
			t.Fatalf("canceled gallery request = %+v", status)
		}
	}
	allowDecode()
	store.loading.Wait()
	close(finished)

	notices := map[string]int{}
	for name := range finished {
		notices[name]++
	}
	if len(notices) != 2 || notices["new appearance"] != 1 || notices["other gallery"] != 1 {
		t.Fatalf("completion notifications = %v", notices)
	}
	if want := int32(len(portrait.Spaces) + 1); decodes.Load() != want {
		t.Fatalf("decoded %d thumbnails, want one interrupted request plus %d shared thumbnails", decodes.Load(), want-1)
	}
	if got := store.ThumbCount(); got != len(portrait.Spaces) || got > thumbLimit {
		t.Fatalf("cached %d thumbnails, want exactly one appearance within the budget", got)
	}
	for _, space := range portrait.Spaces {
		if _, ok := store.CachedThumb(space, true); !ok {
			t.Fatalf("the new appearance is missing %s", space.Name)
		}
		if _, ok := store.CachedThumb(space, false); ok {
			t.Fatalf("a superseded thumbnail was published for %s", space.Name)
		}
	}

	store.PrefetchThumbnails("gallery", false, nil)
	store.loading.Wait()
	for _, dark := range []bool{true, false, true} {
		store.PrefetchThumbnails("gallery", dark, nil)
		store.loading.Wait()
		for _, space := range portrait.Spaces {
			if _, ok := store.CachedThumb(space, dark); !ok {
				t.Fatalf("changing appearance lost the cached thumbnail for %s, dark=%v", space.Name, dark)
			}
		}
	}
	if want := int32(2*len(portrait.Spaces) + 1); decodes.Load() != want {
		t.Fatalf("switching between loaded appearances reached %d decodes, want %d", decodes.Load(), want)
	}
}
