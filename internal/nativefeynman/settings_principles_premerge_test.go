//go:build premerge || race

package nativefeynman

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/agentguide"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

const settingsFixtureRawError = "exit status 127: fixture stderr detail"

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

func TestSettingsPagesDoNotRepeatActionsOrText(t *testing.T) {
	type scope uint8
	const (
		actionsOnly scope = iota + 1
		textOnly
	)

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
		name        string
		fixture     settingsShellFixture
		only        scope
		actionAllow []uitest.RepeatAllow
		textAllow   []uitest.RepeatAllow
	}{
		{name: "general_ready", fixture: settingsShellFixture{route: "general", ready: true}},
		{name: "general_narrow", fixture: settingsShellFixture{route: "general", ready: true, width: 640, height: 1200}, only: actionsOnly},
		{name: "appearance_ready", fixture: settingsShellFixture{route: "appearance", ready: true}},
		{name: "appearance_dirty", fixture: settingsShellFixture{route: "appearance", ready: true, dirtySpace: "MetalWater"}, only: actionsOnly},
		{
			name:    "editor_ready",
			fixture: settingsShellFixture{route: "editor", ready: true},
			actionAllow: []uitest.RepeatAllow{
				{Role: ui.RoleButton, Label: "Decrease value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
				{Role: ui.RoleButton, Label: "Increase value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
			},
		},
		{
			name:    "editor_dirty",
			fixture: settingsShellFixture{route: "editor", ready: true, dirtyPreferences: map[string]string{"mgo.editor.readingSize": "17"}},
			only:    actionsOnly,
			actionAllow: []uitest.RepeatAllow{
				{Role: ui.RoleButton, Label: "Decrease value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
				{Role: ui.RoleButton, Label: "Increase value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
			},
		},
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
		{name: "external_agents_not_installed", fixture: settingsShellFixture{route: "ai-integration", ready: false}, only: actionsOnly},
		{name: "external_agents_unshipped", fixture: settingsShellFixture{route: "ai-integration", ready: false, aiUnshipped: true}, only: actionsOnly},
		{name: "external_agents_not_answering_collapsed", fixture: settingsShellFixture{route: "ai-integration", ready: false, aiInstalled: true, aiExternalIPC: true, aiListening: false}, only: textOnly},
		{name: "external_agents_not_answering_expanded", fixture: settingsShellFixture{route: "ai-integration", ready: false, aiInstalled: true, aiExternalIPC: true, aiListening: false, expandDisclosure: "Advanced"}, only: textOnly},
		{
			name:    "external_agents_advanced_expanded",
			fixture: settingsShellFixture{route: "ai-integration", ready: true, aiInstalled: true, aiExternalIPC: true, aiListening: true, expandDisclosure: "Advanced"},
			only:    actionsOnly,
			actionAllow: []uitest.RepeatAllow{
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
		{name: "feynman_cli_failure", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true, feynmanCLIError: settingsFixtureCLIError}, actionAllow: feynmanWideShellTabAllow(), textAllow: feynmanWideShellTabAllow()},
		{name: "feynman_doctor_failure", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true, doctorUnparsed: true}, actionAllow: feynmanWideShellTabAllow(), textAllow: feynmanWideShellTabAllow()},
		{name: "genui_missing", fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendCodex, genuiStatus: genui.AgentMissing, genuiDetail: "codex-acp was not found."}},
		{
			name:    "genui_needs_login",
			fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendAntigravity, genuiStatus: genui.AgentLoginRequired},
			textAllow: []uitest.RepeatAllow{
				{Role: ui.RoleText, Label: "Done", ContainerRole: ui.RoleGroup, Containers: []string{"Choose a backend", "Install Antigravity"}},
			},
		},
		{name: "genui_pi_needs_login", fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendPi, genuiStatus: genui.AgentLoginRequired}, only: actionsOnly},
		{
			name:    "genui_failed",
			fixture: settingsShellFixture{route: "genui", ready: false, genuiBackend: genui.BackendAntigravity, genuiStatus: genui.AgentFailed, genuiDetail: "The agent did not answer.", genuiMessage: "The agent did not answer."},
			textAllow: []uitest.RepeatAllow{
				{Role: ui.RoleText, Label: "Done", ContainerRole: ui.RoleGroup, Containers: []string{"Choose a backend", "Install Antigravity"}},
			},
		},
		{name: "genui_custom_ready", fixture: settingsShellFixture{route: "genui", ready: true, genuiBackend: genui.BackendCustom}, only: actionsOnly},
		{name: "feynman_general_ready", fixture: settingsShellFixture{route: "plugins/feynman/general", ready: true}, only: actionsOnly, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_general_missing", fixture: settingsShellFixture{route: "plugins/feynman/general", ready: false, feynmanState: readiness.NotInstalled}, actionAllow: feynmanWideShellTabAllow()},
		{
			name:    "feynman_models_ready",
			fixture: settingsShellFixture{route: "plugins/feynman/models", ready: true},
			actionAllow: append(feynmanWideShellTabAllow(),
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Log out", ContainerRole: ui.RoleGroup, Containers: []string{"Anthropic models", "OpenAI models"}},
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Set default", ContainerRole: ui.RoleGroup, Containers: []string{"Claude Opus 4.1", "GPT-5.4", "Local Research"}},
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Sign in in Terminal", ContainerRole: ui.RoleGroup, Containers: []string{"Local models", "Provider id"}},
			),
			textAllow: []uitest.RepeatAllow{
				{Role: ui.RoleText, Label: "Account", ContainerRole: ui.RoleGroup, Containers: []string{"Anthropic models", "OpenAI models", "Local models"}},
				{Role: ui.RoleText, Label: "Signed in", ContainerRole: ui.RoleGroup, Containers: []string{"Anthropic models", "OpenAI models"}},
				{Role: ui.RoleText, Label: "Anthropic", ContainerRole: ui.RoleGroup, Containers: []string{"Anthropic models", "Claude Sonnet 4.5", "Claude Opus 4.1"}},
				{Role: ui.RoleText, Label: "OpenAI", ContainerRole: ui.RoleGroup, Containers: []string{"OpenAI models", "GPT-5.4"}},
				{Role: ui.RoleText, Label: "Local", ContainerRole: ui.RoleGroup, Containers: []string{"Local models", "Local Research"}},
				{Role: ui.RoleText, Label: "In picker", ContainerRole: ui.RoleGroup, Containers: []string{"Claude Sonnet 4.5", "Claude Opus 4.1", "GPT-5.4", "Local Research"}},
			},
		},
		{name: "feynman_models_empty_ready", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: true, feynmanEmpty: true}, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_models_missing", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NotInstalled}, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_models_needs_login", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NeedsLogin}, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_models_no_workspace_missing", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NotInstalled, feynmanNoRoot: true}, only: textOnly},
		{name: "feynman_models_narrow", fixture: settingsShellFixture{route: "plugins/feynman/models", ready: false, feynmanState: readiness.NotInstalled, width: 640, height: 1400}, only: actionsOnly},
		{name: "feynman_search_ready", fixture: settingsShellFixture{route: "plugins/feynman/search", ready: true}, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_search_dirty", fixture: settingsShellFixture{route: "plugins/feynman/search", ready: true, feynmanSearch: "exa"}, only: actionsOnly, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_search_missing", fixture: settingsShellFixture{route: "plugins/feynman/search", ready: false, feynmanState: readiness.NotInstalled}, only: actionsOnly, actionAllow: feynmanWideShellTabAllow()},
		{
			name:    "feynman_mcp_ready",
			fixture: settingsShellFixture{route: "plugins/feynman/mcp", ready: true},
			actionAllow: append(feynmanWideShellTabAllow(),
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Remove", ContainerRole: ui.RoleGroup, Containers: []string{"library-catalogue", "reading-notes"}},
			),
			textAllow: []uitest.RepeatAllow{
				{Role: ui.RoleText, Label: "Ready", ContainerRole: ui.RoleGroup, Containers: []string{"library-catalogue", "reading-notes"}},
			},
		},
		{name: "feynman_mcp_empty", fixture: settingsShellFixture{route: "plugins/feynman/mcp", ready: true, feynmanMCPEmpty: true}, actionAllow: feynmanWideShellTabAllow()},
		{
			name:    "feynman_mcp_add_form",
			fixture: settingsShellFixture{route: "plugins/feynman/mcp", ready: true, feynmanMCPAdd: true},
			only:    actionsOnly,
			actionAllow: append(feynmanWideShellTabAllow(),
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Remove", ContainerRole: ui.RoleGroup, Containers: []string{"library-catalogue", "reading-notes"}},
			),
		},
		{
			name:    "feynman_packages_ready",
			fixture: settingsShellFixture{route: "plugins/feynman/packages", ready: true},
			actionAllow: append(feynmanWideShellTabAllow(),
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Remove", ContainerRole: ui.RoleGroup, Containers: []string{"reading-journal", "citation-audit"}},
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Update", ContainerRole: ui.RoleGroup, Containers: []string{"reading-journal", "citation-audit"}},
				uitest.RepeatAllow{Role: ui.RoleButton, Label: "Install", ContainerRole: ui.RoleGroup, Containers: []string{"paper-notes", "slide-draft"}},
			),
		},
		{name: "feynman_diagnostics_ready", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: true}, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_diagnostics_missing", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.NotInstalled}, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_diagnostics_needs_login", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.NeedsLogin}, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_diagnostics_outdated", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.Outdated}, actionAllow: feynmanWideShellTabAllow()},
		{name: "feynman_diagnostics_broken", fixture: settingsShellFixture{route: "plugins/feynman/diagnostics", ready: false, feynmanState: readiness.Broken}, actionAllow: feynmanWideShellTabAllow()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := renderSettingsShell(t, tc.fixture).app
			if tc.only != textOnly {
				uitest.NoRepeatedActions(t, app, ui.Rect{}, tc.actionAllow...)
			}
			if tc.only != actionsOnly {
				content := uitest.Access(t, app, ui.RoleScroll, "Settings content")
				uitest.NoRepeatedText(t, app, content.Bounds, tc.textAllow...)
				uitest.NoRepeatedReasonGroups(t, app, content.Bounds, reasonGroups...)
			}
		})
	}
}
