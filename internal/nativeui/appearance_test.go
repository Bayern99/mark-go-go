package nativeui_test

import (
	"slices"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func pageFace(t *testing.T, app *ui.Tester) [3]int {
	t.Helper()
	page := mustAccess(t, app, ui.RoleMain, "Document").Bounds
	return sceneryAt(app, int(page.X+page.W/2), int(page.Y+page.H/2))
}

func rgb(c s.Color) [3]int { return [3]int{int(c.R), int(c.G), int(c.B)} }

func TestAppearanceFollowsTheSystemUnlessChosen(t *testing.T) {
	model := libraryModel()
	model.Spaces = map[string]string{"/library": "Earth"}
	earth, _ := portrait.SpaceNamed("Earth")
	for _, tc := range []struct {
		name       string
		appearance portrait.Appearance
		systemDark bool
		want       portrait.Scheme
	}{
		{"system light", portrait.System, false, earth.Light},
		{"system dark", portrait.System, true, earth.Dark},
		{"forced dark over a light system", portrait.Dark, false, earth.Dark},
		{"forced light over a dark system", portrait.Light, true, earth.Light},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := nativeui.NewShell()
			model.Appearance = tc.appearance
			state := nativeui.NewShellState(model)
			var gotTokens *portrait.Tokens
			app := ui.NewTesterWith(func() {
				shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
				c := ui.Current()
				ui.Effect(func() {
					gotTokens = portrait.TokensOf(c)
				})
			}, 1280, 820, ui.TesterOptions{Dark: tc.systemDark})
			app.Frame()
			if got := pageFace(t, app); got != rgb(tc.want.Paper) {
				t.Fatalf("page is %v, want %v", got, rgb(tc.want.Paper))
			}
			if gotTokens == nil || gotTokens.Colors.Accent != tc.want.Accent {
				t.Fatalf("accent %+v, want Wu Earth's %+v", gotTokens, tc.want.Accent)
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

func TestAppearanceSettingsAndCommandBarStoreTheChoice(t *testing.T) {
	shell := nativeui.NewShell()
	model := libraryModel()
	state := nativeui.NewShellState(model)
	var chosen []portrait.Appearance
	actions := nativeui.Actions{SetAppearance: func(a portrait.Appearance) {
		chosen = append(chosen, a)
		model.Appearance = a
		state.Appearance.Set(a)
	}}
	app := ui.NewTester(func() { shell.Mount(state, actions, nativeui.Slots{}) }, 1280, 820)
	app.Frame()
	shell.OpenSettings("appearance")
	app.Frame()
	if err := app.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Close settings"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("toggle dark")
	app.Key(0, ui.KeyEnter)
	app.Frame()
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("appearance: system")
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if want := []portrait.Appearance{portrait.Dark, portrait.Light, portrait.System}; !slices.Equal(chosen, want) {
		t.Fatalf("appearance choices %v, want %v", chosen, want)
	}
	uitest.AssertReactiveClean(t, app)
}
