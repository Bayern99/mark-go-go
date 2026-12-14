package portrait

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type vectorFillKind int

const (
	fillNone vectorFillKind = iota
	fillSolid
	fillLinear
	fillCallerTint
	fillCaller
)

type vectorFill struct {
	kind  vectorFillKind
	color s.Color
	from  s.Color
	to    s.Color
	angle float32
	stops []ui.GradientStop
}

func callerTintFill() vectorFill { return vectorFill{kind: fillCallerTint} }
func callerFill() vectorFill     { return vectorFill{kind: fillCaller} }

type vectorLayer struct {
	path    *ui.Path
	fill    vectorFill
	opacity float32
	minSize float32
}

type vectorIcon struct {
	block  *ui.Path
	line   *ui.Path
	bold   *ui.Path
	layers []vectorLayer
}

func duotoneIcon(name string) *vectorIcon {
	p := phosphorIconPaths[name]
	v := &vectorIcon{block: vpath(p.Block), line: vpath(p.Line), bold: vpath(p.Bold)}
	v.layers = []vectorLayer{
		{path: v.block, fill: callerTintFill()},
		{path: v.line, fill: callerFill()},
	}
	return v
}

func vpath(d string) *ui.Path { return ui.MustParsePath(d) }

func vrect(x, y, w, h, r float32) *ui.Path {
	const k = 0.5522847498
	p := &ui.Path{}
	p.MoveTo(x+r, y).
		LineTo(x+w-r, y).
		CubeTo(x+w-r+r*k, y, x+w, y+r-r*k, x+w, y+r).
		LineTo(x+w, y+h-r).
		CubeTo(x+w, y+h-r+r*k, x+w-r+r*k, y+h, x+w-r, y+h).
		LineTo(x+r, y+h).
		CubeTo(x+r-r*k, y+h, x, y+h-r+r*k, x, y+h-r).
		LineTo(x, y+r).
		CubeTo(x, y+r-r*k, x+r-r*k, y, x+r, y)
	return p.Close()
}

const vectorViewBox = 256

func vectorLuminance(c s.Color) float64 {
	lin := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(float64(c.R)/255) + 0.7152*lin(float64(c.G)/255) + 0.0722*lin(float64(c.B)/255)
}

func vectorContrast(fg, bg s.Color) float64 {
	fg = fg.Over(bg)
	l1, l2 := vectorLuminance(fg), vectorLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func (f vectorFill) resolve(dark bool, caller s.Color) (s.Color, *ui.LinearGradient) {
	switch f.kind {
	case fillNone:
		return s.Color{}, nil
	case fillSolid:
		return f.color, nil
	case fillLinear:
		if len(f.stops) > 0 {
			stops := append([]ui.GradientStop(nil), f.stops...)
			return s.Color{}, &ui.LinearGradient{Angle: f.angle, Oklab: true, Stops: stops}
		}
		return s.Color{}, &ui.LinearGradient{From: f.from, To: f.to, Angle: f.angle, Oklab: true}
	case fillCallerTint:
		alpha := float32(0.16)
		if dark {
			alpha = 0.22
		}
		return caller.Alpha(alpha), nil
	case fillCaller:
		return caller, nil
	}
	return s.Color{}, nil
}

func drawVectorLayer(p *ui.Painter, l vectorLayer, dark bool, size float32, spec GlyphSpec) {
	if l.minSize > 0 && size < l.minSize {
		return
	}
	color, grad := l.fill.resolve(dark, spec.Color)
	if l.opacity > 0 && l.opacity < 1 {
		if grad != nil {
			for i := range grad.Stops {
				grad.Stops[i].Color = grad.Stops[i].Color.Alpha(l.opacity)
			}
			grad.From = grad.From.Alpha(l.opacity)
			grad.To = grad.To.Alpha(l.opacity)
		} else {
			color = color.Alpha(l.opacity)
		}
	}
	if grad != nil {
		p.FillPathGradient(l.path, *grad)
	} else if l.fill.kind != fillNone {
		p.FillPath(l.path, color)
	}
}

func drawVectorIcon(p *ui.Painter, v *vectorIcon, dark bool, size float32, spec GlyphSpec) {
	for _, l := range v.layers {
		if spec.Disabled && l.fill.kind == fillCallerTint {
			continue
		}
		drawVectorLayer(p, l, dark, size, spec)
	}
}

type vectorDrawKey struct {
	v        *vectorIcon
	mirror   bool
	size     float32
	color    s.Color
	disabled bool
}

var (
	vectorDrawMu    sync.RWMutex
	vectorDrawCache = map[vectorDrawKey]func(*ui.Painter, ui.Rect){}
)

func vectorDrawFn(k vectorDrawKey) func(*ui.Painter, ui.Rect) {
	vectorDrawMu.RLock()
	fn, ok := vectorDrawCache[k]
	vectorDrawMu.RUnlock()
	if ok {
		return fn
	}
	fn = func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 || p.Preferences().HighContrast {
			return
		}
		tok := TokensIn(p)
		color := k.color
		if color.IsSet() {
			color = p.Theme().Resolve(color)
		} else {
			color = tok.Colors.Ink2
		}
		spec := GlyphSpec{Color: color, Disabled: k.disabled}
		scale := r.W / vectorViewBox
		transform := ui.Scaling(scale, scale).Then(ui.Translation(r.X, r.Y))
		if k.mirror {
			transform = ui.Translation(vectorViewBox, 0).Then(ui.Scaling(-1, 1)).
				Then(ui.Scaling(scale, scale)).Then(ui.Translation(r.X, r.Y))
		}
		p.Transform(transform.Around(0, 0), func() {
			drawVectorIcon(p, k.v, tok.Dark, k.size, spec)
		})
	}
	vectorDrawMu.Lock()
	if len(vectorDrawCache) >= 1024 {
		clear(vectorDrawCache)
	}
	vectorDrawCache[k] = fn
	vectorDrawMu.Unlock()
	return fn
}

func vectorGlyph(icon Icon, size float32, spec GlyphSpec) ui.Element {
	c := ui.Current()
	box := ui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).AccessHidden(true)
	box.Children(func() {
		ui.Show(func() bool { return c.Preferences().HighContrast }, func() {
			e := icon.Apply(ui.Text(icon.Glyph), size).AccessHidden(true)
			if spec.ColorFunc != nil {
				e.Style(ColorStyle(spec.ColorFunc))
			} else if spec.Color.IsSet() {
				e.Style(s.TextColor(spec.Color))
			}
		})
	})
	if spec.ColorFunc != nil {
		var curColor s.Color
		colorFn := spec.ColorFunc
		ui.Effect(func() {
			curColor = colorFn(TokensOf(c))
			box.Repaint()
		})
		v, mirror, disabled := icon.Vector, icon.Mirror, spec.Disabled
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 || p.Preferences().HighContrast {
				return
			}
			tok := TokensIn(p)
			color := curColor
			if color.IsSet() {
				color = p.Theme().Resolve(color)
			} else {
				color = tok.Colors.Ink2
			}
			gs := GlyphSpec{Color: color, Disabled: disabled}
			scale := r.W / vectorViewBox
			transform := ui.Scaling(scale, scale).Then(ui.Translation(r.X, r.Y))
			if mirror {
				transform = ui.Translation(vectorViewBox, 0).Then(ui.Scaling(-1, 1)).
					Then(ui.Scaling(scale, scale)).Then(ui.Translation(r.X, r.Y))
			}
			p.Transform(transform.Around(0, 0), func() {
				drawVectorIcon(p, v, tok.Dark, size, gs)
			})
		})
		return box
	}
	box.Draw(vectorDrawFn(vectorDrawKey{
		v:        icon.Vector,
		mirror:   icon.Mirror,
		size:     size,
		color:    spec.Color,
		disabled: spec.Disabled,
	}))
	return box
}

var vectorIcons = map[string]*vectorIcon{
	"IconFolder":                duotoneIcon("IconFolder"),
	"IconFileText":              duotoneIcon("IconFileText"),
	"IconMagnifyingGlass":       duotoneIcon("IconMagnifyingGlass"),
	"IconGear":                  duotoneIcon("IconGear"),
	"IconTrash":                 duotoneIcon("IconTrash"),
	"IconStar":                  duotoneIcon("IconStar"),
	"IconSlidersHorizontal":     duotoneIcon("IconSlidersHorizontal"),
	"IconPalette":               duotoneIcon("IconPalette"),
	"IconKeyboard":              duotoneIcon("IconKeyboard"),
	"IconPuzzlePiece":           duotoneIcon("IconPuzzlePiece"),
	"IconPlugs":                 duotoneIcon("IconPlugs"),
	"IconWrench":                duotoneIcon("IconWrench"),
	"IconSparkle":               duotoneIcon("IconSparkle"),
	"IconAtom":                  duotoneIcon("IconAtom"),
	"IconFolderOpen":            duotoneIcon("IconFolderOpen"),
	"IconFolderPlus":            duotoneIcon("IconFolderPlus"),
	"IconFolderMinus":           duotoneIcon("IconFolderMinus"),
	"IconCopy":                  duotoneIcon("IconCopy"),
	"IconPaperclip":             duotoneIcon("IconPaperclip"),
	"IconPencil":                duotoneIcon("IconPencil"),
	"IconPushPin":               duotoneIcon("IconPushPin"),
	"IconLightbulb":             duotoneIcon("IconLightbulb"),
	"IconEye":                   duotoneIcon("IconEye"),
	"IconPaperPlaneRight":       duotoneIcon("IconPaperPlaneRight"),
	"IconCube":                  duotoneIcon("IconCube"),
	"IconExport":                duotoneIcon("IconExport"),
	"IconNote":                  duotoneIcon("IconNote"),
	"IconClockCounterClockwise": duotoneIcon("IconClockCounterClockwise"),
	"IconCode":                  duotoneIcon("IconCode"),
	"IconCommand":               duotoneIcon("IconCommand"),
}

var (
	IconFolder                = Icon{Glyph: "\ue24a", Vector: vectorIcons["IconFolder"]}
	IconFileText              = Icon{Glyph: "\ue23a", Vector: vectorIcons["IconFileText"]}
	IconMagnifyingGlass       = Icon{Glyph: "\ue30c", Vector: vectorIcons["IconMagnifyingGlass"]}
	IconGear                  = Icon{Glyph: "\ue272", Vector: vectorIcons["IconGear"]}
	IconTrash                 = Icon{Glyph: "\ue4a6", Vector: vectorIcons["IconTrash"]}
	IconStar                  = Icon{Glyph: "\ue46a", Vector: vectorIcons["IconStar"]}
	IconSlidersHorizontal     = Icon{Glyph: "\ue434", Vector: vectorIcons["IconSlidersHorizontal"]}
	IconPalette               = Icon{Glyph: "\ue6c8", Vector: vectorIcons["IconPalette"]}
	IconKeyboard              = Icon{Glyph: "\ue2d8", Vector: vectorIcons["IconKeyboard"]}
	IconPuzzlePiece           = Icon{Glyph: "\ue596", Vector: vectorIcons["IconPuzzlePiece"]}
	IconPlugs                 = Icon{Glyph: "\ueb56", Vector: vectorIcons["IconPlugs"]}
	IconWrench                = Icon{Glyph: "\ue5d4", Vector: vectorIcons["IconWrench"]}
	IconSparkle               = Icon{Glyph: "\ue6a2", Vector: vectorIcons["IconSparkle"]}
	IconAtom                  = Icon{Glyph: "\ue5e4", Vector: vectorIcons["IconAtom"]}
	IconFolderOpen            = Icon{Glyph: "\ue256", Vector: vectorIcons["IconFolderOpen"]}
	IconFolderPlus            = Icon{Glyph: "\ue258", Vector: vectorIcons["IconFolderPlus"]}
	IconFolderMinus           = Icon{Glyph: "\ue254", Vector: vectorIcons["IconFolderMinus"]}
	IconCopy                  = Icon{Glyph: "\ue1ca", Vector: vectorIcons["IconCopy"]}
	IconPaperclip             = Icon{Glyph: "\ue39a", Vector: vectorIcons["IconPaperclip"]}
	IconPencil                = Icon{Glyph: "\ue3ae", Vector: vectorIcons["IconPencil"]}
	IconPushPin               = Icon{Glyph: "\ue3e2", Vector: vectorIcons["IconPushPin"]}
	IconLightbulb             = Icon{Glyph: "\ue2dc", Vector: vectorIcons["IconLightbulb"]}
	IconEye                   = Icon{Glyph: "\ue220", Vector: vectorIcons["IconEye"]}
	IconPaperPlaneRight       = Icon{Glyph: "\ue396", Vector: vectorIcons["IconPaperPlaneRight"]}
	IconCube                  = Icon{Glyph: "\ue1da", Vector: vectorIcons["IconCube"]}
	IconExport                = Icon{Glyph: "\ueaf0", Vector: vectorIcons["IconExport"]}
	IconNote                  = Icon{Glyph: "\ue348", Vector: vectorIcons["IconNote"]}
	IconClockCounterClockwise = Icon{Glyph: "\ue1a0", Vector: vectorIcons["IconClockCounterClockwise"]}
	IconCode                  = Icon{Glyph: "\ue1bc", Vector: vectorIcons["IconCode"]}
	IconCommand               = Icon{Glyph: "\ue1c4", Vector: vectorIcons["IconCommand"]}
)
