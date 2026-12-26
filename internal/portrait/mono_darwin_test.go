package portrait_test

import (
	"bytes"
	"os"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestMonoUsesBundledFacesOnTheSameGrid(t *testing.T) {
	render := func(family string, weight s.Weight, italic bool) ([]byte, float32) {
		const sample = "func iiWW 0189 // italic"
		tt := ui.NewTester(func() {
			ui.Row().Children(func() {
				ui.Text(sample).Style(s.Font(family), s.FontSize(13), s.FontWeight(weight), s.Italic(italic))
			})
		}, 320, 60)
		tt.SetScale(2)
		tt.Frame()
		box, ok := tt.Find(sample)
		if !ok || box.W <= 0 || box.W >= 320 {
			t.Fatalf("invalid code sample bounds %v", box)
		}
		return tt.Image().Pix, box.W
	}
	regular, width := render(portrait.FontMono, 400, false)
	for _, tc := range []struct {
		name   string
		weight s.Weight
		italic bool
	}{
		{"400-italic", 400, true}, {"700-normal", 700, false},
	} {
		data, err := os.ReadFile("fonts/ibm-plex-mono-" + tc.name + ".ttf")
		if err != nil {
			t.Fatal(err)
		}
		alias := "Mono Reference " + tc.name
		if err := ui.RegisterFont(data, alias); err != nil {
			t.Fatal(err)
		}
		want, _ := render(alias, tc.weight, tc.italic)
		if tc.italic {
			natural, _ := render(alias, tc.weight, false)
			if !bytes.Equal(want, natural) {
				t.Error("italic request changes the standalone italic face")
			}
		}
		got, w := render(portrait.FontMono, tc.weight, tc.italic)
		if tc.weight == 700 {
			medium, _ := render(portrait.FontMono, 500, false)
			if bytes.Equal(got, medium) {
				t.Error("bold renders identically to medium")
			}
		}
		if bytes.Equal(got, regular) || !bytes.Equal(got, want) || w != width {
			t.Errorf("%s matches file=%v, matches regular=%v, width=%v want %v", tc.name, bytes.Equal(got, want), bytes.Equal(got, regular), w, width)
		}
	}
}
