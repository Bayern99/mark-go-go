package portrait

import s "github.com/egoist/mygo/style"

type DiffLayout struct {
	Range, Lines, Conflict  TypeStyle
	NumberWidth, SigilWidth float32
	PanelMax, PanelMin      float32
	Radius                  float32
}

var Diff = DiffLayout{
	Range:       TypeStyle{FontMono, Type.Meta.Size, Type.Meta.Size * 1.3, 0},
	Lines:       TypeStyle{FontMono, Type.Meta.Size, Type.Meta.Size * 1.45, 0},
	Conflict:    Type.Meta,
	NumberWidth: 3 * MonoAdvance * Type.Meta.Size,
	SigilWidth:  1.5 * MonoAdvance * Type.Meta.Size,
	PanelMax:    250,
	PanelMin:    76,
	Radius:      Radii.M,
}

type DiffTokens struct {
	Range, Lines, Conflict  TypeStyle
	Insert, Delete          s.Color
	NumberWidth, SigilWidth float32
	PanelMax, PanelMin      float32
	Radius                  float32
}

const MonoAdvance = 0.6

func diffFor(p Palette, dark bool) DiffTokens {
	insert, remove := float32(0.12), float32(0.10)
	if dark {
		insert, remove = 0.16, 0.14
	}
	return DiffTokens{
		Range:       Diff.Range,
		Lines:       Diff.Lines,
		Conflict:    Diff.Conflict,
		Insert:      p.Success.Alpha(insert),
		Delete:      p.Danger.Alpha(remove),
		NumberWidth: Diff.NumberWidth,
		SigilWidth:  Diff.SigilWidth,
		PanelMax:    Diff.PanelMax,
		PanelMin:    Diff.PanelMin,
		Radius:      Diff.Radius,
	}
}
