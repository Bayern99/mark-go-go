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
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestPointerSceneryCrossfadeThenClears(t *testing.T) {
	shell, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
	chooseSpace(t, shell, app, "Jia Wood")
	if !shell.sceneryPhase.active() || shell.sceneryOpacity != 1 || shell.sceneryFrom.Name != "FiveElements" || shell.sceneryFromPlate != nil {
		t.Fatalf("pointer switch opening frame = fading %v opacity %v from %s plate %v", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryFrom.Name, shell.sceneryFromPlate != nil)
	}
	app.Advance(100 * time.Millisecond)
	if shell.sceneryOpacity <= 0 || shell.sceneryOpacity >= 1 {
		t.Fatalf("opacity at 100ms = %v, want it strictly between 0 and 1", shell.sceneryOpacity)
	}
	app.Advance(portrait.Motion.Scenery)
	if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || shell.sceneryFromPlate != nil || shell.sceneryShown.Name != "JiaWood" {
		t.Fatalf("settled switch = fading %v opacity %v plate %v space %s", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryFromPlate != nil, shell.sceneryShown.Name)
	}
	gapX, gapY := sceneryGap(t, app)
	if pixel := sceneryRGB(app, gapX, gapY); !pixelWithin(pixel, portrait.Spaces[1]) {
		t.Fatalf("settled field %v is not Jia Wood", pixel)
	}
}

func TestKeyboardReduceMotionAndAppearanceJump(t *testing.T) {
	t.Run("settings gallery enter", func(t *testing.T) {
		shell, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
		commitSpaceFromSettings(t, shell, app, "Jia Wood", true)
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || shell.sceneryShown.Name != "JiaWood" {
			t.Fatalf("settings gallery Enter faded: fading %v opacity %v space %s", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryShown.Name)
		}
		first := sceneryRGB(app, 24, 700)
		app.Advance(100 * time.Millisecond)
		if got := sceneryRGB(app, 24, 700); got != first || !pixelWithin(first, mustSpace(t, "JiaWood")) {
			t.Fatalf("keyboard scenery pixel changed after the first frame: %v -> %v", first, got)
		}
	})
	t.Run("command enter", func(t *testing.T) {
		shell, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
		chooseSpace(t, shell, app, "Bing Fire")
		app.Advance(50 * time.Millisecond)
		if !shell.sceneryPhase.active() {
			t.Fatal("pointer Space selection did not begin a fade")
		}
		app.Key(ui.Cmd, ui.KeyK)
		app.Type("Space: Jia Wood")
		app.Key(0, ui.KeyEnter)
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || shell.sceneryShown.Name != "JiaWood" {
			t.Fatalf("command Enter faded: fading %v opacity %v space %s", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryShown.Name)
		}
	})
	t.Run("reduce motion", func(t *testing.T) {
		shell, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
		chooseSpace(t, shell, app, "Jia Wood")
		if !shell.sceneryPhase.active() {
			t.Fatal("pointer Space selection did not begin a fade")
		}
		app.SetPreferences(ui.Preferences{ReduceMotion: true})
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 {
			t.Fatal("reducing motion did not finish the running fade")
		}
		chooseSpace(t, shell, app, "Bing Fire")
		if shell.sceneryPhase.active() || shell.sceneryOpacity != 0 || shell.sceneryShown.Name != "BingFire" {
			t.Fatalf("reduced motion faded: fading %v opacity %v space %s", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryShown.Name)
		}
	})
	t.Run("settings space reset keyboard", func(t *testing.T) {
		shell, model, app := newSceneryApp(t, "JiaWood", ui.Preferences{})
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
	})
	t.Run("light to dark", func(t *testing.T) {
		shell, model, app := newSceneryApp(t, "WuEarth", ui.Preferences{})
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
	})
}

func TestSettingsGalleryPointerCrossfadesTheVisibleScenery(t *testing.T) {
	shell, _, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
	openAppearanceSettings(t, shell, app)
	const x, y = 24, 700
	first := sceneryRGB(app, x, y)
	if err := app.Click("Space: Jia Wood"); err != nil {
		t.Fatal(err)
	}
	if got := sceneryRGB(app, x, y); got != first {
		t.Fatalf("opening scenery pixel %v, want outgoing pixel %v", got, first)
	}
	app.Advance(65 * time.Millisecond)
	mid := sceneryRGB(app, x, y)
	app.Advance(portrait.Motion.Scenery)
	last := sceneryRGB(app, x, y)
	if mid == first || mid == last || !pixelWithin(last, mustSpace(t, "JiaWood")) {
		t.Fatalf("Settings scenery start, middle, settled = %v, %v, %v", first, mid, last)
	}
}

func TestSettingsReturnsToThePhotographicWelcome(t *testing.T) {
	store := plateStore(t, map[string][3]uint8{"five_elements_light": {20, 40, 180}})
	_, _, app := newWelcomeApp(t, store, "welcome-settings", "FiveElements")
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
}

func TestWelcomePlateCrossfadesAndDropsAMissingPlate(t *testing.T) {
	store := plateStore(t, map[string][3]uint8{
		"five_elements_light": {20, 40, 180},
		"jia_wood_light":      {180, 40, 30},
		"bing_fire_light":     {20, 140, 40},
	})
	shell, model, app := newWelcomeApp(t, store, "welcome-plates", "FiveElements")
	if _, ok := store.Full("welcome-plates", mustSpace(t, "JiaWood"), false); !ok {
		t.Fatal("failed to warm Jia Wood")
	}
	probeX, probeY := plateProbe(t, app)
	before := sceneryRGB(app, probeX, probeY)
	if before == [3]uint8{255, 255, 255} {
		t.Fatal("warmed welcome plate did not paint")
	}
	model.Spaces[model.Workspace.Root] = "JiaWood"
	app.Frame()
	if !shell.sceneryPhase.active() || shell.sceneryOpacity != 1 || shell.sceneryFromPlate == nil {
		t.Fatalf("plate fade opening = fading %v opacity %v retained %v", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryFromPlate != nil)
	}
	if got := sceneryRGB(app, probeX, probeY); got != before {
		t.Fatalf("opening plate pixel %v, want the outgoing plate %v", got, before)
	}
	app.Advance(100 * time.Millisecond)
	if shell.sceneryOpacity <= 0 || shell.sceneryOpacity >= 1 || shell.sceneryFromPlate == nil {
		t.Fatalf("plate fade at 100ms = opacity %v retained %v", shell.sceneryOpacity, shell.sceneryFromPlate != nil)
	}
	app.Advance(portrait.Motion.Scenery)
	if shell.sceneryPhase.active() || shell.sceneryFromPlate != nil {
		t.Fatalf("settled plate fade leaked fading %v plate %v", shell.sceneryPhase.active(), shell.sceneryFromPlate != nil)
	}
	if _, ok := app.AccessByRole(ui.RoleImage, "Jia Wood welcome plate"); !ok {
		t.Fatal("settled welcome is missing Jia Wood's plate")
	}
	if got := sceneryRGB(app, probeX, probeY); got == before {
		t.Fatalf("settled plate pixel stayed on the outgoing color %v", got)
	}

	model.Spaces[model.Workspace.Root] = "WuEarth"
	app.Frame()
	if shell.sceneryPhase.active() || shell.sceneryFromPlate != nil {
		t.Fatalf("missing plate faded: fading %v retained %v", shell.sceneryPhase.active(), shell.sceneryFromPlate != nil)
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
	app.Frame()
	app.Advance(portrait.Motion.Scenery)
	if _, ok := app.AccessByRole(ui.RoleImage, "Bing Fire welcome plate"); !ok {
		t.Fatal("a stale load replaced the latest plate")
	}
	if shell.sceneryFromPlate != nil {
		t.Fatal("the latest plate kept the outgoing reference")
	}
}

func TestWelcomePlateCloseDropsTheFadeReference(t *testing.T) {
	store := plateStore(t, map[string][3]uint8{"five_elements_light": {20, 40, 180}, "jia_wood_light": {180, 40, 30}})
	shell, model, app := newWelcomeApp(t, store, "welcome-close", "FiveElements")
	if _, ok := store.Full("welcome-close", mustSpace(t, "JiaWood"), false); !ok {
		t.Fatal("failed to warm Jia Wood")
	}
	model.Spaces[model.Workspace.Root] = "JiaWood"
	app.Frame()
	if shell.sceneryFromPlate == nil {
		t.Fatal("the fade did not retain the outgoing plate")
	}
	shell.releasePlates()
	shell.clearSceneryFade()
	if shell.sceneryFromPlate != nil || shell.shownPlate != nil || shell.sceneryPhase.active() {
		t.Fatal("closing the window kept a plate or fade")
	}
}

func TestTwoShellsFadeIndependently(t *testing.T) {
	left, leftModel, leftApp := newSceneryApp(t, "FiveElements", ui.Preferences{})
	right, rightModel, rightApp := newSceneryApp(t, "FiveElements", ui.Preferences{})
	leftModel.Spaces[leftModel.Workspace.Root] = "JiaWood"
	rightModel.Spaces[rightModel.Workspace.Root] = "BingFire"
	leftApp.Frame()
	rightApp.Frame()
	if left.sceneryFrom.Name != "FiveElements" || right.sceneryFrom.Name != "FiveElements" {
		t.Fatalf("opening from = %s and %s", left.sceneryFrom.Name, right.sceneryFrom.Name)
	}
	if left.sceneryShown.Name != "JiaWood" || right.sceneryShown.Name != "BingFire" {
		t.Fatalf("targets = %s and %s", left.sceneryShown.Name, right.sceneryShown.Name)
	}
	leftApp.Advance(100 * time.Millisecond)
	if left.sceneryOpacity <= 0 || left.sceneryOpacity >= 1 {
		t.Fatalf("left opacity = %v", left.sceneryOpacity)
	}
	if right.sceneryOpacity != 1 || right.sceneryShown.Name != "BingFire" || right.sceneryFrom.Name != "FiveElements" {
		t.Fatalf("right shell followed the left fade: opacity %v shown %s from %s", right.sceneryOpacity, right.sceneryShown.Name, right.sceneryFrom.Name)
	}
	leftX, leftY := sceneryGap(t, leftApp)
	rightX, rightY := sceneryGap(t, rightApp)
	leftGap := sceneryRGB(leftApp, leftX, leftY)
	rightGap := sceneryRGB(rightApp, rightX, rightY)
	if leftGap == rightGap {
		t.Fatalf("both windows painted %v", leftGap)
	}
}

func TestRapidSpaceChangesSettleOnTheLatest(t *testing.T) {
	for _, screen := range []string{"Workspace", "Settings"} {
		t.Run(screen, func(t *testing.T) {
			shell, model, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
			x, y := sceneryGap(t, app)
			selectSpace := func(name, _ string) {
				model.Spaces[model.Workspace.Root] = name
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
			if shell.sceneryPhase.active() || shell.sceneryShown.Name != "WuEarth" || shell.sceneryFromPlate != nil || !pixelWithin(pixel(), mustSpace(t, "WuEarth")) {
				t.Fatalf("rapid selection settled at %v with a running fade = %v", pixel(), shell.sceneryPhase.active())
			}
		})
	}
}

func TestSettingsKeepsTheRunningSpaceTransition(t *testing.T) {
	shell, model, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
	model.Spaces[model.Workspace.Root] = "BingFire"
	app.Frame()
	app.Advance(50 * time.Millisecond)
	const x, y = 24, 700
	before := sceneryRGB(app, x, y)
	openAppearanceSettings(t, shell, app)
	if got := sceneryRGB(app, x, y); got != before || !shell.sceneryPhase.active() {
		t.Fatalf("opening Settings changed the running scenery from %v to %v", before, got)
	}
}

func TestWuEarthToJiEarthKeepsSidebarContrast(t *testing.T) {
	wu, _ := portrait.SpaceNamed("WuEarth")
	ji, _ := portrait.SpaceNamed("JiEarth")
	if wu.Light.To != ui.Hex("#E2C17C") {
		t.Fatalf("Wu Earth bottom = %v, want #E2C17C", wu.Light.To)
	}
	shell, _, app := newSceneryApp(t, "WuEarth", ui.Preferences{})
	chooseSpace(t, shell, app, "Ji Earth")
	checkContrastFrame(t, app, shell, wu, ji, "opening")
	app.Advance(100 * time.Millisecond)
	checkContrastFrame(t, app, shell, wu, ji, "100ms")
	app.Advance(portrait.Motion.Scenery)
	checkContrastFrame(t, app, shell, wu, ji, "settled")
}

func checkContrastFrame(t *testing.T, app *ui.Tester, shell *Shell, wu, ji portrait.Space, name string) {
	t.Helper()
	opacity := shell.sceneryOpacity
	oldMid := wu.Light.From.Mix(wu.Light.To, 0.64).Mix(portrait.Colors.Ink, 0.06)
	newMid := ji.Light.From.Mix(ji.Light.To, 0.64).Mix(portrait.Colors.Ink, 0.06)
	mid := oldMid.Mix(newMid, 1-opacity)
	oldBottom := wu.Light.To.Mix(portrait.Colors.Ink, 0.06)
	newBottom := ji.Light.To.Mix(portrait.Colors.Ink, 0.06)
	bot := oldBottom.Mix(newBottom, 1-opacity)
	ink, ink2, accent := portrait.Colors.Ink, portrait.Colors.Ink2, portrait.Colors.Accent
	for _, ground := range []struct {
		name  string
		color ui.Color
	}{{"mid", mid}, {"to", bot}} {
		if got := tokenContrast(ink, ground.color); got < 7 {
			t.Errorf("%s %s Ink contrast = %.4f, want >= 7", name, ground.name, got)
		}
		if got := tokenContrast(ink2, ground.color); got < 4.5 {
			t.Errorf("%s %s Ink2 contrast = %.4f, want >= 4.5", name, ground.name, got)
		}
		if got := tokenContrast(accent, portrait.Colors.Paper); got < 4.5 {
			t.Errorf("%s %s accent on paper = %.4f, want >= 4.5", name, ground.name, got)
		}
		if got := tokenContrast(accent, portrait.Materials.Raised.From); got < 4.5 {
			t.Errorf("%s %s accent on Raised = %.4f, want >= 4.5", name, ground.name, got)
		}
	}
	if opacity == 1 {
		if got := tokenContrast(accent, wu.Light.To); got >= 4.5 {
			t.Errorf("bare accent on #E2C17C = %.4f, the worst ground should miss 4.5", got)
		}
		if got := tokenContrast(accent, wu.Light.From.Mix(wu.Light.To, 0.64)); got >= 4.5 {
			t.Errorf("bare accent on the gradient middle = %.4f, want it below 4.5", got)
		}
	}
	row, ok := app.AccessByRole(ui.RoleTreeItem, "One.md")
	if !ok {
		t.Fatal("missing the selected file row")
	}
	iconSlot := ui.Rect{X: row.Bounds.X, Y: row.Bounds.Y, W: 32, H: row.Bounds.H}
	if rectHasPaper(app, iconSlot) {
		t.Errorf("%s selected file icon slot %v still has a paper-backed icon", name, iconSlot)
	}
	editedRow, ok := app.AccessByRole(ui.RoleTreeItem, "Edited.md")
	if !ok {
		t.Fatal("missing the edited file row")
	}
	badgeSlot := ui.Rect{X: editedRow.Bounds.X + editedRow.Bounds.W - 60, Y: editedRow.Bounds.Y, W: 60, H: editedRow.Bounds.H}
	if !rectHasPaper(app, badgeSlot) {
		t.Errorf("%s Edited status badge %v is not sitting on paper", name, badgeSlot)
	}
	tab, ok := app.AccessByRole(ui.RoleTab, "One.md")
	if !ok {
		t.Fatal("missing the selected document tab")
	}
	if !rectHasPaper(app, tab.Bounds) {
		t.Errorf("%s selected tab is not sitting on an opaque sheet", name)
	}
}

func rectHasPaper(app *ui.Tester, bounds ui.Rect) bool {
	img := app.Image()
	x0, y0 := int(bounds.X), int(bounds.Y)
	x1, y1 := int(bounds.X+bounds.W), int(bounds.Y+bounds.H)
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

func newSceneryApp(t *testing.T, space string, prefs ui.Preferences) (*Shell, *Model, *ui.Tester) {
	t.Helper()
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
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
	var shell Shell
	app := ui.NewTesterWith(func(c *ui.Context) {
		shell.Draw(c, *model, Actions{
			SetSpace: func(name string) { model.Spaces[root] = name },
			SetPreference: func(key, value string) {
				if key == spacePreference+root {
					model.Spaces[root] = value
				}
			},
			SetAppearance: func(appearance portrait.Appearance) { model.Appearance = appearance },
		}, Slots{})
	}, 1280, 820, ui.TesterOptions{Preferences: prefs})
	app.Frame()
	return &shell, model, app
}

func newWelcomeApp(t *testing.T, store *plates.Store, windowID, space string) (*Shell, *Model, *ui.Tester) {
	t.Helper()
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	root := "/library"
	named, _ := portrait.SpaceNamed(space)
	if _, ok := store.Full(windowID, named, false); !ok {
		t.Fatal("failed to warm the opening plate")
	}
	model := &Model{
		Workspace: workspace.WorkspaceSnapshot{Page: workspace.WindowPageHome, Kind: "folder", Name: "Library", Root: root},
		Spaces:    map[string]string{root: space},
	}
	shell := &Shell{Plates: store, WindowID: windowID}
	app := ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, *model, Actions{SetSpace: func(name string) { model.Spaces[root] = name }}, Slots{})
	}, 1280, 820)
	app.Frame()
	return shell, model, app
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
	from := space.Light.From.Mix(ui.Hex("#1D1B1C"), 0.06)
	to := space.Light.To.Mix(ui.Hex("#1D1B1C"), 0.06)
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

func tokenContrast(a, b ui.Color) float64 {
	l1, l2 := relativeLuminance(a), relativeLuminance(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func relativeLuminance(c ui.Color) float64 {
	linear := func(channel float64) float64 {
		if channel <= 0.04045 {
			return channel / 12.92
		}
		return math.Pow((channel+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(float64(c.R)/255) + 0.7152*linear(float64(c.G)/255) + 0.0722*linear(float64(c.B)/255)
}
