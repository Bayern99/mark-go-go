package nativegenui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func externalTheme(t *testing.T, draw func()) (*ui.Tester, *ui.Signal[bool]) {
	dark := ui.NewSignal(false)
	app := ui.NewTesterWith(func() {
		c := ui.Current()
		ui.Watch(dark.Get, func(next, _ bool) { c.SetTheme(portrait.ThemePtr(portrait.DefaultSpace, next)) })
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(128, 128, 128))).Children(draw)
	}, 640, 480, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	t.Cleanup(app.Close)
	app.Frame()
	return app, dark
}

func TestExternalShimmer(t *testing.T) {
	app, dark := externalTheme(t, func() { shimmering(ui.Box().Style(style.Width(100), style.Height(40))) })
	before := app.Image().RGBAAt(20, 20)
	dark.Set(true)
	app.Frame()
	if app.Image().RGBAAt(20, 20) == before {
		t.Fatal("skeleton retained light fill")
	}
}

func TestExternalSourceFrame(t *testing.T) {
	view, err := Open(statementJSON(t, `root = Col([Source(["s"], [Card([Text("A")]), Card([Text("B")])])])`))
	if err != nil {
		t.Fatal(err)
	}
	var r Reading
	r.Load(view)
	var owner ui.Element
	r.Sources = func(n Node) {
		if n.Framed {
			owner = r.owners.owner()
		}
	}
	app, dark := externalTheme(t, r.View)
	if !owner.Valid() {
		t.Fatal("missing source frame")
	}
	b := owner.Bounds()
	x, y := int(b.X+b.W/2), int(b.Y+5)
	before := app.Image().RGBAAt(x, y)
	dark.Set(true)
	app.Frame()
	if app.Image().RGBAAt(x, y) == before {
		t.Fatal("source retained light fill")
	}
}

func TestExternalHoveredSource(t *testing.T) {
	v := &documentView{}
	v.reading.surface = &Surface{}
	p := &panel{}
	app, dark := externalTheme(t, func() {
		owner := ui.Column().Style(style.Width(400), style.Height(200))
		owner.Children(func() {
			v.reading.owners.enter(owner)
			defer v.reading.owners.leave()
			p.drawSources(v, workspace.DocumentInfo{}, Node{ID: "source"}, false)
		})
	})
	app.MoveTo(ui.Point{X: 60, Y: 100})
	app.Frame()
	before := app.Image().RGBAAt(60, 100)
	dark.Set(true)
	app.Frame()
	if app.Image().RGBAAt(60, 100) == before {
		t.Fatal("hover retained light fill")
	}
}

func TestExternalPopoverResize(t *testing.T) {
	narrow := ui.NewSignal(false)
	var app *ui.Tester
	var panel ui.Element
	app = ui.NewTester(func() {
		ui.Watch(narrow.Get, func(next, _ bool) {
			if next {
				app.Resize(220, 400)
			}
		})
		panel = ui.Column().Style(style.Height(100))
		constrainPopoverInPane(panel, ui.Element{}, &documentView{}, 400, nil)
	}, 640, 400)
	defer app.Close()
	app.Frame()
	narrow.Set(true)
	app.Frame()
	if got := panel.Bounds().W; got != 220-2*portrait.Shell.PageInset {
		t.Fatalf("popover width %v", got)
	}
}
