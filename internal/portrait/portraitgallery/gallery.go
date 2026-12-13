package portraitgallery

import (
	"fmt"
	"image"
	"image/draw"
	"slices"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Component string

type State string

const (
	Rest         State = "rest"
	Hover        State = "hover"
	Pressed      State = "pressed"
	FocusVisible State = "focus-visible"
	Disabled     State = "disabled"
	Loading      State = "loading"
	Selected     State = "selected"
	Invalid      State = "invalid"
	LongCJK      State = "long-cjk"
)

var States = []State{Rest, Hover, Pressed, FocusVisible, Disabled, Loading, Selected, Invalid, LongCJK}

type Preference string

const (
	Default            Preference = "default"
	HighContrast       Preference = "high-contrast"
	ReduceTransparency Preference = "reduce-transparency"
)

var Preferences = []Preference{Default, HighContrast, ReduceTransparency}

type Surface string

const (
	Paper  Surface = "paper"
	Chrome Surface = "chrome"
	Glass  Surface = "glass"
)

var Surfaces = []Surface{Paper, Chrome, Glass}

type Cell struct {
	Component  Component
	State      State
	Preference Preference
	Surface    Surface

	drive bool
}

type Definition struct {
	Name             Component
	Role             ui.AccessRole
	Label, LongLabel string
	AllowedSurfaces  []Surface

	build func(Cell) ui.Element
}

var registry = struct {
	order  []Component
	byName map[Component]Definition
}{byName: make(map[Component]Definition)}

func register(d Definition) {
	if d.Name == "" || d.Role == ui.RoleNone || d.Label == "" || d.LongLabel == "" || d.build == nil {
		panic("portraitgallery: incomplete definition " + string(d.Name))
	}
	if _, exists := registry.byName[d.Name]; exists {
		panic("portraitgallery: duplicate component " + string(d.Name))
	}
	d.AllowedSurfaces = slices.Clone(d.AllowedSurfaces)
	registry.order = append(registry.order, d.Name)
	registry.byName[d.Name] = d
}

func Components() []Definition {
	out := make([]Definition, 0, len(registry.order))
	for _, name := range registry.order {
		d, _ := Lookup(name)
		out = append(out, d)
	}
	return out
}

func Lookup(name Component) (Definition, bool) {
	d, ok := registry.byName[name]
	d.AllowedSurfaces = slices.Clone(d.AllowedSurfaces)
	return d, ok
}

func normalize(cell Cell) Cell {
	if cell.State == "" {
		cell.State = Rest
	}
	if cell.Preference == "" {
		cell.Preference = Default
	}
	if cell.Surface == "" {
		cell.Surface = Paper
	}
	return cell
}

func (d Definition) ValidateSurface(surface Surface) error {
	if !slices.Contains(Surfaces, surface) {
		return fmt.Errorf("portraitgallery: unknown surface %q", surface)
	}
	if len(d.AllowedSurfaces) != 0 && !slices.Contains(d.AllowedSurfaces, surface) {
		return fmt.Errorf("portraitgallery: %s allows only %v, not %s", d.Name, d.AllowedSurfaces, surface)
	}
	return nil
}

func Validate(cell Cell) error {
	cell = normalize(cell)
	d, ok := Lookup(cell.Component)
	if !ok {
		return fmt.Errorf("portraitgallery: unknown component %q", cell.Component)
	}
	if !slices.Contains(States, cell.State) {
		return fmt.Errorf("portraitgallery: unknown state %q", cell.State)
	}
	if !slices.Contains(Preferences, cell.Preference) {
		return fmt.Errorf("portraitgallery: unknown preference %q", cell.Preference)
	}
	return d.ValidateSurface(cell.Surface)
}

func Build(cell Cell) ui.Element {
	cell = normalize(cell)
	if err := Validate(cell); err != nil {
		panic(err)
	}
	d, _ := Lookup(cell.Component)
	return d.build(cell).Style(s.MaxWidth(cellWidth - 24))
}

func labelFor(cell Cell) string {
	d, _ := Lookup(cell.Component)
	if cell.State == LongCJK {
		return d.LongLabel
	}
	return d.Label
}

func controlState(e ui.Element, cell Cell) ui.Element {
	if cell.State == Disabled {
		e.Disabled(true)
	}
	return e
}

const (
	cellWidth    = 144
	cellHeight   = 140
	headerHeight = 28
)

func cellName(cell Cell) string {
	return fmt.Sprintf("%s / %s / %s / %s", cell.Component, cell.State, cell.Preference, cell.Surface)
}

func sheetHeader(component Component, preference Preference, surface Surface) ui.Element {
	e := ui.Box().Style(
		s.Width(float32(cellWidth*len(States))),
		s.Height(headerHeight),
		portrait.BackgroundStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Chrome }),
		s.Padding(5, 10),
	)
	e.Children(func() {
		ui.Text(fmt.Sprintf("%s · %s · %s", component, preference, surface)).
			Style(portrait.Type.Meta.Attr(), portrait.ColorStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Ink2 }))
	})
	return e
}

func cellView(cell Cell) ui.Element {
	cell = normalize(cell)
	root := ui.Box().Style(s.Width(cellWidth), s.Height(cellHeight)).Role(ui.RoleGroup).Label(cellName(cell))
	root.Children(func() {
		if cell.Surface == Glass {
			root.Style(portrait.BackgroundStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Chrome }))
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(12), s.Top(32), s.Width(58), s.Height(60),
				portrait.BackgroundStyle(func(t *portrait.Tokens) s.Color { return t.Tones.Accent.Soft }),
			).IgnoreInput(true).AccessHidden(true)
			ui.Box().Style(
				s.Position(s.Absolute), s.Right(8), s.Top(24), s.Width(48), s.Height(68),
				portrait.BackgroundStyle(func(t *portrait.Tokens) s.Color { return t.Tones.Info.Wash }),
			).IgnoreInput(true).AccessHidden(true)
		}
		panel := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(7, 9), s.Gap(5))
		switch cell.Surface {
		case Paper:
			panel.Style(s.Background(s.Palette.Background))
		case Chrome:
			panel.Style(portrait.BackgroundStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Chrome }))
		case Glass:
			portrait.ApplyGlass(panel, func(t *portrait.Tokens) portrait.Glass { return t.Materials.Glass })
		}
		panel.Children(func() {
			ui.Text(string(cell.State)).Style(portrait.Type.Meta.Attr(), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
			ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				Build(cell)
			})
		})
	})
	return root
}

func Sheet(component Component, preference Preference, surface Surface) ui.Element {
	cell := normalize(Cell{Component: component, Preference: preference, Surface: surface})
	if err := Validate(cell); err != nil {
		panic(err)
	}
	return ui.Column().Key("sheet:" + string(component) + ":" + string(preference) + ":" + string(surface)).Style(s.Align(s.Start)).Children(func() {
		sheetHeader(component, cell.Preference, cell.Surface)
		ui.Row().Children(func() {
			for _, state := range States {
				cellView(Cell{Component: component, State: state, Preference: cell.Preference, Surface: cell.Surface})
			}
		})
	})
}

type cellRender struct {
	image  *image.RGBA
	tester *ui.Tester
	cell   Cell
	def    Definition
	target ui.AccessInfo
}

func preferences(p Preference) ui.Preferences {
	return ui.Preferences{HighContrast: p == HighContrast, ReduceTransparency: p == ReduceTransparency}
}

type cellSession struct {
	preference Preference
	tester     *ui.Tester
	cellSig    *ui.Signal[Cell]
	seqSig     *ui.Signal[int]
	pressed    bool
	px, py     float32
}

func newCellSession(pref Preference) *cellSession {
	sess := &cellSession{
		preference: pref,
		cellSig:    ui.NewSignal(Cell{}),
		seqSig:     ui.NewSignal(0),
	}
	sess.tester = ui.NewTesterWith(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Dynamic(func() {
			seq := sess.seqSig.Get()
			cell := sess.cellSig.Get()
			if cell.Component == "" {
				return
			}
			ui.Box().Key(fmt.Sprintf("s%d:%s", seq, cellName(cell))).Children(func() {
				cellView(cell)
			})
		})
	}, cellWidth, cellHeight, ui.TesterOptions{Preferences: preferences(pref)})
	return sess
}

func (sess *cellSession) render(cell Cell, needImage bool) (cellRender, error) {
	cell = normalize(cell)
	cell.drive = true
	if err := Validate(cell); err != nil {
		return cellRender{}, err
	}
	tt := sess.tester
	if sess.pressed {
		tt.Release(ui.Point{X: sess.px, Y: sess.py})
		sess.pressed = false
	}
	sess.cellSig.Set(Cell{})
	tt.Frame()
	sess.cellSig.Set(cell)
	sess.seqSig.Set(sess.seqSig.Peek() + 1)
	tt.MoveTo(ui.Point{})
	tt.Frame()
	d, _ := Lookup(cell.Component)
	target, ok := tt.AccessByRole(d.Role, labelFor(cell))
	if !ok {
		return cellRender{}, fmt.Errorf("portraitgallery: %s has no %v named %q", cellName(cell), d.Role, labelFor(cell))
	}
	cx, cy := target.Bounds.X+target.Bounds.W/2, target.Bounds.Y+target.Bounds.H/2
	switch cell.State {
	case Hover:
		tt.MoveTo(ui.Point{X: cx, Y: cy})
		tt.Advance(time.Second)
	case Pressed:
		tt.MoveTo(ui.Point{X: cx, Y: cy})
		tt.Press(ui.Point{X: cx, Y: cy}, 0)
		tt.Advance(300 * time.Millisecond)
		sess.pressed, sess.px, sess.py = true, cx, cy
	case FocusVisible:
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	case Loading:
		tt.Advance(225 * time.Millisecond)
	}
	var img *image.RGBA
	if needImage {
		img = tt.Image()
	}
	return cellRender{image: img, tester: tt, cell: cell, def: d, target: target}, nil
}

func renderSheetWith(session *cellSession, component Component, preference Preference, surface Surface, needImage bool, inspect func(cellRender)) (*image.RGBA, error) {
	cell := normalize(Cell{Component: component, Preference: preference, Surface: surface})
	if err := Validate(cell); err != nil {
		return nil, err
	}
	if session == nil {
		session = newCellSession(cell.Preference)
	}
	width := cellWidth * len(States)
	var sheet *image.RGBA
	if needImage {
		header := ui.NewTesterWith(func() {
			portrait.SetTheme(portrait.DefaultSpace, false)
			sheetHeader(component, cell.Preference, cell.Surface)
		}, float32(width), headerHeight, ui.TesterOptions{Preferences: preferences(cell.Preference)})
		sheet = image.NewRGBA(image.Rect(0, 0, width, headerHeight+cellHeight))
		draw.Draw(sheet, image.Rect(0, 0, width, headerHeight), header.Image(), image.Point{}, draw.Src)
	}
	for i, state := range States {
		rendered, err := session.render(Cell{Component: component, State: state, Preference: cell.Preference, Surface: cell.Surface}, needImage)
		if err != nil {
			return nil, err
		}
		if inspect != nil {
			inspect(rendered)
		}
		if sheet != nil {
			at := image.Rect(i*cellWidth, headerHeight, (i+1)*cellWidth, headerHeight+cellHeight)
			draw.Draw(sheet, at, rendered.image, image.Point{}, draw.Src)
		}
	}
	return sheet, nil
}

func RenderSheet(component Component, preference Preference, surface Surface) (*image.RGBA, error) {
	return renderSheetWith(nil, component, preference, surface, true, nil)
}
