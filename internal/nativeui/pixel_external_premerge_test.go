//go:build premerge && !race

package nativeui_test

import (
	"image"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func assertOverlaySettlesAtOnce(t *testing.T, app *ui.Tester, phase string) {
	t.Helper()
	app.Advance(0)
	first := app.Image()
	app.Advance(16 * time.Millisecond)
	next := app.Image()
	app.Advance(200 * time.Millisecond)
	last := app.Image()
	if a, b := changedPixels(first, last), changedPixels(next, last); a != 0 || b != 0 {
		t.Errorf("%s: %d pixels at 0ms and %d at 16ms differ from the settled frame", phase, a, b)
	}
}

func TestSettingsReplacesTheDocumentImmediately(t *testing.T) {
	for _, entry := range []string{"shortcut", "gear", "command", "deep link"} {
		t.Run(entry, func(t *testing.T) {
			shell := nativeui.NewShell()
			model := libraryModel()
			app := ui.NewTester(func() {
				shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{})
			}, 1280, 820)
			app.Frame()
			page := mustAccess(t, app, ui.RoleMain, "Document").Bounds
			scenery := sceneryAt(app, 24, 700)
			paper := sceneryAt(app, 1250, 700)
			switch entry {
			case "shortcut":
				app.Key(ui.Cmd, ui.KeyComma)
			case "gear":
				if err := app.Click("Settings"); err != nil {
					t.Fatal(err)
				}
			case "command":
				app.Key(ui.Cmd, ui.KeyK)
				app.Type("settings: general")
				app.Key(0, ui.KeyEnter)
			case "deep link":
				shell.OpenSettings("general")
				app.Frame()
			}
			settings := mustAccess(t, app, ui.RoleMain, "Settings").Bounds
			if settings.Y != page.Y || settings.H != page.H || settings.X+settings.W != page.X+page.W {
				t.Fatalf("Settings paper %v does not align with the document paper %v", settings, page)
			}
			if _, ok := app.AccessByRole(ui.RoleMain, "Document"); ok {
				t.Fatal("the document is still on screen")
			}
			if sceneryAt(app, 24, 700) != scenery || sceneryAt(app, 1250, 700) != paper {
				t.Fatal("opening Settings changed the window scenery or paper")
			}
			assertOverlaySettlesAtOnce(t, app, "open Settings")
			if entry == "gear" {
				if err := app.Click("Close settings"); err != nil {
					t.Fatal(err)
				}
			} else {
				app.Key(0, ui.KeyEscape)
			}
			mustAccess(t, app, ui.RoleMain, "Document")
			assertOverlaySettlesAtOnce(t, app, "leave Settings")
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSettingsPrimaryAndSubRailActiveCapsulesGlideOnPointerClick(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Feynman = true
	slots := nativeui.Slots{Settings: []nativeui.SettingsPage{{
		ID: "models", Plugin: "feynman", Label: "Models & Providers", Order: 100,
		Draw: func(q nativeui.SettingsQuery) {
			portrait.SettingsCardGroup("Models", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: "Service tier"}, func() {})
			})
		},
	}}}
	shell.OpenSettings("general")
	app := ui.NewTester(func() {
		shell.MountModel(model, nativeui.Actions{}, slots)
	}, 1280, 820)
	app.Frame()

	rail := mustAccess(t, app, ui.RoleTabList, "Settings categories").Bounds
	before := pixels(app.Image(), rail)
	if err := app.Click("Plugins"); err != nil {
		t.Fatal(err)
	}
	app.Advance(48 * time.Millisecond)
	mid := pixels(app.Image(), rail)
	app.Advance(time.Second)
	after := pixels(app.Image(), rail)
	if changed(before, mid) == 0 || changed(mid, after) == 0 {
		t.Fatalf("Settings primary rail capsule did not glide: before/mid=%d mid/after=%d", changed(before, mid), changed(mid, after))
	}

	shell.OpenSettings("plugins/feynman/general")
	app.Frame()
	app.Advance(time.Second)
	subRail := mustAccess(t, app, ui.RoleTabList, "Feynman sections").Bounds
	subBefore := pixels(app.Image(), subRail)
	if err := app.Click("Models & Providers"); err != nil {
		t.Fatal(err)
	}
	app.Advance(48 * time.Millisecond)
	subMid := pixels(app.Image(), subRail)
	app.Advance(time.Second)
	subAfter := pixels(app.Image(), subRail)
	if changed(subBefore, subMid) == 0 || changed(subMid, subAfter) == 0 {
		t.Fatalf("Settings plugin sub-rail capsule did not glide: before/mid=%d mid/after=%d", changed(subBefore, subMid), changed(subMid, subAfter))
	}
	uitest.AssertReactiveClean(t, app)
}

func TestOutlineSelectionPersistsAndSlidesBetweenHeadings(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Sections = []workspace.Section{
		{ID: "s1", Heading: "Overview", Level: 1, Start: 0},
		{ID: "s2", Heading: "Method", Level: 2, Start: 120},
		{ID: "s3", Heading: "Results", Level: 2, Start: 260},
		{ID: "s4", Heading: "Discussion", Level: 2, Start: 420},
	}
	model.HasDocumentOffset = true
	model.DocumentOffset = 0
	state := nativeui.NewShellState(model)
	var revealed []int
	actions := nativeui.Actions{
		Reveal: func(offset int) {
			revealed = append(revealed, offset)
			model.DocumentOffset = offset
			state.Apply(model)
		},
	}
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	if err := app.Click("Outline"); err != nil {
		t.Fatal(err)
	}
	app.Advance(time.Second)

	if first := mustAccess(t, app, ui.RoleRow, "Overview"); !first.Selectable || !first.Selected {
		t.Fatalf("initial active heading Overview selectable=%v selected=%v, want both true", first.Selectable, first.Selected)
	}
	if last := mustAccess(t, app, ui.RoleRow, "Discussion"); !last.Selectable || last.Selected {
		t.Fatalf("inactive heading Discussion selectable=%v selected=%v, want true/false", last.Selectable, last.Selected)
	}

	outline := mustAccess(t, app, ui.RoleTree, "Document outline").Bounds
	if err := app.Click("Discussion"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if len(revealed) != 1 || revealed[0] != 420 {
		t.Fatalf("clicking Discussion revealed %v, want [420]", revealed)
	}
	if last := mustAccess(t, app, ui.RoleRow, "Discussion"); !last.Selectable || !last.Selected {
		t.Fatalf("clicked heading Discussion selectable=%v selected=%v, want both true", last.Selectable, last.Selected)
	}
	if first := mustAccess(t, app, ui.RoleRow, "Overview"); first.Selected {
		t.Fatal("previous heading Overview stayed selected")
	}
	var frames []*image.RGBA
	frames = append(frames, app.Image())
	for range 24 {
		app.Advance(16 * time.Millisecond)
		frames = append(frames, app.Image())
	}
	if n := changingFramesIn(frames, outline); n < 2 {
		t.Fatalf("outline selection wash painted %d changing frames, want smooth slide animation", n)
	}
	rest := app.Image()
	app.Advance(time.Second)
	if changedPixelsIn(rest, app.Image(), outline) != 0 {
		t.Fatal("outline selection kept animating after settling")
	}

	model.DocumentOffset = 280
	state.Apply(model)
	app.Frame()
	if res := mustAccess(t, app, ui.RoleRow, "Results"); !res.Selectable || !res.Selected {
		t.Fatalf("moving document cursor into Results gave selectable=%v selected=%v, want both true", res.Selectable, res.Selected)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarOpensAndClosesWithoutMotion(t *testing.T) {
	for _, tc := range []struct {
		name      string
		pointer   bool
		closeMods ui.Modifiers
		closeKey  ui.Key
	}{
		{name: "shortcut then Escape", closeKey: ui.KeyEscape},
		{name: "shortcut then shortcut", closeMods: ui.Cmd, closeKey: ui.KeyK},
		{name: "pointer then outside click", pointer: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := nativeui.NewShell()
			state := nativeui.NewShellState(libraryModel())
			app := ui.NewTester(func() {
				shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
			}, 1280, 820)
			app.Frame()
			if tc.pointer {
				if err := app.Click("Search or run a command"); err != nil {
					t.Fatal(err)
				}
			} else {
				app.Key(ui.Cmd, ui.KeyK)
			}
			if !commandBarOpen(app) {
				t.Fatal("command bar did not open")
			}
			assertOverlaySettlesAtOnce(t, app, "open")
			if tc.pointer {
				app.ClickAt(ui.Point{X: 1270, Y: 810})
			} else {
				app.Key(tc.closeMods, tc.closeKey)
			}
			if commandBarOpen(app) {
				t.Fatal("command bar did not close")
			}
			assertOverlaySettlesAtOnce(t, app, "close")
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSettingsMaterialSampleGroupsCastAShortShadow(t *testing.T) {
	for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
		for _, page := range []struct{ name, lastRow string }{
			{"general", "Default view"},
			{"plugins", "Git Checkpoints"},
		} {
			t.Run(string(appearance)+"/"+page.name, func(t *testing.T) {
				model := libraryModel()
				model.Appearance = appearance
				shell := nativeui.NewShell()
				shell.OpenSettings(page.name)
				app := ui.NewTester(func() {
					shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{})
				}, 1280, 820)
				app.SetScale(2)
				app.Advance(time.Second)
				row, ok := app.AccessByRole(ui.RoleGroup, page.lastRow)
				if !ok {
					t.Fatalf("missing settings row %q", page.lastRow)
				}
				img := app.Image()
				x := int(2 * (row.Bounds.X + row.Bounds.W/2))
				bottom := int(2 * (row.Bounds.Y + row.Bounds.H))
				luma := func(y int) int {
					p := img.RGBAAt(x, y)
					return int(p.R) + int(p.G) + int(p.B)
				}
				if near, far := luma(bottom+4), luma(bottom+24); near >= far-6 {
					t.Errorf("the surface did not cast a visible short shadow: near %d, far %d", near, far)
				}
				uitest.AssertReactiveClean(t, app)
			})
		}
	}
}

func TestDocumentTabsRespondToPressWithoutWashingTheRowOnClose(t *testing.T) {
	for _, tc := range []struct {
		name, tab string
		visual    portrait.Appearance
		reduce    bool
	}{
		{name: "active", tab: "One.md", visual: portrait.Light},
		{name: "inactive", tab: "Two.md", visual: portrait.Light},
		{name: "dark with reduced motion", tab: "One.md", visual: portrait.Dark, reduce: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := nativeui.NewShell()
			model := libraryModel()
			model.Appearance = tc.visual
			state := nativeui.NewShellState(model)
			app := ui.NewTesterWith(func() {
				shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
			}, 1280, 820, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: tc.reduce}})
			app.Frame()
			tab := mustAccess(t, app, ui.RoleTab, tc.tab).Bounds
			closeButton := mustAccess(t, app, ui.RoleButton, "Close "+tc.tab).Bounds
			x, y := tab.X+tab.W/2, tab.Y+tab.H/2
			sample := ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}
			probe := func() []uint32 { return pixels(app.Image(), sample) }

			app.MoveTo(ui.Point{X: x, Y: y})
			hover := probe()
			app.Press(ui.Point{X: x, Y: y}, 0)
			first := probe()
			app.Advance(portrait.Motion.Press)
			held := probe()
			if changed(hover, first) == 0 {
				t.Fatal("holding the document tab did not paint a press on the input frame")
			}
			if moving := changed(first, held) != 0; moving == tc.reduce {
				t.Fatalf("press changed after the input frame = %v with reduced motion = %v", moving, tc.reduce)
			}
			app.Release(ui.Point{X: x, Y: y})
			if changed(hover, probe()) != 0 {
				t.Fatal("releasing the document tab did not restore its hover")
			}

			x, y = closeButton.X+closeButton.W/2, closeButton.Y+closeButton.H/2
			app.MoveTo(ui.Point{X: x, Y: y})
			beforeClose := probe()
			app.Press(ui.Point{X: x, Y: y}, 0)
			app.Advance(portrait.Motion.Press)
			if changed(beforeClose, probe()) != 0 {
				t.Fatal("pressing the close button also painted a press on the document row")
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestEverySpaceTakesItsOwnAccent(t *testing.T) {
	seen := map[[2]s.Color]string{}
	for _, space := range portrait.Spaces {
		shell := nativeui.NewShell()
		model := libraryModel()
		model.Spaces = map[string]string{"/library": space.Name}
		model.Appearance = portrait.Dark
		state := nativeui.NewShellState(model)
		var gotTokens *portrait.Tokens
		app := ui.NewTester(func() {
			shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
			c := ui.Current()
			ui.Effect(func() {
				gotTokens = portrait.TokensOf(c)
			})
		}, 1280, 820)
		app.Frame()
		if gotTokens == nil || gotTokens.Colors.Accent != space.Dark.Accent || pageFace(t, app) != rgb(space.Dark.Paper) {
			t.Errorf("%s dark drew accent %+v on %v", space.Name, gotTokens, pageFace(t, app))
		}
		uitest.AssertReactiveClean(t, app)
		pair := [2]s.Color{space.Light.Accent, space.Dark.Accent}
		if previous, exists := seen[pair]; exists {
			t.Errorf("%s and %s share the accent pair %+v", previous, space.Name, pair)
		}
		seen[pair] = space.Name
	}
	if len(portrait.Spaces) != 16 || len(seen) != 16 {
		t.Errorf("%d distinct accent pairs across %d Spaces, want exactly 16", len(seen), len(portrait.Spaces))
	}
}

func TestNavigationControlsHavePressedFeedback(t *testing.T) {
	for _, target := range []string{"Search or run a command", "One.md", "Two.md", "Settings", "Show Library"} {
		t.Run(target, func(t *testing.T) {
			model := libraryModel()
			model.Navigation.Entries = []workspace.NavEntry{{ID: "one", Kind: "file", Name: "One.md", Path: "/library/One.md", DocumentID: "a"}}
			state := nativeui.NewShellState(model)
			shell := nativeui.NewShell()
			app := ui.NewTester(func() { shell.Mount(state, nativeui.Actions{}, nativeui.Slots{}) }, 1280, 820)
			app.Frame()
			info, ok := app.AccessNamed(target)
			if target == "One.md" {
				info, ok = app.AccessByRole(ui.RoleTreeItem, target)
			}
			if !ok {
				t.Fatalf("missing %q", target)
			}
			before := pixels(app.Image(), info.Bounds)
			app.Press(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}, 0)
			app.Advance(portrait.Motion.Press + 20*time.Millisecond)
			if changed(before, pixels(app.Image(), info.Bounds)) == 0 {
				t.Fatal("control has no visible pressed feedback")
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestDocumentCapsuleSlidesOnlyForDocumentPointerActivation(t *testing.T) {
	newApp := func(t *testing.T) (*ui.Tester, *nativeui.Model, *nativeui.ShellState) {
		m := &nativeui.Model{
			Workspace: workspace.WorkspaceSnapshot{Kind: "folder", Root: "/notes", ActiveID: "a", Documents: []workspace.DocumentInfo{
				{ID: "a", Name: "One.md", Path: "/notes/One.md"}, {ID: "b", Name: "Two.md", Path: "/notes/Two.md"},
			}},
			Navigation: workspace.NavSnapshot{Entries: []workspace.NavEntry{
				{ID: "one", Kind: "file", Name: "One.md", Path: "/notes/One.md", DocumentID: "a"},
				{ID: "two", Kind: "file", Name: "Two.md", Path: "/notes/Two.md", DocumentID: "b"},
			}},
		}
		state := nativeui.NewShellState(*m)
		shell := nativeui.NewShell()
		app := ui.NewTester(func() {
			shell.Mount(state, nativeui.Actions{Activate: func(id string) {
				m.Workspace.ActiveID = id
				state.Apply(*m)
			}}, nativeui.Slots{})
		}, 1280, 820)
		app.Frame()
		t.Cleanup(func() { uitest.AssertReactiveClean(t, app) })
		return app, m, state
	}
	t.Run("documents pointer", func(t *testing.T) {
		app, m, _ := newApp(t)
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		before := pixels(app.Image(), list)
		if err := app.Click("Two.md"); err != nil {
			t.Fatal(err)
		}
		if m.Workspace.ActiveID != "b" {
			t.Fatal("document pointer click did not activate Two.md")
		}
		app.Advance(portrait.Motion.Switch / 3)
		mid := pixels(app.Image(), list)
		app.Advance(time.Second)
		after := pixels(app.Image(), list)
		if changed(before, mid) == 0 || changed(mid, after) == 0 {
			t.Fatalf("document pointer activation did not slide its capsule: before/mid=%d mid/after=%d", changed(before, mid), changed(mid, after))
		}
	})
	t.Run("files pointer", func(t *testing.T) {
		app, m, _ := newApp(t)
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		row := mustAccess(t, app, ui.RoleTreeItem, "Two.md")
		app.MoveTo(ui.Point{X: row.Bounds.X + row.Bounds.W/2, Y: row.Bounds.Y + row.Bounds.H/2})
		app.Advance(time.Second)
		app.ClickAt(ui.Point{X: row.Bounds.X + row.Bounds.W/2, Y: row.Bounds.Y + row.Bounds.H/2})
		if m.Workspace.ActiveID != "b" {
			t.Fatal("file pointer click did not activate Two.md")
		}
		landed := pixels(app.Image(), list)
		app.Advance(time.Second)
		if n := changed(landed, pixels(app.Image(), list)); n != 0 {
			t.Fatalf("file activation moved the document capsule by %d pixels", n)
		}
	})
	t.Run("command pointer", func(t *testing.T) {
		app, m, _ := newApp(t)
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		if err := app.Click("Search or run a command"); err != nil {
			t.Fatal(err)
		}
		option := mustAccess(t, app, ui.RoleListItem, "Two.md")
		app.ClickAt(ui.Point{X: option.Bounds.X + option.Bounds.W/2, Y: option.Bounds.Y + option.Bounds.H/2})
		if m.Workspace.ActiveID != "b" {
			t.Fatal("command pointer click did not activate Two.md")
		}
		landed := pixels(app.Image(), list)
		app.Advance(time.Second)
		if n := changed(landed, pixels(app.Image(), list)); n != 0 {
			t.Fatalf("command activation moved the document capsule by %d pixels", n)
		}
	})
	t.Run("external update", func(t *testing.T) {
		app, m, state := newApp(t)
		list := mustAccess(t, app, ui.RoleTabList, "Documents").Bounds
		list.W = 24
		m.Workspace.ActiveID = "b"
		state.Apply(*m)
		app.Frame()
		landed := pixels(app.Image(), list)
		app.Advance(time.Second)
		if n := changed(landed, pixels(app.Image(), list)); n != 0 {
			t.Fatalf("external activation moved the capsule by %d pixels", n)
		}
	})
}
