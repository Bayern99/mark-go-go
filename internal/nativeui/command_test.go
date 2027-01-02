package nativeui_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func commandBarOpen(app *ui.Tester) bool {
	_, ok := app.AccessByRole(ui.RoleDialog, "Command Bar")
	return ok
}

func TestCommandFieldAndBothShortcutsOpenTheCommandBar(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(libraryModel())
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	if err := app.Click("Search or run a command"); err != nil {
		t.Fatal(err)
	}
	if !commandBarOpen(app) {
		t.Fatal("the sidebar's command field did not open the command bar")
	}
	if !app.Focused("Search documents, headings and commands") {
		t.Fatal("the command bar opened without the keyboard in its field")
	}
	app.Key(0, ui.KeyEscape)
	if commandBarOpen(app) {
		t.Fatal("Escape left the command bar open")
	}
	for _, key := range []ui.Key{ui.KeyK, ui.KeyT} {
		app.Key(ui.Cmd, key)
		if !commandBarOpen(app) {
			t.Fatalf("Command %v did not open the command bar", key)
		}
		app.Key(ui.Cmd, key)
		if commandBarOpen(app) {
			t.Fatalf("Command %v did not close the open command bar", key)
		}
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarRunsTheResultChosenWithTheArrows(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(libraryModel())
	var modes []string
	var created int
	actions := nativeui.Actions{SetMode: func(mode string) { modes = append(modes, mode) }, NewDocument: func() { created++ }}
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	app.Key(ui.Cmd, ui.KeyK)
	if first := mustAccess(t, app, ui.RoleListItem, "Two.md"); !first.Selected {
		t.Fatal("an empty command bar does not start on the most recent other document")
	}
	if current := mustAccess(t, app, ui.RoleListItem, "One.md"); current.Selected || current.Bounds.Y < mustAccess(t, app, ui.RoleListItem, "Three.md").Bounds.Y {
		t.Fatalf("the current document %+v should follow the other open documents", current.Bounds)
	}
	app.Type("show")
	if _, ok := app.AccessByRole(ui.RoleListItem, "New Document"); ok {
		t.Fatal("results that do not match the query stayed listed")
	}
	if _, ok := app.AccessByRole(ui.RoleListItem, "Show Edit"); ok {
		t.Fatal("current Edit mode stayed listed as Show Edit")
	}
	if !mustAccess(t, app, ui.RoleListItem, "Show Read").Selected {
		t.Fatal("typing did not move the selection to the first match Show Read")
	}
	var options []ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleListItem {
			options = append(options, info)
		}
	}
	if len(options) < 3 {
		t.Fatalf("Show query returned %d options, want at least three", len(options))
	}
	app.Key(0, ui.KeyUp)
	if !mustAccess(t, app, ui.RoleListItem, options[len(options)-1].Name).Selected {
		t.Fatal("Up did not wrap the first result to the last")
	}
	app.Key(0, ui.KeyDown)
	if !mustAccess(t, app, ui.RoleListItem, "Show Read").Selected {
		t.Fatal("Down did not wrap the last result to the first")
	}
	app.Key(0, ui.KeyDown)
	if !mustAccess(t, app, ui.RoleListItem, "Show Source").Selected {
		t.Fatal("Down did not select Show Source")
	}
	app.Key(0, ui.KeyDown)
	if !mustAccess(t, app, ui.RoleListItem, "Show Outline").Selected {
		t.Fatal("Down did not select the next result Show Outline")
	}
	app.Key(0, ui.KeyUp)
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if !slices.Equal(modes, []string{"markdown"}) || commandBarOpen(app) {
		t.Fatalf("Enter ran %v and left the bar open = %v, want Show Source then closed", modes, commandBarOpen(app))
	}
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("new doc")
	if err := app.Click("New Document"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if created != 1 || commandBarOpen(app) {
		t.Fatalf("clicking New Document created %d and left the bar open = %v", created, commandBarOpen(app))
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarViewAliasesAndFocusItem(t *testing.T) {
	shell := nativeui.NewShell()
	m := libraryModel()
	m.Workspace.Documents[0].ViewMode = "read"
	state := nativeui.NewShellState(m)
	var modes []string
	focuses := 0
	actions := nativeui.Actions{
		SetMode:     func(mode string) { modes = append(modes, mode) },
		ToggleFocus: func() { focuses++ },
	}
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	defer app.Close()
	app.Frame()
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("preview")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleListItem, "Show Edit"); !ok {
		t.Fatalf("preview keyword did not find Show Edit: %v", app.Texts())
	}
	if _, ok := app.AccessByRole(ui.RoleListItem, "Show Read"); ok {
		t.Fatal("current Read mode stayed listed as Show Read")
	}
	app.Key(0, ui.KeyEscape)
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("markdown")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleListItem, "Show Source"); !ok {
		t.Fatalf("markdown keyword did not find Show Source: %v", app.Texts())
	}
	app.Key(0, ui.KeyEscape)
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("focus")
	app.Frame()
	if err := app.Click("Toggle Focus Mode"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if focuses != 1 {
		t.Fatalf("Toggle Focus Mode ran %d times, want 1", focuses)
	}
	app.Key(ui.Cmd, ui.KeyK)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleListItem, "Toggle Focus Mode"); !ok {
		t.Fatal("Toggle Focus Mode missing from empty query in Read mode")
	}
	m.Workspace.Documents[0].ViewMode = "markdown"
	state.Workspace.Set(m.Workspace)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleListItem, "Toggle Focus Mode"); ok {
		t.Fatal("Toggle Focus Mode stayed listed in Source mode")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarExportsMarkdownAsHTML(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(libraryModel())
	var formats []string
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{ExportMarkdown: func(format string) { formats = append(formats, format) }}, nativeui.Slots{})
	}, 1280, 820)
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("export html markdown")
	if err := app.Click("Export as HTML…"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(formats, []string{"markdown-html"}) {
		t.Fatalf("export formats = %v", formats)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarExportsMarkdownAsPDF(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(libraryModel())
	var formats []string
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{ExportMarkdown: func(format string) { formats = append(formats, format) }}, nativeui.Slots{})
	}, 1280, 820)
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("export pdf print")
	if err := app.Click("Export as PDF…"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(formats, []string{"markdown-pdf"}) {
		t.Fatalf("export formats = %v", formats)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarExportsPandocFormats(t *testing.T) {
	for _, tc := range []struct{ query, title, format string }{
		{"export docx word", "Export as DOCX…", "markdown-docx"},
		{"export pptx powerpoint", "Export as PPTX…", "markdown-pptx"},
		{"export epub ebook", "Export as EPUB…", "markdown-epub"},
		{"export rtf rich", "Export as RTF…", "markdown-rtf"},
		{"export latex tex", "Export as LaTeX…", "markdown-latex"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			shell := nativeui.NewShell()
			state := nativeui.NewShellState(libraryModel())
			var formats []string
			app := ui.NewTester(func() {
				shell.Mount(state, nativeui.Actions{ExportMarkdown: func(format string) { formats = append(formats, format) }}, nativeui.Slots{})
			}, 1280, 820)
			app.Key(ui.Cmd, ui.KeyK)
			app.Type(tc.query)
			if err := app.Click(tc.title); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(formats, []string{tc.format}) {
				t.Fatalf("export formats = %v", formats)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestCommandBarFilterIsCaseInsensitiveAndIgnoresOuterSpace(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(libraryModel())
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{SetMode: func(string) {}}, nativeui.Slots{})
	}, 1280, 820)
	app.Key(ui.Cmd, ui.KeyK)
	app.Key(0, ui.KeyDown)
	app.Type(" SHOW ")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleListItem, "Show Source"); !ok {
		t.Fatalf("trimmed query has no Show Source result: %v", app.Texts())
	}
	if !mustAccess(t, app, ui.RoleListItem, "Show Read").Selected {
		t.Fatal("case-insensitive, trimmed filtering did not select the first visible result")
	}
	if _, ok := app.AccessByRole(ui.RoleListItem, "New Document"); ok {
		t.Fatal("a command that does not match the filter stayed listed")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarEmptyResultStaysOpenAndEnterDoesNothing(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(libraryModel())
	created := 0
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{NewDocument: func() { created++ }}, nativeui.Slots{})
	}, 1280, 820)
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("no-such-document-or-command")
	if !commandBarOpen(app) || !app.HasText("No matching documents or commands") {
		t.Fatalf("empty Command Bar closed or omitted its empty state: %v", app.Texts())
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if !commandBarOpen(app) || created != 0 {
		t.Fatalf("empty Enter closed the bar = %v or ran %d commands", !commandBarOpen(app), created)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarNavigationResultsMoveTheSidebar(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Sections = []workspace.Section{{Heading: "Principles", Level: 2, Start: 40}}
	state := nativeui.NewShellState(model)
	var revealed []int
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{Reveal: func(offset int) { revealed = append(revealed, offset) }}, nativeui.Slots{})
	}, 1280, 820)
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("hide sidebar")
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if _, ok := app.AccessNamed("Workspace files"); ok {
		t.Fatal("Hide Sidebar left the sidebar docked")
	}
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("show outline")
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleRow, "Principles"); !ok {
		t.Fatal("Show Outline did not bring back the sidebar on the document outline")
	}
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("princ")
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if !slices.Equal(revealed, []int{40}) {
		t.Fatalf("choosing a heading revealed %v, want offset 40", revealed)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarSearchesTheWorkspaceAndGivesTheSidebarItsFilterBack(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	state := nativeui.NewShellState(model)
	var filters []string
	type opened struct {
		path   string
		offset int
	}
	var opens []opened
	actions := nativeui.Actions{
		Filter: func(query string) {
			filters = append(filters, query)
			model.Search = workspace.NavSearchResult{Root: "/library", Query: query}
			if query == "road" {
				model.Search.Hits = []workspace.NavSearchHit{{Path: "/library/Plans/Roadmap.md", Name: "Roadmap.md", Headings: []workspace.HeadingHit{{Text: "Road ahead", Offset: 12, Level: 2}}}}
			}
			state.Search.Set(model.Search)
		},
		OpenPath: func(path string, offset int) { opens = append(opens, opened{path, offset}) },
	}
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	if err := app.Click("Filter files"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Filter files and headings"); err != nil {
		t.Fatal(err)
	}
	app.Type("one")
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("road")
	app.Frame()
	if filters[len(filters)-1] != "road" {
		t.Fatalf("the command bar searched %v, want road last", filters)
	}
	file := mustAccess(t, app, ui.RoleListItem, "Roadmap.md")
	if file.Description != "Plans" {
		t.Errorf("file result says %q, want its folder Plans", file.Description)
	}
	if err := app.Click("Road ahead"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if len(opens) != 1 || opens[0] != (opened{"/library/Plans/Roadmap.md", 12}) {
		t.Fatalf("choosing a heading opened %v, want Roadmap.md at offset 12", opens)
	}
	if filters[len(filters)-1] != "one" {
		t.Fatalf("closing the command bar left the workspace filter at %q, want the sidebar's own %q", filters[len(filters)-1], "one")
	}
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("road")
	app.Key(ui.Cmd, ui.KeyA)
	app.Key(0, ui.KeyBackspace)
	if filters[len(filters)-1] != "one" {
		t.Errorf("clearing the command query left filter %q", filters[len(filters)-1])
	}
	app.Key(0, ui.KeyEscape)
	if commandBarOpen(app) || filters[len(filters)-1] != "one" {
		t.Fatalf("Escape left the bar open = %v with the filter at %q", commandBarOpen(app), filters[len(filters)-1])
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandSelectionSurvivesLateSearchResults(t *testing.T) {
	for _, tc := range []struct {
		name string
		move bool
		want string
	}{
		{"first", false, "/library/first.md"},
		{"moved", true, "/library/second.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := nativeui.NewShell()
			model := libraryModel()
			state := nativeui.NewShellState(model)
			var opened string
			actions := nativeui.Actions{
				Filter: func(query string) {
					model.Search = workspace.NavSearchResult{Root: "/library", Query: query, Hits: []workspace.NavSearchHit{
						{Path: "/library/first.md", Name: "needle first"},
						{Path: "/library/second.md", Name: "needle second"},
					}}
					state.Search.Set(model.Search)
				},
				OpenPath: func(path string, _ int) { opened = path },
			}
			app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
			app.Key(ui.Cmd, ui.KeyK)
			app.Type("needle")
			app.Frame()
			if tc.move {
				app.Key(0, ui.KeyDown)
			}
			model.Search.Hits = slices.Insert(model.Search.Hits, 0, workspace.NavSearchHit{Path: "/library/early.md", Name: "needle earlier"})
			state.Search.Set(model.Search)
			app.Frame()
			app.Key(0, ui.KeyEnter)
			if opened != tc.want {
				t.Fatalf("Enter opened %q after results changed", opened)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestPageBarCarriesPathStateAndViewsInOneRow(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Workspace.Documents[0].Edited = true
	model.Crumbs = []workspace.Crumb{{Name: "Library", Path: "/library"}, {Name: "One.md", Path: "/library/One.md", IsFile: true}}
	state := nativeui.NewShellState(model)
	var revealed []string
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{RevealPath: func(path string) { revealed = append(revealed, path) }}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	page := mustAccess(t, app, ui.RoleMain, "Document").Bounds
	row := func(info ui.AccessInfo) bool {
		return info.Bounds.Y >= page.Y && info.Bounds.Y+info.Bounds.H <= page.Y+40
	}
	for _, target := range []struct {
		role ui.AccessRole
		name string
	}{{ui.RoleButton, "Reveal Library"}, {ui.RoleStatus, "Edited"}, {ui.RoleTab, "Edit"}, {ui.RoleTab, "Source"}} {
		if info := mustAccess(t, app, target.role, target.name); !row(info) {
			t.Errorf("%s at %v is outside the page bar at the top of %v", target.name, info.Bounds, page)
		}
	}
	if app.HasText("/library/One.md") || app.HasText("Saved") || slices.ContainsFunc(app.Texts(), func(text string) bool { return len(text) > 1 && text[0] == 'v' && text[1] >= '0' && text[1] <= '9' }) {
		t.Errorf("the page still draws a status bar: %v", app.Texts())
	}
	if err := app.Click("Reveal Library"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(revealed, []string{"/library"}) {
		t.Fatalf("the folder crumb revealed %v", revealed)
	}
	uitest.AssertReactiveClean(t, app)
}

func commandOverflowModel() nativeui.Model {
	model := libraryModel()
	for _, name := range []string{
		"Alpha.md", "Bravo.md", "Charlie.md", "Delta.md", "Echo.md", "Foxtrot.md",
		"Golf.md", "Hotel.md", "India.md", "Juliet.md", "Kilo.md", "Lima.md",
	} {
		model.Workspace.Documents = append(model.Workspace.Documents, workspace.DocumentInfo{
			ID: name, Name: name, Path: "/library/" + name, ViewMode: "preview",
		})
	}
	return model
}

func TestCommandBarResultsFitWholeRows(t *testing.T) {
	t.Run("initial open", func(t *testing.T) {
		model := commandOverflowModel()
		app, _ := openCommandBar(t, &model, nativeui.Actions{}, 1280, 820)
		assertCommandResultsAtTop(t, app)
		assertCommandResultsWholeRows(t, app, 820)
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("query change folder", func(t *testing.T) {
		model := commandOverflowModel()
		var state *nativeui.ShellState
		app, st := openCommandBar(t, &model, nativeui.Actions{Filter: func(query string) {
			model.Search.Query = query
			if state != nil {
				state.Search.Set(model.Search)
			}
		}}, 1280, 820)
		state = st
		scrollCommandResults(t, app)
		app.Type("md")
		app.Frame()
		assertCommandResultsAtTop(t, app)
		assertCommandResultsWholeRows(t, app, 820)
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("query change non-folder", func(t *testing.T) {
		model := commandOverflowModel()
		model.Workspace.Kind = "file"
		app, _ := openCommandBar(t, &model, nativeui.Actions{}, 1280, 820)
		scrollCommandResults(t, app)
		app.Type("md")
		app.Frame()
		assertCommandResultsAtTop(t, app)
		assertCommandResultsWholeRows(t, app, 820)
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("scrolled to bottom", func(t *testing.T) {
		model := commandOverflowModel()
		app, _ := openCommandBar(t, &model, nativeui.Actions{}, 1280, 820)
		scrollCommandResults(t, app)
		assertCommandResultsWholeRows(t, app, 820)
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("keyboard movement", func(t *testing.T) {
		model := commandOverflowModel()
		app, _ := openCommandBar(t, &model, nativeui.Actions{}, 1280, 820)
		for range 20 {
			app.Key(0, ui.KeyDown)
		}
		app.Frame()
		assertCommandResultsWholeRows(t, app, 820)
		assertSelectedCommandRowFullyVisible(t, app)
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("short-window resize", func(t *testing.T) {
		model := commandOverflowModel()
		app, _ := openCommandBar(t, &model, nativeui.Actions{}, 1280, 820)
		assertCommandResultsWholeRows(t, app, 820)
		app.Resize(1280, 360)
		app.Frame()
		assertCommandResultsWholeRows(t, app, 360)
		uitest.AssertReactiveClean(t, app)
	})
}

func TestLongCommandResultsKeepTheirPlaceAndOpenTheRightHeading(t *testing.T) {
	model := libraryModel()
	for i := 1; i <= 1000; i++ {
		model.Sections = append(model.Sections, workspace.Section{Heading: fmt.Sprintf("试奏 %d", i), Level: 2, Start: 7 * i})
	}
	var revealed []int
	app, _ := openCommandBar(t, &model, nativeui.Actions{Reveal: func(offset int) {
		revealed = append(revealed, offset)
	}}, 1280, 820)
	app.Type("试奏")
	check := func(n int) {
		t.Helper()
		item := mustAccess(t, app, ui.RoleListItem, fmt.Sprintf("试奏 %d", n))
		if !item.Selected || item.Offscreen || item.PosInSet != n || item.SetSize != 1000 {
			t.Fatalf("selection at %d = %+v", n, item)
		}
		assertSelectedCommandRowFullyVisible(t, app)
		assertCommandResultsWholeRows(t, app, 820)
	}
	check(1)
	app.Key(0, ui.KeyUp)
	check(1000)
	app.Key(0, ui.KeyDown)
	check(1)
	app.Key(0, ui.KeyUp)
	app.Key(0, ui.KeyEnter)
	if !slices.Equal(revealed, []int{7000}) || commandBarOpen(app) {
		t.Fatalf("Enter at the last heading revealed %v", revealed)
	}
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("试奏")
	check(1)
	viewport := commandResultsViewport(t, app).Bounds
	app.Scroll(ui.Point{X: viewport.X + 100, Y: viewport.Y + 70}, 0, 12000)
	rows := visibleCommandRows(app, viewport)
	if len(rows) == 0 || rows[0].PosInSet < 300 {
		t.Fatalf("jump through the results left rows %v", rows)
	}
	app.Type(" 95")
	assertCommandResultsAtTop(t, app)
	if err := app.Click("试奏 953"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(revealed, []int{7000, 7 * 953}) || commandBarOpen(app) {
		t.Fatalf("click after filtering revealed %v", revealed)
	}
	uitest.AssertReactiveClean(t, app)
}

func openCommandBar(t *testing.T, model *nativeui.Model, actions nativeui.Actions, width, height int) (*ui.Tester, *nativeui.ShellState) {
	t.Helper()
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(*model)
	app := ui.NewTester(func() {
		shell.Mount(state, actions, nativeui.Slots{})
	}, float32(width), float32(height))
	app.Key(ui.Cmd, ui.KeyK)
	if !commandBarOpen(app) {
		t.Fatal("command bar did not open")
	}
	return app, state
}

func commandResultsViewport(t *testing.T, app *ui.Tester) ui.AccessInfo {
	t.Helper()
	return mustAccess(t, app, ui.RoleList, "Results")
}

func visibleCommandRows(app *ui.Tester, viewport ui.Rect) []ui.AccessInfo {
	rowsTop := viewport.Y + 7
	var rows []ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role != ui.RoleListItem {
			continue
		}
		top, bottom := info.Bounds.Y, info.Bounds.Y+info.Bounds.H
		overlap := min(bottom, viewport.Y+viewport.H) - max(top, rowsTop)
		if overlap < 2 {
			continue
		}
		rows = append(rows, info)
	}
	return rows
}

func assertCommandResultsWholeRows(t *testing.T, app *ui.Tester, windowHeight int) {
	t.Helper()
	viewport := commandResultsViewport(t, app)
	var total int
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleListItem {
			total++
		}
	}
	top := portrait.Shell.CommandDialogTop(float32(windowHeight))
	wantH := portrait.Shell.CommandResultsMaxHeight(top, float32(windowHeight))
	if total > int(portrait.Shell.ResultRows) && viewport.Bounds.H != wantH {
		t.Errorf("results viewport height %v, want filled max %v", viewport.Bounds.H, wantH)
	}
	rows := visibleCommandRows(app, viewport.Bounds)
	if len(rows) == 0 {
		t.Fatal("command bar has no visible result rows")
	}
	for _, row := range rows {
		if row.Bounds.H != portrait.Shell.CommandRow {
			t.Errorf("command row %q height %v, want %v", row.Name, row.Bounds.H, portrait.Shell.CommandRow)
		}
		if row.Bounds.Y < viewport.Bounds.Y-0.5 || row.Bounds.Y+row.Bounds.H > viewport.Bounds.Y+viewport.Bounds.H+0.5 {
			t.Errorf("clipped command row %q: row=%v viewport=%v", row.Name, row.Bounds, viewport.Bounds)
		}
	}
}

func assertCommandResultsAtTop(t *testing.T, app *ui.Tester) {
	t.Helper()
	viewport := commandResultsViewport(t, app)
	rows := visibleCommandRows(app, viewport.Bounds)
	if len(rows) == 0 {
		t.Fatal("command bar has no visible result rows")
	}
	first := rows[0]
	for _, row := range rows[1:] {
		if row.Bounds.Y < first.Bounds.Y {
			first = row
		}
	}
	wantY := viewport.Bounds.Y + 7
	if first.Bounds.Y < wantY-0.5 || first.Bounds.Y > wantY+0.5 {
		t.Errorf("first visible row %q at y=%v, want viewport top chrome y=%v", first.Name, first.Bounds.Y, wantY)
	}
}

func assertSelectedCommandRowFullyVisible(t *testing.T, app *ui.Tester) {
	t.Helper()
	viewport := commandResultsViewport(t, app)
	var selected ui.AccessInfo
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleListItem && info.Selected {
			selected = info
			break
		}
	}
	if selected.Role != ui.RoleListItem {
		t.Fatal("no selected command row")
	}
	if selected.Bounds.Y < viewport.Bounds.Y-0.5 || selected.Bounds.Y+selected.Bounds.H > viewport.Bounds.Y+viewport.Bounds.H+0.5 {
		t.Errorf("selected row %q is clipped: row=%v viewport=%v", selected.Name, selected.Bounds, viewport.Bounds)
	}
}

func scrollCommandResults(t *testing.T, app *ui.Tester) {
	t.Helper()
	viewport := commandResultsViewport(t, app)
	app.Scroll(ui.Point{X: viewport.Bounds.X + viewport.Bounds.W/2, Y: viewport.Bounds.Y + viewport.Bounds.H/2}, 0, 4000)
	app.Frame()
}

func TestCommandBarKeyboardScrollsByWholeRowsOnlyWhenNeeded(t *testing.T) {
	model := commandOverflowModel()
	app, _ := openCommandBar(t, &model, nativeui.Actions{}, 1280, 820)
	viewport := commandResultsViewport(t, app)
	snapshot := func() map[string]float32 {
		rows := map[string]float32{}
		for _, row := range visibleCommandRows(app, viewport.Bounds) {
			rows[row.Name] = row.Bounds.Y
		}
		return rows
	}
	for range 12 {
		app.Key(0, ui.KeyDown)
	}
	app.Frame()
	assertCommandResultsWholeRows(t, app, 820)
	rows := visibleCommandRows(app, viewport.Bounds)
	if len(rows) < 2 || rows[1].PosInSet != rows[0].PosInSet+1 {
		t.Fatal("need two consecutive visible rows before KeyUp")
	}
	stride := rows[1].Bounds.Y - rows[0].Bounds.Y
	if stride <= 0 {
		t.Fatalf("consecutive rows have invalid stride %v", stride)
	}
	before := snapshot()
	app.Key(0, ui.KeyUp)
	app.Frame()
	after := snapshot()
	if len(after) != len(before) {
		t.Fatalf("one KeyUp changed the visible rows from %d to %d", len(before), len(after))
	}
	for name, y := range before {
		if after[name] != y {
			t.Errorf("row %q moved from y=%v to y=%v on a KeyUp that should not scroll", name, y, after[name])
		}
	}
	assertCommandResultsWholeRows(t, app, 820)
	for range 8 {
		app.Key(0, ui.KeyUp)
	}
	app.Frame()
	scrolled := snapshot()
	var shared int
	for name, y := range scrolled {
		if _, ok := before[name]; ok {
			shared++
			if shift := y - before[name]; shift < stride-0.5 || shift > stride+0.5 {
				t.Errorf("row %q shifted by %v scrolling up, want one whole row stride %v", name, shift, stride)
			}
		}
	}
	if shared == 0 {
		t.Error("scrolling up past the top visible row did not move any row")
	}
	assertCommandResultsWholeRows(t, app, 820)
	assertSelectedCommandRowFullyVisible(t, app)
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarUpdateActionFollowsOptionalHook(t *testing.T) {
	model := libraryModel()
	app, _ := openCommandBar(t, &model, nativeui.Actions{}, 1280, 820)
	app.Type("update")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleListItem, "Check for Updates…"); ok {
		t.Fatal("command bar listed Check for Updates… without an update hook")
	}
	app.Close()

	called := 0
	label := ""
	actions := nativeui.Actions{
		CheckForUpdates:    func() { called++ },
		UpdateCommandLabel: func() string { return label },
	}
	app, _ = openCommandBar(t, &model, actions, 1280, 820)
	app.Type("update")
	app.Frame()
	if !mustAccess(t, app, ui.RoleListItem, "Check for Updates…").Selected {
		t.Fatal("command bar did not select default Check for Updates… label")
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if called != 1 || commandBarOpen(app) {
		t.Fatalf("Check for Updates… called=%d open=%v", called, commandBarOpen(app))
	}
	app.Close()

	label = "Restart to Update…"
	app, _ = openCommandBar(t, &model, actions, 1280, 820)
	app.Type("restart")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleListItem, "Restart to Update…"); !ok {
		t.Fatal("command bar did not reflect dynamic UpdateCommandLabel")
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if called != 2 {
		t.Fatalf("Restart to Update… called=%d, want 2", called)
	}
	uitest.AssertReactiveClean(t, app)
}
