package nativefeynman

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func writeExecutable(dir, name string) error {
	return os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0o755)
}

func TestFeynmanSettingsShowOneSetupCardWithoutWorkspace(t *testing.T) {
	shell := new(nativeui.Shell)
	model := sceneModel(true, "preview")
	model.Workspace.Root = ""
	panel := fixtureSettingsPanel()
	panel.state = newPaneState("")
	panel.readiness = readiness.Readiness{
		Dependency:   "Feynman CLI",
		State:        readiness.NotInstalled,
		Detail:       "The Feynman CLI executable feynman was not found.",
		SearchedDirs: []string{"/missing/bin", "/empty/bin"},
		CheckedAt:    time.Now(),
		Action:       &readiness.Action{Label: "Install Feynman CLI using the installation guide.", URL: "https://feynman.is/docs/getting-started/setup"},
	}
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{Settings: panel.settingsPages()})
	}, 1280, 820)
	shell.OpenSettings("models")
	app.Frame()

	if !app.HasText("Feynman CLI is not installed") {
		t.Fatal("Feynman settings have no not-installed Setup card")
	}
	if app.HasText("/missing/bin") || app.HasText("/empty/bin") {
		t.Fatalf("the searched directories fill the card instead of its diagnosis: %v", app.Texts())
	}
	if err := app.Click("Searched folders"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("/missing/bin") || !app.HasText("/empty/bin") {
		t.Fatalf("Setup card does not list searched directories: %v", app.Texts())
	}
	if !app.HasText("Open a workspace folder") {
		t.Fatal("the no-workspace state disappeared")
	}
	setupCount := 0
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleGroup && info.Name == "Feynman CLI setup" {
			setupCount++
		}
	}
	if setupCount != 1 {
		t.Fatalf("Setup card count = %d, want 1", setupCount)
	}
	setup, _ := app.AccessByRole(ui.RoleGroup, "Feynman CLI setup")
	empty, _ := app.Find("Open a workspace folder")
	if setup.Bounds.Y >= empty.Y {
		t.Fatalf("Setup card is not at the page head: setup=%+v empty=%+v", setup.Bounds, empty)
	}
	if err := app.Click("Open the Feynman installation guide"); err != nil {
		t.Fatal(err)
	}
	if got := app.OpenedURLs(); len(got) != 1 || got[0] != "https://feynman.is/docs/getting-started/setup" {
		t.Fatalf("installation guide opened %v", got)
	}
	for _, tab := range []string{"general", "models", "search", "mcp", "packages", "diagnostics"} {
		shell.OpenSettings("plugins/feynman/" + tab)
		app.Frame()
		if !app.HasText("Feynman CLI is not installed") {
			t.Errorf("%s has no not-installed Setup card", tab)
		}
		setupCount := 0
		for _, info := range app.AccessAll() {
			if info.Role == ui.RoleGroup && info.Name == "Feynman CLI setup" {
				setupCount++
			}
		}
		if setupCount != 1 {
			t.Errorf("%s Setup card count = %d, want 1", tab, setupCount)
		}
		for _, text := range app.Texts() {
			if strings.Contains(text, "open Feynman settings") || strings.Contains(text, "Open Feynman settings") {
				t.Errorf("%s still points back to settings: %q", tab, text)
			}
		}
	}
}

func TestFeynmanSettingsLoadChecksCLIOnceAndSkipsSubcommands(t *testing.T) {
	home, bin, root := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	panel := fixtureSettingsPanel()
	panel.state.root = root
	panel.state.cliStatus = nil
	checks := 0
	panel.readinessFn = func() readiness.Readiness {
		checks++
		return feynman.CheckReadiness()
	}
	manager := feynman.NewResearchManager(nil)
	defer manager.Close()
	panel.host = manager.Host()
	app := ui.NewTester(func() {
		panel.drawSettingsHead(nativeui.SettingsQuery{})
		panel.drawSettingsPage("models", nativeui.SettingsQuery{})
	}, 1000, 900)
	app.Frame()
	if checks != 1 {
		t.Fatalf("settings readiness checks = %d, want 1", checks)
	}
	if !app.HasText("Feynman CLI is not installed") {
		t.Fatal("settings loaded without the not-installed Setup card")
	}
	app.Frame()
	if checks != 1 {
		t.Fatalf("repeated settings frame checks = %d, want 1", checks)
	}
	if panel.state.cliBusy || panel.state.cliStatus != nil {
		t.Fatalf("missing CLI still loaded settings: busy=%t status=%+v", panel.state.cliBusy, panel.state.cliStatus)
	}
}

func TestFeynmanFocusInvalidatesReadyAndFindsCLIWithoutConnecting(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	panel := fixtureReadyPanel()
	panel.readiness = feynman.CheckReadiness()
	panel.focusRequested(feynman.ResearchFocusEvent{Root: panel.state.root})
	if panel.state.status != statusOffline {
		t.Fatalf("status after CLI disappeared = %q, want offline", panel.state.status)
	}
	if err := writeExecutable(bin, "feynman"); err != nil {
		t.Fatal(err)
	}
	checks := 0
	panel.readinessFn = func() readiness.Readiness {
		checks++
		return feynman.CheckReadiness()
	}
	panel.focusRequested(feynman.ResearchFocusEvent{Root: panel.state.root})
	if panel.readiness.State != readiness.Unverified || checks != 1 {
		t.Fatalf("focus readiness = %q after %d checks, want unverified after 1", panel.readiness.State, checks)
	}
}

func TestFeynmanCheckAgainFindsCLIAndRestoresComposer(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	panel := fixtureReadyPanel()
	panel.readiness = feynman.CheckReadiness()
	panel.state.status = statusOffline
	panel.state.draft = "ping"
	submissions := 0
	panel.submitPrompt = func(_, _, _, _ string, _ []string) (string, error) {
		submissions++
		return "", nil
	}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			panel.drawSettingsHead(nativeui.SettingsQuery{})
			panel.drawSettingsPage("models", nativeui.SettingsQuery{})
			panel.composer()
		})
	}, 1000, 900)
	app.Frame()
	if !app.HasText("Draft kept · “ping”") {
		t.Fatal("missing compact Setup card draft summary")
	}
	if _, ok := app.AccessByRole(ui.RoleTextField, "Research prompt"); ok {
		t.Fatal("not-installed state still shows the editable composer")
	}
	if err := app.Click("Open Feynman settings"); err != nil {
		t.Fatal(err)
	}
	if err := writeExecutable(bin, "feynman"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Check Feynman CLI again"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if panel.readiness.State != readiness.Unverified {
		t.Fatalf("readiness after Check again = %q, want unverified", panel.readiness.State)
	}
	if app.HasText("Feynman CLI is not installed") || app.HasText("Draft kept · “ping”") {
		t.Fatal("Setup cards remained after the CLI was found")
	}
	editor, ok := app.AccessByRole(ui.RoleTextField, "Research prompt")
	if !ok || editor.Value != "ping" || panel.state.draft != "ping" {
		t.Fatalf("restored composer editor = %+v, present=%t; draft = %q", editor, ok, panel.state.draft)
	}
	if submissions != 0 {
		t.Fatalf("restoring the composer sent %d requests", submissions)
	}
}

func TestFeynmanMissingCLIHidesConnectAndKeepsTheTypedDraft(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	if err := writeExecutable(bin, "feynman"); err != nil {
		t.Fatal(err)
	}
	panel := fixtureReadyPanel()
	panel.readiness = feynman.CheckReadiness()
	panel.state.status = statusConnecting
	panel.state.messages = nil
	panel.state.draft = ""
	submissions := 0
	panel.submitPrompt = func(_, _, _, _ string, _ []string) (string, error) {
		submissions++
		return "", nil
	}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			panel.drawSettingsHead(nativeui.SettingsQuery{})
			panel.header()
			panel.chat()
		})
	}, 1000, 900)
	app.Frame()
	if err := app.Click("Research prompt"); err != nil {
		t.Fatalf("the connecting composer is not editable: %v", err)
	}
	app.Type("ping")
	app.Frame()
	if panel.state.draft != "ping" {
		t.Fatalf("draft typed into the composer = %q, want ping", panel.state.draft)
	}
	if err := os.Remove(filepath.Join(bin, "feynman")); err != nil {
		t.Fatal(err)
	}
	panel.windowFocused()
	app.Frame()
	if !app.HasText("Draft kept · “ping”") {
		t.Fatalf("the compact Setup card lost the typed draft: %v", app.Texts())
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Connect Feynman to this workspace"); ok {
		t.Fatal("the missing CLI still offers a Connect button that cannot do anything")
	}
	if err := app.Click("Check Feynman CLI again"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("Draft kept · “ping”") || panel.state.draft != "ping" {
		t.Fatalf("Check again that finds no CLI changed the draft to %q: %v", panel.state.draft, app.Texts())
	}
	if _, ok := app.AccessByRole(ui.RoleTextField, "Research prompt"); ok {
		t.Fatal("the missing CLI still shows the editable composer")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Send research prompt"); ok {
		t.Fatal("the missing CLI still shows Send")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Connect Feynman to this workspace"); ok {
		t.Fatal("Check again that finds no CLI brought back the Connect button")
	}
	if err := writeExecutable(bin, "feynman"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Check Feynman CLI again"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	editor, ok := app.AccessByRole(ui.RoleTextField, "Research prompt")
	if !ok || editor.Value != "ping" || panel.state.draft != "ping" {
		t.Fatalf("restored composer editor = %+v, present=%t; draft = %q", editor, ok, panel.state.draft)
	}
	if submissions != 0 {
		t.Fatalf("restoring the composer sent %d requests", submissions)
	}
}

func TestFeynmanSettingsSearchShowsOneSetupCard(t *testing.T) {
	shell := new(nativeui.Shell)
	model := sceneModel(true, "preview")
	panel := fixtureSettingsPanel()
	panel.readiness = readiness.Readiness{Dependency: "Feynman CLI", State: readiness.NotInstalled, Detail: "The Feynman CLI executable feynman was not found.", CheckedAt: time.Now()}
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{Settings: panel.settingsPages()})
	}, 1280, 820)
	shell.OpenSettings("plugins/feynman/models")
	app.Frame()
	app.Key(0, ui.KeySlash)
	app.Frame()
	app.Type("feynman")
	app.Frame()
	setupCount := 0
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleGroup && info.Name == "Feynman CLI setup" {
			setupCount++
		}
	}
	if setupCount != 1 {
		t.Fatalf("Setup card count while searching = %d, want 1", setupCount)
	}
}

func TestFeynmanSettingsActionsThatCannotRunExplainWhy(t *testing.T) {
	panel := fixtureReadyPanel()
	missing := readiness.Readiness{Dependency: "Feynman CLI", State: readiness.NotInstalled, Detail: "The Feynman CLI executable feynman was not found.", CheckedAt: time.Now()}
	panel.readiness = missing
	panel.readinessFn = func() readiness.Readiness { return missing }
	panel.now = func() time.Time { return time.Date(2026, time.March, 8, 12, 7, 0, 0, time.UTC) }
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			panel.drawSettingsHead(nativeui.SettingsQuery{})
			panel.statusSettings()
		})
	}, 1000, 900)
	app.Frame()
	for _, label := range []string{"Run feynman doctor", "Run feynman setup preview", "Refresh Feynman CLI settings"} {
		if _, ok := app.AccessByRole(ui.RoleButton, label); ok {
			t.Errorf("%q is offered while the CLI is not installed", label)
		}
	}
	if err := app.Click("Check Feynman CLI again"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("The Feynman CLI executable feynman was not found.") || app.HasText("The Feynman CLI executable feynman was not found. · 12:07:00") {
		t.Fatalf("Check again that finds nothing new = %v, want the reason without a time", app.Texts())
	}
}

func needsLoginReadiness() readiness.Readiness {
	return readiness.Readiness{
		Dependency: "Feynman CLI",
		State:      readiness.NeedsLogin,
		Detail:     "Feynman is connected, but it reports no available models.",
		CheckedAt:  time.Now(),
		Action:     &readiness.Action{Label: "Run Setup in Terminal"},
	}
}

func TestFeynmanNeedsLoginSetupCardOffersRunSetupInTerminal(t *testing.T) {
	p := fixtureSettingsPanel()
	p.readiness = needsLoginReadiness()
	app := ui.NewTester(func() {
		panel := p
		panel.drawSettingsHead(nativeui.SettingsQuery{})
	}, 1000, 900)
	app.Frame()
	if !app.HasText("No models available") || !app.HasText("reports no available models") {
		t.Fatalf("needs-login Setup card is missing its explanation: %v", app.Texts())
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Launch the Feynman setup wizard in Terminal"); !ok {
		t.Fatalf("needs-login Setup card has no Run Setup in Terminal action: %v", app.Texts())
	}
	setupCount := 0
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleGroup && info.Name == "Feynman models setup" {
			setupCount++
		}
	}
	if setupCount != 1 {
		t.Fatalf("needs-login Setup card count = %d, want 1", setupCount)
	}
}

func TestFeynmanNeedsLoginComposerKeepsTheDraftReadOnly(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.status = statusOffline
	p.state.draft = "ping"
	p.readiness = needsLoginReadiness()
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p.composer() })
	}, 1000, 900)
	app.Frame()
	if !app.HasText("No models available") || !app.HasText("Draft kept · “ping”") {
		t.Fatalf("needs-login composer card = %v", app.Texts())
	}
	if _, ok := app.AccessByRole(ui.RoleTextField, "Research prompt"); ok {
		t.Fatal("needs-login state still shows the editable composer")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Launch the Feynman setup wizard in Terminal"); ok {
		t.Fatal("the panel's compact card launches setup itself; it should send the user to Feynman settings")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Open Feynman settings"); !ok {
		t.Fatalf("needs-login composer card has no link to Feynman settings: %v", app.Texts())
	}
}

func TestFeynmanNeedsLoginHeaderAndEmptyChatDoNotSayReady(t *testing.T) {
	p := fixtureReadyPanel()
	p.readiness = needsLoginReadiness()
	p.state.status = statusReady
	p.state.messages = nil
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			p.header()
			p.chat()
		})
	}, 1000, 900)
	app.Frame()
	status, ok := app.AccessByRole(ui.RoleStatus, "Feynman connection status")
	if !ok {
		t.Fatalf("the header has no connection status: %v", app.Texts())
	}
	if status.Value == "ready" {
		t.Fatal("the header still claims ready while Feynman reports no models")
	}
	if status.Value != "needs sign-in" {
		t.Fatalf("header status = %q, want needs sign-in", status.Value)
	}
	if !strings.Contains(status.Description, "needs sign-in") || strings.Contains(status.Description, "ready") {
		t.Fatalf("header status tooltip = %q, want needs sign-in and no ready", status.Description)
	}
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	if tonePixels(app, status.Bounds, tok.Tones.Success) != 0 {
		t.Fatal("the header still draws the success dot while Feynman reports no models")
	}
	if tonePixels(app, status.Bounds, tok.Tones.Warning) == 0 {
		t.Fatal("the header does not draw the warning dot for a missing sign-in")
	}
	if app.HasText("Ask Feynman to research this workspace.") {
		t.Fatal("the empty conversation still invites a question that cannot be sent")
	}
	if !app.HasText("No models available") {
		t.Fatalf("the compact Setup card no longer explains what is missing: %v", app.Texts())
	}
}

func TestFeynmanHeaderStatusFollowsReadiness(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	for _, fixture := range []struct {
		state readiness.State
		want  string
		tone  portrait.Tone
	}{
		{readiness.Ready, "ready", tok.Tones.Success},
		{readiness.NotInstalled, "not installed", tok.Tones.Danger},
		{readiness.NeedsLogin, "needs sign-in", tok.Tones.Warning},
		{readiness.Outdated, "outdated", tok.Tones.Danger},
		{readiness.Broken, "broken", tok.Tones.Danger},
		{readiness.Unverified, "unverified", tok.Tones.Neutral},
		{readiness.Checking, "checking", tok.Tones.Neutral},
	} {
		t.Run(string(fixture.state), func(t *testing.T) {
			p := fixtureReadyPanel()
			p.readiness = readiness.Readiness{Dependency: "Feynman CLI", State: fixture.state}
			p.state.status = statusReady
			p.state.messages = nil
			app := ui.NewTester(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p.header() })
			}, 1000, 900)
			app.Frame()
			status, ok := app.AccessByRole(ui.RoleStatus, "Feynman connection status")
			if !ok || status.Value != fixture.want {
				t.Fatalf("header status = %+v, present=%t; want %q", status, ok, fixture.want)
			}
			if fixture.state != readiness.Ready && tonePixels(app, status.Bounds, tok.Tones.Success) != 0 {
				t.Fatal("a non-ready readiness still draws the success dot")
			}
			if fixture.state != readiness.Ready && strings.Contains(status.Description, "ready") {
				t.Fatalf("a non-ready readiness still calls itself ready: %q", status.Description)
			}
			if tonePixels(app, status.Bounds, fixture.tone) == 0 {
				t.Fatalf("the header dot does not carry the %q tone", fixture.want)
			}
		})
	}
}

func TestFeynmanReadyHeaderAndEmptyChatInviteResearch(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.messages = nil
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			p.header()
			p.chat()
		})
	}, 1000, 900)
	app.Frame()
	status, ok := app.AccessByRole(ui.RoleStatus, "Feynman connection status")
	if !ok || status.Value != "ready" {
		t.Fatalf("ready header status = %+v, present=%t", status, ok)
	}
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	if tonePixels(app, status.Bounds, tok.Tones.Success) == 0 {
		t.Fatal("the ready header does not draw the success dot")
	}
	if !app.HasText("Ask Feynman to research this workspace.") {
		t.Fatalf("the empty ready conversation lost its invitation: %v", app.Texts())
	}
	if !strings.Contains(status.Description, "ready") {
		t.Fatalf("the ready header tooltip = %q, want ready", status.Description)
	}
}

func tonePixels(app *ui.Tester, bounds ui.Rect, tone portrait.Tone) int {
	img := app.Image()
	matched := 0
	for y := int(bounds.Y); y < int(bounds.Y+bounds.H); y++ {
		for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
			pixel := img.RGBAAt(x, y)
			if channelNear(pixel.R, tone.Solid.R) && channelNear(pixel.G, tone.Solid.G) && channelNear(pixel.B, tone.Solid.B) {
				matched++
			}
		}
	}
	return matched
}

func channelNear(got, want uint8) bool {
	return math.Abs(float64(got)-float64(want)) <= 2
}

func TestFeynmanNeedsLoginDiagnosticsOffersNoSecondSetupAction(t *testing.T) {
	p := fixtureReadyPanel()
	p.readiness = needsLoginReadiness()
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			p.drawSettingsHead(nativeui.SettingsQuery{})
			p.statusSettings()
		})
	}, 1000, 900)
	app.Frame()
	setup := 0
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == "Launch the Feynman setup wizard in Terminal" {
			setup++
		}
	}
	if setup != 1 {
		t.Fatalf("Run Setup in Terminal buttons on the Diagnostics page = %d, want only the Setup card's", setup)
	}
}

func TestCheckAgainReconnectsAFailedWorkspace(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.status = statusOffline
	p.window.SetPreference("mgo.plugin.feynman", "on")
	missing := readiness.Readiness{Dependency: "Feynman CLI", State: readiness.NotInstalled, Detail: "The Feynman CLI executable feynman was not found.", CheckedAt: time.Now()}
	found := readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Unverified, Detail: "The Feynman CLI executable was found; its runtime has not been checked.", CheckedAt: time.Now(), Action: &readiness.Action{Label: "Check again"}}
	p.readiness = missing
	p.readinessFn = func() readiness.Readiness { return found }
	attempts := 0
	p.connectFn = func(done func(error)) {
		attempts++
		if attempts == 1 {
			p.state.setStatus(statusOffline)
			done(errors.New("Feynman did not start."))
			return
		}
		p.state.setStatus(statusReady)
		done(nil)
	}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			p.drawSettingsHead(nativeui.SettingsQuery{})
			p.chat()
		})
	}, 1000, 900)
	app.Frame()
	p.reconnect()
	app.Frame()
	if attempts != 1 || p.state.status != statusOffline {
		t.Fatalf("first connection attempt = %d with status %q, want a failure", attempts, p.state.status)
	}
	if err := app.Click("Check Feynman CLI again"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if attempts != 2 {
		t.Fatalf("Check again issued %d connection attempts, want 2", attempts)
	}
	if p.state.status != statusReady {
		t.Fatalf("status after Check again reconnected = %q, want ready", p.state.status)
	}
	if _, ok := app.AccessByRole(ui.RoleTextField, "Research prompt"); !ok {
		t.Fatal("research composer did not return after Check again reconnected")
	}
	send, ok := app.AccessByRole(ui.RoleButton, "Send research prompt")
	if !ok || send.Disabled {
		t.Fatalf("Send after Check again = %+v, present=%t", send, ok)
	}
}

func TestCheckAgainWithoutEnabledWorkspaceOnlyResolvesThePath(t *testing.T) {
	missing := readiness.Readiness{Dependency: "Feynman CLI", State: readiness.NotInstalled, Detail: "The Feynman CLI executable feynman was not found.", CheckedAt: time.Now()}
	found := readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Unverified, Detail: "The Feynman CLI executable was found; its runtime has not been checked.", CheckedAt: time.Now()}
	for _, tc := range []struct {
		name    string
		root    string
		enabled bool
	}{
		{name: "no workspace", enabled: true},
		{name: "plugin disabled", root: "/workspace/notes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := fixtureReadyPanel()
			p.state.root = tc.root
			manager := feynman.NewResearchManager(nil)
			defer manager.Close()
			p.host = manager.Host()
			if tc.enabled {
				p.window.SetPreference("mgo.plugin.feynman", "on")
			}
			p.readiness = missing
			p.settingsRoot = "/previous/settings"
			checks := 0
			p.readinessFn = func() readiness.Readiness {
				checks++
				return found
			}
			attempts := 0
			p.connectFn = func(done func(error)) {
				attempts++
				done(nil)
			}
			app := ui.NewTester(func() {
				p.drawSettingsHead(nativeui.SettingsQuery{})
			}, 1000, 900)
			app.Frame()
			if err := app.Click("Check Feynman CLI again"); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			if checks != 1 || attempts != 0 {
				t.Fatalf("Check again checks=%d attempts=%d, want 1 check and no connection", checks, attempts)
			}
			if p.settingsRoot != "/previous/settings" || p.state.cliBusy || p.state.cliStatus != nil {
				t.Fatalf("Check again loaded settings without an enabled workspace: root=%q busy=%t status=%+v", p.settingsRoot, p.state.cliBusy, p.state.cliStatus)
			}
		})
	}
}

func TestWindowFocusChecksCLIWithoutStartingAProcess(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.root = t.TempDir()
	p.window.SetPreference("mgo.plugin.feynman", "on")
	checks := 0
	p.readinessFn = func() readiness.Readiness {
		checks++
		return readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Unverified, Detail: "The Feynman CLI executable was found; its runtime has not been checked.", CheckedAt: time.Now()}
	}
	attempts := 0
	p.connectFn = func(done func(error)) {
		attempts++
		done(nil)
	}
	p.windowFocused()
	if checks != 1 {
		t.Fatalf("window focus ran %d readiness checks, want 1", checks)
	}
	if attempts != 0 {
		t.Fatalf("window focus started %d connection attempts, want none", attempts)
	}
	if p.connection != nil {
		t.Fatal("window focus started an agent")
	}
	if p.state.cliBusy || p.state.cliStatus != nil || p.state.filesLoading {
		t.Fatalf("window focus started another action: busy=%t status=%+v files=%t", p.state.cliBusy, p.state.cliStatus, p.state.filesLoading)
	}
}
