package plates

import (
	"container/list"

	"github.com/egoist/mygo/ui"
)

const openingLimit = 2

type openingEntry struct {
	key    Key
	bitmap *ui.Bitmap
}

type openingDemand struct {
	load   *WorkspaceLoad
	key    Key
	images WorkspaceImages
	order  uint64
	ready  func()
	failed bool
}

func (l *WorkspaceLoad) Opening() *ui.Bitmap {
	if l == nil {
		return nil
	}
	return l.opening.Load()
}

func (l *WorkspaceLoad) OpeningDone() <-chan struct{} { return l.hires.Done() }

func (l *WorkspaceLoad) OpeningStatus() ArtworkStatus { return l.hires.Status() }

func (s *Store) OpeningCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.openings)
}

func (s *Store) demandOpeningLocked(windowID string, load *WorkspaceLoad, key Key, images WorkspaceImages, ready func()) {
	s.smallRequestOrder++
	if s.openingDemands == nil {
		s.openingDemands = make(map[string]*openingDemand)
	}
	s.openingDemands[windowID] = &openingDemand{load: load, key: key, images: images, order: s.smallRequestOrder, ready: ready}
	if element := s.openings[key]; element != nil {
		s.openingLRU.MoveToFront(element)
		load.opening.Store(element.Value.(*openingEntry).bitmap)
		load.hires.complete(nil)
	}
}

func (s *Store) dropOpeningLocked(windowID string) {
	if demand := s.openingDemands[windowID]; demand != nil {
		delete(s.openingDemands, windowID)
		demand.load.hires.cancel()
	}
}

func (s *Store) openingLeasedLocked(key Key) bool {
	for _, demand := range s.openingDemands {
		if demand.key == key {
			return true
		}
	}
	return false
}

func (s *Store) reserveOpeningLocked() bool {
	for element := s.openingLRU.Back(); element != nil && len(s.openings) >= openingLimit; {
		prev := element.Prev()
		if entry := element.Value.(*openingEntry); !s.openingLeasedLocked(entry.key) {
			delete(s.openings, entry.key)
			s.openingLRU.Remove(element)
		}
		element = prev
	}
	return len(s.openings) < openingLimit
}

func (s *Store) pumpOpeningLocked() {
	if s.openingDecoding {
		return
	}
	var next *openingDemand
	for _, demand := range s.openingDemands {
		if demand.failed || demand.load.opening.Load() != nil {
			continue
		}
		if next == nil || demand.order < next.order {
			next = demand
		}
	}
	if next == nil || !s.reserveOpeningLocked() {
		return
	}
	s.openingDecoding = true
	key := next.key
	s.loading.Go(func() { s.decodeOpening(key) })
}

func (s *Store) decodeOpening(key Key) {
	bitmap, err := s.decodeImage(key, fullPlate)

	s.mu.Lock()
	s.openingDecoding = false
	var ready []func()
	if err == nil && s.openingLeasedLocked(key) {
		if s.openings == nil {
			s.openings = make(map[Key]*list.Element, openingLimit)
		}
		s.openings[key] = s.openingLRU.PushFront(&openingEntry{key: key, bitmap: bitmap})
	}
	for _, demand := range s.openingDemands {
		if demand.key != key || demand.failed || demand.load.opening.Load() != nil {
			continue
		}
		if err != nil {
			demand.failed = true
			demand.load.hires.complete(err)
			continue
		}
		demand.load.opening.Store(bitmap)
		demand.load.hires.complete(nil)
		ready = append(ready, demand.ready)
	}
	s.pumpOpeningLocked()
	s.mu.Unlock()
	for _, fn := range ready {
		if fn != nil {
			fn()
		}
	}
}

func (s *Store) Wait() { s.loading.Wait() }
