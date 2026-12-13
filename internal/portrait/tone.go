package portrait

import s "github.com/egoist/mygo/style"

const (
	toneSoftAlpha   = 0.16
	toneWashAlpha   = 0.08
	toneBorderAlpha = 0.72
	toneRingAlpha   = 0.85
)

type toneKind uint8

const (
	toneNeutral toneKind = iota + 1
	toneAccent
	toneSuccess
	toneWarning
	toneDanger
)

type Tone struct {
	Solid, OnSolid, Ink, Soft, Wash, Border, Ring s.Color
	kind                                          toneKind
}

type ToneScale struct {
	Neutral, Accent, Success, Info, Warning, Danger Tone
}

func tonesFor(p Palette) ToneScale {
	accent := newTone(p, p.Accent, p.Accent, toneAccent)
	neutral := newTone(p, p.Ink, p.Ink2, toneNeutral)
	neutral.Border = p.Line
	return ToneScale{
		Neutral: neutral,
		Accent:  accent,
		Success: newTone(p, p.Success, p.Success, toneSuccess),
		Info:    accent,
		Warning: newTone(p, p.Warn, p.Warn, toneWarning),
		Danger:  newTone(p, p.Danger, p.Danger, toneDanger),
	}
}

func newTone(p Palette, solid, ink s.Color, kind toneKind) Tone {
	return Tone{
		Solid:   solid,
		OnSolid: p.OnAccent,
		Ink:     ink,
		Soft:    colorWithAlpha(solid, toneSoftAlpha),
		Wash:    colorWithAlpha(solid, toneWashAlpha),
		Border:  colorWithAlpha(ink, toneBorderAlpha),
		Ring:    colorWithAlpha(ink, toneRingAlpha),
		kind:    kind,
	}
}

func colorWithAlpha(c s.Color, alpha float32) s.Color {
	return s.RGBA(c.R, c.G, c.B, alpha)
}
