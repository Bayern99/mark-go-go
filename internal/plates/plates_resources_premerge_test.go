//go:build premerge && !race

package plates

import (
	"bytes"
	"fmt"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestResourcesContainAll64DecodablePlates(t *testing.T) {
	if len(portrait.Spaces) != 16 {
		t.Fatalf("portrait.Spaces has %d entries, want 16", len(portrait.Spaces))
	}
	dir := os.DirFS(filepath.Join("..", "..", "resources", "plates"))
	entries, err := fs.ReadDir(dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 64 {
		t.Fatalf("resources/plates has %d entries, want 64", len(entries))
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			t.Fatalf("unexpected directory in resources/plates: %s", entry.Name())
		}
		seen[entry.Name()] = true
	}

	for _, space := range portrait.Spaces {
		if space.PlateBase == "" {
			t.Fatalf("%s has no plate base", space.Name)
		}
		for _, dark := range []bool{false, true} {
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			for _, thumb := range []bool{false, true} {
				name := fmt.Sprintf("%s_%s", space.PlateBase, appearance)
				width, height := 1672, 941
				if space.Name == "DingFire" {
					width, height = 1536, 864
				}
				if thumb {
					name += "_thumb"
					width, height = 640, 360
				}
				name += ".jpg"
				if !seen[name] {
					t.Errorf("missing expected resource %s", name)
					continue
				}
				delete(seen, name)
				assertJPEG(t, dir, name, width, height)
			}
		}
	}
	for name := range seen {
		t.Errorf("unexpected resource %s", name)
	}
}

func assertJPEG(t *testing.T, fsys fs.FS, name string, width, height int) {
	t.Helper()
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Errorf("read %s: %v", name, err)
		return
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Errorf("Go JPEG decoder rejects %s: %v", name, err)
		return
	}
	if config.Width != width || config.Height != height {
		t.Errorf("%s is %dx%d, want %dx%d", name, config.Width, config.Height, width, height)
	}
	if height != (width*9+8)/16 {
		t.Errorf("%s has non-16:9 dimensions %dx%d", name, width, height)
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		t.Errorf("MyGo decoder rejects %s: %v", name, err)
		return
	}
	w, h := bitmap.Size()
	if w != width || h != height {
		t.Errorf("MyGo reports %s as %dx%d, want %dx%d", name, w, h, width, height)
	}
	bitmap.ReleasePixels()
}
