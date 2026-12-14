package nativeui_test

import (
	"fmt"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSettingsRailLeftAlignsTitleBelowWindowControls(t *testing.T) {
	var navWidths [2]float32
	for i, left := range []float32{0, 78} {
		t.Run(fmt.Sprintf("inset-%v", left), func(t *testing.T) {
			app := openSettingsRail(t, left)
			back := mustAccess(t, app, ui.RoleButton, "Close settings").Bounds
			search := mustAccess(t, app, ui.RoleGroup, "Settings search field").Bounds
			general := mustAccess(t, app, ui.RoleTab, "General").Bounds
			if abs32(back.X-portrait.Settings.RailPadX) > 1 {
				t.Fatalf("the back button %v did not left-align to RailPadX %v", back, portrait.Settings.RailPadX)
			}
			if abs32(back.X-search.X) > 1 || abs32(search.X-general.X) > 1 {
				t.Fatalf("rail left edges diverged: back %v search %v general %v", back, search, general)
			}
			trafficBandBottom := portrait.Shell.PageInset + portrait.Shell.PageBar
			if back.Y < trafficBandBottom {
				t.Fatalf("the back button %v intrudes into the traffic-light band ending at %v", back, trafficBandBottom)
			}
			nav := mustAccess(t, app, ui.RoleNavigation, "Settings navigation").Bounds
			navWidths[i] = nav.W
			paper := mustAccess(t, app, ui.RoleMain, "Settings").Bounds
			if nav.X+nav.W > paper.X {
				t.Fatalf("settings rail %v overlaps the paper %v", nav, paper)
			}
			for _, info := range app.AccessAll() {
				if info.Role == ui.RoleSplitter {
					t.Fatal("Settings grew a splitter")
				}
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
	if abs32(navWidths[0]-navWidths[1]) > 1 {
		t.Fatalf("settings rail width changed under window controls: left=0 %.1f vs left=78 %.1f", navWidths[0], navWidths[1])
	}
}

func TestSettingsRailItemsKeepTheirInsetUnderWindowControls(t *testing.T) {
	back := uitest.StableLeftEdge(t, func(left float32) *ui.Tester {
		return openSettingsRail(t, left)
	}, func(app *ui.Tester) ui.AccessInfo {
		return uitest.Access(t, app, ui.RoleButton, "Close settings")
	})
	search := uitest.StableLeftEdge(t, func(left float32) *ui.Tester {
		return openSettingsRail(t, left)
	}, func(app *ui.Tester) ui.AccessInfo {
		return uitest.Access(t, app, ui.RoleGroup, "Settings search field")
	})
	categories := uitest.StableLeftEdge(t, func(left float32) *ui.Tester {
		return openSettingsRail(t, left)
	}, func(app *ui.Tester) ui.AccessInfo {
		return uitest.Access(t, app, ui.RoleTab, "General")
	})
	if abs32(back-search) > 1 || abs32(search-categories) > 1 {
		t.Fatalf("rail left edges diverged: back %v search %v categories %v", back, search, categories)
	}
	if abs32(categories-portrait.Settings.RailPadX) > 1 {
		t.Fatalf("the categories start at %v, want the rail's own %v inset", categories, portrait.Settings.RailPadX)
	}
}

func TestSettingsRailVerticalRhythmAndInset(t *testing.T) {
	app := openSettingsRail(t, 78)
	back := mustAccess(t, app, ui.RoleButton, "Close settings").Bounds
	search := mustAccess(t, app, ui.RoleGroup, "Settings search field").Bounds
	general := mustAccess(t, app, ui.RoleTab, "General").Bounds
	appearance := mustAccess(t, app, ui.RoleTab, "Appearance").Bounds
	shortcuts := mustAccess(t, app, ui.RoleTab, "Shortcuts").Bounds
	plugins := mustAccess(t, app, ui.RoleTab, "Plugins").Bounds

	if abs32(back.X-portrait.Settings.RailPadX) > 1 || abs32(search.X-portrait.Settings.RailPadX) > 1 || abs32(general.X-portrait.Settings.RailPadX) > 1 {
		t.Fatalf("rail inset = back %.1f / search %.1f / general %.1f, want %.1f", back.X, search.X, general.X, portrait.Settings.RailPadX)
	}
	trafficBandBottom := portrait.Shell.PageInset + portrait.Shell.PageBar
	if back.Y < trafficBandBottom {
		t.Fatalf("title row back button Y=%.1f did not clear traffic-light band %.1f", back.Y, trafficBandBottom)
	}
	titleBottom := trafficBandBottom + portrait.Form.Gap + portrait.Shell.Row
	if gap := search.Y - titleBottom; gap < 12 {
		t.Fatalf("title-to-search gap = %.1f, want >= 12", gap)
	}
	if gap := general.Y - (search.Y + search.H); gap < 12 {
		t.Fatalf("search-to-general gap = %.1f, want >= 12", gap)
	}
	if gap := appearance.Y - (general.Y + general.H); abs32(gap-portrait.Settings.RailNavGap) > 1 {
		t.Fatalf("core item gap = %.1f, want RailNavGap %.1f", gap, portrait.Settings.RailNavGap)
	}
	if gap := plugins.Y - (shortcuts.Y + shortcuts.H); abs32(gap-portrait.Settings.RailGroupGap) > 1 {
		t.Fatalf("core-to-plugins group gap = %.1f, want RailGroupGap %.1f", gap, portrait.Settings.RailGroupGap)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPluginDetailThreeTierHierarchy(t *testing.T) {
	var modelsLabelWidth float32
	page := nativeui.SettingsPage{
		ID: "models", Plugin: "feynman", Label: "Models & Providers", Icon: portrait.IconSparkle, Order: 100,
		Draw: func(q nativeui.SettingsQuery) {
			modelsLabelWidth = ui.ShapeText("Models & Providers", s.Of(s.Font(portrait.FontSans), s.FontSize(portrait.Type.UI.Size), s.FontWeight(600)), 0).Width
			portrait.SettingsCardGroup("Models", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: "Default model"}, func() {})
			})
		},
	}
	model := libraryModel()
	model.Feynman = true
	slots := nativeui.Slots{Settings: []nativeui.SettingsPage{page}}

	wide := openPluginLayout(t, model, slots, 1280)
	list := mustAccess(t, wide, ui.RoleTabList, "Feynman sections").Bounds
	paper := mustAccess(t, wide, ui.RoleMain, "Settings").Bounds
	modelsTab := mustAccess(t, wide, ui.RoleTab, "Models & Providers").Bounds
	if leftInset := modelsTab.X - list.X; leftInset < portrait.Settings.SubRailPadX-1 {
		t.Fatalf("sub-rail left inset = %.1f, want >= %.1f", leftInset, portrait.Settings.SubRailPadX)
	}
	if rightInset := (list.X + list.W) - (modelsTab.X + modelsTab.W); abs32(rightInset-portrait.Settings.SubRailPadX) > 2 {
		t.Fatalf("sub-rail right inset = %.1f, want %.1f", rightInset, portrait.Settings.SubRailPadX)
	}
	textAvail := modelsTab.W - 2*portrait.Form.PadX - portrait.IconSizes.M - portrait.Settings.NavIconGap
	if textAvail < modelsLabelWidth {
		t.Fatalf("sub-rail text width = %.1f < measured %q width %.1f", textAvail, "Models & Providers", modelsLabelWidth)
	}
	img := wide.Image()
	headerLineY := int(paper.Y + portrait.Shell.PageBar - 1)
	headerLine := img.RGBAAt(int(paper.X+paper.W/2), headerLineY)
	paperBg := img.RGBAAt(int(paper.X+paper.W-24), int(paper.Y+portrait.Shell.PageBar+40))
	if headerLine == paperBg {
		t.Fatalf("plugin detail header is missing its bottom hairline: line %v == paper %v", headerLine, paperBg)
	}
	subBg := img.RGBAAt(int(list.X+6), int(list.Y+list.H-12))
	if subBg == paperBg {
		t.Fatalf("sub-rail background %v matches pure paper %v, want subtle subordinate fill", subBg, paperBg)
	}
	accentBar := img.RGBAAt(int(modelsTab.X+1), int(modelsTab.Y+modelsTab.H/2))
	selectedFill := img.RGBAAt(int(modelsTab.X+modelsTab.W-8), int(modelsTab.Y+modelsTab.H/2))
	if selectedFill == paperBg {
		t.Fatalf("selected sub-rail item fill %v looks like white PaperCapsule %v, want subordinate tint", selectedFill, paperBg)
	}
	if accentBar == selectedFill {
		t.Fatalf("selected sub-rail item is missing its left accent bar: edge %v == fill %v", accentBar, selectedFill)
	}
	uitest.AssertReactiveClean(t, wide)

	narrow := openPluginLayout(t, model, slots, 784)
	if _, ok := narrow.AccessByRole(ui.RoleTabList, "Feynman sections"); ok {
		t.Fatal("narrow window kept the plugin section rail")
	}
	if _, ok := narrow.AccessByRole(ui.RoleMenuButton, "Feynman section"); !ok {
		t.Fatal("narrow window did not collapse plugin sections to Select")
	}
	uitest.AssertReactiveClean(t, narrow)
}

func openSettingsRail(t *testing.T, left float32) *ui.Tester {
	t.Helper()
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.SetTitleBar(ui.TitleBar{Left: left})
	shell.OpenSettings("general")
	app.Frame()
	return app
}

func TestPluginSectionsCollapseBeforeSettingsRowsStack(t *testing.T) {
	const title = "A very long settings label that should yield its row before covering the control"
	value := ui.NewSignal("wide-control-choice")
	page := nativeui.SettingsPage{
		ID: "models", Plugin: "feynman", Label: "Models & Providers", Order: 100,
		Draw: func(q nativeui.SettingsQuery) {
			portrait.SettingsCardGroup("Models", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: title}, func() {
					portrait.Select(value, []portrait.Option{
						{Value: "wide-control-choice", Label: "A deliberately wide control choice"},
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
	uitest.AssertReactiveClean(t, wide)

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
	uitest.AssertReactiveClean(t, narrow)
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
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{}, slots)
	}, float32(width), 820)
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
		shell := nativeui.NewShell()
		app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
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
	uitest.AssertReactiveClean(t, northApp)
	uitest.AssertReactiveClean(t, southApp)
}

func TestSidebarSplitterStaysVisibleAndResets(t *testing.T) {
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	var divider ui.AccessInfo
	var docsDivider ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleSplitter && info.Bounds.H > info.Bounds.W && divider.Bounds.W == 0 {
			divider = info
		}
		if info.Role == ui.RoleSplitter && info.Bounds.W > info.Bounds.H && docsDivider.Bounds.W == 0 {
			docsDivider = info
		}
	}
	if divider.Bounds.W == 0 {
		t.Fatal("sidebar splitter is missing")
	}
	if docsDivider.Bounds.W == 0 {
		t.Fatal("documents splitter is missing")
	}
	img := app.Image()
	x, y := int(divider.Bounds.X+divider.Bounds.W/2), int(divider.Bounds.Y+divider.Bounds.H/2)
	line := img.RGBAAt(x, y)
	scenery := img.RGBAAt(x-12, y)
	if line != scenery {
		t.Fatalf("sidebar splitter painted a resting line %v against scenery %v", line, scenery)
	}
	side := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	dx, dy := int(docsDivider.Bounds.X+docsDivider.Bounds.W/2), int(docsDivider.Bounds.Y+docsDivider.Bounds.H/2)
	docsLine := img.RGBAAt(dx, dy)
	docsAbove := img.RGBAAt(dx, dy-2)
	if docsLine != docsAbove {
		t.Fatalf("documents splitter painted a resting line %v against scenery %v", docsLine, docsAbove)
	}
	before := side
	cx, cy := divider.Bounds.X+divider.Bounds.W/2, divider.Bounds.Y+divider.Bounds.H/2
	app.Press(ui.Point{X: cx, Y: cy}, 0)
	app.MoveTo(ui.Point{X: cx + 24, Y: cy})
	app.Release(ui.Point{X: cx + 24, Y: cy})
	app.Frame()
	dragged := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	if dragged.W <= before.W {
		t.Fatalf("drag did not widen the sidebar: before %v after %v", before, dragged)
	}
	var keyHandle ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleSplitter && info.Bounds.H > info.Bounds.W {
			keyHandle = info
			break
		}
	}
	kx, ky := keyHandle.Bounds.X+keyHandle.Bounds.W/2, keyHandle.Bounds.Y+keyHandle.Bounds.H/2
	app.ClickAt(ui.Point{X: kx, Y: ky})
	app.Key(0, ui.KeyRight)
	app.Frame()
	moved := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	if moved.W <= dragged.W {
		t.Fatalf("keyboard did not widen the sidebar: before %v after %v", dragged, moved)
	}
	var resetHandle ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleSplitter && info.Bounds.H > info.Bounds.W {
			resetHandle = info
			break
		}
	}
	rx, ry := resetHandle.Bounds.X+resetHandle.Bounds.W/2, resetHandle.Bounds.Y+resetHandle.Bounds.H/2
	app.ClickAt(ui.Point{X: rx, Y: ry})
	app.ClickAt(ui.Point{X: rx, Y: ry})
	app.Frame()
	reset := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	if delta := reset.W - portrait.Shell.SidebarWidth; delta > 2 || delta < -2 {
		t.Fatalf("double-click did not restore the default sidebar: %v want %v", reset, portrait.Shell.SidebarWidth)
	}
	docsBefore := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
	app.Press(ui.Point{X: docsDivider.Bounds.X + docsDivider.Bounds.W/2, Y: docsDivider.Bounds.Y + docsDivider.Bounds.H/2}, 0)
	app.MoveTo(ui.Point{X: docsDivider.Bounds.X + docsDivider.Bounds.W/2, Y: docsDivider.Bounds.Y + docsDivider.Bounds.H/2 - 2*portrait.Shell.Row})
	app.Release(ui.Point{X: docsDivider.Bounds.X + docsDivider.Bounds.W/2, Y: docsDivider.Bounds.Y + docsDivider.Bounds.H/2 - 2*portrait.Shell.Row})
	app.Frame()
	docsAfter := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
	if docsAfter.H >= docsBefore.H-portrait.Shell.Row/2 {
		t.Fatalf("drag did not resize documents split: before %v after %v", docsBefore, docsAfter)
	}
	var docsReset ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleSplitter && info.Bounds.W > info.Bounds.H {
			docsReset = info
			break
		}
	}
	drx, dry := docsReset.Bounds.X+docsReset.Bounds.W/2, docsReset.Bounds.Y+docsReset.Bounds.H/2
	app.ClickAt(ui.Point{X: drx, Y: dry})
	app.ClickAt(ui.Point{X: drx, Y: dry})
	app.Frame()
	docsRestored := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
	if abs32(docsRestored.H-docsBefore.H) > 2 {
		t.Fatalf("double-click did not restore documents split: got %v want %v", docsRestored, docsBefore)
	}
	uitest.AssertReactiveClean(t, app)
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestSettingsBackTooltipClearsTrafficLights(t *testing.T) {
	bar := ui.TitleBar{Height: 56, Left: 78, Bottom: 35, ControlsLeft: 16}
	trafficLights := ui.Rect{X: 0, Y: 0, W: bar.Left, H: bar.Bottom}
	trafficBand := ui.Rect{X: 0, Y: 0, W: bar.Left, H: bar.Height}
	for _, tc := range []struct {
		name  string
		width float32
	}{
		{"wide", 1280},
		{"narrow", 640},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := nativeui.NewShell()
			app := ui.NewTester(func() {
				shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
			}, tc.width, 820)
			app.SetTitleBar(bar)
			app.Key(0, ui.KeyTab)
			app.Key(ui.Cmd, ui.KeyComma)
			app.Frame()

			if !app.Focused("Close settings") {
				t.Fatal("keyboard Cmd+, did not focus Close settings")
			}
			back := mustAccess(t, app, ui.RoleButton, "Close settings").Bounds
			tip, ok := app.AccessByRole(ui.RoleTooltip, "Close settings")
			if !ok {
				t.Fatal("keyboard-focused Close settings did not show its tooltip")
			}
			if !tip.Bounds.Intersect(trafficLights).Empty() {
				t.Fatalf("tooltip %v overlaps traffic lights %v (anchor %v)", tip.Bounds, trafficLights, back)
			}
			if tc.name == "wide" && !tip.Bounds.Intersect(trafficBand).Empty() {
				t.Fatalf("tooltip %v overlaps traffic-light band %v (anchor %v)", tip.Bounds, trafficBand, back)
			}
			if tip.Bounds.Y < back.Y+back.H {
				t.Fatalf("tooltip %v should sit below Close settings button %v", tip.Bounds, back)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSettingsGearPointerClickShowsNoBackTooltip(t *testing.T) {
	bar := ui.TitleBar{Height: 56, Left: 78, Bottom: 35, ControlsLeft: 16}
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.SetTitleBar(bar)
	if err := app.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	mustAccess(t, app, ui.RoleMain, "Settings")
	if tip, ok := app.AccessByRole(ui.RoleTooltip, "Close settings"); ok {
		t.Fatalf("pointer click on Settings gear unexpectedly showed tooltip %v", tip.Bounds)
	}
	uitest.AssertReactiveClean(t, app)
}
