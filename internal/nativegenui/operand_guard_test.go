package nativegenui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestOperandWhitelist(t *testing.T) {
	column := func(header, cell string) string {
		return "| 任务 | " + header + " |\n|---|---|\n| 测试 | " + cell + " |"
	}
	for _, tc := range []struct{ body, query string }{
		{column("值", "100 ％"), "100"},
		{column("值", "100k"), "100"},
		{column("值", "100M"), "100"},
		{column("值", "2024A"), "2024"},
		{column("**降幅（%）**", "19.67"), "19.67"},
		{column("降幅（％）", "100"), "100"},
		{column("耗时（秒）", "100 元"), "耗时 100 秒"},
		{column("值", "1 234"), "234 元"},
		{column("元", "-$100"), "100"},
		{"总预算 ¥100 万。", "单价 ¥100"},
		{"估值 ¥100 亿。", "费用 ¥100"},
		{"Revenue $100 million.", "Unit price $100"},
		{"租金 $100 /月。", "单价 $100"},
		{"单价 ¥100 万。", "单价 ¥100"},
		{"亏损 -$100。", "费用 $100"},
		{"亏损 −¥100。", "费用 ¥100"},
		{"费用 $100", "单价 100"},
		{"数值 1.5e+3 秒。", "原均值 3 秒"},
		{"数值 1.5E+3 秒。", "原均值 3 秒"},
		{"数值 1.5e3 秒。", "原均值 3 秒"},
		{"数值 1.5e-3 秒。", "原均值 -3 秒"},
		{"数值 1.5×10³ 秒。", "原均值 10"},
		{"费用 1 234 元。", "费用 234 元"},
		{"费用 1\u00a0234 元。", "费用 234 元"},
		{"费用 1\u202f234 元。", "费用 234 元"},
		{"租金 100 元／月。", "费用 100 元"},
		{"费用 100 元／月。", "费用 100 元"},
		{"面积 100 m2。", "长度 100 m"},
		{"面积 100 m^2。", "长度 100 m"},
		{"长度 100 m²。", "长度 100 m"},
		{"耗电 100 kW·h。", "功率 100 kW"},
		{"耗电 100 kW-h。", "功率 100 kW"},
		{"速度 100 km / h。", "距离 100 km"},
		{"日期 2025/03/14", "14"},
		{"日期 2025/03/14", "2025"},
		{"日期 2025-03-14", "2025"},
		{"原值 100 元", "100"},
		{"原值 100 元", "费用 100 元;费用 200 元"},
		{"原值 100 元", "金额 100 元 200 元"},
		{"原值 100 元", "金额 100 元 + 200 元"},
		{"原值 100 元，另计 200 元", "金额 100 元 + 200 元"},
		{"原值 200 元", "金额 100 元;金额 200 元"},
		{"100 元", "100"},
		{"100", "$100"},
		{"支出 100", "费用（美元）;100"},
		{"100 元", "金额（美元）;100 元"},
		{"100", "1 100"},
		{"耗时 100 秒钟", "耗时 100 秒"},
		{"延迟 100 ms", "延迟 100 m"},
		{"调试 100 元", strings.Repeat("结余", 22) + " 100 元"},
		{"亏损 -421 元", "PR-421 元"},
		{"费用 100 元素", "费用 100 元"},
		{"备注 | 支出 100 元", "成本 100 元"},
		{"成本 | 100 元", "费用 100 元"},
		{"```markdown\n" + column("金额（元）", "100") + "\n```", "费用 100 元"},
		{"| 任务 | A（秒） | B（元） | C（秒） |\n|---|---|---|---|\n| 甲 | 100 | 99 | 120 |", "100 秒 + 120 秒 = 220 秒"},
		{"| 任务 | A（秒） | B（%） |\n|---|---|---|\n| 甲 | 100 | 120 |", "100 秒 + 120 秒 = 220 秒"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			raw := "# 费用\n\n" + tc.body + "\n"
			sec := workspace.ExtractSections(raw)[0]
			loc := locatePreviewSource(Node{popoverContent: true}, raw, Reference{}, sec, true, strings.Split(tc.query, ";"), nil)
			if loc.kind != sourceLocateSection {
				t.Fatalf("unsafe %q => %+v", tc.body, loc)
			}
		})
	}
}

func TestOperandUnitAndWidth(t *testing.T) {
	raw := "# 数据\n\n| 任务 | 时间（秒） | 费用（元） |\n|---|---|---|\n| 甲 | １００ | 100 |\n"
	sec := workspace.ExtractSections(raw)[0]
	for _, tc := range []struct{ query, want string }{{"平均（秒）;100", "１００"}, {"费用（元）;１００", "100"}} {
		loc := locatePreviewSource(Node{popoverContent: true}, raw, Reference{}, sec, true, strings.Split(tc.query, ";"), nil)
		if loc.kind != sourceLocateUnique || loc.hits[0].text != tc.want {
			t.Fatalf("%q => %+v", tc.query, loc)
		}
	}
}

func TestOrdinarySourcesRetainLiteralResults(t *testing.T) {
	for _, tc := range []struct{ body, query string }{
		{"Report for FY-2024.", "2024"}, {"PR-421", "421"}, {"model-2024", "2024"},
		{"变化−19.67 秒。", "19.67"}, {"降幅 19.67 %。", "19.67"}, {"Value 19.67\n% comment line", "19.67"},
		{"Range 100-200 ms.", "200"}, {"Range 100-200 ms.", "-200"},
		{"| 任务 | Cost 2024 |\n|---|---|\n| 甲 | 100 |", "Cost 2024"},
	} {
		raw := "# Data\n\n" + tc.body + "\n"
		sec := workspace.ExtractSections(raw)[0]
		start, end := utf16Index(raw, tc.query)
		want := sourceLocate{kind: sourceLocateUnique, section: sec, hits: []sourceHit{{start: start, end: end, text: tc.query, section: sec}}}
		for _, id := range []string{"root/trigger/0", "root/0", "itemCard-[/content/0]"} {
			got := locatePreviewSource(Node{ID: id}, raw, Reference{}, sec, true, []string{tc.query}, nil)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s %q => %+v", id, tc.body, got)
			}
		}
	}
}

func TestLegacyContentTemplateIsNotPopover(t *testing.T) {
	const view = `{"version":2,"sources":{"overview":{"heading":"Overview"}},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"v","catalogId":"markgogo.dev:genui/v1","dataModel":{"content":[{"name":"Alpha"}]},"components":[{"id":"root","component":"Column","children":{"componentId":"itemCard","path":"/content"}},{"id":"itemCard","component":"KeyPoints","title":"Source details","items":["A source-bound point."],"sources":["overview"]}]}}]}`
	surface, err := Open(view)
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	var node Node
	reader.Sources = func(n Node) {
		if n.ID == "itemCard-[/content/0]" {
			node = n
		}
	}
	reader.Load(surface)
	app := ui.NewTester(reader.View, 600, 400)
	t.Cleanup(app.Close)
	app.Frame()
	if node.ID == "" || node.popoverContent {
		t.Fatalf("unexpected template source: %+v", node)
	}
	raw := "# Overview\n\n调试 3,000 元。\n\n| 项目 | Cost 2024 |\n|---|---|\n| 甲 | 19.67 |\n"
	sec := workspace.ExtractSections(raw)[0]
	for _, q := range []string{"甲方案新预算结余 3,000 元", "原均值 19.67 秒", "Cost 2024"} {
		got := locatePreviewSource(node, raw, Reference{}, sec, true, []string{q}, nil)
		want := locateSource(raw, Reference{}, sec, true, []string{q}, nil)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%q => %+v", q, got)
		}
	}
}

func TestPopoverMarksContentOnly(t *testing.T) {
	surface, err := Open(statementJSON(t,
		`root = Col([outer, pop])`,
		`outer = Source(["s"], [Text("ordinary")])`,
		`pop = Popover(Text("open"), [Card([Col([inner])])])`,
		`inner = Source(["s"], [Text("inside")])`,
	))
	if err != nil {
		t.Fatal(err)
	}
	var reader Reading
	reader.Load(surface)
	seen := map[string]bool{}
	reader.Sources = func(n Node) { seen[n.ComponentID] = n.popoverContent }
	app := ui.NewTester(reader.View, 760, 720)
	t.Cleanup(app.Close)
	app.Frame()
	if err := app.Click("open"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if outside, ok := seen["outer"]; !ok || outside || !seen["inner"] {
		t.Fatalf("popover source scope: %v", seen)
	}
}

func TestPrompt401OrdinarySummariesMatchMain(t *testing.T) {
	for _, tc := range []struct{ name, raw, summary string }{
		{"B2-r1-401-N-08", "# 甲方案\n\n设备 88,000 元，布线 6,000 元，安装 5,000 元，调试 3,000 元。已含相位校准。\n", "**甲方案**（14,000 元）在两个预算下均符合上限（结余由 1,000 元增至 3,000 元）"},
		{"B2-r2-401-N-19", "# 丙方案\n\n设备 80,000 元，布线 8,000 元，安装 4,000 元，调试 4,000 元。已含相位校准。\n", "乙方案因调试费用另计且未列金额，是否符合预算仍未知（可用于调试的剩余额度从 6,000 元增至 8,000 元）。"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sec := workspace.ExtractSections(tc.raw)[0]
			want := sourceLocate{kind: sourceLocateSection, section: sec}
			got := locatePreviewSource(Node{ID: "root/0"}, tc.raw, Reference{}, sec, true, []string{tc.summary}, nil)
			if !reflect.DeepEqual(got, want) || got.excerpt(tc.raw, -1) != want.excerpt(tc.raw, -1) {
				t.Fatalf("ordinary summary changed: %+v", got)
			}
		})
	}
}

func TestOperandAmbiguityFallsBack(t *testing.T) {
	table := func(h, v string) string { return "| 项目 | " + h + " |\n|---|---|\n| 测试 | " + v + " |" }
	amount := table("金额（元）", "100")
	cases := [][2]string{
		{"数量 150。", "营收（亿元） 150"},
		{"数量 100。", "报价（美元） 100"},
		{"数量 100。", "报价（美元）：100"},
		{"数量 100。", "预算 (万元) 100"},
		{"Qty 100", "Price (USD) 100"},
		{table("数量", "100"), "预算（万元） 100"},
		{"单价 100 元。", "预算（万元）：100 元"},
		{"数量 100。", "报价[USD] 100"},
		{"数量 100。", "报价【美元】 100"},
		{"方案 1，500 元。", "总价 1,500 元"},
		{"步骤 1，200 秒。", "总耗时 1200 秒"},
		{"排名第 1，500 个。", "总数 1500 个"},
		{"方案１，５００元。", "总价 1500 元"},
		{table("金额（元）", "1，500"), "总价 1,500 元"},
		{"增长率 10 至 20%。", "10"},
		{"增长率 10 至 20%。", "数量 10"},
		{"降幅由 10 降到 5%。", "数量 10"},
		{"预算由 100 降到 80 万。", "单价 100"},
		{"投资 100 和 200 万元。", "数量 100"},
		{"延迟 100 与 200 ms。", "数量 100"},
		{"费用 100 至 200 美元。", "数量 100"},
		{"原价 100 元至 200 元/月。", "单价 100 元"},
		{"亏损 -$100。", "费用：$100"},
		{"亏损 −¥100。", "费用：¥100"},
		{"数值 1.5e+3 秒。", "费用：+3 秒"},
		{"````markdown\n```\n" + amount + "\n```\n````", "费用 100 元"},
		{"```markdown\n```go\n" + amount + "\n```", "费用 100 元"},
		{"~~~~markdown\n~~~\n" + amount + "\n~~~\n~~~~", "费用 100 元"},
		{"    " + strings.ReplaceAll(amount, "\n", "\n    "), "费用 100 元"},
		{"\t" + strings.ReplaceAll(amount, "\n", "\n\t"), "费用 100 元"},
		{"调试 3,000 元。", "甲方案在两个预算下均符合上限且结余为 3,000 元 = 符合"},
		{"原值 100 元，另计 200 元", "100 元 + 200 元 = " + strings.Repeat("结果", 60)},
		{amount, "耗时（秒）;费用（元）;100"},
		{table("耗时（秒）", "100"), "耗时（秒）;100 元"},
		{table("报价（美元）", "100"), "报价（美元）;100"},
	}
	for _, h := range []string{"降幅 %", "降幅%", "降幅 [%]", "降幅/%", "营收/亿元", "营收：亿元", "Revenue, $M", "预算【万元】", "降幅（%）[1]", "降幅（%）¹", "降幅（%），估算", "营收（亿元）注1"} {
		cases = append(cases, [2]string{table(h, "19.67"), "原值 19.67"})
	}
	for _, link := range []string{"至", "到", "降到", "与", "和", "或", "~", "～", "-", "–", "—", "、"} {
		cases = append(cases, [2]string{"成本 100 " + link + " 200 元。", "数量 100"}, [2]string{"成本 100 " + link + " 200 元。", "成本 200 元"})
	}
	for _, tc := range cases {
		t.Run(tc[1], func(t *testing.T) {
			raw := "# 费用\n\n" + tc[0] + "\n"
			sec := workspace.ExtractSections(raw)[0]
			needles := strings.Split(tc[1], ";")
			got := locatePreviewSource(Node{popoverContent: true}, raw, Reference{}, sec, true, needles, nil)
			if got.kind != sourceLocateSection {
				t.Fatalf("%q => %+v", tc[0], got)
			}
		})
	}
}

func TestOperandLiteralFallback(t *testing.T) {
	for _, tc := range [][2]string{{"```abc```\n费用 100 元。", "费用 100 元"},
		{"方案（A）", "方案（A）"},
		{"Price 100 ms.", "Price 100 ms."}} {
		raw := "# 数据\n\n" + tc[0] + "\n"
		sec := workspace.ExtractSections(raw)[0]
		ns := []string{tc[1]}
		want := locateSource(raw, Reference{}, sec, true, ns, nil)
		got := locatePreviewSource(Node{popoverContent: true}, raw, Reference{}, sec, true, ns, nil)
		if !reflect.DeepEqual(want, got) || got.kind != sourceLocateUnique {
			t.Fatalf("%q => %+v", tc, got)
		}
	}
}

func TestOperandStrictUnits(t *testing.T) {
	for _, tc := range []struct{ body, query, want string }{
		{"Price 100 ms", "Delay 100 ms", "100"},
		{"The price was 100 ms. Next paragraph.", "The price was 100 ms.", "The price was 100 ms."},
		{"金额 100 元。另有说明。", "金额 100 元。", "金额 100 元。"},
		{"只有 100。", "报价（美元）;100", ""},
		{"| 项目 | 报价（美元） |\n|---|---|\n| 甲 | 100 |", "报价（美元）;100", ""},
		{"| 项目 | 费用（元） |\n|---|---|\n| 甲 | 100 |", "金额（元） 100 元", "100"},
		{"| 项目 | 费用（元） |\n|---|---|\n| 甲 | 100 |", "金额（秒） 100 元", ""},
		{"| 项目 | 费用（元） |\n|---|---|\n| 甲 | 100 |", "金额（元） 100", ""},
		{"原值 100 元，另计 200 元", "100 元 + 200 元 = " + strings.Repeat("结果", 150), ""},
	} {
		t.Run(tc.query, func(t *testing.T) {
			raw := "# 数据\n\n" + tc.body + "\n"
			sec := workspace.ExtractSections(raw)[0]
			got := locatePreviewSource(Node{popoverContent: true}, raw, Reference{}, sec, true, strings.Split(tc.query, ";"), nil)
			if tc.want == "" && got.kind == sourceLocateSection {
				return
			}
			if got.kind != sourceLocateUnique || got.hits[0].text != tc.want {
				t.Fatalf("got %+v, want %q", got, tc.want)
			}
		})
	}
}
