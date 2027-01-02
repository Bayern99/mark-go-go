package appupdate

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

type fakeCandidate struct {
	info    ReleaseInfo
	install func(ctx context.Context, progress func(downloaded, total int64)) error
	calls   atomic.Int32
}

func (c *fakeCandidate) Info() ReleaseInfo {
	return c.info
}

func (c *fakeCandidate) Install(ctx context.Context, progress func(downloaded, total int64)) error {
	c.calls.Add(1)
	if c.install != nil {
		return c.install(ctx, progress)
	}
	return nil
}

type fakeBackend struct {
	mu            sync.Mutex
	current       string
	enabled       bool
	checkFn       func(ctx context.Context) (Candidate, error)
	checkCalls    int
	rolledBack    string
	rolledCalls   int
	relaunchCalls int
}

func (b *fakeBackend) CurrentVersion() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.current
}

func (b *fakeBackend) Enabled() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.enabled
}

func (b *fakeBackend) Check(ctx context.Context) (Candidate, error) {
	b.mu.Lock()
	b.checkCalls++
	fn := b.checkFn
	b.mu.Unlock()
	if fn == nil {
		return nil, nil
	}
	return fn(ctx)
}

func (b *fakeBackend) RolledBack() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rolledCalls++
	return b.rolledBack
}

func (b *fakeBackend) Relaunch() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.relaunchCalls++
}

func (b *fakeBackend) setEnabled(v bool) {
	b.mu.Lock()
	b.enabled = v
	b.mu.Unlock()
}

func (b *fakeBackend) counts() (int, int, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.checkCalls, b.rolledCalls, b.relaunchCalls
}

func sequenceClock() func() time.Time {
	var tick atomic.Int64
	base := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	return func() time.Time {
		n := tick.Add(1)
		return base.Add(time.Duration(n) * time.Millisecond)
	}
}

func TestCheckManualUpToDateFirstAndRepeat(t *testing.T) {
	b := &fakeBackend{current: "27.1", enabled: true}
	s := NewService(b, WithClock(sequenceClock()), WithReleasesURL("https://example.test/releases"))

	if got := s.Snapshot(); got.Phase != PhaseIdle || got.CurrentVersion != "27.1" || got.ReleasesURL != "https://example.test/releases" {
		t.Fatalf("initial snapshot = %+v", got)
	}

	first := s.CheckManual(context.Background())
	if first.Phase != PhaseUpToDate || first.RepeatUpToDate || first.CheckedAt.IsZero() || first.HasCandidate {
		t.Fatalf("first manual check = %+v", first)
	}
	second := s.CheckManual(context.Background())
	if second.Phase != PhaseUpToDate || !second.RepeatUpToDate || !second.CheckedAt.After(first.CheckedAt) {
		t.Fatalf("second manual check = %+v", second)
	}
}

func TestCheckManualCandidateAndErrors(t *testing.T) {
	when := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cand := &fakeCandidate{info: ReleaseInfo{Version: "28.0", Notes: "notes", Date: when}}
	b := &fakeBackend{current: "27.0", enabled: true, checkFn: func(ctx context.Context) (Candidate, error) {
		return cand, nil
	}}
	s := NewService(b)

	snap := s.CheckManual(context.Background())
	if snap.Phase != PhaseAvailable || snap.Version != "28.0" || snap.Notes != "notes" || !snap.PublishedAt.Equal(when) || !snap.HasCandidate {
		t.Fatalf("available snapshot = %+v", snap)
	}

	b.checkFn = func(ctx context.Context) (Candidate, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	canceled := s.CheckManual(ctx)
	if canceled.Phase != PhaseAvailable || canceled.Version != "28.0" || !canceled.HasCandidate {
		t.Fatalf("canceled with candidate = %+v", canceled)
	}

	b.checkFn = func(ctx context.Context) (Candidate, error) {
		return nil, errors.New("offline")
	}
	failed := s.CheckManual(context.Background())
	if failed.Phase != PhaseError || failed.ErrorSummary != "Could not check for updates." || failed.ErrorDetail != "offline" {
		t.Fatalf("failed check = %+v", failed)
	}

	b.checkFn = func(ctx context.Context) (Candidate, error) {
		return nil, fmt.Errorf("wrapped: %w", mygo.ErrUpdatesDisabled)
	}
	disabled := s.CheckManual(context.Background())
	if disabled.Phase != PhaseUnsupported || disabled.HasCandidate || disabled.Version != "" {
		t.Fatalf("disabled check = %+v", disabled)
	}
}

func TestCheckBackgroundModeB(t *testing.T) {
	candA := &fakeCandidate{info: ReleaseInfo{Version: "28.1", Notes: "A"}}
	candB := &fakeCandidate{info: ReleaseInfo{Version: "28.2", Notes: "B"}}

	t.Run("quiet failure stays idle", func(t *testing.T) {
		b := &fakeBackend{current: "28.0", enabled: true, checkFn: func(ctx context.Context) (Candidate, error) {
			return nil, errors.New("network down")
		}}
		s := NewService(b)
		snap, notify := s.CheckBackground(context.Background())
		if notify || snap.Phase != PhaseIdle || snap.ErrorSummary != "" || snap.ErrorDetail != "" {
			t.Fatalf("background failure = (%+v, %v)", snap, notify)
		}
	})

	t.Run("notifies once per version without install", func(t *testing.T) {
		current := Candidate(candA)
		b := &fakeBackend{current: "28.0", enabled: true, checkFn: func(ctx context.Context) (Candidate, error) {
			return current, nil
		}}
		s := NewService(b)
		snap, notify := s.CheckBackground(context.Background())
		if !notify || snap.Phase != PhaseAvailable || snap.Version != "28.1" || candA.calls.Load() != 0 {
			t.Fatalf("first background = (%+v, %v), install calls %d", snap, notify, candA.calls.Load())
		}

		b.checkFn = func(ctx context.Context) (Candidate, error) { return nil, nil }
		if up := s.CheckManual(context.Background()); up.Phase != PhaseUpToDate {
			t.Fatalf("manual up to date = %+v", up)
		}

		b.checkFn = func(ctx context.Context) (Candidate, error) { return candA, nil }
		snap, notify = s.CheckBackground(context.Background())
		if notify || snap.Version != "28.1" {
			t.Fatalf("repeat same version = (%+v, %v)", snap, notify)
		}

		b.checkFn = func(ctx context.Context) (Candidate, error) { return nil, nil }
		s.CheckManual(context.Background())

		b.checkFn = func(ctx context.Context) (Candidate, error) { return candB, nil }
		snap, notify = s.CheckBackground(context.Background())
		if !notify || snap.Version != "28.2" || candB.calls.Load() != 0 {
			t.Fatalf("newer version = (%+v, %v)", snap, notify)
		}

		snap, notify = s.CheckBackground(context.Background())
		if notify || s.Snapshot().Phase != PhaseAvailable {
			t.Fatalf("background in available = (%+v, %v)", snap, notify)
		}
	})

	t.Run("up to date result", func(t *testing.T) {
		b := &fakeBackend{current: "28.0", enabled: true}
		s := NewService(b)
		snap, notify := s.CheckBackground(context.Background())
		if notify || snap.Phase != PhaseUpToDate || snap.CheckedAt.IsZero() || snap.RepeatUpToDate {
			t.Fatalf("background up to date = (%+v, %v)", snap, notify)
		}
	})

	t.Run("does not clobber concurrent manual check", func(t *testing.T) {
		bgStarted := make(chan struct{})
		bgRelease := make(chan struct{})
		var calls atomic.Int32
		b := &fakeBackend{current: "28.0", enabled: true, checkFn: func(ctx context.Context) (Candidate, error) {
			if calls.Add(1) == 1 {
				close(bgStarted)
				<-bgRelease
				return candA, nil
			}
			return candB, nil
		}}
		s := NewService(b)
		bgDone := make(chan bool, 1)
		go func() {
			_, notify := s.CheckBackground(context.Background())
			bgDone <- notify
		}()
		<-bgStarted

		manual := s.CheckManual(context.Background())
		if manual.Phase != PhaseAvailable || manual.Version != candB.info.Version {
			t.Fatalf("manual result = %+v", manual)
		}
		close(bgRelease)
		if bgNotify := <-bgDone; bgNotify {
			t.Fatal("stale background check reported notify=true")
		}
		if after := s.Snapshot(); after.Phase != PhaseAvailable || after.Version != candB.info.Version {
			t.Fatalf("background clobbered manual result: %+v", after)
		}
	})
}

func TestDownloadProgressCoalescing(t *testing.T) {
	total := int64(200 * 1024)
	boundary := int64(100 + 64*1024)
	cand := &fakeCandidate{info: ReleaseInfo{Version: "29.0"}, install: func(ctx context.Context, progress func(int64, int64)) error {
		progress(100, total)
		for i := int64(101); i < boundary; i++ {
			progress(i, total)
		}
		progress(boundary, total)
		for i := boundary + 1; i < total; i += 64 {
			progress(i, total)
		}
		progress(total, total)
		return nil
	}}
	b := &fakeBackend{current: "28.0", enabled: true, checkFn: func(ctx context.Context) (Candidate, error) {
		return cand, nil
	}}
	s := NewService(b)
	s.CheckManual(context.Background())

	var mu sync.Mutex
	var downloading []Snapshot
	s.Subscribe(func(snap Snapshot) {
		if snap.Phase == PhaseDownloading {
			mu.Lock()
			downloading = append(downloading, snap)
			mu.Unlock()
		}
	})

	done := s.Download(context.Background())
	if done.Phase != PhaseReady || done.Downloaded != total || done.Total != total || !done.HasCandidate {
		t.Fatalf("download result = %+v", done)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []int64{0, 100, boundary}
	last := boundary
	for i := boundary + 1; i < total; i += 64 {
		if i-last >= 64*1024 {
			want = append(want, i)
			last = i
		}
	}
	want = append(want, total)
	if len(downloading) != len(want) {
		t.Fatalf("expected %d downloading notifications, got %d: %+v", len(want), len(downloading), downloading)
	}
	for i, w := range want {
		if downloading[i].Downloaded != w || downloading[i].Total != total && i > 0 {
			t.Fatalf("downloading[%d] = (%d, %d), want (%d, %d)", i, downloading[i].Downloaded, downloading[i].Total, w, total)
		}
	}
}

func TestDownloadProgressResetsAfterFallback(t *testing.T) {
	deltaTotal := int64(80 * 1024)
	fullTotal := int64(160 * 1024)
	cand := &fakeCandidate{info: ReleaseInfo{Version: "29.0"}, install: func(ctx context.Context, progress func(int64, int64)) error {
		progress(70*1024, deltaTotal)
		progress(0, fullTotal)
		progress(64*1024, fullTotal)
		progress(fullTotal, fullTotal)
		return nil
	}}
	b := &fakeBackend{current: "28.0", enabled: true, checkFn: func(ctx context.Context) (Candidate, error) {
		return cand, nil
	}}
	s := NewService(b)
	s.CheckManual(context.Background())

	var mu sync.Mutex
	var seen []Snapshot
	s.Subscribe(func(snap Snapshot) {
		if snap.Phase == PhaseDownloading {
			mu.Lock()
			seen = append(seen, snap)
			mu.Unlock()
		}
	})

	done := s.Download(context.Background())
	if done.Phase != PhaseReady || done.Downloaded != fullTotal || done.Total != fullTotal {
		t.Fatalf("fallback download = %+v", done)
	}
	mu.Lock()
	defer mu.Unlock()
	want := [][2]int64{{0, 0}, {70 * 1024, deltaTotal}, {0, fullTotal}, {64 * 1024, fullTotal}, {fullTotal, fullTotal}}
	if len(seen) != len(want) {
		t.Fatalf("notifications = %+v, want %v", seen, want)
	}
	for i, w := range want {
		if seen[i].Downloaded != w[0] || seen[i].Total != w[1] {
			t.Fatalf("seen[%d] = (%d, %d), want (%d, %d)", i, seen[i].Downloaded, seen[i].Total, w[0], w[1])
		}
	}
}

func TestDownloadCancellationAndRetry(t *testing.T) {
	t.Run("cancel returns to available", func(t *testing.T) {
		entered := make(chan struct{})
		cand := &fakeCandidate{info: ReleaseInfo{Version: "29.0"}, install: func(ctx context.Context, progress func(int64, int64)) error {
			progress(100, 1000)
			close(entered)
			<-ctx.Done()
			return ctx.Err()
		}}
		b := &fakeBackend{current: "28.0", enabled: true, checkFn: func(ctx context.Context) (Candidate, error) {
			return cand, nil
		}}
		s := NewService(b)
		s.CheckManual(context.Background())

		resultCh := make(chan Snapshot, 1)
		go func() { resultCh <- s.Download(context.Background()) }()
		<-entered
		s.CancelDownload()
		snap := <-resultCh
		if snap.Phase != PhaseAvailable || snap.Downloaded != 0 || snap.Total != 0 || !snap.HasCandidate || snap.ErrorSummary != "" {
			t.Fatalf("after cancel = %+v", snap)
		}
		if s.Restart() {
			t.Fatal("Restart succeeded when not ready")
		}
	})

	t.Run("error keeps candidate and retry reaches ready", func(t *testing.T) {
		attempts := 0
		cand := &fakeCandidate{info: ReleaseInfo{Version: "29.0"}, install: func(ctx context.Context, progress func(int64, int64)) error {
			attempts++
			if attempts == 1 {
				progress(10, 100)
				return errors.New("disk full")
			}
			progress(50, 50)
			return nil
		}}
		b := &fakeBackend{current: "28.0", enabled: true, checkFn: func(ctx context.Context) (Candidate, error) {
			return cand, nil
		}}
		s := NewService(b)
		s.CheckManual(context.Background())

		if s.Restart() {
			t.Fatal("Restart succeeded before ready")
		}
		failed := s.Download(context.Background())
		if failed.Phase != PhaseError || failed.ErrorSummary != "Could not install the update." || failed.ErrorDetail != "disk full" || !failed.HasCandidate || !failed.DownloadFailed {
			t.Fatalf("failed download = %+v", failed)
		}

		ready := s.Download(context.Background())
		if ready.Phase != PhaseReady || ready.Downloaded != 50 || ready.Total != 50 || !ready.HasCandidate || ready.DownloadFailed {
			t.Fatalf("retry download = %+v", ready)
		}
		if !s.Restart() {
			t.Fatal("Restart should succeed from PhaseReady")
		}
		_, _, relaunches := b.counts()
		if relaunches != 1 {
			t.Fatalf("relaunch calls = %d, want 1", relaunches)
		}
	})
}

func TestUnsupportedAndRolledBack(t *testing.T) {
	b := &fakeBackend{current: "28.0", enabled: false, rolledBack: "27.9"}
	s := NewService(b)
	if s.Snapshot().Phase != PhaseUnsupported {
		t.Fatalf("expected unsupported initial phase")
	}
	snap := s.CheckManual(context.Background())
	if snap.Phase != PhaseUnsupported {
		t.Fatalf("unsupported manual check = %+v", snap)
	}
	if checks, _, _ := b.counts(); checks != 0 {
		t.Fatalf("backend.Check called %d times on disabled backend", checks)
	}
	if bg, notify := s.CheckBackground(context.Background()); notify || bg.Phase != PhaseUnsupported {
		t.Fatalf("disabled background = (%+v, %v)", bg, notify)
	}

	notified := 0
	s.Subscribe(func(snap Snapshot) {
		if snap.RolledBackVersion == "27.9" {
			notified++
		}
	})
	if got := s.TakeRolledBack(); got != "27.9" {
		t.Fatalf("first TakeRolledBack = %q", got)
	}
	if got := s.TakeRolledBack(); got != "" {
		t.Fatalf("second TakeRolledBack = %q", got)
	}
	if notified != 1 {
		t.Fatalf("rolled back notifications = %d, want 1", notified)
	}
	if s.Snapshot().RolledBackVersion != "27.9" {
		t.Fatal("RolledBackVersion not retained in snapshot")
	}
	if _, rolls, _ := b.counts(); rolls != 1 {
		t.Fatalf("backend.RolledBack called %d times, want 1", rolls)
	}
}

func TestLabelsAndNilSubscriber(t *testing.T) {
	cases := []struct {
		snap Snapshot
		menu string
		cmd  string
	}{
		{Snapshot{Phase: PhaseReady}, "Restart to Update…", "Restart to Update…"},
		{Snapshot{Phase: PhaseDownloading}, "Downloading Update…", "Check for Updates…"},
		{Snapshot{Phase: PhaseChecking}, "Checking for Updates…", "Check for Updates…"},
		{Snapshot{Phase: PhaseAvailable, Version: "1.2"}, "Update Available (1.2)…", "View Update (1.2)…"},
		{Snapshot{Phase: PhaseAvailable}, "Update Available…", "View Update…"},
		{Snapshot{Phase: PhaseIdle}, "Check for Updates…", "Check for Updates…"},
		{Snapshot{Phase: PhaseError}, "Check for Updates…", "Check for Updates…"},
	}
	for _, tc := range cases {
		if got := MenuLabel(tc.snap); got != tc.menu {
			t.Errorf("MenuLabel(%+v) = %q, want %q", tc.snap, got, tc.menu)
		}
		if got := CommandLabel(tc.snap); got != tc.cmd {
			t.Errorf("CommandLabel(%+v) = %q, want %q", tc.snap, got, tc.cmd)
		}
	}

	s := NewService(&fakeBackend{enabled: true})
	unsub := s.Subscribe(nil)
	unsub()
	unsub()
	unsub2 := s.Subscribe(func(Snapshot) {})
	unsub2()
	unsub2()
}

func TestConcurrentSubscribersRaceAndMonotonicOrder(t *testing.T) {
	b := &fakeBackend{current: "28.0", enabled: true}
	s := NewService(b, WithClock(sequenceClock()))

	const numSubs = 6
	logs := make([][]time.Time, numSubs)
	var mu sync.Mutex
	unsubs := make([]func(), numSubs)
	for i := 0; i < numSubs; i++ {
		idx := i
		var once sync.Once
		unsubs[i] = s.Subscribe(func(snap Snapshot) {
			_ = s.Snapshot()
			once.Do(func() {
				extraUnsub := s.Subscribe(func(Snapshot) {
					_ = s.Snapshot()
				})
				extraUnsub()
			})
			if snap.Phase == PhaseUpToDate {
				mu.Lock()
				logs[idx] = append(logs[idx], snap.CheckedAt)
				mu.Unlock()
			}
		})
	}

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				s.CheckManual(context.Background())
				_ = s.Snapshot()
			}
		}()
	}
	wg.Wait()

	for _, unsub := range unsubs {
		unsub()
	}
	for idx, times := range logs {
		if len(times) == 0 {
			t.Fatalf("subscriber %d received no up-to-date notifications", idx)
		}
		for i := 1; i < len(times); i++ {
			if !times[i].After(times[i-1]) {
				t.Fatalf("subscriber %d out-of-order delivery at %d: %v then %v", idx, i, times[i-1], times[i])
			}
		}
	}
}
