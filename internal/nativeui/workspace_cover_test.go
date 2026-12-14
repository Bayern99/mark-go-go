package nativeui

import (
	"fmt"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func coverWorkspaceModel() Model {
	return Model{
		Workspace: workspace.WorkspaceSnapshot{Page: workspace.WindowPageWorkspace, Kind: "folder", Root: "/library", Name: "Library"},
		Spaces:    map[string]string{"/library": portrait.DefaultSpace.Name},
	}
}

func TestWorkspaceCoverReusesHomePlateAndReleasesItWhenADocumentOpens(t *testing.T) {
	for _, tc := range []struct {
		name  string
		prefs ui.Preferences
	}{
		{name: "pointer transition"},
		{name: "reduced motion", prefs: ui.Preferences{ReduceMotion: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := welcomeFixtureStore(t, true, true)
			shell := newPlateShell(store, "workspace-reuse")
			model := coverWorkspaceModel()
			model.Workspace.Page = workspace.WindowPageHome
			plate, ok := store.Full(shell.WindowID, portrait.DefaultSpace, false)
			if !ok {
				t.Fatal("fixture could not load the Home plate")
			}
			state := NewShellState(model)
			app := ui.NewTesterWith(func() { shell.Mount(state, Actions{}, Slots{}) }, 1280, 820, ui.TesterOptions{Preferences: tc.prefs})
			if shell.shownPlate != plate {
				t.Fatal("Home did not display the cached plate")
			}
			shell.queueHomeWorkspaceEntry()
			model.Workspace.Page = workspace.WindowPageWorkspace
			state.Apply(model)
			app.Frame()
			if !shell.workspaceCoverEnabled.Peek() || shell.workspaceCover.Peek() != plate || store.ReservedFullCount() != 0 {
				t.Fatal("the first workspace frame did not reuse the Home plate")
			}
			if shell.homeEntry.Peek().phase.active() == tc.prefs.ReduceMotion {
				t.Fatal("Home transition did not respect Reduce Motion")
			}
			app.Advance(portrait.Motion.Scenery + 20*time.Millisecond)
			if shell.homeEntry.Peek().phase.active() || shell.workspaceCover.Peek() != plate || store.WindowFullCount(shell.WindowID) != 1 {
				t.Fatalf("after the transition: active=%t, reused=%t, cached=%d",
					shell.homeEntry.Peek().phase.active(), shell.workspaceCover.Peek() == plate, store.WindowFullCount(shell.WindowID))
			}
			model.Workspace.ActiveID = "notes"
			model.Workspace.Documents = []workspace.DocumentInfo{{ID: "notes", Name: "Notes.md", ViewMode: "preview"}}
			state.Apply(model)
			app.Frame()
			if shell.workspaceCoverEnabled.Peek() || shell.workspaceCover.Peek() != nil || store.WindowFullCount(shell.WindowID) != 0 {
				t.Fatal("opening a document kept the workspace cover or its full-size slot")
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestWorkspaceCoverFollowsTheCurrentAppearanceAndDiscardsAnAbandonedLoad(t *testing.T) {
	space := portrait.DefaultSpace
	lightName, darkName := space.PlateBase+"_light.jpg", space.PlateBase+"_dark.jpg"
	files := fstest.MapFS{
		lightName: {Data: solidJPEG(t, [3]uint8{20, 90, 140})},
		darkName:  {Data: solidJPEG(t, [3]uint8{120, 40, 20})},
	}
	ready := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(ready) })
	t.Cleanup(unblock)
	store := plates.New(delayedWelcomePlate{FS: files, name: lightName, ready: ready})
	shell := newPlateShell(store, "workspace-change-appearance")
	model := coverWorkspaceModel()
	state := NewShellState(model)
	app := ui.NewTester(func() { shell.Mount(state, Actions{}, Slots{}) }, 560, 550)
	if !shell.workspaceCoverEnabled.Peek() || shell.workspaceCover.Peek() != nil || shell.plate.phase != plateLoading {
		t.Fatalf("narrow workspace did not reserve the artwork while loading: phase=%v", shell.plate.phase)
	}
	model.Appearance = portrait.Dark
	state.Apply(model)
	app.Frame()
	awaitWelcomePlateResult(t, shell)
	app.Frame()
	dark := shell.workspaceCover.Peek()
	if dark == nil || !shell.plate.key.Dark {
		t.Fatal("the dark workspace did not get its own plate")
	}
	awaitRelease := watchWorkspaceCoverReservation(t, store)
	unblock()
	awaitRelease()
	app.Frame()
	if shell.workspaceCover.Peek() != dark || store.WindowFullCount(shell.WindowID) != 1 {
		t.Fatal("the late light result replaced the active dark plate or occupied a cache slot")
	}
	shell.OpenSettings("general")
	app.Frame()
	if shell.workspaceCoverEnabled.Peek() || shell.workspaceCover.Peek() != nil || store.WindowFullCount(shell.WindowID) != 0 {
		t.Fatal("Settings kept the workspace plate visible or pinned")
	}
	app.SetPreferences(ui.Preferences{ReduceTransparency: true})
	app.Key(0, ui.KeyEscape)
	if shell.workspaceCoverEnabled.Peek() || shell.workspaceCover.Peek() != nil || store.ReservedFullCount() != 0 {
		t.Fatal("Reduce Transparency launched a workspace cover load")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWorkspaceCoverWaitsForTheLastDocumentToClose(t *testing.T) {
	name := portrait.DefaultSpace.PlateBase + "_light.jpg"
	files := fstest.MapFS{
		name: {Data: solidJPEG(t, [3]uint8{20, 90, 140})},
		portrait.DefaultSpace.PlateBase + "_dark.jpg": {Data: solidJPEG(t, [3]uint8{120, 40, 20})},
	}
	ready := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(ready) })
	t.Cleanup(unblock)
	store := plates.New(delayedWelcomePlate{FS: files, name: name, ready: ready})
	shell := newPlateShell(store, "workspace-open-document")
	model := coverWorkspaceModel()
	state := NewShellState(model)
	app := ui.NewTester(func() { shell.Mount(state, Actions{}, Slots{}) }, 960, 720)
	if shell.plate.phase != plateLoading {
		t.Fatal("test must start while an empty workspace awaits its cover")
	}
	model.Workspace.ActiveID = "notes"
	model.Workspace.Documents = []workspace.DocumentInfo{{ID: "notes", Name: "Notes.md", ViewMode: "preview"}}
	state.Apply(model)
	app.Frame()
	awaitRelease := watchWorkspaceCoverReservation(t, store)
	unblock()
	awaitRelease()
	app.Frame()
	if shell.workspaceCoverEnabled.Peek() || shell.workspaceCover.Peek() != nil || store.WindowFullCount(shell.WindowID) != 0 {
		t.Fatal("an abandoned cover decode occupied a full-size slot after opening a document")
	}
	model.Workspace.ActiveID, model.Workspace.Documents = "", nil
	state.Apply(model)
	app.Frame()
	awaitWelcomePlateResult(t, shell)
	app.Frame()
	if !shell.workspaceCoverEnabled.Peek() || shell.workspaceCover.Peek() == nil || store.WindowFullCount(shell.WindowID) != 1 {
		t.Fatal("closing the last document did not restore the workspace cover")
	}
	uitest.AssertReactiveClean(t, app)
}

func watchWorkspaceCoverReservation(t *testing.T, store *plates.Store) func() {
	t.Helper()
	const budget = 4
	if store.ReservedFullCount() != 1 {
		t.Fatal("test needs one outstanding cover reservation")
	}
	space := portrait.DefaultSpace
	for i := store.FullCount() + store.ReservedFullCount(); i < budget; i++ {
		id := fmt.Sprintf("cover-budget-%d", i)
		if _, ok := store.Full(id, space, true); !ok {
			t.Fatal("could not fill the remaining cover slots")
		}
		store.SetWindowActive(id, plates.Key{Base: space.PlateBase, Dark: true})
		t.Cleanup(func() { store.ReleaseWindow(id) })
	}
	free := make(chan struct{})
	if _, busy := store.TryPrefetch("cover-observer", space, true, nil, func() { close(free) }); !busy {
		t.Fatal("the abandoned decode did not hold its reservation")
	}
	t.Cleanup(func() { store.ReleaseWindow("cover-observer") })
	return func() {
		t.Helper()
		select {
		case <-free:
		case <-time.After(feedbackTimeout(t)):
			t.Fatal("the abandoned decode did not release its reservation")
		}
	}
}

func TestWorkspaceCoverLeavesTheFolderAndCommandsVisible(t *testing.T) {
	store := plateStore(t, map[string][3]uint8{"five_elements_light": {240, 242, 247}})
	shell := newPlateShell(store, "workspace-heading")
	t.Cleanup(func() { store.ReleaseWindow(shell.WindowID) })
	model := coverWorkspaceModel()
	model.Appearance = portrait.Light
	if _, ok := store.Full(shell.WindowID, portrait.DefaultSpace, false); !ok {
		t.Fatal("missing fixture background")
	}
	created := 0
	actions := Actions{NewDocument: func() { created++ }}
	app := ui.NewTester(func() { shell.MountModel(model, actions, Slots{}) }, 1280, 820)
	for _, size := range [][2]int{{1280, 820}, {480, 360}} {
		app.Resize(float32(size[0]), float32(size[1]))
		app.Frame()
		title, ok := app.AccessByRole(ui.RoleHeading, model.Workspace.Name)
		if !ok || title.Offscreen {
			t.Fatal("workspace title missing")
		}
		img := app.Image()
		ink := 0
		r := title.Bounds
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				col := img.RGBAAt(x, y)
				if col.A > 0 && int(col.R)+int(col.G)+int(col.B) < 420 {
					ink++
				}
			}
		}
		if ink < 50 {
			t.Fatalf("artwork covered the title at %v", size)
		}
		const command = "Open the Command Bar"
		if err := app.Click(command); err != nil {
			t.Fatal(err)
		}
		if _, ok := app.AccessByRole(ui.RoleDialog, "Command Bar"); !ok {
			t.Fatal("workspace command button did not open search")
		}
		app.Key(0, ui.KeyEscape)
		if !app.Focused(command) {
			t.Fatal("Escape lost the command button in the workspace")
		}
		if err := app.Click("New Document"); err != nil {
			t.Fatal(err)
		}
	}
	if created != 2 {
		t.Fatalf("New Document ran %d times", created)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSmallWorkspaceCoversDoNotBlockAnotherWindow(t *testing.T) {
	space := portrait.DefaultSpace
	store := plates.NewFromResources("../../resources/plates")
	if _, ok := store.Thumb(space, false); !ok {
		t.Fatal("missing thumbnail")
	}
	model := coverWorkspaceModel()
	model.Preferences = map[string]string{artPreference: "title"}
	var first *ui.Tester
	var firstShell *Shell
	for i := range 4 {
		shell := newPlateShell(store, fmt.Sprintf("narrow-%d", i))
		t.Cleanup(func() { store.ReleaseWindow(shell.WindowID) })
		if _, ok := store.Full(shell.WindowID, space, false); !ok {
			t.Fatal("missing test cover")
		}
		app := ui.NewTester(func() { shell.MountModel(model, Actions{}, Slots{}) }, 480, 360)
		app.Frame()
		t.Cleanup(func() { uitest.AssertReactiveClean(t, app) })
		if i == 0 {
			first, firstShell = app, shell
		}
	}
	if _, ok := store.Full("large", space, false); !ok {
		t.Fatal("four thumbnail-sized workspaces prevented a full-sized window from displaying its cover")
	}
	t.Cleanup(func() { store.ReleaseWindow("large") })
	first.Resize(1280, 820)
	first.Frame()
	awaitWelcomePlateResult(t, firstShell)
	first.Frame()
	if cover := firstShell.workspaceCover.Peek(); cover == nil || firstShell.platePainted != cover {
		t.Fatal("expanding the small workspace did not restore the full-sized image")
	}
}
