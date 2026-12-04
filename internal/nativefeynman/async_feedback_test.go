package nativefeynman

import (
	"errors"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/egoist/mygo/ui"
)

func TestFilesRefreshShowsPendingAndEmptyResult(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.artifacts = []review.ResearchArtifact{{Path: "old.md", Target: "old.md"}}
	p.now = func() time.Time { return time.Date(2026, time.March, 8, 12, 4, 5, 0, time.UTC) }
	var complete func([]review.ResearchArtifact, error)
	p.refreshFn = func(done func([]review.ResearchArtifact, error)) { complete = done }
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { p.files(c) })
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
	if complete == nil {
		t.Fatal("files refresh did not start the controlled host action")
	}
	complete(nil, nil)
	app.Frame()
	if app.HasText("old.md") {
		t.Fatal("empty refresh retained the previous file list")
	}
	if !app.HasText("No research files") || !app.HasText("No research files yet") {
		t.Fatal("empty files refresh did not show both its result and empty state")
	}
}

func TestDiagnosticsActionsShowPendingAndResults(t *testing.T) {
	tests := []struct {
		name, label, pending, result string
		install                      func(*panel, chan struct{}, chan error, chan struct{})
	}{
		{
			name: "refresh", label: "Refresh Feynman CLI settings", pending: "Refreshing…", result: "Settings refreshed",
			install: func(p *panel, started chan struct{}, release chan error, finished chan struct{}) {
				p.settingsRefreshFn = func(done func(error)) {
					close(started)
					go func() {
						done(<-release)
						close(finished)
					}()
				}
			},
		},
		{
			name: "doctor", label: "Run feynman doctor", pending: "Running Doctor…", result: "Healthy",
			install: func(p *panel, started chan struct{}, release chan error, finished chan struct{}) {
				p.doctorFn = func() (feynman.CLIDoctorResult, error) {
					close(started)
					return feynman.CLIDoctorResult{Parsed: true, Healthy: true}, <-release
				}
			},
		},
		{
			name: "preview", label: "Run feynman setup preview", pending: "Verifying Preview…", result: "Preview verified",
			install: func(p *panel, started chan struct{}, release chan error, finished chan struct{}) {
				p.previewFn = func() (feynman.CLICommandResult, error) {
					close(started)
					return feynman.CLICommandResult{Parsed: true}, <-release
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p := fixtureSettingsPanel()
			p.now = func() time.Time { return time.Date(2026, time.March, 8, 12, 5, 9, 0, time.UTC) }
			started := make(chan struct{})
			release := make(chan error)
			finished := make(chan struct{})
			p.updateFn = func(_ string, change func()) {
				change()
				close(finished)
			}
			test.install(p, started, release, finished)
			app := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() { p.statusSettings(c) })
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
			<-started
			release <- nil
			<-finished
			app.Frame()
			if !app.HasText(test.result) {
				t.Fatalf("%s did not show %q", test.name, test.result)
			}
		})
	}
}

func TestAlphaXivListShowsPendingAndEmptyResult(t *testing.T) {
	p := fixtureReadyPanel()
	p.alphaAnnotation = &feynman.CLIAlphaAnnotateResult{Parsed: true, Annotations: []feynman.CLIAlphaAnnotation{{PaperID: "old-paper", Note: "old note"}}}
	p.now = func() time.Time { return time.Date(2026, time.March, 8, 12, 6, 12, 0, time.UTC) }
	started := make(chan struct{})
	release := make(chan error)
	finished := make(chan struct{})
	p.updateFn = func(_ string, change func()) {
		change()
		close(finished)
	}
	p.alphaAnnotateFn = func(action, _, _ string) (feynman.CLIAlphaAnnotateResult, error) {
		if action != "list" {
			t.Errorf("annotation action = %q, want list", action)
		}
		close(started)
		return feynman.CLIAlphaAnnotateResult{Parsed: true}, <-release
	}
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { p.alphaXiv(c) })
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
	<-started
	release <- nil
	<-finished
	app.Frame()
	if app.HasText("old-paper · old note") {
		t.Fatal("empty alphaXiv list retained the previous annotations")
	}
	if !app.HasText("No annotations") || !app.HasText("No annotations yet.") {
		t.Fatal("empty alphaXiv list did not show both its result and empty state")
	}
}

func TestReconnectShowsPendingAndFailure(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.status = statusOffline
	p.connected = p.state.root
	now := time.Date(2026, time.March, 8, 12, 3, 41, 0, time.UTC)
	p.now = func() time.Time { return now }
	var complete func(error)
	p.connectFn = func(done func(error)) { complete = done }
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { p.chat(c) })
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
	if !app.HasText("Still not installed") || app.HasText("Still not installed · 12:03:41") {
		t.Fatalf("a first reconnect failure = %q, want it without a time", app.Texts())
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
	if !app.HasText("Connected") || app.HasText("Connected · 12:03:45") {
		t.Fatalf("successful reconnect result = %q, want the new state without a time", app.Texts())
	}
}

func TestDiagnosticsRefreshThatCannotStartEndsWithAReason(t *testing.T) {
	p := fixtureReadyPanel()
	p.readinessFn = func() readiness.Readiness {
		return readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Unverified}
	}
	p.now = func() time.Time { return time.Date(2026, time.March, 8, 12, 6, 0, 0, time.UTC) }
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { p.statusSettings(c) })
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
	if !app.HasText("Feynman is not available in this window") || app.HasText("Feynman is not available in this window · 12:06:00") {
		t.Fatalf("a new refresh result = %v, want it without a time", app.Texts())
	}
}
