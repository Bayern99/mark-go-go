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
	space      Space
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
	opening    *openingTreatment
}

var (
	active struct {
		space      Space
		dark       bool
		key        lookKey
		theme      ui.Theme
		quietTheme ui.Theme
		opening    *openingTreatment
	}
	resolved = map[lookKey]*tokens{}
)

func init() { Use(DefaultSpace, false) }

func Use(space Space, dark bool) {
	key := lookKey{space.Name, dark}
	if t := resolved[key]; t != nil && t.space == space {
		if active.key != key || active.space != space {
			apply(key, t)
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
	t := &tokens{
		space: space, colors: Colors, materials: Materials, tones: Tones, highlights: Highlights,
		diff: Diff, skeleton: DefaultSkeleton, genUI: GenUI, reader: Reader,
		danger: [3]Surface{dangerRest, dangerHover, dangerPress}, looks: looks, rings: Rings,
		theme: th, quietTheme: quiet, opening: openingFor(space, dark),
	}
	resolved[key] = t
	activate(key, t)
}

func apply(key lookKey, t *tokens) {
	Colors, Materials, Tones, Highlights, Diff = t.colors, t.materials, t.tones, t.highlights, t.diff
	DefaultSkeleton, GenUI, Reader = t.skeleton, t.genUI, t.reader
	dangerRest, dangerHover, dangerPress = t.danger[0], t.danger[1], t.danger[2]
	looks, Rings = t.looks, t.rings
	activate(key, t)
}

func activate(key lookKey, t *tokens) {
	active.space, active.dark, active.key = t.space, key.dark, key
	active.theme, active.quietTheme, active.opening = t.theme, t.quietTheme, t.opening
}

func ActiveSpace() (Space, bool) { return active.space, active.dark }

func IsDark() bool { return active.dark }
