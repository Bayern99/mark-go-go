package plates

import (
	"cmp"

	"container/list"
	"errors"
	"io/fs"
	"slices"
	"sync/atomic"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

var errImageUnwanted = errors.New("artwork request no longer needed")

type ArtworkPhase uint8

const (
	ArtworkLoading ArtworkPhase = iota
	ArtworkReady
	ArtworkFailed
	ArtworkCanceled
)

type ArtworkStatus struct {
	Phase ArtworkPhase
	Err   error
}

type artworkCompletion struct {
	final atomic.Pointer[ArtworkStatus]
	done  chan struct{}
}

func newArtworkCompletion() artworkCompletion {
	return artworkCompletion{done: make(chan struct{})}
}

func (c *artworkCompletion) Done() <-chan struct{} { return c.done }

func (c *artworkCompletion) Status() ArtworkStatus {
	if status := c.final.Load(); status != nil {
		return *status
	}
	return ArtworkStatus{Phase: ArtworkLoading}
}

func (c *artworkCompletion) complete(err error) {
	phase := ArtworkReady
	if err != nil {
		phase = ArtworkFailed
	}
	c.finish(ArtworkStatus{Phase: phase, Err: err})
}

func (c *artworkCompletion) cancel() {
	c.finish(ArtworkStatus{Phase: ArtworkCanceled})
}

func (c *artworkCompletion) finish(status ArtworkStatus) {
	if c.final.CompareAndSwap(nil, &status) {
		close(c.done)
	}
}

type ThumbnailLoad struct {
	artworkCompletion
}

type thumbnailRequest struct {
	windowID string
	dark     bool
	order    uint64
	load     *ThumbnailLoad
	ready    func()
}

type thumbnailBatch struct {
	dark  bool
	index int
	err   error
}

type thumbnailCache struct {
	entries map[Key]*list.Element
	lru     list.List
}

func (s *Store) thumbnailCache(dark bool) *thumbnailCache {
	if dark {
		return &s.thumbs[1]
	}
	return &s.thumbs[0]
}

func (s *Store) ThumbCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.thumbs[0].entries) + len(s.thumbs[1].entries)
}

func (s *Store) CachedThumb(space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	return s.cachedSmall(keyFor(space, dark), thumbnail)
}

func (s *Store) smallCache(dark bool, kind imageKind) (*thumbnailCache, int) {
	if kind == relief {
		return &s.reliefs, 4
	}
	return s.thumbnailCache(dark), thumbLimit
}

func (s *Store) cachedSmall(key Key, kind imageKind) (*ui.Bitmap, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cachedSmallLocked(key, kind)
}

func (s *Store) cachedSmallLocked(key Key, kind imageKind) (*ui.Bitmap, bool) {
	cache, _ := s.smallCache(key.Dark, kind)
	element := cache.entries[key]
	if element == nil {
		return nil, false
	}
	cache.lru.MoveToFront(element)
	return element.Value.(*thumbEntry).bitmap, true
}

func (s *Store) Thumb(space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	bitmap, err := s.loadSmall(keyFor(space, dark), thumbnail, false)
	return bitmap, err == nil
}

func (s *Store) Relief(space portrait.Space, dark bool) (*ui.Bitmap, bool) {
	bitmap, err := s.loadSmall(keyFor(space, dark), relief, false)
	return bitmap, err == nil
}

func (s *Store) loadSmall(key Key, kind imageKind, requested bool) (*ui.Bitmap, error) {
	if key.Base == "" {
		return nil, fs.ErrNotExist
	}
	if bitmap, ok := s.cachedSmall(key, kind); ok {
		return bitmap, nil
	}
	s.thumbDecodeMu.Lock()
	defer s.thumbDecodeMu.Unlock()
	if bitmap, ok := s.cachedSmall(key, kind); ok {
		return bitmap, nil
	}
	if requested {
		s.mu.Lock()
		wanted := s.imageWantedLocked(key, kind)
		s.mu.Unlock()
		if !wanted {
			return nil, errImageUnwanted
		}
	}
	bitmap, err := s.decodeImage(key, kind)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if requested && !s.imageWantedLocked(key, kind) {
		return nil, errImageUnwanted
	}
	cache, limit := s.smallCache(key.Dark, kind)
	if cache.entries == nil {
		cache.entries = make(map[Key]*list.Element, limit)
	}
	if len(cache.entries) == limit {
		oldest := cache.lru.Back()
		delete(cache.entries, oldest.Value.(*thumbEntry).key)
		cache.lru.Remove(oldest)
	}
	cache.entries[key] = cache.lru.PushFront(&thumbEntry{key: key, bitmap: bitmap})
	return bitmap, nil
}

func (s *Store) PrefetchThumbnails(windowID string, dark bool, ready func()) *ThumbnailLoad {
	s.mu.Lock()
	defer s.mu.Unlock()

	if request := s.thumbRequests[windowID]; request != nil && request.dark == dark {
		if ready != nil {
			request.ready = ready
		}
		return request.load
	}
	s.cancelThumbnailsLocked(windowID)
	load := &ThumbnailLoad{artworkCompletion: newArtworkCompletion()}
	cache := s.thumbnailCache(dark)
	if len(cache.entries) == len(portrait.Spaces) {
		allCached := true
		for _, space := range portrait.Spaces {
			if cache.entries[keyFor(space, dark)] == nil {
				allCached = false
				break
			}
		}
		if allCached {
			load.complete(nil)
			return load
		}
	}
	if s.thumbRequests == nil {
		s.thumbRequests = make(map[string]*thumbnailRequest)
	}
	s.smallRequestOrder++
	s.thumbRequests[windowID] = &thumbnailRequest{
		windowID: windowID, dark: dark, ready: ready, load: load, order: s.smallRequestOrder,
	}
	s.startThumbnailWorkerLocked()
	return load
}

func (s *Store) startThumbnailWorkerLocked() {
	if !s.thumbWorker {
		s.thumbWorker = true
		s.loading.Go(s.loadQueuedThumbnails)
	}
}

func (s *Store) CancelThumbnails(windowID string) {
	s.mu.Lock()
	s.cancelThumbnailsLocked(windowID)
	s.mu.Unlock()
}

func (s *Store) cancelThumbnailsLocked(windowID string) {
	if request := s.thumbRequests[windowID]; request != nil {
		delete(s.thumbRequests, windowID)
		request.load.cancel()
	}
}

func (s *Store) galleryWantsAppearanceLocked(dark bool) bool {
	for _, request := range s.thumbRequests {
		if request.dark == dark {
			return true
		}
	}
	return false
}

func (s *Store) imageWantedLocked(key Key, kind imageKind) bool {
	if kind == thumbnail && s.galleryWantsAppearanceLocked(key.Dark) {
		return true
	}
	for _, request := range s.workspaceRequests {
		if request.key == key && (kind == thumbnail && request.images.Title || kind == relief && request.images.Relief) {
			return true
		}
	}
	return false
}

func (s *Store) loadQueuedThumbnails() {
	var batch *thumbnailBatch
	lastWasWorkspace := false
	for {
		s.mu.Lock()
		if batch != nil && !s.galleryWantsAppearanceLocked(batch.dark) {
			batch = nil
		}
		if batch == nil {
			var oldest *thumbnailRequest
			for _, request := range s.thumbRequests {
				if oldest == nil || request.order < oldest.order {
					oldest = request
				}
			}
			if oldest != nil {
				batch = &thumbnailBatch{dark: oldest.dark}
			}
		}
		var workspace *workspaceRequest
		if batch == nil || !lastWasWorkspace {
			for _, request := range s.workspaceRequests {
				if workspace == nil || request.order < workspace.order {
					workspace = request
				}
			}
		}
		if workspace == nil && batch == nil {
			s.thumbWorker = false
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()

		lastWasWorkspace = workspace != nil
		if lastWasWorkspace {
			s.loadWorkspaceArt(workspace)
			continue
		}
		if s.loadNextThumbnail(batch) {
			s.finishThumbnailBatch(batch)
			batch = nil
		}
	}
}

func (s *Store) loadNextThumbnail(batch *thumbnailBatch) bool {
	_, err := s.loadSmall(keyFor(portrait.Spaces[batch.index], batch.dark), thumbnail, true)
	if err == errImageUnwanted {
		return false
	}
	if err != nil {
		batch.err = errors.Join(batch.err, err)
	}
	batch.index++
	return batch.index == len(portrait.Spaces)
}

func (s *Store) finishThumbnailBatch(batch *thumbnailBatch) {
	s.mu.Lock()
	var finished []*thumbnailRequest
	for _, request := range s.thumbRequests {
		if request.dark == batch.dark {
			finished = append(finished, request)
		}
	}
	s.mu.Unlock()
	slices.SortFunc(finished, func(a, b *thumbnailRequest) int {
		return cmp.Compare(a.order, b.order)
	})
	for _, request := range finished {
		var ready func()
		s.mu.Lock()
		if s.thumbRequests[request.windowID] == request {
			delete(s.thumbRequests, request.windowID)
			request.load.complete(batch.err)
			ready = request.ready
		}
		s.mu.Unlock()
		if ready != nil {
			ready()
		}
	}
}
