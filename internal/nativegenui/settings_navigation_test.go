package nativegenui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func genuiSettingsModel(on bool) nativeui.Model {
	root := "/library"
	return nativeui.Model{
		GenUI: on,
		Workspace: workspace.WorkspaceSnapshot{
			Kind: "folder", Name: "Library", Root: root, ActiveID: "a",
			Documents: []workspace.DocumentInfo{
				{ID: "a", Name: "One.md", Path: root + "/One.md", ViewMode: "preview"},
			},
		},
		Preferences: map[string]string{},
	}
}

func openGenUISettingsFixture(t *testing.T, width int, on bool) (*ui.Tester, *nativeui.Shell, *nativeui.Model) {
	t.Helper()
	shell := new(nativeui.Shell)
	model := genuiSettingsModel(on)
	page := SceneSettingsPage(workspace.DefaultSettings())
	app := ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, model, nativeui.Actions{}, nativeui.Slots{Settings: []nativeui.SettingsPage{page}})
	}, width, 820)
	app.Frame()
	return app, shell, &model
}

func TestGenUISettingsConfigureOpensPluginDetailWithoutASectionList(t *testing.T) {
	app, shell, _ := openGenUISettingsFixture(t, 1280, true)
	shell.OpenSettings("plugins")
	app.Frame()
	if err := app.Click("Configure GenUI"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.Access("Back to Plugins"); !ok {
		t.Fatal("Configure did not open the GenUI plugin detail")
	}
	if _, ok := app.AccessByRole(ui.RoleTabList, "GenUI sections"); ok {
		t.Fatal("GenUI still shows a second-level section list")
	}
	if _, ok := app.AccessByRole(ui.RoleMenuButton, "GenUI section"); ok {
		t.Fatal("GenUI still shows a section Select")
	}
	if _, ok := app.Access("Test & Refresh"); !ok {
		t.Fatal("Configure did not open the GenUI backend settings")
	}
	if _, ok := app.AccessByRole(ui.RoleTab, "GenUI"); ok {
		t.Fatal("GenUI is still a core category beside Plugins")
	}
	if err := app.Click("Back to Plugins"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleSwitch, "Enable GenUI"); !ok {
		t.Fatal("Plugins breadcrumb did not reopen the plugin list")
	}
}

func TestGenUISettingsLegacyLinkRespectsThePluginSwitch(t *testing.T) {
	app, shell, model := openGenUISettingsFixture(t, 1280, true)
	shell.OpenSettings("genui")
	app.Frame()
	if _, ok := app.Access("Test & Refresh"); !ok {
		t.Fatal("the old genui link did not open the plugin detail")
	}
	if _, ok := app.Access("Back to Plugins"); !ok {
		t.Fatal("the old genui link did not nest GenUI under Plugins")
	}
	model.GenUI = false
	shell.OpenSettings("genui")
	app.Frame()
	if !app.Focused("Enable GenUI") {
		t.Fatal("the disabled link did not locate the GenUI switch")
	}
	if _, ok := app.Access("Configure GenUI"); ok {
		t.Fatal("the disabled plugin still offered a Configure link")
	}
	if _, ok := app.Access("Test & Refresh"); ok {
		t.Fatal("the disabled link opened GenUI settings")
	}
}

func TestGenUISettingsSearchResultsOpenThePluginDetail(t *testing.T) {
	app, shell, _ := openGenUISettingsFixture(t, 1280, true)
	shell.OpenSettings("plugins")
	app.Frame()
	app.Key(0, ui.KeySlash)
	app.Frame()
	app.Type("backend")
	app.Frame()
	if link, ok := app.Access("Open GenUI"); !ok || !link.Focusable {
		if link, ok = app.Access("Open GenUI / GenUI"); !ok || !link.Focusable {
			t.Fatalf("the result did not identify the GenUI plugin: %v", app.Texts())
		}
	}
	if _, ok := app.Access("Test & Refresh"); !ok && !app.HasText("Agent backend") && !app.HasText("Backend") {
		t.Fatal("search did not show the real backend controls")
	}
	if err := app.Click("Open GenUI"); err != nil {
		if err = app.Click("Open GenUI / GenUI"); err != nil {
			t.Fatal(err)
		}
	}
	app.Frame()
	if _, ok := app.Access("Back to Plugins"); !ok {
		t.Fatal("opening the result did not enter the plugin detail")
	}
	if _, ok := app.AccessByRole(ui.RoleTabList, "GenUI sections"); ok {
		t.Fatal("opening the result still showed a section list")
	}
}

func TestGenUISettingsCommandOpensThePluginDetail(t *testing.T) {
	app, _, model := openGenUISettingsFixture(t, 1280, true)
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("settings: genui")
	app.Frame()
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if _, ok := app.Access("Test & Refresh"); !ok {
		t.Fatal("the command did not reach the GenUI plugin detail")
	}
	app.Key(0, ui.KeyEscape)
	app.Frame()
	model.GenUI = false
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("settings: genui")
	app.Frame()
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleDialog, "Settings"); ok {
		t.Fatal("the disabled plugin still has a command")
	}
}

func TestGenUISettingsNarrowWindowHasNoSectionSelect(t *testing.T) {
	app, shell, _ := openGenUISettingsFixture(t, 640, true)
	shell.OpenSettings("genui")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleMenuButton, "GenUI section"); ok {
		t.Fatal("narrow GenUI detail still has a section Select")
	}
	if _, ok := app.Access("Back to Plugins"); !ok {
		t.Fatal("narrow GenUI detail lost the Plugins breadcrumb")
	}
	if _, ok := app.Access("Test & Refresh"); !ok {
		t.Fatal("narrow GenUI detail did not show backend settings")
	}
}
