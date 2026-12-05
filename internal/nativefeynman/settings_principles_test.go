package nativefeynman

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/agentcli"
	"github.com/Bayern99/mark-go-go/internal/agentguide"
	"github.com/Bayern99/mark-go-go/internal/export/pandoc"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/ipc"
	"github.com/Bayern99/mark-go-go/internal/nativeai"
	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/nativegenui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

var (
	settingsFixtureSearchDirs = []string{"/fixture/search-dir-a", "/fixture/search-dir-b"}
	settingsFixtureEnvVar     = "FEYNMAN_HOME=/fixture/env-home"
	settingsFixtureRuntimeDir = "/fixture/runtime/pi"
	settingsFixtureRawError   = "exit status 127: fixture stderr detail"
)

const (
	settingsFixturePandocDetail = "exit status 127: cannot execute /fixture/bin/pandoc"
	settingsFixtureCLIError     = "exit status 1: fixture feynman stderr: provider not configured"
	settingsFixtureDoctorOutput = "fixture doctor raw output"
	settingsFixtureGenUIError   = "exit status 127: fixture genui stderr detail"
	settingsFixtureGenUINotice  = "The agent did not answer. Run the command in Terminal, then choose Test & Refresh."
	settingsFixturePandocNotice = "Pandoc at this path doesn't run. Check the path, then choose Test & Refresh."
)

type settingsShellFixture struct {
	route            string
	ready            bool
	feynmanState     readiness.State
	feynmanEmpty     bool
	feynmanNoRoot    bool
	feynmanMCPAdd    bool
	feynmanMCPEmpty  bool
	feynmanDisabled  bool
	genuiDisabled    bool
	dirtyPreferences map[string]string
	dirtySpace       string
	feynmanSearch    string
	genuiBackend     string
	genuiStatus      genui.AgentStatus
	genuiUnset       bool
	genuiDetail      string
	genuiMessage     string
	aiInstalled      bool
	aiExternalIPC    bool
	aiListening      bool
	aiUnshipped      bool
	pandocOutdated   bool
	pandocBroken     bool
	feynmanCLIError  string
	doctorUnparsed   bool
	genuiMessageRaw  string
	width, height    int
	expandDisclosure string
}

type renderedSettingsShell struct {
	app           *ui.Tester
	aiInstallPath string
	aiSocketPath  string
}

func renderSettingsShell(t *testing.T, f settingsShellFixture) renderedSettingsShell {
	t.Helper()
	width, height := f.width, f.height
	if width == 0 {
		width = 1280
	}
	if height == 0 {
		height = 2400
	}

	model := sceneModel(!f.feynmanDisabled, "preview")
	model.GenUI = !f.genuiDisabled
	model.Git = true
	model.Preferences = map[string]string{}
	for k, v := range f.dirtyPreferences {
		model.Preferences[k] = v
	}
	if f.dirtySpace != "" {
		model.Spaces = map[string]string{model.Workspace.Root: f.dirtySpace}
	}
	model.PreferenceFile = "/Users/ada/Library/Application Support/Mark Go Go/portrait.json"
	if f.pandocBroken {
		status := pandoc.Status{
			Path:    "/fixture/bin/pandoc",
			Error:   "Could not run pandoc --version: " + settingsFixturePandocDetail,
			Failure: pandoc.FailureNotRunning,
			Detail:  settingsFixturePandocDetail,
		}
		model.PandocStatus = nativeui.PandocStatusText(status, false)
		model.PandocDetail = nativeui.PandocStatusDetail(status, false)
	} else if f.ready {
		model.PandocStatus = nativeui.PandocStatusText(pandoc.Status{
			Available: true,
			Version:   "3.13",
			Path:      "/opt/homebrew/bin/pandoc",
		}, false)
	} else if f.pandocOutdated {
		status := pandoc.Status{
			Available: false,
			Version:   "2.14.2",
			Error:     "Pandoc 2.14.2 is too old; version 2.15.0 or later is required.",
			Failure:   pandoc.FailureOutdated,
		}
		model.PandocStatus = nativeui.PandocStatusText(status, false)
		model.PandocDetail = nativeui.PandocStatusDetail(status, false)
	} else {
		model.PandocStatus = nativeui.PandocStatusText(pandoc.Status{
			Available: false,
			Error:     "Pandoc 2.15.0 or later was not found.",
			Failure:   pandoc.FailureNotFound,
		}, false)
	}

	p := scenePanel()
	sceneFeynmanDetail(p)
	p.state.cliModels = &feynman.CLIModelListResult{Parsed: true, Tier: "priority", Models: []feynman.CLIModelEntry{
		{ID: "claude-sonnet-4-5", Provider: "anthropic", Name: "Claude Sonnet 4.5", Current: true},
		{ID: "claude-opus-4-1", Provider: "anthropic", Name: "Claude Opus 4.1"},
		{ID: "gpt-5.4", Provider: "openai", Name: "GPT-5.4"},
	}}
	p.state.models = []feynman.ResearchModel{
		{ID: "local-research", Provider: "local", Name: "Local Research"},
	}
	p.state.packages = &feynman.CLIPackageListResult{Parsed: true, Packages: []feynman.CLIPackageEntry{
		{Name: "reading-journal", Description: "Keep a record of sources and notes", Kind: "Workflow", Installed: true},
		{Name: "citation-audit", Description: "Verify citations before export", Kind: "Workflow", Installed: true},
		{Name: "paper-notes", Description: "Annotate papers as you read", Kind: "Skill"},
		{Name: "slide-draft", Description: "Outline a talk from notes", Kind: "Skill"},
	}}
	p.state.cliStatus = &feynman.CLIStatusResult{
		Parsed:      true,
		ServiceTier: "priority",
		Sections: []feynman.CLISection{{
			Title: "Runtime",
			Entries: []feynman.CLIKeyValue{
				{Key: "Pi runtime", Value: settingsFixtureRuntimeDir},
				{Key: "Environment", Value: settingsFixtureEnvVar},
			},
		}},
	}
	feynmanState := f.feynmanState
	if feynmanState == "" {
		if f.ready {
			feynmanState = readiness.Ready
		} else {
			feynmanState = readiness.NotInstalled
		}
	}
	p.readiness = readiness.Readiness{
		Dependency:   "Feynman CLI",
		State:        feynmanState,
		Detail:       feynmanFixtureDetail(feynmanState),
		SearchedDirs: append([]string(nil), settingsFixtureSearchDirs...),
		CheckedAt:    time.Date(2026, time.December, 4, 10, 0, 0, 0, time.UTC),
		Action:       feynmanFixtureAction(feynmanState),
	}
	p.readinessFn = func() readiness.Readiness { return p.readiness }
	if f.feynmanEmpty || feynmanState == readiness.NotInstalled || feynmanState == readiness.NeedsLogin {
		p.state.cliModels = &feynman.CLIModelListResult{Parsed: true}
		p.state.models = nil
	}
	if f.feynmanNoRoot {
		p.state.root = ""
		model.Workspace.Root = ""
	}
	if f.feynmanMCPAdd {
		p.mcpAddOpen = true
	}
	if f.feynmanMCPEmpty {
		p.state.mcpServers = &feynman.CLIMCPListResult{Parsed: true}
	}
	if f.feynmanSearch != "" {
		p.searchProvider = f.feynmanSearch
	}
	if f.feynmanCLIError != "" {
		p.state.cliError = f.feynmanCLIError
	}
	if f.doctorUnparsed {
		p.state.doctorResult = &feynman.CLIDoctorResult{
			Command:   "feynman doctor --json",
			RawOutput: settingsFixtureDoctorOutput,
			Error:     settingsFixtureCLIError,
		}
	}

	genuiSettings := workspace.DefaultSettings()
	genuiBackend := f.genuiBackend
	if genuiBackend == "" && !f.genuiUnset {
		genuiBackend = genui.BackendCodex
	}
	genuiSettings.GenUI.Backend = genuiBackend
	if genuiBackend == genui.BackendCustom {
		custom := genuiSettings.GenUI.For(genui.BackendCustom)
		custom.Command = "custom-acp-fixture"
		custom.Args = []string{"--stdio"}
		genuiSettings.GenUI.Backends[genui.BackendCustom] = custom
	}
	genuiStatus := f.genuiStatus
	if genuiStatus == "" && !f.genuiUnset {
		if f.ready {
			genuiStatus = genui.AgentReady
		} else {
			genuiStatus = genui.AgentMissing
		}
	}
	genuiState := nativegenui.SceneSettingsState{
		Settings:     genuiSettings,
		Unset:        f.genuiUnset,
		SearchedDirs: append([]string(nil), settingsFixtureSearchDirs...),
		Message:      f.genuiMessage,
		Detail:       f.genuiMessageRaw,
	}
	if !f.genuiUnset {
		genuiState.Status = genui.ProbeResult{Status: genuiStatus, Detail: f.genuiDetail}
		if genuiStatus == genui.AgentReady {
			genuiState.Status.Version = "1.0.0"
			genuiState.Catalog = genui.ModelCatalog{
				Models: []genui.ModelOption{
					{ID: "claude-sonnet-4-5", Name: "Claude Sonnet 4.5"},
					{ID: "gpt-5.4", Name: "GPT-5.4"},
				},
				CurrentModel: "claude-sonnet-4-5",
			}
		}
	}

	aiSource := ""
	if !f.aiUnshipped {
		aiSource = filepath.Join(t.TempDir(), agentcli.Name)
		if err := os.WriteFile(aiSource, []byte("#!/bin/sh\necho markgogo\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	aiDir := filepath.Join(t.TempDir(), "fixture-bin")
	installer := agentcli.Installer{Source: aiSource, Dir: aiDir}
	if f.aiInstalled && !f.aiUnshipped {
		if err := installer.Install(); err != nil {
			t.Fatal(err)
		}
	}
	aiUserData := filepath.Join(t.TempDir(), "fixture-userdata")
	aiSettings := workspace.DefaultSettings()
	aiSettings.ExternalIPC = f.aiExternalIPC
	aiListening := f.aiListening
	aiPage := nativeai.SceneSettings(nativeai.SceneSettingsState{
		Install:     installer,
		UserDataDir: aiUserData,
		Settings:    aiSettings,
		Channel: nativeai.Channel{
			Listening: func() bool { return aiListening },
			LastCall:  func() (string, time.Time, bool) { return "", time.Time{}, false },
		},
	})

	source := nativeeditor.New(sceneDocument)
	slots := nativeui.Slots{
		Document: func(c *ui.Context) { source.View(c.Key("principles-doc"), false).Fill() },
		Settings: append(p.settingsPages(), nativegenui.SceneSettings(genuiState), aiPage),
		PluginReadiness: map[string]func() (readiness.Readiness, bool){
			"feynman": p.pluginReadiness,
			"genui": func() (readiness.Readiness, bool) {
				if f.genuiUnset {
					return readiness.Readiness{}, false
				}
				return genuiState.Status.Readiness("GenUI", settingsFixtureSearchDirs, time.Date(2026, time.December, 4, 10, 0, 0, 0, time.UTC)), true
			},
		},
	}

	shell := nativeui.Shell{}
	shell.OpenSettings(f.route)
	app := ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, model, sceneActions(&model), slots)
	}, width, height)
	app.Frame()
	if f.expandDisclosure != "" {
		trigger := uitest.Access(t, app, ui.RoleDisclosure, f.expandDisclosure)
		app.ClickAt(trigger.Bounds.X+trigger.Bounds.W/2, trigger.Bounds.Y+trigger.Bounds.H/2)
		app.Advance(portrait.Motion.Expand)
		app.Frame()
	}

	return renderedSettingsShell{
		app:           app,
		aiInstallPath: installer.Path(),
		aiSocketPath:  ipc.SocketPath(aiUserData),
	}
}

func feynmanFixtureDetail(state readiness.State) string {
	switch state {
	case readiness.NotInstalled:
		return "The Feynman CLI executable feynman was not found."
	case readiness.NeedsLogin:
		return "Feynman is connected, but it reports no available models."
	case readiness.Outdated:
		return "Feynman CLI needs an update."
	case readiness.Broken:
		return "Feynman CLI did not start."
	default:
		return "Feynman CLI is installed."
	}
}

func feynmanFixtureAction(state readiness.State) *readiness.Action {
	switch state {
	case readiness.NotInstalled:
		return &readiness.Action{Label: "Install Feynman CLI using the installation guide.", URL: "https://feynman.is/docs/getting-started/setup"}
	case readiness.NeedsLogin:
		return &readiness.Action{Label: "Run Setup in Terminal"}
	default:
		return nil
	}
}

func feynmanWideShellTabAllow() []uitest.RepeatAllow {
	return []uitest.RepeatAllow{
		{
			Role:          ui.RoleTab,
			Label:         "General",
			ContainerRole: ui.RoleTabList,
			Containers:    []string{"Settings categories", "Feynman sections"},
		},
		{
			Role:          ui.RoleTab,
			Label:         "Diagnostics",
			ContainerRole: ui.RoleTabList,
			Containers:    []string{"Settings categories", "Feynman sections"},
		},
	}
}

func TestSettingsPagesShowNoSearchDirsWhenReady(t *testing.T) {
	t.Setenv("CODEX_PATH", "/fixture/bin/codex")
	nativeui.DiagnosticsReport = func() string {
		return `{"searchedDirs":["/fixture/search-dir-a","/fixture/search-dir-b"],"env":"` + settingsFixtureEnvVar + `","error":"` + settingsFixtureRawError + `"}`
	}
	t.Cleanup(func() { nativeui.DiagnosticsReport = nil })

	pages := []struct {
		name    string
		fixture settingsShellFixture
	}{
		{name: "general", fixture: settingsShellFixture{route: "general", ready: true}},
		{name: "appearance", fixture: settingsShellFixture{route: "appearance", ready: true}},
		{name: "editor", fixture: settingsShellFixture{route: "editor", ready: true}},
		{name: "shortcuts", fixture: settingsShellFixture{route: "shortcuts", ready: true}},
		{name: "plugins", fixture: settingsShellFixture{route: "plugins", ready: true}},
		{name: "external_agents", fixture: settingsShellFixture{route: "ai-integration", ready: true, aiInstalled: true, aiExternalIPC: true, aiListening: true}},
		{name: "export", fixture: settingsShellFixture{route: "export", ready: true}},
		{name: "diagnostics", fixture: settingsShellFixture{route: "diagnostics", ready: true}},
		{name: "genui_codex", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendCodex}},
		{name: "genui_antigravity", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendAntigravity}},
		{name: "genui_pi", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendPi}},
		{name: "genui_custom", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendCustom}},
		{name: "feynman_general", fixture: settingsShellFixture{route: "plugins/feynman/general", ready: true}},
		{name: "feynman_models", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: true}},
		{name: "feynman_models_empty", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: true, feynmanEmpty: true}},
		{name: "feynman_search", fixture: settingsShellFixture{route: "plugins/feynman/search", ready: true}},
		{name: "feynman_mcp", fixture: settingsShellFixture{route: "plugins/feynman/mcp", ready: true}},
		{name: "feynman_packages", fixture: settingsShellFixture{route: "plugins/feynman/packages", ready: true}},
		{name: "feynman_diagnostics", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true}},
	}

	for _, tc := range pages {
		t.Run(tc.name, func(t *testing.T) {
			rendered := renderSettingsShell(t, tc.fixture)
			uitest.NoSearchDirsWhenReady(t, rendered.app, ui.Rect{}, portrait.Motion.Expand, settingsFixtureSearchDirs...)
		})
	}
}

func TestSettingsPagesHideDiagnosticsUntilExpanded(t *testing.T) {
	t.Setenv("CODEX_PATH", "/fixture/bin/codex")
	nativeui.DiagnosticsReport = func() string {
		return `{"searchedDirs":["/fixture/search-dir-a","/fixture/search-dir-b"],"env":"` + settingsFixtureEnvVar + `","command":"codex-acp --version","error":"` + settingsFixtureRawError + `"}`
	}
	t.Cleanup(func() { nativeui.DiagnosticsReport = nil })

	cases := []struct {
		name       string
		fixture    settingsShellFixture
		disclosure string
		hidden     []string
		absent     []string
	}{
		{
			name:    "plugins_not_ready",
			fixture: settingsShellFixture{route: "plugins", ready: false, feynmanState: readiness.NotInstalled, genuiBackend: genui.BackendCodex, genuiStatus: genui.AgentMissing},
			absent:  append(append([]string(nil), settingsFixtureSearchDirs...), "codex-acp --version", settingsFixtureEnvVar, settingsFixtureRawError),
		},
		{
			name:    "export_not_found",
			fixture: settingsShellFixture{route: "export", ready: false},
			absent:  append(append([]string(nil), settingsFixtureSearchDirs...), "pandoc --version", settingsFixtureRawError),
		},
		{
			name:    "export_outdated",
			fixture: settingsShellFixture{route: "export", ready: false, pandocOutdated: true},
			absent:  append(append([]string(nil), settingsFixtureSearchDirs...), "pandoc --version", settingsFixtureRawError),
		},
		{
			name:    "diagnostics_hides_report_behind_copy",
			fixture: settingsShellFixture{route: "diagnostics", ready: false},
			absent:  append(append([]string(nil), settingsFixtureSearchDirs...), "codex-acp --version", settingsFixtureEnvVar, settingsFixtureRawError),
		},
		{
			name:       "external_agents_not_installed",
			fixture:    settingsShellFixture{route: "ai-integration", ready: false, aiInstalled: false, aiExternalIPC: false, aiListening: false},
			disclosure: "Advanced",
			hidden:     []string{agentguide.MCPConfig},
		},
		{
			name:       "genui_codex_missing",
			fixture:    settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendCodex, genuiStatus: genui.AgentMissing, genuiDetail: "codex-acp was not found."},
			disclosure: "Searched folders and the self-check",
			hidden:     []string{"/fixture/search-dir-a", "/fixture/search-dir-b", "codex-acp --version && /fixture/bin/codex --version"},
		},
		{
			name:       "genui_antigravity_missing",
			fixture:    settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendAntigravity, genuiStatus: genui.AgentMissing, genuiDetail: "agy was not found."},
			disclosure: "Searched folders and the self-check",
			hidden:     []string{"/fixture/search-dir-a", "/fixture/search-dir-b", "agy --version"},
		},
		{
			name:       "genui_pi_missing",
			fixture:    settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendPi, genuiStatus: genui.AgentMissing, genuiDetail: "pi was not found."},
			disclosure: "Searched folders and the self-check",
			hidden:     []string{"/fixture/search-dir-a", "/fixture/search-dir-b", "pi --version"},
		},
		{
			name:       "genui_custom_missing",
			fixture:    settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendCustom, genuiStatus: genui.AgentMissing, genuiDetail: "custom-acp-fixture was not found."},
			disclosure: "Searched folders and the self-check",
			hidden:     []string{"/fixture/search-dir-a", "/fixture/search-dir-b", "custom-acp-fixture --version"},
		},
		{
			name:    "genui_unset",
			fixture: settingsShellFixture{route: "genui", ready: false, genuiUnset: true},
			absent:  append(append([]string(nil), settingsFixtureSearchDirs...), "codex-acp --version", "/fixture/bin/codex"),
		},
		{
			name:       "genui_needs_login",
			fixture:    settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendCodex, genuiStatus: genui.AgentLoginRequired},
			disclosure: "Searched folders and the self-check",
			hidden:     []string{"codex-acp --version && /fixture/bin/codex --version"},
			absent:     settingsFixtureSearchDirs,
		},
		{
			name:       "feynman_general_missing",
			fixture:    settingsShellFixture{route: "plugins/feynman/general", ready: false, feynmanState: readiness.NotInstalled},
			disclosure: "Searched folders",
			hidden:     settingsFixtureSearchDirs,
		},
		{
			name:       "feynman_models_missing",
			fixture:    settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NotInstalled},
			disclosure: "Searched folders",
			hidden:     settingsFixtureSearchDirs,
		},
		{
			name:       "feynman_search_missing",
			fixture:    settingsShellFixture{route: "plugins/feynman/search", ready: false, feynmanState: readiness.NotInstalled},
			disclosure: "Searched folders",
			hidden:     settingsFixtureSearchDirs,
		},
		{
			name:       "feynman_mcp_missing",
			fixture:    settingsShellFixture{route: "plugins/feynman/mcp", ready: false, feynmanState: readiness.NotInstalled},
			disclosure: "Searched folders",
			hidden:     settingsFixtureSearchDirs,
		},
		{
			name:       "feynman_packages_missing",
			fixture:    settingsShellFixture{route: "plugins/feynman/packages", ready: false, feynmanState: readiness.NotInstalled},
			disclosure: "Searched folders",
			hidden:     settingsFixtureSearchDirs,
		},
		{
			name:       "feynman_diagnostics_missing",
			fixture:    settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.NotInstalled},
			disclosure: "Searched folders",
			hidden:     settingsFixtureSearchDirs,
		},
		{
			name:    "feynman_models_needs_login",
			fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NeedsLogin},
			absent:  settingsFixtureSearchDirs,
		},
		{
			name:    "feynman_diagnostics_outdated",
			fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.Outdated},
			absent:  settingsFixtureSearchDirs,
		},
		{
			name:    "feynman_diagnostics_broken",
			fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.Broken},
			absent:  settingsFixtureSearchDirs,
		},
		{
			name:       "feynman_diagnostics_ready_runtime_details",
			fixture:    settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true},
			disclosure: "Runtime",
			hidden:     []string{settingsFixtureRuntimeDir, settingsFixtureEnvVar},
			absent:     settingsFixtureSearchDirs,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendered := renderSettingsShell(t, tc.fixture)
			hidden := append([]string(nil), tc.hidden...)
			if tc.name == "external_agents_not_installed" {
				hidden = append(hidden, rendered.aiInstallPath, rendered.aiSocketPath)
			}
			if tc.disclosure != "" {
				uitest.HiddenBehindDisclosure(t, rendered.app, ui.Rect{}, tc.disclosure, portrait.Motion.Expand, hidden...)
			}
			if len(tc.absent) > 0 {
				uitest.NoVisibleStrings(t, rendered.app, ui.Rect{}, tc.absent...)
			}
		})
	}
}

func TestSettingsPagesKeepFailureDetailsBehindDiagnostics(t *testing.T) {
	cases := []struct {
		name       string
		fixture    settingsShellFixture
		disclosure string
		notice     string
		hidden     []string
		allow      []uitest.RepeatAllow
	}{
		{
			name:       "pandoc_run_failure",
			fixture:    settingsShellFixture{route: "export", ready: true, pandocBroken: true},
			disclosure: "Pandoc diagnostics",
			notice:     settingsFixturePandocNotice,
			hidden:     []string{settingsFixturePandocDetail, "/fixture/bin/pandoc --version"},
		},
		{
			name:       "genui_refresh_failure",
			fixture:    settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendAntigravity, genuiMessage: settingsFixtureGenUINotice, genuiMessageRaw: settingsFixtureGenUIError},
			disclosure: "Failure details",
			notice:     settingsFixtureGenUINotice,
			hidden:     []string{settingsFixtureGenUIError},
		},
		{
			name:       "feynman_cli_failure",
			fixture:    settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true, feynmanCLIError: settingsFixtureCLIError},
			disclosure: "Feynman CLI details",
			notice:     feynmanCLIErrorNotice,
			hidden:     []string{settingsFixtureCLIError},
			allow:      feynmanWideShellTabAllow(),
		},
		{
			name:       "feynman_doctor_failure",
			fixture:    settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true, doctorUnparsed: true},
			disclosure: "Doctor details",
			notice:     "Doctor did not finish. Run it in Terminal to see what it says.",
			hidden:     []string{settingsFixtureDoctorOutput, settingsFixtureCLIError, "feynman doctor --json"},
			allow:      feynmanWideShellTabAllow(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendered := renderSettingsShell(t, tc.fixture)
			if !rendered.app.HasText(tc.notice) {
				t.Fatalf("the page hides its conclusion %q; texts: %q", tc.notice, rendered.app.Texts())
			}
			uitest.NoVisibleStrings(t, rendered.app, ui.Rect{}, tc.hidden...)
			uitest.NoRepeatedActions(t, rendered.app, ui.Rect{}, tc.allow...)
			content := uitest.Access(t, rendered.app, ui.RoleScroll, "Settings content")
			uitest.NoRepeatedText(t, rendered.app, content.Bounds)
			uitest.HiddenBehindDisclosure(t, rendered.app, ui.Rect{}, tc.disclosure, portrait.Motion.Expand, tc.hidden...)
		})
	}
}

func TestSettingsPagesRepeatNoActionOnOneScreen(t *testing.T) {
	cases := []struct {
		name    string
		fixture settingsShellFixture
		allow   []uitest.RepeatAllow
	}{
		{name: "general_ready", fixture: settingsShellFixture{route: "general", ready: true}},
		{name: "general_narrow", fixture: settingsShellFixture{route: "general", ready: true, width: 640, height: 1200}},
		{name: "appearance_ready", fixture: settingsShellFixture{route: "appearance", ready: true}},
		{name: "appearance_dirty", fixture: settingsShellFixture{route: "appearance", ready: true, dirtySpace: "MetalWater"}},
		{
			name:    "editor_ready",
			fixture: settingsShellFixture{route: "editor", ready: true},
			allow: []uitest.RepeatAllow{
				{Role: ui.RoleButton, Label: "Decrease value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
				{Role: ui.RoleButton, Label: "Increase value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
			},
		},
		{
			name:    "editor_dirty",
			fixture: settingsShellFixture{route: "editor", ready: true, dirtyPreferences: map[string]string{"mgo.editor.readingSize": "17"}},
			allow: []uitest.RepeatAllow{
				{Role: ui.RoleButton, Label: "Decrease value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
				{Role: ui.RoleButton, Label: "Increase value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
			},
		},
		{name: "shortcuts_ready", fixture: settingsShellFixture{route: "shortcuts", ready: true}},
		{name: "plugins_ready", fixture: settingsShellFixture{route: "plugins", ready: true}},
		{name: "plugins_not_ready", fixture: settingsShellFixture{route: "plugins", ready: false, feynmanState: readiness.NotInstalled, genuiStatus: genui.AgentMissing}},
		{name: "plugins_disabled_not_ready", fixture: settingsShellFixture{route: "plugins", ready: false, feynmanDisabled: true, genuiDisabled: true, feynmanState: readiness.NotInstalled, genuiStatus: genui.AgentMissing}},
		{name: "external_agents_ready", fixture: settingsShellFixture{route: "ai-integration", ready: true, aiInstalled: true, aiExternalIPC: true, aiListening: true}},
		{name: "external_agents_not_installed", fixture: settingsShellFixture{route: "ai-integration", ready: false}},
		{name: "external_agents_unshipped", fixture: settingsShellFixture{route: "ai-integration", ready: false, aiUnshipped: true}},
		{
			name:    "external_agents_advanced_expanded",
			fixture: settingsShellFixture{route: "ai-integration", ready: true, aiInstalled: true, aiExternalIPC: true, aiListening: true, expandDisclosure: "Advanced"},
			allow: []uitest.RepeatAllow{
				{Role: ui.RoleButton, Label: "Copy", ContainerRole: ui.RoleGroup, Containers: []string{"Copy connection", "Skill", "MCP (stdio)"}},
			},
		},
		{name: "export_ready", fixture: settingsShellFixture{route: "export", ready: true}},
		{name: "export_not_found", fixture: settingsShellFixture{route: "export", ready: false}},
		{name: "export_pandoc_failure", fixture: settingsShellFixture{route: "export", ready: true, pandocBroken: true}},
		{name: "diagnostics_ready", fixture: settingsShellFixture{route: "diagnostics", ready: true}},
		{name: "genui_ready", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendAntigravity}},
		{name: "genui_unset", fixture: settingsShellFixture{route: "genui", ready: false, genuiUnset: true}},
		{name: "genui_failure_details", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendAntigravity, genuiMessage: settingsFixtureGenUINotice, genuiMessageRaw: settingsFixtureGenUIError}},
		{name: "feynman_cli_failure", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true, feynmanCLIError: settingsFixtureCLIError}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_doctor_failure", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true, doctorUnparsed: true}, allow: feynmanWideShellTabAllow()},
		{name: "genui_missing", fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendCodex, genuiStatus: genui.AgentMissing, genuiDetail: "codex-acp was not found."}},
		{name: "genui_needs_login", fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendAntigravity, genuiStatus: genui.AgentLoginRequired}},
		{name: "genui_pi_needs_login", fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendPi, genuiStatus: genui.AgentLoginRequired}},
		{name: "genui_failed", fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendAntigravity, genuiStatus: genui.AgentFailed, genuiDetail: "The agent did not answer.", genuiMessage: "The agent did not answer."}},
		{name: "genui_custom_ready", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendCustom}},
		{name: "feynman_general_ready", fixture: settingsShellFixture{route: "plugins/feynman/general", ready: true}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_general_missing", fixture: settingsShellFixture{route: "plugins/feynman/general", ready: false, feynmanState: readiness.NotInstalled}, allow: feynmanWideShellTabAllow()},
		{
			name:    "feynman_models_ready",
			fixture: settingsShellFixture{route: "plugins/feynman/models", ready: true},
			allow: append(feynmanWideShellTabAllow(),
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Log out", ContainerRole: ui.RoleGroup, Containers: []string{"Anthropic models", "OpenAI models"}},
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Set default", ContainerRole: ui.RoleGroup, Containers: []string{"Claude Opus 4.1", "GPT-5.4", "Local Research"}},
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Sign in in Terminal", ContainerRole: ui.RoleGroup, Containers: []string{"Local models", "Provider id"}},
			),
		},
		{name: "feynman_models_empty_ready", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: true, feynmanEmpty: true}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_models_missing", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NotInstalled}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_models_needs_login", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NeedsLogin}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_models_narrow", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NotInstalled, width: 640, height: 1400}},
		{name: "feynman_search_ready", fixture: settingsShellFixture{route: "plugins/feynman/search", ready: true}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_search_dirty", fixture: settingsShellFixture{route: "plugins/feynman/search", ready: true, feynmanSearch: "exa"}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_search_missing", fixture: settingsShellFixture{route: "plugins/feynman/search", ready: false, feynmanState: readiness.NotInstalled}, allow: feynmanWideShellTabAllow()},
		{
			name:    "feynman_mcp_ready",
			fixture: settingsShellFixture{route: "plugins/feynman/mcp", ready: true},
			allow: append(feynmanWideShellTabAllow(),
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Remove", ContainerRole: ui.RoleGroup, Containers: []string{"library-catalogue", "reading-notes"}},
			),
		},
		{name: "feynman_mcp_empty", fixture: settingsShellFixture{route: "plugins/feynman/mcp", ready: true, feynmanMCPEmpty: true}, allow: feynmanWideShellTabAllow()},
		{
			name:    "feynman_mcp_add_form",
			fixture: settingsShellFixture{route: "plugins/feynman/mcp", ready: true, feynmanMCPAdd: true},
			allow: append(feynmanWideShellTabAllow(),
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Remove", ContainerRole: ui.RoleGroup, Containers: []string{"library-catalogue", "reading-notes"}},
			),
		},
		{
			name:    "feynman_packages_ready",
			fixture: settingsShellFixture{route: "plugins/feynman/packages", ready: true},
			allow: append(feynmanWideShellTabAllow(),
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Remove", ContainerRole: ui.RoleGroup, Containers: []string{"reading-journal", "citation-audit"}},
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Update", ContainerRole: ui.RoleGroup, Containers: []string{"reading-journal", "citation-audit"}},
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Install", ContainerRole: ui.RoleGroup, Containers: []string{"paper-notes", "slide-draft"}},
			),
		},
		{name: "feynman_diagnostics_ready", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_diagnostics_missing", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.NotInstalled}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_diagnostics_needs_login", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.NeedsLogin}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_diagnostics_outdated", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.Outdated}, allow: feynmanWideShellTabAllow()},
		{name: "feynman_diagnostics_broken", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.Broken}, allow: feynmanWideShellTabAllow()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendered := renderSettingsShell(t, tc.fixture)
			uitest.NoRepeatedActions(t, rendered.app, ui.Rect{}, tc.allow...)
		})
	}
}

func TestSettingsPagesRepeatNoReasonOrEmptyStateOnOneScreen(t *testing.T) {
	reasonGroups := [][]string{
		{"Feynman CLI is not installed"},
		{"Feynman CLI is outdated"},
		{"Feynman CLI cannot run"},
		{"No models available", "No models yet"},
		{"No MCP servers configured"},
		{"Open a workspace folder"},
		{"No GenUI backend is set up"},
		{"Test & Refresh to load the models the backend offers"},
		{"codex-acp was not found"},
		{"The agent did not answer"},
		{"Pandoc 2.15.0 or later was not found", "Not found"},
		{"Pandoc at this path doesn't run"},
		{"Doctor did not finish"},
		{"The Feynman CLI did not answer"},
		{"Another copy of Mark Go Go may already be listening"},
	}

	cases := []struct {
		name      string
		fixture   settingsShellFixture
		textAllow []uitest.RepeatAllow
	}{
		{name: "general_ready", fixture: settingsShellFixture{route: "general", ready: true}},
		{name: "appearance_ready", fixture: settingsShellFixture{route: "appearance", ready: true}},
		{name: "editor_ready", fixture: settingsShellFixture{route: "editor", ready: true}},
		{name: "shortcuts_ready", fixture: settingsShellFixture{route: "shortcuts", ready: true}},
		{name: "plugins_ready", fixture: settingsShellFixture{route: "plugins", ready: true}},
		{name: "plugins_not_ready", fixture: settingsShellFixture{route: "plugins", ready: false, feynmanState: readiness.NotInstalled, genuiStatus: genui.AgentMissing}},
		{
			name:    "plugins_disabled_not_ready",
			fixture: settingsShellFixture{route: "plugins", ready: false, feynmanDisabled: true, genuiDisabled: true, feynmanState: readiness.NotInstalled, genuiStatus: genui.AgentMissing},
			textAllow: []uitest.RepeatAllow{
				{Role: ui.RoleText, Label: "Not installed", ContainerRole: ui.RoleGroup, Containers: []string{"Feynman Research", "GenUI"}},
			},
		},
		{name: "external_agents_ready", fixture: settingsShellFixture{route: "ai-integration", ready: true, aiInstalled: true, aiExternalIPC: true, aiListening: true}},
		{name: "external_agents_not_answering_collapsed", fixture: settingsShellFixture{route: "ai-integration", ready: false, aiInstalled: true, aiExternalIPC: true, aiListening: false}},
		{name: "external_agents_not_answering_expanded", fixture: settingsShellFixture{route: "ai-integration", ready: false, aiInstalled: true, aiExternalIPC: true, aiListening: false, expandDisclosure: "Advanced"}},
		{name: "export_ready", fixture: settingsShellFixture{route: "export", ready: true}},
		{name: "export_not_found", fixture: settingsShellFixture{route: "export", ready: false}},
		{name: "export_pandoc_failure", fixture: settingsShellFixture{route: "export", ready: true, pandocBroken: true}},
		{name: "diagnostics_ready", fixture: settingsShellFixture{route: "diagnostics", ready: true}},
		{name: "feynman_cli_failure", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true, feynmanCLIError: settingsFixtureCLIError}, textAllow: feynmanWideShellTabAllow()},
		{name: "feynman_doctor_failure", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true, doctorUnparsed: true}, textAllow: feynmanWideShellTabAllow()},
		{name: "genui_failure_details", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendAntigravity, genuiMessage: settingsFixtureGenUINotice, genuiMessageRaw: settingsFixtureGenUIError}},
		{name: "genui_ready", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendAntigravity}},
		{name: "genui_unset", fixture: settingsShellFixture{route: "genui", ready: false, genuiUnset: true}},
		{name: "genui_missing", fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendCodex, genuiStatus: genui.AgentMissing, genuiDetail: "codex-acp was not found."}},
		{
			name:    "genui_needs_login",
			fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendAntigravity, genuiStatus: genui.AgentLoginRequired},
			textAllow: []uitest.RepeatAllow{
				{Role: ui.RoleText, Label: "Done", ContainerRole: ui.RoleGroup, Containers: []string{"Choose a backend", "Install Antigravity"}},
			},
		},
		{
			name:    "genui_failed",
			fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendAntigravity, genuiStatus: genui.AgentFailed, genuiDetail: "The agent did not answer.", genuiMessage: "The agent did not answer."},
			textAllow: []uitest.RepeatAllow{
				{Role: ui.RoleText, Label: "Done", ContainerRole: ui.RoleGroup, Containers: []string{"Choose a backend", "Install Antigravity"}},
			},
		},
		{name: "feynman_general_missing", fixture: settingsShellFixture{route: "plugins/feynman/general", ready: false, feynmanState: readiness.NotInstalled}},
		{
			name:    "feynman_models_ready",
			fixture: settingsShellFixture{route: "plugins/feynman/models", ready: true},
			textAllow: []uitest.RepeatAllow{
				{Role: ui.RoleText, Label: "Account", ContainerRole: ui.RoleGroup, Containers: []string{"Anthropic models", "OpenAI models", "Local models"}},
				{Role: ui.RoleText, Label: "Signed in", ContainerRole: ui.RoleGroup, Containers: []string{"Anthropic models", "OpenAI models"}},
				{Role: ui.RoleText, Label: "Anthropic", ContainerRole: ui.RoleGroup, Containers: []string{"Anthropic models", "Claude Sonnet 4.5", "Claude Opus 4.1"}},
				{Role: ui.RoleText, Label: "OpenAI", ContainerRole: ui.RoleGroup, Containers: []string{"OpenAI models", "GPT-5.4"}},
				{Role: ui.RoleText, Label: "Local", ContainerRole: ui.RoleGroup, Containers: []string{"Local models", "Local Research"}},
				{Role: ui.RoleText, Label: "In picker", ContainerRole: ui.RoleGroup, Containers: []string{"Claude Sonnet 4.5", "Claude Opus 4.1", "GPT-5.4", "Local Research"}},
			},
		},
		{name: "feynman_models_empty_ready", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: true, feynmanEmpty: true}},
		{name: "feynman_models_missing", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NotInstalled}},
		{name: "feynman_models_needs_login", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NeedsLogin}},
		{name: "feynman_models_no_workspace_missing", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NotInstalled, feynmanNoRoot: true}},
		{name: "feynman_search_ready", fixture: settingsShellFixture{route: "plugins/feynman/search", ready: true}},
		{
			name:    "feynman_mcp_ready",
			fixture: settingsShellFixture{route: "plugins/feynman/mcp", ready: true},
			textAllow: []uitest.RepeatAllow{
				{Role: ui.RoleText, Label: "Ready", ContainerRole: ui.RoleGroup, Containers: []string{"library-catalogue", "reading-notes"}},
			},
		},
		{name: "feynman_mcp_empty", fixture: settingsShellFixture{route: "plugins/feynman/mcp", ready: true, feynmanMCPEmpty: true}},
		{name: "feynman_packages_ready", fixture: settingsShellFixture{route: "plugins/feynman/packages", ready: true}},
		{name: "feynman_diagnostics_ready", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true}},
		{name: "feynman_diagnostics_missing", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.NotInstalled}},
		{name: "feynman_diagnostics_needs_login", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.NeedsLogin}},
		{name: "feynman_diagnostics_outdated", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.Outdated}},
		{name: "feynman_diagnostics_broken", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.Broken}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendered := renderSettingsShell(t, tc.fixture)
			content := uitest.Access(t, rendered.app, ui.RoleScroll, "Settings content")
			uitest.NoRepeatedText(t, rendered.app, content.Bounds, tc.textAllow...)
			uitest.NoRepeatedReasonGroups(t, rendered.app, content.Bounds, reasonGroups...)
		})
	}
}
