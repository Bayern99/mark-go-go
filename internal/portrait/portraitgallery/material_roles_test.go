package portraitgallery

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestGlassSelectionShowsReliefInBothAppearances(t *testing.T) {
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	space, _ := portrait.SpaceNamed("JiaWood")
	for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
		t.Run(string(appearance), func(t *testing.T) {
			portrait.Use(space, appearance == portrait.Dark)
			app := ui.NewTester(func(c *ui.Context) { MaterialRoles(c) }, 1040, 640)
			app.SetScale(2)
			selection, ok := app.AccessByRole(ui.RoleGroup, "Glass selection")
			if !ok {
				t.Fatal("glass selection is missing from the Gallery")
			}
			box := selection.Bounds
			glass := app.Image()
			x := int(2 * (box.X + box.W/2))
			luma := func(y int) int {
				p := glass.RGBAAt(x, y)
				return int(p.R) + int(p.G) + int(p.B)
			}
			rim, face := luma(int(2*box.Y)+1), luma(int(2*box.Y)+8)
			if appearance == portrait.Dark && rim <= face+3 {
				t.Errorf("inner top light is not visible: rim %d, face %d", rim, face)
			}
			if appearance == portrait.Light && rim != 3*255 {
				t.Errorf("crisp white top light = %d, want saturated white", rim)
			}
			bottom := int(2 * (box.Y + box.H))
			if near, far := luma(bottom+3), luma(bottom+20); near >= far-4 {
				t.Errorf("no short shadow on the glass: near %d, far %d", near, far)
			}
		})
	}
}

func TestTextActionSamplesHaveAVisibleLowerEdge(t *testing.T) {
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	space, _ := portrait.SpaceNamed("BingFire")
	for _, appearance := range []portrait.Appearance{portrait.Light, portrait.Dark} {
		t.Run(string(appearance), func(t *testing.T) {
			portrait.Use(space, appearance == portrait.Dark)
			app := ui.NewTester(func(c *ui.Context) { MaterialRoles(c) }, 1040, 660)
			app.SetScale(2)
			img := app.Image()
			for _, name := range []string{"Open Folder", "Cancel"} {
				button, ok := app.AccessByRole(ui.RoleButton, name)
				if !ok {
					t.Fatalf("missing button %q", name)
				}
				box := button.Bounds
				x, bottom := int(2*(box.X+box.W/2)), int(2*(box.Y+box.H))
				luma := func(y int) int {
					p := img.RGBAAt(x, y)
					return int(p.R) + int(p.G) + int(p.B)
				}
				if edge, face := luma(bottom-3), luma(bottom-9); edge >= face-9 {
					t.Errorf("%q lower edge does not read as a bevel: edge %d vs face %d", name, edge, face)
				}
			}
		})
	}
}
