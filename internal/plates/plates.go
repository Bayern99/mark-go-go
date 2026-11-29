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
	pinned bool
}

// Store is a lazy plate loader. Its methods are safe for concurrent use.
// UI bitmap drawing, SetWindowActive, ReleaseDisplayed and ReleaseWindow
// remain main-thread operations.
type Store struct {
	fsys   fs.FS
	decode func([]byte) (*ui.Bitmap, error)

	mu       sync.Mutex
	thumbs   map[Key]*list.Element
	thumbLRU list.List // front is most recently used
	fulls    map[fullKey]*list.Element
	fullLRU  list.List // front is most recently used
	windows  map[string]map[Key]*list.Element
	evicted  []*ui.Bitmap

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
// filesystem or starting a decode. On a hit it supersedes any in-flight
// Prefetch for windowID and drains deferred pixel releases on the main thread.
func (s *Store) CachedFull(windowID string, space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	s.drainEvicted()
	key := keyFor(space, dark)
	s.mu.Lock()
	defer s.mu.Unlock()
	element := s.fulls[fullKey{windowID: windowID, key: key}]
	if element == nil {
		return nil, false
	}
	s.beginRequestLocked(windowID)
	s.fullLRU.MoveToFront(element)
	return element.Value.(*fullEntry).bitmap, true
}

// SetWindowActive pins the full-size cache entries currently displayed or
// cross-fading in windowID so background evictions cannot drop a bitmap that
// is still painting. Call it on the main thread.
func (s *Store) SetWindowActive(windowID string, keys ...Key) {
	active := make(map[Key]bool, len(keys))
	for _, key := range keys {
		if key.Base != "" {
			active[key] = true
		}
	}
	s.mu.Lock()
	for key, element := range s.windows[windowID] {
		entry := element.Value.(*fullEntry)
		entry.pinned = active[key]
		if entry.pinned {
			s.fullLRU.MoveToFront(element)
		}
	}
	s.mu.Unlock()
	s.drainEvicted()
}

// Full synchronously loads and caches a full-size plate for windowID. Since
// decoding is synchronous, interface code should normally use Prefetch.
// Each window retains at most two plates and the process retains at most four.
func (s *Store) Full(windowID string, space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	key := keyFor(space, dark)
	generation := s.beginRequest(windowID)
	bitmap, ok := s.fullAtGeneration(windowID, key, generation)
	s.drainEvicted()
	return bitmap, ok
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
	s.drainEvicted()
	s.mu.Lock()
	var bitmap *ui.Bitmap
	if element := s.fulls[fullKey{windowID: windowID, key: key}]; element != nil {
		bitmap = element.Value.(*fullEntry).bitmap
	}
	s.mu.Unlock()
	if bitmap != nil {
		bitmap.ReleasePixels()
	}
}

// ReleaseWindow invalidates pending callbacks and releases every full-size
// cache reference belonging to windowID. Call it on the main thread when
// leaving the welcome stage or closing a window, and drop caller references.
func (s *Store) ReleaseWindow(windowID string) {
	s.mu.Lock()
	delete(s.latest, windowID)
	for key := range s.windows[windowID] {
		s.removeFullLocked(s.windows[windowID][key])
	}
	delete(s.windows, windowID)
	s.mu.Unlock()
	s.drainEvicted()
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
	return s.beginRequestLocked(windowID)
}

func (s *Store) beginRequestLocked(windowID string) uint64 {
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
	if !s.canFitFullLocked(windowID) {
		s.mu.Unlock()
		return nil, false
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
		return nil, false
	}
	if element := s.fulls[id]; element != nil {
		// A concurrent request for the same target may have populated it.
		s.fullLRU.MoveToFront(element)
		return element.Value.(*fullEntry).bitmap, true
	}
	if !s.canFitFullLocked(windowID) {
		return nil, false
	}
	element := s.fullLRU.PushFront(&fullEntry{id: id, bitmap: bitmap})
	s.fulls[id] = element
	if s.windows[windowID] == nil {
		s.windows[windowID] = make(map[Key]*list.Element)
	}
	s.windows[windowID][key] = element
	for len(s.windows[windowID]) > windowFullLimit {
		victim := s.findWindowVictimLocked(windowID, element)
		if victim == nil {
			break
		}
		s.removeFullLocked(victim)
	}
	for len(s.fulls) > processFullLimit {
		victim := s.findProcessVictimLocked(element)
		if victim == nil {
			break
		}
		s.removeFullLocked(victim)
	}
	return bitmap, true
}

func (s *Store) canFitFullLocked(windowID string) bool {
	if len(s.windows[windowID]) >= windowFullLimit && s.findWindowVictimLocked(windowID, nil) == nil {
		return false
	}
	if len(s.fulls) >= processFullLimit && s.findProcessVictimLocked(nil) == nil {
		return false
	}
	return true
}

func (s *Store) findWindowVictimLocked(windowID string, exclude *list.Element) *list.Element {
	for element := s.fullLRU.Back(); element != nil; element = element.Prev() {
		if element == exclude {
			continue
		}
		entry := element.Value.(*fullEntry)
		if entry.id.windowID == windowID && !entry.pinned {
			return element
		}
	}
	return nil
}

func (s *Store) findProcessVictimLocked(exclude *list.Element) *list.Element {
	for element := s.fullLRU.Back(); element != nil; element = element.Prev() {
		if element == exclude {
			continue
		}
		if !element.Value.(*fullEntry).pinned {
			return element
		}
	}
	return nil
}

func (s *Store) drainEvicted() {
	s.mu.Lock()
	evicted := s.evicted
	s.evicted = nil
	s.mu.Unlock()
	for _, bitmap := range evicted {
		if bitmap != nil {
			bitmap.ReleasePixels()
		}
	}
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
	if entry.bitmap != nil {
		s.evicted = append(s.evicted, entry.bitmap)
	}
}
