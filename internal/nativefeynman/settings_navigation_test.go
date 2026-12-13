package nativefeynman

import (
	"bytes"
	"strconv"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/egoist/mygo/ui"
)

func openFeynmanSettingsFixture(t *testing.T, width int) (*ui.Tester, *nativeui.Shell, *nativeui.ShellState) {
	t.Helper()
	shell := new(nativeui.Shell)
	model := sceneModel(true, "preview")
	state := nativeui.NewShellState(model)
	panel := fixtureSettingsPanel()
	panel.state.root = model.Workspace.Root
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{}, nativeui.Slots{Settings: panel.settingsPages()})
	}, float32(width), 820)
	app.Frame()
	return app, shell, state
}

func TestFeynmanSettingsConfigureOpensModelsUnderPlugins(t *testing.T) {
	app, shell, _ := openFeynmanSettingsFixture(t, 1280)
	shell.OpenSettings("plugins")
	app.Frame()
	if err := app.Click("Configure Feynman Research"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleTabList, "Feynman sections"); !ok {
		t.Fatal("Configure did not open the Feynman detail")
	}
	breadcrumb, _ := app.AccessNamed("Back to Plugins")
	list, _ := app.AccessByRole(ui.RoleTabList, "Feynman sections")
	tier, ok := app.AccessByRole(ui.RoleMenuButton, "Service tier")
	if !ok {
		t.Fatal("Configure did not open Models & Providers by default")
	}
	if tier.Bounds.Y <= breadcrumb.Bounds.Y+breadcrumb.Bounds.H || list.Bounds.Y >= tier.Bounds.Y {
		t.Fatalf("the section list and model controls must start below the breadcrumb: %v, %v, %v", breadcrumb.Bounds, list.Bounds, tier.Bounds)
	}
	if !app.HasText("Feynman") || app.HasText("RESEARCH") {
		t.Fatal("Feynman is not nested under Plugins")
	}
	if err := app.Click("Back to Plugins"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleSwitch, "Enable Feynman"); !ok {
		t.Fatal("Plugins breadcrumb did not reopen the plugin list")
	}
}

func TestSettingsShortcutReopensFeynmanDetailInOneFrame(t *testing.T) {
	app, shell, _ := openFeynmanSettingsFixture(t, 1280)
	shell.OpenSettings("plugins/feynman/mcp")
	app.Frame()
	app.Advance(time.Second)
	app.Key(0, ui.KeyEscape)
	app.Advance(time.Second)
	if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); ok {
		t.Fatal("Escape did not close Settings")
	}

	app.ClickAt(ui.Point{X: 1270, Y: 810})
	app.Key(ui.Cmd, ui.KeyComma)
	app.Advance(0)
	if _, ok := app.AccessNamed("Open the add MCP server form"); !ok {
		t.Fatal("the Settings shortcut did not return to the Feynman MCP detail")
	}
	first := app.Image()
	app.Advance(16 * time.Millisecond)
	next := app.Image()
	app.Advance(200 * time.Millisecond)
	last := app.Image()
	if !bytes.Equal(first.Pix, last.Pix) || !bytes.Equal(next.Pix, last.Pix) {
		t.Fatal("the Settings shortcut played an opening transition on the Feynman detail")
	}
}

func TestFeynmanSettingsLegacyLinksRespectPluginSwitch(t *testing.T) {
	for _, tc := range []struct{ route, control string }{
		{"models", "Service tier"},
		{"search", "Search provider"},
		{"mcp", "Open the add MCP server form"},
		{"packages", "Package name"},
		{"tools", "Open the add MCP server form"},
	} {
		t.Run(tc.route, func(t *testing.T) {
			app, shell, state := openFeynmanSettingsFixture(t, 1280)
			shell.OpenSettings(tc.route)
			app.Frame()
			if _, ok := app.AccessNamed(tc.control); !ok {
				t.Fatalf("legacy link did not reach %q", tc.control)
			}
			state.Feynman.Set(false)
			shell.OpenSettings(tc.route)
			app.Frame()
			if !app.Focused("Enable Feynman") {
				t.Fatal("the disabled link did not locate the Feynman switch")
			}
			if _, ok := app.AccessNamed("Configure Feynman Research"); ok {
				t.Fatal("the disabled plugin still offered a Configure link")
			}
			if _, ok := app.AccessNamed(tc.control); ok {
				t.Fatal("the disabled link opened Feynman settings")
			}
		})
	}
}

func TestFeynmanSettingsGeneralOwnsOnlyResearchPanelPreferences(t *testing.T) {
	shell := new(nativeui.Shell)
	model := sceneModel(true, "preview")
	model.Preferences = map[string]string{
		"mgo.viewMode.default":  "markdown",
		"mgo.researchWidth":     "420",
		"feynman.models.pinned": "saved-model",
	}
	state := nativeui.NewShellState(model)
	panel := fixtureSettingsPanel()
	actions := nativeui.Actions{
		SetPreference: func(key, value string) {
			model.Preferences[key] = value
			state.Apply(model)
		},
		ResetPreferences: func(keys ...string) {
			for _, key := range keys {
				delete(model.Preferences, key)
			}
			state.Apply(model)
		},
	}
	slots := nativeui.Slots{Settings: panel.settingsPages()}
	app := ui.NewTester(func() { shell.Mount(state, actions, slots) }, 1280, 820)
	shell.OpenSettings("general")
	app.Frame()
	if _, ok := app.AccessNamed("Show research panel"); ok {
		t.Fatal("core General still edits Feynman")
	}
	shell.OpenSettings("diagnostics")
	app.Frame()
	if !app.HasText("Application") || app.HasText("Feynman CLI") {
		t.Fatal("core Diagnostics still includes Feynman CLI settings")
	}
	app.Key(0, ui.KeySlash)
	app.Frame()
	app.Type("resize")
	app.Frame()
	if _, ok := app.AccessNamed("Open Feynman / General"); !ok {
		t.Fatal("Panel width is missing from the search results")
	}
	if err := app.Click("Reset Panel width"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if model.Preferences["mgo.researchWidth"] != "" {
		t.Fatal("Reset Panel width did not work in search results")
	}
	model.Preferences["mgo.researchWidth"] = "420"
	state.Apply(model)
	shell.OpenSettings("plugins/feynman/general")
	app.Frame()
	if !app.HasText("420 pt") {
		t.Fatal("Feynman General did not show the existing width")
	}
	if app.HasText("Keep Feynman beside the document when there is room.") {
		t.Fatal("Show research panel still shows its removed description")
	}
	toggle, ok := app.AccessByRole(ui.RoleSwitch, "Show research panel")
	if !ok {
		t.Fatal("missing research switch")
	}
	app.ClickAt(ui.Point{X: toggle.Bounds.X + toggle.Bounds.W/2, Y: toggle.Bounds.Y + toggle.Bounds.H/2})
	app.Frame()
	if model.Preferences["mgo.research.hidden"] != "off" {
		t.Fatalf("the research switch did not opt in to the panel: bounds %+v", toggle.Bounds)
	}
	for _, name := range []string{"Reset General to defaults", "Reset to defaults"} {
		if err := app.Click(name); err != nil {
			t.Fatal(err)
		}
		app.Frame()
	}
	if model.Preferences["mgo.research.hidden"] != "" || model.Preferences["mgo.researchWidth"] != "" || !app.HasText("376 pt") {
		t.Fatal("Feynman General did not reset the panel preferences")
	}
	if model.Preferences["mgo.viewMode.default"] != "markdown" || model.Preferences["feynman.models.pinned"] != "saved-model" {
		t.Fatal("Feynman General reset a preference outside its section")
	}
}

func TestSettingsCanOpenTwoPluginDetailsWithTheSameSectionID(t *testing.T) {
	shell := new(nativeui.Shell)
	model := sceneModel(true, "preview")
	panel := fixtureSettingsPanel()
	slots := nativeui.Slots{Settings: append(panel.settingsPages(), nativeui.SettingsPage{
		ID: "general", Plugin: "git", Label: "General",
		Draw: func(_ nativeui.SettingsQuery) {
			ui.Text("Snapshot policy")
		},
	})}
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, slots) }, 1280, 820)
	shell.OpenSettings("plugins")
	app.Frame()
	if err := app.Click("Configure Git Checkpoints"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("Snapshot policy") || app.HasText("Show research panel") {
		t.Fatal("Configure did not open the registered Git section")
	}
	shell.OpenSettings("plugins/feynman/general")
	app.Frame()
	if !app.HasText("Show research panel") || app.HasText("Snapshot policy") {
		t.Fatal("Feynman and Git section IDs collided")
	}
}

func TestFeynmanSettingsNarrowSelectWorksWithKeyboard(t *testing.T) {
	for _, width := range []int{600, 900} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			app, shell, _ := openFeynmanSettingsFixture(t, width)
			shell.OpenSettings("models")
			app.Frame()
			if _, ok := app.AccessByRole(ui.RoleTabList, "Feynman sections"); ok {
				t.Fatal("narrow plugin detail still has a section list")
			}
			if !app.Focused("Feynman section") {
				t.Fatal("opening the narrow detail did not focus its section Select")
			}
			app.Key(0, ui.KeyEnter)
			app.Frame()
			if err := app.Click("Search & Papers"); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			if _, ok := app.AccessNamed("Search provider"); !ok {
				t.Fatal("choosing Search & Papers did not replace the section contents")
			}
			if !app.Focused("Feynman section") {
				t.Fatal("selecting another section lost keyboard focus")
			}
		})
	}
}

func TestFeynmanSettingsSearchKeepsRemovedDescriptionPhrases(t *testing.T) {
	for _, tc := range []struct {
		query, control string
	}{
		{"service tier used for research requests", "Service tier"},
		{"manage mcp servers", "Open the add MCP server form"},
		{"install and update feynman packages", "Package name"},
		{"keep feynman beside the document", "Show research panel"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			app, _, _ := openFeynmanSettingsFixture(t, 1280)
			app.Key(ui.Cmd, ui.KeyComma)
			app.Frame()
			app.Key(0, ui.KeySlash)
			app.Type(tc.query)
			app.Frame()
			if !app.HasText(tc.control) {
				t.Fatalf("query %q did not keep %q visible: %v", tc.query, tc.control, app.Texts())
			}
		})
	}
}

func TestFeynmanSettingsCommandsOpenTheirDestination(t *testing.T) {
	for _, tc := range []struct{ query, control string }{
		{"settings: feynman", "Service tier"},
		{"settings: mcp servers", "Open the add MCP server form"},
		{"settings: feynman / diagnostics", "Run feynman doctor"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			app, _, state := openFeynmanSettingsFixture(t, 1280)
			app.Key(ui.Cmd, ui.KeyK)
			app.Type(tc.query)
			app.Frame()
			app.Key(0, ui.KeyEnter)
			app.Frame()
			if _, ok := app.AccessNamed(tc.control); !ok {
				t.Fatalf("the command did not reach %q", tc.control)
			}
			app.Key(0, ui.KeyEscape)
			app.Frame()
			state.Feynman.Set(false)
			app.Key(ui.Cmd, ui.KeyK)
			app.Type(tc.query)
			app.Frame()
			app.Key(0, ui.KeyEnter)
			app.Frame()
			if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); ok {
				t.Fatal("the disabled plugin still has a command")
			}
		})
	}
}

func TestFeynmanSettingsSearchResultsOpenTheMatchingSection(t *testing.T) {
	for _, keyboard := range []bool{false, true} {
		app, shell, _ := openFeynmanSettingsFixture(t, 1280)
		shell.OpenSettings("models")
		app.Frame()
		app.Key(0, ui.KeySlash)
		app.Frame()
		if !app.Focused("Search settings") {
			t.Fatal("slash did not focus Settings search from the detail")
		}
		app.Type("alphaxiv")
		app.Frame()
		if link, ok := app.AccessNamed("Open Feynman / Search & Papers"); !ok || !link.Focusable {
			t.Fatalf("the result did not identify its Feynman section: %v", app.Texts())
		}
		if _, ok := app.AccessByRole(ui.RoleButton, "Open alphaXiv search and paper tools"); !ok {
			t.Fatal("search did not show the real alphaXiv controls")
		}
		if keyboard {
			app.Key(0, ui.KeyEnter)
		} else if err := app.Click("Open Feynman / Search & Papers"); err != nil {
			t.Fatal(err)
		}
		app.Frame()
		if !app.Focused("Search & Papers") {
			t.Fatal("opening a result did not focus its section")
		}
		if _, ok := app.AccessNamed("Search provider"); !ok {
			t.Fatal("opening the result did not reveal the whole section")
		}
	}
}

func TestFeynmanSettingsSectionsAndBreadcrumbPreserveKeyboardFocus(t *testing.T) {
	app, shell, _ := openFeynmanSettingsFixture(t, 1280)
	shell.OpenSettings("plugins")
	app.Frame()
	if err := app.Click("Configure Feynman Research"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.Focused("Models & Providers") {
		t.Fatal("Configure did not focus the default section")
	}
	app.Key(0, ui.KeyDown)
	if !app.Focused("Search & Papers") {
		t.Fatal("Down did not move between sections")
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if _, ok := app.AccessNamed("Search provider"); !ok {
		t.Fatal("Enter did not open the focused section")
	}
	if err := app.Click("Back to Plugins"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.Focused("Configure Feynman Research") {
		t.Fatal("the breadcrumb did not restore focus to Configure")
	}
}
