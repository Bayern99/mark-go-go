package nativefeynman

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type researchFixture struct {
	panel   *panel
	work    *sync.WaitGroup
	gate    chan struct{}
	started sync.Once
}

func (f *researchFixture) at(moment time.Time) {
	f.panel.now = func() time.Time { return moment }
}

func (f *researchFixture) start() {
	f.started.Do(func() { close(f.gate) })
}

type researchWorkspace struct {
	root, dataDir, failure string
}

func (w researchWorkspace) WindowWorkspace(context.Context, string) (feynman.WorkspaceRef, error) {
	if w.failure != "" {
		return feynman.WorkspaceRef{}, errors.New(w.failure)
	}
	return feynman.WorkspaceRef{Root: w.root}, nil
}

func (w researchWorkspace) EditableDocument(context.Context, string, string) error { return nil }

func (w researchWorkspace) UserDataDir() string { return w.dataDir }

func fixtureResearchPanel(t *testing.T, cli bool, failure string) *researchFixture {
	t.Helper()
	home, bin := t.TempDir(), t.TempDir()
	if cli {
		placeholder := filepath.Join(bin, "feynman")
		if err := os.WriteFile(placeholder, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	root := fsutil.CanonicalPath(t.TempDir())
	lookup := researchWorkspace{root: root, dataDir: fsutil.CanonicalPath(t.TempDir()), failure: failure}
	manager := feynman.NewResearchManager(lookup)
	t.Cleanup(manager.Close)
	f := &researchFixture{work: &sync.WaitGroup{}, gate: make(chan struct{})}
	f.panel = &panel{
		window:    &nativeui.Window{},
		host:      manager.Host(),
		state:     newPaneState(root),
		collapsed: make(map[string]*ui.Signal[bool]),
		readiness: feynman.CheckReadiness(),
	}
	f.panel.spawnFn = func(run func()) {
		f.work.Add(1)
		go func() {
			defer f.work.Done()
			<-f.gate
			run()
		}()
	}
	return f
}

func (f *researchFixture) settled(t *testing.T, app *ui.Tester, label, pending string) {
	t.Helper()
	button, ok := app.AccessByRole(ui.RoleButton, label)
	if !ok || button.Busy || button.Disabled || app.HasText(pending) {
		t.Fatalf("%s did not end its pending state: %+v, present=%t", label, button, ok)
	}
}

func TestFilesRefreshEndsWithoutFeynmanCLI(t *testing.T) {
	f := fixtureResearchPanel(t, false, "")
	f.at(time.Date(2026, time.March, 8, 12, 4, 5, 0, time.UTC))
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { f.panel.applyPending(); f.panel.files() })
	}, 640, 480)
	app.Frame()
	if err := app.Click("Refresh research artifacts"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	button, ok := app.AccessByRole(ui.RoleButton, "Refresh research artifacts")
	if !ok || !button.Busy || !button.Disabled || !button.Focused || !app.HasText("Refreshing…") {
		t.Fatalf("files refresh pending state = %+v, present=%t", button, ok)
	}
	f.start()
	f.work.Wait()
	app.Frame()
	f.settled(t, app, "Refresh research artifacts", "Refreshing…")
	if !app.HasText("No research files") || !app.HasText("No research files yet") {
		t.Fatalf("files refresh without a CLI did not end in an empty result: %v", app.Texts())
	}
}

func TestFilesRefreshEndsWithTheHostFailure(t *testing.T) {
	f := fixtureResearchPanel(t, false, "The research folder is unavailable.")
	f.at(time.Date(2026, time.March, 8, 12, 4, 5, 0, time.UTC))
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { f.panel.applyPending(); f.panel.files() })
	}, 640, 480)
	app.Frame()
	if err := app.Click("Refresh research artifacts"); err != nil {
		t.Fatal(err)
	}
	f.start()
	f.work.Wait()
	app.Frame()
	f.settled(t, app, "Refresh research artifacts", "Refreshing…")
	if !app.HasText("The research folder is unavailable.") {
		t.Fatalf("files refresh without a CLI did not report its failure: %v", app.Texts())
	}
	if app.HasText("Loading research files…") {
		t.Fatal("files refresh without a CLI is still loading")
	}
}

func TestFilesRefreshFromAnotherWorkspaceIsDropped(t *testing.T) {
	f := fixtureResearchPanel(t, false, "")
	f.at(time.Date(2026, time.March, 8, 12, 4, 5, 0, time.UTC))
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { f.panel.applyPending(); f.panel.files() })
	}, 640, 480)
	app.Frame()
	if err := app.Click("Refresh research artifacts"); err != nil {
		t.Fatal(err)
	}
	f.panel.switchRoot(fsutil.CanonicalPath(t.TempDir()))
	f.start()
	f.work.Wait()
	app.Frame()
	f.settled(t, app, "Refresh research artifacts", "Refreshing…")
	if _, reported := app.AccessByRole(ui.RoleStatus, "No research files"); reported {
		t.Fatalf("a refresh from the previous workspace reported into the current one: %v", app.Texts())
	}
}

func TestAlphaXivListEndsWithoutFeynmanCLI(t *testing.T) {
	f := fixtureResearchPanel(t, false, "")
	f.at(time.Date(2026, time.March, 8, 12, 6, 12, 0, time.UTC))
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { f.panel.applyPending(); f.panel.alphaXiv() })
	}, 800, 700)
	app.Frame()
	if err := app.Click("alphaXiv annotation list"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	button, ok := app.AccessByRole(ui.RoleButton, "alphaXiv annotation list")
	if !ok || !button.Busy || !button.Disabled || !button.Focused || !app.HasText("Listing…") {
		t.Fatalf("alphaXiv list pending state = %+v, present=%t", button, ok)
	}
	f.start()
	f.work.Wait()
	app.Frame()
	f.settled(t, app, "alphaXiv annotation list", "Listing…")
	reason := "The Feynman CLI executable feynman was not found. Install Feynman CLI using the installation guide."
	if !app.HasText(reason) {
		t.Fatalf("alphaXiv list without a CLI did not report why it failed: %v", app.Texts())
	}
}

func TestDiagnosticsActionsEndWithAPlaceholderCLI(t *testing.T) {
	tests := []struct{ name, label, pending, result string }{
		{name: "refresh", label: "Refresh Feynman CLI settings", pending: "Refreshing…", result: "Settings refreshed"},
		{name: "doctor", label: "Run feynman doctor", pending: "Running Doctor…", result: "Healthy"},
		{name: "preview", label: "Run feynman setup preview", pending: "Verifying Preview…", result: "Preview verified"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := fixtureResearchPanel(t, true, "")
			f.at(time.Date(2026, time.March, 8, 12, 5, 9, 0, time.UTC))
			app := ui.NewTester(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { f.panel.applyPending(); f.panel.statusSettings() })
			}, 900, 700)
			app.Frame()
			if err := app.Click(test.label); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			button, ok := app.AccessByRole(ui.RoleButton, test.label)
			if !ok || !button.Busy || !button.Disabled || !button.Focused || !app.HasText(test.pending) {
				t.Fatalf("%s pending state = %+v, present=%t", test.name, button, ok)
			}
			f.start()
			f.work.Wait()
			app.Frame()
			f.settled(t, app, test.label, test.pending)
			if !app.HasText(test.result) {
				t.Fatalf("%s did not show %q: %v", test.name, test.result, app.Texts())
			}
		})
	}
}

func TestReconnectShowsPendingAndTimesOnlyARepeatedFailure(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.status = statusOffline
	now := time.Date(2026, time.March, 8, 12, 3, 41, 0, time.UTC)
	p.now = func() time.Time { return now }
	var complete func(error)
	p.connectFn = func(done func(error)) { complete = done }
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p.applyPending(); p.chat() })
	}, 640, 600)
	app.Frame()
	if err := app.Click("Reconnect to Feynman"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	button, ok := app.AccessByRole(ui.RoleButton, "Reconnect to Feynman")
	if !ok || !button.Busy || !button.Disabled || !button.Focused || !app.HasText("Reconnecting…") {
		t.Fatalf("reconnect pending state = %+v, present=%t", button, ok)
	}
	if complete == nil {
		t.Fatal("reconnect did not start the controlled host action")
	}
	complete(errors.New("Still not installed"))
	app.Frame()
	if !app.HasText("Feynman isn't connected · Still not installed") {
		t.Fatalf("reconnect failure is missing from the composer reason line: %v", app.Texts())
	}
	if !app.HasText("Still not installed") {
		t.Fatal("reconnect failure has no result line")
	}
	now = now.Add(2 * time.Second)
	if err := app.Click("Reconnect to Feynman"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	complete(errors.New("Still not installed"))
	app.Frame()
	if !app.HasText("Still not installed · 12:03:43") || app.HasText("Still not installed · 12:03:41") {
		t.Fatal("identical reconnect failures did not refresh the completion time")
	}
	now = now.Add(2 * time.Second)
	if err := app.Click("Reconnect to Feynman"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	p.state.status = statusReady
	complete(nil)
	app.Frame()
	if !app.HasText("Connected") {
		t.Fatal("successful reconnect result disappeared with the reconnect button")
	}
}

func TestDiagnosticsRefreshThatCannotStartEndsWithAReason(t *testing.T) {
	p := fixtureReadyPanel()
	p.readinessFn = func() readiness.Readiness {
		return readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Unverified}
	}
	p.now = func() time.Time { return time.Date(2026, time.March, 8, 12, 6, 0, 0, time.UTC) }
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p.applyPending(); p.statusSettings() })
	}, 640, 480)
	app.Frame()
	if err := app.Click("Refresh Feynman CLI settings"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	button, ok := app.AccessByRole(ui.RoleButton, "Refresh Feynman CLI settings")
	if !ok || button.Busy || button.Disabled {
		t.Fatalf("refresh that could not start = %+v, present=%t; want it idle again", button, ok)
	}
	if !app.HasText("Feynman is not available in this window") {
		t.Fatalf("refresh that could not start left no result line: %v", app.Texts())
	}
}
