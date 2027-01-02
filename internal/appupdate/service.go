package appupdate

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const (
	AutoCheckPreference = "mgo.updates.autoCheck"
	DefaultReleasesURL  = "https://github.com/Bayern99/mark-go-go/releases/latest"
)

type Phase string

const (
	PhaseIdle        Phase = "idle"
	PhaseUnsupported Phase = "unsupported"
	PhaseChecking    Phase = "checking"
	PhaseUpToDate    Phase = "up_to_date"
	PhaseAvailable   Phase = "available"
	PhaseDownloading Phase = "downloading"
	PhaseReady       Phase = "ready"
	PhaseError       Phase = "error"
)

type ReleaseInfo struct {
	Version string
	Notes   string
	Date    time.Time
}

type Candidate interface {
	Info() ReleaseInfo
	Install(ctx context.Context, progress func(downloaded, total int64)) error
}

type Backend interface {
	CurrentVersion() string
	Enabled() bool
	Check(ctx context.Context) (Candidate, error)
	RolledBack() string
	Relaunch()
}

type Snapshot struct {
	Phase             Phase
	CurrentVersion    string
	Version           string
	Notes             string
	PublishedAt       time.Time
	Downloaded        int64
	Total             int64
	CheckedAt         time.Time
	RepeatUpToDate    bool
	RolledBackVersion string
	ErrorSummary      string
	ErrorDetail       string
	ReleasesURL       string
	HasCandidate      bool
	DownloadFailed    bool
}

type Option func(*Service)

func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

func WithReleasesURL(url string) Option {
	return func(s *Service) {
		s.snap.ReleasesURL = url
	}
}

type notification struct {
	seq       uint64
	snap      Snapshot
	listeners []func(Snapshot)
}

type Service struct {
	mu sync.Mutex

	backend Backend
	now     func() time.Time
	snap    Snapshot
	cand    Candidate

	rev             uint64
	bgChecking      bool
	notifiedVersion string

	downloadSeq    uint64
	downloadToken  uint64
	downloadCancel context.CancelFunc

	rolledBackChecked bool

	listeners    map[int]func(Snapshot)
	nextListener int
	seq          uint64
	notifyMu     sync.Mutex
	queue        []notification
	delivering   bool
}

func NewService(backend Backend, opts ...Option) *Service {
	phase := PhaseUnsupported
	if backend.Enabled() {
		phase = PhaseIdle
	}
	s := &Service{
		backend:   backend,
		now:       time.Now,
		listeners: make(map[int]func(Snapshot)),
		snap: Snapshot{
			Phase:          phase,
			CurrentVersion: backend.CurrentVersion(),
			ReleasesURL:    DefaultReleasesURL,
		},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func NewDefaultService() *Service {
	return NewService(NewDefaultBackend())
}

func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap
}

func (s *Service) Subscribe(fn func(Snapshot)) func() {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	s.nextListener++
	id := s.nextListener
	s.listeners[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.listeners, id)
		s.mu.Unlock()
	}
}

func (s *Service) notifyLocked() bool {
	if len(s.listeners) == 0 {
		return false
	}
	subs := make([]func(Snapshot), 0, len(s.listeners))
	for _, fn := range s.listeners {
		subs = append(subs, fn)
	}
	s.notifyMu.Lock()
	defer s.notifyMu.Unlock()
	s.seq++
	s.queue = append(s.queue, notification{seq: s.seq, snap: s.snap, listeners: subs})
	if s.delivering {
		return false
	}
	s.delivering = true
	return true
}

func (s *Service) runDelivery() {
	for {
		s.notifyMu.Lock()
		if len(s.queue) == 0 {
			s.delivering = false
			s.notifyMu.Unlock()
			return
		}
		item := s.queue[0]
		s.queue[0] = notification{}
		s.queue = s.queue[1:]
		s.notifyMu.Unlock()

		for _, fn := range item.listeners {
			fn(item.snap)
		}
	}
}

func (s *Service) bumpRevLocked() {
	s.rev++
}

func (s *Service) clearCandidateLocked() {
	s.cand = nil
	s.snap.HasCandidate = false
	s.snap.Version = ""
	s.snap.Notes = ""
	s.snap.PublishedAt = time.Time{}
	s.snap.Downloaded = 0
	s.snap.Total = 0
	s.snap.DownloadFailed = false
}

func (s *Service) storeCandidateLocked(cand Candidate) {
	info := cand.Info()
	s.cand = cand
	s.snap.Phase = PhaseAvailable
	s.snap.Version = info.Version
	s.snap.Notes = info.Notes
	s.snap.PublishedAt = info.Date
	s.snap.HasCandidate = true
	s.snap.RepeatUpToDate = false
	s.snap.Downloaded = 0
	s.snap.Total = 0
	s.snap.ErrorSummary = ""
	s.snap.ErrorDetail = ""
	s.snap.DownloadFailed = false
}

func (s *Service) TakeRolledBack() string {
	s.mu.Lock()
	if s.rolledBackChecked {
		s.mu.Unlock()
		return ""
	}
	s.rolledBackChecked = true
	v := s.backend.RolledBack()
	if v == "" {
		s.mu.Unlock()
		return ""
	}
	s.snap.RolledBackVersion = v
	s.bumpRevLocked()
	start := s.notifyLocked()
	s.mu.Unlock()
	if start {
		s.runDelivery()
	}
	return v
}

func (s *Service) CheckManual(ctx context.Context) Snapshot {
	s.mu.Lock()
	if !s.backend.Enabled() {
		prev := s.snap
		s.clearCandidateLocked()
		s.snap.Phase = PhaseUnsupported
		s.bumpRevLocked()
		var start bool
		if s.snap != prev {
			start = s.notifyLocked()
		}
		snap := s.snap
		s.mu.Unlock()
		if start {
			s.runDelivery()
		}
		return snap
	}
	switch s.snap.Phase {
	case PhaseChecking, PhaseDownloading, PhaseReady:
		snap := s.snap
		s.mu.Unlock()
		return snap
	}
	prevPhase := s.snap.Phase
	wasUpToDate := prevPhase == PhaseUpToDate
	hasCand := s.cand != nil

	s.snap.Phase = PhaseChecking
	s.snap.ErrorSummary = ""
	s.snap.ErrorDetail = ""
	s.snap.DownloadFailed = false
	s.snap.RepeatUpToDate = false
	s.bumpRevLocked()
	start := s.notifyLocked()
	s.mu.Unlock()
	if start {
		s.runDelivery()
	}

	cand, err := s.backend.Check(ctx)

	s.mu.Lock()
	switch {
	case err != nil && errors.Is(err, mygo.ErrUpdatesDisabled):
		s.clearCandidateLocked()
		s.snap.Phase = PhaseUnsupported
	case err != nil && ctx.Err() == context.Canceled && errors.Is(err, context.Canceled):
		if hasCand {
			s.snap.Phase = PhaseAvailable
		} else {
			s.snap.Phase = PhaseIdle
		}
	case err != nil:
		s.snap.Phase = PhaseError
		s.snap.ErrorSummary = "Could not check for updates."
		s.snap.ErrorDetail = err.Error()
	case cand == nil:
		s.clearCandidateLocked()
		s.snap.Phase = PhaseUpToDate
		s.snap.CheckedAt = s.now()
		s.snap.RepeatUpToDate = wasUpToDate
	default:
		s.storeCandidateLocked(cand)
	}
	s.bumpRevLocked()
	start = s.notifyLocked()
	snap := s.snap
	s.mu.Unlock()
	if start {
		s.runDelivery()
	}
	return snap
}

func (s *Service) CheckBackground(ctx context.Context) (Snapshot, bool) {
	if !s.backend.Enabled() {
		return s.Snapshot(), false
	}
	s.mu.Lock()
	if s.bgChecking || (s.snap.Phase != PhaseIdle && s.snap.Phase != PhaseUpToDate) {
		snap := s.snap
		s.mu.Unlock()
		return snap, false
	}
	s.bgChecking = true
	rev := s.rev
	s.mu.Unlock()

	cand, err := s.backend.Check(ctx)

	s.mu.Lock()
	s.bgChecking = false
	if (s.snap.Phase != PhaseIdle && s.snap.Phase != PhaseUpToDate) || s.rev != rev {
		snap := s.snap
		s.mu.Unlock()
		return snap, false
	}
	if err != nil {
		snap := s.snap
		s.mu.Unlock()
		return snap, false
	}
	if cand == nil {
		s.clearCandidateLocked()
		s.snap.Phase = PhaseUpToDate
		s.snap.CheckedAt = s.now()
		s.snap.RepeatUpToDate = false
		s.bumpRevLocked()
		start := s.notifyLocked()
		snap := s.snap
		s.mu.Unlock()
		if start {
			s.runDelivery()
		}
		return snap, false
	}
	info := cand.Info()
	s.storeCandidateLocked(cand)
	shouldNotify := s.notifiedVersion != info.Version
	if shouldNotify {
		s.notifiedVersion = info.Version
	}
	s.bumpRevLocked()
	start := s.notifyLocked()
	snap := s.snap
	s.mu.Unlock()
	if start {
		s.runDelivery()
	}
	return snap, shouldNotify
}

func (s *Service) Download(ctx context.Context) Snapshot {
	s.mu.Lock()
	if s.cand == nil || (s.snap.Phase != PhaseAvailable && s.snap.Phase != PhaseError) {
		snap := s.snap
		s.mu.Unlock()
		return snap
	}
	cand := s.cand
	downloadCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.downloadSeq++
	token := s.downloadSeq
	s.downloadToken = token
	s.downloadCancel = cancel

	s.snap.Phase = PhaseDownloading
	s.snap.Downloaded = 0
	s.snap.Total = 0
	s.snap.ErrorSummary = ""
	s.snap.ErrorDetail = ""
	s.snap.DownloadFailed = false
	s.bumpRevLocked()
	start := s.notifyLocked()
	s.mu.Unlock()
	if start {
		s.runDelivery()
	}

	var lastNotified int64
	hasProgress := false
	progress := func(downloaded, total int64) {
		s.mu.Lock()
		if s.downloadToken != token || s.snap.Phase != PhaseDownloading {
			s.mu.Unlock()
			return
		}
		prevTotal := s.snap.Total
		resetProgress := hasProgress && downloaded < lastNotified
		if resetProgress {
			lastNotified = 0
		}
		s.snap.Downloaded = downloaded
		s.snap.Total = total
		shouldNotify := !hasProgress ||
			resetProgress ||
			(total > 0 && downloaded >= total) ||
			downloaded-lastNotified >= 64*1024 ||
			(prevTotal == 0 && total > 0)
		var pstart bool
		if shouldNotify {
			hasProgress = true
			lastNotified = downloaded
			pstart = s.notifyLocked()
		}
		s.mu.Unlock()
		if pstart {
			s.runDelivery()
		}
	}

	err := cand.Install(downloadCtx, progress)

	s.mu.Lock()
	if s.downloadToken == token {
		s.downloadCancel = nil
	}
	if err == nil {
		s.snap.Phase = PhaseReady
		s.snap.Downloaded = s.snap.Total
		s.snap.ErrorSummary = ""
		s.snap.ErrorDetail = ""
		s.snap.DownloadFailed = false
	} else if downloadCtx.Err() == context.Canceled {
		s.snap.Phase = PhaseAvailable
		s.snap.Downloaded = 0
		s.snap.Total = 0
		s.snap.ErrorSummary = ""
		s.snap.ErrorDetail = ""
		s.snap.DownloadFailed = false
	} else {
		s.snap.Phase = PhaseError
		s.snap.ErrorSummary = "Could not install the update."
		s.snap.ErrorDetail = err.Error()
		s.snap.DownloadFailed = true
	}
	s.bumpRevLocked()
	start = s.notifyLocked()
	snap := s.snap
	s.mu.Unlock()
	if start {
		s.runDelivery()
	}
	return snap
}

func (s *Service) CancelDownload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.snap.Phase == PhaseDownloading && s.downloadCancel != nil {
		s.downloadCancel()
	}
}

func (s *Service) Restart() bool {
	s.mu.Lock()
	ready := s.snap.Phase == PhaseReady
	s.mu.Unlock()
	if !ready {
		return false
	}
	s.backend.Relaunch()
	return true
}

func MenuLabel(snap Snapshot) string {
	switch snap.Phase {
	case PhaseReady:
		return "Restart to Update…"
	case PhaseDownloading:
		return "Downloading Update…"
	case PhaseChecking:
		return "Checking for Updates…"
	case PhaseAvailable:
		if snap.Version == "" {
			return "Update Available…"
		}
		return "Update Available (" + snap.Version + ")…"
	default:
		return "Check for Updates…"
	}
}

func CommandLabel(snap Snapshot) string {
	switch snap.Phase {
	case PhaseReady:
		return "Restart to Update…"
	case PhaseAvailable:
		if snap.Version == "" {
			return "View Update…"
		}
		return "View Update (" + snap.Version + ")…"
	default:
		return "Check for Updates…"
	}
}
