package nativeui

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/desktop"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	feedbackAppData = "MGG_TEST_FEEDBACK_APP_DATA"
	feedbackGuard   = 2 * time.Minute
)

func feedbackApp(t *testing.T) bool {
	t.Helper()
	if os.Getenv(feedbackAppData) != "" {
		return true
	}
	if runtime.GOOS != "darwin" {
		t.Skip("feedback fixture needs a macOS AppKit session")
	}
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
		opts.Content = ui.View(func(*ui.Context) {})
		win := mygo.NewWindow(opts)
		w = &Window{host: host, win: win, ctx: desktop.WithWindow(context.Background(), win)}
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

type feedbackAppBudget struct {
	remaining time.Duration
	reserve   time.Duration
	margin    time.Duration
	child     time.Duration
	parent    time.Duration
}

func feedbackAppBudgetAt(now, deadline time.Time) feedbackAppBudget {
	remaining := feedbackGuard
	if !deadline.IsZero() {
		remaining = deadline.Sub(now)
	}
	reserve := min(15*time.Second, remaining/4)
	margin := min(10*time.Second, remaining/4)
	return feedbackAppBudget{
		remaining: remaining,
		reserve:   reserve,
		margin:    margin,
		child:     remaining - reserve - margin,
		parent:    remaining - reserve,
	}
}

func TestFeedbackAppBudget(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		name      string
		deadline  time.Time
		remaining time.Duration
		reserve   time.Duration
		margin    time.Duration
		child     time.Duration
		parent    time.Duration
	}{
		{name: "no deadline", remaining: 2 * time.Minute, reserve: 15 * time.Second, margin: 10 * time.Second, child: 95 * time.Second, parent: 105 * time.Second},
		{name: "2 minutes", deadline: now.Add(2 * time.Minute), remaining: 2 * time.Minute, reserve: 15 * time.Second, margin: 10 * time.Second, child: 95 * time.Second, parent: 105 * time.Second},
		{name: "31 seconds", deadline: now.Add(31 * time.Second), remaining: 31 * time.Second, reserve: 7750 * time.Millisecond, margin: 7750 * time.Millisecond, child: 15500 * time.Millisecond, parent: 23250 * time.Millisecond},
		{name: "23 seconds", deadline: now.Add(23 * time.Second), remaining: 23 * time.Second, reserve: 5750 * time.Millisecond, margin: 5750 * time.Millisecond, child: 11500 * time.Millisecond, parent: 17250 * time.Millisecond},
		{name: "15 seconds", deadline: now.Add(15 * time.Second), remaining: 15 * time.Second, reserve: 3750 * time.Millisecond, margin: 3750 * time.Millisecond, child: 7500 * time.Millisecond, parent: 11250 * time.Millisecond},
		{name: "2 seconds", deadline: now.Add(2 * time.Second), remaining: 2 * time.Second, reserve: 500 * time.Millisecond, margin: 500 * time.Millisecond, child: time.Second, parent: 1500 * time.Millisecond},
		{name: "0", deadline: now, reserve: 0, margin: 0, child: 0, parent: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := feedbackAppBudgetAt(now, test.deadline)
			want := feedbackAppBudget{remaining: test.remaining, reserve: test.reserve, margin: test.margin, child: test.child, parent: test.parent}
			if got != want {
				t.Fatalf("feedback app budget = %+v, want %+v", got, want)
			}
		})
	}
}

func feedbackTimeout(t *testing.T) time.Duration {
	t.Helper()
	if deadline, ok := t.Deadline(); ok {
		return time.Until(deadline)
	}
	return feedbackGuard
}

func feedbackContext(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(t.Context(), feedbackTimeout(t))
}

func waitForSessionWrites(t *testing.T, host *workspace.Service) {
	t.Helper()
	if !host.WaitForSessionWrites(feedbackTimeout(t)) {
		t.Fatal("session writes did not finish")
	}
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

func waitForFeedbackEvent(t *testing.T, event <-chan struct{}, failure string) {
	t.Helper()
	ctx, cancel := feedbackContext(t)
	defer cancel()
	select {
	case <-event:
	case <-ctx.Done():
		t.Fatal(failure)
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
