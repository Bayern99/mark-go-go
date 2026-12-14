package nativefeynman

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/portrait/portraitgallery"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestMaterialRoleScenes(t *testing.T) {
	dir := os.Getenv("MGG_MATERIAL_SCENES_DIR")
	names := []string{"JiaWood"}
	appearances := []portrait.Appearance{portrait.Light}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		names = append(names, "BingFire", "WuEarth", "MetalWater")
		appearances = append(appearances, portrait.Dark)
	}
	for _, name := range names {
		space, ok := portrait.SpaceNamed(name)
		if !ok {
			t.Fatalf("unknown Space %q", name)
		}
		for _, appearance := range appearances {
			prefix := name + "_" + strings.ToLower(string(appearance))
			dark := appearance == portrait.Dark
			t.Run(prefix+"_gallery", func(t *testing.T) {
				app := ui.NewTesterWith(func() {
					portrait.SetTheme(space, dark)
					portraitgallery.MaterialRoles().Style(s.Width(s.Fill), s.Height(s.Fill))
				}, 1040, 660, ui.TesterOptions{Dark: dark})
				app.SetScale(2)
				for _, want := range []string{"Card", "Raised reference", "Selected on paper", "Selected on glass", "Open Folder", "Cancel"} {
					if !app.HasText(want) {
						t.Fatalf("material gallery is missing %q", want)
					}
				}
				for _, name := range []string{"Open Folder", "Cancel"} {
					button, ok := app.AccessByRole(ui.RoleButton, name)
					if !ok || button.Bounds.Y+button.Bounds.H >= 660 {
						t.Fatalf("material gallery clips %q: %+v", name, button.Bounds)
					}
				}
				if dir != "" {
					writeScenePNG(t, filepath.Join(dir, prefix+"_gallery.png"), app.Image())
				}
			})
			for _, page := range []struct{ id, witness string }{{"general", "Default view"}, {"plugins", "Git Checkpoints"}} {
				scene := prefix + "_" + page.id
				t.Run(scene, func(t *testing.T) {
					app := materialSettingsScene(space, appearance, page.id)
					if !app.HasText(page.witness) {
						t.Fatalf("%s settings did not show %q", page.id, page.witness)
					}
					if dir != "" {
						writeScenePNG(t, filepath.Join(dir, scene+".png"), app.Image())
					}
				})
			}
		}
	}
}

func materialSettingsScene(space portrait.Space, appearance portrait.Appearance, page string) *ui.Tester {
	model := sceneModel(true, "preview")
	model.Appearance = appearance
	model.Spaces = map[string]string{model.Workspace.Root: space.Name}
	model.GenUI = true
	shell := nativeui.NewShell()
	shell.OpenSettings(page)
	source := nativeeditor.New(sceneDocument)
	p := scenePanel()
	slots := nativeui.Slots{
		Document: func() { source.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) },
		Settings: p.settingsPages(),
	}
	state := nativeui.NewShellState(model)
	app := ui.NewTesterWith(func() {
		shell.Mount(state, sceneActions(state), slots)
	}, 1280, 820, ui.TesterOptions{Dark: appearance == portrait.Dark})
	app.SetScale(2)
	app.Advance(time.Second)
	return app
}
