package nativeui

import (
	"image"
	"os"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const sampleRowTitle = "Quiet Software Notes.md"

func inkArea(img *image.RGBA, area image.Rectangle, paper s.Color) (width, height, count int) {
	minX, minY, maxX, maxY := area.Max.X, area.Max.Y, area.Min.X-1, area.Min.Y-1
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			px := img.RGBAAt(x, y)
			if near(s.RGB(px.R, px.G, px.B), paper, 20) {
				continue
			}
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
			count++
		}
	}
	if maxX < minX || maxY < minY {
		return 0, 0, 0
	}
	return maxX - minX + 1, maxY - minY + 1, count
}

func paperBands(t *testing.T, height int, build func()) (*ui.Tester, *image.RGBA) {
	t.Helper()
	app := ui.NewTester(func() {
		applyTestTheme(portrait.DefaultSpace, portrait.Light)
		build()
	}, 400, float32(height))
	app.SetScale(2)
	app.Frame()
	app.Frame()
	t.Cleanup(func() { uitest.AssertReactiveClean(t, app) })
	return app, app.Image()
}

func TestFileRowTitlesAreMetaSized(t *testing.T) {
	const titleLeft = 30
	tok := portrait.Resolve(portrait.DefaultSpace, false)

	app, img := paperBands(t, 84, func() {
		textBand := func(st portrait.TypeStyle) {
			ui.Row().Style(s.Height(portrait.Sizes.Regular), s.Padding(0, 0, 0, titleLeft), s.Align(s.Center)).Children(func() {
				st.Apply(ui.Text(sampleRowTitle)).Style(s.TextColor(tok.Colors.Ink))
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Paper)).Children(func() {
			navRow(navItem{key: "file", title: sampleRowTitle, icon: portrait.IconFileText})
			textBand(portrait.Type.Meta)
			textBand(portrait.Type.UI)
		})
	})
	paper := tok.Colors.Paper
	rowEnd := int(portrait.Sizes.Regular * 2)
	row := image.Rect(titleLeft*2, 0, 400*2, rowEnd)
	meta := image.Rect(titleLeft*2, rowEnd, 400*2, 2*rowEnd)
	uiBand := image.Rect(titleLeft*2, 2*rowEnd, 400*2, 3*rowEnd)
	_, rowHeight, _ := inkArea(img, row, paper)
	_, metaHeight, _ := inkArea(img, meta, paper)
	_, uiHeight, _ := inkArea(img, uiBand, paper)
	if rowHeight != metaHeight {
		t.Fatalf("file row title ink is %dpx tall, want Meta's %dpx", rowHeight, metaHeight)
	}
	if rowHeight >= uiHeight {
		t.Fatalf("file row title ink is %dpx tall, want it under the UI step's %dpx", rowHeight, uiHeight)
	}
	info, ok := app.AccessByRole(ui.RoleTreeItem, sampleRowTitle)
	if !ok {
		t.Fatalf("the file row is not in the tree")
	}
	if info.Bounds.H != portrait.Sizes.Regular {
		t.Fatalf("file row height = %v, want %v", info.Bounds.H, portrait.Sizes.Regular)
	}
}

func TestSelectedFileRowIsHeavier(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	_, img := paperBands(t, 80, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Paper)).Children(func() {
			inkFn := func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink }
			navRow(navItem{key: "plain", title: "Quiet Notes", icon: portrait.IconFileText, inkFn: inkFn})
			navRow(navItem{key: "selected", title: "Quiet Notes", icon: portrait.IconFileText, inkFn: inkFn, selected: func() bool { return true }})
		})
	})
	paper := tok.Colors.Paper
	rowEnd := int(portrait.Sizes.Regular * 2)
	const textInset = 6 * 2
	_, _, plain := inkArea(img, image.Rect(30*2, textInset, 400*2, rowEnd-textInset), paper)
	_, _, selected := inkArea(img, image.Rect(30*2, rowEnd+textInset, 400*2, 2*rowEnd-textInset), paper)
	if selected <= plain {
		t.Fatalf("the selected row's title has %d ink pixels, no more than the %d of an inactive row", selected, plain)
	}
}

func TestSelectedNavRowUsesAnEchoWash(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	under := func(kind string) (height, shadow, ground uint32) {
		app := ui.NewTester(func() {
			applyTestTheme(portrait.DefaultSpace, portrait.Light)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Paper), s.Padding(40)).Children(func() {
				switch kind {
				case "nav":
					navRow(navItem{key: "selected", title: "Quiet Notes", icon: portrait.IconFileText, selected: func() bool { return true }, echo: true, group: "files"})
				case "capsule":
					row := ui.Row().Style(s.Width(s.Fill), s.MinHeight(portrait.Sizes.Regular), s.Radius(portrait.Radii.M))
					row.Children(func() { portrait.RowCapsule(row, func() bool { return true }, "files") })
				default:
					row := ui.Row().Style(s.Width(s.Fill), s.MinHeight(portrait.Sizes.Regular), s.Radius(portrait.Radii.M))
					row.Children(func() { portrait.RowWash(row, func() bool { return true }, "files") })
				}
			})
		}, 280, 140)
		app.Frame()
		bottom := float32(40) + portrait.Sizes.Regular
		if kind == "nav" {
			info, ok := app.AccessByRole(ui.RoleTreeItem, "Quiet Notes")
			if !ok {
				t.Fatal("selected nav row is missing")
			}
			if info.Bounds.H != portrait.Sizes.Regular {
				t.Fatalf("selected nav row height = %v, want %v so the tree stays dense", info.Bounds.H, portrait.Sizes.Regular)
			}
			bottom = info.Bounds.Y + info.Bounds.H
		}
		luma := func(x, y int) uint32 {
			r, g, b, _ := app.Image().At(x, y).RGBA()
			return r + g + b
		}
		uitest.AssertReactiveClean(t, app)
		return uint32(bottom), luma(140, int(bottom)+2), luma(140, 120)
	}
	_, nav, ground := under("nav")
	_, capsule, _ := under("capsule")
	_, wash, _ := under("wash")
	if nav != wash || nav != ground {
		t.Fatalf("selected nav row shadow %d, echo wash %d, bare paper %d; echo rows must be flat", nav, wash, ground)
	}
	if capsule >= ground {
		t.Fatalf("paper capsule shadow %d should remain distinct from bare paper %d", capsule, ground)
	}
}

func TestOnlyTheSelectedTabIsHeavier(t *testing.T) {
	src, err := os.ReadFile("tabs.go")
	if err != nil {
		t.Fatal(err)
	}
	code := string(src)
	if got := strings.Count(code, "FontWeight(500)"); got != 1 {
		t.Fatalf("tabs.go sets a weight %d times, want the selected tab's one", got)
	}
	at := strings.Index(code, "FontWeight(500)")
	before := code[:at]
	branch := strings.LastIndex(before, "if selected() {")
	if branch < 0 || strings.Contains(before[branch:], "}") {
		t.Fatal("the tab weight must sit inside the selected tab's branch")
	}
}

func TestScrollEdgeMaskOnlyFadesWhatItMust(t *testing.T) {
	paper := portrait.Resolve(portrait.DefaultSpace, false).Colors.Paper
	stops := func(top, bottom bool) []float32 {
		mask := scrollEdgeMask(180, paper, top, bottom)
		at := make([]float32, len(mask.Stops))
		for i, stop := range mask.Stops {
			at[i] = stop.At
		}
		return at
	}
	atRest := stops(false, false)
	if atRest[0] != 0 || atRest[1] != 0 || atRest[2] != 1 || atRest[3] != 1 {
		t.Fatalf("a list at rest is masked at %v, want no fade at either edge", atRest)
	}
	scrolled := stops(true, true)
	if scrolled[1] != scrollEdgeFade || scrolled[2] != 1-scrollEdgeFade {
		t.Fatalf("a scrolled list is masked at %v, want a fade at both edges", scrolled)
	}
	atEnd := stops(true, false)
	if atEnd[1] != scrollEdgeFade || atEnd[2] != 1 {
		t.Fatalf("a list scrolled to its end is masked at %v, want the top fade only", atEnd)
	}
	if scrollEdgeFade > 0.03 {
		t.Fatalf("the edge fade is %v of the viewport, too wide to keep a row whole", scrollEdgeFade)
	}
}

func TestMarkdownExtensionIsMutedWithoutBreakingTruncation(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	paper := tok.Colors.Paper
	_, short := paperBands(t, 40, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper)).Children(func() {
			navRow(navItem{key: "short", title: "Notes.md", icon: portrait.IconFileText})
		})
	})
	muted := 0
	for y := 0; y < 40*2; y++ {
		for x := 30 * 2; x < 400*2; x++ {
			px := short.RGBAAt(x, y)
			if near(s.RGB(px.R, px.G, px.B), tok.Colors.Ink3, 12) {
				muted++
			}
		}
	}
	if muted < 8 {
		t.Fatalf("the .md extension shows %d pixels of the secondary ink, too few to be muted", muted)
	}

	long := "2024-11-03-a-very-long-analysis-document-name-that-keeps-going-and-going-and-going.md"
	app, tall := paperBands(t, 40, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paper)).Children(func() {
			navRow(navItem{key: "long", title: long, icon: portrait.IconFileText})
		})
	})
	_, height, _ := inkArea(tall, image.Rect(30*2, 0, 400*2, 40*2), paper)
	if height > int(portrait.Type.Meta.Leading*2) {
		t.Fatalf("a long file name draws %dpx tall, want one %v line", height, portrait.Type.Meta.Leading)
	}
	info, ok := app.AccessByRole(ui.RoleTreeItem, long)
	if !ok {
		t.Fatal("the long name is not in the tree")
	}
	if info.Bounds.H != portrait.Sizes.Regular {
		t.Fatalf("a long file name's row is %v tall, want %v", info.Bounds.H, portrait.Sizes.Regular)
	}
}
