package nativeui_test

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func openResearchDockModel() nativeui.Model {
	m := libraryModel()
	m.Feynman = true
	m.Preferences = map[string]string{"mgo.research.hidden": "off"}
	return m
}

func TestResearchDockKeepsTheDocumentMountedThroughReversal(t *testing.T) {
	shell := nativeui.NewShell()
	m := openResearchDockModel()
	m.Workspace.Documents[0].ViewMode = "markdown"
	state := nativeui.NewShellState(m)
	source := newMotionDocument()
	var saved []string
	a := nativeui.Actions{SetPreference: func(_, value string) { saved = append(saved, value) }}
	slots := nativeui.Slots{
		Document: source.draw,
		Research: func() { ui.Text("Research content") },
	}
	app := ui.NewTester(func() { shell.Mount(state, a, slots) }, 1360, 820)
	page := func() ui.Rect { return mustAccess(t, app, ui.RoleMain, "Document").Bounds }
	toggle := func() {
		t.Helper()
		if err := app.Click("Toggle research"); err != nil {
			t.Fatal(err)
		}
	}
	docked := page()
	checkPosition := source.positionCheck(t, app)
	panel := mustAccess(t, app, ui.RoleComplementary, "Feynman research").Bounds
	toggle()
	if _, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research"); ok {
		t.Fatal("closing panel still receives input")
	}
	app.Advance(48 * time.Millisecond)
	app.Frame()
	mid := page()
	if mid.X != docked.X || mid.W <= docked.W || mid.W >= docked.W+panel.W {
		t.Fatalf("document jumped while closing: docked %v mid %v", docked, mid)
	}
	checkPosition("before reversal")
	toggle()
	if after := page(); after.X != docked.X || after.W <= docked.W || after.W > mid.W {
		t.Fatalf("reversal jumped from %v to %v", mid, after)
	}
	app.Advance(time.Second)
	if page() != docked || len(saved) != 2 || saved[0] != "on" || saved[1] != "off" {
		t.Fatalf("reopened bounds %v, saved preferences %q", page(), saved)
	}
	checkPosition("after reversal")
	toggle()
	app.Advance(time.Second)
	wide := page()
	if wide.W <= mid.W || wide.X+wide.W != 1360-portrait.Shell.PageInset {
		t.Fatalf("hidden panel still takes space: %v", wide)
	}
	toggle()
	app.Advance(48 * time.Millisecond)
	if got := page(); got.W >= wide.W || got.W <= docked.W {
		t.Fatalf("opening skipped intermediate widths: %v", got)
	}
	app.Advance(time.Second)
	if page() != docked {
		t.Fatalf("final document bounds %v, want %v", page(), docked)
	}
	checkPosition("after reopening")
	uitest.AssertReactiveClean(t, app)
}

func TestResearchDockSkipsMotionForShortcutsResizeAndReducedMotion(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		shell := nativeui.NewShell()
		state := nativeui.NewShellState(openResearchDockModel())
		app := ui.NewTesterWith(func() {
			shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
		}, 1360, 820, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduce}})
		page := func() ui.Rect { return mustAccess(t, app, ui.RoleMain, "Document").Bounds }
		docked := page()
		app.Key(ui.Cmd|ui.Alt, ui.Key0)
		if got := page(); got.X+got.W != 1360-portrait.Shell.PageInset {
			t.Fatalf("shortcut left a partial panel %v", got)
		}
		if reduce {
			if err := app.Click("Toggle research"); err != nil {
				t.Fatal(err)
			}
		} else {
			app.Key(ui.Cmd|ui.Alt, ui.Key0)
		}
		if page() != docked {
			t.Fatalf("instant toggle got %v, want %v (reduce %v)", page(), docked, reduce)
		}
		app.Resize(900, 820)
		mustAccess(t, app, ui.RoleDialog, "Research")
		app.Advance(time.Second)
		app.Resize(1360, 820)
		first := app.Image()
		app.Advance(time.Second)
		if page() != docked || changedPixels(first, app.Image()) != 0 {
			t.Fatalf("drawer or scrim lingered after docking, reduced motion %v", reduce)
		}
		uitest.AssertReactiveClean(t, app)
	}
}
