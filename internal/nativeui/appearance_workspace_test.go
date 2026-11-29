package nativeui

import (
	"context"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestAppearanceRemembersAndResetsEachWorkspacesSpace(t *testing.T) {
	dir := t.TempDir()
	store := &preferenceStore{dir: dir, values: map[string]string{}, windows: map[*Window]bool{}}
	t.Cleanup(func() {
		delete(preferenceStores, dir)
		portrait.Use(portrait.DefaultSpace, false)
	})
	const first, second = "/field-notes", "/reading"
	snapshot := func(root string) workspace.WorkspaceSnapshot {
		return workspace.WorkspaceSnapshot{ID: root, Root: root, Name: root[1:], Kind: "folder"}
	}
	open := func(prefs *preferenceStore) (*Window, *ui.Tester) {
		window := &Window{ctx: context.Background(), snapshot: snapshot(first), preferences: prefs}
		window.OpenSettings("appearance", true)
		return window, ui.NewTester(window.View, 1280, 820)
	}
	selectSpace := func(app *ui.Tester, space string) {
		t.Helper()
		if err := app.Click("Space: " + space); err != nil {
			t.Fatal(err)
		}
	}
	assertSpace := func(app *ui.Tester, space string) {
		t.Helper()
		app.Frame()
		info, ok := app.AccessByRole(ui.RoleButton, "Space: "+space)
		if !ok || !info.Checked {
			t.Fatalf("workspace gallery has not selected %q: %+v", space, info)
		}
	}

	window, app := open(store)
	selectSpace(app, "Jia Wood")
	window.snapshot = snapshot(second)
	app.Frame()
	selectSpace(app, "Metal–Water")
	window.snapshot = snapshot(first)
	assertSpace(app, "Jia Wood")

	window, app = open(preferencesFor(dir))
	assertSpace(app, "Jia Wood")
	if err := app.Click("Reset Space for this workspace"); err != nil {
		t.Fatal(err)
	}
	assertSpace(app, portrait.ResolveSpace(first, "").Label)
	window.snapshot = snapshot(second)
	assertSpace(app, "Metal–Water")
}
