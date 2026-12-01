package nativeui

import (
	"context"
	"fmt"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func sidebarSplitWindow(t *testing.T, prefs *preferenceStore, width, height int) (*Window, *ui.Tester) {
	t.Helper()
	w := &Window{
		ctx:         context.Background(),
		preferences: prefs,
		snapshot: workspace.WorkspaceSnapshot{
			ID: "library", Kind: "folder", Name: "Library", Root: "/library", ActiveID: "doc-09",
			Workspaces: []workspace.WorkspaceSummary{{ID: "library", Root: "/library", Name: "Library", Kind: "folder"}},
		},
	}
	for i := range 10 {
		name := fmt.Sprintf("File %02d.md", i)
		id := fmt.Sprintf("doc-%02d", i)
		w.snapshot.Documents = append(w.snapshot.Documents, workspace.DocumentInfo{
			ID: id, Name: name, Path: "/library/" + name, ViewMode: "preview",
		})
		w.navigation.Entries = append(w.navigation.Entries, workspace.NavEntry{
			ID: name, Kind: "file", Name: name, Path: "/library/" + name, DocumentID: id,
		})
	}
	w.navigation.Root, w.navigation.Total = "/library", 10
	app := ui.NewTester(w.View, width, height)
	app.Frame()
	return w, app
}

func docsListBounds(t *testing.T, app *ui.Tester) ui.Rect {
	t.Helper()
	info, ok := app.AccessByRole(ui.RoleTabList, "Documents")
	if !ok {
		t.Fatal("missing Documents")
	}
	return info.Bounds
}

func docsSplitHandle(t *testing.T, app *ui.Tester) ui.AccessInfo {
	t.Helper()
	list := docsListBounds(t, app)
	var found ui.AccessInfo
	for _, info := range app.AccessAll() {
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

func dragDocsSplit(t *testing.T, app *ui.Tester, deltaY float32) {
	t.Helper()
	div := docsSplitHandle(t, app)
	x := div.Bounds.X + div.Bounds.W/2
	y := div.Bounds.Y + div.Bounds.H/2
	app.Press(x, y)
	app.Move(x, y+deltaY)
	app.Release(x, y+deltaY)
	app.Frame()
}

func TestSidebarSplitPreferenceIsReadByNewWindowsOnly(t *testing.T) {
	dir := t.TempDir()
	store := preferencesFor(dir)
	t.Cleanup(func() { delete(preferenceStores, dir) })

	first, appA := sidebarSplitWindow(t, store, 1280, 820)
	second, appB := sidebarSplitWindow(t, store, 1280, 820)
	beforeA := docsListBounds(t, appA)
	beforeB := docsListBounds(t, appB)
	if beforeA.H != beforeB.H {
		t.Fatalf("new windows started at %v and %v", beforeA.H, beforeB.H)
	}

	dragDocsSplit(t, appA, -3*portrait.Shell.Row)
	afterA := docsListBounds(t, appA)
	if afterA.H >= beforeA.H-portrait.Shell.Row/2 {
		t.Fatalf("first window drag did not shrink documents viewport from %v to %v", beforeA.H, afterA.H)
	}
	if store.values[sidebarSplitPreference] == "" {
		t.Fatal("drag did not write mgo.sidebarSplit")
	}
	appB.Frame()
	afterB := docsListBounds(t, appB)
	if afterB != beforeB {
		t.Fatalf("open second window moved from %v to %v", beforeB, afterB)
	}
	if first.shell.docsSplit == 0 || first.shell.docsSplit == second.shell.docsSplit {
		t.Fatalf("windows share a split: first=%v second=%v", first.shell.docsSplit, second.shell.docsSplit)
	}

	_, appC := sidebarSplitWindow(t, store, 1280, 820)
	got := docsListBounds(t, appC)
	if got.H < afterA.H-1 || got.H > afterA.H+1 {
		t.Fatalf("new window documents viewport %v, want saved %v", got.H, afterA.H)
	}
}

func TestSidebarSplitResetIsSavedForNewWindows(t *testing.T) {
	dir := t.TempDir()
	store := preferencesFor(dir)
	t.Cleanup(func() { delete(preferenceStores, dir) })

	_, app := sidebarSplitWindow(t, store, 1280, 820)
	auto := docsListBounds(t, app)
	dragDocsSplit(t, app, -3*portrait.Shell.Row)
	div := docsSplitHandle(t, app)
	x, y := div.Bounds.X+div.Bounds.W/2, div.Bounds.Y+div.Bounds.H/2
	app.ClickAt(x, y)
	app.ClickAt(x, y)
	app.Frame()

	_, fresh := sidebarSplitWindow(t, store, 1280, 820)
	if got := docsListBounds(t, fresh); got.H != auto.H {
		t.Fatalf("new window after reset documents viewport %v, want automatic %v", got.H, auto.H)
	}
}
