package nativeui_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type sidebarDocumentsFixture struct {
	model nativeui.Model
	app   *ui.Tester
}

func newSidebarDocumentsFixture(t *testing.T, open, files int) *sidebarDocumentsFixture {
	t.Helper()
	f := &sidebarDocumentsFixture{}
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
	var shell nativeui.Shell
	actions := nativeui.Actions{
		Activate: func(id string) { f.model.Workspace.ActiveID = id },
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
		},
	}
	f.app = ui.NewTester(func(c *ui.Context) { shell.Draw(c, f.model, actions, nativeui.Slots{}) }, 1280, 820)
	f.app.Frame()
	return f
}

func (f *sidebarDocumentsFixture) filesY(t *testing.T) float32 {
	t.Helper()
	return mustAccess(t, f.app, ui.RoleTree, "Workspace files").Bounds.Y
}

func (f *sidebarDocumentsFixture) hover(t *testing.T, name string) {
	t.Helper()
	row := mustAccess(t, f.app, ui.RoleTreeItem, name)
	f.app.Move(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
	f.app.Advance(time.Second)
}

func (f *sidebarDocumentsFixture) leaveAndSettle() {
	f.app.Move(1200, 800)
	f.app.Advance(time.Second)
}

func TestOpeningFilesKeepsTheClickedRowAtTheCursor(t *testing.T) {
	for _, tc := range []struct {
		name       string
		open       int
		growth     float32
		targetName string
	}{
		{name: "zero to one", open: 0, growth: 55, targetName: "File 00.md"},
		{name: "one to two", open: 1, growth: 32, targetName: "File 01.md"},
		{name: "above the scroll cap", open: 8, growth: 0, targetName: "File 08.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSidebarDocumentsFixture(t, tc.open, 10)
			f.hover(t, tc.targetName)
			before := mustAccess(t, f.app, ui.RoleTreeItem, tc.targetName).Bounds
			filesBefore := f.filesY(t)
			if err := f.app.Click(tc.targetName); err != nil {
				t.Fatal(err)
			}
			for range 3 {
				f.app.Frame()
				after := mustAccess(t, f.app, ui.RoleTreeItem, tc.targetName).Bounds
				if after.Y != before.Y || f.filesY(t) != filesBefore {
					t.Fatalf("clicked row moved from Y=%v to %v while hovered; files Y=%v, want %v", before.Y, after.Y, f.filesY(t), filesBefore)
				}
			}
			f.leaveAndSettle()
			if got := f.filesY(t) - filesBefore; got != tc.growth {
				t.Fatalf("documents growth after pointer leave = %v, want %v", got, tc.growth)
			}
		})
	}
}

func TestMultiWorkspaceMidListInsertionFreezesTheWholeDocumentSection(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 2, 4)
	var shell nativeui.Shell
	f.app = ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, f.model, nativeui.Actions{OpenPath: func(path string, _ int) {
			doc := workspace.DocumentInfo{ID: "inserted", Name: "File 02.md", Path: path, ViewMode: "preview"}
			docs := append([]workspace.DocumentInfo{}, f.model.Workspace.Documents[:1]...)
			docs = append(docs, doc)
			f.model.Workspace.Documents = append(docs, f.model.Workspace.Documents[1:]...)
			f.model.Workspace.ActiveID = doc.ID
		}}, nativeui.Slots{})
	}, 1280, 820)
	f.app.Frame()
	f.hover(t, "File 02.md")
	before := mustAccess(t, f.app, ui.RoleTreeItem, "File 02.md").Bounds
	filesBefore := f.filesY(t)
	if err := f.app.Click("File 02.md"); err != nil {
		t.Fatal(err)
	}
	after := mustAccess(t, f.app, ui.RoleTreeItem, "File 02.md").Bounds
	if after.Y != before.Y {
		t.Fatalf("mid-list insertion moved the clicked row from Y=%v to %v", before.Y, after.Y)
	}
	f.leaveAndSettle()
	if got := f.filesY(t) - filesBefore; got != 32 {
		t.Fatalf("mid-list insertion settled to a growth of %v, want 32", got)
	}
}

func TestPointerFocusDoesNotKeepDocumentsFrozenAfterPointerLeave(t *testing.T) {
	f := newSidebarDocumentsFixture(t, 1, 3)
	f.hover(t, "File 01.md")
	before := f.filesY(t)
	if err := f.app.Click("File 01.md"); err != nil {
		t.Fatal(err)
	}
	if !f.app.Focused("File 01.md") {
		t.Fatal("pointer click did not leave focus on the file row")
	}
	if got := f.filesY(t); got != before {
		t.Fatalf("files moved while hovered from Y=%v to %v", before, got)
	}
	f.leaveAndSettle()
	if got := f.filesY(t) - before; got != 32 {
		t.Fatalf("pointer leave with focused row grew documents by %v, want 32", got)
	}
}

func TestKeyboardFileFocusFreezesUntilFocusLeaves(t *testing.T) {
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
	f.app.Key(0, ui.KeyEnter)
	f.app.Frame()
	if got := f.filesY(t); got != before {
		t.Fatalf("keyboard open moved files from Y=%v to %v while focused", before, got)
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
	if got := f.filesY(t) - before; got != 32 {
		t.Fatalf("keyboard focus leave grew documents by %v, want an instant 32", got)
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
	newApp := func() (*ui.Tester, *nativeui.Model) {
		m := &nativeui.Model{
			Workspace: workspace.WorkspaceSnapshot{Kind: "folder", Root: "/notes", ActiveID: "a", Documents: []workspace.DocumentInfo{
				{ID: "a", Name: "One.md", Path: "/notes/One.md"}, {ID: "b", Name: "Two.md", Path: "/notes/Two.md"},
			}},
			Navigation: workspace.NavSnapshot{Entries: []workspace.NavEntry{
				{ID: "one", Kind: "file", Name: "One.md", Path: "/notes/One.md", DocumentID: "a"},
				{ID: "two", Kind: "file", Name: "Two.md", Path: "/notes/Two.md", DocumentID: "b"},
			}},
		}
		var shell nativeui.Shell
		app := ui.NewTester(func(c *ui.Context) {
			shell.Draw(c, *m, nativeui.Actions{Activate: func(id string) { m.Workspace.ActiveID = id }}, nativeui.Slots{})
		}, 1280, 820)
		app.Frame()
		return app, m
	}
	t.Run("documents pointer", func(t *testing.T) {
		app, m := newApp()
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
		app, m := newApp()
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		row := mustAccess(t, app, ui.RoleTreeItem, "Two.md")
		app.Move(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
		app.Advance(time.Second)
		app.ClickAt(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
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
		app, m := newApp()
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		if err := app.Click("Search or run a command"); err != nil {
			t.Fatal(err)
		}
		option := mustAccess(t, app, ui.RoleOption, "Two.md")
		app.ClickAt(option.Bounds.X+option.Bounds.W/2, option.Bounds.Y+option.Bounds.H/2)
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
		app, m := newApp()
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		m.Workspace.ActiveID = "b"
		app.Frame()
		landed := pixels(app.Image(), list)
		app.Advance(time.Second)
		if n := changed(landed, pixels(app.Image(), list)); n != 0 {
			t.Fatalf("external activation moved the capsule by %d pixels", n)
		}
	})
}
