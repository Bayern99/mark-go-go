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
// UI bitmap drawing, CachedFull, TryPrefetch, SetWindowActive,
// ReleaseDisplayed and ReleaseWindow remain main-thread operations.
type Store struct {
	fsys   fs.FS
	decode func([]byte) (*ui.Bitmap, error)

	// Per-window notify mutexes serialize a window's completion and slot-free
	// callbacks against its own CachedFull hits and ReleaseWindow calls.
	// Lock order is always at most one window notifyMu -> s.mu.
	mu          sync.Mutex
	notifyLocks map[string]*sync.Mutex
	thumbs      map[Key]*list.Element
	thumbLRU    list.List // front is most recently used
	fulls       map[fullKey]*list.Element
	fullLRU     list.List // front is most recently used
	windows     map[string]map[Key]*list.Element
	reserved    int
	winReserved map[string]int
	waiters     map[string]func()
	waking      bool
	wakePending bool

	generation uint64
	latest     map[string]uint64
	loading    sync.WaitGroup
}

// New creates a Store rooted at fsys. Test filesystems can inject missing or
// damaged assets without touching the production resource directory.
func New(fsys fs.FS) *Store {
	return &Store{
		fsys:        fsys,
		decode:      ui.DecodeBitmap,
		notifyLocks: make(map[string]*sync.Mutex),
		thumbs:      make(map[Key]*list.Element),
		fulls:       make(map[fullKey]*list.Element),
		windows:     make(map[string]map[Key]*list.Element),
		winReserved: make(map[string]int),
		waiters:     make(map[string]func()),
		latest:      make(map[string]uint64),
	}
}

// NewFromResources creates a Store for the application's resources/plates
// directory. The directory is not scanned until an image is requested.
func NewFromResources(dir string) *Store {
	return New(os.DirFS(dir))
}

func (s *Store) windowNotifyMu(windowID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.notifyLocks == nil {
		s.notifyLocks = make(map[string]*sync.Mutex)
	}
	lock := s.notifyLocks[windowID]
	if lock == nil {
		lock = &sync.Mutex{}
		s.notifyLocks[windowID] = lock
	}
	return lock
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

	var evicted []*ui.Bitmap
	s.mu.Lock()
	if element := s.thumbs[key]; element != nil {
		// Another loader won the race; retain the already published bitmap.
		s.thumbLRU.MoveToFront(element)
		published := element.Value.(*thumbEntry).bitmap
		s.mu.Unlock()
		return published, true
	}
	element := s.thumbLRU.PushFront(&thumbEntry{key: key, bitmap: bitmap})
	s.thumbs[key] = element
	for len(s.thumbs) > thumbLimit {
		if dropped := s.evictThumbLocked(); dropped != nil {
			evicted = append(evicted, dropped)
		}
	}
	s.mu.Unlock()
	releaseBitmaps(evicted)
	return bitmap, true
}

// CachedFull returns an already decoded full-size plate without touching the
// filesystem or starting a decode. On a hit it atomically pins the entry so no
// background work can evict it before SetWindowActive runs, and supersedes any
// in-flight Prefetch or slot-waiter for windowID before returning.
func (s *Store) CachedFull(windowID string, space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	key := keyFor(space, dark)
	wm := s.windowNotifyMu(windowID)
	wm.Lock()
	s.mu.Lock()
	element := s.fulls[fullKey{windowID: windowID, key: key}]
	if element == nil {
		s.mu.Unlock()
		wm.Unlock()
		return nil, false
	}
	entry := element.Value.(*fullEntry)
	entry.pinned = true
	s.beginRequestLocked(windowID)
	delete(s.waiters, windowID)
	s.fullLRU.MoveToFront(element)
	bitmap := entry.bitmap
	s.mu.Unlock()
	wm.Unlock()
	return bitmap, true
}

// SetWindowActive pins the full-size cache entries currently displayed or
// cross-fading in windowID so other windows cannot evict them while they are
// painting. Unpinning an entry wakes windows waiting for process capacity.
// Call it on the main thread.
func (s *Store) SetWindowActive(windowID string, keys ...Key) {
	active := make(map[Key]bool, len(keys))
	for _, key := range keys {
		if key.Base != "" {
			active[key] = true
		}
	}
	s.mu.Lock()
	unpinned := false
	for key, element := range s.windows[windowID] {
		entry := element.Value.(*fullEntry)
		want := active[key]
		if entry.pinned && !want {
			unpinned = true
		}
		entry.pinned = want
		if entry.pinned {
			s.fullLRU.MoveToFront(element)
		}
	}
	s.mu.Unlock()
	if unpinned {
		s.wakeWaiters()
	}
}

// Full synchronously loads and caches a full-size plate for windowID. Since
// decoding is synchronous, interface code should normally use Prefetch or
// TryPrefetch. Each window retains at most two plates and the process retains
// at most four, including any in-flight decodes.
func (s *Store) Full(windowID string, space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	key := keyFor(space, dark)
	wm := s.windowNotifyMu(windowID)
	wm.Lock()
	s.mu.Lock()
	generation := s.beginRequestLocked(windowID)
	delete(s.waiters, windowID)
	id := fullKey{windowID: windowID, key: key}
	if element := s.fulls[id]; element != nil {
		s.fullLRU.MoveToFront(element)
		bitmap := element.Value.(*fullEntry).bitmap
		s.mu.Unlock()
		wm.Unlock()
		return bitmap, true
	}
	if key.Base == "" {
		s.mu.Unlock()
		wm.Unlock()
		return nil, false
	}
	evicted, ok := s.reserveSlotLocked(windowID)
	s.mu.Unlock()
	wm.Unlock()
	if !ok {
		return nil, false
	}
	releaseBitmaps(evicted)

	bitmap, loaded := s.load(key, false)

	wm.Lock()
	s.mu.Lock()
	s.releaseReservationLocked(windowID)
	if !loaded || s.latest[windowID] != generation {
		s.mu.Unlock()
		wm.Unlock()
		s.wakeWaiters()
		return nil, false
	}
	published := s.commitReservedLocked(id, bitmap)
	s.mu.Unlock()
	wm.Unlock()
	s.wakeWaiters()
	return published, true
}

// Prefetch asynchronously loads a full-size plate. Requests in one window are
// generations: only the newest request invokes done, so a slow old load cannot
// overwrite a newer target. If all process or window slots are pinned, done is
// invoked with (nil, false). done must be non-blocking and hand UI work off to
// the main thread without calling CachedFull or ReleaseWindow for the same
// window synchronously.
func (s *Store) Prefetch(windowID string, space portrait.Space, dark bool, done func(*ui.Bitmap, bool)) uint64 {
	generation, busy := s.TryPrefetch(windowID, space, dark, done, nil)
	if busy && done != nil {
		wm := s.windowNotifyMu(windowID)
		s.loading.Add(1)
		go func() {
			defer s.loading.Done()
			wm.Lock()
			s.mu.Lock()
			current := s.latest[windowID] == generation
			s.mu.Unlock()
			if current {
				done(nil, false)
			}
			wm.Unlock()
		}()
	}
	return generation
}

// TryPrefetch reserves a full-size slot on the main thread (evicting and
// releasing unused bitmaps synchronously before decoding begins) and starts a
// background decode. When all slots are pinned, busy is true, no decode starts,
// and onSlotFree is invoked once a slot is unpinned or released.
func (s *Store) TryPrefetch(windowID string, space portrait.Space, dark bool, done func(*ui.Bitmap, bool), onSlotFree func()) (uint64, bool) {
	key := keyFor(space, dark)
	id := fullKey{windowID: windowID, key: key}
	wm := s.windowNotifyMu(windowID)

	wm.Lock()
	s.mu.Lock()
	generation := s.beginRequestLocked(windowID)
	delete(s.waiters, windowID)
	if element := s.fulls[id]; element != nil {
		entry := element.Value.(*fullEntry)
		entry.pinned = true
		s.fullLRU.MoveToFront(element)
		bitmap := entry.bitmap
		s.mu.Unlock()
		if done != nil {
			done(bitmap, true)
		}
		wm.Unlock()
		return generation, false
	}
	if key.Base == "" {
		s.mu.Unlock()
		if done != nil {
			done(nil, false)
		}
		wm.Unlock()
		return generation, false
	}
	evicted, ok := s.reserveSlotLocked(windowID)
	if !ok {
		if onSlotFree != nil {
			s.waiters[windowID] = onSlotFree
		}
		s.mu.Unlock()
		wm.Unlock()
		return generation, true
	}
	s.mu.Unlock()
	wm.Unlock()

	// Evicted unused bitmaps release CPU pixels on the caller's (main) thread
	// before the background decode begins, keeping live full bitmaps <= 4.
	releaseBitmaps(evicted)

	s.loading.Add(1)
	go func() {
		defer s.loading.Done()
		bitmap, loaded := s.load(key, false)

		wm.Lock()
		s.mu.Lock()
		s.releaseReservationLocked(windowID)
		if s.latest[windowID] != generation {
			s.mu.Unlock()
			wm.Unlock()
			s.wakeWaiters()
			return
		}
		if !loaded {
			s.mu.Unlock()
			if done != nil {
				done(nil, false)
			}
			wm.Unlock()
			s.wakeWaiters()
			return
		}
		published := s.commitReservedLocked(id, bitmap)
		s.mu.Unlock()
		if done != nil {
			done(published, true)
		}
		wm.Unlock()
		// A newly committed entry starts unpinned until displayed, so wake any
		// waiting window that was blocked only by this in-flight reservation.
		s.wakeWaiters()
	}()
	return generation, false
}

// ReleaseDisplayed drops the CPU pixels after the bitmap's first rendered
// frame. DecodeBitmap retains the JPEG bytes so MyGo can restore those pixels
// if a renderer needs them later. The cached bitmap slot remains counted.
func (s *Store) ReleaseDisplayed(windowID string, key Key) {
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
	var evicted []*ui.Bitmap
	wm := s.windowNotifyMu(windowID)
	wm.Lock()
	s.mu.Lock()
	delete(s.latest, windowID)
	delete(s.waiters, windowID)
	for key := range s.windows[windowID] {
		if bitmap := s.removeFullLocked(s.windows[windowID][key]); bitmap != nil {
			evicted = append(evicted, bitmap)
		}
	}
	delete(s.windows, windowID)
	s.mu.Unlock()
	wm.Unlock()
	releaseBitmaps(evicted)
	if len(evicted) > 0 {
		s.wakeWaiters()
	}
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

// ReservedFullCount reports in-flight full-size decode reservations.
func (s *Store) ReservedFullCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reserved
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

func (s *Store) beginRequestLocked(windowID string) uint64 {
	s.generation++
	if s.generation == 0 { // preserve stale-request rejection on wraparound
		s.generation++
	}
	s.latest[windowID] = s.generation
	return s.generation
}

// reserveSlotLocked atomically secures one full-size slot for windowID by
// collecting enough unpinned LRU victims first so len(fulls)+reserved never
// exceeds processFullLimit and len(windows[windowID])+winReserved[windowID]
// never exceeds windowFullLimit.
func (s *Store) reserveSlotLocked(windowID string) ([]*ui.Bitmap, bool) {
	needWin := len(s.windows[windowID]) + s.winReserved[windowID] + 1 - windowFullLimit
	if needWin < 0 {
		needWin = 0
	}
	var victims []*list.Element
	selected := make(map[*list.Element]bool)
	for element := s.fullLRU.Back(); element != nil && len(victims) < needWin; element = element.Prev() {
		entry := element.Value.(*fullEntry)
		if entry.id.windowID == windowID && !entry.pinned {
			victims = append(victims, element)
			selected[element] = true
		}
	}
	if len(victims) < needWin {
		return nil, false
	}

	needProc := (len(s.fulls) - len(victims)) + s.reserved + 1 - processFullLimit
	if needProc < 0 {
		needProc = 0
	}
	procVictims := 0
	for element := s.fullLRU.Back(); element != nil && procVictims < needProc; element = element.Prev() {
		if selected[element] {
			continue
		}
		if !element.Value.(*fullEntry).pinned {
			victims = append(victims, element)
			selected[element] = true
			procVictims++
		}
	}
	if procVictims < needProc {
		return nil, false
	}

	var evicted []*ui.Bitmap
	for _, element := range victims {
		if bitmap := s.removeFullLocked(element); bitmap != nil {
			evicted = append(evicted, bitmap)
		}
	}
	s.reserved++
	s.winReserved[windowID]++
	return evicted, true
}

func (s *Store) releaseReservationLocked(windowID string) {
	if s.reserved > 0 {
		s.reserved--
	}
	if n := s.winReserved[windowID]; n <= 1 {
		delete(s.winReserved, windowID)
	} else {
		s.winReserved[windowID] = n - 1
	}
}

func (s *Store) commitReservedLocked(id fullKey, bitmap *ui.Bitmap) *ui.Bitmap {
	if element := s.fulls[id]; element != nil {
		s.fullLRU.MoveToFront(element)
		return element.Value.(*fullEntry).bitmap
	}
	element := s.fullLRU.PushFront(&fullEntry{id: id, bitmap: bitmap})
	s.fulls[id] = element
	if s.windows[id.windowID] == nil {
		s.windows[id.windowID] = make(map[Key]*list.Element)
	}
	s.windows[id.windowID][id.key] = element
	return bitmap
}

// wakeWaiters drains waiting windows one at a time so concurrent wakeups never
// hold two windows' notify mutexes simultaneously (preventing AB-BA deadlocks
// if callbacks release other windows), while still serializing each window's
// callback against its own ReleaseWindow and CachedFull calls.
func (s *Store) wakeWaiters() {
	s.mu.Lock()
	if len(s.waiters) == 0 {
		s.mu.Unlock()
		return
	}
	if s.waking {
		s.wakePending = true
		s.mu.Unlock()
		return
	}
	s.waking = true
	s.mu.Unlock()

	for {
		s.mu.Lock()
		s.wakePending = false
		windowIDs := make([]string, 0, len(s.waiters))
		for windowID := range s.waiters {
			windowIDs = append(windowIDs, windowID)
		}
		if len(windowIDs) == 0 {
			s.waking = false
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()

		for _, windowID := range windowIDs {
			wm := s.windowNotifyMu(windowID)
			wm.Lock()
			s.mu.Lock()
			wake := s.waiters[windowID]
			delete(s.waiters, windowID)
			s.mu.Unlock()
			if wake != nil {
				wake()
			}
			wm.Unlock()
		}

		s.mu.Lock()
		if !s.wakePending || len(s.waiters) == 0 {
			s.waking = false
			s.wakePending = false
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
}

func releaseBitmaps(bitmaps []*ui.Bitmap) {
	for _, bitmap := range bitmaps {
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

func (s *Store) evictThumbLocked() *ui.Bitmap {
	element := s.thumbLRU.Back()
	if element == nil {
		return nil
	}
	entry := element.Value.(*thumbEntry)
	delete(s.thumbs, entry.key)
	s.thumbLRU.Remove(element)
	return entry.bitmap
}

func (s *Store) removeFullLocked(element *list.Element) *ui.Bitmap {
	if element == nil {
		return nil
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
	return entry.bitmap
}
