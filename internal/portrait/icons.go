package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Icon struct {
	Glyph  string
	Mirror bool
	Vector *vectorIcon
}

func (i Icon) Mirrored() Icon { i.Mirror = !i.Mirror; return i }

func (i Icon) SupportsTile() bool { return i.Vector != nil && i.Vector.bold != nil }

var (
	IconNone          = Icon{}
	IconX             = Icon{Glyph: "\ue4f6"}
	IconSidebar       = Icon{Glyph: "\uec24"}
	IconCaretDown     = Icon{Glyph: "\ue136"}
	IconCaretUp       = Icon{Glyph: "\ue13c"}
	IconCaretRight    = Icon{Glyph: "\ue13a"}
	IconDotsThree     = Icon{Glyph: "\ue1fe"}
	IconSpinnerGap    = Icon{Glyph: "\ue66c"}
	IconCheck         = Icon{Glyph: "\ue182"}
	IconCheckCircle   = Icon{Glyph: "\ue184"}
	IconCircle        = Icon{Glyph: "\ue18a"}
	IconWarningCircle = Icon{Glyph: "\ue4e2"}
)

type GlyphSpec struct {
	Color     s.Color
	ColorFunc func(*Tokens) s.Color
	Disabled  bool
}

func Glyph(icon Icon, size float32, color s.Color) ui.Element {
	return GlyphWith(icon, size, GlyphSpec{Color: color})
}

func GlyphDynamic(icon Icon, size float32, color func(*Tokens) s.Color) ui.Element {
	return GlyphWith(icon, size, GlyphSpec{ColorFunc: color})
}

func GlyphWith(icon Icon, size float32, spec GlyphSpec) ui.Element {
	if icon.Vector != nil {
		return vectorGlyph(icon, size, spec)
	}
	e := icon.Apply(ui.Text(icon.Glyph), size).AccessHidden(true)
	if spec.ColorFunc != nil {
		e.Style(ColorStyle(spec.ColorFunc))
	} else if spec.Color.IsSet() {
		e.Style(s.TextColor(spec.Color))
	}
	return e
}

func (i Icon) Apply(e ui.Element, size float32) ui.Element {
	e.Style(s.Font(FontIcons), s.FontSize(size), s.FixedLineHeight(size))
	if i.Mirror {
		e.Style(s.Origin(0.5, 0.5), s.ScaleX(-1))
	}
	return e
}

var (
	IconArrowUpRight   = Icon{Glyph: "\ue092"}
	IconArrowLeft      = Icon{Glyph: "\ue058"}
	IconInfo           = Icon{Glyph: "\ue2ce"}
	IconWarning        = Icon{Glyph: "\ue4e0"}
	IconWarningOctagon = Icon{Glyph: "\ue4e4"}
)

var (
	IconPlus                  = Icon{Glyph: "\ue3d4"}
	IconHash                  = Icon{Glyph: "\ue2a2"}
	IconArrowElbowDownLeft    = Icon{Glyph: "\ue044"}
	IconArrowRight            = Icon{Glyph: "\ue06c"}
	IconFunnel                = Icon{Glyph: "\ue266"}
	IconMoon                  = Icon{Glyph: "\ue330"}
	IconSun                   = Icon{Glyph: "\ue472"}
	IconCaretLeft             = Icon{Glyph: "\ue138"}
	IconMinus                 = Icon{Glyph: "\ue32a"}
	IconArrowCounterClockwise = Icon{Glyph: "\ue038"}
	IconStop                  = Icon{Glyph: "\ue46c"}
)
