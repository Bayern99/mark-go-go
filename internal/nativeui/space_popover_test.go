package nativeui_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

type spacePopoverFixture struct {
	app    *ui.Tester
	model  nativeui.Model
	chosen []string
}

func newSpacePopoverFixture(t *testing.T, active string) *spacePopoverFixture {
	t.Helper()
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	fixture := &spacePopoverFixture{model: libraryModel()}
	fixture.model.Spaces = map[string]string{fixture.model.Workspace.Root: active}
	var shell nativeui.Shell
	fixture.app = ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, fixture.model, nativeui.Actions{
			SetSpace: func(name string) {
				fixture.chosen = append(fixture.chosen, name)
				fixture.model.Spaces[fixture.model.Workspace.Root] = name
			},
			SetAppearance: func(portrait.Appearance) {},
		}, nativeui.Slots{})
	}, 1280, 820)
	fixture.app.Frame()
	return fixture
}

func spaceOptionName(index int) string {
	return "Space: " + portrait.Spaces[index].Label
}

func openSpacePicker(t *testing.T, fixture *spacePopoverFixture) {
	t.Helper()
	if err := fixture.app.Click("Space"); err != nil {
		t.Fatal(err)
	}
	fixture.app.Frame()
	if _, ok := fixture.app.AccessByRole(ui.RolePopup, "Space options"); !ok {
		t.Fatal("Space trigger did not open the picker")
	}
}

func requireSpaceFocus(t *testing.T, app *ui.Tester, index int) {
	t.Helper()
	name := spaceOptionName(index)
	option := mustAccess(t, app, ui.RoleRadio, name)
	if !option.Focused || !app.Focused(name) {
		t.Fatalf("focus is not on %s: %+v", name, option)
	}
}

func requireSpacePickerClosed(t *testing.T, app *ui.Tester) {
	t.Helper()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Space options"); ok {
		t.Fatal("Space picker is still open")
	}
	if trigger := mustAccess(t, app, ui.RoleButton, "Space"); !trigger.Focused || !app.Focused("Space") {
		t.Fatalf("focus did not return to the Space trigger: %+v", trigger)
	}
}

func TestSpacePopoverShowsSemanticRadioGridWithCurrentFocus(t *testing.T) {
	fixture := newSpacePopoverFixture(t, "DingFire")
	openSpacePicker(t, fixture)
	requireSpaceFocus(t, fixture.app, 7)

	trigger := mustAccess(t, fixture.app, ui.RoleButton, "Space")
	active := portrait.Spaces[7]
	if want := active.Label + " · " + active.Element; trigger.Description != want {
		t.Fatalf("trigger description = %q, want %q", trigger.Description, want)
	}
	if _, ok := fixture.app.AccessByRole(ui.RoleRadio, "Space"); ok {
		t.Fatal("an option reuses the trigger's accessible name")
	}
	for _, group := range []string{"Spaces", "Harmony", "Yang stems", "Yin stems", "Generating cycle"} {
		mustAccess(t, fixture.app, ui.RoleRadioGroup, group)
	}

	options := make([]ui.AccessInfo, len(portrait.Spaces))
	for index, space := range portrait.Spaces {
		option := mustAccess(t, fixture.app, ui.RoleRadio, spaceOptionName(index))
		options[index] = option
		if option.Description != space.Element {
			t.Errorf("%s description = %q, want %q", space.Name, option.Description, space.Element)
		}
		if option.Checked != (index == 7) {
			t.Errorf("%s checked = %v, want %v", space.Name, option.Checked, index == 7)
		}
		if option.Offscreen {
			t.Errorf("%s is offscreen", space.Name)
		}
	}
	for row := 1; row < 4; row++ {
		start := 1 + (row-1)*5
		for column := 0; column < 5; column++ {
			option := options[start+column]
			if column > 0 {
				previous := options[start+column-1]
				if option.Bounds.Y != previous.Bounds.Y || option.Bounds.X <= previous.Bounds.X {
					t.Errorf("row %d is not horizontal: %v then %v", row, previous.Bounds, option.Bounds)
				}
			}
			if row > 1 {
				above := options[start+column-5]
				if option.Bounds.X != above.Bounds.X || option.Bounds.Y <= above.Bounds.Y {
					t.Errorf("row %d column %d is not aligned: %v above %v", row, column, above.Bounds, option.Bounds)
				}
			}
		}
	}
	if options[0].Bounds.Y >= options[1].Bounds.Y || options[0].Bounds.W <= options[1].Bounds.W {
		t.Fatalf("harmony is not a full-width first row: %v then %v", options[0].Bounds, options[1].Bounds)
	}
}

func TestSpacePopoverTwoDimensionalKeyboardAndCommitContract(t *testing.T) {
	fixture := newSpacePopoverFixture(t, "FiveElements")
	openSpacePicker(t, fixture)
	requireSpaceFocus(t, fixture.app, 0)

	steps := []struct {
		key  ui.Key
		want int
	}{
		{ui.KeyDown, 1},  // default remembered column: Jia Wood
		{ui.KeyRight, 2}, // Bing Fire
		{ui.KeyRight, 3}, // Wu Earth
		{ui.KeyLeft, 2},  // remember column 1
		{ui.KeyUp, 0},    // back to harmony
		{ui.KeyDown, 2},  // remembered column 1
		{ui.KeyDown, 7},  // Ding Fire
		{ui.KeyDown, 12}, // Wood–Fire
		{ui.KeyDown, 12}, // last row does not wrap
		{ui.KeyUp, 7},    // same column, Yin stems
		{ui.KeyUp, 2},    // same column, Yang stems
		{ui.KeyUp, 0},    // harmony again
		{ui.KeyRight, 0}, // harmony has no horizontal sibling
		{ui.KeyLeft, 0},  // nor can it leave the grid
		{ui.KeyEnd, 15},  // Metal–Water (column 4)
		{ui.KeyHome, 0},  // Five Elements (remembers column 4)
		{ui.KeyDown, 5},  // Ren Water (column 4)
		{ui.KeyEnd, 15},  // commit a different Space
	}
	for _, step := range steps {
		fixture.app.Key(0, step.key)
		fixture.app.Frame()
		requireSpaceFocus(t, fixture.app, step.want)
	}
	if len(fixture.chosen) != 0 {
		t.Fatalf("navigation stored preferences before commit: %v", fixture.chosen)
	}

	fixture.app.Key(0, ui.KeyEnter)
	requireSpacePickerClosed(t, fixture.app)
	if !slices.Equal(fixture.chosen, []string{"MetalWater"}) {
		t.Fatalf("Enter stored %v, want [MetalWater]", fixture.chosen)
	}

	openSpacePicker(t, fixture)
	requireSpaceFocus(t, fixture.app, 15)
	fixture.app.Key(0, ui.KeyHome)
	fixture.app.Frame()
	requireSpaceFocus(t, fixture.app, 0)
	fixture.app.Key(0, ui.KeyEscape)
	requireSpacePickerClosed(t, fixture.app)
	if !slices.Equal(fixture.chosen, []string{"MetalWater"}) {
		t.Fatalf("Escape stored a preference: %v", fixture.chosen)
	}
	if got := fixture.model.Spaces[fixture.model.Workspace.Root]; got != "MetalWater" {
		t.Fatalf("Escape changed the active Space to %q", got)
	}

	openSpacePicker(t, fixture)
	requireSpaceFocus(t, fixture.app, 15)
	fixture.app.Key(0, ui.KeyHome)
	fixture.app.Frame()
	requireSpaceFocus(t, fixture.app, 0)
	fixture.app.Key(0, ui.KeySpace)
	requireSpacePickerClosed(t, fixture.app)
	if !slices.Equal(fixture.chosen, []string{"MetalWater", "FiveElements"}) {
		t.Fatalf("Space stored %v, want [MetalWater FiveElements]", fixture.chosen)
	}
}

func TestSpacePopoverFooterDoesNotWrapAtDefaultOrMinimumSidebarWidth(t *testing.T) {
	for _, width := range []float32{portrait.Shell.SidebarWidth, portrait.Shell.SidebarMin} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			fixture := newSpacePopoverFixture(t, "FiveElements")
			dragSidebarTo(t, fixture.app, width)
			sidebar := mustAccess(t, fixture.app, ui.RoleNavigation, "Workspace navigation").Bounds
			trigger := mustAccess(t, fixture.app, ui.RoleButton, "Space")
			appearance := mustAccess(t, fixture.app, ui.RoleButton, "Switch to Dark Mode")
			for name, info := range map[string]ui.AccessInfo{"Space": trigger, "appearance": appearance} {
				bounds := info.Bounds
				if info.Offscreen || bounds.X < sidebar.X || bounds.X+bounds.W > sidebar.X+sidebar.W {
					t.Errorf("%s at %v overflows sidebar %v", name, bounds, sidebar)
				}
			}
			if trigger.Bounds.Y != appearance.Bounds.Y || trigger.Bounds.H != appearance.Bounds.H {
				t.Fatalf("footer controls wrapped onto different lines: Space %v, appearance %v", trigger.Bounds, appearance.Bounds)
			}
		})
	}
}

func TestSpacePopoverFitsMinimumWindowAndSelectsFifthColumn(t *testing.T) {
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	model := libraryModel()
	model.Spaces = map[string]string{model.Workspace.Root: "DingFire"}
	var shell nativeui.Shell
	var chosen []string
	app := ui.NewTester(func(c *ui.Context) {
		shell.Draw(c, model, nativeui.Actions{
			SetSpace: func(name string) {
				chosen = append(chosen, name)
				model.Spaces[model.Workspace.Root] = name
			},
			SetAppearance: func(portrait.Appearance) {},
		}, nativeui.Slots{})
	}, 480, 360)
	app.Frame()
	if err := app.Click("Show navigation"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("Space"); err != nil {
		t.Fatal(err)
	}
	app.Frame()

	// Opening on DingFire (column 1) must initialize column memory so Home -> Down lands on BingFire.
	requireSpaceFocus(t, app, 7)
	app.Key(0, ui.KeyHome)
	app.Frame()
	requireSpaceFocus(t, app, 0)
	app.Key(0, ui.KeyDown)
	app.Frame()
	requireSpaceFocus(t, app, 2)

	for index, space := range portrait.Spaces {
		option := mustAccess(t, app, ui.RoleRadio, spaceOptionName(index))
		if option.Offscreen || option.Bounds.X < 0 || option.Bounds.X+option.Bounds.W > 480 {
			t.Fatalf("%s clipped at 480x360: %+v", space.Name, option)
		}
	}
	if err := app.Click(spaceOptionName(15)); err != nil {
		t.Fatalf("click 5th column MetalWater at 480x360: %v", err)
	}
	app.Frame()
	if !slices.Equal(chosen, []string{"MetalWater"}) {
		t.Fatalf("5th column click stored %v, want [MetalWater]", chosen)
	}
}
