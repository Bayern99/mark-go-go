package nativeui_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func libraryModel() nativeui.Model {
	root := "/library"
	return nativeui.Model{Workspace: workspace.WorkspaceSnapshot{
		Kind: "folder", Name: "Library", Root: root, ActiveID: "a",
		Workspaces: []workspace.WorkspaceSummary{{ID: "w1", Root: root, Name: "Library", Kind: "folder"}, {ID: "w2", Root: "/lab", Name: "Lab", Kind: "folder"}},
		Documents: []workspace.DocumentInfo{
			{ID: "a", Name: "One.md", Path: root + "/One.md", ViewMode: "preview"},
			{ID: "b", Name: "Two.md", Path: root + "/Two.md", ViewMode: "preview"},
			{ID: "c", Name: "Three.md", Path: root + "/Three.md", ViewMode: "preview"},
		},
	}}
}

func mustAccess(t *testing.T, app *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := app.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing %q", name)
	}
	return info
}

func TestOpenDocumentsAreVerticalTabsInTheSidebar(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	state := nativeui.NewShellState(model)
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{Activate: func(id string) {
			model.Workspace.ActiveID = id
			state.Apply(model)
		}}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	side := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	page := mustAccess(t, app, ui.RoleMain, "Document").Bounds
	list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
	if list.X < side.X || list.X+list.W > side.X+side.W || list.X+list.W > page.X {
		t.Fatalf("document tabs %v are not inside the sidebar %v beside the page %v", list, side, page)
	}
	var last ui.Rect
	for i, name := range []string{"One.md", "Two.md", "Three.md"} {
		tab := mustAccess(t, app, ui.RoleTab, name)
		if tab.Selected != (i == 0) {
			t.Errorf("%s selected = %v", name, tab.Selected)
		}
		if tab.Bounds.H != portrait.Shell.Row {
			t.Errorf("%s is %v tall, want the shell row %v", name, tab.Bounds.H, portrait.Shell.Row)
		}
		if i > 0 && (tab.Bounds.X != last.X || tab.Bounds.Y < last.Y+last.H) {
			t.Errorf("%s at %v is not stacked under the tab at %v", name, tab.Bounds, last)
		}
		last = tab.Bounds
	}
	if err := app.Click("Two.md"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if model.Workspace.ActiveID != "b" {
		t.Fatalf("clicking a tab activated %q", model.Workspace.ActiveID)
	}
	for _, step := range []struct {
		key  ui.Key
		want string
	}{{ui.KeyDown, "c"}, {ui.KeyDown, "a"}, {ui.KeyUp, "c"}, {ui.KeyHome, "a"}, {ui.KeyEnd, "c"}} {
		focus(t, app, map[string]string{"a": "One.md", "b": "Two.md", "c": "Three.md"}[model.Workspace.ActiveID])
		app.Key(0, step.key)
		app.Frame()
		if model.Workspace.ActiveID != step.want {
			t.Fatalf("key %v moved to %q, want %q", step.key, model.Workspace.ActiveID, step.want)
		}
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandZeroHidesTheDockedSidebarAndTheToggleBringsItBack(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	docked := mustAccess(t, app, ui.RoleMain, "Document").Bounds
	if _, ok := app.AccessNamed("Show navigation"); ok {
		t.Fatal("the page offers to show a sidebar that is already docked")
	}
	app.Key(ui.Cmd, ui.Key0)
	app.Frame()
	if _, ok := app.AccessNamed("Workspace files"); ok {
		t.Fatal("Command 0 left the sidebar docked")
	}
	alone := mustAccess(t, app, ui.RoleMain, "Document").Bounds
	if alone.X != portrait.Shell.PageInset || alone.W <= docked.W || alone.X+alone.W != 1280-portrait.Shell.PageInset {
		t.Fatalf("page alone is %v, want it inset %v from both window edges and wider than %v", alone, portrait.Shell.PageInset, docked)
	}
	if err := app.Click("Show navigation"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleDialog, "Navigation"); ok {
		t.Fatal("a wide window opened the sidebar as a drawer")
	}
	if _, ok := app.AccessNamed("Workspace files"); !ok {
		t.Fatal("the toggle did not dock the sidebar again")
	}
	app.Advance(time.Second)
	if err := app.Click("Hide sidebar"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessNamed("Workspace files"); ok {
		t.Fatal("Hide sidebar left the sidebar docked")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSidebarKeepsClearOfTheWindowControls(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	bar := ui.TitleBar{Height: 56, Left: 78, Bottom: 35}
	app.SetTitleBar(bar)
	app.Frame()
	if field := mustAccess(t, app, ui.RoleButton, "Search or run a command").Bounds; field.Y < bar.Bottom {
		t.Fatalf("command field at %v sits under the window controls, which end at %v", field, bar.Bottom)
	}
	hide := mustAccess(t, app, ui.RoleButton, "Hide sidebar").Bounds
	if hide.X < bar.Left {
		t.Fatalf("Hide sidebar at %v overlaps the window controls, %v wide", hide, bar.Left)
	}
	views := mustAccess(t, app, ui.RoleTab, "Preview").Bounds
	if line := bar.Height / 2; hide.Y+hide.H/2 != line || views.Y+views.H/2 != line {
		t.Fatalf("Hide sidebar is centred at %v and the view switch at %v, want both on the window controls' line %v", hide.Y+hide.H/2, views.Y+views.H/2, line)
	}
	app.Key(ui.Cmd, ui.Key0)
	app.Frame()
	if show := mustAccess(t, app, ui.RoleButton, "Show navigation").Bounds; show.X < bar.Left || show.Y+show.H/2 != bar.Height/2 {
		t.Fatalf("Show navigation at %v is not beside the window controls, %v wide on line %v", show, bar.Left, bar.Height/2)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWorkspaceMarksSwitchWorkspaces(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	var activated []string
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{ActivateWorkspace: func(id string) { activated = append(activated, id) }}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	if current := mustAccess(t, app, ui.RoleTab, "Show Library"); !current.Selected {
		t.Fatal("the current workspace's mark is not selected")
	}
	if err := app.Click("Show Library"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Show Lab"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(activated, []string{"w2"}) {
		t.Fatalf("workspace marks activated %v, want only w2", activated)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestScenerySettingsStoreTheChosenSpace(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	var chosen []string
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{SetSpace: func(name string) { chosen = append(chosen, name) }}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	shell.OpenSettings("appearance")
	app.Frame()
	if err := app.Click("Space: Wood–Fire"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(chosen, []string{"WoodFire"}) {
		t.Fatalf("space settings stored %v, want WoodFire", chosen)
	}
	if err := app.Click("Switch workspace"); err == nil {
		if err := app.ChooseMenuItem("Space", "Wood–Fire"); err == nil {
			t.Fatal("workspace switcher still contains a Space editor")
		}
	}
	uitest.AssertReactiveClean(t, app)
}

func sceneryAt(app *ui.Tester, x, y int) [3]int {
	r, g, b, _ := app.Image().At(x, y).RGBA()
	return [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}
}

func within(pixel [3]int, space portrait.Space) bool {
	s := space.Light
	darkenedFrom := s.From.Mix(style.Hex("#1D1B1C"), 0.06)
	darkenedTo := s.To.Mix(style.Hex("#1D1B1C"), 0.06)
	from := [3]int{int(darkenedFrom.R), int(darkenedFrom.G), int(darkenedFrom.B)}
	to := [3]int{int(darkenedTo.R), int(darkenedTo.G), int(darkenedTo.B)}
	for i := range pixel {
		if pixel[i] < min(from[i], to[i])-2 || pixel[i] > max(from[i], to[i])+2 {
			return false
		}
	}
	return true
}

func TestWindowFieldIsTheWorkspaceSceneryAndThePageIsPaper(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	state := nativeui.NewShellState(model)
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	space := portrait.SpaceFor("/library")
	side := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	field := [2]int{int(side.X + 3), int(side.Y + side.H - 2)}
	if pixel := sceneryAt(app, field[0], field[1]); !within(pixel, space) {
		t.Fatalf("sidebar field is %v, want the %s scenery between %+v and %+v", pixel, space.Name, space.Light.From, space.Light.To)
	}
	page := mustAccess(t, app, ui.RoleMain, "Document").Bounds
	if pixel := sceneryAt(app, int(page.X+page.W/2), int(page.Y+page.H/2)); pixel != [3]int{255, 255, 255} {
		t.Fatalf("page is %v, want opaque paper", pixel)
	}
	if gap := sceneryAt(app, int(page.X+page.W/2), int(page.Y-portrait.Shell.PageInset/2)); !within(gap, space) {
		t.Fatalf("the inset above the page is %v, want the scenery", gap)
	}
	for _, other := range portrait.Spaces {
		if other == space {
			continue
		}
		model.Spaces = map[string]string{"/library": other.Name}
		state.Apply(model)
		app.Frame()
		app.Advance(portrait.Motion.Scenery)
		if pixel := sceneryAt(app, field[0], field[1]); !within(pixel, other) {
			t.Fatalf("with %s chosen the field is %v, want between %+v and %+v", other.Name, pixel, other.Light.From, other.Light.To)
		}
		break
	}
	model.Spaces = map[string]string{"/library": "Nowhere"}
	state.Apply(model)
	app.Frame()
	app.Advance(portrait.Motion.Scenery)
	if pixel := sceneryAt(app, field[0], field[1]); !within(pixel, space) {
		t.Fatalf("an unknown scenery name painted %v, want the workspace's own %s", pixel, space.Name)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSceneryLetsTheWindowMaterialThroughUnlessTransparencyIsReduced(t *testing.T) {
	render := func(vibrancy bool, prefs ui.Preferences) [3]int {
		shell := nativeui.NewShell()
		model := libraryModel()
		app := ui.NewTesterWith(func() { shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820, ui.TesterOptions{Preferences: prefs})
		app.SetVibrancy(vibrancy)
		app.Frame()
		pixel := sceneryAt(app, 3, 800)
		uitest.AssertReactiveClean(t, app)
		return pixel
	}
	opaque := render(false, ui.Preferences{})
	if through := render(true, ui.Preferences{}); through == opaque {
		t.Fatalf("over a window material the field is still the opaque %v", opaque)
	}
	if reduced := render(true, ui.Preferences{ReduceTransparency: true}); reduced != opaque {
		t.Fatalf("with reduced transparency the field is %v, want the opaque %v", reduced, opaque)
	}
}

func TestZeroIndentDrillDownAndAncestors(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Navigation = workspace.NavSnapshot{
		Root: "/library",
		Entries: []workspace.NavEntry{
			{ID: "folder:Essays", Kind: "folder", Name: "Essays", Path: "/library/Essays", Depth: 0, MarkdownCount: 2, FolderState: workspace.FolderOpen},
			{ID: "file:Essays/A.md", Kind: "file", Name: "A.md", Path: "/library/Essays/A.md", Depth: 1},
			{ID: "folder:Essays/Deep", Kind: "folder", Name: "Deep", Path: "/library/Essays/Deep", Depth: 1, MarkdownCount: 1, FolderState: workspace.FolderOpen},
			{ID: "file:Essays/Deep/B.md", Kind: "file", Name: "B.md", Path: "/library/Essays/Deep/B.md", Depth: 2},
			{ID: "file:Root.md", Kind: "file", Name: "Root.md", Path: "/library/Root.md", Depth: 0},
		},
	}
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	rootFile := mustAccess(t, app, ui.RoleTreeItem, "Root.md")
	if _, ok := app.AccessByRole(ui.RoleTreeItem, "A.md"); ok {
		t.Fatal("nested file A.md should stay hidden until Essays is drilled into")
	}
	if err := app.Click("Essays"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	nestedFile := mustAccess(t, app, ui.RoleTreeItem, "A.md")
	if nestedFile.Bounds.X != rootFile.Bounds.X {
		t.Fatalf("drilled file A.md X = %v, want zero-indent root X = %v", nestedFile.Bounds.X, rootFile.Bounds.X)
	}
	if err := app.Click("Go to Library"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleTreeItem, "Root.md"); !ok {
		t.Fatal("clicking root ancestor did not return to workspace root")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSidebarFooterKeepsWorkspaceMarksWithoutSpaceOrAppearance(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Workspace.Workspaces = append(model.Workspace.Workspaces, workspace.WorkspaceSummary{
		ID: "w3", Root: "/field", Name: "Field", Kind: "folder",
	})
	state := nativeui.NewShellState(model)
	var appearances []portrait.Appearance
	var activated []string
	newDocs := 0
	actions := nativeui.Actions{
		SetAppearance: func(a portrait.Appearance) {
			appearances = append(appearances, a)
			model.Appearance = a
			state.Apply(model)
		},
		ActivateWorkspace: func(id string) { activated = append(activated, id) },
		NewDocument:       func() { newDocs++ },
	}
	app := ui.NewTester(func() {
		shell.Mount(state, actions, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	assertNoSpaceOrAppearanceChrome(t, app)
	if got := footerContentNames(t, app); !slices.Equal(got, []string{"Show Library", "Show Lab", "Show Field", "Settings", "New document"}) {
		t.Fatalf("three-workspace footer controls = %v, want five remaining actions", got)
	}
	if err := app.Click("Show Lab"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("New document"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(activated, []string{"w2"}) || newDocs != 1 {
		t.Fatalf("workspace and new document actions = %v / %d", activated, newDocs)
	}
	shell.OpenSettings("appearance")
	app.Frame()
	if err := app.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(appearances, []portrait.Appearance{portrait.Dark}) {
		t.Fatalf("Appearance settings stored %v, want [Dark]", appearances)
	}
	uitest.AssertReactiveClean(t, app)
}

func assertNoSpaceOrAppearanceChrome(t *testing.T, app *ui.Tester) {
	t.Helper()
	for _, name := range []string{"Space", "Switch to Dark Mode", "Switch to Light Mode"} {
		if _, ok := app.AccessByRole(ui.RoleButton, name); ok {
			t.Fatalf("chrome still exposes %q", name)
		}
	}
	if _, ok := app.AccessByRole(ui.RolePopup, "Space options"); ok {
		t.Fatal("chrome still exposes a Space popover")
	}
}

func footerContentNames(t *testing.T, app *ui.Tester) []string {
	t.Helper()
	side := mustAccess(t, app, ui.RoleNavigation, "Workspace navigation").Bounds
	want := map[string]bool{
		"Space": true, "Switch to Dark Mode": true, "Switch to Light Mode": true,
		"Show Library": true, "Show Lab": true, "Show Field": true,
		"Settings": true, "New document": true,
	}
	var names []string
	seen := map[string]bool{}
	for _, info := range app.AccessAll() {
		if !want[info.Name] || seen[info.Name] {
			continue
		}
		if info.Bounds.X+info.Bounds.W < side.X || info.Bounds.X > side.X+side.W {
			continue
		}
		if info.Bounds.Y+info.Bounds.H < side.Y || info.Bounds.Y > side.Y+side.H {
			continue
		}
		seen[info.Name] = true
		names = append(names, info.Name)
	}
	return names
}

func TestSettingsCenterNavigatesCategories(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	slots := nativeui.Slots{Settings: []nativeui.SettingsPage{{
		ID: "fake", Section: "Research", Label: "Registered Page", Icon: portrait.IconCube, Order: 100,
		Draw: func(q nativeui.SettingsQuery) {
			portrait.Type.UI.Apply(ui.Text("Registered page body"))
		},
	}}}
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, slots) }, 1280, 820)
	app.Frame()
	app.Key(ui.Cmd, ui.KeyComma)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); !ok {
		t.Fatal("Command-, did not open Settings")
	}
	for _, category := range []string{"General", "Appearance", "Editor", "Shortcuts", "Plugins", "Registered Page"} {
		if _, ok := app.AccessByRole(ui.RoleTab, category); !ok {
			t.Errorf("missing rail category %q", category)
		}
	}
	if err := app.Click("Registered Page"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("Registered page body") {
		t.Fatal("registered page did not draw")
	}
	if heading, ok := app.AccessByRole(ui.RoleHeading, "Registered Page"); !ok || heading.Name != "Registered Page" {
		t.Fatalf("breadcrumb did not change: %+v", heading)
	}
	app.Key(0, ui.KeyEscape)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); ok {
		t.Fatal("Escape left Settings open")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSidebarVirtualizesLargeFileAndOutlineLists(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Navigation.Root = "/library"
	model.Navigation.Total = 2000
	model.Navigation.Entries = make([]workspace.NavEntry, 0, 2000)
	for i := range 2000 {
		name := fmt.Sprintf("File-%04d.md", i)
		model.Navigation.Entries = append(model.Navigation.Entries, workspace.NavEntry{
			ID:   "file:" + name,
			Kind: "file",
			Name: name,
			Path: "/library/" + name,
		})
	}
	model.Sections = make([]workspace.Section, 0, 200)
	for i := range 200 {
		model.Sections = append(model.Sections, workspace.Section{
			Heading: fmt.Sprintf("Heading %03d", i),
			Level:   2,
			Start:   i * 100,
		})
	}
	var opened string
	var revealed int = -1
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{
			OpenPath: func(path string, _ int) { opened = path },
			Reveal:   func(offset int) { revealed = offset },
		}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	app.Frame()
	treeItems := 0
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleTreeItem {
			treeItems++
		}
	}
	if treeItems == 0 || treeItems > 64 {
		t.Fatalf("virtualized 2000-file sidebar built %d tree items, want between 1 and 64", treeItems)
	}
	if err := app.Click("File-0002.md"); err != nil {
		t.Fatal(err)
	}
	if opened != "/library/File-0002.md" {
		t.Fatalf("clicking virtualized file opened %q, want /library/File-0002.md", opened)
	}
	if err := app.Click("Outline"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	outlineRows := 0
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleRow {
			outlineRows++
		}
	}
	if outlineRows == 0 || outlineRows > 64 {
		t.Fatalf("virtualized 200-heading outline built %d rows, want between 1 and 64", outlineRows)
	}
	if err := app.Click("Heading 002"); err != nil {
		t.Fatal(err)
	}
	if revealed != 200 {
		t.Fatalf("clicking virtualized heading revealed %d, want 200", revealed)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSidebarDrillCurrentFolderIconHasNoPaperSticker(t *testing.T) {
	for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
		t.Run(string(appearance), func(t *testing.T) {
			shell := nativeui.NewShell()
			model := libraryModel()
			model.Appearance = appearance
			model.Navigation = workspace.NavSnapshot{
				Root: "/library",
				Entries: []workspace.NavEntry{
					{ID: "folder:control-center", Kind: "folder", Name: "control-center", Path: "/library/control-center", Depth: 0, MarkdownCount: 1, FolderState: workspace.FolderOpen},
					{ID: "folder:control-center/src", Kind: "folder", Name: "src", Path: "/library/control-center/src", Depth: 1, MarkdownCount: 1},
					{ID: "file:control-center/src/App.md", Kind: "file", Name: "App.md", Path: "/library/control-center/src/App.md", Depth: 2},
				},
			}
			app := ui.NewTester(func() {
				shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{})
			}, 1280, 820)
			app.Frame()
			if err := app.Click("control-center"); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			title, ok := app.FindText("control-center")
			if !ok {
				t.Fatal("drilled current folder title missing")
			}
			img := app.Image()
			paper := portrait.Resolve(portrait.DefaultSpace, appearance.IsDark(false)).Colors.Paper
			iconCorner := img.RGBAAt(int(title.X)-19, int(title.Y)-1)
			if iconCorner.R == paper.R && iconCorner.G == paper.G && iconCorner.B == paper.B {
				t.Fatalf("anc-current folder icon painted solid Paper sticker rgb(%d,%d,%d)", iconCorner.R, iconCorner.G, iconCorner.B)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}
