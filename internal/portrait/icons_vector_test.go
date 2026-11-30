package portrait

import "testing"

var settingsTileIcons = map[string]Icon{
	"General":         IconSlidersHorizontal,
	"Appearance":      IconPalette,
	"Editor":          IconFileText,
	"Shortcuts":       IconCommand,
	"Plugins":         IconPuzzlePiece,
	"Export":          IconExport,
	"Diagnostics":     IconWrench,
	"External Agents": IconPlugs,
}

func TestVectorIcons(t *testing.T) {
	if got, want := len(vectorIcons), 30; got != want {
		t.Fatalf("vectorIcons = %d icons, want %d", got, want)
	}
	for name, v := range vectorIcons {
		if v == nil {
			t.Errorf("%s: nil vector icon", name)
			continue
		}
		if v.block == nil || v.line == nil || v.bold == nil {
			t.Errorf("%s: missing Duotone or Bold path", name)
		}
		if got := len(v.layers); got != 2 {
			t.Errorf("%s: %d layers, want 2", name, got)
			continue
		}
		if v.layers[0].fill.kind != fillCallerTint {
			t.Errorf("%s: layer 0 is %v, want caller-tinted fill", name, v.layers[0].fill.kind)
		}
		if v.layers[1].fill.kind != fillCaller {
			t.Errorf("%s: layer 1 is %v, want caller-colored line work", name, v.layers[1].fill.kind)
		}
		for i, layer := range v.layers {
			if layer.path == nil {
				t.Errorf("%s layer %d: nil path", name, i)
			}
		}
	}
}

func TestTileGlyphParts(t *testing.T) {
	want := []tilePart{tileFace, tileHairlinePart, tileHighlight, tileBoldGlyph}
	for name, icon := range settingsTileIcons {
		parts := tileGlyphParts(icon)
		if len(parts) != len(want) {
			t.Errorf("%s: tile has %d parts, want %d", name, len(parts), len(want))
			continue
		}
		for i, part := range parts {
			if part != want[i] {
				t.Errorf("%s: tile part %d is %v, want %v", name, i, part, want[i])
			}
		}
	}
	if got := tileGlyphParts(IconNone); got != nil {
		t.Errorf("IconNone: tile parts = %v, want nil", got)
	}
}

func TestVectorIconsKeepGlyph(t *testing.T) {
	for i, icon := range duotoneIcons {
		name := duotoneIconNames[i]
		if icon.Vector == nil {
			t.Errorf("%s: Vector is nil", name)
		}
		if icon.Glyph == "" {
			t.Errorf("%s: Glyph is empty", name)
		}
		if got := len([]rune(icon.Glyph)); got != 1 {
			t.Errorf("%s: Glyph has %d runes, want 1", name, got)
		}
	}
}
