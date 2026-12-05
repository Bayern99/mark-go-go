package nativeui

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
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
	model.Workspace.HomePresentationPending = false
	shell.queueHomeWorkspaceEntry()
	app.Frame()
	if !shell.homeEntryPhase.active() || shell.homeEntryPlate == nil {
		t.Fatal("explicit FromHome presentation did not start the ordered entry transition")
	}
	if got := shell.Plates.WindowFullCount(shell.WindowID); got != 1 {
		t.Fatalf("opening ordered transition retained %d plates, want 1", got)
	}
	app.Advance(portrait.Motion.Scenery + 20*time.Millisecond)
	if shell.homeEntryPhase.active() || shell.homeEntryPlate != nil {
		t.Fatal("ordered transition did not settle")
	}
	if got := shell.Plates.WindowFullCount(shell.WindowID); got != 0 {
		t.Fatalf("settled ordered transition retained %d plates", got)
	}
}

func TestHomeWorkspaceEntryServicePresentationAfterWorkspaceFrame(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	host, _, w, app, _, _ := settingsOpenWorkspace(t)
	store := plateStore(t, map[string][3]uint8{"metal_water_light": {20, 90, 140}})
	space := mustSpace(t, "MetalWater")
	const windowID = "ordered-service-events"
	mygo.RunOnMain(func() {
		w.shell.closeSettings()
		w.shell.Plates = store
		w.shell.WindowID = windowID
		w.setPreference(spacePreference+w.snapshot.Root, space.Name)
		if _, ok := store.Full(w.shell.WindowID, space, false); !ok {
			t.Error("failed to warm the service Home plate")
		}
	})
	if err := host.ShowHome(w.ctx); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && !w.shell.settingsOpen })
	mygo.RunOnMain(func() {
		app.Frame()
		app.Frame()
	})
	if got := store.WindowFullCount(windowID); got != 1 {
		t.Fatalf("Home retained %d plates, want 1", got)
	}
	frameDone := make(chan struct{})
	var frameOnce sync.Once
	previousAfterWorkspaceChange := AfterWorkspaceChange
	AfterWorkspaceChange = func() {
		frameOnce.Do(func() {
			app.Frame()
			close(frameDone)
		})
	}
	t.Cleanup(func() { AfterWorkspaceChange = previousAfterWorkspaceChange })
	if err := host.Resume(w.ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-frameDone:
	case <-time.After(feedbackTimeout(t)):
		t.Fatal("Workspace notification did not draw before presentation")
	}
	if got := store.WindowFullCount(windowID); got != 1 {
		t.Fatalf("service Workspace frame released the source plate: slots = %d", got)
	}
	var started bool
	mygo.RunOnMain(func() {
		app.Frame()
		started = w.shell.homeEntryPhase.active() && w.shell.homeEntryPlate != nil
	})
	if !started {
		t.Fatal("service FromHome presentation did not start after the Workspace frame")
	}
	mygo.RunOnMain(func() { app.Advance(portrait.Motion.Scenery + 20*time.Millisecond) })
	if got := store.WindowFullCount(windowID); got != 0 {
		t.Fatalf("settled service transition retained %d plates", got)
	}
}

func TestHomeWorkspaceEntryKeyboardReturnSkipsFadeAfterHomeRedraw(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	checkHomeWorkspaceEntryInput(t, true)
}

func TestHomeWorkspaceEntryPointerClickKeepsFade(t *testing.T) {
	if !feedbackApp(t) {
		return
	}
	checkHomeWorkspaceEntryInput(t, false)
}

func checkHomeWorkspaceEntryInput(t *testing.T, keyboard bool) {
	t.Helper()
	host, _, w, app, _, _ := settingsOpenWorkspace(t)
	store := plateStore(t, map[string][3]uint8{"metal_water_light": {20, 90, 140}})
	space := mustSpace(t, "MetalWater")
	mygo.RunOnMain(func() {
		w.shell.closeSettings()
		w.shell.Plates = store
		w.shell.WindowID = "entry-input-" + t.Name()
		w.setPreference(spacePreference+w.snapshot.Root, space.Name)
		if _, ok := store.Full(w.shell.WindowID, space, false); !ok {
			t.Error("failed to warm the input Home plate")
		}
	})
	if err := host.ShowHome(w.ctx); err != nil {
		t.Fatal(err)
	}
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && !w.shell.settingsOpen })
	mygo.RunOnMain(func() {
		app.Frame()
		app.Frame()
		if keyboard {
			for range 24 {
				app.Key(0, ui.KeyTab)
				if app.Focused("Resume") {
					break
				}
			}
			if !app.Focused("Resume") {
				t.Error("Tab did not focus Resume")
				return
			}
			app.Key(0, ui.KeyEnter)
			if w.snapshot.Page != workspace.WindowPageHome {
				t.Error("Return presented Workspace before the intervening Home redraw")
				return
			}
			app.Frame()
		} else if err := app.Click("Resume"); err != nil {
			t.Error(err)
			return
		}
	})
	var started bool
	waitForFeedback(t, func() bool {
		if w.snapshot.Page != workspace.WindowPageWorkspace {
			return false
		}
		if w.shell.homeEntryPending {
			if !keyboard && w.shell.shownPlate == nil {
				t.Error("pointer presentation lost the shown plate before drawing")
			}
			app.Frame()
		}
		started = started || w.shell.homeEntryPhase.active() || w.shell.homeEntryPlate != nil
		return !w.shell.homeEntryPending && !w.shell.homeEntryHold
	})
	if keyboard && started {
		t.Error("keyboard Return played the photographic entry fade")
	}
	if !keyboard && !started {
		mygo.RunOnMain(func() {
			t.Errorf("pointer click did not play the photographic entry fade: active %v plate %v pending %v hold %v keyboard %v opacity %v", w.shell.homeEntryPhase.active(), w.shell.homeEntryPlate != nil, w.shell.homeEntryPending, w.shell.homeEntryHold, w.shell.homeEntryKeyboard, w.shell.homeEntryOpacity)
		})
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
