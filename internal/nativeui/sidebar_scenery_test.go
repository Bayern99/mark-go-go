package nativeui

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSidebarSceneryReachesDockBottomAndClearsTheList(t *testing.T) {
	const (
		width  = 248
		height = 900
		root   = "/library"
	)
	model := Model{Workspace: workspace.WorkspaceSnapshot{Kind: "folder", Name: "Library", Root: root}}
	addFile := func(i int) string {
		name := fmt.Sprintf("File %02d.md", i)
		model.Navigation.Entries = append(model.Navigation.Entries, workspace.NavEntry{
			ID: name, Kind: "file", Name: name, Path: root + "/" + name,
		})
		return name
	}
	last := ""
	for i := range 4 {
		last = addFile(i)
	}
	state := NewShellState(model)
	var shell Shell
	var actions Actions
	docked := ui.NewSignal(true)
	space := spaceOf(model)
	store := plates.NewFromResources("../../resources/plates")
	relief, found := store.Relief(space, false)
	if !found {
		t.Fatal("missing relief")
	}
	tok := portrait.Resolve(space, false)
	shell.sidebarRelief = relief
	app := ui.NewTester(func() {
		applyTestTheme(space, portrait.Light)
		shell.state = state
		shell.ensureSignals()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Paper)).Children(func() {
			ui.Show(docked.Get, func() {
				shell.sidebar(actions, true)
			}, func() {
				shell.sidebar(actions, false)
			})
		})
	}, width, height)
	app.Frame()
	baseline := app.Image()
	row, ok := app.AccessByRole(ui.RoleTreeItem, last)
	if !ok || row.Offscreen {
		t.Fatal("the last file is not visible without artwork")
	}
	shell.sidebarArtwork = true
	shell.sidebarArtworkSig.Set(true)
	app.Frame()
	if painted, ok := app.AccessByRole(ui.RoleTreeItem, last); !ok || painted.Offscreen || painted.Bounds != row.Bounds {
		t.Fatalf("enabling artwork moved or hid the last file: before %v, after %v", row.Bounds, painted.Bounds)
	}
	painted := app.Image()
	left, right := false, false
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if painted.At(x, y) == baseline.At(x, y) {
				continue
			}
			if y == height-1 {
				left = left || x < width/6
				right = right || x > 5*width/6
			}
			if y < max(height-230, int(row.Bounds.Y+row.Bounds.H)) {
				t.Fatalf("artwork extends into the list at (%d, %d)", x, y)
			}
		}
	}
	if !left || !right {
		t.Fatal("the relief did not reach both ends of the bottom edge")
	}
	for i := 4; i < 30; i++ {
		addFile(i)
	}
	state.Apply(model)
	app.Frame()
	app.Frame()
	dense, _ := app.AccessByRole(ui.RoleTree, "Workspace files")
	full := app.Image()
	shell.sidebarArtwork = false
	shell.sidebarArtworkSig.Set(false)
	app.Frame()
	if !bytes.Equal(full.Pix, app.Image().Pix) {
		t.Fatal("artwork remained visible with a full Files tree")
	}
	if plain, ok := app.AccessByRole(ui.RoleTree, "Workspace files"); !ok || plain.Bounds != dense.Bounds {
		t.Fatalf("a full Files tree lost room to artwork: with artwork %v, without %v", dense.Bounds, plain.Bounds)
	}
	model.Navigation.Entries = model.Navigation.Entries[:4]
	state.Apply(model)
	for _, scenario := range []struct {
		name   string
		docked bool
		prefs  ui.Preferences
	}{
		{name: "drawer"},
		{name: "high contrast", docked: true, prefs: ui.Preferences{HighContrast: true}},
		{name: "reduce transparency", docked: true, prefs: ui.Preferences{ReduceTransparency: true}},
	} {
		docked.Set(scenario.docked)
		app.SetPreferences(scenario.prefs)
		app.Advance(time.Second)
		plain := app.Image()
		shell.sidebarArtwork = true
		shell.sidebarArtworkSig.Set(true)
		app.Frame()
		if !bytes.Equal(app.Image().Pix, plain.Pix) {
			t.Errorf("artwork showed up in %s", scenario.name)
		}
		shell.sidebarArtwork = false
		shell.sidebarArtworkSig.Set(false)
	}
	uitest.AssertReactiveClean(t, app)
}
