// Package plates lazily loads the threshold photography for Wu Xing Spaces.
// Images remain external resources; the package caches decoded bitmaps under
// fixed thumbnail and full-size budgets.
package plates

import (
	"container/list"
	"io/fs"
	"os"
	"sync"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const (
	thumbLimit       = 16
	windowFullLimit  = 2
	processFullLimit = 4
)

// Key identifies one appearance of a Space's photographic plate.
type Key struct {
	Base string
	Dark bool
}

type thumbEntry struct {
	key    Key
	bitmap *ui.Bitmap
}

type fullKey struct {
	windowID string
	key      Key
}

type fullEntry struct {
	id     fullKey
	bitmap *ui.Bitmap
}

// Store is a lazy plate loader. Its methods are safe for concurrent use.
// UI bitmap drawing and ReleaseDisplayed remain main-thread operations.
type Store struct {
	fsys   fs.FS
	decode func([]byte) (*ui.Bitmap, error)

	mu       sync.Mutex
	thumbs   map[Key]*list.Element
	thumbLRU list.List // front is most recently used
	fulls    map[fullKey]*list.Element
	fullLRU  list.List // front is most recently used
	windows  map[string]map[Key]*list.Element

	generation uint64
	latest     map[string]uint64
	loading    sync.WaitGroup
}

// New creates a Store rooted at fsys. Test filesystems can inject missing or
// damaged assets without touching the production resource directory.
func New(fsys fs.FS) *Store {
	return &Store{
		fsys:    fsys,
		decode:  ui.DecodeBitmap,
		thumbs:  make(map[Key]*list.Element),
		fulls:   make(map[fullKey]*list.Element),
		windows: make(map[string]map[Key]*list.Element),
		latest:  make(map[string]uint64),
	}
}

// NewFromResources creates a Store for the application's resources/plates
// directory. The directory is not scanned until an image is requested.
func NewFromResources(dir string) *Store {
	return New(os.DirFS(dir))
}

// Thumb returns only the pre-generated 640x360 thumbnail. It never reads or
// decodes the corresponding full-size plate. The LRU holds at most 16 images.
func (s *Store) Thumb(space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	key := keyFor(space, dark)
	if key.Base == "" {
		return nil, false
	}

	s.mu.Lock()
	if element := s.thumbs[key]; element != nil {
		s.thumbLRU.MoveToFront(element)
		bitmap := element.Value.(*thumbEntry).bitmap
		s.mu.Unlock()
		return bitmap, true
	}
	s.mu.Unlock()

	bitmap, ok := s.load(key, true)
	if !ok {
		return nil, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if element := s.thumbs[key]; element != nil {
		// Another loader won the race; retain the already published bitmap.
		s.thumbLRU.MoveToFront(element)
		bitmap.ReleasePixels()
		return element.Value.(*thumbEntry).bitmap, true
	}
	element := s.thumbLRU.PushFront(&thumbEntry{key: key, bitmap: bitmap})
	s.thumbs[key] = element
	for len(s.thumbs) > thumbLimit {
		s.evictThumbLocked()
	}
	return bitmap, true
}

// CachedFull returns an already decoded full-size plate without touching the
// filesystem or starting a decode. It lets the UI distinguish a synchronous
// cache hit from a miss that should be handed to Prefetch.
func (s *Store) CachedFull(windowID string, space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	key := keyFor(space, dark)
	s.mu.Lock()
	defer s.mu.Unlock()
	element := s.fulls[fullKey{windowID: windowID, key: key}]
	if element == nil {
		return nil, false
	}
	s.fullLRU.MoveToFront(element)
	return element.Value.(*fullEntry).bitmap, true
}

// Full synchronously loads and caches a full-size plate for windowID. Since
// decoding is synchronous, interface code should normally use Prefetch.
// Each window retains at most two plates and the process retains at most four.
func (s *Store) Full(windowID string, space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	key := keyFor(space, dark)
	generation := s.beginRequest(windowID)
	return s.fullAtGeneration(windowID, key, generation)
}

// Prefetch asynchronously loads a full-size plate. Requests in one window are
// generations: only the newest request invokes done, so a slow old load cannot
// overwrite a newer target. done is invoked on a loader goroutine and must
// hand UI work off to the main thread. A current failed request reports
// (nil, false); stale success and stale failure callbacks are both discarded.
func (s *Store) Prefetch(windowID string, space portrait.Space, dark bool, done func(*ui.Bitmap, bool)) uint64 {
	key := keyFor(space, dark)
	generation := s.beginRequest(windowID)
	s.loading.Add(1)
	go func() {
		defer s.loading.Done()
		bitmap, ok := s.fullAtGeneration(windowID, key, generation)
		s.mu.Lock()
		current := s.latest[windowID] == generation
		s.mu.Unlock()
		if current && done != nil {
			done(bitmap, ok)
		}
	}()
	return generation
}

// ReleaseDisplayed drops the CPU pixels after the bitmap's first rendered
// frame. DecodeBitmap retains the JPEG bytes so MyGo can restore those pixels
// if a renderer needs them later. The cached bitmap slot remains counted.
func (s *Store) ReleaseDisplayed(windowID string, key Key) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if element := s.fulls[fullKey{windowID: windowID, key: key}]; element != nil {
		element.Value.(*fullEntry).bitmap.ReleasePixels()
	}
}

// ReleaseWindow invalidates pending callbacks and releases every full-size
// cache reference belonging to windowID. Call it when leaving the welcome
// stage or closing a window, and drop the caller's bitmap references too.
func (s *Store) ReleaseWindow(windowID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.latest, windowID)
	for key := range s.windows[windowID] {
		s.removeFullLocked(s.windows[windowID][key])
	}
	delete(s.windows, windowID)
}

// ThumbCount reports the number of cached decoded thumbnail slots.
func (s *Store) ThumbCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.thumbs)
}

// FullCount reports the number of cached decoded full-size slots process-wide.
func (s *Store) FullCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.fulls)
}

// WindowFullCount reports the number of full-size slots held for one window.
func (s *Store) WindowFullCount(windowID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.windows[windowID])
}

func keyFor(space portrait.Space, dark bool) Key {
	return Key{Base: space.PlateBase, Dark: dark}
}

func (s *Store) beginRequest(windowID string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	if s.generation == 0 { // preserve stale-request rejection on wraparound
		s.generation++
	}
	s.latest[windowID] = s.generation
	return s.generation
}

func (s *Store) fullAtGeneration(windowID string, key Key, generation uint64) (*ui.Bitmap, bool) {
	id := fullKey{windowID: windowID, key: key}
	s.mu.Lock()
	if s.latest[windowID] != generation {
		s.mu.Unlock()
		return nil, false
	}
	if element := s.fulls[id]; element != nil {
		s.fullLRU.MoveToFront(element)
		bitmap := element.Value.(*fullEntry).bitmap
		s.mu.Unlock()
		return bitmap, true
	}
	s.mu.Unlock()

	if key.Base == "" {
		return nil, false
	}
	bitmap, ok := s.load(key, false)
	if !ok {
		return nil, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.latest[windowID] != generation {
		bitmap.ReleasePixels()
		return nil, false
	}
	if element := s.fulls[id]; element != nil {
		// A concurrent request for the same target may have populated it.
		s.fullLRU.MoveToFront(element)
		bitmap.ReleasePixels()
		return element.Value.(*fullEntry).bitmap, true
	}
	element := s.fullLRU.PushFront(&fullEntry{id: id, bitmap: bitmap})
	s.fulls[id] = element
	if s.windows[windowID] == nil {
		s.windows[windowID] = make(map[Key]*list.Element)
	}
	s.windows[windowID][key] = element
	for len(s.windows[windowID]) > windowFullLimit {
		s.evictWindowFullLocked(windowID)
	}
	for len(s.fulls) > processFullLimit {
		s.removeFullLocked(s.fullLRU.Back())
	}
	return bitmap, true
}

func (s *Store) load(key Key, thumb bool) (*ui.Bitmap, bool) {
	if s.fsys == nil {
		return nil, false
	}
	appearance := "light"
	if key.Dark {
		appearance = "dark"
	}
	name := key.Base + "_" + appearance
	if thumb {
		name += "_thumb"
	}
	data, err := fs.ReadFile(s.fsys, name+".jpg")
	if err != nil {
		return nil, false
	}
	decode := s.decode
	if decode == nil {
		decode = ui.DecodeBitmap
	}
	bitmap, err := decode(data)
	if err != nil || bitmap == nil {
		return nil, false
	}
	return bitmap, true
}

func (s *Store) evictThumbLocked() {
	element := s.thumbLRU.Back()
	if element == nil {
		return
	}
	entry := element.Value.(*thumbEntry)
	delete(s.thumbs, entry.key)
	s.thumbLRU.Remove(element)
	entry.bitmap.ReleasePixels()
}

func (s *Store) evictWindowFullLocked(windowID string) {
	for element := s.fullLRU.Back(); element != nil; element = element.Prev() {
		if element.Value.(*fullEntry).id.windowID == windowID {
			s.removeFullLocked(element)
			return
		}
	}
}

func (s *Store) removeFullLocked(element *list.Element) {
	if element == nil {
		return
	}
	entry := element.Value.(*fullEntry)
	delete(s.fulls, entry.id)
	if window := s.windows[entry.id.windowID]; window != nil {
		delete(window, entry.id.key)
		if len(window) == 0 {
			delete(s.windows, entry.id.windowID)
		}
	}
	s.fullLRU.Remove(element)
	entry.bitmap.ReleasePixels()
}
