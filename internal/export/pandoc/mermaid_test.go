package pandoc

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/export"
	"github.com/Bayern99/mark-go-go/internal/portrait"
)

func TestMermaidPaletteResolvesLegacyWaterAlias(t *testing.T) {
	space, ok := portrait.SpaceNamed("RenWater")
	if !ok {
		t.Fatal("RenWater is missing")
	}
	palette := portraitMermaidPalette(export.Options{SpaceName: "Water"})
	if want := opaqueHex(space.Light.Accent, space.Light.Paper); palette.NodeStroke != want {
		t.Fatalf("Water alias node stroke = %q, want RenWater %q", palette.NodeStroke, want)
	}
	unknown := portraitMermaidPalette(export.Options{SpaceName: "Nowhere"})
	if want := opaqueHex(portrait.DefaultSpace.Light.Accent, portrait.DefaultSpace.Light.Paper); unknown.NodeStroke != want {
		t.Fatalf("unknown Space node stroke = %q, want default %q", unknown.NodeStroke, want)
	}
}
