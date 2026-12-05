package portrait

import "github.com/egoist/mygo/ui"

type Appearance string

const (
	System Appearance = "System"
	Light  Appearance = "Light"
	Dark   Appearance = "Dark"
)

var Appearances = [...]Appearance{System, Light, Dark}

func AppearanceNamed(name string) Appearance {
	switch Appearance(name) {
	case Light, Dark:
		return Appearance(name)
	}
	return System
}

func (a Appearance) IsDark(systemDark bool) bool {
	switch a {
	case Light:
		return false
	case Dark:
		return true
	}
	return systemDark
}

type lookKey struct {
	space string
	dark  bool
}

type tokens struct {
	colors     Palette
	materials  MaterialSet
	tones      ToneScale
	highlights HighlightSet
	diff       DiffTokens
	skeleton   Skeleton
	genUI      GenUITokens
	reader     ReaderTokens
	danger     [3]Surface
	looks      [ActionSecondary + 1]feedback
	rings      struct{ Field, Editing, Invalid Shadows }
	theme      ui.Theme
	quietTheme ui.Theme
}

var (
	active struct {
		space      Space
		dark       bool
		key        lookKey
		theme      ui.Theme
		quietTheme ui.Theme
	}
	resolved = map[lookKey]*tokens{}
)

func init() { Use(DefaultSpace, false) }

func Use(space Space, dark bool) {
	key := lookKey{space.Name, dark}
	if t := resolved[key]; t != nil {
		if active.key != key {
			apply(space, dark, t)
		}
		return
	}
	Colors = paletteFor(space.In(dark), dark)
	Materials = materialsFor(Colors, dark)
	Tones = tonesFor(Colors)
	Highlights = highlightsFor(Colors)
	Diff = diffFor(Colors, dark)
	DefaultSkeleton = skeletonFor(Colors, dark)
	GenUI = genUIFor(Colors, Materials, DefaultSkeleton)
	Reader = readerFor(Colors, dark)
	dangerSurfaces()
	controlLooks(dark)
	th := buildTheme(dark)
	quiet := th
	quiet.Border = Clear
	t := &tokens{Colors, Materials, Tones, Highlights, Diff, DefaultSkeleton, GenUI, Reader,
		[3]Surface{dangerRest, dangerHover, dangerPress}, looks, Rings, th, quiet}
	resolved[key] = t
	active.space, active.dark, active.key = space, dark, key
	active.theme, active.quietTheme = th, quiet
}

func apply(space Space, dark bool, t *tokens) {
	Colors, Materials, Tones, Highlights, Diff = t.colors, t.materials, t.tones, t.highlights, t.diff
	DefaultSkeleton, GenUI, Reader = t.skeleton, t.genUI, t.reader
	dangerRest, dangerHover, dangerPress = t.danger[0], t.danger[1], t.danger[2]
	looks, Rings = t.looks, t.rings
	active.space, active.dark, active.key = space, dark, lookKey{space.Name, dark}
	active.theme, active.quietTheme = t.theme, t.quietTheme
}

func ActiveSpace() (Space, bool) { return active.space, active.dark }

func IsDark() bool { return active.dark }
