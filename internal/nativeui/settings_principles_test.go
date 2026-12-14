package nativeui_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/export/pandoc"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

var nativeFixtureSearchDirs = []string{"/fixture/native-search-a", "/fixture/native-search-b"}

const nativePandocFailureRaw = "exit status 127: cannot execute /fixture/bin/pandoc"

func TestNativeSettingsPagesShowNoSearchDirsOrLeakedDiagnostics(t *testing.T) {
	nativeui.DiagnosticsReport = func() string {
		return `{"searchedDirs":["/fixture/native-search-a","/fixture/native-search-b"],"env":"CODEX_PATH=/fixture/codex","command":"feynman --version","error":"exit status 127: raw stderr"}`
	}
	t.Cleanup(func() { nativeui.DiagnosticsReport = nil })

	cases := []struct {
		name  string
		page  string
		ready bool
	}{
		{name: "general", page: "general", ready: true},
		{name: "appearance", page: "appearance", ready: true},
		{name: "editor", page: "editor", ready: true},
		{name: "shortcuts", page: "shortcuts", ready: true},
		{name: "plugins_ready", page: "plugins", ready: true},
		{name: "plugins_not_ready", page: "plugins", ready: false},
		{name: "export_ready", page: "export", ready: true},
		{name: "export_not_found", page: "export", ready: false},
		{name: "diagnostics", page: "diagnostics", ready: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := renderNativeSettingsPage(tc.page, tc.ready)
			uitest.NoSearchDirsWhenReady(t, app, ui.Rect{}, portrait.Motion.Expand,
				append(append([]string(nil), nativeFixtureSearchDirs...), "CODEX_PATH=/fixture/codex", "feynman --version", "exit status 127: raw stderr")...,
			)
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestNativeSettingsPagesRepeatNoActionOrReasonOnOneScreen(t *testing.T) {
	cases := []struct {
		name        string
		page        string
		ready       bool
		actionAllow []uitest.RepeatAllow
		textAllow   []uitest.RepeatAllow
	}{
		{name: "general", page: "general", ready: true},
		{name: "appearance", page: "appearance", ready: true},
		{
			name:  "editor",
			page:  "editor",
			ready: true,
			actionAllow: []uitest.RepeatAllow{
				{Role: ui.RoleButton, Label: "Decrease value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
				{Role: ui.RoleButton, Label: "Increase value", ContainerRole: ui.RoleGroup, Containers: []string{"Text size", "Code size"}},
			},
		},
		{name: "shortcuts", page: "shortcuts", ready: true},
		{name: "plugins_ready", page: "plugins", ready: true},
		{name: "plugins_not_ready", page: "plugins", ready: false},
		{name: "export_ready", page: "export", ready: true},
		{name: "export_not_found", page: "export", ready: false},
		{name: "diagnostics", page: "diagnostics", ready: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := renderNativeSettingsPage(tc.page, tc.ready)
			uitest.NoRepeatedActions(t, app, ui.Rect{}, tc.actionAllow...)
			content := uitest.Access(t, app, ui.RoleScroll, "Settings content")
			uitest.NoRepeatedText(t, app, content.Bounds, tc.textAllow...)
			uitest.NoRepeatedReasonGroups(t, app, content.Bounds,
				[]string{"Pandoc 2.15.0 or later was not found", "Not found"},
			)
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestNativeExportSettingsKeepsPandocRunFailureBehindDiagnostics(t *testing.T) {
	status := pandoc.Status{
		Path:    "/fixture/bin/pandoc",
		Error:   "Could not run pandoc --version: " + nativePandocFailureRaw,
		Failure: pandoc.FailureNotRunning,
		Detail:  nativePandocFailureRaw,
	}
	app := renderNativeSettingsWithPandoc("export", status)
	conclusion := nativeui.PandocStatusText(status, false)
	if conclusion != "Pandoc at this path doesn't run. Check the path, then choose Test & Refresh." {
		t.Fatalf("the foreground conclusion is %q", conclusion)
	}
	if !app.HasText(conclusion) {
		t.Fatalf("the page hides its conclusion: %q", app.Texts())
	}
	uitest.NoVisibleStrings(t, app, ui.Rect{}, nativePandocFailureRaw, status.Error)
	uitest.NoRepeatedActions(t, app, ui.Rect{})
	content := uitest.Access(t, app, ui.RoleScroll, "Settings content")
	uitest.NoRepeatedText(t, app, content.Bounds)
	uitest.NoRepeatedReasonGroups(t, app, content.Bounds, []string{"Pandoc at this path doesn't run"})
	uitest.HiddenBehindDisclosure(t, app, ui.Rect{}, "Pandoc diagnostics", portrait.Motion.Expand,
		nativePandocFailureRaw, status.Path+" --version")
	uitest.AssertReactiveClean(t, app)
}

func renderNativeSettingsPage(page string, ready bool) *ui.Tester {
	status := pandoc.Status{Available: false, Error: "Pandoc 2.15.0 or later was not found.", Failure: pandoc.FailureNotFound}
	if ready {
		status = pandoc.Status{Available: true, Version: "3.13", Path: "/opt/homebrew/bin/pandoc"}
	}
	return renderNativeSettingsWithPandoc(page, status)
}

func renderNativeSettingsWithPandoc(page string, status pandoc.Status) *ui.Tester {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Preferences = map[string]string{}
	model.Feynman = true
	model.GenUI = true
	model.Git = true
	model.PreferenceFile = "/Users/ada/Library/Application Support/Mark Go Go/portrait.json"
	model.PandocStatus = nativeui.PandocStatusText(status, false)
	model.PandocDetail = nativeui.PandocStatusDetail(status, false)
	ready := status.Available
	feynmanState := readiness.Ready
	genuiState := readiness.Ready
	if !ready {
		feynmanState = readiness.NotInstalled
		genuiState = readiness.NeedsLogin
	}
	slots := genuiSlots()
	slots.Settings = append(slots.Settings, nativeui.SettingsPage{
		ID: "models", Plugin: "feynman", DefaultSection: true, Label: "Models & Providers",
		Draw: func(nativeui.SettingsQuery) {},
	})
	slots.PluginReadiness = map[string]func() (readiness.Readiness, bool){
		"feynman": func() (readiness.Readiness, bool) {
			return readiness.Readiness{
				Dependency:   "Feynman CLI",
				State:        feynmanState,
				SearchedDirs: nativeFixtureSearchDirs,
			}, true
		},
		"genui": func() (readiness.Readiness, bool) {
			return readiness.Readiness{
				Dependency:   "GenUI",
				State:        genuiState,
				SearchedDirs: nativeFixtureSearchDirs,
			}, true
		},
	}
	shell.OpenSettings(page)
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{}, slots)
	}, 1280, 2200)
	app.Frame()
	return app
}
