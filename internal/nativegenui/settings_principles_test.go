package nativegenui

import (
	"errors"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

var genuiFixtureSearchDirs = []string{"/fixture/genui-search-a", "/fixture/genui-search-b"}

func TestGenUISettingsShowsNoSearchDirsWhenReadyEvenWithSetupCard(t *testing.T) {
	t.Setenv("CODEX_PATH", "/fixture/bin/codex")
	for _, id := range []string{genui.BackendCodex, genui.BackendAntigravity, genui.BackendPi, genui.BackendCustom} {
		t.Run(id, func(t *testing.T) {
			settings := workspace.DefaultSettings()
			settings.GenUI.Backend = id
			if id == genui.BackendCustom {
				backend := settings.GenUI.For(id)
				backend.Command = "custom-acp"
				settings.GenUI.Backends[id] = backend
			}
			p, _ := settingsPanel(t, settings)
			state := p.status(id)
			state.probe = genui.ProbeResult{Status: genui.AgentReady, Version: "1.0.0"}
			state.catalog = genui.ModelCatalog{
				Models:       []genui.ModelOption{{ID: "model-a", Name: "Model A"}},
				CurrentModel: "model-a",
			}
			state.searchedDirs = append([]string(nil), genuiFixtureSearchDirs...)
			p.setupStarted = true
			p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
				return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
			}

			app := laidOutPage(p, 1280)
			uitest.NoSearchDirsWhenReady(t, app, ui.Rect{}, portrait.Motion.Expand, genuiFixtureSearchDirs...)
			uitest.NoRepeatedActions(t, app, ui.Rect{})
			uitest.NoRepeatedText(t, app, ui.Rect{}, uitest.RepeatAllow{
				Role:          ui.RoleText,
				Label:         "Done",
				ContainerRole: ui.RoleGroup,
				Containers:    []string{"Choose a backend", "Install " + backendNameForTest(id), "Load models", "Sign in if needed"},
			})
		})
	}
}

func TestGenUISettingsHidesDiagnosticsWhenNotReady(t *testing.T) {
	t.Setenv("CODEX_PATH", "/fixture/bin/codex")
	cases := []struct {
		name           string
		backend        string
		command        string
		status         genui.AgentStatus
		detail         string
		expectDisclose bool
		hidden         []string
		absent         []string
	}{
		{
			name:           "codex_missing",
			backend:        genui.BackendCodex,
			status:         genui.AgentMissing,
			detail:         "codex-acp was not found.",
			expectDisclose: true,
			hidden:         []string{"/fixture/genui-search-a", "/fixture/genui-search-b", "codex-acp --version && /fixture/bin/codex --version"},
		},
		{
			name:           "antigravity_missing",
			backend:        genui.BackendAntigravity,
			status:         genui.AgentMissing,
			detail:         "agy was not found.",
			expectDisclose: true,
			hidden:         []string{"/fixture/genui-search-a", "/fixture/genui-search-b", "agy --version"},
		},
		{
			name:           "pi_missing",
			backend:        genui.BackendPi,
			status:         genui.AgentMissing,
			detail:         "pi was not found.",
			expectDisclose: true,
			hidden:         []string{"/fixture/genui-search-a", "/fixture/genui-search-b", "pi --version"},
		},
		{
			name:           "custom_missing",
			backend:        genui.BackendCustom,
			command:        "my-acp-bin",
			status:         genui.AgentMissing,
			detail:         "my-acp-bin was not found.",
			expectDisclose: true,
			hidden:         []string{"/fixture/genui-search-a", "/fixture/genui-search-b", "my-acp-bin --version"},
		},
		{
			name:           "codex_needs_login",
			backend:        genui.BackendCodex,
			status:         genui.AgentLoginRequired,
			expectDisclose: true,
			hidden:         []string{"codex-acp --version && /fixture/bin/codex --version"},
			absent:         genuiFixtureSearchDirs,
		},
		{
			name:           "pi_needs_login",
			backend:        genui.BackendPi,
			status:         genui.AgentLoginRequired,
			expectDisclose: true,
			hidden:         []string{"pi --version"},
			absent:         genuiFixtureSearchDirs,
		},
		{
			name:           "antigravity_outdated",
			backend:        genui.BackendAntigravity,
			status:         genui.AgentOutdated,
			expectDisclose: true,
			hidden:         []string{"agy --version"},
			absent:         genuiFixtureSearchDirs,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := workspace.DefaultSettings()
			settings.GenUI.Backend = tc.backend
			if tc.command != "" {
				backend := settings.GenUI.For(tc.backend)
				backend.Command = tc.command
				settings.GenUI.Backends[tc.backend] = backend
			}
			p, _ := settingsPanel(t, settings)
			state := p.status(tc.backend)
			state.probe = genui.ProbeResult{Status: tc.status, Detail: tc.detail}
			state.searchedDirs = append([]string(nil), genuiFixtureSearchDirs...)
			p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
				return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
			}

			app := laidOutPage(p, 1280)
			uitest.NoRepeatedActions(t, app, ui.Rect{})
			var textAllow []uitest.RepeatAllow
			if tc.status != genui.AgentMissing {
				textAllow = append(textAllow, uitest.RepeatAllow{
					Role:          ui.RoleText,
					Label:         "Done",
					ContainerRole: ui.RoleGroup,
					Containers:    []string{"Choose a backend", "Install " + backendNameForTest(tc.backend)},
				})
			}
			uitest.NoRepeatedText(t, app, ui.Rect{}, textAllow...)
			if tc.expectDisclose {
				uitest.HiddenBehindDisclosure(t, app, ui.Rect{}, "Searched folders and the self-check", portrait.Motion.Expand, tc.hidden...)
			}
			if len(tc.absent) > 0 {
				uitest.NoVisibleStrings(t, app, ui.Rect{}, tc.absent...)
			}
		})
	}
}

func TestGenUISettingsKeepsFailureMessageOnceWhenSetupDismissed(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendAntigravity
	p, _ := settingsPanel(t, settings)
	const failure = "The agent did not answer."
	p.status(genui.BackendAntigravity).probe = genui.ProbeResult{Status: genui.AgentFailed, Detail: failure}
	p.settingsMessage = failure
	p.setupDismissed = true

	app := laidOutPage(p, 1280)
	uitest.NoRepeatedActions(t, app, ui.Rect{})
	uitest.NoRepeatedText(t, app, ui.Rect{})
	uitest.NoRepeatedReasonGroups(t, app, ui.Rect{}, []string{failure})
}

func TestGenUISettingsKeepsTheRefreshFailureBehindDiagnostics(t *testing.T) {
	const raw = "exit status 127: fixture agent stderr detail"
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendAntigravity
	p, _ := settingsPanel(t, settings)
	work := syncedUI(p)
	p.probe = func(string) (genui.ProbeResult, error) {
		return genui.ProbeResult{Status: genui.AgentUnknown}, nil
	}
	p.refresh = func(string) (genui.ModelCatalog, error) {
		return genui.ModelCatalog{}, errors.New(raw)
	}
	app := pageTester(p, "")
	clickButton(t, app, "Test & Refresh")
	runUI(t, work)
	app.Frame()

	if p.settingsDetail != raw {
		t.Fatalf("the failure detail is %q, want the agent's raw error", p.settingsDetail)
	}
	if p.settingsMessage == "" || p.settingsMessage == raw {
		t.Fatalf("the foreground message is %q, want a conclusion", p.settingsMessage)
	}
	if !app.HasText(p.settingsMessage) {
		t.Fatalf("the page hides its conclusion: %q", app.Texts())
	}
	uitest.NoVisibleStrings(t, app, ui.Rect{}, raw)
	uitest.NoRepeatedActions(t, app, ui.Rect{})
	uitest.NoRepeatedText(t, app, ui.Rect{})
	uitest.NoRepeatedReasonGroups(t, app, ui.Rect{}, []string{"The agent did not answer"})
	uitest.HiddenBehindDisclosure(t, app, ui.Rect{}, "Failure details", portrait.Motion.Expand, raw)
}

func backendNameForTest(id string) string {
	info, ok := genui.BackendByID(id)
	if !ok {
		return id
	}
	return info.Name
}
