package nativeui

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestHomeWorkspaceEntryRequiresExplicitPresentationAndSettles(t *testing.T) {
	for _, tc := range []struct {
		name     string
		explicit bool
	}{
		{name: "explicit Home to Workspace presentation", explicit: true},
		{name: "page state without presentation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell, model, app := newHomeWorkspaceEntryApp(t, "metal-water-explicit", "MetalWater", false, ui.Preferences{}, true)
			if tc.explicit {
				shell.queueHomeWorkspaceEntry()
			}
			showHomeWorkspaceEntryTarget(model)
			app.Frame()
			if tc.explicit {
				if !shell.homeEntryPhase.active() || shell.homeEntryOpacity != 1 || shell.homeEntryPlate == nil {
					t.Fatalf("opening entry = active %v opacity %v plate %v", shell.homeEntryPhase.active(), shell.homeEntryOpacity, shell.homeEntryPlate != nil)
				}
				if got := shell.Plates.WindowFullCount(shell.WindowID); got != 1 {
					t.Fatalf("opening full plates = %d, want the existing cover slot", got)
				}
				gapX, gapY := sceneryGap(t, app)
				openingPixel := sceneryRGB(app, gapX, gapY)
				mustWelcomeAccess(t, app, ui.RoleMain, "Document")
				mustWelcomeAccess(t, app, ui.RoleNavigation, "Workspace navigation")
				if err := app.Click("Markdown source"); err != nil {
					t.Fatal(err)
				}
				app.Type("first frame")
				if got := *model.DocumentText; got != "first frame" {
					t.Fatalf("first-frame input = %q", got)
				}
				app.Advance(portrait.Motion.Scenery / 2)
				if shell.homeEntryOpacity <= 0 || shell.homeEntryOpacity >= 1 {
					t.Fatalf("entry opacity at midpoint = %v", shell.homeEntryOpacity)
				}
				middlePixel := sceneryRGB(app, gapX, gapY)
				app.Advance(portrait.Motion.Scenery + 20*time.Millisecond)
				if shell.homeEntryPhase.active() || shell.homeEntryPlate != nil || shell.homeEntryOpacity != 0 {
					t.Fatalf("settled entry = active %v opacity %v plate %v", shell.homeEntryPhase.active(), shell.homeEntryOpacity, shell.homeEntryPlate != nil)
				}
				if got := shell.Plates.WindowFullCount(shell.WindowID); got != 0 {
					t.Fatalf("settled full plates = %d, want 0", got)
				}
				settledPixel := sceneryRGB(app, gapX, gapY)
				if openingPixel == settledPixel || middlePixel == openingPixel || middlePixel == settledPixel {
					t.Fatalf("entry pixels opening %v middle %v settled %v", openingPixel, middlePixel, settledPixel)
				}
				if !pixelWithin(settledPixel, mustSpace(t, "MetalWater")) {
					t.Fatalf("settled pixel %v is not the target Space gradient", settledPixel)
				}
				return
			}
			if shell.homeEntryPhase.active() || shell.homeEntryPlate != nil {
				t.Fatal("an ordinary page update started the entry transition")
			}
			if got := shell.Plates.WindowFullCount(shell.WindowID); got != 0 {
				t.Fatalf("ordinary page update retained %d full plates", got)
			}
		})
	}
}

func TestHomeWorkspaceEntrySurvivesWorkspaceFrameBeforePresentation(t *testing.T) {
	shell, model, app := newHomeWorkspaceEntryApp(t, "metal-water-ordered-events", "MetalWater", false, ui.Preferences{}, true)
	model.Workspace.Page = workspace.WindowPageWorkspace
	model.Workspace.HomePresentationPending = true
	app.Frame()
	if shell.homeEntryPhase.active() {
		t.Fatal("Workspace state started the transition before the explicit presentation")
	}
	if got := shell.Plates.WindowFullCount(shell.WindowID); got != 1 {
		t.Fatalf("Workspace frame released the source plate before presentation: slots = %d", got)
	}
	gapX, gapY := sceneryGap(t, app)
	heldPixel := sceneryRGB(app, gapX, gapY)
	model.Workspace.HomePresentationPending = false
	shell.queueHomeWorkspaceEntry()
	app.Frame()
	if !shell.homeEntryPhase.active() || shell.homeEntryPlate == nil {
		t.Fatal("explicit FromHome presentation did not start the ordered entry transition")
	}
	if got := shell.Plates.WindowFullCount(shell.WindowID); got != 1 {
		t.Fatalf("opening ordered transition retained %d plates, want 1", got)
	}
	if openingPixel := sceneryRGB(app, gapX, gapY); openingPixel != heldPixel {
		t.Fatalf("starting the fade changed the background from %v to %v", heldPixel, openingPixel)
	}
	app.Advance(portrait.Motion.Scenery + 20*time.Millisecond)
	if shell.homeEntryPhase.active() || shell.homeEntryPlate != nil {
		t.Fatal("ordered transition did not settle")
	}
	if got := shell.Plates.WindowFullCount(shell.WindowID); got != 0 {
		t.Fatalf("settled ordered transition retained %d plates", got)
	}
	if settledPixel := sceneryRGB(app, gapX, gapY); settledPixel == heldPixel {
		t.Fatalf("the fade never left the held background %v", heldPixel)
	}
}

func TestHomeWorkspaceEntryRapidReturnKeepsTheWelcomePlate(t *testing.T) {
	shell, model, app := newHomeWorkspaceEntryApp(t, "rapid-home-return", "MetalWater", false, ui.Preferences{}, true)
	plate := shell.shownPlate
	shell.queueHomeWorkspaceEntry()
	showHomeWorkspaceEntryTarget(model)
	app.Frame()
	app.Advance(portrait.Motion.Scenery / 2)
	if !shell.homeEntryPhase.active() {
		t.Fatal("the return needs to interrupt a running fade")
	}
	model.Workspace.Page = workspace.WindowPageHome
	app.Frame()
	mustWelcomeAccess(t, app, ui.RoleImage, mustSpace(t, "MetalWater").Label+" welcome plate")
	if shell.shownPlate != plate || shell.homeEntryPhase.active() || shell.homeEntryPlate != nil {
		t.Fatal("returning Home replaced the live plate or kept the interrupted fade")
	}
	if got := shell.Plates.WindowFullCount(shell.WindowID); got != 1 {
		t.Fatalf("returned Home kept %d plate slots, want 1", got)
	}
}

func TestHomeSettingsReturnsFocusToItsKeyboardOpener(t *testing.T) {
	_, _, app := newHomeWorkspaceEntryApp(t, "home-settings-return", "MetalWater", false, ui.Preferences{}, true)
	for range 12 {
		if app.Focused("Settings") {
			break
		}
		app.Key(0, ui.KeyTab)
	}
	if !app.Focused("Settings") {
		t.Fatal("Tab did not reach the Home settings button")
	}
	for range 2 {
		app.Key(0, ui.KeyEnter)
		mustWelcomeAccess(t, app, ui.RoleMain, "Settings")
		app.Key(0, ui.KeyEscape)
		mustWelcomeAccess(t, app, ui.RoleMain, "Document")
		if !app.Focused("Settings") {
			t.Fatal("closing Settings did not return focus to its Home opener")
		}
	}
}

func TestHomeWorkspaceEntryDirectFallbacks(t *testing.T) {
	for _, tc := range []struct {
		name     string
		prefs    ui.Preferences
		keyboard bool
		target   string
		setPrefs bool
	}{
		{name: "keyboard", keyboard: true, target: "MetalWater"},
		{name: "reduce motion", prefs: ui.Preferences{ReduceMotion: true}, target: "MetalWater"},
		{name: "high contrast", prefs: ui.Preferences{HighContrast: true}, target: "MetalWater", setPrefs: true},
		{name: "different Space uses normal scenery transition", target: "JiaWood"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell, model, app := newHomeWorkspaceEntryApp(t, "metal-water-fallback", "MetalWater", false, ui.Preferences{}, true)
			if tc.setPrefs {
				app.SetPreferences(tc.prefs)
			} else if tc.prefs.ReduceMotion {
				app.SetPreferences(tc.prefs)
			}
			shell.noteHomeWorkspaceTrigger(tc.keyboard)
			shell.queueHomeWorkspaceEntry()
			model.Spaces[model.Workspace.Root] = tc.target
			showHomeWorkspaceEntryTarget(model)
			app.Frame()
			if shell.homeEntryPhase.active() || shell.homeEntryPlate != nil || shell.homeEntryOpacity != 0 {
				t.Fatalf("fallback started entry: active %v opacity %v plate %v", shell.homeEntryPhase.active(), shell.homeEntryOpacity, shell.homeEntryPlate != nil)
			}
			mustWelcomeAccess(t, app, ui.RoleMain, "Document")
			if tc.target != "MetalWater" && !shell.sceneryPhase.active() {
				t.Fatal("changing Space did not use the ordinary scenery transition")
			}
			if tc.target == "MetalWater" {
				if got := shell.Plates.WindowFullCount(shell.WindowID); got != 0 {
					t.Fatalf("direct fallback retained %d full plates", got)
				}
			}
		})
	}
}

func TestHomeWorkspaceEntryMissingPlateAndBusySlotsLandDirectly(t *testing.T) {
	t.Run("missing plate", func(t *testing.T) {
		shell, model, app := newHomeWorkspaceEntryApp(t, "metal-water-missing", "MetalWater", false, ui.Preferences{}, false)
		shell.queueHomeWorkspaceEntry()
		showHomeWorkspaceEntryTarget(model)
		app.Frame()
		if shell.homeEntryPhase.active() || shell.homeEntryPlate != nil {
			t.Fatal("missing source plate started an entry")
		}
		mustWelcomeAccess(t, app, ui.RoleMain, "Document")
	})
	t.Run("process slots busy", func(t *testing.T) {
		store := plateStore(t, map[string][3]uint8{"metal_water_light": {20, 90, 140}})
		space := mustSpace(t, "MetalWater")
		for _, id := range []string{"occupied-1", "occupied-2", "occupied-3", "occupied-4"} {
			if _, ok := store.Full(id, space, false); !ok {
				t.Fatalf("failed to occupy %s", id)
			}
			store.SetWindowActive(id, plates.Key{Base: space.PlateBase, Dark: false})
		}
		const windowID = "metal-water-busy"
		model := homeWorkspaceEntryModel("MetalWater", false)
		text := ""
		model.DocumentText = &text
		shell := &Shell{Plates: store, WindowID: windowID}
		app := ui.NewTester(func(c *ui.Context) {
			shell.Draw(c, model.Model, Actions{}, homeWorkspaceEntrySlots(model.DocumentText))
		}, 1280, 820)
		app.Frame()
		if shell.plate.phase != plateSlotsBusy {
			t.Fatalf("Home plate phase = %s, want slots busy", shell.plate.phase)
		}
		shell.queueHomeWorkspaceEntry()
		showHomeWorkspaceEntryTarget(&model)
		app.Frame()
		if shell.homeEntryPhase.active() || shell.homeEntryPlate != nil {
			t.Fatal("busy cache started an entry")
		}
		if got := store.WindowFullCount(windowID); got != 0 {
			t.Fatalf("busy window acquired %d slots", got)
		}
		mustWelcomeAccess(t, app, ui.RoleMain, "Document")
	})
}

func TestHomeWorkspaceEntryRealPlateFileContrast(t *testing.T) {
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			t.Run(space.Name+"/"+appearance, func(t *testing.T) {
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

func TestHomeWorkspaceEntryMatchesDarkPlateIdentity(t *testing.T) {
	shell, model, app := newHomeWorkspaceEntryApp(t, "metal-water-dark", "MetalWater", true, ui.Preferences{}, true)
	shell.queueHomeWorkspaceEntry()
	showHomeWorkspaceEntryTarget(model)
	app.Frame()
	if !shell.homeEntryPhase.active() || !shell.homeEntryDark || shell.homeEntrySpace.PlateBase != "metal_water" {
		t.Fatalf("dark entry identity = active %v dark %v base %q", shell.homeEntryPhase.active(), shell.homeEntryDark, shell.homeEntrySpace.PlateBase)
	}
	app.Advance(portrait.Motion.Scenery + 20*time.Millisecond)
	if got := shell.Plates.WindowFullCount(shell.WindowID); got != 0 {
		t.Fatalf("settled dark entry retained %d plates", got)
	}
}

type homeWorkspaceEntryFixture struct {
	Model
	DocumentText *string
}

func newHomeWorkspaceEntryApp(t *testing.T, windowID, spaceName string, dark bool, prefs ui.Preferences, withPlate bool) (*Shell, *homeWorkspaceEntryFixture, *ui.Tester) {
	t.Helper()
	files := map[string][3]uint8{}
	if withPlate {
		suffix := "_light"
		if dark {
			suffix = "_dark"
		}
		files["metal_water"+suffix] = [3]uint8{20, 90, 140}
		files["jia_wood"+suffix] = [3]uint8{40, 120, 70}
	}
	store := plateStore(t, files)
	model := homeWorkspaceEntryModel(spaceName, dark)
	text := ""
	model.DocumentText = &text
	shell := &Shell{Plates: store, WindowID: windowID}
	if withPlate {
		if _, ok := store.Full(windowID, mustSpace(t, spaceName), dark); !ok {
			t.Fatal("failed to warm the Home plate")
		}
	}
	app := ui.NewTesterWith(func(c *ui.Context) {
		shell.Draw(c, model.Model, Actions{}, homeWorkspaceEntrySlots(model.DocumentText))
	}, 1280, 820, ui.TesterOptions{Preferences: prefs})
	app.Frame()
	if withPlate {
		mustWelcomeAccess(t, app, ui.RoleImage, mustSpace(t, spaceName).Label+" welcome plate")
	}
	return shell, &model, app
}

func homeWorkspaceEntryModel(spaceName string, dark bool) homeWorkspaceEntryFixture {
	root := "/library"
	model := Model{
		Workspace: workspace.WorkspaceSnapshot{
			Page: workspace.WindowPageHome, Kind: "folder", Name: "Library", Root: root, ActiveID: "doc",
			Documents: []workspace.DocumentInfo{{ID: "doc", Name: "Notes.md", Path: root + "/Notes.md", ViewMode: "markdown"}},
		},
		Spaces: map[string]string{root: spaceName},
	}
	if dark {
		model.Appearance = portrait.Dark
	}
	return homeWorkspaceEntryFixture{Model: model}
}

func homeWorkspaceEntrySlots(text *string) Slots {
	return Slots{Document: func(c *ui.Context) {
		ui.TextInputBase(c.Key("document"), text).Label("Markdown source")
	}}
}

func showHomeWorkspaceEntryTarget(model *homeWorkspaceEntryFixture) {
	model.Workspace.Page = workspace.WindowPageWorkspace
}
