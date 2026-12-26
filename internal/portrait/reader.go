package portrait

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type ReaderScale struct {
	Tick, Caption, Label, Field, Body, Flip, Clock float32
}

var Reader = ReaderScale{
	Tick: 12, Caption: 12, Label: 13, Field: 14, Body: 15, Flip: 21, Clock: 32,
}

type ReaderTokens struct {
	Tick, Caption, Label, Field, Body, Flip, Clock float32
	Success, Purple, Pink                          s.Color
	TrackShade, RaisedShade                        s.Color
	Charts                                         [6]s.Color
}

var charts = [6]s.Color{s.Hex("#0285ff"), s.Hex("#00a67d"), s.Hex("#8b5cf6"), s.Hex("#f4a340"), s.Hex("#e46d91"), s.Hex("#4b9ca6")}

func readerFor(p Palette, dark bool) ReaderTokens {
	r := ReaderTokens{
		Tick: Reader.Tick, Caption: Reader.Caption, Label: Reader.Label, Field: Reader.Field,
		Body: Reader.Body, Flip: Reader.Flip, Clock: Reader.Clock,
		Success: p.Success, Purple: s.Hex("#2E317C"), Pink: s.Hex("#9E2F2F"),
		TrackShade: black(0.05), RaisedShade: black(0.10),
		Charts: charts,
	}
	if dark {
		r.Purple, r.Pink = s.Hex("#B8A5D2"), s.Hex("#F0ADA0")
		r.TrackShade, r.RaisedShade = black(0.30), black(0.40)
	}
	return r
}

func ViewColor(hex string) s.Color { return s.Hex(hex) }

type ReaderTypography struct {
	ReaderScale
	Scale, Regular, MarkerHeight, BadgeHeight, SubtitleHeight, CompactHeight float32
}

func ReaderFor(size float32) ReaderTypography {
	if !(size > 0) || math.IsInf(float64(size), 0) {
		size = 16
	}
	scale := size / 16
	return ReaderTypography{
		ReaderScale: ReaderScale{
			Tick: Reader.Tick * scale, Caption: Reader.Caption * scale, Label: Reader.Label * scale,
			Field: Reader.Field * scale, Body: Reader.Body * scale, Flip: Reader.Flip * scale, Clock: Reader.Clock * scale,
		},
		Scale: scale, Regular: size, BadgeHeight: 26 * scale, MarkerHeight: 24 * scale, SubtitleHeight: 18 * scale, CompactHeight: 22 * scale,
	}
}

func (f ReaderTypography) Style(t TypeStyle) TypeStyle {
	t.Size *= f.Scale
	t.Leading *= f.Scale
	t.Tracking *= f.Scale
	return t
}

func (f ReaderTypography) Text(size string, compact, subtitle bool) (float32, float32) {
	points, line := f.Regular, float32(1.6)
	if compact {
		points = f.Body
	}
	switch size {
	case "xs":
		points = f.Caption
	case "sm":
		points, line = f.Field, 1.55
	case "md":
		if compact {
			line = f.CompactHeight / f.Body
		}
	case "lg":
		points, line = 18*f.Scale, 1.55
	}
	if subtitle && points > f.Label {
		return f.Label, f.SubtitleHeight / f.Label
	}
	return points, line
}

var readerTitles = map[string]struct{ size, line, tracking float32 }{
	"sm": {15, 1.5, 0}, "md": {17, 1.4, -0.2}, "lg": {21, 1.3, -0.55}, "xl": {25, 1.2, -0.8}, "2xl": {32, 1.15, -1}, "3xl": {40, 1.1, -1.4},
}

func (f ReaderTypography) Title(size string, compact bool) (float32, float32, float32) {
	face, ok := readerTitles[size]
	if !ok {
		face = readerTitles["md"]
	}
	if largest := readerTitles["xl"]; compact && face.size > largest.size {
		face = largest
	}
	return face.size * f.Scale, face.line, face.tracking * f.Scale
}

func (f ReaderTypography) SortButton(title, label string) ui.Element {
	b := ui.ButtonBase().Key(BoxKey(label)).Label(label).Style(buttonCompactTextPad, s.Height(Sizes.Compact*f.Scale))
	Tooltip(b, label)
	Press(b, ActionSecondary)
	b.Children(func() {
		ui.Text(title).Style(buttonTitleMetaStyle, f.Style(Type.Meta).Attr())
	})
	return b
}
