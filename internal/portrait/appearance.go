package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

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

type themeFingerprint struct {
	Dark         bool
	Background   s.Color
	SurfaceHover s.Color
	Focus        s.Color
}

func themeKey(t *ui.Theme) themeFingerprint {
	return themeFingerprint{
		Dark:         t.Dark,
		Background:   t.Background,
		SurfaceHover: t.SurfaceHover,
		Focus:        t.Focus,
	}
}

type RingSet struct {
	Field, Editing, Invalid Shadows
}

type Tokens struct {
	Space      Space
	Dark       bool
	Colors     Palette
	Materials  MaterialSet
	Tones      ToneScale
	Highlights HighlightSet
	Diff       DiffTokens
	Skeleton   Skeleton
	GenUI      GenUITokens
	Reader     ReaderTokens
	Rings      RingSet
	Theme      *ui.Theme
	QuietTheme *ui.Theme
	Opening    *OpeningTreatment

	danger            [3]Surface
	looks             [ActionSecondary + 1]feedback
	lookAttrs         [ActionSecondary + 1]s.Attr
	lookRestAttrs     [ActionSecondary + 1]s.Attr
	lookSelectedAttrs [ActionSecondary + 1]s.Attr
	lookPressedAttrs  [ActionSecondary + 1]s.Attr
	lookDisabledAttrs [ActionSecondary + 1]s.Attr
	rowHoverAttr      s.Attr
	rowPressAttr      s.Attr
	popAttr           s.Attr
	sunkenAttr        s.Attr
	fieldFocusAttr    s.Attr
	trackAttr         s.Attr
	paperCapsuleAttr  s.Attr
	glassCapsuleAttr  s.Attr
	echoAttr          s.Attr
	scenery           Scenery
	sceneryOpaque     ui.LinearGradient
	sceneryAlpha      ui.LinearGradient
	codeTheme         *editor.Theme
}

var (
	resolvedTokens      = map[lookKey]*Tokens{}
	tokensByThemePtr    = map[*ui.Theme]*Tokens{}
	tokensByFingerprint = map[themeFingerprint]*Tokens{}
	defaultLightTokens  *Tokens
	defaultDarkTokens   *Tokens
)

func init() {
	for _, space := range Spaces {
		for _, dark := range []bool{false, true} {
			tok := buildTokens(space, dark)
			resolvedTokens[lookKey{space.Name, dark}] = tok
			tokensByThemePtr[tok.Theme] = tok
			tokensByThemePtr[tok.QuietTheme] = tok
			tokensByFingerprint[themeKey(tok.Theme)] = tok
		}
	}
	defaultLightTokens = resolvedTokens[lookKey{DefaultSpace.Name, false}]
	defaultDarkTokens = resolvedTokens[lookKey{DefaultSpace.Name, true}]
}

func buildTokens(space Space, dark bool) *Tokens {
	colors := paletteFor(space.In(dark), dark)
	materials := materialsFor(colors, dark)
	tones := tonesFor(colors)
	highlights := highlightsFor(colors)
	diff := diffFor(colors, dark)
	skeleton := skeletonFor(colors, dark)
	genUI := genUIFor(colors, materials, skeleton)
	reader := readerFor(colors, dark)
	danger := dangerSurfacesFor(colors, tones)
	looks, rings := controlLooksFor(colors, materials, tones, danger, dark)
	th := buildTheme(colors, materials, dark)
	quiet := th
	quiet.Border = Clear
	themePtr := &th
	quietPtr := &quiet
	scenery := sceneryFor(space, colors, dark)
	tok := &Tokens{
		Space:         space,
		Dark:          dark,
		Colors:        colors,
		Materials:     materials,
		Tones:         tones,
		Highlights:    highlights,
		Diff:          diff,
		Skeleton:      skeleton,
		GenUI:         genUI,
		Reader:        reader,
		Rings:         rings,
		Theme:         themePtr,
		QuietTheme:    quietPtr,
		Opening:       openingFor(space, dark),
		danger:        danger,
		looks:         looks,
		scenery:       scenery,
		sceneryOpaque: scenery.gradient(false),
		sceneryAlpha:  scenery.gradient(true),
		codeTheme:     codeThemeFor(colors, dark, themePtr.Selection),
	}
	tok.popAttr = materials.Pop.Attr()
	tok.sunkenAttr = materials.Sunken.Attr()
	tok.fieldFocusAttr = Surface{From: colors.Paper, To: colors.Paper, Shadows: rings.Field}.Attr()
	tok.trackAttr = materials.Track.Attr()
	tok.paperCapsuleAttr = materials.PaperCapsule.Attr()
	tok.glassCapsuleAttr = materials.GlassCapsule.Attr()
	tok.echoAttr = flat(materials.Echo).Attr()
	tok.rowHoverAttr = s.Of(
		flat(s.Transparent).Attr(),
		s.Hover(materials.Row.Attr()),
		s.Pressed(looks[Quiet].press.Attr()),
	)
	tok.rowPressAttr = looks[Quiet].press.Attr()
	for i := range looks {
		f := looks[i]
		look := Look(i)
		tok.lookRestAttrs[i] = s.Of(
			f.rest.Attr(),
			s.TextColor(f.ink),
			s.Origin(0.5, 0.5),
			s.Y(0),
			s.Scale(1),
		)
		tok.lookAttrs[i] = s.Of(
			f.rest.Attr(),
			s.TextColor(f.ink),
			s.Origin(0.5, 0.5),
			s.Y(0),
			s.Scale(1),
			s.Hover(f.hover.Attr(), s.TextColor(f.hoverInk)),
			s.Disabled(f.rest.Attr(), s.TextColor(f.ink), s.Y(0), s.Scale(1)),
		)
		selSurf := selectedButtonSurfaceFor(look, looks, materials)
		tok.lookSelectedAttrs[i] = s.Of(
			selSurf.Attr(),
			s.TextColor(f.ink),
			s.Origin(0.5, 0.5),
			s.Y(0),
			s.Scale(1),
			s.Hover(selSurf.Attr(), s.TextColor(f.hoverInk)),
			s.Disabled(f.rest.Attr(), s.TextColor(f.ink), s.Y(0), s.Scale(1)),
		)
		tok.lookPressedAttrs[i] = s.Of(
			f.press.Attr(),
			s.TextColor(f.hoverInk),
			s.Origin(0.5, 0.5),
			s.Y(0.5),
			s.Scale(f.sink),
		)
		tok.lookDisabledAttrs[i] = s.Of(
			f.rest.Attr(),
			s.TextColor(colors.Ink2),
			s.Origin(0.5, 0.5),
			s.Y(0),
			s.Scale(1),
		)
	}
	return tok
}

func Resolve(space Space, dark bool) *Tokens {
	if tok := resolvedTokens[lookKey{space.Name, dark}]; tok != nil && tok.Space == space {
		return tok
	}
	return buildTokens(space, dark)
}

func TokensForTheme(t *ui.Theme) *Tokens {
	if t == nil {
		return defaultLightTokens
	}
	if tok := tokensByThemePtr[t]; tok != nil {
		return tok
	}
	if tok := tokensByFingerprint[themeKey(t)]; tok != nil {
		return tok
	}
	if t.Dark {
		return defaultDarkTokens
	}
	return defaultLightTokens
}

func TokensOf(c *ui.Context) *Tokens {
	if c == nil {
		return defaultLightTokens
	}
	return TokensForTheme(c.Theme())
}

func CurrentTokens() *Tokens {
	return TokensOf(ui.Current())
}

func TokensIn(p *ui.Painter) *Tokens {
	return TokensForTheme(p.Theme())
}

func ApplyWindowTheme(space func() Space, appearance func() Appearance) {
	c := ui.Current()
	ui.Effect(func() {
		sp := space()
		app := appearance()
		light := Resolve(sp, false)
		dark := Resolve(sp, true)
		switch app {
		case Light:
			c.SetTheme(light.Theme)
		case Dark:
			c.SetTheme(dark.Theme)
		default:
			c.SetThemes(light.Theme, dark.Theme)
		}
	})
}

func SetTheme(space Space, dark bool) {
	ui.Current().SetTheme(Resolve(space, dark).Theme)
}

func DynamicStyle(fn func(*Tokens) s.Attr) s.Attr {
	c := ui.Current()
	return s.Dynamic(func() s.Attr {
		return fn(TokensOf(c))
	})
}

func SurfaceStyle(pick func(*Tokens) Surface) s.Attr {
	c := ui.Current()
	return s.Dynamic(func() s.Attr {
		return pick(TokensOf(c)).Attr()
	})
}

func ColorStyle(pick func(*Tokens) s.Color) s.Attr {
	c := ui.Current()
	return s.TextColor(func() s.Color {
		return pick(TokensOf(c))
	})
}

func BackgroundStyle(pick func(*Tokens) s.Color) s.Attr {
	c := ui.Current()
	return s.Background(func() s.Color {
		return pick(TokensOf(c))
	})
}

func BorderColorStyle(pick func(*Tokens) s.Color) s.Attr {
	c := ui.Current()
	return s.BorderColor(func() s.Color {
		return pick(TokensOf(c))
	})
}
