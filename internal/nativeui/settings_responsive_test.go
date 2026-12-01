package nativeui_test

import (
	"fmt"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestSettingsRailAlignsBackSearchAndCategories(t *testing.T) {
	for _, left := range []float32{0, 78} {
		t.Run(fmt.Sprintf("inset-%v", left), func(t *testing.T) {
			var shell nativeui.Shell
			app := ui.NewTester(func(c *ui.Context) {
				shell.Draw(c, libraryModel(), nativeui.Actions{}, nativeui.Slots{})
			}, 1280, 820)
			app.SetTitleBar(ui.TitleBar{Left: left})
			shell.OpenSettings("general")
			app.Frame()
			back := mustAccess(t, app, ui.RoleButton, "Close settings").Bounds
			search := mustAccess(t, app, ui.RoleGroup, "Settings search field").Bounds
			general := mustAccess(t, app, ui.RoleTab, "General").Bounds
			if abs32(back.X-search.X) > 1 || abs32(search.X-general.X) > 1 {
				t.Fatalf("settings alignment drifted: back %v search %v general %v", back, search, general)
			}
			nav := mustAccess(t, app, ui.RoleNavigation, "Settings navigation").Bounds
			paper := mustAccess(t, app, ui.RoleMain, "Settings").Bounds
			if nav.X+nav.W > paper.X {
				t.Fatalf("settings rail %v overlaps the paper %v", nav, paper)
			}
			for _, info := range app.AccessAll() {
				if info.Role == ui.RoleSplitter {
					t.Fatal("Settings grew a splitter")
				}
			}
		})
	}
}

func TestPluginSectionsCollapseBeforeSettingsRowsStack(t *testing.T) {
	const title = "A very long settings label that should yield its row before covering the control"
	value := "wide-control-choice"
	page := nativeui.SettingsPage{
		ID: "models", Plugin: "feynman", Label: "Models & Providers", Order: 100,
		Draw: func(c *ui.Context, q nativeui.SettingsQuery) {
			portrait.SettingsCardGroup(c, "Models", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: title}, func() {
					portrait.Select(c, &value, []portrait.Option{
						{Value: value, Label: "A deliberately wide control choice"},
					}, portrait.SelectSpec{Label: "Wide control", Width: portrait.Form.SelectMax})
				})
			})
		},
	}
	model := libraryModel()
	model.Feynman = true
	slots := nativeui.Slots{Settings: []nativeui.SettingsPage{page}}

	wide := openPluginLayout(t, model, slots, 1280)
	if _, ok := wide.AccessByRole(ui.RoleTabList, "Feynman sections"); !ok {
		t.Fatal("default window hid the plugin section rail")
	}
	if _, ok := wide.AccessByRole(ui.RoleMenuButton, "Feynman section"); ok {
		t.Fatal("default window already collapsed plugin sections")
	}
	assertLabelBesideControl(t, wide, title, "Wide control")

	narrow := openPluginLayout(t, model, slots, 784)
	if _, ok := narrow.AccessByRole(ui.RoleTabList, "Feynman sections"); ok {
		t.Fatal("narrow window kept the plugin section rail")
	}
	if _, ok := narrow.AccessByRole(ui.RoleMenuButton, "Feynman section"); !ok {
		t.Fatal("narrow window did not collapse plugin sections to a page-header select")
	}
	narrow.Frame()
	narrow.Frame()
	assertLabelAboveControl(t, narrow, title, "Wide control")
}

func assertLabelBesideControl(t *testing.T, app *ui.Tester, title, control string) {
	t.Helper()
	label, ok := app.Find(title)
	if !ok {
		t.Fatalf("missing label %q", title)
	}
	box := mustAccess(t, app, ui.RoleMenuButton, control).Bounds
	if box.X < label.X+label.W/2 {
		t.Fatalf("control is not beside its label: label %v control %v", label, box)
	}
}

func assertLabelAboveControl(t *testing.T, app *ui.Tester, title, control string) {
	t.Helper()
	label, ok := app.Find(title)
	if !ok {
		t.Fatalf("missing label %q", title)
	}
	box := mustAccess(t, app, ui.RoleMenuButton, control).Bounds
	if box.X > label.X+label.W/3 {
		t.Fatalf("control did not stack under its label: label %v control %v", label, box)
	}
}

func openPluginLayout(t *testing.T, model nativeui.Model, slots nativeui.Slots, width int) *ui.Tester {
	t.Helper()
	var shell nativeui.Shell
	app := ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, model, nativeui.Actions{}, slots)
	}, width, 820)
	shell.OpenSettings("plugins/feynman/models")
	app.Frame()
	app.Frame()
	return app
}

func TestWorkspaceSwitcherKeepsTheDistinctEndOfLongNames(t *testing.T) {
	prefix := "workspace_name_with_a_shared_prefix_that_is_far_too_long_to_fit_"
	north, south := prefix+"north", prefix+"south"
	render := func(name string) (*ui.Tester, ui.Rect) {
		model := libraryModel()
		model.Workspace.Name = name
		var shell nativeui.Shell
		app := ui.NewTester(func(c *ui.Context) { shell.Draw(c, model, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
		app.Frame()
		info, ok := app.AccessByRole(ui.RoleMenuButton, "Switch workspace")
		if !ok {
			info, ok = app.AccessByRole(ui.RoleButton, "Switch workspace")
		}
		if !ok {
			t.Fatal("missing workspace switcher")
		}
		return app, info.Bounds
	}
	northApp, northBox := render(north)
	southApp, southBox := render(south)
	northBox.X, southBox.X = northBox.X+28, southBox.X+28
	northBox.W, southBox.W = northBox.W-48, southBox.W-48
	if changed(pixels(northApp.Image(), northBox), pixels(southApp.Image(), southBox)) == 0 {
		t.Fatal("long workspace names with a shared prefix look identical; middle truncation hid the distinct end")
	}
}

func TestSidebarSplitterStaysVisibleAndResets(t *testing.T) {
	var shell nativeui.Shell
	app := ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	var divider ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleSplitter && info.Bounds.H > info.Bounds.W {
			divider = info
			break
		}
	}
	if divider.Bounds.W == 0 {
		t.Fatal("sidebar splitter is missing")
	}
	img := app.Image()
	x, y := int(divider.Bounds.X+divider.Bounds.W/2), int(divider.Bounds.Y+divider.Bounds.H/2)
	line := img.RGBAAt(x, y)
	scenery := img.RGBAAt(x-12, y)
	if line == scenery {
		t.Fatalf("sidebar splitter is invisible against the scenery: %v", line)
	}
	before := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	cx, cy := divider.Bounds.X+divider.Bounds.W/2, divider.Bounds.Y+divider.Bounds.H/2
	app.ClickAt(cx, cy)
	app.Key(0, ui.KeyRight)
	app.Frame()
	moved := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	if moved.W <= before.W {
		t.Fatalf("keyboard did not widen the sidebar: before %v after %v", before, moved)
	}
	var resetHandle ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleSplitter && info.Bounds.H > info.Bounds.W {
			resetHandle = info
			break
		}
	}
	rx, ry := resetHandle.Bounds.X+resetHandle.Bounds.W/2, resetHandle.Bounds.Y+resetHandle.Bounds.H/2
	app.ClickAt(rx, ry)
	app.ClickAt(rx, ry)
	app.Frame()
	reset := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	if delta := reset.W - portrait.Shell.SidebarWidth; delta > 2 || delta < -2 {
		t.Fatalf("double-click did not restore the default sidebar: %v want %v", reset, portrait.Shell.SidebarWidth)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
