package nativeui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func sidebarSplitWindow(t *testing.T, prefs *preferenceStore, width, height int) (*Window, *ui.Tester) {
	t.Helper()
	w := newTestWindow()
	w.ctx = context.Background()
	w.preferences = prefs
	w.applyShellPreferences()
	w.snapshot = workspace.WorkspaceSnapshot{
		ID: "library", Kind: "folder", Name: "Library", Root: "/library", ActiveID: "doc-09",
		Workspaces: []workspace.WorkspaceSummary{{ID: "library", Root: "/library", Name: "Library", Kind: "folder"}},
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
	app := ui.NewTester(w.View, float32(width), float32(height))
	app.Frame()
	t.Cleanup(func() { uitest.AssertReactiveClean(t, app) })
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
	app.Press(ui.Point{X: x, Y: y}, 0)
	app.MoveTo(ui.Point{X: x, Y: y + deltaY})
	app.Release(ui.Point{X: x, Y: y + deltaY})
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
	if first.shell.docsSplit.Peek() == 0 || first.shell.docsSplit.Peek() == second.shell.docsSplit.Peek() {
		t.Fatalf("windows share a split: first=%v second=%v", first.shell.docsSplit.Peek(), second.shell.docsSplit.Peek())
	}

	_, appC := sidebarSplitWindow(t, store, 1280, 820)
	got := docsListBounds(t, appC)
	if got.H < afterA.H-1 || got.H > afterA.H+1 {
		t.Fatalf("new window documents viewport %v, want saved %v", got.H, afterA.H)
	}
}

func TestResearchWidthResetCommitsOnlyAfterSaving(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "portrait.json")
	w := researchTestWindow(&preferenceStore{dir: dir, values: map[string]string{
		"mgo.plugin.feynman": "on", researchHiddenPreference: "off", researchWidthPreference: "438",
	}})
	w.install(Panels{Research: func() { ui.Text("Research content") }})
	app := ui.NewTester(w.View, 1500, 860)
	width := func() float32 {
		t.Helper()
		app.Frame()
		got, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research")
		if !ok {
			t.Fatal("missing Research panel")
		}
		return got.Bounds.W
	}
	before := width()
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	w.ResetPreferences(researchWidthPreference)
	if got := width(); got != before || w.Preference(researchWidthPreference) != "438" {
		t.Fatalf("failed reset changed panel from %v to %v, saved %q", before, got, w.Preference(researchWidthPreference))
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	w.ResetPreferences(researchWidthPreference)
	if got := width(); before-got != 438-portrait.Shell.ResearchWidth || w.Preference(researchWidthPreference) != "" {
		t.Fatalf("successful reset changed panel from %v to %v, saved %q", before, got, w.Preference(researchWidthPreference))
	}
	uitest.AssertReactiveClean(t, app)
}

func TestReadingWidthResetIsIndependentOfPreviousWindow(t *testing.T) {
	for _, width := range []string{"560", "720"} {
		w, app := sidebarSplitWindow(t, &preferenceStore{values: map[string]string{readingWidthPreference: width}}, 1280, 820)
		app.Frame()
		w.ResetPreferences(readingWidthPreference)
		app.Frame()
		if got := w.EditorTokens().Peek().Column; got != portrait.DefaultReadingWidth {
			t.Errorf("reset from %s produced column %v", width, got)
		}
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
	app.ClickAt(ui.Point{X: x, Y: y})
	app.ClickAt(ui.Point{X: x, Y: y})
	app.Frame()

	_, fresh := sidebarSplitWindow(t, store, 1280, 820)
	if got := docsListBounds(t, fresh); got.H != auto.H {
		t.Fatalf("new window after reset documents viewport %v, want automatic %v", got.H, auto.H)
	}
}
