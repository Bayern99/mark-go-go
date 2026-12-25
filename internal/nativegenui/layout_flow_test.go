package nativegenui

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func hoverUnframed(t *testing.T, app *ui.Tester, needle string) ui.Rect {
	t.Helper()
	body, ok := app.Find(needle)
	if !ok {
		t.Fatalf("missing %q: %v", needle, app.Texts())
	}
	app.MoveTo(ui.Point{X: body.X + body.W/2, Y: body.Y + body.H/2})
	app.Frame()
	return body
}

func actionBox(t *testing.T, app *ui.Tester) ui.Rect {
	t.Helper()
	add := firstAccess(t, app, "Add note")
	adjust := firstAccess(t, app, "Adjust…")
	x := min(add.Bounds.X, adjust.Bounds.X)
	y := min(add.Bounds.Y, adjust.Bounds.Y)
	r := max(add.Bounds.X+add.Bounds.W, adjust.Bounds.X+adjust.Bounds.W)
	b := max(add.Bounds.Y+add.Bounds.H, adjust.Bounds.Y+adjust.Bounds.H)
	return ui.Rect{X: x, Y: y, W: r - x, H: b - y}
}

func rectsOverlap(a, b ui.Rect) bool {
	return a.W > 0 && a.H > 0 && b.W > 0 && b.H > 0 && a.Intersect(b).W > 0.5 && a.Intersect(b).H > 0.5
}

func TestUnframedSourceHoverKeepsActionsOffTheFirstLine(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, polishSize, 480)
	app.Frame()
	body := hoverUnframed(t, app, "Figures stay in the reading flow")
	add := firstAccess(t, app, "Add note")
	adjust := firstAccess(t, app, "Adjust…")
	if add.Bounds.H <= 0 || adjust.Bounds.H <= 0 {
		t.Fatalf("hover actions missing size: add=%+v adjust=%+v", add.Bounds, adjust.Bounds)
	}
	if add.Bounds.Y < 0 || adjust.Bounds.Y < 0 {
		t.Fatalf("hover actions clipped at the top: add=%+v adjust=%+v", add.Bounds, adjust.Bounds)
	}
	if add.Bounds.Y < body.Y+body.H-0.5 || adjust.Bounds.Y < body.Y+body.H-0.5 {
		t.Fatalf("hover actions overlap the source body: add=%+v adjust=%+v body=%+v", add.Bounds, adjust.Bounds, body)
	}
	if rectsOverlap(add.Bounds, body) || rectsOverlap(adjust.Bounds, body) {
		t.Fatalf("hover actions cover the source body: add=%+v adjust=%+v body=%+v", add.Bounds, adjust.Bounds, body)
	}
}

func changedPixelsIn(a, b *image.RGBA, r ui.Rect) int {
	n := 0
	for y := max(0, int(r.Y)); y < min(a.Rect.Dy(), int(r.Y+r.H)); y++ {
		for x := max(0, int(r.X)); x < min(a.Rect.Dx(), int(r.X+r.W)); x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

func paintedPixels(img *image.RGBA, box ui.Rect) int {
	paper := portrait.Resolve(portrait.DefaultSpace, false).Colors.Paper
	n := 0
	for y := max(0, int(box.Y)); y < min(img.Rect.Dy(), int(box.Y+box.H)); y++ {
		for x := max(0, int(box.X)); x < min(img.Rect.Dx(), int(box.X+box.W)); x++ {
			got := img.RGBAAt(x, y)
			if got.R != paper.R || got.G != paper.G || got.B != paper.B {
				n++
			}
		}
	}
	return n
}

func TestUnframedSourceHoverHasNoDeadZone(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([Title("Short", "xl"), lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 560, 480)
	app.Frame()
	app.Frame()
	body, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("unframed source text missing")
	}
	app.MoveTo(ui.Point{X: 8, Y: 8})
	app.Frame()
	hoverUnframed(t, app, "Figures stay in the reading flow")
	add := firstAccess(t, app, "Add note")
	x := add.Bounds.X + add.Bounds.W/2
	start := body.Y + body.H/2
	end := add.Bounds.Y + add.Bounds.H/2
	step := float32(-1)
	if end > start {
		step = 1
	}
	for y := start; (step < 0 && y >= end) || (step > 0 && y <= end); y += step {
		app.MoveTo(ui.Point{X: x, Y: y})
		app.Frame()
		got := firstAccess(t, app, "Add note")
		if paintedPixels(app.Image(), got.Bounds) == 0 {
			t.Fatalf("Add note disappeared while moving toward it at y=%v bounds=%+v", y, got.Bounds)
		}
	}
}

func TestUnframedSourceHoverDoesNotCoverTheTitle(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([Title("Short", "xl"), lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 560, 480)
	app.Frame()
	hoverUnframed(t, app, "Figures stay in the reading flow")
	title, ok := app.Find("Short")
	if !ok {
		t.Fatal("title missing")
	}
	actions := actionBox(t, app)
	if rectsOverlap(actions, title) {
		t.Fatalf("hover actions %+v cover title %+v", actions, title)
	}
}

func TestUnframedUntitledFirstBlockKeepsHoverActionsVisible(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([lead])`,
		`lead = Source(["overview"], [Text("First block")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 560, 480)
	app.Frame()
	hoverUnframed(t, app, "First block")
	add := firstAccess(t, app, "Add note")
	if add.Bounds.Y < 0 || add.Bounds.H < portrait.Sizes.Compact-1 {
		t.Fatalf("untitled first block clipped Add note: %+v", add.Bounds)
	}
}

func TestReferenceR2HoverActionsStayOffOtherBlocks(t *testing.T) {
	for _, name := range []string{"A1-r2", "A2-r2", "B1-r2", "B2-r2", "C1-r2", "C2-r2"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "reference", name+".genui.json"))
			if err != nil {
				t.Fatal(err)
			}
			p, v, d := polishPanel()
			p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: string(data)})
			v.index("# Overview\n\nAn overview.\n")
			app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 560, 720)
			app.Frame()
			lead := r2LeadText[name]
			body := hoverUnframed(t, app, lead)
			actions := actionBox(t, app)
			if actions.Y < 0 || actions.H <= 0 {
				t.Fatalf("%s hover actions clipped: %+v", name, actions)
			}
			for _, text := range app.Texts() {
				box, ok := app.Find(text)
				if !ok || box.Y+box.H > body.Y+1 {
					continue
				}
				if rectsOverlap(actions, box) {
					t.Fatalf("%s hover actions %+v cover previous text %q %+v", name, actions, text, box)
				}
			}
		})
	}
}

var r2LeadText = map[string]string{
	"A1-r2": "不可以。28.4% 只描述生成耗时，不能改写成用户阅读速度。",
	"A2-r2": "按降幅比较：文件路由与别名改善最大。整体下降 28.4%。点表中的改善数字可看公式和原值；改看节省秒数时最大项不变。",
	"B1-r2": "15,000 元内可确认符合的是甲。乙缺调试价，丙超出 1,000 元。把预算改到 17,000 元，丙转为符合，乙仍待核。",
	"B2-r2": "当前按 15,000 元：甲符合，丙超出 1,000 元，乙待核。切换到 17,000 元只改变丙。",
	"C1-r2": "基本型里双手只在第 1 格重合；左手间距是 3 格，跨循环回到第 1 格也是 3 格。把第二击提前到第 3 格，会新增第 3 格重合，间距变成 2+4。",
	"C2-r2": "按基本型，双手会同时落下的是第 1 格。",
}

func TestUnframedStaleDotStaysBesideTheParagraph(t *testing.T) {
	p, v, d := polishPanel()
	components, err := json.Marshal([]string{
		`root = Col([lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	})
	if err != nil {
		t.Fatal(err)
	}
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: `{"version":3,"language":"openui-lang/1.0","sources":{"overview":{"heading":"Overview","hash":"fnv1a32:57945685"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":` + string(components) + `}}]}`})
	v.index("# Overview\n\nChanged overview.\n")
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, polishSize, 480)
	app.Frame()
	body, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatalf("unframed source text missing: %v", app.Texts())
	}
	dot, ok := app.AccessByRole(ui.RoleStatus, "Source changed")
	if !ok {
		t.Fatal("stale source is not marked")
	}
	if dot.Bounds.Y+dot.Bounds.H < body.Y-2 || dot.Bounds.Y > body.Y+body.H+2 {
		t.Fatalf("stale dot %+v is not anchored to the paragraph %+v", dot.Bounds, body)
	}
	if dot.Bounds.X >= body.X {
		t.Fatalf("stale dot %+v is not anchored in the margin beside the paragraph %+v", dot.Bounds, body)
	}
}

func TestUnframedAddNoteDoesNotRestyleTheParagraphAsACard(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, polishSize, 480)
	app.Frame()
	before, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatalf("unframed source text missing: %v", app.Texts())
	}
	app.MoveTo(ui.Point{X: before.X + before.W/2, Y: before.Y + before.H/2})
	app.Frame()
	if err := app.Click("Add note"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	after, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("unframed source text disappeared after Add note")
	}
	if after.Y != before.Y {
		t.Fatalf("Add note moved the unframed paragraph from y %v to %v", before.Y, after.Y)
	}
	if after.X < before.X {
		t.Fatalf("Add note pulled the paragraph left from %v to %v", before.X, after.X)
	}
	if after.X > before.X+portrait.Form.PadX+1 {
		t.Fatalf("Add note inset the paragraph from %v to %v, want a light left pad", before.X, after.X)
	}
}

func TestUnframedAdjustKeepsTheSourceActionsAvailable(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([lead])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, polishSize, 480)
	app.Frame()
	body, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatalf("unframed source text missing: %v", app.Texts())
	}
	app.MoveTo(ui.Point{X: body.X + body.W/2, Y: body.Y + body.H/2})
	app.Frame()
	if err := app.Click("Adjust…"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if v.refineTarget == "" || !app.HasText("Adjust this block") {
		t.Fatalf("Adjust did not select the unframed source: target=%q texts=%v", v.refineTarget, app.Texts())
	}
	after, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("unframed source text disappeared after Adjust")
	}
	if after.X < body.X+portrait.Form.PadX-1 || after.X > body.X+portrait.Form.PadX+1 {
		t.Fatalf("Adjust inset the paragraph from %v to %v, want +%v", body.X, after.X, portrait.Form.PadX)
	}
	app.Key(0, ui.KeyEscape)
	app.Frame()
	app.Frame()
	restored, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("unframed source text disappeared after cancel")
	}
	if restored.X < body.X-1 || restored.X > body.X+1 {
		t.Fatalf("cancel left the paragraph at %v, want %v", restored.X, body.X)
	}
}

func TestUnframedHoverRuleStaysOutsideTheFirstGlyph(t *testing.T) {
	p, v, d := polishPanel()
	polishStatements(t, p, v,
		`root = Col([lead, quote])`,
		`lead = Source(["overview"], [Text("Figures stay in the reading flow")])`,
		`quote = Source(["overview"], [Quote("Quoted line stays clear of the hover rule", "")])`,
	)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 560, 480)
	app.Frame()
	app.Frame()
	body, ok := app.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("lead missing")
	}
	app.MoveTo(ui.Point{X: 8, Y: 8})
	app.Frame()
	rest := app.Image()
	hoverUnframed(t, app, "Figures stay in the reading flow")
	hover := app.Image()
	outer := ui.Rect{X: body.X - 10, Y: body.Y, W: 6, H: body.H}
	glyph := ui.Rect{X: body.X, Y: body.Y, W: 3, H: body.H}
	if changedPixelsIn(rest, hover, outer) == 0 {
		t.Fatal("hover rule did not appear outside the first glyph")
	}
	if changedPixelsIn(rest, hover, glyph) > changedPixelsIn(rest, hover, outer) {
		t.Fatalf("hover rule cut into the first glyph: glyph=%d outer=%d", changedPixelsIn(rest, hover, glyph), changedPixelsIn(rest, hover, outer))
	}
	quote, ok := app.Find("Quoted line stays clear of the hover rule")
	if !ok {
		t.Fatal("quote missing")
	}
	app.MoveTo(ui.Point{X: 8, Y: 8})
	app.Frame()
	rest = app.Image()
	hoverUnframed(t, app, "Quoted line stays clear of the hover rule")
	hover = app.Image()
	bar := ui.Rect{X: quote.X - 16, Y: quote.Y, W: 3, H: quote.H}
	if changedPixelsIn(rest, hover, bar) > 4 {
		t.Fatalf("hover rule covered the quote bar: %d", changedPixelsIn(rest, hover, bar))
	}
	adjust := firstAccess(t, app, "Adjust…")
	for _, info := range app.AccessAll() {
		if info.Name == "Adjust…" && paintedPixels(app.Image(), info.Bounds) >= 8 {
			adjust = info
			break
		}
	}
	app.ClickAt(ui.Point{X: adjust.Bounds.X + adjust.Bounds.W/2, Y: adjust.Bounds.Y + adjust.Bounds.H/2})
	app.Frame()
	selected, ok := app.Find("Quoted line stays clear of the hover rule")
	if !ok {
		t.Fatal("quote disappeared after Adjust")
	}
	if selected.X < quote.X+portrait.Form.PadX-1 {
		t.Fatalf("Adjust did not inset the quote from %v to %v", quote.X, selected.X)
	}
}

func TestUnframedNestedStaleDotDoesNotCoverTheFirstGlyph(t *testing.T) {
	p, v, d := polishPanel()
	components, err := json.Marshal([]string{
		`root = Col([row])`,
		`row = Row([Source(["overview"], [Text("Left nested")]), Source(["overview"], [Text("Right nested")])], 2)`,
	})
	if err != nil {
		t.Fatal(err)
	}
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: `{"version":3,"language":"openui-lang/1.0","sources":{"overview":{"heading":"Overview","hash":"fnv1a32:57945685"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":` + string(components) + `}}]}`})
	v.index("# Overview\n\nChanged overview.\n")
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 560, 480)
	app.Frame()
	app.Frame()
	body, ok := app.Find("Right nested")
	if !ok {
		t.Fatalf("nested source text missing: %v", app.Texts())
	}
	dots := 0
	for _, info := range app.AccessAll() {
		if info.Role != ui.RoleStatus || info.Name != "Source changed" {
			continue
		}
		dots++
		if rectsOverlap(info.Bounds, body) {
			t.Fatalf("stale dot %+v covers nested text %+v", info.Bounds, body)
		}
		if info.Bounds.Y < body.Y+body.H-1 && info.Bounds.X < body.X+body.W && info.Bounds.X+info.Bounds.W > body.X {
			t.Fatalf("stale dot %+v sits on nested text %+v", info.Bounds, body)
		}
		if info.Bounds.X+info.Bounds.W < 0 || info.Bounds.Y < 0 {
			t.Fatalf("stale dot clipped: %+v", info.Bounds)
		}
	}
	if dots == 0 {
		t.Fatal("nested stale source is not marked")
	}
}

func TestUnframedRowColStaleDotStaysInItsColumn(t *testing.T) {
	p, v, d := polishPanel()
	components, err := json.Marshal([]string{
		`root = Col([row])`,
		`row = Row([Col([Source(["overview"], [Text("Left nested")])]), Col([Source(["overview"], [Text("Right nested")])])])`,
	})
	if err != nil {
		t.Fatal(err)
	}
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: `{"version":3,"language":"openui-lang/1.0","sources":{"overview":{"heading":"Overview","hash":"fnv1a32:57945685"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":` + string(components) + `}}]}`})
	v.index("# Overview\n\nChanged overview.\n")
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 560, 480)
	app.Frame()
	app.Frame()
	left, ok := app.Find("Left nested")
	if !ok {
		t.Fatalf("left nested source missing: %v", app.Texts())
	}
	right, ok := app.Find("Right nested")
	if !ok {
		t.Fatalf("right nested source missing: %v", app.Texts())
	}
	dots := 0
	for _, info := range app.AccessAll() {
		if info.Role != ui.RoleStatus || info.Name != "Source changed" {
			continue
		}
		dots++
		owner := right
		if info.Bounds.X+info.Bounds.W <= left.X+left.W+8 {
			owner = left
		}
		if info.Bounds.Y < owner.Y+owner.H-1 {
			t.Fatalf("stale dot %+v is not on the trailing row of %+v", info.Bounds, owner)
		}
		if rectsOverlap(info.Bounds, left) || rectsOverlap(info.Bounds, right) {
			t.Fatalf("stale dot %+v overlaps nested text left=%+v right=%+v", info.Bounds, left, right)
		}
		if owner == right && info.Bounds.X < left.X+left.W {
			t.Fatalf("stale dot %+v invaded left column %+v", info.Bounds, left)
		}
	}
	if dots < 2 {
		t.Fatalf("row-col stale sources marked %d, want 2", dots)
	}
}

func TestCardInnerSourcesKeepGroupGap(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "reference", "B1-r2.genui.json"))
	if err != nil {
		t.Fatal(err)
	}
	p, v, d := polishPanel()
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: string(data)})
	md, _ := os.ReadFile(filepath.Join("testdata", "reference", "B.md"))
	v.index(string(md))
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 720, 1600)
	app.Frame()
	app.Frame()
	first, ok := app.Find("布线 6,000 元")
	if !ok {
		t.Fatalf("card inner source missing: %v", app.Texts())
	}
	second, ok := app.Find("安装 5,000 元")
	if !ok {
		t.Fatalf("next card inner source missing: %v", app.Texts())
	}
	gap := second.Y - (first.Y + first.H)
	if gap < 10 {
		t.Fatalf("card inner source gap %.1f, want group spacing", gap)
	}
}
