//go:build premerge && !race

package nativeui

import (
	"fmt"
	"image"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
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
				model.DocumentText = ui.NewSignal("")
				model.state = NewShellState(model.Model)
				shell := &Shell{Plates: store, WindowID: windowID}
				slots := homeWorkspaceEntrySlots(model.DocumentText)
				slots.Research = func() { ui.Text("Research") }
				tok := portrait.Resolve(space, dark)
				app := ui.NewTester(func() {
					shell.Mount(model.state, Actions{}, slots)
				}, 1280, 820)
				app.SetScale(2)
				app.Frame()
				shell.queueHomeWorkspaceEntry()
				showHomeWorkspaceEntryTarget(&model)
				app.Frame()
				if !shell.homeEntryPhase.active() || shell.homeEntryPlate == nil {
					t.Fatal("real plate did not start the pointer entry")
				}
				assertHomeEntryFileContrast(t, app, model.Navigation.Entries, tok.Colors.Ink2, "opening")
				app.Advance(100 * time.Millisecond)
				assertHomeEntryFileContrast(t, app, model.Navigation.Entries, tok.Colors.Ink2, "100ms")
				uitest.AssertReactiveClean(t, app)
			})
		}
	}
}

func assertHomeEntryFileContrast(t *testing.T, app *ui.Tester, entries []workspace.NavEntry, ink style.Color, phase string) {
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
		if err := settingsInkError(img, text, row.Bounds, text.X+text.W+2, ui.Rect{}, ink, 4.5); err != nil {
			t.Errorf("%s %s: %v", phase, entry.Name, err)
		}
		checked++
	}
	if checked < 8 {
		t.Fatalf("%s checked %d real file rows, want at least 8", phase, checked)
	}
}

func TestSettingsContrastOnPaintedSurfaces(t *testing.T) {
	for _, space := range portrait.Spaces {
		for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
			t.Run(space.Name+"/"+string(appearance), func(t *testing.T) {
				dark := appearance == portrait.Dark
				tok := portrait.Resolve(space, dark)
				model := Model{Appearance: appearance, Spaces: map[string]string{"": space.Name}}
				state := NewShellState(model)
				var shell Shell
				shell.OpenSettings("general")
				var gotTokens *portrait.Tokens
				app := ui.NewTester(func() {
					shell.Mount(state, Actions{}, Slots{})
					c := ui.Current()
					ui.Effect(func() {
						gotTokens = portrait.TokensOf(c)
					})
				}, 1280, 820)
				app.SetScale(settingsPixelScale)
				rest := app.Image()
				if gotTokens == nil || gotTokens.Space.Name != space.Name || gotTokens.Dark != dark {
					t.Fatalf("drew Settings in %+v, want %s %s", gotTokens, space.Name, appearance)
				}
				for _, category := range []string{"General", "Appearance", "Diagnostics"} {
					tab := settingsAccess(t, app, ui.RoleTab, category)
					ink, threshold := tok.Colors.Ink2, 4.5
					if tab.Selected != (category == "General") {
						t.Fatalf("category %q has unexpected selection %v", category, tab.Selected)
					}
					if tab.Selected {
						ink, threshold = tok.Colors.Ink, 7
					}
					assertSettingsNavInk(t, app, rest, tab, ink, threshold)
				}
				assertSettingsSearchInk(t, app, rest, "placeholder", tok.Colors.Paper, tok.Colors.Ink2, 4.5)

				hover := settingsAccess(t, app, ui.RoleTab, "Appearance")
				app.MoveTo(ui.Point{X: hover.Bounds.X + hover.Bounds.W/2, Y: hover.Bounds.Y + hover.Bounds.H/2})
				assertSettingsNavInk(t, app, app.Image(), hover, tok.Colors.Ink, 7)

				app.Key(0, ui.KeySlash)
				app.Type("Line numbers")
				assertSettingsSearchInk(t, app, app.Image(), "query", tok.Colors.Paper, tok.Colors.Ink, 7)
				uitest.AssertReactiveClean(t, app)
			})
		}
	}
}

func assertSettingsNavInk(t *testing.T, app *ui.Tester, img *image.RGBA, tab ui.AccessInfo, ink style.Color, want float64) {
	t.Helper()
	text := settingsTextBounds(t, app, tab.Name)
	if err := settingsInkError(img, text, tab.Bounds, text.X+text.W+2, ui.Rect{}, ink, want); err != nil {
		t.Errorf("navigation %s: %v", tab.Name, err)
	}
}

func assertSettingsSearchInk(t *testing.T, app *ui.Tester, img *image.RGBA, state string, paper, ink style.Color, want float64) {
	t.Helper()
	surface := settingsAccess(t, app, ui.RoleGroup, "Settings search field").Bounds
	text := settingsAccess(t, app, ui.RoleTextField, "Search settings").Bounds
	caret, _ := app.TextCaret()
	backdropX := text.X + text.W - 4
	text.W -= 6
	assertSettingsSurface(t, img, surface, backdropX, paper)
	if err := settingsInkError(img, text, surface, backdropX, caret, ink, want); err != nil {
		t.Errorf("search %s: %v", state, err)
	}
}

func assertSettingsSurface(t *testing.T, img *image.RGBA, face ui.Rect, x float32, want style.Color) {
	t.Helper()
	got := settingsPixel(img, int(settingsPixelScale*x), int(settingsPixelScale*(face.Y+face.H/2)))
	if !nearSettingsInk(got, want) {
		t.Errorf("painted face at x=%.1f in %v: got %v, want %v", x, face, got, want)
	}
}

func TestWuEarthToJiEarthKeepsSidebarContrast(t *testing.T) {
	shell, _, _, app := newSceneryApp(t, "WuEarth", ui.Preferences{})
	app.SetScale(settingsPixelScale)
	chooseSpace(t, shell, app, "Ji Earth")
	checkContrastFrame(t, app, "opening")
	app.Advance(100 * time.Millisecond)
	checkContrastFrame(t, app, "100ms")
	app.Advance(portrait.Motion.Scenery)
	checkContrastFrame(t, app, "settled")
	uitest.AssertReactiveClean(t, app)
}

func checkContrastFrame(t *testing.T, app *ui.Tester, name string) {
	t.Helper()
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	img := app.Image()
	for _, tc := range []struct {
		role    ui.AccessRole
		label   string
		ink     style.Color
		minimum float64
	}{
		{ui.RoleTab, "One.md", tok.Colors.Ink, 7},
		{ui.RoleTreeItem, "Edited.md", tok.Colors.Ink2, 4.5},
	} {
		face := settingsAccess(t, app, tc.role, tc.label).Bounds
		text := settingsTextBounds(t, app, tc.label)
		if err := settingsInkError(img, text, face, text.X+text.W+2, ui.Rect{}, tc.ink, tc.minimum); err != nil {
			t.Errorf("%s %s: %v", name, tc.label, err)
		}
	}
	row, ok := app.AccessByRole(ui.RoleTreeItem, "One.md")
	if !ok {
		t.Fatal("missing the selected file row")
	}
	iconSlot := ui.Rect{X: row.Bounds.X, Y: row.Bounds.Y, W: 32, H: row.Bounds.H}
	if rectHasPaper(img, iconSlot) {
		t.Errorf("%s selected file icon slot %v still has a paper-backed icon", name, iconSlot)
	}
	editedRow, ok := app.AccessByRole(ui.RoleTreeItem, "Edited.md")
	if !ok {
		t.Fatal("missing the edited file row")
	}
	badgeSlot := ui.Rect{X: editedRow.Bounds.X + editedRow.Bounds.W - 60, Y: editedRow.Bounds.Y, W: 60, H: editedRow.Bounds.H}
	if !rectHasPaper(img, badgeSlot) {
		t.Errorf("%s Edited status badge %v is not sitting on paper", name, badgeSlot)
	}
	tab, ok := app.AccessByRole(ui.RoleTab, "One.md")
	if !ok {
		t.Fatal("missing the selected document tab")
	}
	if !rectHasPaper(img, tab.Bounds) {
		t.Errorf("%s selected tab is not sitting on an opaque sheet", name)
	}
}

func rectHasPaper(img *image.RGBA, bounds ui.Rect) bool {
	x0, y0 := int(settingsPixelScale*bounds.X), int(settingsPixelScale*bounds.Y)
	x1, y1 := int(settingsPixelScale*(bounds.X+bounds.W)), int(settingsPixelScale*(bounds.Y+bounds.H))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if uint8(r>>8) >= 252 && uint8(g>>8) >= 252 && uint8(b>>8) >= 252 {
				return true
			}
		}
	}
	return false
}
