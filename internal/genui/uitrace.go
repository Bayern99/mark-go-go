package genui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

type UIEvent struct {
	Event   string
	Verdict string
}

type UITraceRecord struct {
	RunID     string  `json:"runId"`
	TestID    string  `json:"testId"`
	Event     string  `json:"event"`
	ElapsedMs float64 `json:"elapsedMs"`
	Verdict   string  `json:"verdict,omitempty"`
}

var uiTraceIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,150}$`)

var uiTraceVerdicts = map[string]map[string]bool{
	"request":  {"": true},
	"file":     {"": true},
	"chunk":    {"": true},
	"answer":   {"preview": true},
	"action":   {"preview": true, "committed": true},
	"commit":   {"ok": true, "closed": true},
	"retained": {"retained": true, "partial": true, "reset": true},
	"abandon":  {"closed": true, "cancelled": true, "failed": true},
	"verified": {"pass": true},
}

type UITracer struct {
	root string
	now  func() time.Time
	mu   sync.Mutex
	docs map[string]*UIRun
}

type UIRun struct {
	tracer  *UITracer
	runID   string
	testID  string
	started time.Time
	path    string
}

func NewUITracer(root string, now func() time.Time) (*UITracer, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("UI trace root must be an absolute path")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	if now == nil {
		now = time.Now
	}
	return &UITracer{root: root, now: now, docs: map[string]*UIRun{}}, nil
}

func ValidUITraceID(id string) bool {
	return uiTraceIDPattern.MatchString(id)
}

func (t *UITracer) StartRun(documentID, runID, testID string, started time.Time) (*UIRun, error) {
	if !ValidUITraceID(runID) || !ValidUITraceID(testID) {
		return nil, errors.New("invalid runId or testId for UI trace")
	}
	if started.IsZero() {
		started = t.now()
	}
	runDir := filepath.Join(t.root, "runs", runID)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		return nil, err
	}
	uiPath := filepath.Join(runDir, "ui.jsonl")
	f, err := os.OpenFile(uiPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	run := &UIRun{
		tracer:  t,
		runID:   runID,
		testID:  testID,
		started: started,
		path:    uiPath,
	}
	t.mu.Lock()
	if documentID != "" {
		t.docs[documentID] = run
	}
	t.mu.Unlock()
	return run, nil
}

func (t *UITracer) BindDocument(documentID string, run *UIRun) {
	if t == nil || documentID == "" {
		return
	}
	t.mu.Lock()
	if run == nil {
		delete(t.docs, documentID)
	} else {
		t.docs[documentID] = run
	}
	t.mu.Unlock()
}

func (t *UITracer) Record(documentID string, ev UIEvent) error {
	if t == nil || documentID == "" {
		return nil
	}
	t.mu.Lock()
	run := t.docs[documentID]
	t.mu.Unlock()
	if run == nil {
		return nil
	}
	return run.Record(ev)
}

func (r *UIRun) Record(ev UIEvent) error {
	if r == nil || r.tracer == nil {
		return nil
	}
	verdicts, ok := uiTraceVerdicts[ev.Event]
	if !ok {
		return errors.New("invalid UI trace event name")
	}
	if !verdicts[ev.Verdict] {
		return errors.New("invalid UI trace verdict token")
	}
	elapsed := float64(r.tracer.now().Sub(r.started).Microseconds()) / 1000
	if elapsed < 0 {
		elapsed = 0
	}
	rec := UITraceRecord{
		RunID:     r.runID,
		TestID:    r.testID,
		Event:     ev.Event,
		ElapsedMs: elapsed,
		Verdict:   ev.Verdict,
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	r.tracer.mu.Lock()
	defer r.tracer.mu.Unlock()
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(line)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}
