package nativeui_test

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func pixels(img *image.RGBA, r ui.Rect) []uint32 {
	var px []uint32
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			px = append(px, cr+cg+cb)
		}
	}
	return px
}

func changed(a, b []uint32) int {
	n := 0
	for i := range a {
		if a[i] != b[i] {
			n++
		}
	}
	return n
}

var placeholderIcons = []string{"×", "▾", "▸", "✕", "☰", "⋯", "…", "←", "→", "↑", "↓", "↗", "↖", "↘", "↙", "↩", "↪", "⟵", "⟶"}

func TestShellIconsArePhosphorGlyphsWithNamesAndTooltips(t *testing.T) {
	shell := nativeui.NewShell()
	model := nativeui.Model{Feynman: true, GenUI: true, ReturnToGenUI: true, Workspace: workspace.WorkspaceSnapshot{Kind: "folder", Name: "Library", Root: "/library", ActiveID: "a",
		Documents: []workspace.DocumentInfo{{ID: "a", Name: "Paper.md"}}}}
	state := nativeui.NewShellState(model)
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{}, nativeui.Slots{GenUI: func() {}})
	}, 480, 360)
	app.Frame()
	if _, ok := app.AccessNamed("Back to GenUI"); !ok {
		t.Fatal("missing Back to GenUI button")
	}
	if !slices.Contains(app.Texts(), portrait.IconArrowLeft.Glyph) {
		t.Error("Back to GenUI lacks the Phosphor arrow-left glyph")
	}
	check := func(names ...string) {
		t.Helper()
		for _, name := range names {
			info, ok := app.AccessNamed(name)
			if !ok {
				t.Fatalf("missing icon button %q", name)
			}
			if info.Description != name {
				t.Errorf("%s: tooltip %q", name, info.Description)
			}
		}
	}
	check("Show navigation", "Toggle research")
	if err := app.Click("Show navigation"); err != nil {
		t.Fatal(err)
	}
	app.Advance(time.Second)
	check("Close Navigation", "Close Paper.md", "Settings", "New document", "Filter files")
	if err := app.Click("Filter files"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Filter files and headings"); err != nil {
		t.Fatal(err)
	}
	app.Type("notes")
	app.Advance(time.Second)
	check("Clear filter")
	for _, text := range app.Texts() {
		for _, glyph := range placeholderIcons {
			if slices.Contains(strings.Fields(text), glyph) {
				t.Errorf("Unicode placeholder icon %q in the window shell", glyph)
			}
		}
	}
	uitest.AssertReactiveClean(t, app)
}

func documentStatusDot(t *testing.T, app *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	dot, ok := app.AccessByRole(ui.RoleText, label)
	if !ok || dot.Offscreen || dot.Bounds.W != 6 || dot.Bounds.H != 6 {
		t.Fatalf("%s dot = %+v, found %v; want a visible 6px status dot", label, dot, ok)
	}
	if dot.Description != label {
		t.Errorf("%s dot tooltip = %q, want %q", label, dot.Description, label)
	}
	return dot
}

func TestDocumentTabStatesAreCompactToneDots(t *testing.T) {
	shell := nativeui.NewShell()
	model := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{ActiveID: "a", Documents: []workspace.DocumentInfo{{
		ID: "a", Name: "Paper.md", Edited: true, Conflict: true, Deleted: true, ReadOnly: true, Generating: true,
	}}}}
	state := nativeui.NewShellState(model)
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	tab, ok := app.AccessByRole(ui.RoleTab, "Paper.md")
	if !ok {
		t.Fatalf("document title was combined with its states: %v", app.Texts())
	}
	wantDescription := "Unsaved · Conflict · Deleted · Read only · Generating"
	if tab.Description != wantDescription {
		t.Errorf("tab description = %q, want %q", tab.Description, wantDescription)
	}
	for _, label := range []string{"Unsaved", "Conflict", "Deleted", "Read only", "Generating"} {
		documentStatusDot(t, app, label)
		for _, info := range app.AccessAll() {
			if info.Role == ui.RoleText && info.Name == label && info.Bounds.H == portrait.Sizes.Compact {
				t.Errorf("%s is still rendered as a text badge: %+v", label, info)
			}
		}
	}
	uitest.AssertReactiveClean(t, app)
}

func TestNarrowUnsavedDocumentTabExposesStatusWithoutATextBadge(t *testing.T) {
	const name = "Untitled document with a long name.md"
	shell := nativeui.NewShell()
	model := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{ActiveID: "a", Documents: []workspace.DocumentInfo{{
		ID: "a", Name: name, Edited: true,
	}}}}
	state := nativeui.NewShellState(model)
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	tab, ok := app.AccessByRole(ui.RoleTab, name)
	if !ok || tab.Description != "Unsaved" {
		t.Fatalf("narrow tab = %+v, found %v; want its accessible name and Unsaved description", tab, ok)
	}
	title, ok := app.AccessByRole(ui.RoleText, name)
	if !ok || title.Bounds.W < 60 {
		t.Fatalf("document title bounds = %+v, found %v; want room for the filename", title.Bounds, ok)
	}
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleText && info.Name == "Unsaved" && info.Bounds.H == portrait.Sizes.Compact {
			t.Fatalf("Unsaved is still rendered as a text capsule: %+v", info)
		}
	}
	dot := documentStatusDot(t, app, "Unsaved")
	x, y := int(dot.Bounds.X+dot.Bounds.W/2), int(dot.Bounds.Y+dot.Bounds.H/2)
	r, g, b, a := app.Image().At(x, y).RGBA()
	solid := portrait.Resolve(portrait.DefaultSpace, false).Tones.Warning.Solid
	if uint8(r>>8) != solid.R || uint8(g>>8) != solid.G || uint8(b>>8) != solid.B || uint8(a>>8) != solid.A {
		t.Errorf("Unsaved dot color = (%d, %d, %d, %d), want Warning.Solid %+v", r, g, b, a, solid)
	}
	app.MoveTo(ui.Point{X: dot.Bounds.X + dot.Bounds.W/2, Y: dot.Bounds.Y + dot.Bounds.H/2})
	app.Advance(time.Second)
	if _, ok := app.AccessByRole(ui.RoleTooltip, "Unsaved"); !ok {
		t.Fatal("hovering the Unsaved dot did not show its tooltip")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestTabBarButtonSinksWhilePressed(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(nativeui.Model{Feynman: true})
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	info, ok := app.AccessByRole(ui.RoleButton, "Toggle research")
	if !ok {
		t.Fatal("missing research toggle")
	}
	b := info.Bounds
	rest := pixels(app.Image(), b)
	app.Press(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, 0)
	app.Advance(300 * time.Millisecond)
	if n := changed(rest, pixels(app.Image(), b)); n < len(rest)/4 {
		t.Fatalf("pressing changes %d of %d pixels", n, len(rest))
	}
	uitest.AssertReactiveClean(t, app)
}

func TestHoverLandsAtOnceUnderReducedMotion(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(nativeui.Model{})
	app := ui.NewTesterWith(func() {
		shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
	}, 480, 360, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	app.Frame()
	info, ok := app.AccessByRole(ui.RoleButton, "Open Folder")
	if !ok {
		t.Fatal("missing Open Folder")
	}
	b := ui.Rect{X: info.Bounds.X - 8, Y: info.Bounds.Y - 8, W: info.Bounds.W + 16, H: info.Bounds.H + 16}
	app.MoveTo(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	first := pixels(app.Image(), b)
	app.Advance(300 * time.Millisecond)
	if n := changed(first, pixels(app.Image(), b)); n != 0 {
		t.Fatalf("hover still animating under ReduceMotion: %d pixels changed", n)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestHoverStillTransitionsWithPointerMotion(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(nativeui.Model{})
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
	}, 480, 360)
	app.Frame()
	info, ok := app.AccessByRole(ui.RoleButton, "Open Folder")
	if !ok {
		t.Fatal("missing Open Folder")
	}
	b := ui.Rect{X: info.Bounds.X - 8, Y: info.Bounds.Y - 8, W: info.Bounds.W + 16, H: info.Bounds.H + 16}
	before := pixels(app.Image(), b)
	app.MoveTo(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	first := pixels(app.Image(), b)
	if changed(before, first) == 0 {
		t.Fatal("hover did not respond on the first frame")
	}
	app.Advance(300 * time.Millisecond)
	if changed(first, pixels(app.Image(), b)) != 0 {
		t.Fatal("0ms hover kept animating after the first frame")
	}
	uitest.AssertReactiveClean(t, app)
}

func viewTrack(t *testing.T, app *ui.Tester) ui.Rect {
	t.Helper()
	track, ok := app.AccessByRole(ui.RoleTabList, "Document views")
	if !ok {
		t.Fatal("missing view modes")
	}
	return track.Bounds
}

func TestViewModeCapsuleSlidesForThePointer(t *testing.T) {
	shell := nativeui.NewShell()
	m := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "Paper.md", ViewMode: "read"}}}}
	state := nativeui.NewShellState(m)
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{SetMode: func(mode string) {
			m.Workspace.Documents[0].ViewMode = mode
			state.Workspace.Set(m.Workspace)
		}}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	box := viewTrack(t, app)
	editTab := mustAccess(t, app, ui.RoleTab, "Edit").Bounds
	if err := app.Click("Edit"); err != nil {
		t.Fatal(err)
	}
	app.Advance(50 * time.Millisecond)
	if got := mustAccess(t, app, ui.RoleTab, "Edit").Bounds; got != editTab {
		t.Fatalf("changing view shifted the hit target from %v to %v", editTab, got)
	}
	mid := pixels(app.Image(), box)
	app.Advance(time.Second)
	if changed(mid, pixels(app.Image(), box)) == 0 {
		t.Fatal("capsule had already landed mid-way through the switch")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPageBarViewModesAndFocusToggle(t *testing.T) {
	for _, tc := range []struct {
		mode        string
		selectedTab string
		focusShown  bool
	}{
		{mode: "read", selectedTab: "Read", focusShown: true},
		{mode: "preview", selectedTab: "Edit", focusShown: true},
		{mode: "markdown", selectedTab: "Source", focusShown: false},
		{mode: "genui", selectedTab: "GenUI", focusShown: false},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			shell := nativeui.NewShell()
			m := nativeui.Model{
				Workspace:   workspace.WorkspaceSnapshot{Page: workspace.WindowPageWorkspace, ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "Paper.md", ViewMode: tc.mode}}},
				GenUI:       true,
				Preferences: map[string]string{},
			}
			state := nativeui.NewShellState(m)
			toggles := 0
			app := ui.NewTester(func() {
				shell.Mount(state, nativeui.Actions{
					ToggleFocus: func() {
						toggles++
						prefs := map[string]string{}
						if state.Preferences.Peek()["mgo.editor.focusMode"] != "on" {
							prefs["mgo.editor.focusMode"] = "on"
						}
						state.Preferences.Set(prefs)
					},
				}, nativeui.Slots{GenUI: func() {}})
			}, 1280, 820)
			defer app.Close()
			app.Frame()
			for _, title := range []string{"Read", "Edit", "Source", "GenUI"} {
				tab := mustAccess(t, app, ui.RoleTab, title)
				if tab.Selected != (title == tc.selectedTab) {
					t.Fatalf("tab %q selected = %v, want %v", title, tab.Selected, title == tc.selectedTab)
				}
			}
			_, focusVisible := app.AccessByRole(ui.RoleButton, "Toggle focus")
			if focusVisible != tc.focusShown {
				t.Fatalf("Toggle focus visible = %v, want %v", focusVisible, tc.focusShown)
			}
			if tc.focusShown {
				if err := app.Click("Toggle focus"); err != nil {
					t.Fatal(err)
				}
				app.Frame()
				if toggles != 1 || !mustAccess(t, app, ui.RoleButton, "Toggle focus").Checked {
					t.Fatalf("focus toggle did not fire or update selected state: toggles=%d", toggles)
				}
			}
			uitest.NoRepeatedActions(t, app, ui.Rect{})
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestFocusShortcutAndStandaloneToggle(t *testing.T) {
	shell := nativeui.NewShell()
	m := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{Page: workspace.WindowPageWorkspace, ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "Paper.md", ViewMode: "read"}}}}
	state := nativeui.NewShellState(m)
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
	defer app.Close()
	app.Frame()
	btn := mustAccess(t, app, ui.RoleButton, "Toggle focus")
	if btn.Checked {
		t.Fatal("focus starts selected with empty preferences")
	}
	if err := app.Click("Toggle focus"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !mustAccess(t, app, ui.RoleButton, "Toggle focus").Checked {
		t.Fatal("standalone shell focus toggle did not update preferences")
	}
	app.Key(ui.Cmd|ui.Shift, ui.KeyF)
	app.Frame()
	if mustAccess(t, app, ui.RoleButton, "Toggle focus").Checked {
		t.Fatal("Cmd+Shift+F did not toggle focus off in Read mode")
	}
	m.Workspace.Documents[0].ViewMode = "markdown"
	state.Workspace.Set(m.Workspace)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Toggle focus"); ok {
		t.Fatal("Toggle focus button stayed visible in Source mode")
	}
	app.Key(ui.Cmd|ui.Shift, ui.KeyF)
	app.Frame()
	if state.Preferences.Peek()["mgo.editor.focusMode"] == "on" {
		t.Fatal("Cmd+Shift+F toggled focus in Source mode")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestTabCloseStaysVisibleWithoutHoverCapability(t *testing.T) {
	render := func(prefs ui.Preferences) (*ui.Tester, ui.Rect) {
		shell := nativeui.NewShell()
		m := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "One.md"}, {ID: "b", Name: "Two.md"}}}}
		state := nativeui.NewShellState(m)
		app := ui.NewTesterWith(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820, ui.TesterOptions{Preferences: prefs})
		app.Frame()
		uitest.AssertReactiveClean(t, app)
		return app, mustAccess(t, app, ui.RoleButton, "Close Two.md").Bounds
	}
	hoverApp, hidden := render(ui.Preferences{})
	noHover, visible := render(ui.Preferences{NoHover: true})
	if changed(pixels(hoverApp.Image(), hidden), pixels(noHover.Image(), visible)) == 0 {
		t.Fatal("close button is still hidden on a device without hover")
	}
}

func TestDocumentTabCapsuleLandsAtOnceForTheKeyboard(t *testing.T) {
	shell := nativeui.NewShell()
	m := nativeui.Model{Workspace: workspace.WorkspaceSnapshot{ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "One.md"}, {ID: "b", Name: "Two.md"}}}}
	state := nativeui.NewShellState(m)
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{Activate: func(id string) {
			m.Workspace.ActiveID = id
			state.Workspace.Set(m.Workspace)
		}}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()
	tabs, ok := app.AccessByRole(ui.RoleTabList, "Documents")
	if !ok {
		t.Fatal("missing document tabs")
	}
	tabFocused := func() bool {
		tab, ok := app.AccessByRole(ui.RoleTab, "One.md")
		return ok && tab.Focused
	}
	for range 12 {
		if tabFocused() {
			break
		}
		app.Key(0, ui.KeyTab)
	}
	if !tabFocused() {
		t.Fatal("Tab never reached the active document tab")
	}
	active := mustAccess(t, app, ui.RoleTab, "One.md").Bounds
	rest := pixels(app.Image(), active)
	app.KeyPress(0, ui.KeySpace)
	if changed(rest, pixels(app.Image(), active)) == 0 {
		t.Fatal("holding Space did not paint a press on the focused tab")
	}
	app.KeyUp(0, ui.KeySpace)
	if changed(rest, pixels(app.Image(), active)) != 0 {
		t.Fatal("releasing Space did not clear the pressed look on the focused tab")
	}
	app.Key(0, ui.KeyRight)
	app.Frame()
	if m.Workspace.ActiveID != "b" {
		t.Fatal("Right did not activate the next tab")
	}
	app.Advance(time.Second)
	first := pixels(app.Image(), tabs.Bounds)
	app.Advance(time.Second)
	if n := changed(first, pixels(app.Image(), tabs.Bounds)); n != 0 {
		t.Fatalf("capsule still moving after a keyboard switch: %d pixels changed", n)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestExternalVibrancy(t *testing.T) {
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(nativeui.Model{Appearance: portrait.Light})
	app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 800, 600)
	defer app.Close()
	app.SetVibrancy(true)
	before := app.Image().RGBAAt(400, 550)
	state.Appearance.Set(portrait.Dark)
	app.Frame()
	if app.Image().RGBAAt(400, 550) == before {
		t.Fatal("scenery retained light fill")
	}
}
