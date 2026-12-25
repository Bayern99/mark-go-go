//go:build premerge && !race

package nativeui

import (
	"context"
	"image"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestPageArtworkCanBeChangedAndAdaptsToTheReader(t *testing.T) {
	store := plates.NewFromResources("../../resources/plates")
	space := portrait.ResolveSpace("/library", "")
	if _, ok := store.Thumb(space, false); !ok {
		t.Fatal("missing title artwork fixture")
	}
	if _, ok := store.Relief(space, false); !ok {
		t.Fatal("missing sidebar artwork fixture")
	}
	source := nativeeditor.New("# Notes\n\nFirst paragraph.\n")
	w := newTestWindow()
	w.ctx = context.Background()
	w.shell.WindowID = "page-art"
	w.shell.Plates = store
	w.preferences = &preferenceStore{values: map[string]string{
		artPreference: "off", appearancePreference: string(portrait.Light),
	}}
	w.applyShellPreferences()
	w.snapshot = workspace.WorkspaceSnapshot{
		ID: "library", Page: workspace.WindowPageWorkspace, Kind: "folder", Root: "/library", Name: "Library",
		ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "Notes.md", ViewMode: "preview"}},
	}
	w.documents = map[string]*openDocument{"a": {
		source: source, published: source.Version(), scrollYPublished: true,
	}}
	w.syncSignals()
	t.Cleanup(func() { store.ReleaseWindow(w.shell.WindowID) })
	app := ui.NewTester(w.View, 1280, 820)
	selectArtwork := func(label string) {
		t.Helper()
		w.OpenSettings("appearance", true)
		app.Frame()
		if err := app.Click(label); err != nil {
			t.Fatal(err)
		}
		app.Key(0, ui.KeyEscape)
		app.Frame()
	}
	page, _ := app.AccessByRole(ui.RoleMain, "Document")
	nav, _ := app.AccessByRole(ui.RoleNavigation, "Workspace navigation")
	if page.Bounds.W <= 0 || nav.Bounds.W <= 0 {
		t.Fatal("test needs a visible document and sidebar")
	}
	title := ui.Rect{X: page.Bounds.X + 24, Y: page.Bounds.Y + 72, W: page.Bounds.W - 48, H: 88}
	sidebar := ui.Rect{X: nav.Bounds.X + 20, Y: nav.Bounds.Y + nav.Bounds.H - 150, W: nav.Bounds.W - 40, H: 84}
	difference := func(before, after *image.RGBA, area ui.Rect) int {
		changed := 0
		for y := int(area.Y); y < int(area.Y+area.H); y++ {
			for x := int(area.X); x < int(area.X+area.W); x++ {
				if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
					changed++
				}
			}
		}
		return changed
	}
	check := func(before, after *image.RGBA, wantTitle, wantSidebar bool) {
		t.Helper()
		titlePixels, sidebarPixels := difference(before, after, title), difference(before, after, sidebar)
		if (titlePixels > 100) != wantTitle || (sidebarPixels > 100) != wantSidebar {
			t.Fatalf("changed title pixels %d and sidebar pixels %d, want changes %t and %t",
				titlePixels, sidebarPixels, wantTitle, wantSidebar)
		}
	}

	off := app.Image()
	selectArtwork("Title")
	if load := w.shell.artLoad; load != nil {
		<-load.OpeningDone()
	}
	store.Wait()
	app.Frame()
	titleOnly := app.Image()
	check(off, titleOnly, true, false)
	selectArtwork("Title & sidebar")
	check(titleOnly, app.Image(), false, true)
	for _, tc := range []struct {
		name        string
		preferences ui.Preferences
		title, side bool
	}{
		{name: "high contrast", preferences: ui.Preferences{HighContrast: true}},
		{name: "reduce transparency", preferences: ui.Preferences{ReduceTransparency: true}},
		{name: "reduce motion", preferences: ui.Preferences{ReduceMotion: true}, title: true, side: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app.SetPreferences(tc.preferences)
			selectArtwork("Off")
			plain := app.Image()
			selectArtwork("Title & sidebar")
			check(plain, app.Image(), tc.title, tc.side)
		})
	}
	w.snapshot.Documents[0].ViewMode = "markdown"
	source.SetMode(nativeeditor.Markdown)
	app.Frame()
	markdown := app.Image()
	selectArtwork("Off")
	check(markdown, app.Image(), false, true)
}
