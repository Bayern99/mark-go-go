package nativeui_test

import (
	"slices"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func genuiPage() nativeui.SettingsPage {
	return nativeui.SettingsPage{
		ID: "genui", Plugin: "genui", DefaultSection: true, Label: "GenUI", Icon: portrait.IconSparkle, Order: 210,
		Draw: func(q nativeui.SettingsQuery) { ui.Text("GenUI generation settings") },
	}
}

func genuiSlots() nativeui.Slots {
	return nativeui.Slots{
		Document: func() { ui.Text("Markdown source") },
		GenUI:    func() { ui.Text("GenUI reader") },
		Settings: []nativeui.SettingsPage{genuiPage()},
	}
}

func TestGenUIOffOffersNoGenUIViewOrBackLink(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Preferences = map[string]string{}
	model.Workspace.Documents[0].ViewMode = "genui"
	model.ReturnToGenUI = true
	state := nativeui.NewShellState(model)
	slots := genuiSlots()
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, slots) }, 1280, 820)
	app.Frame()

	if _, ok := app.AccessByRole(ui.RoleTab, "GenUI"); ok {
		t.Fatal("GenUI stayed in the view switch while the plugin is off")
	}
	if app.HasText("Back to GenUI") {
		t.Fatal("the Back to GenUI prompt stayed while the plugin is off")
	}
	if !mustAccess(t, app, ui.RoleTab, "Preview").Selected {
		t.Fatal("a document left on GenUI did not fall back to Preview")
	}
	if !app.HasText("Markdown source") || app.HasText("GenUI reader") {
		t.Fatal("the page did not fall back from GenUI to the Markdown view")
	}

	model.GenUI = true
	state.Apply(model)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleTab, "GenUI"); !ok {
		t.Fatal("turning GenUI on did not bring back its view switch")
	}
	if !mustAccess(t, app, ui.RoleTab, "GenUI").Selected || !app.HasText("GenUI reader") {
		t.Fatal("the document did not return to GenUI")
	}
	if !app.HasText("Back to GenUI") {
		t.Fatal("turning GenUI on did not bring back the Back to GenUI prompt")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestDocumentTopBarShowsCompactGenUISetupWithoutHidingAnExistingView(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Preferences = map[string]string{}
	model.GenUI = true
	state := nativeui.NewShellState(model)
	hasExisting := ui.NewSignal(false)
	slots := genuiSlots()
	slots.GenUI = func() {
		ui.Show(hasExisting.Get, func() {
			ui.Text("GenUI reader")
			ui.Text("Step 4 · Sign in to Codex")
			portrait.PrimaryButton("Set up GenUI…", "Set up GenUI…")
		}, func() {
			ui.Text("Step 1 · Choose a backend")
			portrait.PrimaryButton("Set up GenUI…", "Set up GenUI…")
		})
	}
	actions := nativeui.Actions{SetMode: func(mode string) {
		model.Workspace.Documents[0].ViewMode = mode
		state.Apply(model)
	}}
	app := ui.NewTester(func() { shell.Mount(state, actions, slots) }, 1280, 820)
	app.Frame()
	genUI := mustAccess(t, app, ui.RoleTab, "GenUI")
	app.ClickAt(ui.Point{X: genUI.Bounds.X + genUI.Bounds.W/2, Y: genUI.Bounds.Y + genUI.Bounds.H/2})
	app.Frame()
	if !mustAccess(t, app, ui.RoleTab, "GenUI").Selected || !app.HasText("Step 1 · Choose a backend") {
		t.Fatalf("document top bar did not open compact GenUI setup: %q", app.Texts())
	}
	if app.HasText("GenUI reader") {
		t.Fatal("a missing view unexpectedly showed the reader")
	}

	hasExisting.Set(true)
	app.Frame()
	if !app.HasText("GenUI reader") || !app.HasText("Step 4 · Sign in to Codex") || !app.HasText("Set up GenUI…") {
		t.Fatalf("setup replaced the existing reader instead of only its generation area: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarOffersGenUIOnlyWhileItsPluginIsOn(t *testing.T) {
	for _, on := range []bool{true, false} {
		shell := nativeui.NewShell()
		model := libraryModel()
		model.Preferences = map[string]string{}
		model.GenUI = on
		actions := nativeui.Actions{SetMode: func(string) {}}
		app := ui.NewTester(func() { shell.MountModel(model, actions, genuiSlots()) }, 1280, 820)
		app.Frame()
		app.Key(ui.Cmd, ui.KeyK)
		app.Type("genui")
		app.Frame()
		_, offered := app.AccessByRole(ui.RoleListItem, "Show GenUI")
		if offered != on {
			t.Fatalf("With GenUI %v the command bar offered Show GenUI = %v", on, offered)
		}
		uitest.AssertReactiveClean(t, app)
	}
}

func TestPluginsPageTogglesGenUIAndOpensItsSettings(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Preferences = map[string]string{}
	model.GenUI = true
	state := nativeui.NewShellState(model)
	var genui []bool
	actions := nativeui.Actions{SetGenUI: func(on bool) {
		genui = append(genui, on)
		model.GenUI = on
		state.Apply(model)
	}}
	slots := genuiSlots()
	app := ui.NewTester(func() { shell.Mount(state, actions, slots) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("plugins")
	app.Frame()

	if tab := mustAccess(t, app, ui.RoleTab, "Plugins"); !tab.Selected || app.HasText("WORKSPACE") {
		t.Fatal("Plugins is not selected in the ungrouped Settings navigation")
	}
	if on := mustAccess(t, app, ui.RoleSwitch, "Enable GenUI"); !on.Checked {
		t.Fatal("GenUI reads as off in Plugins while its plugin is on")
	}
	if _, ok := app.AccessByRole(ui.RoleSwitch, "Enable Feynman"); !ok {
		t.Fatal("Plugins lost the Feynman switch")
	}
	if _, ok := app.AccessByRole(ui.RoleSwitch, "Enable Git"); !ok {
		t.Fatal("Plugins lost the Git switch")
	}
	description, ok := app.Find("Read-only reading views derived from the Markdown.")
	if !ok {
		t.Fatal("the GenUI card has no description")
	}
	app.ClickAt(ui.Point{X: description.X + description.W/2, Y: description.Y + description.H/2})
	app.Frame()
	if !app.HasText("GenUI generation settings") {
		t.Fatal("Configure GenUI did not open the GenUI page")
	}
	if _, ok := app.AccessNamed("Back to Plugins"); !ok {
		t.Fatal("Configure GenUI did not open the plugin detail")
	}
	if _, ok := app.AccessByRole(ui.RoleTabList, "GenUI sections"); ok {
		t.Fatal("GenUI still shows a second-level section list")
	}

	shell.OpenSettings("plugins")
	app.Frame()
	if err := app.Click("Enable GenUI"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !slices.Equal(genui, []bool{false}) || model.GenUI {
		t.Fatalf("Enable GenUI sent %v, want one off", genui)
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Configure GenUI"); ok {
		t.Fatal("a disabled plugin still offered its settings link")
	}
	if err := app.Click("Enable GenUI"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !slices.Equal(genui, []bool{false, true}) || !model.GenUI {
		t.Fatalf("Enable GenUI sent %v, want off then on", genui)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarTogglesGenUIAndReachesItsSettings(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Preferences = map[string]string{}
	model.GenUI = true
	state := nativeui.NewShellState(model)
	var genui []bool
	actions := nativeui.Actions{SetGenUI: func(on bool) {
		genui = append(genui, on)
		model.GenUI = on
		state.Apply(model)
	}}
	app := ui.NewTester(func() { shell.Mount(state, actions, genuiSlots()) }, 1280, 820)
	app.Frame()

	command := func(query, title string) {
		t.Helper()
		app.Key(ui.Cmd, ui.KeyK)
		app.Type(query)
		app.Frame()
		if err := app.Click(title); err != nil {
			t.Fatal(err)
		}
		app.Frame()
	}
	command("genui", "Disable GenUI")
	if !slices.Equal(genui, []bool{false}) || model.GenUI {
		t.Fatalf("Disable GenUI sent %v", genui)
	}
	command("genui", "Enable GenUI")
	if !slices.Equal(genui, []bool{false, true}) || !model.GenUI {
		t.Fatalf("Enable GenUI sent %v", genui)
	}
	command("plugins", "Settings: Plugins")
	if _, ok := app.AccessByRole(ui.RoleSwitch, "Enable GenUI"); !ok {
		t.Fatal("Settings: Plugins did not open the Plugins page")
	}
	uitest.AssertReactiveClean(t, app)
}
