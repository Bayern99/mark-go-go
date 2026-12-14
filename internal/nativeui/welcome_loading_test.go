package nativeui

import (
	"io/fs"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

type delayedWelcomePlate struct {
	fs.FS
	name  string
	ready <-chan struct{}
}

func (d delayedWelcomePlate) Open(name string) (fs.File, error) {
	if name == d.name {
		<-d.ready
	}
	return d.FS.Open(name)
}

func TestWelcomeActionsStayInPlaceWhenTheBackgroundArrives(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "cold startup"
		if dark {
			name = "switch to a cold appearance"
		}
		t.Run(name, func(t *testing.T) {
			const windowID = "welcome-ready-before-background"
			space := portrait.DefaultSpace
			lightName, darkName := space.PlateBase+"_light.jpg", space.PlateBase+"_dark.jpg"
			files := fstest.MapFS{
				lightName: {Data: solidJPEG(t, [3]uint8{20, 90, 140})},
				darkName:  {Data: solidJPEG(t, [3]uint8{100, 60, 20})},
			}
			pendingName := lightName
			if dark {
				pendingName = darkName
			}
			pending := make(chan struct{})
			unblock := sync.OnceFunc(func() { close(pending) })
			t.Cleanup(unblock)
			store := plates.New(delayedWelcomePlate{FS: files, name: pendingName, ready: pending})
			if dark {
				if _, ok := store.Full(windowID, space, false); !ok {
					t.Fatal("failed to warm the outgoing plate")
				}
			}
			shell := Shell{Plates: store, WindowID: windowID}
			model := homeModel()
			state := NewShellState(model)
			opened, created := 0, 0
			app := ui.NewTester(func() {
				shell.Mount(state, Actions{OpenFolder: func() { opened++ }, NewDocument: func() { created++ }}, Slots{})
			}, 1280, 820)
			plateName := space.Label + " welcome plate"
			probeX, probeY := 1220, 770
			outgoing := welcomeRGB(app.Image(), probeX, probeY)
			if dark {
				mustWelcomeAccess(t, app, ui.RoleImage, plateName)
				model.Appearance = portrait.Dark
				state.Apply(model)
				app.Frame()
			}
			if _, ok := app.AccessByRole(ui.RoleImage, plateName); ok || shell.plate.phase != plateLoading {
				t.Fatal("home did not show the pending state before the requested plate was ready")
			}
			paper := welcomeRGB(app.Image(), probeX, probeY)
			if dark && paper == outgoing || !dark && paper != [3]uint8{255, 255, 255} {
				t.Fatalf("pending stage pixel = %v, outgoing pixel = %v", paper, outgoing)
			}
			title, ok := app.Find("A Place for Your Markdown")
			if !ok {
				t.Fatal("first layout omitted the finished welcome title")
			}
			open := mustWelcomeAccess(t, app, ui.RoleButton, "Open Folder").Bounds
			create := mustWelcomeAccess(t, app, ui.RoleButton, "New Document").Bounds
			if err := app.Click("Open Folder"); err != nil || opened != 1 {
				t.Fatalf("Open Folder during loading ran %d times: %v", opened, err)
			}
			for i := 0; i < 12 && !app.Focused("New Document"); i++ {
				app.Key(0, ui.KeyTab)
			}
			if !app.Focused("New Document") {
				t.Fatal("Tab could not reach New Document while waiting for the plate")
			}

			unblock()
			awaitWelcomePlateResult(t, &shell)
			app.Frame()
			mustWelcomeAccess(t, app, ui.RoleImage, plateName)
			if got := welcomeRGB(app.Image(), probeX, probeY); got == paper || dark && got == outgoing {
				t.Fatalf("finished stage pixel = %v, want the new background", got)
			}
			if after, _ := app.Find("A Place for Your Markdown"); after != title ||
				mustWelcomeAccess(t, app, ui.RoleButton, "Open Folder").Bounds != open ||
				mustWelcomeAccess(t, app, ui.RoleButton, "New Document").Bounds != create {
				t.Fatal("the background moved the welcome title or actions")
			}
			if !app.Focused("New Document") {
				t.Fatal("the background took focus from New Document")
			}
			app.Key(0, ui.KeyEnter)
			if created != 1 {
				t.Fatalf("Return after loading created %d documents, want 1", created)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestWelcomeKeepsTheFocusedActionAfterAnImageFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{name: "missing image"},
		{name: "corrupt image", data: []byte("corrupt image data")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			space := portrait.DefaultSpace
			name := space.PlateBase + "_light.jpg"
			files := fstest.MapFS{}
			if tc.data != nil {
				files[name] = &fstest.MapFile{Data: tc.data}
			}
			pending := make(chan struct{})
			unblock := sync.OnceFunc(func() { close(pending) })
			t.Cleanup(unblock)
			shell := Shell{Plates: plates.New(delayedWelcomePlate{FS: files, name: name, ready: pending}), WindowID: "failed-cover"}
			created := 0
			app := ui.NewTester(func() {
				shell.MountModel(homeModel(), Actions{NewDocument: func() { created++ }}, Slots{})
			}, 1280, 820)
			for i := 0; i < 12 && !app.Focused("New Document"); i++ {
				app.Key(0, ui.KeyTab)
			}
			if !app.Focused("New Document") {
				t.Fatal("could not focus New Document while the cover was loading")
			}
			before := mustWelcomeAccess(t, app, ui.RoleButton, "New Document").Bounds

			unblock()
			awaitWelcomePlateResult(t, &shell)
			app.Frame()
			if _, ok := app.AccessByRole(ui.RoleImage, space.Label+" welcome plate"); ok {
				t.Fatal("a failed decode produced a photograph")
			}
			if got := mustWelcomeAccess(t, app, ui.RoleButton, "New Document").Bounds; got != before || !app.Focused("New Document") {
				t.Fatalf("failed decode changed action bounds or focus, bounds %v, want %v", got, before)
			}
			app.Key(0, ui.KeyEnter)
			if created != 1 {
				t.Fatalf("Return invoked New Document %d times, want once", created)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}
