package portrait

import (
	"io/fs"

	"github.com/egoist/mygo/ui/editor"
)

type ExportSnapshot struct {
	Space     Space
	Dark      bool
	Colors    Palette
	Materials MaterialSet
	Tones     ToneScale
	GenUI     GenUITokens
	Reader    ReaderTokens
	Code      editor.Theme
	Type      TypeScale
	Radii     RadiusScale
}

func Snapshot(space Space, dark bool) ExportSnapshot {
	tok := Resolve(space, dark)
	return ExportSnapshot{
		Space: tok.Space, Dark: tok.Dark,
		Colors: tok.Colors, Materials: tok.Materials, Tones: tok.Tones,
		GenUI: tok.GenUI, Reader: tok.Reader,
		Code: *codeThemeFor(tok.Colors, tok.Dark, tok.Colors.Focus), Type: Type, Radii: Radii,
	}
}

func FontFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) || name == "." {
		return nil, fs.ErrInvalid
	}
	return typefaces.ReadFile("fonts/" + name)
}
