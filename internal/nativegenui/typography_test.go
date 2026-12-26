package nativegenui

import (
	"math"
	"strconv"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestReaderFollowsEditorSize(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([Text("Reading"), Card([Text("Compact")]), results, chart])`,
		`results = Table(["Item", "Long column name that wraps onto multiple lines", "Shipping", "Inventory", "Materials", "Equipment", "Total"], [["Cable", "North", "34567890", "56789012", "78901234", "98765432", "End"]])`,
		`chart = Chart("bar", [{month:"WWWWW0", cost:10},{month:"WWWWW1", cost:20},{month:"WWWWW2", cost:30},{month:"WWWWW3", cost:25},{month:"WWWWW4", cost:15},{month:"WWWWW5", cost:20}], "month")`)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 480, 820)
	defer app.Close()
	box := func(label string) ui.Rect {
		t.Helper()
		b, ok := app.FindText(label)
		if !ok {
			t.Fatalf("missing %q in %v", label, app.Texts())
		}
		return b
	}
	baseHeights := make(map[string]float32)
	for _, size := range []int{16, 15, 18, 22, 16} {
		if size == 22 {
			tok := p.win.EditorTokens().Peek()
			tok.Body.Size = float32(size)
			p.win.EditorTokens().(*ui.Signal[portrait.EditorTokens]).Set(tok)
		} else {
			p.win.SetPreference("mgo.editor.readingSize", strconv.Itoa(size))
		}
		app.Frame()
		app.Frame()
		fonts := v.reader().fonts
		regular, _ := fonts.Text("", false, false)
		compact, _ := fonts.Text("", true, false)
		scale := float32(size) / 16
		for _, sample := range []struct {
			label        string
			points, base float32
		}{
			{"Reading", regular, 16},
			{"Compact", compact, 15},
			{"Item", fonts.Label, 13},
			{"Cable", fonts.Field, 14},
			{"WWWWW0", fonts.Tick, 12},
		} {
			if want := sample.base * scale; sample.points != want {
				t.Errorf("%d pt %q font size %v, want %v", size, sample.label, sample.points, want)
			}
			h := box(sample.label).H
			base, measured := baseHeights[sample.label]
			if !measured {
				if h <= 0 {
					t.Fatalf("%q has no baseline height", sample.label)
				}
				baseHeights[sample.label] = h
				continue
			}
			if (size == 22 && h <= base) || math.Abs(float64(h/base-scale)) > 0.1 {
				t.Errorf("%d pt %q height %v from %v at 16 pt, want scale near %v", size, sample.label, h, base, scale)
			}
		}
		long := box("Long column name that wraps onto multiple lines")
		if long.H < 2*box("Item").H || long.Y+long.H > box("Cable").Y {
			t.Errorf("%d pt wrapped header %v, body %v", size, long, box("Cable"))
		}
		var right float32
		count := 0
		for _, label := range []string{"WWWWW0", "WWWWW1", "WWWWW2", "WWWWW3", "WWWWW4", "WWWWW5"} {
			if b, ok := app.FindText(label); ok {
				if b.X < right || b.X+b.W > 480 {
					t.Errorf("%d pt %s at %v overlaps or clips after %v", size, label, b, right)
				}
				right = b.X + b.W
				count++
			}
		}
		if count < 2 || (size == 22 && count > 3) {
			t.Errorf("%d pt shows %d chart labels", size, count)
		}
		if size == 22 {
			if box("End").X < 480 {
				t.Fatal("expected table overflow")
			}
			app.Scroll(ui.Point{X: 100, Y: box("Cable").Y + 5}, 2000, 0)
			app.Frame()
			if end := box("End"); end.X < 0 || end.X+end.W > 480-readingPadding {
				t.Errorf("last column unreachable: %v", end)
			}
		}
	}
}

func TestReaderSizeKeepsSourcePreview(t *testing.T) {
	v := newSourcePreviewView(t)
	v.index("# Overview\n\nAn overview.\n")
	win := testWindow()
	v.editor = win.EditorTokens()
	app := sourcePreviewTester(v)
	defer app.Close()
	app.Frame()
	openSourcePreview(t, app, "Overview")
	anchor := *v.previewTargets[0].anchor
	for _, change := range [][2]string{{"readingWidth", "720"}, {"codeSize", "14"}, {"readingSize", "18"}} {
		win.SetPreference("mgo.editor."+change[0], change[1])
		app.Frame()
		app.Frame()
		if !v.previewSource.open {
			t.Fatal(change, "closed preview")
		}
		if _, ok := app.AccessByRole(ui.RolePopup, "Source preview: Overview"); !ok {
			t.Fatal(change, "missing popup", app.Texts())
		}
		if change[0] != "readingSize" && !anchor.Valid() {
			t.Fatal(change, "rebuilt source button")
		}
		if !v.previewTargets[0].anchor.Valid() {
			t.Fatal(change, "missing current anchor")
		}
	}
	if v.reader().fonts.Regular != 18 {
		t.Fatal("reader did not update")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestReaderSizeWindowIsolation(t *testing.T) {
	a, b := newSourcePreviewView(t), newSourcePreviewView(t)
	first, second := testWindow(), testWindow()
	a.editor, b.editor = first.EditorTokens(), second.EditorTokens()
	left, right := sourcePreviewTester(a), sourcePreviewTester(b)
	defer left.Close()
	defer right.Close()
	left.Frame()
	right.Frame()
	first.SetPreference("mgo.editor.readingSize", "18")
	for _, app := range []*ui.Tester{left, right} {
		for i := 0; i < 5; i++ {
			app.Frame()
		}
		if app.FrameRequested() {
			t.Error("idle reader requested a frame")
		}
		uitest.AssertReactiveClean(t, app)
	}
	if a.reader().fonts.Regular != 18 || b.reader().fonts.Regular != 16 {
		t.Fatal("window font sizes", a.reader().fonts.Regular, b.reader().fonts.Regular)
	}
}

func TestReaderSizeComponents(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([Title("Heading","lg"), Badge("Status"), Quote("Quoted"), Code("Example"), List([ListItem("Entry")]), Checkbox($done,"Checked"), SegmentedControl($plan,[{value:"a",label:"First"},{value:"b",label:"Other"}]), RadioGroup($plan,["a","b"],"Options"), Button("Apply", @Set($done,true)), Select($plan,[{value:"a",label:"ChoiceA"},{value:"b",label:"ChoiceB"}],"Pick"), Input($name,"Name"), TextArea($name,"Remarks",null,3), DatePicker($when,"When")])`,
		`$done = false`, `$plan = "a"`, `$name = "Hello"`, `$when = "2026-06-01"`)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 600, 1400)
	defer app.Close()
	checkReaderHeights(t, app, p.win.EditorTokens().(*ui.Signal[portrait.EditorTokens]), []string{"Heading", "Status", "Quoted", "Example", "Entry", "Checked", "First", "a", "Apply", "ChoiceA"}, []string{"First", "Apply", "Pick", "Name", "Remarks", "When"})
}

func checkReaderHeights(t *testing.T, app *ui.Tester, editor *ui.Signal[portrait.EditorTokens], texts, controls []string) {
	t.Helper()
	base := map[string]float32{}
	for _, size := range []float32{16, 15, 18, 22} {
		tok := editor.Peek()
		tok.Body.Size = size
		editor.Set(tok)
		app.Frame()
		app.Frame()
		check := func(label string, h float32) {
			if size == 16 {
				base[label] = h
			}
			if h <= 0 || math.Abs(float64(h/base[label]-size/16)) > 0.1 || size == 22 && h <= base[label] {
				t.Errorf("%v pt %q height %v from %v", size, label, h, base[label])
			}

		}
		for _, label := range texts {
			box, ok := app.FindText(label)
			if !ok {
				t.Fatalf("missing %q in %v", label, app.Texts())
			}
			check(label, box.H)
		}
		for _, label := range controls {
			info := uitest.AccessNamed(t, app, label)
			check("control "+label, info.Bounds.H)
		}
	}
}

func TestReaderSizeV2(t *testing.T) {
	surface, err := Open(`{"version":2,"sources":{},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","components":[{"id":"root","component":"Tabs","tabs":[{"title":"TabOne","child":"col"},{"title":"TabTwo","child":"more"}]},{"id":"col","component":"Column","children":["body","table","points"]},{"id":"body","component":"Text","text":"Markdown"},{"id":"table","component":"ComparisonTable","title":"Fees","columns":["Plan","Price"],"rows":[["Basic","$2.15"]]},{"id":"points","component":"KeyPoints","items":["One","Two","Three","Four","Five"]},{"id":"more","component":"Text","text":"Other"}]}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	editor := ui.NewSignal(portrait.EditorFor(16, 13, 624))
	v := &documentView{editor: editor}
	v.reading.Load(surface)
	app := polishTester(v.drawReading, 620, 900)
	defer app.Close()
	checkReaderHeights(t, app, editor, []string{"TabOne", "Markdown", "Show all 5"}, []string{"Sort by Plan"})
	if cell, ok := app.FindText("Basic"); !ok || cell.W != 176 {
		t.Errorf("22 pt table column = %v, want 176 pt", cell)
	}
}
