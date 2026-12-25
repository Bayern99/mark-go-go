package plates

import (
	"errors"
	"sync/atomic"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

type WorkspaceImages struct {
	Title, Relief, Opening bool
}

type WorkspaceLoad struct {
	artworkCompletion
	hires                  artworkCompletion
	title, relief, opening atomic.Pointer[ui.Bitmap]
}

func (l *WorkspaceLoad) Images() (title, relief *ui.Bitmap) {
	if l == nil {
		return nil, nil
	}
	return l.title.Load(), l.relief.Load()
}

type workspaceRequest struct {
	load     *WorkspaceLoad
	windowID string
	key      Key
	images   WorkspaceImages
	order    uint64
	ready    func()
}

func (s *Store) PrefetchWorkspace(windowID string, space portrait.Space, dark bool, images WorkspaceImages, ready func()) *WorkspaceLoad {
	key := keyFor(space, dark)
	s.mu.Lock()
	defer s.mu.Unlock()

	if request := s.workspaceRequests[windowID]; request != nil && request.key == key && request.images == images {
		if ready != nil {
			request.ready = ready
			if demand := s.openingDemands[windowID]; demand != nil && demand.load == request.load {
				demand.ready = ready
			}
		}
		return request.load
	}
	if demand := s.openingDemands[windowID]; demand != nil && demand.key == key && demand.images == images &&
		!demand.failed && demand.load.Status().Phase != ArtworkFailed {
		if ready != nil && demand.load.OpeningStatus().Phase == ArtworkLoading {
			demand.ready = ready
		}
		return demand.load
	}
	s.cancelWorkspaceLocked(windowID)
	defer s.pumpOpeningLocked()
	if key.Base == "" || (!images.Title && !images.Relief && !images.Opening) {
		return nil
	}
	load := &WorkspaceLoad{artworkCompletion: newArtworkCompletion(), hires: newArtworkCompletion()}
	if images.Opening {
		s.demandOpeningLocked(windowID, load, key, images, ready)
	} else {
		load.hires.cancel()
	}
	if images.Title {
		title, _ := s.cachedSmallLocked(key, thumbnail)
		load.title.Store(title)
	}
	if images.Relief {
		sheet, _ := s.cachedSmallLocked(key, relief)
		load.relief.Store(sheet)
	}
	if (!images.Title || load.title.Load() != nil) && (!images.Relief || load.relief.Load() != nil) {
		load.complete(nil)
		return load
	}
	if s.workspaceRequests == nil {
		s.workspaceRequests = make(map[string]*workspaceRequest)
	}
	s.smallRequestOrder++
	s.workspaceRequests[windowID] = &workspaceRequest{
		load: load, windowID: windowID, key: key, images: images, ready: ready, order: s.smallRequestOrder,
	}
	s.startThumbnailWorkerLocked()
	return load
}

func (s *Store) CancelWorkspace(windowID string) {
	s.mu.Lock()
	s.cancelWorkspaceLocked(windowID)
	s.pumpOpeningLocked()
	s.mu.Unlock()
}

func (s *Store) cancelWorkspaceLocked(windowID string) {
	if request := s.workspaceRequests[windowID]; request != nil {
		delete(s.workspaceRequests, windowID)
		request.load.cancel()
	}
	s.dropOpeningLocked(windowID)
}

func (s *Store) loadWorkspaceArt(request *workspaceRequest) {
	title, sheet := request.load.Images()
	var titleErr, sheetErr error
	if request.images.Title && title == nil {
		title, titleErr = s.loadSmall(request.key, thumbnail, true)
	}

	s.mu.Lock()
	current := s.workspaceRequests[request.windowID] == request
	s.mu.Unlock()
	if !current {
		return
	}
	if request.images.Relief && sheet == nil {
		sheet, sheetErr = s.loadSmall(request.key, relief, true)
	}

	s.mu.Lock()
	var ready func()
	if s.workspaceRequests[request.windowID] == request {
		delete(s.workspaceRequests, request.windowID)
		request.load.title.Store(title)
		request.load.relief.Store(sheet)
		request.load.complete(errors.Join(titleErr, sheetErr))
		ready = request.ready
	}
	s.mu.Unlock()
	if ready != nil {
		ready()
	}
}
