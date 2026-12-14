package nativeui_test

import (
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestAppearanceGalleryFitsTheDefaultWindow(t *testing.T) {
	app := openAppearance(t, 1280, 820)
	content, ok := app.AccessNamed("Settings content")
	if !ok {
		t.Fatal("missing Settings content")
	}
	viewport := content.Bounds
	if len(portrait.Spaces) != 16 {
		t.Fatalf("Spaces = %d, want 16", len(portrait.Spaces))
	}
	group := mustAccess(t, app, ui.RoleGroup, "Space for this workspace").Bounds
	banner := spaceCardBounds(t, app, portrait.Spaces[0])
	yang, yin, cycle := portrait.Spaces[1:6], portrait.Spaces[6:11], portrait.Spaces[11:16]
	assertMatrixRow(t, app, yang, group)
	assertMatrixRow(t, app, yin, group)
	assertMatrixRow(t, app, cycle, group)

	first := spaceCardBounds(t, app, yang[0])
	last := spaceCardBounds(t, app, yang[len(yang)-1])
	if banner.Y+banner.H > first.Y+1 {
		t.Fatalf("Five Elements %v is not above the yang row %v", banner, first)
	}
	if banner.X < first.X-1 || banner.X > first.X+1 || banner.X+banner.W < last.X+last.W-1 || banner.X+banner.W > last.X+last.W+1 {
		t.Fatalf("Five Elements %v is not the full width of the yang row %v..%v", banner, first.X, last.X+last.W)
	}
	midBanner := banner.X + banner.W/2
	midRow := (first.X + last.X + last.W) / 2
	if midBanner < midRow-1 || midBanner > midRow+1 {
		t.Fatalf("Five Elements center %v, matrix center %v", midBanner, midRow)
	}
	yinTop := spaceCardBounds(t, app, yin[0])
	cycleTop := spaceCardBounds(t, app, cycle[0])
	if first.Y >= yinTop.Y || yinTop.Y >= cycleTop.Y {
		t.Fatalf("row order yang %v yin %v cycle %v", first.Y, yinTop.Y, cycleTop.Y)
	}
	for _, space := range portrait.Spaces {
		box := spaceCardBounds(t, app, space)
		if box.Y < viewport.Y || box.Y+box.H > viewport.Y+viewport.H {
			t.Fatalf("%s (%v) requires scrolling in %v", space.Label, box, viewport)
		}
		assertNameInsideCard(t, app, space)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestAppearanceGalleryMovesFocusByRowAndColumn(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	model.Spaces = map[string]string{model.Workspace.Root: "FiveElements"}
	state := nativeui.NewShellState(model)
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{SetSpace: func(name string) {
			model.Spaces[model.Workspace.Root] = name
			state.Spaces.Set(maps.Clone(model.Spaces))
		}}, nativeui.Slots{})
	}, 1280, 820)
	shell.OpenSettings("appearance")
	app.Frame()
	label := func(i int) string { return "Space: " + portrait.Spaces[i].Label }
	focused := func(i int) bool {
		info, ok := app.AccessByRole(ui.RoleButton, label(i))
		return ok && info.Focused
	}
	for i := 0; i < 24 && !focused(0); i++ {
		app.Key(0, ui.KeyTab)
	}
	if !focused(0) {
		t.Fatal("Tab did not reach Five Elements")
	}
	for _, step := range []struct {
		key   ui.Key
		index int
	}{{ui.KeyDown, 1}, {ui.KeyRight, 2}, {ui.KeyDown, 7}, {ui.KeyDown, 12}, {ui.KeyUp, 7}, {ui.KeyUp, 2}, {ui.KeyUp, 0}, {ui.KeyDown, 2}} {
		app.Key(0, step.key)
		if !focused(step.index) {
			t.Fatalf("key %v did not focus %s", step.key, label(step.index))
		}
	}
	if got := model.Spaces[model.Workspace.Root]; got != "FiveElements" {
		t.Fatalf("moving focus changed Space to %s", got)
	}
	app.Key(0, ui.KeySpace)
	if got := model.Spaces[model.Workspace.Root]; got != "BingFire" {
		t.Fatalf("Space selected %q, want BingFire", got)
	}
	app.Key(0, ui.KeyDown)
	app.Key(0, ui.KeyEnter)
	if got := model.Spaces[model.Workspace.Root]; got != "DingFire" {
		t.Fatalf("Enter selected %q, want DingFire", got)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestAppearanceGalleryWrapsAndSelectsInNarrowWindows(t *testing.T) {
	for _, width := range []int{784, 600} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			model := libraryModel()
			model.Spaces = map[string]string{}
			state := nativeui.NewShellState(model)
			shell := nativeui.NewShell()
			actions := nativeui.Actions{SetSpace: func(name string) {
				model.Spaces[model.Workspace.Root] = name
				state.Spaces.Set(maps.Clone(model.Spaces))
			}}
			app := ui.NewTester(func() {
				shell.Mount(state, actions, nativeui.Slots{})
			}, float32(width), 820)
			app.Frame()
			shell.OpenSettings("appearance")
			app.Frame()
			app.Frame()

			group := mustAccess(t, app, ui.RoleGroup, "Space for this workspace").Bounds
			for _, spaces := range [][]portrait.Space{portrait.Spaces[1:6], portrait.Spaces[6:11], portrait.Spaces[11:16]} {
				assertGroupWraps(t, app, spaces, group)
			}
			banner := spaceCardBounds(t, app, portrait.Spaces[0])
			left, right := rowSpan(t, app, portrait.Spaces[1:6])
			if banner.X < left-1 || banner.X > left+1 || banner.X+banner.W < right-1 || banner.X+banner.W > right+1 {
				t.Fatalf("banner %v does not span the wrapped matrix [%v, %v]", banner, left, right)
			}
			if banner.Y+banner.H > spaceCardBounds(t, app, portrait.Spaces[1]).Y+1 {
				t.Fatalf("banner %v overlaps the first wrapped card", banner)
			}

			var previous string
			for _, space := range portrait.Spaces {
				revealSpace(t, app, space)
				if err := app.Click(space.Label); err != nil {
					t.Fatalf("click %s: %v", space.Name, err)
				}
				app.Frame()
				chosen := mustAccess(t, app, ui.RoleButton, "Space: "+space.Label)
				if !chosen.Selected {
					t.Fatalf("%s AccessSelected = false after click", space.Name)
				}
				if previous != "" {
					prior := mustAccess(t, app, ui.RoleButton, "Space: "+previous)
					if prior.Selected {
						t.Fatalf("%s stayed selected after choosing %s", previous, space.Label)
					}
				}
				card := chosen.Bounds
				if card.X < group.X-1 || card.X+card.W > group.X+group.W+1 {
					t.Fatalf("selected %s overflows the group: card %v group %v", space.Name, card, group)
				}
				assertNameInsideCard(t, app, space)
				previous = space.Label
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func openAppearance(t *testing.T, width, height int) *ui.Tester {
	t.Helper()
	shell := nativeui.NewShell()
	state := nativeui.NewShellState(libraryModel())
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
	}, float32(width), float32(height))
	app.Frame()
	shell.OpenSettings("appearance")
	app.Frame()
	app.Frame()
	return app
}

func spaceCardBounds(t *testing.T, app *ui.Tester, space portrait.Space) ui.Rect {
	t.Helper()
	return mustAccess(t, app, ui.RoleButton, "Space: "+space.Label).Bounds
}

func assertMatrixRow(t *testing.T, app *ui.Tester, spaces []portrait.Space, group ui.Rect) {
	t.Helper()
	first := spaceCardBounds(t, app, spaces[0])
	prev := first
	for i, space := range spaces {
		card := spaceCardBounds(t, app, space)
		if i > 0 {
			if card.Y < first.Y-1 || card.Y > first.Y+1 {
				t.Fatalf("%s Y=%v, want the same row as %s Y=%v", space.Name, card.Y, spaces[0].Name, first.Y)
			}
			if card.X < prev.X+prev.W-0.5 {
				t.Fatalf("%s %v overlaps %s %v", space.Name, card, spaces[i-1].Name, prev)
			}
			gap := card.X - (prev.X + prev.W)
			if gap < portrait.Settings.SpaceGap-1.5 || gap > portrait.Settings.SpaceGap+1.5 {
				t.Fatalf("gap before %s = %v, want %v", space.Name, gap, portrait.Settings.SpaceGap)
			}
			if card.W < first.W-2 || card.W > first.W+2 {
				t.Fatalf("%s width %v, want about %v", space.Name, card.W, first.W)
			}
		}
		if card.X < group.X-1 || card.X+card.W > group.X+group.W+1 {
			t.Fatalf("%s %v overflows the Space row %v", space.Name, card, group)
		}
		if card.W+0.5 < portrait.Settings.SpaceCardMin {
			t.Fatalf("%s width %v is under the %v minimum", space.Name, card.W, portrait.Settings.SpaceCardMin)
		}
		prev = card
	}
}

func assertGroupWraps(t *testing.T, app *ui.Tester, spaces []portrait.Space, group ui.Rect) {
	t.Helper()
	var rows []float32
	var prev ui.Rect
	var prevY float32
	var havePrev bool
	for _, space := range spaces {
		card := spaceCardBounds(t, app, space)
		if card.X < group.X-1 || card.X+card.W > group.X+group.W+1 {
			t.Fatalf("%s %v overflows the Space row %v", space.Name, card, group)
		}
		placed := false
		for _, y := range rows {
			if card.Y >= y-1 && card.Y <= y+1 {
				placed = true
				break
			}
		}
		if !placed {
			rows = append(rows, card.Y)
		}
		if havePrev && card.Y >= prevY-1 && card.Y <= prevY+1 && card.X < prev.X+prev.W-0.5 {
			t.Fatalf("%s %v overlaps the card beside it %v", space.Name, card, prev)
		}
		prev, prevY, havePrev = card, card.Y, true
	}
	if len(rows) < 2 {
		t.Fatalf("%s did not wrap: %d visual row(s) at group width %v", spaces[0].Name, len(rows), group.W)
	}
}

func rowSpan(t *testing.T, app *ui.Tester, spaces []portrait.Space) (left, right float32) {
	t.Helper()
	left = spaceCardBounds(t, app, spaces[0]).X
	for _, space := range spaces {
		card := spaceCardBounds(t, app, space)
		if card.X < left {
			left = card.X
		}
		if edge := card.X + card.W; edge > right {
			right = edge
		}
	}
	return left, right
}

func assertNameInsideCard(t *testing.T, app *ui.Tester, space portrait.Space) {
	t.Helper()
	card := spaceCardBounds(t, app, space)
	for _, text := range []string{space.Label, space.Element} {
		r, ok := app.Find(text)
		if !ok {
			t.Fatalf("missing text %q", text)
		}
		if r.X < card.X-1 || r.Y < card.Y-1 || r.X+r.W > card.X+card.W+1 || r.Y+r.H > card.Y+card.H+1 {
			t.Fatalf("%q %v is outside card %s %v", text, r, space.Name, card)
		}
		limit := portrait.Type.UI.Leading + 2
		if text == space.Element {
			limit = portrait.Type.Meta.Leading + 2
		}
		if r.H < portrait.Type.Meta.Leading-1 || r.H > limit || r.W < portrait.Type.Meta.Size {
			t.Fatalf("%q is not a single readable line inside %s: %v", text, space.Name, r)
		}
	}
}

func revealSpace(t *testing.T, app *ui.Tester, space portrait.Space) ui.AccessInfo {
	t.Helper()
	name := "Space: " + space.Label
	var info ui.AccessInfo
	for range 24 {
		var ok bool
		info, ok = app.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("missing space card %q", name)
		}
		content, cok := app.AccessNamed("Settings content")
		if !cok {
			t.Fatal("Settings content is missing")
		}
		view, r := content.Bounds, info.Bounds
		fr, fok := app.Find(space.Label)
		if !info.Offscreen && r.Y >= view.Y-0.5 && r.Y+r.H <= view.Y+view.H+0.5 && fok && fr.Y >= view.Y && fr.Y+fr.H <= view.Y+view.H && spaceReadsWhole(t, app, space) {
			return info
		}
		dy := view.H / 2
		if r.Y <= view.Y+0.5 {
			dy = -dy
		}
		app.Scroll(ui.Point{X: view.X + view.W/2, Y: view.Y + view.H/2}, 0, dy)
		app.Frame()
	}
	t.Fatalf("space card %q stayed outside Settings content: %v offscreen=%v", name, info.Bounds, info.Offscreen)
	return info
}

func spaceReadsWhole(t *testing.T, app *ui.Tester, space portrait.Space) bool {
	t.Helper()
	for _, line := range []struct {
		text    string
		leading float32
	}{{space.Label, portrait.Type.UI.Leading}, {space.Element, portrait.Type.Meta.Leading}} {
		r, ok := app.Find(line.text)
		if !ok || r.H < line.leading-1 {
			return false
		}
	}
	return true
}

func TestAppearanceGalleryHomeAndEndStayInTheVisibleRow(t *testing.T) {
	for _, tc := range []struct {
		name, query        string
		width              int
		start, first, last int
	}{
		{name: "five columns", width: 1280, start: 3, first: 1, last: 5},
		{name: "wrapped row", width: 784, start: 2, first: 1, last: 3},
		{name: "filtered short row", width: 1280, query: "fire", start: 12, first: 12, last: 13},
		{name: "harmony", width: 1280, start: 0, first: 0, last: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := openAppearance(t, tc.width, 820)
			if tc.query != "" {
				app.Key(0, ui.KeySlash)
				app.Type(tc.query)
			}
			label := func(i int) string { return "Space: " + portrait.Spaces[i].Label }
			focused := func(i int) bool {
				card, ok := app.AccessByRole(ui.RoleButton, label(i))
				return ok && card.Focused
			}
			for range 36 {
				if focused(tc.start) {
					break
				}
				app.Key(0, ui.KeyTab)
			}
			if !focused(tc.start) {
				t.Fatalf("Tab did not reach %s", label(tc.start))
			}
			for _, step := range []struct {
				key    ui.Key
				target int
			}{{ui.KeyEnd, tc.last}, {ui.KeyHome, tc.first}} {
				app.Key(0, step.key)
				if !focused(step.target) {
					t.Errorf("%v did not focus %s", step.key, label(step.target))
				}
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSpacePreviewStaysInItsOwnCardAndDoesNotChangeSelection(t *testing.T) {
	model := libraryModel()
	root := model.Workspace.Root
	model.Spaces = map[string]string{root: "FiveElements"}
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	shell.OpenSettings("appearance")
	actions := nativeui.Actions{SetSpace: func(name string) {
		model.Spaces[root] = name
		state.Spaces.Set(maps.Clone(model.Spaces))
	}}
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	space, _ := portrait.SpaceNamed("DingFire")
	box := spaceCardBounds(t, app, space)
	middleX, middleY := box.X+box.W/2, box.Y+box.W/portrait.Settings.SpaceAspect/2
	app.MoveTo(ui.Point{X: middleX, Y: middleY})
	app.Advance(100 * time.Millisecond)
	area := ui.Rect{X: middleX - 25, Y: middleY - 14, W: 50, H: 28}
	before := pixels(app.Image(), area)
	app.Advance(500 * time.Millisecond)
	if changed(before, pixels(app.Image(), area)) == 0 {
		t.Fatal("a sustained hover did not reveal the material preview")
	}
	if model.Spaces[root] != "FiveElements" || spaceCardBounds(t, app, space) != box {
		t.Fatal("preview moved the card or applied the theme")
	}
	app.MoveTo(ui.Point{X: 20, Y: 20})
	app.Advance(time.Second)
	if changed(before, pixels(app.Image(), area)) != 0 {
		t.Fatal("moving away did not restore the photo")
	}
	app.MoveTo(ui.Point{X: middleX, Y: middleY})
	app.Advance(500 * time.Millisecond)
	app.ClickAt(ui.Point{X: middleX, Y: middleY})
	if model.Spaces[root] != "DingFire" {
		t.Fatal("the preview blocked the choice underneath it")
	}
	uitest.AssertReactiveClean(t, app)
}
