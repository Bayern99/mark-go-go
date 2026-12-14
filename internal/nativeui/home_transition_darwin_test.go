package nativeui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestHomeWorkspaceEntryServicePresentationAfterWorkspaceFrame(t *testing.T) {
	checkPresentedWorkspace(t, (*workspace.Service).Resume)
}

func TestHomeWorkspaceEntryByWorkspaceID(t *testing.T) {
	checkPresentedWorkspace(t, func(host *workspace.Service, ctx context.Context) error {
		snapshot, err := host.Snapshot(ctx)
		if err != nil {
			return err
		}
		return host.ActivateWorkspace(ctx, selectedWorkspaceID(t, snapshot))
	})
}

func checkPresentedWorkspace(t *testing.T, present func(*workspace.Service, context.Context) error) {
	t.Helper()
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
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && !w.shell.isSettingsOpen() })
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
	if err := present(host, w.ctx); err != nil {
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
		started = w.shell.homeEntryPhase.Peek().active() && w.shell.homeEntryPlate.Peek() != nil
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
	waitForFeedback(t, func() bool { return w.snapshot.Page == workspace.WindowPageHome && !w.shell.isSettingsOpen() })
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
		if w.shell.homeEntryPhase.Peek() == entryQueued {
			if !keyboard && w.shell.shownPlate == nil {
				t.Error("pointer presentation lost the shown plate before drawing")
			}
			app.Frame()
		}
		started = started || w.shell.homeEntryPhase.Peek().active() || w.shell.homeEntryPlate.Peek() != nil
		return w.shell.homeEntryPhase.Peek() != entryQueued && w.shell.homeEntryPhase.Peek() != entryWaiting
	})
	if keyboard && started {
		t.Error("keyboard Return played the photographic entry fade")
	}
	if !keyboard && !started {
		mygo.RunOnMain(func() {
			phase := w.shell.homeEntryPhase.Peek()
			t.Errorf("pointer click did not play the photographic entry fade: active %v plate %v pending %v hold %v keyboard %v opacity %v", phase.active(), w.shell.homeEntryPlate.Peek() != nil, phase == entryQueued, phase == entryWaiting, w.shell.homeEntryKeyboard, w.shell.homeEntryOpacity)
		})
	}
}
