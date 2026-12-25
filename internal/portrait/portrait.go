package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const (
	FontHan     = "IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI"
	FontSans    = "Inter, " + FontHan
	FontDisplay = "Inter Display, Inter, " + FontHan
	FontMono    = "IBM Plex Mono, " + FontHan
	FontIcons   = "Phosphor"
	FontWelcome = "Libertinus Sans"
)

const (
	displayTracking = -0.02
	titleTracking   = -0.012
)

type TypeStyle struct {
	Family                  string
	Size, Leading, Tracking float32
}

func (t TypeStyle) In(family string) TypeStyle { t.Family = family; return t }

func (t TypeStyle) RenderedSize() float32 { return t.Size }

func (t TypeStyle) LineHeight() float32 { return t.Leading / t.RenderedSize() }

func (t TypeStyle) Font(weight int) editor.Font {
	return editor.Font{Family: t.Family, Size: t.RenderedSize(), Weight: weight, LetterSpacing: t.Tracking}
}

func (t TypeStyle) Attr() s.Attr {
	if t.Tracking != 0 {
		return s.Of(s.Font(t.Family), s.FontSize(t.RenderedSize()), s.FixedLineHeight(t.Leading), s.LetterSpacing(t.Tracking))
	}
	return s.Of(s.Font(t.Family), s.FontSize(t.RenderedSize()), s.FixedLineHeight(t.Leading))
}

func (t TypeStyle) Apply(e ui.Element) ui.Element {
	return e.Style(t.Attr())
}

type TypeScale struct {
	Display, Heading, Title, Reading, Small, UI, Control, Meta, Code TypeStyle
	H3, H4, H5, H6, CodeSmall                                        TypeStyle
}

var Type = func() TypeScale {
	scale := TypeScale{
		Display:   TypeStyle{FontSans, 28, 36, displayTracking * 28},
		Title:     TypeStyle{FontSans, 20, 28, titleTracking * 20},
		Reading:   TypeStyle{FontSans, 16, 28, 0},
		Small:     TypeStyle{FontSans, 14, 22, 0},
		UI:        TypeStyle{FontSans, 13, 18, 0},
		Control:   TypeStyle{FontSans, 13, 20, 0},
		Meta:      TypeStyle{FontSans, 12, 16, 0},
		Code:      TypeStyle{FontMono, 13, 22, 0},
		H3:        TypeStyle{FontDisplay, 18, 28, 0},
		H4:        TypeStyle{FontSans, 15, 28, 0},
		H5:        TypeStyle{FontSans, 14, 28, 0},
		H6:        TypeStyle{FontSans, 13, 28, 0},
		CodeSmall: TypeStyle{FontMono, 12, 18, 0},
	}
	scale.Heading = scale.Reading.In(FontDisplay)
	return scale
}()

type Palette struct {
	Chrome, Paper, Code                                    s.Color
	Ink, Ink2, Ink3, Ink4                                  s.Color
	Line, LineStrong                                       s.Color
	Fill, FillHover, FillStrong                            s.Color
	Accent, OnAccent, AccentSoft                           s.Color
	Success                                                s.Color
	Warn, WarnSoft, Danger, DangerSoft                     s.Color
	Note, NoteSoft, Tip, TipSoft, Important, ImportantSoft s.Color
	Warning, WarningSoft, Caution, CautionSoft             s.Color
	Focus, Scrim, ModalScrim                               s.Color
}

var (
	lightInk = [4]s.Color{s.Hex("#1D1B1C"), s.Hex("#48484D"), s.Hex("#6E6E73"), s.Hex("#A1A1A6")}
	darkInk  = [4]s.Color{s.Hex("#F2F3F4"), s.Hex("#CDD1D3"), s.Hex("#959DA2"), s.Hex("#6E6E73")}
	onLight  = s.Hex("#FFFFFF")
	onDark   = s.Hex("#0E100F")
)

func paletteFor(sc Scheme, dark bool) Palette {
	ink, on, veil, soft, focus := lightInk, onLight, black, float32(0.1), float32(0.28)
	scrim, modal := s.RGBA(29, 27, 28, 0.08), s.RGBA(29, 27, 28, 0.12)
	lines := [5]float32{0.08, 0.16, 0.045, 0.07, 0.11}
	if dark {
		ink, on, veil, soft, focus = darkInk, onDark, white, 0.16, 0.4
		scrim, modal = black(0.32), black(0.48)
		lines = [5]float32{0.10, 0.20, 0.055, 0.09, 0.14}
	}
	return Palette{
		Chrome: sc.Paper.Mix(ink[0], 0.05), Paper: sc.Paper, Code: sc.Code,
		Ink: ink[0], Ink2: ink[1], Ink3: ink[2], Ink4: ink[3],
		Line: veil(lines[0]), LineStrong: veil(lines[1]),
		Fill: veil(lines[2]), FillHover: veil(lines[3]), FillStrong: veil(lines[4]),
		Accent: sc.Accent, OnAccent: on, AccentSoft: sc.Accent.Alpha(soft),
		Success: sc.Success,
		Warn:    sc.Warn, WarnSoft: sc.Warn.Alpha(soft - 0.01),
		Danger: sc.Danger, DangerSoft: sc.Danger.Alpha(soft - 0.02),
		Note: sc.Accent, NoteSoft: sc.Accent.Alpha(soft),
		Tip: sc.Success, TipSoft: sc.Success.Alpha(soft),
		Important: importantTone.ForAppearance(dark).Mix(sc.Accent, 0.12), ImportantSoft: importantTone.ForAppearance(dark).Mix(sc.Accent, 0.12).Alpha(soft),
		Warning: sc.Warn, WarningSoft: sc.Warn.Alpha(soft - 0.01),
		Caution: sc.Danger, CautionSoft: sc.Danger.Alpha(soft - 0.02),
		Focus: sc.Accent.Alpha(focus), Scrim: scrim, ModalScrim: modal,
	}
}

var importantTone = paletteTone{Light: s.Hex("#8250DF"), Dark: s.Hex("#C4B5FD")}

type paletteTone struct{ Light, Dark s.Color }

func (t paletteTone) ForAppearance(dark bool) s.Color {
	if dark {
		return t.Dark
	}
	return t.Light
}

func black(a float32) s.Color { return s.RGBA(0, 0, 0, a) }
func white(a float32) s.Color { return s.RGBA(255, 255, 255, a) }
