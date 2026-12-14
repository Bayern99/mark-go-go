package nativeui

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/desktop"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var feedbackAppSlots = make(chan struct{}, max(1, min(runtime.GOMAXPROCS(0), 8)))

func feedbackApp(t *testing.T) bool {
	t.Helper()
	if os.Getenv(feedbackAppData) != "" {
		return true
	}
	t.Parallel()
	feedbackAppSlots <- struct{}{}
	defer func() { <-feedbackAppSlots }()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	deadline, _ := t.Deadline()
	budget := feedbackAppBudgetAt(time.Now(), deadline)
	if budget.remaining <= 0 {
		t.Fatalf("feedback app: deadline expired before launch: remaining=%s reserve=%s margin=%s", budget.remaining, budget.reserve, budget.margin)
	}
	if budget.child < time.Second {
		t.Fatalf("feedback app: insufficient launch budget: remaining=%s reserve=%s margin=%s child=%s", budget.remaining, budget.reserve, budget.margin, budget.child)
	}
	ctx, cancel := context.WithTimeout(t.Context(), budget.parent)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run", "^"+t.Name()+"$", "-test.v", "-test.timeout="+budget.child.String())
	cmd.Env = append(os.Environ(), feedbackAppData+"="+t.TempDir())
	log, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("feedback app: %v\n%s", err, log)
	}
	return false
}

func feedbackWorkspace(t *testing.T, mode os.FileMode) (*workspace.Service, *Window) {
	t.Helper()
	host := workspace.NewService()
	host.SetAutosave(mygo.AutosaveOff)
	host.SetDocuments(mygo.NewDocuments(mygo.DocumentsOptions[string]{
		Types: []mygo.DocumentType{{Name: "Markdown", Extensions: []string{"md"}}},
		Read: func(r io.Reader) (string, error) {
			b, err := io.ReadAll(r)
			return string(b), err
		},
		Write:      func(w io.Writer, text string) error { _, err := io.WriteString(w, text); return err },
		Equal:      func(a, b string) bool { return a == b },
		Autosave:   mygo.AutosaveOff,
		NoUntitled: true,
		Window:     host.OpenWindow,
	}))
	var w *Window
	host.CreateWindow = func(opts mygo.WindowOptions) *mygo.Window {
		opts.Hidden = true
		opts.Content = ui.View(func() {})
		win := mygo.NewWindow(opts)
		w = newWindow(host, &nativeWindowSurface{win: win})
		w.win = win
		w.ctx = desktop.WithWindow(context.Background(), win)
		return win
	}
	path := feedbackFile(t, t.TempDir(), "Original.md", "original")
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	if _, err := host.Open(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	var snapshot workspace.WorkspaceSnapshot
	var snapshotErr error
	mygo.RunOnMain(func() {
		snapshot, snapshotErr = host.Snapshot(w.ctx)
		if snapshotErr == nil {
			w.snapshot = snapshot
		}
	})
	if snapshotErr != nil {
		t.Fatal(snapshotErr)
	}
	t.Cleanup(func() {
		mygo.RunOnMain(func() { w.win.Destroy() })
		waitForSessionWrites(t, host)
		host.CloseAgentCache()
	})
	return host, w
}

func TestNavigationAndSearchFollowUnsavedEdits(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, w := feedbackWorkspace(t, 0600)
	doc := mainActive(w)
	waitForFeedback(t, func() bool {
		nav, err := host.NavSnapshot(w.ctx)
		return err == nil && nav.Status == workspace.IndexReady
	})
	for _, step := range []struct {
		name        string
		apply       func(context.Context, string, string) error
		text, title string
	}{
		{"edit", host.Update, "# Field notes\n\n## Chapter\n", "Field notes"},
		{"insert before heading", host.Update, "# Field notes\n\nA new paragraph.\n\n## Chapter\n", "Field notes"},
		{"flush", host.Flush, "# Renamed\n\n## Chapter\n", "Renamed"},
	} {
		if err := step.apply(w.ctx, doc.ID, step.text); err != nil {
			t.Fatal(err)
		}
		nav, err := host.NavSnapshot(w.ctx)
		if err != nil || len(nav.Entries) != 1 || !nav.Entries[0].Edited || nav.Entries[0].Title != step.title {
			t.Fatalf("%s navigation = %+v, %v", step.name, nav, err)
		}
		result, err := host.SetFilter(w.ctx, "Chapter")
		if err != nil || len(result.Hits) != 1 || len(result.Hits[0].Headings) != 1 || result.Hits[0].Headings[0].Offset != strings.Index(step.text, "## Chapter") {
			t.Fatalf("%s search = %+v, %v", step.name, result, err)
		}
	}
	assertFileText(t, doc.Path, "original")
}

func mainSnapshot(w *Window) workspace.WorkspaceSnapshot {
	var snapshot workspace.WorkspaceSnapshot
	mygo.RunOnMain(func() { snapshot = w.snapshot })
	return snapshot
}

func mainActive(w *Window) workspace.DocumentInfo {
	var doc workspace.DocumentInfo
	mygo.RunOnMain(func() { doc = w.Active() })
	return doc
}

func waitForFeedback(t *testing.T, ready func() bool) {
	t.Helper()
	ctx, cancel := feedbackContext(t)
	defer cancel()
	poll := time.NewTicker(time.Millisecond)
	defer poll.Stop()
	for {
		var ok bool
		mygo.RunOnMain(func() { ok = ready() })
		if ok {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("timed out waiting for window feedback")
		case <-poll.C:
		}
	}
}

func waitForSessionWrites(t *testing.T, host *workspace.Service) {
	t.Helper()
	if !host.WaitForSessionWrites(feedbackTimeout(t)) {
		t.Fatal("session writes did not finish")
	}
}

func feedbackFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
