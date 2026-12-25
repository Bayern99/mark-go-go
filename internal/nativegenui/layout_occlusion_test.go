package nativegenui

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func overlapArea(a, b ui.Rect) float32 {
	hit := a.Intersect(b)
	if hit.W <= 0 || hit.H <= 0 {
		return 0
	}
	return hit.W * hit.H
}

func revealedPixels(rest, hover *image.RGBA, box ui.Rect) int {
	n := 0
	for y := max(0, int(box.Y)); y < min(rest.Rect.Dy(), int(box.Y+box.H)); y++ {
		for x := max(0, int(box.X)); x < min(rest.Rect.Dx(), int(box.X+box.W)); x++ {
			a, b := rest.RGBAAt(x, y), hover.RGBAAt(x, y)
			if absInt(int(a.R)-int(b.R))+absInt(int(a.G)-int(b.G))+absInt(int(a.B)-int(b.B)) > 12 {
				n++
			}
		}
	}
	return n
}

func revealedActionBox(t *testing.T, app *ui.Tester, rest *image.RGBA, hover ui.Rect) ui.Rect {
	t.Helper()
	img := app.Image()
	var box ui.Rect
	found := false
	var rowY float32
	best := float32(1e9)
	for _, info := range app.AccessAll() {
		if info.Name != "Add note" && info.Name != "Adjust…" {
			continue
		}
		if info.Bounds.W <= 0 || info.Bounds.H <= 0 || revealedPixels(rest, img, info.Bounds) < 40 {
			continue
		}
		dist := info.Bounds.Y - hover.Y
		if dist < -2 {
			dist = hover.Y - info.Bounds.Y + 1000
		}
		if dist < best {
			best = dist
			rowY = info.Bounds.Y
		}
	}
	for _, info := range app.AccessAll() {
		if info.Bounds.W <= 0 || info.Bounds.H <= 0 || revealedPixels(rest, img, info.Bounds) < 40 {
			continue
		}
		onRow := abs32(info.Bounds.Y-rowY) <= 2 && info.Bounds.H <= portrait.Sizes.Compact+4
		if info.Name != "Add note" && info.Name != "Adjust…" && info.Name != "Refresh card" && !strings.HasSuffix(info.Name, "sources") && !onRow {
			continue
		}
		if info.Name == "Generate" || info.Name == "GenUI options" || info.Name == "Generation request" {
			continue
		}
		if !onRow && info.Name != "Add note" && info.Name != "Adjust…" && info.Name != "Refresh card" && !strings.HasSuffix(info.Name, "sources") {
			continue
		}
		if !found {
			box = info.Bounds
			found = true
			continue
		}
		x := min(box.X, info.Bounds.X)
		y := min(box.Y, info.Bounds.Y)
		r := max(box.X+box.W, info.Bounds.X+info.Bounds.W)
		b := max(box.Y+box.H, info.Bounds.Y+info.Bounds.H)
		box = ui.Rect{X: x, Y: y, W: r - x, H: b - y}
	}
	if !found {
		t.Fatalf("painted source actions missing: %v", app.Texts())
	}
	return box
}

func assertActionsClearContent(t *testing.T, app *ui.Tester, actions ui.Rect) {
	t.Helper()
	for _, info := range app.AccessAll() {
		if info.Bounds.W <= 0 || info.Bounds.H <= 0 || info.Bounds.W > actions.W+actions.X+80 && info.Bounds.H > 200 {
			continue
		}
		if info.Name == "" && info.Bounds.W > 300 {
			continue
		}
		switch info.Name {
		case "Generate", "GenUI options", "Generation request":
			continue
		}
		sameRow := info.Bounds.Y >= actions.Y-1 && info.Bounds.Y+info.Bounds.H <= actions.Y+actions.H+1
		if sameRow && (info.Name == "Add note" || info.Name == "Adjust…" || info.Name == "Refresh card" || strings.HasSuffix(info.Name, "sources") || info.Role == ui.RoleButton) {
			continue
		}
		if area := overlapArea(actions, info.Bounds); area > 0 {
			t.Fatalf("actions %+v overlap %v %q %+v by %.1f", actions, info.Role, info.Name, info.Bounds, area)
		}
	}
}

func openOcclusionApp(t *testing.T, data, md string, width, height int) (*ui.Tester, *documentView) {
	t.Helper()
	p, v, d := polishPanel()
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: data})
	if md == "" {
		md = "# Overview\n\nAn overview.\n"
	}
	v.index(md)
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, width, height)
	for range 4 {
		app.Frame()
	}
	return app, v
}

func findContaining(app *ui.Tester, needle string) (ui.Rect, bool) {
	if box, ok := app.Find(needle); ok {
		return box, true
	}
	for _, info := range app.AccessAll() {
		if strings.Contains(info.Name, needle) && info.Bounds.W > 0 && info.Bounds.H > 0 {
			return info.Bounds, true
		}
	}
	return ui.Rect{}, false
}

func hoverNeedle(t *testing.T, app *ui.Tester, needle string) ui.Rect {
	t.Helper()
	body, ok := findContaining(app, needle)
	if !ok {
		app.Scroll(ui.Point{X: 80, Y: 240}, 0, 800)
		app.Frame()
		body, ok = findContaining(app, needle)
	}
	if !ok {
		t.Fatalf("missing %q: %v", needle, app.Texts())
	}
	app.MoveTo(ui.Point{X: body.X + min(body.W/2, 40), Y: body.Y + body.H/2})
	app.Frame()
	app.Frame()
	return body
}

func TestUnframedHoverActionsClearOcclusionScenes(t *testing.T) {
	if err := portrait.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	ref := func(name string) (string, string) {
		data, err := os.ReadFile(filepath.Join("testdata", "reference", name+".genui.json"))
		if err != nil {
			t.Fatal(err)
		}
		md, _ := os.ReadFile(filepath.Join("testdata", "reference", name[:1]+".md"))
		return string(data), string(md)
	}
	scratch := func(name string) (string, string) {
		root := filepath.Join(os.Getenv("HOME"), ".cache", "readbench-381", "scratch", name)
		data, err := os.ReadFile(filepath.Join(root, ".source.md.genui.json"))
		if err != nil {
			t.Skip(err)
		}
		md, _ := os.ReadFile(filepath.Join(root, "source.md"))
		return string(data), string(md)
	}
	fiveSources := statementSourcesFile(t, map[string]string{
		"budget": "预算范围", "a": "甲方案", "b": "乙方案", "c": "丙方案", "d": "补充说明",
	}, []string{
		`root = Col([lead])`,
		`lead = Source(["budget", "a", "b", "c", "d"], [Text("短")])`,
	})
	scenes := []struct {
		name, data, md, needle string
	}{
		{"A1-r2-contrast", "", "", "原文否定"},
		{"C1-r2-stats", "", "", "第 1、3、5 格，不动"},
		{"C1-r2-explain", "", "", "会一起改写。"},
		{"C1-r2-grid", "", "", "六格时间轴"},
		{"B1-r2-381-09-conclusion", "", "", "仅甲方案可确认符合预算"},
		{"B1-r1-381-03-verdict", "", "", "无法确认。"},
		{"C1-r1-381-05-basic_rule", "", "", "一个循环等分为 6 格"},
		{"overflow-table-scrollbar", statementTestFile(t, []string{
			`root = Col([tbl])`,
			`tbl = Source(["overview"], [Table(["对比项目", "甲方案施工合计不含设备", "乙方案施工合计不含设备", "丙方案施工合计不含设备", "备注说明文字"], [["调试", "已含相位校准", "待核", "另计", "需要复核"], ["安装", "5,000 元", "5,000 元", "4,000 元", "含税"]])])`,
		}), "# Overview\n\nAn overview.\n", "已含相位校准"},
		{"table-popover", statementTestFile(t, []string{
			`root = Col([tbl])`,
			`tbl = Source(["overview"], [Table(["任务", "降幅"], [["测试统计", Popover(Badge("27.6%"), [Text("公式C")])]])])`,
		}), "# Overview\n\nAn overview.\n", "27.6%"},
		{"segmented-3", statementTestFile(t, []string{
			`$pick = "a"`,
			`root = Col([seg, Text("chosen:" + $pick)])`,
			`seg = Source(["overview"], [SegmentedControl($pick, [{value:"a",label:"15,000 元"},{value:"b",label:"17,000 元"},{value:"c",label:"20,000 元"}])])`,
		}), "# Overview\n\nAn overview.\n", "20,000 元"},
		{"five-pills", fiveSources, fiveSourcesMarkdown(), "短"},
		{"long-last-line", statementTestFile(t, []string{
			`root = Col([lead])`,
			`lead = Source(["overview"], [Text("这一行会在窄窗里铺满整个阅读宽度并且末尾没有留下空白给操作栏。")])`,
		}), "# Overview\n\nAn overview.\n", "这一行会在窄窗里铺满整个阅读宽度并且末尾没有留下空白给操作栏。"},
		{"long-quote", statementTestFile(t, []string{
			`root = Col([lead])`,
			`lead = Source(["overview"], [Quote("这是一段没有署名的长引文，末行同样会铺到阅读区右侧，不能被操作栏盖住。")])`,
		}), "# Overview\n\nAn overview.\n", "这是一段没有署名的长引文，末行同样会铺到阅读区右侧，不能被操作栏盖住。"},
	}
	a1, a1md := ref("A1-r2")
	c1, c1md := ref("C1-r2")
	b109, b109md := scratch("B1-r2-381-09")
	b103, b103md := scratch("B1-r1-381-03")
	c105, c105md := scratch("C1-r1-381-05")
	scenes[0].data, scenes[0].md = a1, a1md
	scenes[1].data, scenes[1].md = c1, c1md
	scenes[2].data, scenes[2].md = c1, c1md
	scenes[3].data, scenes[3].md = c1, c1md
	scenes[4].data, scenes[4].md = b109, b109md
	scenes[5].data, scenes[5].md = b103, b103md
	scenes[6].data, scenes[6].md = c105, c105md

	for _, width := range []int{560, 720, 1024} {
		for _, scene := range scenes {
			t.Run(scene.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				app, v := openOcclusionApp(t, scene.data, scene.md, width, 1600)
				app.MoveTo(ui.Point{X: 8, Y: 8})
				app.Frame()
				rest := app.Image()
				body := hoverNeedle(t, app, scene.needle)
				actions := revealedActionBox(t, app, rest, body)
				assertActionsClearContent(t, app, actions)
				switch scene.name {
				case "table-popover":
					if err := app.Click("27.6%"); err != nil {
						t.Fatal(err)
					}
					app.Frame()
					app.Frame()
					if !app.HasText("公式C") {
						t.Fatalf("table popover did not open: target=%q texts=%v", v.refineTarget, app.Texts())
					}
					if v.refineTarget != "" {
						t.Fatalf("clicking the popover selected Adjust: %q", v.refineTarget)
					}
				case "segmented-3":
					if err := app.Click("20,000 元"); err != nil {
						t.Fatal(err)
					}
					app.Frame()
					if !app.HasText("chosen:c") {
						t.Fatalf("rightmost segment did not switch: texts=%v preview=%v", app.Texts(), v.previewSource)
					}
				case "five-pills":
					openFoldedOrPill(t, app, "预算范围")
				}
			})
		}
	}
}

func openFoldedOrPill(t *testing.T, app *ui.Tester, heading string) {
	t.Helper()
	if _, ok := app.AccessNamed(heading); ok {
		if err := app.Click(heading); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := app.Click("5 sources"); err != nil {
			t.Fatal(err)
		}
		app.Frame()
		app.Frame()
		if err := app.Click(heading); err != nil {
			t.Fatal(err)
		}
	}
	app.Frame()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Source preview: "+heading); !ok {
		t.Fatalf("source preview did not open for %q: %v", heading, app.Texts())
	}
}

func TestUnframedManySourcesFoldWhenTheTrailingRowIsNarrow(t *testing.T) {
	p, v, d := polishPanel()
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: statementSourcesFile(t, map[string]string{
		"budget": "预算范围说明", "a": "甲方案细节", "b": "乙方案细节", "c": "丙方案细节", "d": "补充说明文字",
	}, []string{
		`root = Col([lead])`,
		`lead = Source(["budget", "a", "b", "c", "d"], [Text("短")])`,
	})})
	v.index("# 预算范围说明\n\n预算。\n\n# 甲方案细节\n\n甲。\n\n# 乙方案细节\n\n乙。\n\n# 丙方案细节\n\n丙。\n\n# 补充说明文字\n\n补充。\n")
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 480, 480)
	app.Frame()
	app.Frame()
	hoverUnframed(t, app, "短")
	if _, ok := app.AccessNamed("5 sources"); !ok {
		t.Fatalf("narrow trailing row did not fold sources: %v", app.Texts())
	}
	openFoldedOrPill(t, app, "预算范围说明")
}

func TestUnframedFoldedSourcesStayReachableFromTheKeyboard(t *testing.T) {
	p, v, d := polishPanel()
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: statementSourcesFile(t, map[string]string{
		"budget": "预算范围", "a": "甲方案", "b": "乙方案", "c": "丙方案", "d": "补充说明",
	}, []string{
		`root = Col([lead])`,
		`lead = Source(["budget", "a", "b", "c", "d"], [Text("短")])`,
	})})
	v.index(fiveSourcesMarkdown())
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 480, 480)
	app.Frame()
	app.Frame()
	hoverUnframed(t, app, "短")
	if _, ok := app.AccessNamed("5 sources"); !ok {
		t.Fatalf("keyboard fixture did not fold sources: %v", app.Texts())
	}
	app.MoveTo(ui.Point{X: 8, Y: 8})
	app.Frame()
	for range 16 {
		app.Key(0, ui.KeyTab)
		app.Frame()
		if app.Focused("5 sources") {
			break
		}
	}
	if !app.Focused("5 sources") {
		t.Fatal("keyboard navigation did not reach the folded source entry")
	}
	add := firstAccess(t, app, "Add note")
	if paintedPixels(app.Image(), add.Bounds) == 0 {
		t.Fatal("focus did not reveal the unframed source actions")
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	app.Frame()
	if _, ok := app.AccessNamed("甲方案"); !ok {
		t.Fatalf("Enter did not open the folded source menu: %v", app.Texts())
	}
	for range 8 {
		app.Key(0, ui.KeyTab)
		app.Frame()
		if app.Focused("甲方案") {
			break
		}
	}
	if !app.Focused("甲方案") {
		t.Fatal("keyboard navigation did not reach a folded source")
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Source preview: 甲方案"); !ok {
		t.Fatalf("Enter did not open the source preview: %v", app.Texts())
	}
}

func TestFoldedSourcesStayReachableInAShortWindow(t *testing.T) {
	sources := map[string]string{}
	ids := make([]string, 15)
	var md strings.Builder
	for i := 0; i < 15; i++ {
		id := "s" + strconv.Itoa(i+1)
		heading := "来源条目" + strconv.Itoa(i+1)
		ids[i] = `"` + id + `"`
		sources[id] = heading
		md.WriteString("# " + heading + "\n\n正文。\n\n")
	}
	p, v, d := polishPanel()
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: statementSourcesFile(t, sources, []string{
		`root = Col([lead])`,
		`lead = Source([` + strings.Join(ids, ", ") + `], [Text("短")])`,
	})})
	v.index(md.String())
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 480, 400)
	app.Frame()
	app.Frame()
	hoverUnframed(t, app, "短")
	if err := app.Click("15 sources"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	first, ok := app.AccessNamed("来源条目1")
	if !ok || first.Bounds.H <= 0 {
		t.Fatalf("folded source menu did not open: %v", app.Texts())
	}
	app.Scroll(ui.Point{X: first.Bounds.X + first.Bounds.W/2, Y: first.Bounds.Y + first.Bounds.H/2}, 0, 800)
	app.Frame()
	app.Frame()
	last, ok := app.AccessNamed("来源条目15")
	if !ok || last.Bounds.W <= 0 || last.Bounds.H <= 0 {
		t.Fatalf("last folded source is not reachable: %+v texts=%v", last.Bounds, app.Texts())
	}
}

func statementSourcesFile(t *testing.T, sources map[string]string, statements []string) string {
	t.Helper()
	components, err := json.Marshal(statements)
	if err != nil {
		t.Fatal(err)
	}
	src, err := json.Marshal(sourcesHeadings(sources))
	if err != nil {
		t.Fatal(err)
	}
	return `{"version":3,"language":"openui-lang/1.0","sources":` + string(src) + `,"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":` + string(components) + `}}]}`
}

func sourcesHeadings(sources map[string]string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for id, heading := range sources {
		out[id] = map[string]any{"heading": heading}
	}
	return out
}

func fiveSourcesMarkdown() string {
	return "# 预算范围\n\n预算说明。\n\n# 甲方案\n\n甲。\n\n# 乙方案\n\n乙。\n\n# 丙方案\n\n丙。\n\n# 补充说明\n\n补充。\n"
}
