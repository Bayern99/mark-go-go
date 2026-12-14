package nativefeynman

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/readiness"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestComposerConnectionFailureExplainsSendAndEnter(t *testing.T) {
	p := fixtureReadyPanel()
	p.readiness = readiness.Readiness{State: readiness.Unverified}
	p.state.setStatus(statusOffline)
	p.state.error = "dial tcp: connection refused"
	p.state.draft = "keep this draft"
	submissions := 0
	p.submitPrompt = func(_, _, _, _ string, _ []string) (string, error) {
		submissions++
		return "", nil
	}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p.chat() })
	}, 640, 600)
	app.Frame()

	if !app.HasText("Feynman isn't connected · dial tcp: connection refused") {
		t.Fatalf("connection failure reason is missing above the composer: %v", app.Texts())
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Reconnect to Feynman"); !ok {
		t.Fatal("connection failure has no Reconnect action")
	}
	send, ok := app.AccessByRole(ui.RoleButton, "Send research prompt")
	if !ok || !send.Disabled || !strings.Contains(send.Description, "Feynman isn't connected") {
		t.Fatalf("Send after connection failure = %+v, present=%t", send, ok)
	}
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if !app.HasText("Feynman isn't connected. Your draft is kept.") {
		t.Fatalf("Enter did not explain the blocked submission: %v", app.Texts())
	}
	if p.state.draft != "keep this draft" || submissions != 0 {
		t.Fatalf("blocked Enter changed draft to %q or sent %d requests", p.state.draft, submissions)
	}
}

func TestComposerConnectingAllowsTypingButNotSubmission(t *testing.T) {
	p := fixtureReadyPanel()
	p.readiness = readiness.Readiness{State: readiness.Unverified}
	p.state.status = statusConnecting
	p.state.draft = "draft"
	submissions := 0
	p.submitPrompt = func(_, _, _, _ string, _ []string) (string, error) {
		submissions++
		return "", nil
	}
	app := ui.NewTester(func() { p.composer() }, 640, 600)
	app.Frame()

	if !app.HasText("Connecting…") {
		t.Fatalf("connecting Send title is missing: %v", app.Texts())
	}
	send, ok := app.AccessByRole(ui.RoleButton, "Send research prompt")
	if !ok || !send.Disabled || !strings.Contains(send.Description, "Feynman is connecting") {
		t.Fatalf("connecting Send = %+v, present=%t", send, ok)
	}
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Type(" continues")
	app.Frame()
	if p.state.draft != "draft continues" {
		t.Fatalf("connecting input did not accept text: %q", p.state.draft)
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if !app.HasText("Feynman is connecting. Your draft is kept.") {
		t.Fatalf("connecting Enter did not explain the blocked submission: %v", app.Texts())
	}
	if p.state.draft != "draft continues" || submissions != 0 {
		t.Fatalf("connecting Enter changed draft to %q or sent %d requests", p.state.draft, submissions)
	}
}

func TestNeedsLoginBlocksSubmissionEvenWithAStaleReadySession(t *testing.T) {
	p := fixtureReadyPanel()
	p.readiness = needsLoginReadiness()
	p.state.status = statusReady
	submissions := 0
	p.submitPrompt = func(_, _, _, _ string, _ []string) (string, error) {
		submissions++
		return "", nil
	}
	app := ui.NewTester(func() { p.composer() }, 640, 600)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Send research prompt"); ok {
		t.Fatal("needs-login renders a Send button")
	}
	if p.send() {
		t.Fatal("needs-login accepted a submission through a stale ready session")
	}
	if p.state.draft != "Summarize this workspace" || submissions != 0 {
		t.Fatalf("needs-login changed draft to %q or sent %d requests", p.state.draft, submissions)
	}
}

func TestComposerRecoveryRestoresDraftWithoutSending(t *testing.T) {
	p := fixtureReadyPanel()
	p.readiness = readiness.Readiness{State: readiness.Unverified}
	p.state.setStatus(statusOffline)
	p.state.draft = "restore me"
	submissions := 0
	p.submitPrompt = func(_, _, _, _ string, _ []string) (string, error) {
		submissions++
		return "", nil
	}
	app := ui.NewTester(func() { p.composer() }, 640, 600)
	app.Frame()
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()

	p.setReadiness(readiness.Readiness{State: readiness.Ready})
	p.state.setStatus(statusReady)
	app.Frame()
	editor, ok := app.AccessByRole(ui.RoleTextField, "Research prompt")
	if !ok || editor.Value != "restore me" || p.state.draft != "restore me" {
		t.Fatalf("restored editor = %+v, present=%t; state draft = %q", editor, ok, p.state.draft)
	}
	send, ok := app.AccessByRole(ui.RoleButton, "Send research prompt")
	if !ok || send.Disabled {
		t.Fatalf("Send after recovery = %+v, present=%t", send, ok)
	}
	if app.HasText("Your draft is kept.") || submissions != 0 {
		t.Fatalf("recovery retained a stale hint or sent %d requests: %v", submissions, app.Texts())
	}
}

func TestComposerDropsAnEnterHintWhenTheReasonChanges(t *testing.T) {
	p := fixtureReadyPanel()
	p.readiness = readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Unverified}
	p.state.status = statusConnecting
	p.state.draft = "ping"
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p.composer() })
	}, 1000, 900)
	app.Frame()
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if !app.HasText("Feynman is connecting. Your draft is kept.") {
		t.Fatalf("Enter while connecting left no hint: %v", app.Texts())
	}
	p.state.setStatus(statusOffline)
	app.Frame()
	if app.HasText("Feynman is connecting. Your draft is kept.") {
		t.Fatal("the connecting hint stayed after the connection failed")
	}
}

func TestDiagnosticsOffersNoActionsForABrokenCLI(t *testing.T) {
	p := fixtureReadyPanel()
	p.readiness = readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Broken, Detail: "feynman exited with status 1."}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p.statusSettings() })
	}, 1000, 900)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Run feynman doctor"); ok {
		t.Fatal("Diagnostics offers Run Doctor next to the Setup card's primary action")
	}
}
