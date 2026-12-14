package nativeui_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type sidebarDocumentsFixture struct {
	model nativeui.Model
	state *nativeui.ShellState
	app   *ui.Tester
	shell *nativeui.Shell
}

func newSidebarDocumentsFixture(t *testing.T, open, files int) *sidebarDocumentsFixture {
	return newSidebarDocumentsFixtureAt(t, open, files, 1280, 820, ui.Preferences{})
}

func newSidebarDocumentsFixtureAt(t *testing.T, open, files, width, height int, prefs ui.Preferences) *sidebarDocumentsFixture {
	t.Helper()
	f := &sidebarDocumentsFixture{shell: nativeui.NewShell()}
	f.model = fileModel(nil)
	f.model.Workspace.Workspaces = []workspace.WorkspaceSummary{
		{ID: "library", Root: "/library", Name: "Library", Kind: "folder"},
		{ID: "lab", Root: "/lab", Name: "Lab", Kind: "folder"},
	}
	for i := range files {
		name := fmt.Sprintf("File %02d.md", i)
		f.model.Navigation.Entries = append(f.model.Navigation.Entries, workspace.NavEntry{
			ID: name, Kind: "file", Name: name, Path: "/library/" + name,
		})
	}
	f.model.Navigation.Total = files
	for i := range open {
		id := fmt.Sprintf("doc-%02d", i)
		f.model.Workspace.Documents = append(f.model.Workspace.Documents, workspace.DocumentInfo{
			ID: id, Name: fmt.Sprintf("File %02d.md", i), Path: fmt.Sprintf("/library/File %02d.md", i), ViewMode: "preview",
		})
		f.model.Navigation.Entries[i].DocumentID = id
		f.model.Workspace.ActiveID = id
	}
	f.state = nativeui.NewShellState(f.model)
	actions := nativeui.Actions{
		Activate: func(id string) {
			f.model.Workspace.ActiveID = id
			f.state.Apply(f.model)
		},
		OpenPath: func(path string, _ int) {
			id := "opened:" + path
			doc := workspace.DocumentInfo{ID: id, Name: path[len("/library/"):], Path: path, ViewMode: "preview"}
			f.model.Workspace.Documents = append(f.model.Workspace.Documents, doc)
			for i := range f.model.Navigation.Entries {
				if f.model.Navigation.Entries[i].Path == path {
					f.model.Navigation.Entries[i].DocumentID = id
				}
			}
			f.model.Workspace.ActiveID = id
			f.state.Apply(f.model)
		},
		CloseDocument: func(id string) {
			var docs []workspace.DocumentInfo
			for _, doc := range f.model.Workspace.Documents {
				if doc.ID != id {
					docs = append(docs, doc)
				}
			}
			f.model.Workspace.Documents = docs
			if f.model.Workspace.ActiveID == id && len(docs) > 0 {
				f.model.Workspace.ActiveID = docs[len(docs)-1].ID
			}
			f.state.Apply(f.model)
		},
	}
	f.app = ui.NewTesterWith(func() { f.shell.Mount(f.state, actions, nativeui.Slots{}) }, float32(width), float32(height), ui.TesterOptions{Preferences: prefs})
	f.app.Frame()
	t.Cleanup(func() {
		if f.app != nil {
			uitest.AssertReactiveClean(t, f.app)
		}
	})
	return f
}

func (f *sidebarDocumentsFixture) filesY(t *testing.T) float32 {
	t.Helper()
	return mustAccess(t, f.app, ui.RoleTree, "Workspace files").Bounds.Y
}

func (f *sidebarDocumentsFixture) docsList(t *testing.T) ui.Rect {
	t.Helper()
	return mustAccess(t, f.app, ui.RoleTabList, "Documents").Bounds
}

func (f *sidebarDocumentsFixture) assertStableDivider(t *testing.T, filesY float32, list ui.Rect) {
	t.Helper()
	gotList := f.docsList(t)
	if gotList != list {
		t.Fatalf("documents viewport moved from %v to %v", list, gotList)
	}
	if got := f.filesY(t); got != filesY {
		t.Fatalf("files divider moved from Y=%v to %v", filesY, got)
	}
}

func (f *sidebarDocumentsFixture) assertCompleteVisibleTabs(t *testing.T) {
	t.Helper()
	list := f.docsList(t)
	row := portrait.Shell.Row
	rows := int((list.H + 0.5) / row)
	want := float32(rows) * row
	if rows < 1 || list.H < want-1 || list.H > want+1 {
		t.Fatalf("documents viewport height %v is not complete rows", list.H)
	}
	var visible []ui.AccessInfo
	for _, info := range f.app.AccessAll() {
		if info.Role != ui.RoleTab {
			continue
		}
		b := info.Bounds
		if info.Name == "Files" || info.Name == "Outline" {
			continue
		}
		if info.Offscreen || b.H < row-0.5 || b.Y < list.Y-0.5 || b.Y+b.H > list.Y+list.H+0.5 {
			continue
		}
		visible = append(visible, info)
	}
	if len(visible) < 1 {
		t.Fatal("no complete document tabs in the viewport")
	}
	target := visible[len(visible)-1]
	f.app.MoveTo(ui.Point{X: target.Bounds.X + target.Bounds.W/2, Y: target.Bounds.Y + target.Bounds.H/2})
	f.app.Advance(time.Second)
	close, ok := f.app.AccessByRole(ui.RoleButton, "Close "+target.Name)
	if !ok {
		t.Fatalf("missing close button for visible tab %q", target.Name)
	}
	cb := close.Bounds
	if close.Offscreen || cb.H < portrait.Sizes.Compact-1 || cb.Y < list.Y-0.5 || cb.Y+cb.H > list.Y+list.H+0.5 {
		t.Fatalf("close button for %q %v is outside documents viewport %v", target.Name, cb, list)
	}
}

func (f *sidebarDocumentsFixture) hover(t *testing.T, name string) {
	t.Helper()
	row := f.revealFile(t, name)
	f.app.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	f.app.Advance(time.Second)
}

func (f *sidebarDocumentsFixture) revealFile(t *testing.T, name string) ui.Rect {
	t.Helper()
	for range 16 {
		tree := mustAccess(t, f.app, ui.RoleTree, "Workspace files")
		row := mustAccess(t, f.app, ui.RoleTreeItem, name)
		b, box := row.Bounds, tree.Bounds
		if !row.Offscreen && b.Y >= box.Y-0.5 && b.Y+b.H <= box.Y+box.H+0.5 {
			return b
		}
		step := portrait.Shell.Row
		if b.Y <= box.Y+0.5 {
			step = -step
		}
		f.app.Scroll(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, 0, step)
		f.app.Frame()
	}
	t.Fatalf("%s stayed outside the files tree", name)
	return ui.Rect{}
}

func (f *sidebarDocumentsFixture) clickFile(t *testing.T, name string) {
	t.Helper()
	row := f.revealFile(t, name)
	f.app.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	f.app.Advance(time.Second)
	f.app.ClickAt(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	f.app.Frame()
}

func (f *sidebarDocumentsFixture) leaveAndSettle() {
	f.app.MoveTo(ui.Point{X: 1200, Y: 800})
	f.app.Advance(time.Second)
}

func (f *sidebarDocumentsFixture) docsSplitter(t *testing.T) ui.AccessInfo {
	t.Helper()
	list := f.docsList(t)
	var found ui.AccessInfo
	for _, info := range f.app.AccessAll() {
		if info.Role != ui.RoleSplitter || info.Bounds.W <= info.Bounds.H {
			continue
		}
		if info.Bounds.Y >= list.Y-1 && info.Bounds.Y <= list.Y+list.H+24 {
			return info
		}
		found = info
	}
	if found.Bounds.W == 0 {
		t.Fatal("documents splitter is missing")
	}
	return found
}

func (f *sidebarDocumentsFixture) dragDocsSplit(t *testing.T, deltaY float32) {
	t.Helper()
	div := f.docsSplitter(t)
	x := div.Bounds.X + div.Bounds.W/2
	y := div.Bounds.Y + div.Bounds.H/2
	f.app.Press(ui.Point{X: x, Y: y}, 0)
	f.app.MoveTo(ui.Point{X: x, Y: y + deltaY})
	f.app.Release(ui.Point{X: x, Y: y + deltaY})
	f.app.Frame()
}

func (f *sidebarDocumentsFixture) focusDocsSplit(t *testing.T) {
	t.Helper()
	div := f.docsSplitter(t)
	f.app.ClickAt(ui.Point{X: div.Bounds.X + div.Bounds.W/2, Y: div.Bounds.Y + div.Bounds.H/2})
	f.app.Frame()
	for range 40 {
		if f.docsSplitter(t).Focused {
			return
		}
		f.app.Key(0, ui.KeyTab)
	}
	t.Fatal("could not focus the documents splitter")
}

func TestOpeningFilesKeepsTheDividerAndClickedRowStill(t *testing.T) {
	for _, tc := range []struct {
		name       string
		open       int
		files      int
		targetName string
		width      int
		height     int
		prefs      ui.Preferences
		dark       bool
	}{
		{name: "four to five", open: 4, files: 12, targetName: "File 04.md", width: 1280, height: 820},
		{name: "nine to ten", open: 9, files: 12, targetName: "File 09.md", width: 1280, height: 820},
		{name: "short window", open: 4, files: 12, targetName: "File 04.md", width: 900, height: 500},
		{name: "reduce motion", open: 4, files: 12, targetName: "File 04.md", width: 1280, height: 820, prefs: ui.Preferences{ReduceMotion: true}},
		{name: "dark", open: 4, files: 12, targetName: "File 04.md", width: 1280, height: 820, dark: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSidebarDocumentsFixtureAt(t, tc.open, tc.files, tc.width, tc.height, tc.prefs)
			if tc.dark {
				f.model.Appearance = portrait.Dark
				f.state.Apply(f.model)
				f.app.Frame()
			}
			f.hover(t, tc.targetName)
			before := mustAccess(t, f.app, ui.RoleTreeItem, tc.targetName).Bounds
			filesBefore := f.filesY(t)
			listBefore := f.docsList(t)
			scrollBefore := f.shell.DocumentsScrollY()
			opened := len(f.model.Workspace.Documents)
			f.clickFile(t, tc.targetName)
			if len(f.model.Workspace.Documents) != opened+1 {
				t.Fatalf("open documents = %d, want %d", len(f.model.Workspace.Documents), opened+1)
			}
			for range 3 {
				f.app.Frame()
				after := mustAccess(t, f.app, ui.RoleTreeItem, tc.targetName).Bounds
				if after.Y != before.Y {
					t.Fatalf("clicked row moved from Y=%v to %v while hovered", before.Y, after.Y)
				}
				f.assertStableDivider(t, filesBefore, listBefore)
			}
			if f.shell.DocumentsScrollY() != scrollBefore {
				t.Fatalf("files click changed documents ScrollState.Y from %v to %v", scrollBefore, f.shell.DocumentsScrollY())
			}
			f.leaveAndSettle()
			f.assertStableDivider(t, filesBefore, listBefore)
			f.assertCompleteVisibleTabs(t)
		})
	}
}

func TestNarrowDrawerOpeningAFileKeepsTheDocumentsViewport(t *testing.T) {
	f := newSidebarDocumentsFixtureAt(t, 4, 12, 480, 360, ui.Preferences{})
	if err := f.app.Click("Show navigation"); err != nil {
		t.Fatal(err)
	}
	f.app.Advance(time.Second)
	listBefore := f.docsList(t)
	f.assertCompleteVisibleTabs(t)
	if mustAccess(t, f.app, ui.RoleTree, "Workspace files").Bounds.H < portrait.Sizes.Regular {
		t.Fatalf("files tree is too short in the drawer: %v", mustAccess(t, f.app, ui.RoleTree, "Workspace files").Bounds)
	}
	opened := len(f.model.Workspace.Documents)
	f.clickFile(t, "File 04.md")
	if len(f.model.Workspace.Documents) != opened+1 {
		t.Fatalf("open documents = %d, want %d", len(f.model.Workspace.Documents), opened+1)
	}
	if err := f.app.Click("Show navigation"); err != nil {
		t.Fatal(err)
	}
	f.app.Advance(time.Second)
	got := f.docsList(t)
	if got.H < listBefore.H-1 || got.H > listBefore.H+1 {
		t.Fatalf("documents viewport height changed from %v to %v after opening a file", listBefore.H, got.H)
	}
	f.assertCompleteVisibleTabs(t)
}

func TestMultiWorkspaceMidListInsertionKeepsTheDocumentsViewport(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 2, 4)
	f.shell = nativeui.NewShell()
	f.state = nativeui.NewShellState(f.model)
	f.app = ui.NewTester(func() {
		f.shell.Mount(f.state, nativeui.Actions{OpenPath: func(path string, _ int) {
			doc := workspace.DocumentInfo{ID: "inserted", Name: "File 02.md", Path: path, ViewMode: "preview"}
			docs := append([]workspace.DocumentInfo{}, f.model.Workspace.Documents[:1]...)
			docs = append(docs, doc)
			f.model.Workspace.Documents = append(docs, f.model.Workspace.Documents[1:]...)
			f.model.Workspace.ActiveID = doc.ID
			f.state.Apply(f.model)
		}}, nativeui.Slots{})
	}, 1280, 820)
	f.app.Frame()
	f.hover(t, "File 02.md")
	before := mustAccess(t, f.app, ui.RoleTreeItem, "File 02.md").Bounds
	filesBefore := f.filesY(t)
	listBefore := f.docsList(t)
	if err := f.app.Click("File 02.md"); err != nil {
		t.Fatal(err)
	}
	after := mustAccess(t, f.app, ui.RoleTreeItem, "File 02.md").Bounds
	if after.Y != before.Y {
		t.Fatalf("mid-list insertion moved the clicked row from Y=%v to %v", before.Y, after.Y)
	}
	f.leaveAndSettle()
	f.assertStableDivider(t, filesBefore, listBefore)
}

func TestPointerLeaveAfterFileClickDoesNotGrowDocuments(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 1, 3)
	f.hover(t, "File 01.md")
	before := f.filesY(t)
	listBefore := f.docsList(t)
	if err := f.app.Click("File 01.md"); err != nil {
		t.Fatal(err)
	}
	if !f.app.Focused("File 01.md") {
		t.Fatal("pointer click did not leave focus on the file row")
	}
	f.assertStableDivider(t, before, listBefore)
	f.leaveAndSettle()
	f.assertStableDivider(t, before, listBefore)
}

func TestKeyboardFileEnterKeepsTheDocumentsViewport(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 1, 3)
	for range 20 {
		if row := mustAccess(t, f.app, ui.RoleTreeItem, "File 00.md"); row.Focused {
			break
		}
		f.app.Key(0, ui.KeyTab)
	}
	if !mustAccess(t, f.app, ui.RoleTreeItem, "File 00.md").Focused {
		t.Fatal("Tab never reached the workspace tree")
	}
	f.app.Key(0, ui.KeyDown)
	if !f.app.Focused("File 01.md") {
		t.Fatal("Down did not focus File 01.md")
	}
	f.app.Frame()
	before := f.filesY(t)
	listBefore := f.docsList(t)
	scrollBefore := f.shell.DocumentsScrollY()
	f.app.Key(0, ui.KeyEnter)
	f.app.Frame()
	f.assertStableDivider(t, before, listBefore)
	if f.shell.DocumentsScrollY() != scrollBefore {
		t.Fatalf("files Enter changed documents ScrollState.Y from %v to %v", scrollBefore, f.shell.DocumentsScrollY())
	}
	for range 12 {
		if f.app.Focused("Search or run a command") {
			break
		}
		f.app.Key(ui.Shift, ui.KeyTab)
	}
	if !f.app.Focused("Search or run a command") {
		t.Fatal("Shift Tab did not move focus out of files")
	}
	f.assertStableDivider(t, before, listBefore)
}

func TestFilesActivationKeepsDocumentsScrollY(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 10, 12)
	list := f.docsList(t)
	if f.shell.DocumentsScrollY() == 0 {
		f.app.Scroll(ui.Point{X: list.X + list.W/2, Y: list.Y + list.H/2}, 0, 400)
		f.app.Frame()
	}
	scrollBefore := f.shell.DocumentsScrollY()
	if scrollBefore == 0 {
		t.Fatal("documents list did not scroll before switching from Files")
	}
	filesBefore := f.filesY(t)
	listBefore := f.docsList(t)
	for _, name := range []string{"File 00.md", "File 09.md", "File 00.md"} {
		row := mustAccess(t, f.app, ui.RoleTreeItem, name)
		f.app.MoveTo(ui.Point{X: row.Bounds.X + row.Bounds.W/2, Y: row.Bounds.Y + row.Bounds.H/2})
		f.app.Advance(time.Second)
		f.app.ClickAt(ui.Point{X: row.Bounds.X + row.Bounds.W/2, Y: row.Bounds.Y + row.Bounds.H/2})
		f.app.Frame()
		if f.shell.DocumentsScrollY() != scrollBefore {
			t.Fatalf("files click on %s changed documents ScrollState.Y from %v to %v", name, scrollBefore, f.shell.DocumentsScrollY())
		}
		f.assertStableDivider(t, filesBefore, listBefore)
	}
	f.app.Scroll(ui.Point{X: listBefore.X + listBefore.W/2, Y: listBefore.Y + listBefore.H/2}, 0, 4000)
	f.app.Frame()
	last := mustAccess(t, f.app, ui.RoleTab, "File 09.md")
	if last.Offscreen || last.Bounds.Y < listBefore.Y || last.Bounds.Y+last.Bounds.H > listBefore.Y+listBefore.H {
		t.Fatalf("scrolled documents list still clips File 09.md %v in %v", last.Bounds, listBefore)
	}
	f.app.MoveTo(ui.Point{X: last.Bounds.X + last.Bounds.W/2, Y: last.Bounds.Y + last.Bounds.H/2})
	f.app.Advance(time.Second)
	close := mustAccess(t, f.app, ui.RoleButton, "Close File 09.md")
	if close.Offscreen || close.Bounds.Y < listBefore.Y || close.Bounds.Y+close.Bounds.H > listBefore.Y+listBefore.H {
		t.Fatalf("close button %v is outside documents viewport %v", close.Bounds, listBefore)
	}
}

func TestCommandAndCycleRevealHiddenDocumentTabs(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 10, 12)
	list := f.docsList(t)
	hidden := mustAccess(t, f.app, ui.RoleTab, "File 00.md")
	if !hidden.Offscreen && hidden.Bounds.Y >= list.Y && hidden.Bounds.Y+hidden.Bounds.H <= list.Y+list.H {
		t.Fatalf("File 00.md is already in the viewport %v at %v", list, hidden.Bounds)
	}
	scrollBefore := f.shell.DocumentsScrollY()
	if err := f.app.Click("Search or run a command"); err != nil {
		t.Fatal(err)
	}
	f.app.Type("File 00")
	f.app.Key(0, ui.KeyEnter)
	f.app.Frame()
	if f.model.Workspace.ActiveID != "doc-00" {
		t.Fatalf("command bar did not activate File 00.md, active=%s", f.model.Workspace.ActiveID)
	}
	list = f.docsList(t)
	shown := mustAccess(t, f.app, ui.RoleTab, "File 00.md")
	if shown.Offscreen || shown.Bounds.Y < list.Y || shown.Bounds.Y+shown.Bounds.H > list.Y+list.H {
		t.Fatalf("command reveal left File 00.md %v outside %v", shown.Bounds, list)
	}
	if f.shell.DocumentsScrollY() == scrollBefore {
		t.Fatal("command reveal did not change documents ScrollState.Y")
	}
	f.app.Key(ui.Ctrl, ui.KeyTab)
	f.app.Frame()
	if f.model.Workspace.ActiveID != "doc-09" {
		t.Fatalf("Control Tab did not return to File 09.md, active=%s", f.model.Workspace.ActiveID)
	}
	list = f.docsList(t)
	last := mustAccess(t, f.app, ui.RoleTab, "File 09.md")
	if last.Offscreen || last.Bounds.Y < list.Y || last.Bounds.Y+last.Bounds.H > list.Y+list.H {
		t.Fatalf("Control Tab reveal left File 09.md %v outside %v", last.Bounds, list)
	}
}

func TestDocumentsKeyboardNavigationRevealsTheTargetTab(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 10, 12)
	for range 20 {
		if tab := mustAccess(t, f.app, ui.RoleTab, "File 09.md"); tab.Focused {
			break
		}
		f.app.Key(0, ui.KeyTab)
	}
	if !mustAccess(t, f.app, ui.RoleTab, "File 09.md").Focused {
		t.Fatal("Tab never reached the active document tab")
	}
	f.app.Key(0, ui.KeyHome)
	f.app.Frame()
	if f.model.Workspace.ActiveID != "doc-00" {
		t.Fatalf("Home did not activate File 00.md, active=%s", f.model.Workspace.ActiveID)
	}
	list := f.docsList(t)
	first := mustAccess(t, f.app, ui.RoleTab, "File 00.md")
	if first.Offscreen || first.Bounds.Y < list.Y || first.Bounds.Y+first.Bounds.H > list.Y+list.H {
		t.Fatalf("keyboard Home left File 00.md %v outside %v", first.Bounds, list)
	}
}

func TestCancelledTabPressDoesNotRevealTheNextExternalActivation(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 10, 12)
	before := f.shell.DocumentsScrollY()
	tab := mustAccess(t, f.app, ui.RoleTab, "File 08.md").Bounds
	f.app.Press(ui.Point{X: tab.X + tab.W/2, Y: tab.Y + tab.H/2}, 0)
	f.app.CancelPress()
	f.app.Frame()
	if f.model.Workspace.ActiveID != "doc-09" {
		t.Fatal("cancelled tab press activated a document")
	}
	f.model.Workspace.ActiveID = "doc-00"
	f.state.Apply(f.model)
	f.app.Frame()
	f.app.Frame()
	if got := f.shell.DocumentsScrollY(); got != before {
		t.Fatalf("cancelled tab press scrolled the document list from %v to %v", before, got)
	}
}

func TestExternalActivationKeepsDocumentsScrollY(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 10, 12)
	scrollBefore := f.shell.DocumentsScrollY()
	filesBefore := f.filesY(t)
	listBefore := f.docsList(t)
	f.model.Workspace.ActiveID = "doc-00"
	f.state.Apply(f.model)
	f.app.Frame()
	if f.shell.DocumentsScrollY() != scrollBefore {
		t.Fatalf("external activation changed documents ScrollState.Y from %v to %v", scrollBefore, f.shell.DocumentsScrollY())
	}
	f.assertStableDivider(t, filesBefore, listBefore)
	hidden := mustAccess(t, f.app, ui.RoleTab, "File 00.md")
	if !hidden.Offscreen && hidden.Bounds.Y >= listBefore.Y && hidden.Bounds.Y+hidden.Bounds.H <= listBefore.Y+listBefore.H {
		t.Fatalf("external activation revealed File 00.md at %v inside %v", hidden.Bounds, listBefore)
	}
}

func TestActiveDocumentHasOnePrimaryCapsuleAcrossNavigation(t *testing.T) {
	for _, filtered := range []bool{false, true} {
		t.Run(fmt.Sprintf("filtered=%v", filtered), func(t *testing.T) {
			f := newSidebarDocumentsFixture(t, 1, 2)
			if filtered {
				f.model.Search = workspace.NavSearchResult{Query: "file", Hits: []workspace.NavSearchHit{{
					Path: "/library/File 00.md", Name: "File 00.md", DocumentID: "doc-00",
				}}}
				f.state.Apply(f.model)
				if err := f.app.Click("Filter files"); err != nil {
					t.Fatal(err)
				}
				f.app.Type("file")
			}
			tab := mustAccess(t, f.app, ui.RoleTab, "File 00.md")
			row := mustAccess(t, f.app, ui.RoleTreeItem, "File 00.md")
			if !tab.Selected || !row.Selected {
				t.Fatalf("document tab selected=%v, file echo selected=%v", tab.Selected, row.Selected)
			}
			if !navRowHasPaper(f.app, tab.Bounds) {
				t.Fatal("open document lost its primary paper capsule")
			}
			if navRowHasPaper(f.app, row.Bounds) {
				t.Fatal("file echo rendered a second paper capsule")
			}
		})
	}
}

func TestFilterHitsWithNoDocumentIdentityAreNotSelected(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 0, 2)
	f.model.Search = workspace.NavSearchResult{Query: "file", Hits: []workspace.NavSearchHit{
		{Path: "/library/File 00.md", Name: "File 00.md"},
		{Path: "/library/File 01.md", Name: "File 01.md"},
	}}
	f.state.Apply(f.model)
	if err := f.app.Click("Filter files"); err != nil {
		t.Fatal(err)
	}
	f.app.Type("file")
	for _, name := range []string{"File 00.md", "File 01.md"} {
		if row := mustAccess(t, f.app, ui.RoleTreeItem, name); row.Selected {
			t.Errorf("%s has an empty DocumentID but is selected with no active document", name)
		}
	}
}

func navRowHasPaper(app *ui.Tester, bounds ui.Rect) bool {
	img := app.Image()
	for y := int(bounds.Y); y < int(bounds.Y+bounds.H); y++ {
		for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if uint8(r>>8) >= 252 && uint8(g>>8) >= 252 && uint8(b>>8) >= 252 {
				return true
			}
		}
	}
	return false
}

func TestDocumentCapsuleSlidesOnlyForDocumentPointerActivation(t *testing.T) {
	newApp := func(t *testing.T) (*ui.Tester, *nativeui.Model, *nativeui.ShellState) {
		m := &nativeui.Model{
			Workspace: workspace.WorkspaceSnapshot{Kind: "folder", Root: "/notes", ActiveID: "a", Documents: []workspace.DocumentInfo{
				{ID: "a", Name: "One.md", Path: "/notes/One.md"}, {ID: "b", Name: "Two.md", Path: "/notes/Two.md"},
			}},
			Navigation: workspace.NavSnapshot{Entries: []workspace.NavEntry{
				{ID: "one", Kind: "file", Name: "One.md", Path: "/notes/One.md", DocumentID: "a"},
				{ID: "two", Kind: "file", Name: "Two.md", Path: "/notes/Two.md", DocumentID: "b"},
			}},
		}
		state := nativeui.NewShellState(*m)
		shell := nativeui.NewShell()
		app := ui.NewTester(func() {
			shell.Mount(state, nativeui.Actions{Activate: func(id string) {
				m.Workspace.ActiveID = id
				state.Apply(*m)
			}}, nativeui.Slots{})
		}, 1280, 820)
		app.Frame()
		t.Cleanup(func() { uitest.AssertReactiveClean(t, app) })
		return app, m, state
	}
	t.Run("documents pointer", func(t *testing.T) {
		app, m, _ := newApp(t)
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		before := pixels(app.Image(), list)
		if err := app.Click("Two.md"); err != nil {
			t.Fatal(err)
		}
		if m.Workspace.ActiveID != "b" {
			t.Fatal("document pointer click did not activate Two.md")
		}
		app.Advance(portrait.Motion.Switch / 3)
		mid := pixels(app.Image(), list)
		app.Advance(time.Second)
		after := pixels(app.Image(), list)
		if changed(before, mid) == 0 || changed(mid, after) == 0 {
			t.Fatalf("document pointer activation did not slide its capsule: before/mid=%d mid/after=%d", changed(before, mid), changed(mid, after))
		}
	})
	t.Run("files pointer", func(t *testing.T) {
		app, m, _ := newApp(t)
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		row := mustAccess(t, app, ui.RoleTreeItem, "Two.md")
		app.MoveTo(ui.Point{X: row.Bounds.X + row.Bounds.W/2, Y: row.Bounds.Y + row.Bounds.H/2})
		app.Advance(time.Second)
		app.ClickAt(ui.Point{X: row.Bounds.X + row.Bounds.W/2, Y: row.Bounds.Y + row.Bounds.H/2})
		if m.Workspace.ActiveID != "b" {
			t.Fatal("file pointer click did not activate Two.md")
		}
		landed := pixels(app.Image(), list)
		app.Advance(time.Second)
		if n := changed(landed, pixels(app.Image(), list)); n != 0 {
			t.Fatalf("file activation moved the document capsule by %d pixels", n)
		}
	})
	t.Run("command pointer", func(t *testing.T) {
		app, m, _ := newApp(t)
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		if err := app.Click("Search or run a command"); err != nil {
			t.Fatal(err)
		}
		option := mustAccess(t, app, ui.RoleListItem, "Two.md")
		app.ClickAt(ui.Point{X: option.Bounds.X + option.Bounds.W/2, Y: option.Bounds.Y + option.Bounds.H/2})
		if m.Workspace.ActiveID != "b" {
			t.Fatal("command pointer click did not activate Two.md")
		}
		landed := pixels(app.Image(), list)
		app.Advance(time.Second)
		if n := changed(landed, pixels(app.Image(), list)); n != 0 {
			t.Fatalf("command activation moved the document capsule by %d pixels", n)
		}
	})
	t.Run("external update", func(t *testing.T) {
		app, m, state := newApp(t)
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		m.Workspace.ActiveID = "b"
		state.Apply(*m)
		app.Frame()
		landed := pixels(app.Image(), list)
		app.Advance(time.Second)
		if n := changed(landed, pixels(app.Image(), list)); n != 0 {
			t.Fatalf("external activation moved the capsule by %d pixels", n)
		}
	})
}

func (f *sidebarDocumentsFixture) assertTabVisible(t *testing.T, name, how string) {
	t.Helper()
	list := f.docsList(t)
	tab := mustAccess(t, f.app, ui.RoleTab, name)
	if tab.Offscreen || tab.Bounds.Y < list.Y || tab.Bounds.Y+tab.Bounds.H > list.Y+list.H {
		t.Fatalf("%s left %s %v outside %v", how, name, tab.Bounds, list)
	}
}

func TestCommandOnTheHiddenCurrentDocumentRevealsItsTab(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 10, 12)
	if err := f.app.Click("File 00.md"); err != nil {
		t.Fatal(err)
	}
	f.leaveAndSettle()
	if f.model.Workspace.ActiveID != "doc-00" {
		t.Fatalf("Files did not activate File 00.md, active=%s", f.model.Workspace.ActiveID)
	}
	list := f.docsList(t)
	if hidden := mustAccess(t, f.app, ui.RoleTab, "File 00.md"); !hidden.Offscreen && hidden.Bounds.Y >= list.Y && hidden.Bounds.Y+hidden.Bounds.H <= list.Y+list.H {
		t.Fatalf("File 00.md is already in the viewport %v at %v", list, hidden.Bounds)
	}
	if err := f.app.Click("Search or run a command"); err != nil {
		t.Fatal(err)
	}
	f.app.Type("File 00")
	f.app.Key(0, ui.KeyEnter)
	f.app.Frame()
	f.app.Frame()
	f.assertTabVisible(t, "File 00.md", "command bar on the current document")
}

func TestCrossWorkspaceCommandAndCycleRevealTheTargetTab(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 1, 1)
	f.model.Workspace.Documents = nil
	for i := range 12 {
		root := "/library"
		if i == 0 {
			root = "/lab"
		}
		f.model.Workspace.Documents = append(f.model.Workspace.Documents, workspace.DocumentInfo{
			WorkspaceRoot: root, ID: fmt.Sprintf("doc-%02d", i), Name: fmt.Sprintf("File %02d.md", i),
			Path: fmt.Sprintf("%s/File %02d.md", root, i), ViewMode: "preview",
		})
	}
	f.model.Workspace.ActiveID = "doc-11"
	f.state = nativeui.NewShellState(f.model)
	activate := func(id string) {
		for _, d := range f.model.Workspace.Documents {
			if d.ID == id {
				f.model.Workspace.ActiveID, f.model.Workspace.Root, f.model.Navigation.Root = id, d.WorkspaceRoot, d.WorkspaceRoot
			}
		}
		f.state.Apply(f.model)
	}
	f.shell = nativeui.NewShell()
	f.app = ui.NewTester(func() {
		f.shell.Mount(f.state, nativeui.Actions{Activate: activate}, nativeui.Slots{})
	}, 1280, 820)
	f.app.Frame()
	if err := f.app.Click("Search or run a command"); err != nil {
		t.Fatal(err)
	}
	f.app.Type("File 00")
	f.app.Key(0, ui.KeyEnter)
	f.app.Frame()
	f.app.Frame()
	if f.model.Workspace.Root != "/lab" {
		t.Fatalf("command bar did not switch to the other workspace, root=%s", f.model.Workspace.Root)
	}
	f.assertTabVisible(t, "File 00.md", "cross-workspace command bar")
	f.app.Key(ui.Ctrl, ui.KeyTab)
	f.app.Frame()
	f.app.Frame()
	if f.model.Workspace.ActiveID != "doc-11" || f.model.Workspace.Root != "/library" {
		t.Fatalf("Control Tab did not return to File 11.md in Library, active=%s root=%s", f.model.Workspace.ActiveID, f.model.Workspace.Root)
	}
	f.assertTabVisible(t, "File 11.md", "cross-workspace Control Tab")
}

func TestDocumentsSplitDragKeyboardAndReset(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 10, 12)
	before := f.docsList(t)
	filesBefore := f.filesY(t)
	f.assertCompleteVisibleTabs(t)
	f.dragDocsSplit(t, -3*portrait.Shell.Row)
	shrunk := f.docsList(t)
	if shrunk.H >= before.H-portrait.Shell.Row/2 {
		t.Fatalf("drag did not shrink documents viewport from %v to %v", before.H, shrunk.H)
	}
	if got := f.filesY(t); got >= filesBefore {
		t.Fatalf("files divider did not follow the drag: before Y=%v after %v", filesBefore, got)
	}
	if f.shell.DocumentsSplit() == 0 {
		t.Fatal("drag did not store a documents split")
	}
	f.assertCompleteVisibleTabs(t)
	if shrunk != f.docsList(t) {
		t.Fatalf("documents viewport moved after drag from %v to %v", shrunk, f.docsList(t))
	}

	f.focusDocsSplit(t)
	for range 12 {
		f.app.Key(0, ui.KeyDown)
	}
	f.app.Frame()
	grown := f.docsList(t)
	if grown.H <= shrunk.H+portrait.Shell.Row/2 {
		t.Fatalf("keyboard did not grow documents viewport from %v to %v", shrunk.H, grown.H)
	}
	f.assertCompleteVisibleTabs(t)

	div := f.docsSplitter(t)
	x, y := div.Bounds.X+div.Bounds.W/2, div.Bounds.Y+div.Bounds.H/2
	f.app.ClickAt(ui.Point{X: x, Y: y})
	f.app.ClickAt(ui.Point{X: x, Y: y})
	f.app.Frame()
	reset := f.docsList(t)
	if reset.H < before.H-1 || reset.H > before.H+1 {
		t.Fatalf("double-click reset documents viewport to %v, want %v", reset.H, before.H)
	}
	if got := f.filesY(t); got < filesBefore-1 || got > filesBefore+1 {
		t.Fatalf("double-click reset files divider to Y=%v, want %v", got, filesBefore)
	}
	f.assertCompleteVisibleTabs(t)
}

func TestDocumentsSplitShortWindowRestoresTheChosenHeight(t *testing.T) {
	f := newSidebarDocumentsFixtureAt(t, 10, 12, 1280, 820, ui.Preferences{})
	before := f.docsList(t)
	f.dragDocsSplit(t, 5*portrait.Shell.Row)
	chosen := f.docsList(t)
	if chosen.H <= before.H+portrait.Shell.Row/2 {
		t.Fatalf("drag did not grow documents viewport from %v to %v", before.H, chosen.H)
	}
	preferred := f.shell.DocumentsSplit()
	if preferred == 0 {
		t.Fatal("drag did not store a documents split")
	}
	filesBefore := f.filesY(t)
	gap := filesBefore - (chosen.Y + chosen.H)
	f.app.Resize(1280, 500)
	short := f.docsList(t)
	if short.H >= chosen.H-1 {
		t.Fatalf("short window did not constrain documents viewport from %v to %v", chosen.H, short.H)
	}
	if got := f.filesY(t) - (short.Y + short.H); got < gap-1 || got > gap+1 {
		t.Fatalf("short window left %v between the documents list and Files, want %v", got, gap)
	}
	if row := mustAccess(t, f.app, ui.RoleTreeItem, "File 00.md").Bounds; row.Y+row.H > 500 {
		t.Fatalf("short window left no complete Files row: File 00.md at %v", row)
	}
	if f.shell.DocumentsSplit() != preferred {
		t.Fatalf("short window changed stored split from %v to %v", preferred, f.shell.DocumentsSplit())
	}
	f.assertCompleteVisibleTabs(t)
	f.app.Resize(1280, 820)
	restored := f.docsList(t)
	if restored.H < chosen.H-1 || restored.H > chosen.H+1 {
		t.Fatalf("restored documents viewport %v, want chosen %v", restored.H, chosen.H)
	}
	if got := f.filesY(t); got < filesBefore-1 || got > filesBefore+1 {
		t.Fatalf("restored files divider Y=%v, want %v", got, filesBefore)
	}
	if f.shell.DocumentsSplit() != preferred {
		t.Fatalf("restored split %v, want %v", f.shell.DocumentsSplit(), preferred)
	}
	f.assertCompleteVisibleTabs(t)
}

func TestDocumentsSplitResetInAShortWindowReturnsToAutomaticCapacity(t *testing.T) {
	f := newSidebarDocumentsFixtureAt(t, 10, 12, 1280, 820, ui.Preferences{})
	auto := f.docsList(t)
	f.dragDocsSplit(t, 5*portrait.Shell.Row)
	f.app.Resize(1280, 500)
	f.app.Frame()
	div := f.docsSplitter(t)
	x, y := div.Bounds.X+div.Bounds.W/2, div.Bounds.Y+div.Bounds.H/2
	f.app.ClickAt(ui.Point{X: x, Y: y})
	f.app.ClickAt(ui.Point{X: x, Y: y})
	f.app.Frame()
	if got := f.shell.DocumentsSplit(); got != 0 {
		t.Fatalf("reset stored split %v, want automatic capacity", got)
	}
	f.app.Resize(1280, 820)
	if got := f.docsList(t); got.H != auto.H {
		t.Fatalf("after reset and enlarge documents viewport %v, want automatic %v", got.H, auto.H)
	}
}
