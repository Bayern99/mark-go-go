package nativefeynman

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/agentcli"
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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	settingsFixtureSearchDirs = []string{"/fixture/search-dir-a", "/fixture/search-dir-b"}
	settingsFixtureEnvVar     = "FEYNMAN_HOME=/fixture/env-home"
	settingsFixtureRuntimeDir = "/fixture/runtime/pi"
)

const (
	settingsFixturePandocDetail = "exit status 127: cannot execute /fixture/bin/pandoc"
	settingsFixtureCLIError     = "exit status 1: fixture feynman stderr: provider not configured"
	settingsFixtureDoctorOutput = "fixture doctor raw output"
	settingsFixtureGenUIError   = "exit status 127: fixture genui stderr detail"
	settingsFixtureGenUINotice  = "The agent did not answer. Run the command in Terminal, then choose Test & Refresh."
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
		Document: func() {
			source.View(false).Key("principles-doc").Style(s.Width(s.Fill), s.Height(s.Fill))
		},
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

	shell := nativeui.NewShell()
	shell.OpenSettings(f.route)
	state := nativeui.NewShellState(model)
	app := ui.NewTester(func() {
		shell.Mount(state, sceneActions(state), slots)
	}, float32(width), float32(height))
	app.Frame()
	if f.expandDisclosure != "" {
		trigger := uitest.Access(t, app, ui.RoleDisclosure, f.expandDisclosure)
		app.ClickAt(ui.Point{X: trigger.Bounds.X + trigger.Bounds.W/2, Y: trigger.Bounds.Y + trigger.Bounds.H/2})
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
