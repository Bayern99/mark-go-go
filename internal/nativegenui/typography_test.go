package nativegenui

import (
	"math"
	"strconv"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestReaderFollowsEditorSize(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([Text("Reading"), Card([Text("Compact")]), results, chart])`,
		`results = Table(["Item", "Long column name that wraps onto multiple lines", "Shipping", "Inventory", "Materials", "Equipment", "Total"], [["Cable", "North", "34567890", "56789012", "78901234", "98765432", "End"]])`,
		`chart = Chart("bar", [{month:"January", cost:10},{month:"February", cost:20},{month:"March", cost:30},{month:"April", cost:25},{month:"May", cost:15},{month:"June", cost:20}], "month")`)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 480, 820)
	box := func(label string) ui.Rect {
		t.Helper()
		b, ok := app.FindText(label)
		if !ok {
			t.Fatalf("missing %q in %v", label, app.Texts())
		}
		return b
	}
	baseHeights := make(map[string]float32)
	for _, size := range []int{16, 18, 22, 16} {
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
			{"January", fonts.Tick, 12},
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
		for _, label := range []string{"January", "February", "March", "April", "May", "June"} {
			if b, ok := app.FindText(label); ok {
				if b.X < right || b.X+b.W > 480 {
					t.Errorf("%d pt %s at %v overlaps or clips after %v", size, label, b, right)
				}
				right = b.X + b.W
				count++
			}
		}
		if count < 2 {
			t.Errorf("%d pt shows only %d chart labels", size, count)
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
