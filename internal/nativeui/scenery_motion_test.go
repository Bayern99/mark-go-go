package nativeui

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPointerSceneryCrossfadeThenClears(t *testing.T) {
	shell, _, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
	commitSpaceFromSettings(t, shell, app, "Jia Wood", false)
	if fade := shell.sceneryFade.Peek(); !shell.sceneryPhase.active() || shell.sceneryOpacity != 1 || fade.from.Name != "FiveElements" || fade.fromPlate != nil {
		t.Fatalf("pointer switch opening frame = fading %v opacity %v from %s plate %v", shell.sceneryPhase.active(), shell.sceneryOpacity, fade.from.Name, fade.fromPlate != nil)
	}
	if err := app.Click("Close settings"); err != nil {
		t.Fatal(err)
	}
	app.Advance(25 * time.Millisecond)
	if shell.sceneryOpacity <= 0 || shell.sceneryOpacity >= 1 {
		t.Fatalf("opacity mid-transition = %v, want it strictly between 0 and 1", shell.sceneryOpacity)
	}
	app.Advance(portrait.Motion.Scenery)
	if fade := shell.sceneryFade.Peek(); shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || fade.fromPlate != nil || fade.shown.Name != "JiaWood" {
		t.Fatalf("settled switch = fading %v opacity %v plate %v space %s", shell.sceneryPhase.active(), shell.sceneryOpacity, fade.fromPlate != nil, fade.shown.Name)
	}
	gapX, gapY := sceneryGap(t, app)
	if pixel := sceneryRGB(app, gapX, gapY); !pixelWithin(pixel, portrait.Spaces[1]) {
		t.Fatalf("settled field %v is not Jia Wood", pixel)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestKeyboardReduceMotionAndAppearanceJump(t *testing.T) {
	t.Run("settings gallery enter", func(t *testing.T) {
		shell, _, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
		commitSpaceFromSettings(t, shell, app, "Jia Wood", true)
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || shell.sceneryFade.Peek().shown.Name != "JiaWood" {
			t.Fatalf("settings gallery Enter faded: fading %v opacity %v space %s", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryFade.Peek().shown.Name)
		}
		first := sceneryRGB(app, 24, 700)
		app.Advance(100 * time.Millisecond)
		if got := sceneryRGB(app, 24, 700); got != first || !pixelWithin(first, mustSpace(t, "JiaWood")) {
			t.Fatalf("keyboard scenery pixel changed after the first frame: %v -> %v", first, got)
		}
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("command enter", func(t *testing.T) {
		shell, _, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
		chooseSpace(t, shell, app, "Bing Fire")
		app.Advance(50 * time.Millisecond)
		if !shell.sceneryPhase.active() {
			t.Fatal("pointer Space selection did not begin a fade")
		}
		app.Key(ui.Cmd, ui.KeyK)
		app.Type("Space: Jia Wood")
		app.Key(0, ui.KeyEnter)
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || shell.sceneryFade.Peek().shown.Name != "JiaWood" {
			t.Fatalf("command Enter faded: fading %v opacity %v space %s", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryFade.Peek().shown.Name)
		}
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("reduce motion", func(t *testing.T) {
		shell, _, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
		chooseSpace(t, shell, app, "Jia Wood")
		if !shell.sceneryPhase.active() {
			t.Fatal("pointer Space selection did not begin a fade")
		}
		app.SetPreferences(ui.Preferences{ReduceMotion: true})
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 {
			t.Fatal("reducing motion did not finish the running fade")
		}
		chooseSpace(t, shell, app, "Bing Fire")
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || shell.sceneryFade.Peek().shown.Name != "BingFire" {
			t.Fatalf("reduced motion faded: fading %v opacity %v space %s", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryFade.Peek().shown.Name)
		}
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("settings space reset keyboard", func(t *testing.T) {
		shell, model, _, app := newSceneryApp(t, "JiaWood", ui.Preferences{})
		shell.OpenSettings("appearance")
		app.Frame()
		app.Frame()
		const target = "Reset Space for this workspace"
		focused := false
		for range 40 {
			if info, ok := app.AccessByRole(ui.RoleButton, target); ok && info.Focused {
				focused = true
				break
			}
			app.Key(0, ui.KeyTab)
			app.Frame()
		}
		if !focused {
			t.Fatalf("Tab did not reach %s", target)
		}
		app.Key(0, ui.KeyEnter)
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || model.Spaces[model.Workspace.Root] != "" {
			t.Fatalf("keyboard Space reset faded: fading %v opacity %v saved %q", shell.sceneryPhase.active(), shell.sceneryOpacity, model.Spaces[model.Workspace.Root])
		}
		uitest.AssertReactiveClean(t, app)
	})
	t.Run("light to dark", func(t *testing.T) {
		shell, model, _, app := newSceneryApp(t, "WuEarth", ui.Preferences{})
		openAppearanceSettings(t, shell, app)
		if err := app.Click("Space: Jia Wood"); err != nil {
			t.Fatal(err)
		}
		if err := app.Click("Dark"); err != nil {
			t.Fatal(err)
		}
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || !model.Appearance.IsDark(false) {
			t.Fatalf("appearance switch faded: fading %v opacity %v appearance %s", shell.sceneryPhase.active(), shell.sceneryOpacity, model.Appearance)
		}
		uitest.AssertReactiveClean(t, app)
	})
}

func TestSettingsGalleryPointerCrossfadesTheVisibleScenery(t *testing.T) {
	shell, _, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
	openAppearanceSettings(t, shell, app)
	const x, y = 24, 700
	first := sceneryRGB(app, x, y)
	if err := app.Click("Space: Jia Wood"); err != nil {
		t.Fatal(err)
	}
	if got := sceneryRGB(app, x, y); got != first {
		t.Fatalf("opening scenery pixel %v, want outgoing pixel %v", got, first)
	}
	app.Advance(25 * time.Millisecond)
	mid := sceneryRGB(app, x, y)
	app.Advance(portrait.Motion.Scenery)
	last := sceneryRGB(app, x, y)
	if mid == first || mid == last || !pixelWithin(last, mustSpace(t, "JiaWood")) {
		t.Fatalf("Settings scenery start, middle, settled = %v, %v, %v", first, mid, last)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSettingsReturnsToThePhotographicWelcome(t *testing.T) {
	store := plateStore(t, map[string][3]uint8{"five_elements_light": {20, 40, 180}})
	_, _, _, app := newWelcomeApp(t, store, "welcome-settings", "FiveElements")
	const cover = "Five Elements welcome plate"
	before := sceneryRGB(app, 1200, 700)
	if _, ok := app.AccessByRole(ui.RoleImage, cover); !ok {
		t.Fatal("missing the welcome cover before opening Settings")
	}
	clickSettings := app.Click("Settings")
	if clickSettings != nil {
		t.Fatal(clickSettings)
	}
	if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); !ok {
		t.Fatal("the welcome gear did not open the settings paper")
	}
	if _, ok := app.AccessByRole(ui.RoleImage, cover); ok {
		t.Fatal("the welcome cover stayed in Settings")
	}
	app.Key(0, ui.KeyEscape)
	if _, ok := app.AccessByRole(ui.RoleImage, cover); !ok || sceneryRGB(app, 1200, 700) != before {
		t.Fatal("the first frame after leaving Settings did not restore the welcome cover")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWelcomePlateCrossfadesAndDropsAMissingPlate(t *testing.T) {
	store := plateStore(t, map[string][3]uint8{
		"five_elements_light": {20, 40, 180},
		"jia_wood_light":      {180, 40, 30},
		"bing_fire_light":     {20, 140, 40},
	})
	shell, model, state, app := newWelcomeApp(t, store, "welcome-plates", "FiveElements")
	if _, ok := store.Full("welcome-plates", mustSpace(t, "JiaWood"), false); !ok {
		t.Fatal("failed to warm Jia Wood")
	}
	probeX, probeY := plateProbe(t, app)
	before := sceneryRGB(app, probeX, probeY)
	if before == [3]uint8{255, 255, 255} {
		t.Fatal("warmed welcome plate did not paint")
	}
	model.Spaces[model.Workspace.Root] = "JiaWood"
	state.Apply(*model)
	app.Frame()
	if !shell.sceneryPhase.active() || shell.sceneryOpacity != 1 || shell.sceneryFade.Peek().fromPlate == nil {
		t.Fatalf("plate fade opening = fading %v opacity %v retained %v", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryFade.Peek().fromPlate != nil)
	}
	if got := sceneryRGB(app, probeX, probeY); got != before {
		t.Fatalf("opening plate pixel %v, want the outgoing plate %v", got, before)
	}
	app.Advance(100 * time.Millisecond)
	if shell.sceneryOpacity <= 0 || shell.sceneryOpacity >= 1 || shell.sceneryFade.Peek().fromPlate == nil {
		t.Fatalf("plate fade at 100ms = opacity %v retained %v", shell.sceneryOpacity, shell.sceneryFade.Peek().fromPlate != nil)
	}
	app.Advance(portrait.Motion.Scenery)
	if shell.sceneryPhase.active() || shell.sceneryFade.Peek().fromPlate != nil {
		t.Fatalf("settled plate fade leaked fading %v plate %v", shell.sceneryPhase.active(), shell.sceneryFade.Peek().fromPlate != nil)
	}
	if _, ok := app.AccessByRole(ui.RoleImage, "Jia Wood welcome plate"); !ok {
		t.Fatal("settled welcome is missing Jia Wood's plate")
	}
	if got := sceneryRGB(app, probeX, probeY); got == before {
		t.Fatalf("settled plate pixel stayed on the outgoing color %v", got)
	}

	model.Spaces[model.Workspace.Root] = "WuEarth"
	state.Apply(*model)
	app.Frame()
	if shell.sceneryPhase.active() || shell.sceneryFade.Peek().fromPlate != nil {
		t.Fatalf("missing plate faded: fading %v retained %v", shell.sceneryPhase.active(), shell.sceneryFade.Peek().fromPlate != nil)
	}
	if _, ok := app.AccessByRole(ui.RoleImage, "Wu Earth welcome plate"); ok {
		t.Fatal("an unready plate left a photographic frame")
	}
	if got := sceneryRGB(app, probeX, probeY); got != [3]uint8{255, 255, 255} {
		t.Fatalf("unready welcome pixel %v, want paper", got)
	}
	if _, ok := store.Full("welcome-plates", mustSpace(t, "BingFire"), false); !ok {
		t.Fatal("failed to warm Bing Fire")
	}
	model.Spaces[model.Workspace.Root] = "BingFire"
	state.Apply(*model)
	app.Frame()
	app.Advance(portrait.Motion.Scenery)
	if _, ok := app.AccessByRole(ui.RoleImage, "Bing Fire welcome plate"); !ok {
		t.Fatal("a stale load replaced the latest plate")
	}
	if shell.sceneryFade.Peek().fromPlate != nil {
		t.Fatal("the latest plate kept the outgoing reference")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWelcomePlateCloseDropsTheFadeReference(t *testing.T) {
	store := plateStore(t, map[string][3]uint8{"five_elements_light": {20, 40, 180}, "jia_wood_light": {180, 40, 30}})
	shell, model, state, app := newWelcomeApp(t, store, "welcome-close", "FiveElements")
	if _, ok := store.Full("welcome-close", mustSpace(t, "JiaWood"), false); !ok {
		t.Fatal("failed to warm Jia Wood")
	}
	model.Spaces[model.Workspace.Root] = "JiaWood"
	state.Apply(*model)
	app.Frame()
	if shell.sceneryFade.Peek().fromPlate == nil {
		t.Fatal("the fade did not retain the outgoing plate")
	}
	shell.releasePlates()
	shell.clearSceneryFade()
	if shell.sceneryFade.Peek().fromPlate != nil || shell.shownPlate != nil || shell.sceneryPhase.active() {
		t.Fatal("closing the window kept a plate or fade")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestTwoShellsFadeIndependently(t *testing.T) {
	left, leftModel, leftState, leftApp := newSceneryApp(t, "FiveElements", ui.Preferences{})
	right, rightModel, rightState, rightApp := newSceneryApp(t, "FiveElements", ui.Preferences{})
	leftModel.Spaces[leftModel.Workspace.Root] = "JiaWood"
	leftState.Apply(*leftModel)
	rightModel.Spaces[rightModel.Workspace.Root] = "BingFire"
	rightState.Apply(*rightModel)
	leftApp.Frame()
	rightApp.Frame()
	if left.sceneryFade.Peek().from.Name != "FiveElements" || right.sceneryFade.Peek().from.Name != "FiveElements" {
		t.Fatalf("opening from = %s and %s", left.sceneryFade.Peek().from.Name, right.sceneryFade.Peek().from.Name)
	}
	if left.sceneryFade.Peek().shown.Name != "JiaWood" || right.sceneryFade.Peek().shown.Name != "BingFire" {
		t.Fatalf("targets = %s and %s", left.sceneryFade.Peek().shown.Name, right.sceneryFade.Peek().shown.Name)
	}
	leftApp.Advance(100 * time.Millisecond)
	if left.sceneryOpacity <= 0 || left.sceneryOpacity >= 1 {
		t.Fatalf("left opacity = %v", left.sceneryOpacity)
	}
	if right.sceneryOpacity != 1 || right.sceneryFade.Peek().shown.Name != "BingFire" || right.sceneryFade.Peek().from.Name != "FiveElements" {
		t.Fatalf("right shell followed the left fade: opacity %v shown %s from %s", right.sceneryOpacity, right.sceneryFade.Peek().shown.Name, right.sceneryFade.Peek().from.Name)
	}
	leftX, leftY := sceneryGap(t, leftApp)
	rightX, rightY := sceneryGap(t, rightApp)
	leftGap := sceneryRGB(leftApp, leftX, leftY)
	rightGap := sceneryRGB(rightApp, rightX, rightY)
	if leftGap == rightGap {
		t.Fatalf("both windows painted %v", leftGap)
	}
	uitest.AssertReactiveClean(t, leftApp)
	uitest.AssertReactiveClean(t, rightApp)
}

func TestRapidSpaceChangesSettleOnTheLatest(t *testing.T) {
	for _, screen := range []string{"Workspace", "Settings"} {
		t.Run(screen, func(t *testing.T) {
			shell, model, state, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
			x, y := sceneryGap(t, app)
			selectSpace := func(name, _ string) {
				model.Spaces[model.Workspace.Root] = name
				state.Apply(*model)
				app.Frame()
			}
			if screen == "Settings" {
				openAppearanceSettings(t, shell, app)
				x, y = 24, 700
				selectSpace = func(_, label string) {
					if err := app.Click("Space: " + label); err != nil {
						t.Fatal(err)
					}
				}
			}
			pixel := func() [3]uint8 { return sceneryRGB(app, x, y) }
			selectSpace("JiaWood", "Jia Wood")
			for _, change := range []struct{ name, label string }{
				{"BingFire", "Bing Fire"}, {"WuEarth", "Wu Earth"},
			} {
				app.Advance(50 * time.Millisecond)
				before := pixel()
				selectSpace(change.name, change.label)
				if got := pixel(); got != before {
					t.Fatalf("selecting %s jumped from %v to %v on the input frame", change.label, before, got)
				}
				if !shell.sceneryPhase.active() {
					t.Fatalf("selecting %s stopped the running transition", change.label)
				}
			}
			app.Advance(portrait.Motion.Scenery + 20*time.Millisecond)
			if fade := shell.sceneryFade.Peek(); shell.sceneryPhase.active() || fade.shown.Name != "WuEarth" || fade.fromPlate != nil || !pixelWithin(pixel(), mustSpace(t, "WuEarth")) {
				t.Fatalf("rapid selection settled at %v with a running fade = %v", pixel(), shell.sceneryPhase.active())
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSettingsKeepsTheRunningSpaceTransition(t *testing.T) {
	shell, model, state, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
	const x, y = 24, 700
	start := sceneryRGB(app, x, y)
	model.Spaces[model.Workspace.Root] = "BingFire"
	state.Apply(*model)
	app.Frame()
	app.Advance(10 * time.Millisecond)
	openAppearanceSettings(t, shell, app)
	mid := sceneryRGB(app, x, y)
	if !shell.sceneryPhase.active() || mid == start {
		t.Fatalf("opening Settings interrupted the running scenery: active=%v start=%v mid=%v", shell.sceneryPhase.active(), start, mid)
	}
	app.Advance(portrait.Motion.Scenery)
	settled := sceneryRGB(app, x, y)
	if mid == settled || !pixelWithin(settled, mustSpace(t, "BingFire")) {
		t.Fatalf("opening Settings snapped the running scenery: mid=%v settled=%v", mid, settled)
	}
	uitest.AssertReactiveClean(t, app)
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
		ink     s.Color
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

func newSceneryApp(t *testing.T, space string, prefs ui.Preferences) (*Shell, *Model, *ShellState, *ui.Tester) {
	t.Helper()
	root := "/library"
	model := &Model{
		Workspace: workspace.WorkspaceSnapshot{
			Kind: "folder", Name: "Library", Root: root, ActiveID: "a",
			Documents: []workspace.DocumentInfo{{ID: "a", Name: "One.md", Path: root + "/One.md", ViewMode: "preview"}},
		},
		Spaces: map[string]string{root: space},
		Navigation: workspace.NavSnapshot{Entries: []workspace.NavEntry{
			{ID: "one", Kind: "file", Name: "One.md", Path: root + "/One.md", DocumentID: "a"},
			{ID: "edited", Kind: "file", Name: "Edited.md", Path: root + "/Edited.md", Edited: true},
		}},
	}
	state := NewShellState(*model)
	shell := NewShell()
	app := ui.NewTesterWith(func() {
		shell.Mount(state, Actions{
			SetSpace: func(name string) {
				model.Spaces[root] = name
				state.Apply(*model)
			},
			SetPreference: func(key, value string) {
				if key == spacePreference+root {
					model.Spaces[root] = value
					state.Apply(*model)
				}
			},
			SetAppearance: func(appearance portrait.Appearance) {
				model.Appearance = appearance
				state.Apply(*model)
			},
		}, Slots{})
	}, 1280, 820, ui.TesterOptions{Preferences: prefs})
	app.Frame()
	return shell, model, state, app
}

func newWelcomeApp(t *testing.T, store *plates.Store, windowID, space string) (*Shell, *Model, *ShellState, *ui.Tester) {
	t.Helper()
	root := "/library"
	named, _ := portrait.SpaceNamed(space)
	if _, ok := store.Full(windowID, named, false); !ok {
		t.Fatal("failed to warm the opening plate")
	}
	model := &Model{
		Workspace: workspace.WorkspaceSnapshot{Page: workspace.WindowPageHome, Kind: "folder", Name: "Library", Root: root},
		Spaces:    map[string]string{root: space},
	}
	state := NewShellState(*model)
	shell := newPlateShell(store, windowID)
	app := ui.NewTester(func() {
		shell.Mount(state, Actions{SetSpace: func(name string) {
			model.Spaces[root] = name
			state.Apply(*model)
		}}, Slots{})
	}, 1280, 820)
	app.Frame()
	return shell, model, state, app
}

func mustSpace(t *testing.T, name string) portrait.Space {
	t.Helper()
	space, ok := portrait.SpaceNamed(name)
	if !ok {
		t.Fatalf("unknown space %s", name)
	}
	return space
}

func chooseSpace(t *testing.T, shell *Shell, app *ui.Tester, label string) {
	t.Helper()
	commitSpaceFromSettings(t, shell, app, label, false)
	if err := app.Click("Close settings"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
}

func openAppearanceSettings(t *testing.T, shell *Shell, app *ui.Tester) {
	t.Helper()
	shell.OpenSettings("appearance")
	app.Frame()
	app.Frame()
}

func commitSpaceFromSettings(t *testing.T, shell *Shell, app *ui.Tester, label string, keyboard bool) {
	t.Helper()
	openAppearanceSettings(t, shell, app)
	name := "Space: " + label
	if !keyboard {
		if err := app.Click(name); err != nil {
			t.Fatal(err)
		}
		return
	}
	focused := false
	for range 80 {
		if info, ok := app.AccessByRole(ui.RoleButton, name); ok && info.Focused {
			focused = true
			break
		}
		app.Key(0, ui.KeyTab)
		app.Frame()
	}
	if !focused {
		t.Fatalf("Tab did not reach %s", name)
	}
	app.Key(0, ui.KeyEnter)
}

func sceneryGap(t *testing.T, app *ui.Tester) (int, int) {
	t.Helper()
	page, ok := app.AccessByRole(ui.RoleMain, "Document")
	if !ok {
		t.Fatal("missing the document page")
	}
	return int(page.Bounds.X + page.Bounds.W/2), int(page.Bounds.Y - portrait.Shell.PageInset/2)
}

func plateProbe(t *testing.T, app *ui.Tester) (int, int) {
	t.Helper()
	page, ok := app.AccessByRole(ui.RoleMain, "Document")
	if !ok {
		t.Fatal("missing the document page")
	}
	return int(page.Bounds.X + page.Bounds.W - 24), int(page.Bounds.Y + page.Bounds.H - 24)
}

func sceneryRGB(app *ui.Tester, x, y int) [3]uint8 {
	r, g, b, _ := app.Image().At(x, y).RGBA()
	return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
}

func pixelWithin(pixel [3]uint8, space portrait.Space) bool {
	from := space.Light.From.Mix(s.Hex("#1D1B1C"), 0.06)
	to := space.Light.To.Mix(s.Hex("#1D1B1C"), 0.06)
	low := [3]int{int(min(from.R, to.R)), int(min(from.G, to.G)), int(min(from.B, to.B))}
	high := [3]int{int(max(from.R, to.R)), int(max(from.G, to.G)), int(max(from.B, to.B))}
	for i := range pixel {
		value := int(pixel[i])
		if value < low[i]-2 || value > high[i]+2 {
			return false
		}
	}
	return true
}

func plateStore(t *testing.T, files map[string][3]uint8) *plates.Store {
	t.Helper()
	fsys := make(fstest.MapFS)
	for name, rgb := range files {
		fsys[name+".jpg"] = &fstest.MapFile{Data: solidJPEG(t, rgb)}
	}
	return plates.New(fsys)
}

func solidJPEG(t *testing.T, rgb [3]uint8) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 18))
	fill := color.NRGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}
	for y := 0; y < 18; y++ {
		for x := 0; x < 32; x++ {
			img.SetNRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func tokenContrast(a, b s.Color) float64 {
	l1, l2 := relativeLuminance(a), relativeLuminance(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func relativeLuminance(c s.Color) float64 {
	linear := func(channel float64) float64 {
		if channel <= 0.04045 {
			return channel / 12.92
		}
		return math.Pow((channel+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(float64(c.R)/255) + 0.7152*linear(float64(c.G)/255) + 0.0722*linear(float64(c.B)/255)
}
