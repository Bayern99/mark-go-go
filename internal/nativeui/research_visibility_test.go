package nativeui

import (
	"context"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func researchTestWindow(store *preferenceStore) *Window {
	w := newTestWindow()
	w.ctx = context.Background()
	w.preferences = store
	w.applyShellPreferences()
	w.snapshot = workspace.WorkspaceSnapshot{
		ID: "test", Page: workspace.WindowPageWorkspace, Name: "Field Notes", Root: "/field-notes", ActiveID: "notes",
		Documents: []workspace.DocumentInfo{{ID: "notes", Name: "Notes.md", ViewMode: "preview"}},
	}
	return w
}

func TestResearchVisibilityStartsClosedWithoutAnExplicitOpenPreference(t *testing.T) {
	for _, tc := range []struct {
		name    string
		present bool
		value   string
		show    bool
	}{
		{name: "missing"},
		{name: "legacy empty", present: true},
		{name: "legacy hidden", present: true, value: "on"},
		{name: "unrecognized", present: true, value: "true"},
		{name: "explicitly open", present: true, value: "off", show: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefs := map[string]string{"mgo.plugin.feynman": "on"}
			if tc.present {
				prefs[researchHiddenPreference] = tc.value
			}
			w := researchTestWindow(&preferenceStore{values: prefs})
			mounts := 0
			w.install(Panels{
				Research: func() { mounts++; ui.Text("Research content") },
			})
			app := ui.NewTester(w.View, 1360, 820)
			_, visible := app.AccessByRole(ui.RoleComplementary, "Feynman research")
			if visible != tc.show || (mounts > 0) != tc.show {
				t.Fatalf("visible=%t, mounts=%d, want open=%t", visible, mounts, tc.show)
			}
			if !w.PluginEnabled("feynman") {
				t.Fatal("panel visibility changed plugin enablement")
			}
			if !w.canToggleResearch() {
				t.Fatal("the View menu should let an enabled workspace show or hide Research")
			}
			w.shell.OpenSettings("general")
			if w.canToggleResearch() {
				t.Fatal("the View menu left Research available in Settings")
			}
			w.shell.closeSettings()
			w.snapshot.Page = workspace.WindowPageHome
			if w.canToggleResearch() {
				t.Fatal("the View menu left Research available on Home")
			}
			w.snapshot.Page = workspace.WindowPageWorkspace
			w.setPlugin("feynman", false)
			if w.canToggleResearch() {
				t.Fatal("disabling Feynman should remove the command")
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestDisablingFeynmanNotifiesAnExtensionWithOnlySettingsOpen(t *testing.T) {
	store := &preferenceStore{values: map[string]string{"mgo.plugin.feynman": "on"}, windows: map[*Window]bool{}}
	w := researchTestWindow(store)
	store.windows[w] = true
	mounts, disabled := 0, 0
	w.install(Panels{
		Research: func() { mounts++; ui.Text("Research content") },
		Changed: func() {
			if !w.PluginEnabled("feynman") {
				disabled++
			}
		},
	})
	w.OpenSettings("general", false)
	app := ui.NewTester(w.View, 1360, 820)
	app.Frame()
	w.setPlugin("feynman", false)
	if mounts != 0 || disabled != 1 {
		t.Fatalf("Research mounted %d times and received %d disable notifications", mounts, disabled)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestResearchVisibilitySurvivesRestartAndDrawerDismissal(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { delete(preferenceStores, dir) })
	load := func(width float32) (*Window, *ui.Tester) {
		delete(preferenceStores, dir)
		w := researchTestWindow(preferencesFor(dir))
		w.install(Panels{Research: func() { ui.Text("Research content") }})
		return w, ui.NewTester(w.View, width, 820)
	}
	initial := researchTestWindow(preferencesFor(dir))
	initial.SetPreference("mgo.plugin.feynman", "on")
	wide, app := load(1360)
	visible := func(app *ui.Tester) bool {
		_, found := app.AccessByRole(ui.RoleComplementary, "Feynman research")
		return found
	}
	if visible(app) {
		t.Fatal("enabling Feynman opened the panel without user input")
	}
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("Toggle Research Panel")
	app.Key(0, ui.KeyEnter)
	app.Advance(time.Second)
	if !visible(app) || wide.Preference(researchHiddenPreference) != "off" {
		t.Fatal("the command bar did not open and save the panel")
	}
	uitest.AssertReactiveClean(t, app)
	narrow, app := load(920)
	if _, open := app.AccessByRole(ui.RoleDialog, "Research"); !open {
		t.Fatal("an explicitly open Research panel was not restored as a drawer")
	}
	app.Key(ui.Cmd|ui.Alt, ui.Key0)
	if visible(app) || narrow.Preference(researchHiddenPreference) != "on" {
		t.Fatal("the shortcut did not close the modal drawer and save its state")
	}
	app.Key(ui.Cmd|ui.Alt, ui.Key0)
	app.Key(0, ui.KeyEscape)
	app.Advance(time.Second)
	if visible(app) || narrow.Preference(researchHiddenPreference) != "on" {
		t.Fatal("dismissal did not close and save the drawer")
	}
	uitest.AssertReactiveClean(t, app)
	wide, app = load(1360)
	if visible(app) || !wide.PluginEnabled("feynman") {
		t.Fatal("a new wide window did not restore the closed preference and enabled plugin")
	}
	app.Key(ui.Cmd|ui.Alt, ui.Key0)
	if !visible(app) || wide.Preference(researchHiddenPreference) != "off" {
		t.Fatal("the shortcut did not reopen the panel and save the choice")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestHomeResumeRestoresResearchDrawer(t *testing.T) {
	model := homeModel()
	model.Feynman = true
	model.Workspace = workspace.WorkspaceSnapshot{
		Page: workspace.WindowPageWorkspace, Root: "/library", Name: "Library", Kind: "folder", ActiveID: "doc",
		Documents: []workspace.DocumentInfo{{ID: "doc", Name: "One.md", ViewMode: "preview"}},
	}
	state := NewShellState(model)
	shell := NewShell()
	actions := Actions{Resume: func() {
		model.Workspace.Page = workspace.WindowPageWorkspace
		state.Apply(model)
	}}
	app := ui.NewTester(func() {
		shell.Mount(state, actions, Slots{Research: func() { ui.Text("Research draft") }})
	}, 1000, 820)
	app.Frame()
	app.Key(ui.Cmd|ui.Alt, ui.Key0)
	if _, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research"); !ok {
		t.Fatal("research drawer did not open")
	}
	model.Workspace.Page = workspace.WindowPageHome
	state.Apply(model)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research"); ok {
		t.Fatal("Home left the research drawer visible")
	}
	if err := app.Click("Resume"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research"); !ok {
		t.Fatal("Resume did not restore the research drawer")
	}
	uitest.AssertReactiveClean(t, app)
}
