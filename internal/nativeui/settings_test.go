package nativeui_test

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSettingsReplacesTheDocumentImmediately(t *testing.T) {
	for _, entry := range []string{"shortcut", "gear", "command", "deep link"} {
		t.Run(entry, func(t *testing.T) {
			shell := nativeui.NewShell()
			model := libraryModel()
			app := ui.NewTester(func() {
				shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{})
			}, 1280, 820)
			app.Frame()
			page := mustAccess(t, app, ui.RoleMain, "Document").Bounds
			scenery := sceneryAt(app, 24, 700)
			paper := sceneryAt(app, 1250, 700)
			switch entry {
			case "shortcut":
				app.Key(ui.Cmd, ui.KeyComma)
			case "gear":
				if err := app.Click("Settings"); err != nil {
					t.Fatal(err)
				}
			case "command":
				app.Key(ui.Cmd, ui.KeyK)
				app.Type("settings: general")
				app.Key(0, ui.KeyEnter)
			case "deep link":
				shell.OpenSettings("general")
				app.Frame()
			}
			settings := mustAccess(t, app, ui.RoleMain, "Settings").Bounds
			if settings.Y != page.Y || settings.H != page.H || settings.X+settings.W != page.X+page.W {
				t.Fatalf("Settings paper %v does not align with the document paper %v", settings, page)
			}
			if _, ok := app.AccessByRole(ui.RoleMain, "Document"); ok {
				t.Fatal("the document is still on screen")
			}
			if sceneryAt(app, 24, 700) != scenery || sceneryAt(app, 1250, 700) != paper {
				t.Fatal("opening Settings changed the window scenery or paper")
			}
			assertOverlaySettlesAtOnce(t, app, "open Settings")
			if entry == "gear" {
				if err := app.Click("Close settings"); err != nil {
					t.Fatal(err)
				}
			} else {
				app.Key(0, ui.KeyEscape)
			}
			mustAccess(t, app, ui.RoleMain, "Document")
			assertOverlaySettlesAtOnce(t, app, "leave Settings")
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSettingsRestoresDocumentScrollAndFocus(t *testing.T) {
	for _, entry := range []string{"shortcut", "gear", "command", "deep link"} {
		t.Run(entry, func(t *testing.T) {
			shell := nativeui.NewShell()
			var focus ui.Element
			model := libraryModel()
			model.Workspace.Documents[0].ViewMode = "markdown"
			source := nativeeditor.New(strings.Repeat("A long document with many lines.\n", 160))
			source.SetMode(nativeeditor.Markdown)
			app := ui.NewTester(func() {
				shell.MountModel(model, nativeui.Actions{CommandFocus: func() *ui.Element { return &focus }}, nativeui.Slots{
					Document: func() { source.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).Ref(&focus) },
				})
			}, 1280, 820)
			app.Frame()
			editor := mustAccess(t, app, ui.RoleTextField, "Markdown source").Bounds
			app.ClickAt(ui.Point{X: editor.X + 90, Y: editor.Y + 60})
			app.Scroll(ui.Point{X: editor.X + 90, Y: editor.Y + 60}, 0, 650)
			before := source.ScrollY()
			if before < 100 || !app.Focused("Markdown source") {
				t.Fatalf("document setup: scroll=%v, focused=%v", before, app.Focused("Markdown source"))
			}
			switch entry {
			case "shortcut":
				app.Key(ui.Cmd, ui.KeyComma)
			case "gear":
				if err := app.Click("Settings"); err != nil {
					t.Fatal(err)
				}
			case "command":
				app.Key(ui.Cmd, ui.KeyK)
				app.Type("settings: general")
				app.Key(0, ui.KeyEnter)
			case "deep link":
				shell.OpenSettings("appearance")
				app.Frame()
			}
			mustAccess(t, app, ui.RoleMain, "Settings")
			app.Key(0, ui.KeyEscape)
			mustAccess(t, app, ui.RoleMain, "Document")
			if after := source.ScrollY(); after != before || !app.Focused("Markdown source") {
				t.Fatalf("returned to scroll %v and focus %v, want scroll %v and editor focus", after, app.Focused("Markdown source"), before)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSettingsSearchClearCloseAndDeepLink(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Feynman = true
	model.Preferences = map[string]string{}
	slots := nativeui.Slots{Settings: []nativeui.SettingsPage{{
		ID: "mcp", Section: "Research", Label: "MCP Servers", Icon: portrait.IconPlugs, Order: 120,
		Keywords: []string{"mcp server"},
		Draw: func(q nativeui.SettingsQuery) {
			portrait.SettingsCardGroup("Servers", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: "MCP server", Description: "Research tools"}, func() {})
			})
		},
	}}}
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, slots) }, 1280, 820)
	app.Frame()
	app.Key(ui.Cmd, ui.KeyComma)
	app.Frame()
	app.Key(0, ui.KeySlash)
	app.Frame()
	if !app.Focused("Search settings") {
		t.Fatal("/ did not focus Settings search")
	}
	app.Type("dark")
	app.Frame()
	if !app.HasText("Appearance mode") {
		t.Fatal("search did not keep the working Appearance row")
	}
	if app.HasText("Reset folded headings and table widths") {
		t.Fatal("search left unrelated Editor rows visible")
	}
	app.Key(0, ui.KeyEscape)
	app.Frame()
	if field, ok := app.AccessByRole(ui.RoleTextField, "Search settings"); !ok || field.Value != "" {
		t.Fatalf("first Escape did not clear search: %+v", field)
	}
	app.Key(0, ui.KeyEscape)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); ok {
		t.Fatal("second Escape did not close Settings")
	}
	shell.OpenSettings("tools")
	app.Frame()
	if !app.HasText("MCP server") {
		t.Fatal("OpenSettings(tools) did not land on MCP Servers")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsSearchKeepsRemovedDescriptionPhrases(t *testing.T) {
	for _, tc := range []struct {
		query, control string
	}{
		{"workspace navigation visible", "Show sidebar"},
		{"follow macos automatically", "Appearance mode"},
		{"reading text size in points", "Text size"},
		{"paper size used for pdf export", "Paper size"},
		{"each folder keeps its own pigment scenery", "Space for this workspace"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			shell := nativeui.NewShell()
			model := libraryModel()
			model.Preferences = map[string]string{}
			app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
			app.Frame()
			app.Key(ui.Cmd, ui.KeyComma)
			app.Frame()
			app.Key(0, ui.KeySlash)
			app.Type(tc.query)
			app.Frame()
			if !app.HasText(tc.control) {
				t.Fatalf("query %q did not keep %q visible: %v", tc.query, tc.control, app.Texts())
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSettingsSearchFindsCommandBarByRemovedPhrase(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	app.Key(ui.Cmd, ui.KeyComma)
	app.Frame()
	app.Key(0, ui.KeySlash)
	app.Type("search files and run commands")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleGroup, "Command Bar"); !ok {
		t.Fatalf("search did not keep the Command Bar row: %v", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSpaceRowDescriptionIsTheWorkspaceName(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	state := nativeui.NewShellState(model)
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("appearance")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleGroup, "Space for this workspace"); !ok {
		t.Fatal("Space row is missing")
	}
	if app.HasText("each folder keeps its own pigment scenery and accent") {
		t.Fatal("Space row still shows the removed scenery phrase")
	}
	model.Workspace.Name = ""
	state.Apply(model)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleGroup, "Space for this workspace"); !ok {
		t.Fatal("unnamed workspace hid the Space row")
	}
	if app.HasText("each folder keeps its own pigment scenery and accent") {
		t.Fatal("unnamed Space row still shows the removed scenery phrase")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestShortcutRowsDropRestatedDescriptionsAndShowCommandBarKeys(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("shortcuts")
	app.Frame()
	for _, title := range []string{
		"Command Bar", "Settings", "Sidebar", "Research", "Preview ↔ Markdown", "Previous document",
		"Close document", "Open document", "Open folder", "Save", "Find", "Duplicate",
		"Save note or block", "Cancel", "Dismiss", "Search settings",
	} {
		if _, ok := app.AccessByRole(ui.RoleGroup, title); !ok {
			t.Fatalf("missing shortcut row %q: %v", title, app.Texts())
		}
	}
	primary, alternate, also := "Ctrl+K", "Ctrl+T", "also Ctrl+T"
	if runtime.GOOS == "darwin" {
		primary, alternate, also = "⌘ K", "⌘ T", "also ⌘T"
	}
	if _, ok := app.AccessByRole(ui.RoleText, primary); !ok {
		t.Fatalf("Command Bar is missing primary %q: %v", primary, app.Texts())
	}
	if _, ok := app.AccessByRole(ui.RoleText, alternate); !ok {
		t.Fatalf("Command Bar is missing alternate %q: %v", alternate, app.Texts())
	}
	for _, phrase := range []string{
		"Search files and run commands",
		"Open the Settings Center",
		"Show or hide navigation",
		also,
	} {
		if app.HasText(phrase) {
			t.Fatalf("shortcut row still shows %q", phrase)
		}
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsPreferencesRoundTripThroughActions(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Feynman = true
	model.Preferences = map[string]string{}
	state := nativeui.NewShellState(model)
	actions := nativeui.Actions{SetPreference: func(key, value string) {
		model.Preferences[key] = value
		state.Apply(model)
	}}
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("editor")
	app.Frame()
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == "Increase value" {
			app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
			break
		}
	}
	app.Frame()
	if got := model.Preferences["mgo.editor.readingSize"]; got != "17" {
		t.Fatalf("reading size = %q", got)
	}
	if err := app.Click("Wide"); err != nil {
		t.Fatal(err)
	}
	if info, ok := app.AccessByRole(ui.RoleSwitch, "Line numbers"); ok {
		app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	}
	app.Frame()
	if got := model.Preferences["mgo.editor.readingWidth"]; got != "720" || model.Preferences["mgo.editor.lineNumbers"] != "off" {
		t.Fatalf("editor preferences = %v", model.Preferences)
	}
	if err := app.Click("General"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("Markdown"); err != nil {
		t.Fatal(err)
	}
	if info, ok := app.AccessByRole(ui.RoleSwitch, "Show sidebar"); ok {
		app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	}
	app.Frame()
	if model.Preferences["mgo.viewMode.default"] != "markdown" || model.Preferences["mgo.sidebar.hidden"] != "on" {
		t.Fatalf("general preferences = %v", model.Preferences)
	}
	if info, ok := app.AccessByRole(ui.RoleMenuButton, "Default navigation view"); ok {
		app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
		if err := app.Click("Outline"); err != nil {
			t.Fatal(err)
		}
	}
	app.Frame()
	if got := model.Preferences["mgo.sidebar.view"]; got != "outline" {
		t.Fatalf("sidebar view = %q", got)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsResetAndNarrowNavigation(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Preferences = map[string]string{"mgo.editor.readingSize": "18"}
	state := nativeui.NewShellState(model)
	var reset []string
	actions := nativeui.Actions{ResetPreferences: func(keys ...string) {
		reset = append(reset, keys...)
		for _, key := range keys {
			delete(model.Preferences, key)
		}
		state.Apply(model)
	}}
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("editor")
	app.Frame()
	if _, ok := app.AccessNamed("Reset Editor to defaults"); !ok {
		t.Fatal("dirty category hides its reset action")
	}
	if err := app.Click("Reset Editor to defaults"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("Reset to defaults"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if len(reset) == 0 || len(model.Preferences) != 0 {
		t.Fatalf("reset keys %v, preferences %v", reset, model.Preferences)
	}
	app.Frame()
	if _, ok := app.AccessNamed("Reset Editor to defaults"); ok {
		t.Fatal("clean category still shows reset")
	}
	uitest.AssertReactiveClean(t, app)

	narrowShell := nativeui.NewShell()
	narrow := ui.NewTester(func() { narrowShell.MountModel(model, nativeui.Actions{}, nativeui.Slots{}) }, 600, 720)
	narrow.Frame()
	narrowShell.OpenSettings("general")
	narrow.Frame()
	if _, ok := narrow.AccessByRole(ui.RoleMenuButton, "Settings category"); !ok {
		t.Fatal("narrow Settings did not collapse its rail to a Select")
	}
	uitest.AssertReactiveClean(t, narrow)
}

func TestSettingsSearchDropsAHeadingWithNoMatchingRows(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Preferences = map[string]string{}
	slots := nativeui.Slots{Settings: []nativeui.SettingsPage{{
		ID: "zephyr", Section: "System", Label: "Zephyr Deck", Icon: portrait.IconKeyboard, Order: 900,
		Keywords: []string{"deck", "motion"},
		Draw: func(q nativeui.SettingsQuery) {
			if !q.Match("Motion speed", "How fast the panel moves") {
				return
			}
			portrait.SettingsCardGroup("Deck", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: "Motion speed", Description: "How fast the panel moves"}, func() {})
			})
		},
	}}}
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, slots) }, 1280, 820)
	app.Frame()
	app.Key(ui.Cmd, ui.KeyComma)
	app.Frame()
	app.Key(0, ui.KeySlash)
	app.Frame()
	app.Type("deck")
	app.Frame()
	if _, ok := app.AccessNamed("Open Zephyr Deck"); ok {
		t.Fatal("search left a page heading over a page with no matching settings")
	}
	if !app.HasText("No settings match “deck”") {
		t.Fatal("search with no matching settings did not say so")
	}
	app.Key(0, ui.KeyEscape)
	app.Frame()
	app.Type("motion")
	app.Frame()
	if _, ok := app.AccessNamed("Open Zephyr Deck"); !ok {
		t.Fatal("search hid the heading of a page whose row matched")
	}
	if !app.HasText("How fast the panel moves") {
		t.Fatal("search did not draw the matching setting")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsSearchEnterOpensFirstDisplayedMatchWithoutPhantomGap(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Preferences = map[string]string{}
	slots := nativeui.Slots{Settings: []nativeui.SettingsPage{{
		ID: "search-papers", Section: "Research", Label: "Search & Papers", Icon: portrait.IconMagnifyingGlass, Order: 110,
		Keywords: []string{"api key", "search"},
		Draw: func(q nativeui.SettingsQuery) {
			if !q.Match("API key", "Saved provider authentication", "key") {
				return
			}
			portrait.SettingsCardGroup("Web search", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: "API key", Description: "Saved provider authentication"}, func() {})
			})
		},
	}}}
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, slots) }, 1280, 820)
	app.Frame()
	app.Key(ui.Cmd, ui.KeyComma)
	app.Frame()
	app.Key(0, ui.KeySlash)
	app.Frame()
	app.Type("key")
	app.Frame()
	if _, ok := app.AccessNamed("Open Shortcuts"); ok {
		t.Fatal("search drew an orphan Shortcuts heading")
	}
	link, ok := app.AccessNamed("Open Search & Papers")
	if !ok {
		t.Fatal("search did not draw the matching Search & Papers heading")
	}
	content, _ := app.AccessNamed("Settings content")
	if delta := link.Bounds.Y - content.Bounds.Y; delta > portrait.Settings.ColumnPadTop+4 {
		t.Fatalf("first matched heading has a phantom gap above it: delta=%v want <= %v", delta, portrait.Settings.ColumnPadTop+4)
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if !app.HasText("API key") || app.HasText("Keyboard shortcuts") {
		t.Fatal("pressing Enter opened a rowless page instead of Search & Papers")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestClosingSettingsWhilePluginSwitchAnimates(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.GenUI = true
	state := nativeui.NewShellState(model)
	actions := nativeui.Actions{SetGenUI: func(on bool) {
		model.GenUI = on
		state.Apply(model)
	}}
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	shell.OpenSettings("plugins")
	app.Frame()
	if err := app.Click("Enable GenUI"); err != nil {
		t.Fatal(err)
	}
	if model.GenUI || !app.FrameRequested() {
		t.Fatal("switch did not start its off animation")
	}
	app.Advance(portrait.Motion.Switch / 4)
	if err := app.Click("Close settings"); err != nil {
		t.Fatal(err)
	}
	app.Advance(portrait.Motion.Enter / 4)
	app.Image()
	app.Advance(portrait.Motion.Enter)
	if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); ok {
		t.Fatal("Settings did not close")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsSelectionLiftsAboveTheRail(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Appearance = portrait.Light
	shell.OpenSettings("general")
	app := ui.NewTester(func() { shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	app.Advance(portrait.Motion.Enter)
	general, ok := app.AccessByRole(ui.RoleTab, "General")
	if !ok || !general.Selected {
		t.Fatalf("General is not the selected category: %+v", general)
	}
	x := int(general.Bounds.X + general.Bounds.W)
	y := int(general.Bounds.Y+general.Bounds.H) + 1
	img := app.Image()
	if shadow, rail := img.RGBAAt(x-36, y), img.RGBAAt(x+7, y); shadow.R >= rail.R {
		t.Fatalf("selected category casts no shadow below its edge: %v on %v", shadow, rail)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsRestoresTheResearchPanel(t *testing.T) {
	for _, probe := range []struct {
		name  string
		width int
	}{{"docked", 1440}, {"drawer", 920}} {
		t.Run(probe.name, func(t *testing.T) {
			shell := nativeui.NewShell()
			model := libraryModel()
			model.Feynman = true
			app := ui.NewTester(func() {
				shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{
					Research: func() { ui.Text("Research content") },
				})
			}, float32(probe.width), 820)
			app.Frame()
			app.Key(ui.Cmd|ui.Alt, ui.Key0)
			if probe.name == "docked" {
				for _, info := range app.AccessAll() {
					if info.Role == ui.RoleSplitter && info.Bounds.X > 720 {
						x, y := info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2
						app.Press(ui.Point{X: x, Y: y}, 0)
						app.MoveTo(ui.Point{X: x - 90, Y: y})
						app.Release(ui.Point{X: x - 90, Y: y})
						break
					}
				}
			}
			before := mustAccess(t, app, ui.RoleComplementary, "Feynman research").Bounds
			if probe.name == "docked" && before.W <= portrait.Shell.ResearchWidth {
				t.Fatalf("test failed to widen the docked panel: %v", before)
			}
			app.Key(ui.Cmd, ui.KeyComma)
			mustAccess(t, app, ui.RoleMain, "Settings")
			if _, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research"); ok {
				t.Fatal("research is still visible in Settings")
			}
			app.Key(0, ui.KeyEscape)
			if after := mustAccess(t, app, ui.RoleComplementary, "Feynman research").Bounds; after != before {
				t.Fatalf("research bounds after returning %v, want %v", after, before)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestDocumentDecisionsDismissAboveSettings(t *testing.T) {
	for _, decision := range []struct {
		kind, title string
	}{{"unsaved_single", "Save changes to “One.md”?"}, {"conflict_decision", "“One.md” changed on disk"}} {
		t.Run(decision.kind, func(t *testing.T) {
			shell := nativeui.NewShell()
			model := libraryModel()
			scene := nativeui.SceneWindow(model.Workspace, model.Navigation, nil, "# Notes", portrait.DefaultSpace, false)
			app := ui.NewTester(func() {
				shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{})
				scene.DrawDialog()
			}, 1280, 820)
			shell.OpenSettings("general")
			app.Frame()
			if !scene.SceneDialog(decision.kind) {
				t.Fatal("scene could not open the document decision")
			}
			app.Frame()
			if !app.HasText(decision.title) {
				t.Fatalf("missing decision %q; visible text: %v", decision.title, app.Texts())
			}
			app.Key(0, ui.KeyEscape)
			app.Advance(portrait.Motion.Enter)
			mustAccess(t, app, ui.RoleMain, "Settings")
			app.Key(0, ui.KeyEscape)
			mustAccess(t, app, ui.RoleMain, "Document")
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestNarrowSettingsSearchHasItsOwnSpaceInsideThePaper(t *testing.T) {
	shell := nativeui.NewShell()
	shell.OpenSettings("general")
	app := ui.NewTester(func() {
		shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 560, 720)
	app.Frame()

	paper := mustAccess(t, app, ui.RoleMain, "Settings").Bounds
	category := mustAccess(t, app, ui.RoleMenuButton, "Settings category").Bounds
	search := mustAccess(t, app, ui.RoleTextField, "Search settings").Bounds
	row := mustAccess(t, app, ui.RoleGroup, "Show sidebar").Bounds
	if paper.Y < 56 || paper.Y > 72 || category.Y+category.H > paper.Y {
		t.Fatalf("category %v should sit on the scenery above the paper %v", category, paper)
	}
	if search.Y < paper.Y+12 || search.X < row.X || search.X+search.W > row.X+row.W {
		t.Fatalf("search %v needs room below the paper edge %v and should align with the content %v", search, paper, row)
	}
	app.Key(0, ui.KeySlash)
	if !app.Focused("Search settings") {
		t.Fatal("slash did not focus search in the narrow paper")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsCategoriesAreAnUngroupedKeyboardList(t *testing.T) {
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Key(ui.Cmd, ui.KeyComma)
	if _, ok := app.AccessNamed("Workspace"); ok {
		t.Fatal("Settings navigation still has a Workspace heading")
	}
	for range 4 {
		if app.Focused("General") {
			break
		}
		app.Key(0, ui.KeyTab)
	}
	if !app.Focused("General") {
		t.Fatal("Tab did not reach the first category")
	}
	app.Key(0, ui.KeyDown)
	if !app.Focused("Appearance") {
		t.Fatal("Down did not move to the next category")
	}
	app.Key(0, ui.KeyEnd)
	if !app.Focused("Diagnostics") {
		t.Fatal("End did not reach Diagnostics at the end of the list")
	}
	app.Key(0, ui.KeyEnter)
	mustAccess(t, app, ui.RoleHeading, "Diagnostics")
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsGeneralFirstCardUsesColumnPadTop(t *testing.T) {
	shell := nativeui.NewShell()
	shell.OpenSettings("general")
	app := ui.NewTester(func() {
		shell.MountModel(libraryModel(), nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	content := mustAccess(t, app, ui.RoleScroll, "Settings content")
	heading, ok := app.AccessByRole(ui.RoleHeading, "Sidebar")
	if !ok {
		t.Fatal("General is missing its first Sidebar heading")
	}
	if got, want := heading.Bounds.Y-content.Bounds.Y, portrait.Settings.ColumnPadTop; got != want {
		t.Fatalf("General first card top offset %v, want ColumnPadTop %v", got, want)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPluginSectionRailAlignsWithTheFirstCard(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Feynman = true
	slots := nativeui.Slots{Settings: []nativeui.SettingsPage{{
		ID: "models", Plugin: "feynman", Label: "Models & Providers", Order: 100,
		Draw: func(q nativeui.SettingsQuery) {
			portrait.SettingsCardGroup("Models", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: "Service tier"}, func() {})
			})
		},
	}}}
	shell.OpenSettings("plugins/feynman/general")
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{}, slots)
	}, 1280, 820)
	app.Frame()
	list := mustAccess(t, app, ui.RoleTabList, "Feynman sections")
	var firstTab ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleTab && info.Bounds.X >= list.Bounds.X && info.Bounds.X+info.Bounds.W <= list.Bounds.X+list.Bounds.W {
			if firstTab.Role == 0 || info.Bounds.Y < firstTab.Bounds.Y {
				firstTab = info
			}
		}
	}
	if firstTab.Role != ui.RoleTab {
		t.Fatal("plugin section rail has no items")
	}
	if got := firstTab.Bounds.Y - list.Bounds.Y; got != portrait.Settings.SubRailPadY {
		t.Fatalf("plugin section rail first item top inset=%v, want SubRailPadY %v", got, portrait.Settings.SubRailPadY)
	}
	if got := firstTab.Bounds.X - list.Bounds.X; got != portrait.Settings.SubRailPadX {
		t.Fatalf("plugin section rail first item left inset=%v, want SubRailPadX %v", got, portrait.Settings.SubRailPadX)
	}
	if _, ok := app.AccessByRole(ui.RoleHeading, "Research panel"); !ok {
		t.Fatal("Feynman General is missing its first card heading")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsPrimaryAndSubRailActiveCapsulesGlideOnPointerClick(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Feynman = true
	slots := nativeui.Slots{Settings: []nativeui.SettingsPage{{
		ID: "models", Plugin: "feynman", Label: "Models & Providers", Order: 100,
		Draw: func(q nativeui.SettingsQuery) {
			portrait.SettingsCardGroup("Models", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: "Service tier"}, func() {})
			})
		},
	}}}
	shell.OpenSettings("general")
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{}, slots)
	}, 1280, 820)
	app.Frame()

	rail := mustAccess(t, app, ui.RoleTabList, "Settings categories").Bounds
	before := pixels(app.Image(), rail)
	if err := app.Click("Plugins"); err != nil {
		t.Fatal(err)
	}
	app.Advance(48 * time.Millisecond)
	mid := pixels(app.Image(), rail)
	app.Advance(time.Second)
	after := pixels(app.Image(), rail)
	if changed(before, mid) == 0 || changed(mid, after) == 0 {
		t.Fatalf("Settings primary rail capsule did not glide: before/mid=%d mid/after=%d", changed(before, mid), changed(mid, after))
	}

	shell.OpenSettings("plugins/feynman/general")
	app.Frame()
	app.Advance(time.Second)
	subRail := mustAccess(t, app, ui.RoleTabList, "Feynman sections").Bounds
	subBefore := pixels(app.Image(), subRail)
	if err := app.Click("Models & Providers"); err != nil {
		t.Fatal(err)
	}
	app.Advance(48 * time.Millisecond)
	subMid := pixels(app.Image(), subRail)
	app.Advance(time.Second)
	subAfter := pixels(app.Image(), subRail)
	if changed(subBefore, subMid) == 0 || changed(subMid, subAfter) == 0 {
		t.Fatalf("Settings plugin sub-rail capsule did not glide: before/mid=%d mid/after=%d", changed(subBefore, subMid), changed(subMid, subAfter))
	}
	uitest.AssertReactiveClean(t, app)
}
