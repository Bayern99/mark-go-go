package nativeui_test

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCommandBarRestoresEditorFocusOnEscapeDismissAndRun(t *testing.T) {
	for _, close := range []string{"escape", "dismiss", "run"} {
		t.Run(close, func(t *testing.T) {
			model := libraryModel()
			model.Workspace.Documents = model.Workspace.Documents[:1]
			state := nativeui.NewShellState(model)
			shell := nativeui.NewShell()
			var editor ui.Element
			text := ui.NewSignal("")
			created := 0
			actions := nativeui.Actions{
				CommandFocus: func() *ui.Element { return &editor },
				NewDocument:  func() { created++ },
			}
			slots := nativeui.Slots{Document: func() {
				ui.TextInputBase(text).Key("editor").Label("Document source").Ref(&editor)
			}}
			app := ui.NewTester(func() { shell.Mount(state, actions, slots) }, 1000, 720)
			app.Frame()
			if err := app.Click("Document source"); err != nil {
				t.Fatal(err)
			}
			app.Key(ui.Cmd, ui.KeyK)
			if !app.Focused("Search documents, headings and commands") {
				t.Fatal("Command Bar did not focus its query")
			}
			switch close {
			case "escape":
				app.Key(0, ui.KeyEscape)
			case "dismiss":
				app.ClickAt(ui.Point{X: 1, Y: 1})
			case "run":
				app.Type("new doc")
				app.Key(0, ui.KeyEnter)
			}
			app.Frame()
			if !app.Focused("Document source") {
				t.Fatalf("%s did not restore editor focus", close)
			}
			if close == "run" && created != 1 {
				t.Fatalf("running a command created %d documents", created)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestCommandBarRestoresSidebarFilterFocus(t *testing.T) {
	model := libraryModel()
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{Filter: func(query string) {
			model.Search.Query = query
			state.Search.Set(model.Search)
		}}, nativeui.Slots{})
	}, 1000, 720)
	app.Frame()
	if err := app.Click("Filter files"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Filter files and headings"); err != nil {
		t.Fatal(err)
	}
	app.Type("notes")
	app.Key(ui.Cmd, ui.KeyK)
	app.Key(0, ui.KeyEscape)
	app.Frame()
	if !app.Focused("Filter files and headings") {
		t.Fatal("closing Command Bar did not return focus to the sidebar filter")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarDocumentCommandsAndSynonymsUseWindowActions(t *testing.T) {
	for _, tc := range []struct {
		query, option, want string
	}{
		{"save", "Save", "save:a"},
		{"save as", "Save As…", "saveAs:a"},
		{"rename", "Rename…", "rename:a"},
		{"move", "Move…", "move:a"},
		{"revert", "Revert", "revert:a"},
		{"open file", "Open…", "openFiles"},
		{"find", "Find", "find"},
		{"undo", "Undo", "undo"},
		{"colour", "Toggle Dark Mode", "appearance"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			model := libraryModel()
			model.Workspace.Documents = model.Workspace.Documents[:1]
			state := nativeui.NewShellState(model)
			var events []string
			actions := nativeui.Actions{
				OpenFiles: func() { events = append(events, "openFiles") },
				Find:      func() { events = append(events, "find") },
				Undo:      func() { events = append(events, "undo") },
				Save:      func(id string) { events = append(events, "save:"+id) },
				SaveAs:    func(id string) { events = append(events, "saveAs:"+id) },
				Rename:    func(id string) { events = append(events, "rename:"+id) },
				Move:      func(id string) { events = append(events, "move:"+id) },
				Revert:    func(id string) { events = append(events, "revert:"+id) },
				SetAppearance: func(portrait.Appearance) {
					events = append(events, "appearance")
				},
			}
			shell := nativeui.NewShell()
			app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1100, 720)
			app.Frame()
			app.Key(ui.Cmd, ui.KeyK)
			app.Type(tc.query)
			if _, ok := app.AccessByRole(ui.RoleListItem, tc.option); !ok {
				t.Fatalf("query %q has no %q option: %v", tc.query, tc.option, app.Texts())
			}
			app.Key(0, ui.KeyEnter)
			app.Frame()
			if !slices.Contains(events, tc.want) {
				t.Fatalf("query %q ran %v, want %q", tc.query, events, tc.want)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestCommandBarQueriesRunTheSameCommandsAsBeforeDetailRemoval(t *testing.T) {
	for _, tc := range []struct {
		name, query, want string
		setup             func(*nativeui.Model)
		checkPlugin       bool
	}{
		{name: "genui view", query: "genui", want: "mode:genui", setup: func(m *nativeui.Model) { m.GenUI = true }},
		{name: "enable genui", query: "enable", want: "genui:true", setup: func(m *nativeui.Model) { m.Feynman = true }},
		{name: "light appearance", query: "light", want: "appearance:System", setup: func(m *nativeui.Model) { m.Appearance = portrait.Light }},
		{name: "new document phrase", query: "start an untitled document", want: "new"},
		{name: "markdown files phrase", query: "markdown files", want: "openFiles"},
		{name: "find phrase", query: "find in the current document", want: "find"},
		{name: "undo phrase", query: "undo the last edit", want: "undo"},
		{name: "system appearance phrase", query: "follow the system", want: "appearance:System"},
		{name: "space phrase", query: "colours of this workspace", want: "space:" + portrait.Spaces[0].Name},
		{name: "settings center phrase", query: "settings center", want: "settings:general", checkPlugin: true, setup: func(m *nativeui.Model) { m.GenUI = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := libraryModel()
			model.Preferences = map[string]string{}
			if tc.setup != nil {
				tc.setup(&model)
			}
			state := nativeui.NewShellState(model)
			var events []string
			actions := nativeui.Actions{
				SetMode: func(mode string) { events = append(events, "mode:"+mode) },
				SetGenUI: func(on bool) {
					if on {
						events = append(events, "genui:true")
					} else {
						events = append(events, "genui:false")
					}
				},
				SetFeynman:    func(bool) {},
				SetGit:        func(bool) {},
				NewDocument:   func() { events = append(events, "new") },
				OpenFiles:     func() { events = append(events, "openFiles") },
				Find:          func() { events = append(events, "find") },
				Undo:          func() { events = append(events, "undo") },
				SetAppearance: func(appearance portrait.Appearance) { events = append(events, "appearance:"+string(appearance)) },
				SetSpace:      func(space string) { events = append(events, "space:"+space) },
			}
			shell := nativeui.NewShell()
			app := ui.NewTester(func() { shell.Mount(state, actions, genuiSlots()) }, 1100, 720)
			app.Frame()
			app.Key(ui.Cmd, ui.KeyK)
			app.Type(tc.query)
			if tc.checkPlugin {
				if _, ok := app.AccessByRole(ui.RoleListItem, "Settings: GenUI"); !ok {
					t.Fatalf("settings center results omit the plugin page: %v", app.Texts())
				}
			}
			app.Key(0, ui.KeyEnter)
			app.Frame()
			if tc.want == "settings:general" {
				if !app.HasText("Show sidebar") {
					t.Fatalf("settings center did not open General: %v", app.Texts())
				}
				uitest.AssertReactiveClean(t, app)
				return
			}
			if !slices.Contains(events, tc.want) {
				t.Fatalf("query %q ran %v, want %q", tc.query, events, tc.want)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestCommandBarSettingsKeywordOpensSettings(t *testing.T) {
	model := libraryModel()
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1100, 720)
	app.Frame()
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("keyboard")
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); !ok {
		t.Fatal("keyboard synonym did not open Settings")
	}
	uitest.AssertReactiveClean(t, app)
}

func darkestCategoryPixel(t *testing.T, app *ui.Tester, label string) uint32 {
	t.Helper()
	r, ok := app.Find(label)
	if !ok {
		t.Fatalf("category %q is missing", label)
	}
	img := app.Image()
	darkest := uint32(3 * 255)
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			darkest = min(darkest, uint32(r>>8)+uint32(g>>8)+uint32(b>>8))
		}
	}
	return darkest
}

func TestSettingsUnmatchedCategoriesStayReadableAndClickable(t *testing.T) {
	model := libraryModel()
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("editor")
	app.Frame()
	before := darkestCategoryPixel(t, app, "General")
	app.Key(0, ui.KeySlash)
	app.Type("dark")
	app.Frame()
	after := darkestCategoryPixel(t, app, "General")
	if after > before+3 {
		t.Fatalf("unmatched category ink faded from channel sum %v to %v", before, after)
	}
	if err := app.Click("General"); err != nil {
		t.Fatalf("unmatched category is not clickable: %v", err)
	}
	app.Frame()
	if !app.HasText("Show sidebar") {
		t.Fatal("clicking an unmatched category did not open General")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPreferenceFailureAlertRemainsVisibleInsideSettings(t *testing.T) {
	model := libraryModel()
	model.Message = "Could not save preferences"
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("diagnostics")
	app.Frame()
	paper := mustAccess(t, app, ui.RoleMain, "Settings").Bounds
	found := false
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleAlert && info.Name == model.Message && info.Bounds.X >= paper.X && info.Bounds.Y >= paper.Y && info.Bounds.X+info.Bounds.W <= paper.X+paper.W && info.Bounds.Y+info.Bounds.H <= paper.Y+paper.H {
			found = true
		}
	}
	if !found {
		t.Fatal("preference failure is missing from the Settings paper")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsResetAllCancelReturnsFocusToItsTrigger(t *testing.T) {
	model := libraryModel()
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("diagnostics")
	app.Frame()
	reset := mustAccess(t, app, ui.RoleButton, "Reset all settings")
	app.ClickAt(ui.Point{X: reset.Bounds.X + reset.Bounds.W/2, Y: reset.Bounds.Y + reset.Bounds.H/2})
	app.Frame()
	if err := app.Click("Cancel"); err != nil {
		t.Fatalf("%v; visible text: %v", err, app.Texts())
	}
	app.Frame()
	if !app.Focused("Reset all settings") {
		t.Fatal("canceling reset did not return focus to Reset all settings")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsValueChoicesAreRadioGroups(t *testing.T) {
	model := libraryModel()
	model.Preferences = map[string]string{}
	state := nativeui.NewShellState(model)
	actions := nativeui.Actions{
		SetPreference: func(key, value string) {
			model.Preferences[key] = value
			state.Preferences.Set(maps.Clone(model.Preferences))
		},
		SetAppearance: func(appearance portrait.Appearance) {
			model.Appearance = appearance
			state.Appearance.Set(appearance)
		},
	}
	shell := nativeui.NewShell()
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("editor")
	app.Frame()
	if err := app.Click("Wide"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if wide := mustAccess(t, app, ui.RoleRadio, "Wide"); !wide.Checked {
		t.Fatalf("Reading line width radio = %+v", wide)
	}
	shell.OpenSettings("appearance")
	app.Frame()
	if err := app.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if dark := mustAccess(t, app, ui.RoleRadio, "Dark"); !dark.Checked {
		t.Fatal("Appearance is not a selected radio")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestNavigationControlsHavePressedFeedback(t *testing.T) {
	for _, target := range []string{"Search or run a command", "One.md", "Two.md", "Settings", "Show Library"} {
		t.Run(target, func(t *testing.T) {
			model := libraryModel()
			model.Navigation.Entries = []workspace.NavEntry{{ID: "one", Kind: "file", Name: "One.md", Path: "/library/One.md", DocumentID: "a"}}
			state := nativeui.NewShellState(model)
			shell := nativeui.NewShell()
			app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
			app.Frame()
			info, ok := app.AccessNamed(target)
			if target == "One.md" {
				info, ok = app.AccessByRole(ui.RoleTreeItem, target)
			}
			if !ok {
				t.Fatalf("missing %q", target)
			}
			before := pixels(app.Image(), info.Bounds)
			app.Press(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}, 0)
			app.Advance(portrait.Motion.Press + 20*time.Millisecond)
			if changed(before, pixels(app.Image(), info.Bounds)) == 0 {
				t.Fatal("control has no visible pressed feedback")
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestNarrowResearchDrawerHasOneVisibleTitleAndKeepsPanelTools(t *testing.T) {
	model := libraryModel()
	model.Feynman = true
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	slots := nativeui.Slots{Research: func() {
		ui.Row().Style(s.Height(portrait.Shell.PageBar), s.Align(s.Center)).Children(func() {
			ui.Text("Research").Style(
				portrait.Type.UI.Attr(),
				portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink }),
			)
			portrait.SecondaryButton("Workspace conversation history", "Workspace conversation history")
		})
	}}
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, slots) }, 480, 720)
	app.Frame()
	app.Key(ui.Cmd|ui.Alt, ui.Key0)
	app.Advance(time.Second)
	visibleTitles := 0
	for _, text := range app.Texts() {
		if text == "Research" {
			visibleTitles++
		}
	}
	if visibleTitles != 2 {
		t.Fatalf("Research title/label count = %d, want 2: %v", visibleTitles, app.Texts())
	}
	if _, ok := app.AccessNamed("Workspace conversation history"); !ok {
		t.Fatal("narrow drawer removed the research panel's tools")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestGeneratingStatusIsAHollowRingInEarthLightAndDark(t *testing.T) {
	earth, _ := portrait.SpaceNamed("Earth")
	for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
		t.Run(string(appearance), func(t *testing.T) {
			model := libraryModel()
			model.Spaces = map[string]string{"/library": "Earth"}
			model.Appearance = appearance
			model.Workspace.Documents = model.Workspace.Documents[:1]
			model.Workspace.Documents[0].Edited = true
			model.Workspace.Documents[0].Generating = true
			state := nativeui.NewShellState(model)
			shell := nativeui.NewShell()
			app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
			app.Frame()
			generating := documentStatusDot(t, app, "Generating").Bounds
			x, y := int(generating.X+generating.W/2), int(generating.Y+generating.H/2)
			r, g, b, _ := app.Image().At(x, y).RGBA()
			accent := portrait.Resolve(earth, appearance == portrait.Dark).Tones.Accent.Solid
			if uint8(r>>8) == accent.R && uint8(g>>8) == accent.G && uint8(b>>8) == accent.B {
				t.Fatal("Generating is still a solid accent circle")
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestHoveringActiveTabAndFileRowSettlesWithoutPerpetualRedraw(t *testing.T) {
	model := libraryModel()
	model.Navigation.Entries = []workspace.NavEntry{
		{ID: "one", Kind: "file", Name: "One.md", Path: "/library/One.md", DocumentID: "a"},
	}
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	for _, tc := range []struct {
		kind string
		name string
		role ui.AccessRole
	}{
		{"tab", "One.md", ui.RoleTab},
		{"tree", "One.md", ui.RoleTreeItem},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			info := mustAccess(t, app, tc.role, tc.name)
			app.MoveTo(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
			app.Advance(2 * time.Second)
			app.Frame()
			if app.FrameRequested() {
				t.Fatalf("hovering active %s keeps FrameRequested=true after settling", tc.kind)
			}
		})
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsSearchRapidTypeAndEnterOpensDisplayedMatch(t *testing.T) {
	model := libraryModel()
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	slots := nativeui.Slots{
		Settings: []nativeui.SettingsPage{{
			ID: "search", Label: "Search & Papers", Section: "Research",
			Keywords: []string{"web search api key"},
			Draw: func(q nativeui.SettingsQuery) {
				if q.Match("API key", "Provider & API key", "web search api key") {
					portrait.Label("API key")
				}
			},
		}},
	}
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, slots) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("general")
	app.Frame()
	app.Key(0, ui.KeySlash)
	app.Frame()
	app.Type("key")
	app.Key(0, ui.KeyEnter)
	app.Frame()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleHeading, "Search & Papers"); !ok {
		t.Fatalf("rapid Enter did not open matched Search & Papers page; visible texts: %v", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}
