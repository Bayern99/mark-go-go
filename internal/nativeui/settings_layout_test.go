package nativeui

import (
	"context"
	"testing"
	"time"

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
	window := newTestWindow()
	window.ctx = context.Background()
	window.snapshot = layoutSnapshot()
	window.preferences = prefs
	window.applyShellPreferences()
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
	app.Press(ui.Point{X: divider.Bounds.X + divider.Bounds.W/2, Y: y}, 0)
	app.MoveTo(ui.Point{X: width, Y: y})
	app.Release(ui.Point{X: width, Y: y})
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
	app.Resize(700, 820)
	app.Frame()
	clamped := mustLayoutNav(t, app)
	if clamped.W >= chosen.W-1 {
		t.Fatalf("narrow window did not constrain the sidebar: chosen %v clamped %v", chosen, clamped)
	}
	app.Resize(1280, 820)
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

func TestDividerDragsSaveOnlyTheFinalSize(t *testing.T) {
	for _, split := range []struct {
		name, key string
		dx, dy    float32
	}{
		{"sidebar", sidebarWidthPreference, 10, 0},
		{"research", researchWidthPreference, -10, 0},
		{"documents", sidebarSplitPreference, 0, -10},
	} {
		for _, end := range []string{"release", "outside", "cancel", "blur", "removed"} {
			t.Run(split.name+"/"+end, func(t *testing.T) {
				store := &preferenceStore{dir: t.TempDir(), values: map[string]string{"mgo.plugin.feynman": "on", researchHiddenPreference: "off"}, windows: map[*Window]bool{}}
				w, app := sidebarSplitWindow(t, store, 1440, 820)
				divider := func(app *ui.Tester) ui.Rect {
					t.Helper()
					for _, info := range app.AccessAll() {
						if info.Role != ui.RoleSplitter {
							continue
						}
						r := info.Bounds
						if split.dy != 0 && r.W > r.H || split.dx > 0 && r.H > r.W && r.X < 720 || split.dx < 0 && r.H > r.W && r.X > 720 {
							return r
						}
					}
					t.Fatal("missing divider")
					return ui.Rect{}
				}
				div := divider(app)
				x, y := div.X+div.W/2, div.Y+div.H/2
				app.Press(ui.Point{X: x, Y: y}, 0)
				for range 8 {
					x, y = x+split.dx, y+split.dy
					app.MoveTo(ui.Point{X: x, Y: y})
				}
				if divider(app) == div {
					t.Fatal("holding the divider did not update the layout")
				}
				if end == "release" {
					app.Advance(time.Second)
				}
				if saved := w.Preference(split.key); saved != "" {
					t.Fatalf("saved %s before release", saved)
				}
				switch end {
				case "release":
					app.Release(ui.Point{X: x + split.dx, Y: y + split.dy})
				case "outside":
					if split.dy != 0 {
						app.Release(ui.Point{X: -20, Y: y + split.dy})
					} else {
						app.Release(ui.Point{X: x + split.dx, Y: -20})
					}
				case "cancel":
					app.CancelPress()
				case "blur":
					app.SetFocused(false)
				case "removed":
					app.Resize(600, 820)
				}
				if end == "removed" {
					app.Resize(1440, 820)
				}
				app.Frame()
				after := divider(app)
				saved := w.Preference(split.key)
				if end == "cancel" || end == "blur" || end == "removed" {
					if saved != "" || after != div {
						t.Fatalf("interrupted drag moved divider %v to %v and saved %q", div, after, saved)
					}
					return
				}
				if saved == "" || after == div {
					t.Fatalf("released drag moved divider %v to %v and saved %q", div, after, saved)
				}
				_, reopened := sidebarSplitWindow(t, &preferenceStore{values: map[string]string{"mgo.plugin.feynman": "on", researchHiddenPreference: "off", split.key: saved}}, 1440, 820)
				if restored := divider(reopened); restored != after {
					t.Fatalf("reopened divider is %v, want %v", restored, after)
				}
			})
		}
	}
}
