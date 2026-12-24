package nativegenui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativegenui"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestPlainSourceTextJoinsTheReadingFlow(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Text("Figures stay in the reading flow")])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	base, ok := plain.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("plain text is missing")
	}
	view, text := shown(t, statementView(t, `root = Col([Source(["s"], [Text("Figures stay in the reading flow")])])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	if !strings.Contains(text, "Figures stay in the reading flow") {
		t.Fatalf("source text hidden:\n%s", text)
	}
	got, ok := view.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("source text is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("plain source starts at %v, reading-flow text starts at %v", got.X, base.X)
	}
}

func TestQuoteSourceJoinsTheReadingFlow(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Quote("Quoted line", "Report")])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	base, ok := plain.Find("Quoted line")
	if !ok {
		t.Fatal("plain quote is missing")
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [Quote("Quoted line", "Report")])])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Quoted line")
	if !ok {
		t.Fatal("source quote is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("quote source starts at %v, plain quote starts at %v", got.X, base.X)
	}
}

func TestSingleTableSourceDoesNotAddASecondFrame(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Table(["Item", "Amount"], [["Cable", "6,000"], ["Install", "12,000"]])])`), 640, nil)
	base, ok := plain.Find("Cable")
	if !ok {
		t.Fatal("plain table is missing")
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [Table(["Item", "Amount"], [["Cable", "6,000"], ["Install", "12,000"]])])])`), 640, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Cable")
	if !ok {
		t.Fatal("source table is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("source table starts at %v, plain table starts at %v", got.X, base.X)
	}
}

func TestSingleSegmentedControlSourceDoesNotAddACard(t *testing.T) {
	stmt := `root = Col([Source(["s"], [SegmentedControl($unit, [{value:"pct",label:"Share"},{value:"sec",label:"Seconds"}])])])`
	plain, _ := shown(t, statementView(t, `$unit = "pct"`, `root = Col([SegmentedControl($unit, [{value:"pct",label:"Share"},{value:"sec",label:"Seconds"}])])`), 520, nil)
	base, ok := plain.Find("Share")
	if !ok {
		t.Fatal("plain segmented control is missing")
	}
	view, _ := shown(t, statementView(t, `$unit = "pct"`, stmt), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Share")
	if !ok {
		t.Fatal("source segmented control is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("segmented source starts at %v, plain control starts at %v", got.X, base.X)
	}
}

func TestGroupedComparisonSourceStaysFramed(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Grid([Card([Text("Left")]), Card([Text("Right")])], 2, 160, 2)])`), 520, nil)
	base, ok := plain.Find("Left")
	if !ok {
		t.Fatal("plain comparison is missing")
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [Grid([Card([Text("Left")]), Card([Text("Right")])], 2, 160, 2)])])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Left")
	if !ok {
		t.Fatal("grouped comparison is missing")
	}
	if got.X <= base.X+4 {
		t.Fatalf("grouped comparison starts at %v, plain grid starts at %v; comparison should keep the source card inset", got.X, base.X)
	}
}

func TestListItemsCanKeepATableInTheSource(t *testing.T) {
	stmt := `List([ListItem("Fees", null, null, [Table(["Item", "Amount"], [["Cable", "6,000"]])])])`
	plain, _ := shown(t, statementView(t, `root = Col([`+stmt+`])`), 640, nil)
	base, ok := plain.Find("Cable")
	if !ok {
		t.Fatal("plain list table is missing")
	}
	view, text := shown(t, statementView(t, `root = Col([Source(["s"], [`+stmt+`])])`), 640, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	if !strings.Contains(text, "Cable") {
		t.Fatalf("list table hidden:\n%s", text)
	}
	got, ok := view.Find("Cable")
	if !ok {
		t.Fatal("list table is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("list table starts at %v, plain list table starts at %v; a single nested table should not add a source card", got.X, base.X)
	}
}

func TestListItemsReadItemsWhenGroupingComparisons(t *testing.T) {
	stmt := `List([ListItem("Compare", null, null, [Card([Text("Left card")]), Card([Text("Right card")])])])`
	plain, text := shown(t, statementView(t, `root = Col([`+stmt+`])`), 640, nil)
	base, ok := plain.Find("Left card")
	if !ok {
		t.Fatalf("plain list comparison is missing: %s", text)
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [`+stmt+`])])`), 640, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Left card")
	if !ok {
		t.Fatal("sourced list comparison is missing")
	}
	if got.X <= base.X+4 {
		t.Fatalf("list comparison starts at %v, plain list starts at %v; reading items should keep the comparison framed", got.X, base.X)
	}
}

func TestSingleFigureSourceDoesNotAddACard(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Svg([Rect(8, 8, 40, 20, "surface", "border", 1, 1, 4)], "0 0 80 40", "Beat grid")])`), 520, nil)
	base, ok := plain.Find("Beat grid")
	if !ok {
		if img, found := plain.AccessByRole(ui.RoleImage, "Beat grid"); found {
			base = ui.Rect{X: img.Bounds.X, Y: img.Bounds.Y, W: img.Bounds.W, H: img.Bounds.H}
			ok = true
		}
	}
	if !ok {
		t.Fatalf("plain svg is missing: %v", plain.Texts())
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [Svg([Rect(8, 8, 40, 20, "surface", "border", 1, 1, 4)], "0 0 80 40", "Beat grid")])])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, found := view.Find("Beat grid")
	if !found {
		if img, ok := view.AccessByRole(ui.RoleImage, "Beat grid"); ok {
			got = ui.Rect{X: img.Bounds.X, Y: img.Bounds.Y, W: img.Bounds.W, H: img.Bounds.H}
			found = true
		}
	}
	if !found {
		t.Fatalf("source svg is missing: %v", view.Texts())
	}
	if abs(int(got.X)-int(base.X)) > 2 {
		t.Fatalf("svg source starts at %v, plain svg starts at %v", got.X, base.X)
	}
}

func TestAmountColumnsStayRightAlignedWithoutRenamingHeaders(t *testing.T) {
	tt, text := shown(t, statementView(t, `root = Col([Table(["Item", "Amount"], [["Cable", "6,000 元"], ["Install", "12,000 元"]])])`), 640, nil)
	if strings.Contains(text, "Amount（") {
		t.Fatalf("header was rewritten:\n%s", text)
	}
	short, ok := tt.Find("6,000 元")
	if !ok {
		t.Fatal("missing short amount")
	}
	long, ok := tt.Find("12,000 元")
	if !ok {
		t.Fatal("missing long amount")
	}
	if abs(int(short.X+short.W)-int(long.X+long.W)) > 1 {
		t.Errorf("amount cells end at %v and %v", short.X+short.W, long.X+long.W)
	}
}

func TestPopoverTextAmountsStayRightAligned(t *testing.T) {
	tt, text := shown(t, statementView(t, `root = Col([Table(["Item", "Saved"], [["Cable", Popover(Text("1.89"), [Text("formula")])], ["Install", Popover(Text("13.70"), [Text("formula")])]])])`), 640, nil)
	if !strings.Contains(text, "Saved") || strings.Contains(text, "Saved（") {
		t.Fatalf("header changed or missing:\n%s", text)
	}
	short, ok := tt.Find("1.89")
	if !ok {
		t.Fatal("missing short popover amount")
	}
	long, ok := tt.Find("13.70")
	if !ok {
		t.Fatal("missing long popover amount")
	}
	if abs(int(short.X+short.W)-int(long.X+long.W)) > 2 {
		t.Errorf("popover amount cells end at %v and %v", short.X+short.W, long.X+long.W)
	}
	for _, el := range tt.AccessAll() {
		if strings.Contains(el.Description, "Sort by Saved") {
			t.Fatal("popover text column became sortable")
		}
	}
}

func TestMissingPlaceholdersKeepANumericColumnAligned(t *testing.T) {
	tt, _ := shown(t, statementView(t, `root = Col([Table(["Plan", "Total"], [["Jia", "9,000"], ["Yi", "待核"], ["Bing", "16,000"]])])`), 640, nil)
	short, ok := tt.Find("9,000")
	if !ok {
		t.Fatal("missing 9,000")
	}
	long, ok := tt.Find("16,000")
	if !ok {
		t.Fatal("missing 16,000")
	}
	if abs(int(short.X+short.W)-int(long.X+long.W)) > 1 {
		t.Errorf("numeric cells around 待核 end at %v and %v", short.X+short.W, long.X+long.W)
	}
	if short.X <= long.X {
		t.Errorf("待核 column is not right-aligned: 9,000 starts at %v, 16,000 starts at %v", short.X, long.X)
	}
}

func TestNarrowTableKeepsLastColumnReachable(t *testing.T) {
	tt, text := shown(t, statementView(t, `root = Col([Table(["对比项目", "甲方案施工合计", "乙方案施工合计", "丙方案施工合计"], [["调试", "已含相位校准", "待核", "另计"], ["安装", "5,000 元", "5,000 元", "4,000 元"]])])`), 360, nil)
	tt.Frame()
	tt.Frame()
	if !strings.Contains(text, "已含相位校准") || !strings.Contains(text, "丙方案施工合计") {
		t.Fatalf("shown:\n%s", text)
	}
	header, ok := tt.Find("丙方案施工合计")
	if !ok {
		t.Fatal("missing last header")
	}
	cell, ok := tt.Find("已含相位校准")
	if !ok {
		t.Fatal("missing last-row cell")
	}
	table, ok := tt.Find("对比项目")
	if !ok {
		t.Fatal("missing first header")
	}
	clipped := func(box ui.Rect) bool {
		right := table.X + 360
		return box.X < right-1 && box.X+box.W > right+1
	}
	if clipped(header) || clipped(cell) {
		scroll := false
		for _, el := range tt.AccessAll() {
			if el.Role == ui.RoleScroll || strings.Contains(strings.ToLower(el.Name), "scroll") {
				scroll = true
			}
		}
		if !scroll && (header.X+header.W > 360 || cell.X+cell.W > 360) {
			t.Fatalf("narrow table clipped last column: header=%+v cell=%+v", header, cell)
		}
	}
	if header.W <= 0 || cell.W <= 0 {
		t.Fatalf("narrow table hid last column: header=%+v cell=%+v", header, cell)
	}
	if header.X+header.W > 361 && cell.X+cell.W > 361 {
		scroll := false
		for _, el := range tt.AccessAll() {
			if el.Role == ui.RoleScroll {
				scroll = true
			}
		}
		if !scroll {
			t.Fatalf("narrow table clipped last column without scrolling: header=%+v cell=%+v", header, cell)
		}
	}
	if header.W <= 0 {
		t.Fatalf("long last header missing: %+v", header)
	}
}

func TestReferenceR2LeadAndQuoteStayUnframed(t *testing.T) {
	for _, name := range []string{"A1-r2", "A2-r2", "B1-r2", "B2-r2", "C1-r2", "C2-r2"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "reference", name+".genui.json"))
			if err != nil {
				t.Fatal(err)
			}
			view, err := nativegenui.Open(string(data))
			if err != nil {
				t.Fatal(err)
			}
			plain, _ := shown(t, view, 720, nil)
			framed, text := shown(t, view, 720, func(r *nativegenui.Reading) {
				r.Sources = func(n nativegenui.Node) { _ = n }
			})
			if text == "" {
				t.Fatal("reference view rendered nothing")
			}
			lead := r2Lead[name]
			a, ok := plain.Find(lead)
			if !ok {
				t.Fatalf("plain lead %q missing: %v", lead, plain.Texts())
			}
			b, ok := framed.Find(lead)
			if !ok {
				t.Fatalf("sourced lead %q missing: %v", lead, framed.Texts())
			}
			if abs(int(a.X)-int(b.X)) > 1 {
				t.Fatalf("%s lead starts at %v with sources and %v without; R2 lead should stay in the reading flow", name, b.X, a.X)
			}
		})
	}
}

var r2Lead = map[string]string{
	"A1-r2": "不可以。28.4% 只描述生成耗时，不能改写成用户阅读速度。",
	"A2-r2": "按降幅比较：文件路由与别名改善最大。整体下降 28.4%。点表中的改善数字可看公式和原值；改看节省秒数时最大项不变。",
	"B1-r2": "15,000 元内可确认符合的是甲。乙缺调试价，丙超出 1,000 元。把预算改到 17,000 元，丙转为符合，乙仍待核。",
	"B2-r2": "当前按 15,000 元：甲符合，丙超出 1,000 元，乙待核。切换到 17,000 元只改变丙。",
	"C1-r2": "基本型里双手只在第 1 格重合；左手间距是 3 格，跨循环回到第 1 格也是 3 格。把第二击提前到第 3 格，会新增第 3 格重合，间距变成 2+4。",
	"C2-r2": "按基本型，双手会同时落下的是第 1 格。",
}

func TestScratchNarrowTablesKeepLastColumnReachable(t *testing.T) {
	root := filepath.Join(os.Getenv("HOME"), ".cache", "readbench-381", "scratch")
	for _, name := range []string{"A2-r1-381-02", "C1-r1-381-05", "B2-r1-381-04"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, name, ".source.md.genui.json"))
			if err != nil {
				t.Skip(err)
			}
			view, err := nativegenui.Open(string(data))
			if err != nil {
				t.Fatal(err)
			}
			var reader nativegenui.Reading
			reader.Load(view)
			reader.Sources = func(n nativegenui.Node) { _ = n }
			tt := ui.NewTester(reader.View, 360, 2200)
			t.Cleanup(func() { uitest.AssertReactiveClean(t, tt) })
			tt.Frame()
			tt.Frame()
			text := strings.Join(tt.Texts(), "\n")
			if strings.TrimSpace(text) == "" {
				t.Fatal("generated view rendered nothing")
			}
			var table ui.Rect
			foundTable := false
			scroll := false
			for _, el := range tt.AccessAll() {
				if el.Role == ui.RoleTable && !foundTable {
					table = el.Bounds
					foundTable = true
				}
				if el.Role == ui.RoleScroll {
					scroll = true
				}
			}
			if !foundTable {
				t.Fatal("generated view has no table")
			}
			if table.W > 0 && table.X+table.W > 361 && !scroll {
				t.Fatalf("table %+v overflows the narrow view without in-table scrolling", table)
			}
			if table.W <= 0 && !scroll {
				for _, needle := range []string{"跨循环间距", "已含相位校准", "减少耗时"} {
					if strings.Contains(text, needle) {
						box, ok := tt.Find(needle)
						if ok && box.W > 0 && box.X+box.W > 361 {
							t.Fatalf("%s %+v is clipped past the narrow view", needle, box)
						}
					}
				}
			}
		})
	}
}

func TestGeneratedScratchViewsKeepSourceRules(t *testing.T) {
	root := filepath.Join(os.Getenv("HOME"), ".cache", "readbench-381", "scratch")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Skip(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(root, entry.Name(), ".source.md.genui.json")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		t.Run(entry.Name(), func(t *testing.T) {
			view, err := nativegenui.Open(string(data))
			if err != nil {
				t.Fatal(err)
			}
			tt, text := shown(t, view, 720, func(r *nativegenui.Reading) {
				r.Sources = func(n nativegenui.Node) { _ = n }
			})
			if strings.TrimSpace(text) == "" {
				t.Fatal("generated view rendered nothing")
			}
			if strings.Contains(entry.Name(), "B1-r1") {
				if body, ok := tt.Find("结论：按现行 15,000 元施工预算上限，仅甲方案能确认符合预算；丙方案超支 1,000 元不符合；乙方案因调试费用另计且未列金额，无法确认。"); ok {
					plain, _ := shown(t, view, 720, nil)
					base, _ := plain.Find("结论：按现行 15,000 元施工预算上限，仅甲方案能确认符合预算；丙方案超支 1,000 元不符合；乙方案因调试费用另计且未列金额，无法确认。")
					if abs(int(body.X)-int(base.X)) > 1 {
						t.Fatalf("B1-r1 verdict starts at %v with sources and %v without", body.X, base.X)
					}
				}
			}
		})
	}
}
