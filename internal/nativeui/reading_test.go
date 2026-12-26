package nativeui

import (
	"math"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestWindowReadingOffsetTracksDocks(t *testing.T) {
	w := researchTestWindow(&preferenceStore{dir: t.TempDir(), values: map[string]string{"mgo.plugin.feynman": "on"}})
	w.install(Panels{Research: func() { ui.Text("Research content") }})
	doc := nativeeditor.New("Reading")
	w.documents = map[string]*openDocument{"notes": {source: doc, published: doc.Version(), scrollYPublished: true}}
	w.syncSignals()
	app := ui.NewTester(w.View, 1280, 820)
	defer app.Close()
	check := func(name string, width, shift float32) {
		t.Helper()
		app.Frame()
		app.Advance(time.Second)
		app.Frame()
		if app.FrameRequested() {
			t.Fatalf("%s: still requesting frames", name)
		}
		page, ok := app.AccessByRole(ui.RoleMain, "Document")
		if !ok || page.Bounds.W != width {
			t.Fatalf("%s: page %v, want width %v", name, page.Bounds, width)
		}
		r, ok := doc.RectUTF16(0)
		centered := max(float32(56), (width-624)/2+8)
		if got := centered - r.X; !ok || math.Abs(float64(got-shift)) > .001 {
			t.Fatalf("%s: shift %v, want %v, rect %v", name, got, shift, r)
		}
		uitest.AssertReactiveClean(t, app)
	}
	check("sidebar", 1019, 59.8)
	app.Key(ui.Cmd, ui.Key0)
	check("no docks", 1264, 0)
	app.Resize(1500, 820)
	app.Key(ui.Cmd|ui.Alt, ui.Key0)
	check("research only", 1111, 0)
	app.Key(ui.Cmd, ui.Key0)
	check("both docks", 866, 0)
	w.shell.leftWidth.Set(420)
	w.shell.rightWidth.Set(310)
	check("wider sidebar", 760, 8)
	w.shell.leftWidth.Set(360)
	w.shell.rightWidth.Set(370)
	check("same page width", 760, 0)
	app.Key(ui.Cmd|ui.Alt, ui.Key0)
	w.shell.leftWidth.Set(248)
	app.Resize(1019, 820)
	check("limited slack", 758, 7.6)
	app.Resize(640, 820)
	check("narrow", 624, 0)
}
