//go:build premerge || race

package nativeui

import (
	"fmt"
	"image"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestHomeWorkspaceEntryRealPlateFileContrast(t *testing.T) {
	for i, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			t.Run(fmt.Sprintf("%d/%s/%s", i%4+1, space.Name, appearance), func(t *testing.T) {
				windowID := "entry-contrast-" + space.Name + "-" + appearance
				store := plates.NewFromResources(filepath.Join("..", "..", "resources", "plates"))
				t.Cleanup(func() { store.ReleaseWindow(windowID) })
				if _, ok := store.Full(windowID, space, dark); !ok {
					t.Fatal("failed to decode the real Home plate")
				}
				model := homeWorkspaceEntryModel(space.Name, dark)
				model.Feynman = true
				for i := 1; i <= 16; i++ {
					name := fmt.Sprintf("File %02d.md", i)
					model.Navigation.Entries = append(model.Navigation.Entries, workspace.NavEntry{
						ID: name, Kind: "file", Name: name, Path: model.Workspace.Root + "/" + name,
					})
				}
				text := ""
				model.DocumentText = &text
				shell := &Shell{Plates: store, WindowID: windowID}
				slots := homeWorkspaceEntrySlots(model.DocumentText)
				slots.Research = func(c *ui.Context) { ui.Text(c, "Research") }
				app := ui.NewTester(func(c *ui.Context) {
					shell.Draw(c, model.Model, Actions{}, slots)
				}, 1280, 820)
				app.SetScale(2)
				app.Frame()
				shell.queueHomeWorkspaceEntry()
				showHomeWorkspaceEntryTarget(&model)
				app.Frame()
				if !shell.homeEntryPhase.active() || shell.homeEntryPlate == nil {
					t.Fatal("real plate did not start the pointer entry")
				}
				assertHomeEntryFileContrast(t, app, model.Navigation.Entries, "opening")
				app.Advance(100 * time.Millisecond)
				assertHomeEntryFileContrast(t, app, model.Navigation.Entries, "100ms")
			})
		}
	}
}

func assertHomeEntryFileContrast(t *testing.T, app *ui.Tester, entries []workspace.NavEntry, phase string) {
	t.Helper()
	img := app.Image()
	tree, ok := app.AccessByRole(ui.RoleTree, "Workspace files")
	if !ok {
		t.Fatalf("%s has no Files tree", phase)
	}
	clear := ui.Rect{X: tree.Bounds.X, Y: tree.Bounds.Y + tree.Bounds.H*scrollEdgeFade, W: tree.Bounds.W, H: tree.Bounds.H * (1 - 2*scrollEdgeFade)}
	checked := 0
	for _, entry := range entries {
		row, ok := app.AccessByRole(ui.RoleTreeItem, entry.Name)
		if !ok || row.Offscreen || row.Bounds.Y < clear.Y || row.Bounds.Y+row.Bounds.H > clear.Y+clear.H {
			continue
		}
		text, ok := app.FindText(entry.Name)
		if !ok {
			t.Fatalf("%s has no rendered text for %s", phase, entry.Name)
		}
		if err := settingsInkError(img, text, row.Bounds, text.X+text.W+2, ui.Rect{}, portrait.Colors.Ink2, 4.5); err != nil {
			t.Errorf("%s %s: %v", phase, entry.Name, err)
		}
		checked++
	}
	if checked < 8 {
		t.Fatalf("%s checked %d real file rows, want at least 8", phase, checked)
	}
}

func TestSettingsContrastOnPaintedSurfaces(t *testing.T) {
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	for _, space := range portrait.Spaces {
		for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
			t.Run(space.Name+"/"+string(appearance), func(t *testing.T) {
				model := Model{Appearance: appearance, Spaces: map[string]string{"": space.Name}}
				var shell Shell
				shell.OpenSettings("general")
				app := ui.NewTester(func(c *ui.Context) {
					shell.Draw(c, model, Actions{}, Slots{})
				}, 1280, 820)
				app.SetScale(settingsPixelScale)
				rest := app.Image()
				if active, dark := portrait.ActiveSpace(); active.Name != space.Name || dark != (appearance == portrait.Dark) {
					t.Fatalf("drew Settings in %s dark=%v, want %s %s", active.Name, dark, space.Name, appearance)
				}
				for _, category := range []string{"General", "Appearance", "Diagnostics"} {
					tab := settingsAccess(t, app, ui.RoleTab, category)
					ink, threshold := portrait.Colors.Ink2, 4.5
					if tab.Selected != (category == "General") {
						t.Fatalf("category %q has unexpected selection %v", category, tab.Selected)
					}
					if tab.Selected {
						ink, threshold = portrait.Colors.Ink, 7
					}
					assertSettingsNavInk(t, app, rest, tab, ink, threshold)
				}
				assertSettingsSearchInk(t, app, rest, "placeholder", portrait.Colors.Ink2, 4.5)

				hover := settingsAccess(t, app, ui.RoleTab, "Appearance")
				app.Move(hover.Bounds.X+hover.Bounds.W/2, hover.Bounds.Y+hover.Bounds.H/2)
				assertSettingsNavInk(t, app, app.Image(), hover, portrait.Colors.Ink, 7)

				app.Key(0, ui.KeySlash)
				app.Type("Line numbers")
				assertSettingsSearchInk(t, app, app.Image(), "query", portrait.Colors.Ink, 7)
			})
		}
	}
}

func assertSettingsNavInk(t *testing.T, app *ui.Tester, img *image.RGBA, tab ui.AccessInfo, ink ui.Color, want float64) {
	t.Helper()
	text := settingsTextBounds(t, app, tab.Name)
	if err := settingsInkError(img, text, tab.Bounds, text.X+text.W+2, ui.Rect{}, ink, want); err != nil {
		t.Errorf("navigation %s: %v", tab.Name, err)
	}
}

func assertSettingsSearchInk(t *testing.T, app *ui.Tester, img *image.RGBA, state string, ink ui.Color, want float64) {
	t.Helper()
	surface := settingsAccess(t, app, ui.RoleGroup, "Settings search field").Bounds
	text := settingsAccess(t, app, ui.RoleTextField, "Search settings").Bounds
	caret, _ := app.TextCaret()
	backdropX := text.X + text.W - 4
	text.W -= 6
	assertSettingsSurface(t, img, surface, backdropX, portrait.Colors.Paper)
	if err := settingsInkError(img, text, surface, backdropX, caret, ink, want); err != nil {
		t.Errorf("search %s: %v", state, err)
	}
}

func assertSettingsSurface(t *testing.T, img *image.RGBA, face ui.Rect, x float32, want ui.Color) {
	t.Helper()
	got := settingsPixel(img, int(settingsPixelScale*x), int(settingsPixelScale*(face.Y+face.H/2)))
	if !nearSettingsInk(got, want) {
		t.Errorf("painted face at x=%.1f in %v: got %v, want %v", x, face, got, want)
	}
}
