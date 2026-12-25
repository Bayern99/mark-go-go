package nativegenui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func hoverNeedleBox(app *ui.Tester, name string) (ui.Rect, bool) {
	var best ui.Rect
	found := false
	for _, info := range app.AccessAll() {
		if info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			continue
		}
		if info.Name != name && !strings.Contains(info.Name, name) {
			continue
		}
		if !found || info.Bounds.H < best.H-0.5 || (abs32(info.Bounds.H-best.H) <= 0.5 && info.Bounds.Y > best.Y) {
			best = info.Bounds
			found = true
		}
	}
	if found {
		return best, true
	}
	return findContaining(app, name)
}

func hoverAccess(t *testing.T, app *ui.Tester, name string, role ui.AccessRole) ui.Rect {
	t.Helper()
	_ = role
	box, ok := hoverNeedleBox(app, name)
	if !ok {
		app.Scroll(ui.Point{X: 80, Y: 240}, 0, 800)
		app.Frame()
		box, ok = hoverNeedleBox(app, name)
	}
	if !ok {
		t.Fatalf("missing %q: %v", name, app.Texts())
	}
	app.MoveTo(ui.Point{X: box.X + min(box.W/2, 40), Y: box.Y + box.H/2})
	app.Frame()
	app.Frame()
	return box
}

func rowActions(t *testing.T, app *ui.Tester, body ui.Rect) (add, adjust, source ui.AccessInfo) {
	t.Helper()
	best := float32(1e9)
	for _, info := range app.AccessAll() {
		if info.Name != "Add note" || info.Bounds.H <= 0 {
			continue
		}
		dist := info.Bounds.Y - (body.Y + body.H)
		if dist < -2 {
			continue
		}
		if dist < best {
			best = dist
			add = info
		}
	}
	if add.Bounds.H <= 0 {
		t.Fatalf("unframed Add note missing under %+v: %v", body, app.Texts())
	}
	for _, info := range app.AccessAll() {
		if info.Bounds.H <= 0 || abs32(info.Bounds.Y-add.Bounds.Y) > 2 {
			continue
		}
		if info.Name == "Adjust…" {
			adjust = info
		}
		if source.Bounds.H <= 0 && info.Role == ui.RoleButton && info.Name != "Add note" && info.Name != "Adjust…" && info.Name != "Refresh card" && info.Name != "Generate" {
			source = info
		}
	}
	if adjust.Bounds.H <= 0 || source.Bounds.H <= 0 {
		t.Fatalf("unframed row actions missing: add=%+v adjust=%+v source=%+v texts=%v", add.Bounds, adjust.Bounds, source.Bounds, app.Texts())
	}
	return add, adjust, source
}

func nextFramedHang(t *testing.T, app *ui.Tester, row ui.Rect) ui.Rect {
	t.Helper()
	best := float32(1e9)
	var hang ui.Rect
	for _, info := range app.AccessAll() {
		if info.Name != "Add note" || info.Bounds.H <= 0 {
			continue
		}
		if info.Bounds.Y+info.Bounds.H <= row.Y+1 {
			continue
		}
		if abs32(info.Bounds.Y-row.Y) <= 2 {
			continue
		}
		if info.Bounds.Y < best {
			best = info.Bounds.Y
			hang = info.Bounds
		}
	}
	if hang.H <= 0 {
		t.Fatal("next framed hover bar missing")
	}
	for _, info := range app.AccessAll() {
		if info.Bounds.H <= 0 || abs32(info.Bounds.Y-hang.Y) > 2 {
			continue
		}
		if info.Name != "Add note" && info.Name != "Adjust…" && info.Name != "Refresh card" && info.Role != ui.RoleButton {
			continue
		}
		x := min(hang.X, info.Bounds.X)
		y := min(hang.Y, info.Bounds.Y)
		r := max(hang.X+hang.W, info.Bounds.X+info.Bounds.W)
		b := max(hang.Y+hang.H, info.Bounds.Y+info.Bounds.H)
		hang = ui.Rect{X: x, Y: y, W: r - x, H: b - y}
	}
	return hang
}

func clickLowerThird(app *ui.Tester, box ui.Rect) {
	app.MoveTo(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H*0.75})
	app.Frame()
	app.ClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H*0.75})
	app.Frame()
	app.Frame()
}

func TestUnframedActionsKeepClicksWhenFollowedByFramed(t *testing.T) {
	if err := portrait.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	ref := func(name string) (string, string) {
		data, err := os.ReadFile(filepath.Join("testdata", "reference", name+".genui.json"))
		if err != nil {
			t.Fatal(err)
		}
		md, err := os.ReadFile(filepath.Join("testdata", "reference", name[:1]+".md"))
		if err != nil {
			t.Fatal(err)
		}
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
	type scene struct {
		name, data, md, needle, id, source string
		role                               ui.AccessRole
	}
	scenes := []scene{
		{name: "B1-r2", needle: "17,000 元", id: "switcher", source: "范围"},
		{name: "A1-r2", needle: "原文否定", id: "contrast", source: "汇总"},
		{name: "A2-r2", needle: "节省秒数", id: "switcher", source: "汇总"},
		{name: "B2-r2", needle: "17,000 元", id: "switcher", source: "范围"},
		{name: "C1-r2", needle: "晚一格", id: "ctrl", source: "常见偏差"},
		{name: "B1-r2-381-09", needle: "仅甲方案可确认符合预算", id: "conclusion", source: "甲方案"},
		{name: "B1-r1-381-03", needle: "仅甲方案能确认符合预算", id: "verdict_text", source: "甲方案"},
		{name: "C1-r1-381-05", needle: "一个循环等分为 6 格", id: "basic_rule", source: "基本型"},
	}
	for i, name := range []string{"B1-r2", "A1-r2", "A2-r2", "B2-r2", "C1-r2"} {
		scenes[i].data, scenes[i].md = ref(name)
	}
	for i, name := range []string{"B1-r2-381-09", "B1-r1-381-03", "C1-r1-381-05"} {
		scenes[5+i].data, scenes[5+i].md = scratch(name)
	}

	for _, width := range []int{560, 720, 1024} {
		for _, scene := range scenes {
			t.Run(scene.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				app, v := openOcclusionApp(t, scene.data, scene.md, width, 1800)
				app.MoveTo(ui.Point{X: 8, Y: 8})
				app.Frame()
				body := hoverAccess(t, app, scene.needle, scene.role)
				add, adjust, source := rowActions(t, app, body)
				row := ui.Rect{
					X: min(add.Bounds.X, adjust.Bounds.X, source.Bounds.X),
					Y: min(add.Bounds.Y, adjust.Bounds.Y, source.Bounds.Y),
				}
				row.W = max(add.Bounds.X+add.Bounds.W, adjust.Bounds.X+adjust.Bounds.W, source.Bounds.X+source.Bounds.W) - row.X
				row.H = max(add.Bounds.Y+add.Bounds.H, adjust.Bounds.Y+adjust.Bounds.H, source.Bounds.Y+source.Bounds.H) - row.Y
				hang := nextFramedHang(t, app, row)
				if area := overlapArea(row, hang); area > 0 {
					t.Fatalf("unframed trailing row %+v intersects next hang %+v by %.1f", row, hang, area)
				}

				clickLowerThird(app, adjust.Bounds)
				if v.refineTarget != scene.id {
					t.Fatalf("Adjust lower third selected %q, want %q", v.refineTarget, scene.id)
				}
				app.Key(0, ui.KeyEscape)
				app.Frame()
				app.Frame()

				body = hoverAccess(t, app, scene.needle, scene.role)
				add, _, _ = rowActions(t, app, body)
				app.MoveTo(ui.Point{X: add.Bounds.X + add.Bounds.W/2, Y: add.Bounds.Y + add.Bounds.H/2})
				app.Frame()
				app.ClickAt(ui.Point{X: add.Bounds.X + add.Bounds.W/2, Y: add.Bounds.Y + add.Bounds.H/2})
				wantNote := v.noteTarget
				if wantNote == "" {
					t.Fatalf("Add note center did not open a note: add=%+v texts=%v", add.Bounds, app.Texts())
				}
				app.Key(0, ui.KeyEscape)
				app.Frame()
				app.Frame()

				body = hoverAccess(t, app, scene.needle, scene.role)
				add, _, _ = rowActions(t, app, body)
				app.MoveTo(ui.Point{X: add.Bounds.X + add.Bounds.W/2, Y: add.Bounds.Y + add.Bounds.H*0.75})
				app.Frame()
				app.ClickAt(ui.Point{X: add.Bounds.X + add.Bounds.W/2, Y: add.Bounds.Y + add.Bounds.H*0.75})
				if v.noteTarget != wantNote {
					t.Fatalf("Add note lower third opened %q, want %q", v.noteTarget, wantNote)
				}
				app.Key(0, ui.KeyEscape)
				app.Frame()
				app.Frame()

				body = hoverAccess(t, app, scene.needle, scene.role)
				_, _, source = rowActions(t, app, body)
				clickLowerThird(app, source.Bounds)
				if strings.HasSuffix(source.Name, "sources") {
					if err := app.Click(scene.source); err != nil {
						t.Fatal(err)
					}
					app.Frame()
					app.Frame()
				}
				if _, ok := app.AccessByRole(ui.RolePopup, "Source preview: "+scene.source); !ok {
					t.Fatalf("source lower third did not open %q preview: target=%q note=%q texts=%v", scene.source, v.refineTarget, v.noteTarget, app.Texts())
				}
				if v.refineTarget != "" {
					t.Fatalf("source click selected Adjust %q", v.refineTarget)
				}
			})
		}
	}
}

func TestCJKFiveSourcesFoldWhenTheTrailingRowIsNarrow(t *testing.T) {
	if err := portrait.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	p, v, d := polishPanel()
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: statementSourcesFile(t, map[string]string{
		"budget": "预算范围", "a": "甲方案", "b": "乙方案", "c": "丙方案", "d": "补充说明",
	}, []string{
		`root = Col([lead])`,
		`lead = Source(["budget", "a", "b", "c", "d"], [Text("短")])`,
	})})
	v.index(fiveSourcesMarkdown())
	app := polishTester(func() { drawPolishedPanel(p, v, d, false) }, 520, 480)
	app.Frame()
	app.Frame()
	hoverUnframed(t, app, "短")
	if _, ok := app.AccessNamed("5 sources"); !ok {
		t.Fatalf("CJK sources did not fold at 520: %v", app.Texts())
	}
}
