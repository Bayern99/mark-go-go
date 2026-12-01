package nativeui

import (
	"context"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func layoutSnapshot() workspace.WorkspaceSnapshot {
	return workspace.WorkspaceSnapshot{
		ID: "w", Root: "/library", Name: "Library", Kind: "folder", ActiveID: "a",
		Documents: []workspace.DocumentInfo{{ID: "a", Name: "One.md", Path: "/library/One.md"}},
	}
}

func layoutWindow(prefs *preferenceStore) (*Window, *ui.Tester) {
	window := &Window{ctx: context.Background(), snapshot: layoutSnapshot(), preferences: prefs}
	return window, ui.NewTester(window.View, 1280, 820)
}

func dragLayoutSidebar(t *testing.T, app *ui.Tester, width float32) {
	t.Helper()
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
	y := divider.Bounds.Y + divider.Bounds.H/2
	app.Press(divider.Bounds.X+divider.Bounds.W/2, y)
	app.Move(width, y)
	app.Release(width, y)
	app.Frame()
}

func TestSidebarWidthSavesForNewWindowsAndLeavesOpenWindowsAlone(t *testing.T) {
	dir := t.TempDir()
	store := &preferenceStore{dir: dir, values: map[string]string{}, windows: map[*Window]bool{}}
	t.Cleanup(func() { delete(preferenceStores, dir) })

	_, app := layoutWindow(store)
	app.Frame()
	before := mustLayoutNav(t, app)
	_, other := layoutWindow(store)
	other.Frame()
	keptBefore := mustLayoutNav(t, other)
	dragLayoutSidebar(t, app, 360)
	saved := mustLayoutNav(t, app)
	if saved.W <= before.W+8 {
		t.Fatalf("drag did not widen the sidebar: before %v after %v", before, saved)
	}
	if store.values[sidebarWidthPreference] == "" {
		t.Fatal("dragging the sidebar did not write mgo.sidebarWidth")
	}
	other.Frame()
	kept := mustLayoutNav(t, other)
	if delta := kept.W - keptBefore.W; delta > 2 || delta < -2 {
		t.Fatalf("an already-open window took the saved width: %v want %v", kept, keptBefore)
	}

	_, restored := layoutWindow(store)
	restored.Frame()
	got := mustLayoutNav(t, restored)
	if delta := got.W - saved.W; delta > 2 || delta < -2 {
		t.Fatalf("a new window did not restore the saved sidebar: %v want %v", got, saved)
	}
}

func TestSidebarWidthReturnsAfterTheWindowGrowsAgain(t *testing.T) {
	dir := t.TempDir()
	store := &preferenceStore{dir: dir, values: map[string]string{}, windows: map[*Window]bool{}}
	t.Cleanup(func() { delete(preferenceStores, dir) })

	_, app := layoutWindow(store)
	app.Frame()
	dragLayoutSidebar(t, app, 360)
	chosen := mustLayoutNav(t, app)
	app.SetSize(700, 820)
	app.Frame()
	clamped := mustLayoutNav(t, app)
	if clamped.W >= chosen.W-1 {
		t.Fatalf("narrow window did not constrain the sidebar: chosen %v clamped %v", chosen, clamped)
	}
	app.SetSize(1280, 820)
	app.Frame()
	restored := mustLayoutNav(t, app)
	if delta := restored.W - chosen.W; delta > 2 || delta < -2 {
		t.Fatalf("widening did not restore the chosen sidebar: %v want %v", restored, chosen)
	}
}

func mustLayoutNav(t *testing.T, app *ui.Tester) ui.Rect {
	t.Helper()
	info, ok := app.AccessByRole(ui.RoleNavigation, "Workspace navigation")
	if !ok {
		t.Fatal("missing workspace navigation")
	}
	return info.Bounds
}
