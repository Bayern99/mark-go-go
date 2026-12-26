package nativegenui

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func anchoredLocation(t *testing.T, body string, a genui.SourceAnchor, want ...string) {
	t.Helper()
	raw := "# Earlier\n\n😀 100\n\n# Data\n\n" + body + "\n\n# Later\n\n100\n"
	sec := workspace.ExtractSections(raw)[1]
	loc := locateSource(raw, Reference{Anchor: a}, sec, true, []string{body, "100", "19.67"}, nil)
	kind := sourceLocateSection
	if len(want) == 1 {
		kind = sourceLocateUnique
	} else if len(want) > 1 {
		kind = sourceLocateMultiple
	}
	if loc.kind != kind || len(loc.hits) != len(want) {
		t.Fatalf("%q anchor %+v: got %+v, want %v", body, a, loc, want)
	}
	if start, end := loc.jump(-1); kind != sourceLocateUnique && (start != sec.Start || end != sec.End) {
		t.Fatalf("jump %d..%d outside section", start, end)
	}
	for i, text := range want {
		start, end := loc.jump(i)
		if start < sec.Start || end > sec.End || raw[byteAt(raw, start):byteAt(raw, end)] != text || loc.hits[i].text != text || i > 0 && start <= loc.hits[i-1].start {
			t.Fatalf("%q hit %d: %+v, want %q", body, i, loc.hits[i], text)
		}
	}
}

func TestSourceAnchorRepeatedEntities(t *testing.T) {
	for _, tc := range []struct{ body, first, common string }{
		{"甲方案预算 15,000 元（含调试），乙方案预算 15,000 元。", "甲方案预算 15,000 元", "15,000 元"},
		{"布线 5,000 元、安装 5,000 元。", "布线 5,000 元", "5,000 元"},
		{"Baseline latency 19.67 s.\nOptimized latency 19.67 s;", "Baseline latency 19.67 s", "19.67 s"},
		{"Baseline latency 19.67 s, verified.\nOptimized latency 19.67 s", "Baseline latency 19.67 s", "19.67 s"},
		{"A方案 100 元？B方案 100 元。", "A方案 100 元", "100 元"},
		{"A方案 100 元! B方案 100 元。", "A方案 100 元", "100 元"},
		{"成本 100 元）\n补贴 100 元。", "成本 100 元", "100 元"},
		{"旧方案 | 19.67 秒\n新方案 19.67 秒。", "旧方案 | 19.67 秒", "19.67 秒"},
		{"😀原价 100 元。\n\n| 标价 |\n|---|\n| 100 元 |", "原价 100 元", "100 元"},
	} {
		anchoredLocation(t, tc.body, genui.SourceAnchor{Quote: tc.first}, tc.first)
		anchoredLocation(t, tc.body, genui.SourceAnchor{Quote: tc.common}, tc.common, tc.common)
		anchoredLocation(t, tc.body, genui.SourceAnchor{Quote: "不存在"})
	}
	anchoredLocation(t, "甲甲甲", genui.SourceAnchor{Quote: "甲甲"}, "甲甲", "甲甲")
}

func TestSourceAnchorExclusions(t *testing.T) {
	table := "| 项目 | 金额（元） |\n|---|---|\n| 测试 | 100 |"
	for _, body := range []string{
		"<!-- 旧稿\n" + table + "\n-->", "<!-- 历史草稿：费用 100 元。 -->", "text <!-- 100 --> text",
		"示例：`金额 100 元。`", "示例：``金额 100 元。``", "~~原价 100 元。~~", ">     测试 100 元。", "-     测试 100 元。",
		"[说明](https://example.com \"旧价 100 元。\")", "说明。\n\n## 分项 100 元\n\n其他。",
		"````markdown\n```\n" + table + "\n```\n````", "```markdown\n```go\n" + table + "\n```", "~~~~markdown\n~~~\n" + table + "\n~~~\n~~~~",
		"    " + strings.ReplaceAll(table, "\n", "\n    "), "```\n100\n```", "~~~\n100\n~~~",
		strings.Replace(table, "100", "`100`", 1), strings.Replace(table, "100", "<!--100-->", 1),
	} {
		anchoredLocation(t, body, genui.SourceAnchor{Quote: "100"})
		anchoredLocation(t, body, genui.SourceAnchor{Table: 1, Row: 1, Col: 2})
	}
	anchoredLocation(t, "```abc```\n费用 100 元。", genui.SourceAnchor{Quote: "费用 100 元"}, "费用 100 元")
}

func TestSourceAnchorTable(t *testing.T) {
	cell := genui.SourceAnchor{Table: 1, Row: 1, Col: 2}
	for _, value := range []string{"**19.67**", "19.67（估算）", "19.67"} {
		for _, header := range []string{"**原均值（秒）**", "耗时（秒）[1]"} {
			body := "| 项目 | " + header + " | 优化后均值（秒） |\n|---|---|---|\n| 甲方案 | " + value + " | 19.67 |\n| 乙方案 | 19.67 | 17.78 |"
			anchoredLocation(t, body, cell, value)
			anchoredLocation(t, body, genui.SourceAnchor{Quote: "19.67"}, "19.67", "19.67", "19.67")
		}
	}
	body := "| 编号 | 数值 |\n|---|---|\n| 100 | 100 |\n| 200 | 100 |"
	anchoredLocation(t, body, genui.SourceAnchor{Quote: "100"}, "100", "100", "100")
	anchoredLocation(t, body+"\n\n| 任务 | 原均值 | 优化后 |\n|---|---|---|\n| 测试统计 | 19.67 | 17.78 |\n| 文件路由 | 34.16 | 20.46 |", genui.SourceAnchor{Table: 2, Row: 2, Col: 3}, "20.46")
	for _, bad := range []string{`null`, `""`, `{"row":1}`, `{"table":1,"row":3,"col":2}`, `{"table":1,"row":1,"col":3}`} {
		var anchor genui.SourceAnchor
		if err := json.Unmarshal([]byte(bad), &anchor); err != nil {
			t.Fatal(err)
		}
		anchoredLocation(t, body, anchor)
	}
	anchoredLocation(t, "| 项目 | 降幅（%） | 数量 |\n|---|---|---|\n| 甲 \\| 乙 | 19.67 |", cell, "19.67")
	anchoredLocation(t, "| 项目 | 金额（元） |\n|---|\n| 测试 | 100 |", cell)
}

func TestSourceAnchorA2Popover(t *testing.T) {
	data, err := os.ReadFile("testdata/reference/A2-r2.genui.json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Version  int                              `json:"version"`
		Language string                           `json:"language"`
		Sources  map[string]genui.StatementSource `json:"sources"`
		A2UI     json.RawMessage                  `json:"a2ui"`
	}
	if err := json.Unmarshal(data, &view); err != nil {
		t.Fatal(err)
	}
	for i, label := range []string{"原均值 19.67 秒", "优化后 17.78 秒"} {
		id := []string{"before", "after"}[i]
		src := view.Sources["parts"]
		src.Anchor = genui.SourceAnchor{Table: 1, Row: 1, Col: i + 2}
		view.Sources[id] = src
		old := `Source([\"parts\"], [Text(\"` + label + `\")])`
		view.A2UI = []byte(strings.Replace(string(view.A2UI), old, strings.Replace(old, "parts", id, 1), 1))
	}
	data, err = json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range []string{"19.67", "17.78"} {
		t.Run(value, func(t *testing.T) {
			p, _, _ := locateDoc(a2Document)
			p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: string(data)})
			app := ui.NewTesterWith(func() { p.draw() }, 900, 1200, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			defer app.Close()
			app.Frame()
			app.Frame()
			if err := app.Click("9.6%"); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			app.Frame()
			var marks []ui.Rect
			for _, el := range app.AccessAll() {
				if el.Name == "分项耗时" {
					marks = append(marks, el.Bounds)
				}
			}
			if len(marks) < 2 {
				t.Fatalf("missing operands: %v", app.Texts())
			}
			mark := marks[len(marks)-2+i]
			app.ClickAt(ui.Point{X: mark.X + mark.W/2, Y: mark.Y + mark.H/2})
			app.Frame()
			app.Frame()
			if err := app.Focus("Open in Markdown"); err != nil {
				t.Fatalf("%v: %v", err, app.Texts())
			}
			app.Key(0, ui.KeyEnter)
			app.Frame()
			app.Frame()
			start, end := utf16Index(a2Document, value)
			if a, b := p.win.Source().SelectionUTF16(); a != start || b != end {
				t.Fatalf("selected %d..%d, want %d..%d", a, b, start, end)
			}
		})
	}
}

func TestSourceAnchorLiteralOnly(t *testing.T) {
	for _, tc := range []struct{ body, absent string }{
		{"总预算 ¥100 万。", "单价 ¥100"},
		{"估值 ¥100 亿。", "费用 ¥100"},
		{"Revenue $100 million.", "Unit price $100"},
		{"租金 $100 /月。", "单价 $100"},
		{"单价 ¥100 万。", "单价 ¥100 元"},
		{"亏损 -$100。", "费用：$100"},
		{"亏损 −¥100。", "费用：¥100"},
		{"数值 1.5e3 秒。", "数值 3 秒"},
		{"数值 1.5e-3 秒。", "数值 -3 秒"},
		{"数值 1.5×10³ 秒。", "数值 10 秒"},
		{"日期 2025-03-14", "年份 2025"},
		{"日期 2025/03/14", "月份 03"},
		{"日期 2025／03／14", "日期 2025/03/14"},
		{"耗时 100 s²", "耗时 100 秒"},
		{"耗时 100 ms/次", "耗时 100 毫秒"},
		{"变化 +100", "变化 100"},
		{"2024-2025", "年份 -2025"},
		{"--200", "金额 -200"},
		{"数值 1.5e+3 秒。", "数值：+3 秒"},
		{"数值 1.5E+3 秒。", "原均值 3 秒"},
		{"费用 1 234 元。", "费用 234 元"},
		{"费用 1\u00a0234 元。", "费用 1 234 元"},
		{"费用 1\u202f234 元。", "费用 1 234 元"},
		{"租金 100 元／月。", "费用 100 元"},
		{"费用 100 元／月。", "费用 100 元/月"},
		{"面积 100 m2。", "长度 100 m"},
		{"面积 100 m^2。", "长度 100 m"},
		{"长度 100 m²。", "长度 100 m2"},
		{"耗电 100 kW·h。", "功率 100 kW"},
		{"耗电 100 kW-h。", "功率 100 kW"},
		{"速度 100 km / h。", "距离 100 km"},
		{"数量 150。", "营收（亿元） 150"},
		{"数量 100。", "报价（美元） 100"},
		{"数量 100。", "报价（美元）：100"},
		{"数量 100。", "预算 (万元) 100"},
		{"Qty 100", "Price (USD) 100"},
		{"单价 100 元。", "预算（万元）：100 元"},
		{"方案 1，500 元。", "总价 1,500 元"},
		{"步骤 1，200 秒。", "总耗时 1200 秒"},
		{"排名第 1，500 个。", "总数 1500 个"},
		{"方案１，５００元。", "总价 1500 元"},
		{"增长率 10 至 20%。", "数量 10"},
		{"降幅由 10 降到 5%。", "数量 10"},
		{"预算由 100 降到 80 万。", "单价 100"},
		{"投资 100 和 200 万元。", "数量 100"},
		{"延迟 100 与 200 ms。", "数量 100"},
		{"费用 100 至 200 美元。", "数量 100"},
		{"原价 100 元至 200 元/月。", "单价 100 元"},
		{"调试 3,000 元。", "甲方案在两个预算下均符合上限且结余为 3,000 元 = 符合"},
		{"调试 3,000 元。", "甲方案新预算结余 3,000 元"},
		{"甲 10，乙 20。", "降幅（%） 10 + 20 = 30"},
		{"布线 100 元，安装 200 元。", "耗时（秒） 100 元 + 200 元 = 300 元"},
		{"甲 100，乙 200。", "100 + 200 = 300 万元"},
		{"甲 100，乙 200。", "100 + 200 = 300 美元"},
		{"布线 100 元，安装 200 元。", "100 元 + 200 元 = 300 万元"},
		{"数量 10。", "降幅 % 10"},
		{"数量 1,500。", "预算 $M 1,500"},
		{"数量 150.0。", "营收/亿元 150.0"},
		{"数量 10。", "报价：美元 10"},
		{"数量 1,000。", "预算 万元 1,000"},
		{"数量 10。", "报价{美元} 10"},
		{"数量 150.0。", "营收《亿元》 150.0"},
		{"金额 10 元。", "金额（元） 降幅 % 10"},
		{"数量 100。", "报价：美元 100"},
		{"数量 100。", "预算 万元 100"},
		{"Qty 100", "Price: USD 100"},
		{"数量 19.67。", "耗时 毫秒 19.67"},
		{"耗时 10 秒。", "方案 200（秒） 10"},
		{"耗时 1000 秒。", "100 元（秒） 1,000"},
		{"耗时 20 秒。", "成本 100 美元（秒） 20.0"},
		{"Cost $100 to 200", "Count 200"},
		{"Cost $100 to 200; see notes.", "Count 200"},
		{"Budget $100 or 200", "Count 200"},
		{"Ratio 100 x 200", "Count 200"},
		{"Cost 100 to 200 ms", "Cost 200 ms"},
		{"Change minus 100 ms", "Delay 100 ms"},
		{"Price USD 100", "Count 100"},
		{"Price USD 100，含税。", "数量 100"},
		{"Revenue EUR 150;", "Count 150"},
		{"亏损 -USD 100。", "费用：USD 100"},
		{"成本 100 及 200 元。", "成本 200 元"},
		{"成本 100 跟 200 元。", "成本 200 元"},
		{"预算 $100 及 200。", "数量 200"},
		{"预算 $100 以及 200。", "数量 200"},
		{"成本 100，200 元。", "数量 100"},
		{"甲方案收费 6,000 元。乙方案收费 5,000 元。", "6,000 元 + 5,000 元 = 11,000 元"},
		{"甲方案成本 100 元，已废弃；乙方案成本 200 元。", "100 元 + 200 元 = 300 元"},
		{"原价 100 元。", "费用：原价 100 元 实付 200 元"},
		{"原价 100 元。", "费用：原价 100 元 报价（美元）"},
		{"不含设备。", "范围：设备。"},
		{"原价为甲方案 100 元。", "范围：方案 100 元。"},
		{"回顾 1990s，行业变化巨大。", "耗时 1990 s"},
		{"scored in 100s;", "Time 100 s"},
		{"数量 100。", "单价 100，来自美元表"},
		{"参见注 (1) 与表 (2)。", "数量 1"},
		{"Revenue USD 100", "Count 100"},
		{"上限为 15,000 元。", "上限为 15000 元"},
		{"方案（A）", "方案(A)"},
		{"Report for FY-2024.", "FY 2024"},
		{"PR-421", "PR 421"},
		{"model-2024", "model 2024"},
		{"变化−19.67 秒。", "变化-19.67 秒。"},
		{"降幅 19.67 %。", "降幅 19.67%"},
		{"Range 100-200 ms.", "Range 100–200 ms."},
	} {
		anchoredLocation(t, tc.body, genui.SourceAnchor{Quote: tc.absent})
		anchoredLocation(t, tc.body, genui.SourceAnchor{Quote: tc.body}, tc.body)
	}
	anchoredLocation(t, "Value 19.67\n% comment line", genui.SourceAnchor{Quote: "19.67 %"})
}

func TestSourceAnchorColumnUnits(t *testing.T) {
	for _, header := range []string{
		"**降幅（%）**", "降幅 %", "降幅%", "降幅 [%]", "降幅/%",
		"营收/亿元", "营收：亿元", "Revenue, $M", "预算【万元】",
		"降幅（%）[1]", "降幅（%）¹", "降幅（%），估算", "营收（亿元）注1",
		"延迟 ms", "耗时 秒", "金额 元", "营收 亿元", "营收亿元", "预算 万元",
		"报价 美元", "降幅 百分比", "耗时 毫秒", "Latency ms", "Revenue USD", "Revenue million USD",
		"Cost EUR", "Size MB", "Change pct", "Latency μs", "营收[美元]（元）",
	} {
		body := "| 项目 | " + header + " | 数量 |\n|---|---|---|\n| 测试 | 19.67 | 100 |"
		anchoredLocation(t, body, genui.SourceAnchor{Quote: "原值 19.67"})
		anchoredLocation(t, body, genui.SourceAnchor{Table: 1, Row: 1, Col: 2}, "19.67")
	}
	for _, value := range []string{"100 ％", "100k", "100M", "2024A", "$100", "-$100", "1 234", "1990s"} {
		body := "| 项目 | 数值 |\n|---|---|\n| 方案（A） | " + value + " |"
		anchoredLocation(t, body, genui.SourceAnchor{Table: 1, Row: 1, Col: 2}, value)
		anchoredLocation(t, body, genui.SourceAnchor{Quote: "数量 100"})
	}
	for _, formula := range []string{"耗时（秒） 100 + 200 = 300", "100 + 200 = 300%", "19.67 − 17.78 = 1.89 秒"} {
		anchoredLocation(t, "| 项目 | 数量A | 数量B |\n|---|---|---|\n| 测试 | 100 | 200 |\n| 测试 | 19.67 | 17.78 |", genui.SourceAnchor{Quote: formula})
	}
}

func TestSourceAnchorQuoteBoundaries(t *testing.T) {
	for _, tc := range []struct {
		body, quote string
		want        []string
	}{
		{"预算 1000 元，实付 100 元，增幅 100％。", "100", []string{"100"}},
		{"耗时 19.67 秒，增长 100%。", "19.6", nil},
		{"耗时 19.67 秒，增长 100%。", "100", nil},
		{"施工预算上限为 15,000 元。", "5,000 元", nil},
		{"亏损 -$100 或 −¥100。", "$100", nil},
		{"Status: unconfirmed.", "confirmed", nil},
	} {
		anchoredLocation(t, tc.body, genui.SourceAnchor{Quote: tc.quote}, tc.want...)
	}
}

func TestSourceAnchorMentionsAndReferences(t *testing.T) {
	for _, tc := range []struct {
		body  string
		quote genui.SourceAnchor
		want  []string
	}{
		{"甲：工单 #123 费用 100 元。\n乙：工单#123 费用 100 元。", genui.SourceAnchor{Quote: "#123 费用 100 元"}, []string{"#123 费用 100 元", "#123 费用 100 元"}},
		{"甲：@alice 负责 5,000 元。\n乙：由@alice 负责 5,000 元。", genui.SourceAnchor{Quote: "@alice 负责 5,000 元"}, []string{"@alice 负责 5,000 元", "@alice 负责 5,000 元"}},
		{"详见 #426 说明。", genui.SourceAnchor{Quote: "#426"}, []string{"#426"}},
		{"| 编号 | 负责人 |\n|---|---|\n| #426 | @alice |", genui.SourceAnchor{Table: 1, Row: 1, Col: 1}, []string{"#426"}},
		{"| 负责人 | 费用 |\n|---|---|\n| @alice | 100 |", genui.SourceAnchor{Table: 1, Row: 1, Col: 1}, []string{"@alice"}},
	} {
		anchoredLocation(t, tc.body, tc.quote, tc.want...)
	}
}

func TestSourceAnchorSkipsAutolinksAndInlineHTML(t *testing.T) {
	for _, tc := range []struct {
		body, quote string
		want        []string
	}{
		{"详见 <https://example.com/100> 或 https://example.com/item/100。", "100", nil},
		{"详见 www.example.com/item/100 或 user100@example.com。", "100", nil},
		{"原价 <del>100 元</del>，<s>100 元</s>，现价 200 元。", "100 元", nil},
		{"示例 <code>100 元</code>，现价 200 元。", "100 元", nil},
		{"| 项目 | 值 |\n|---|---|\n| 甲 | <code>100</code> |", "100", nil},
		{"详见 [费用 100 元](https://example.com/200)。", "费用 100 元", []string{"费用 100 元"}},
	} {
		anchoredLocation(t, tc.body, genui.SourceAnchor{Quote: tc.quote}, tc.want...)
	}
}

func TestSourceAnchorAcrossInlineFormatting(t *testing.T) {
	for _, tc := range []struct {
		body, quote string
		want        []string
	}{
		{"甲方案：费用 **100** 元。\n乙方案：费用 100 元。", "费用 100 元", []string{"费用 **100** 元", "费用 100 元"}},
		{"甲方案：**费用 100 元**。\n乙方案：费用 **100** 元。", "费用 100 元", []string{"费用 100 元", "费用 **100** 元"}},
		{"甲方案：费用 **100** 元。", "费用 100 元", []string{"费用 **100** 元"}},
	} {
		anchoredLocation(t, tc.body, genui.SourceAnchor{Quote: tc.quote}, tc.want...)
	}
}

func TestSourceAnchorScope(t *testing.T) {
	raw := "# Data\n\n100\n\n# Data\n\n😀 100\n"
	sec := workspace.ExtractSections(raw)[1]
	ref := Reference{Anchor: genui.SourceAnchor{Quote: "100"}}
	loc := locateSource(raw, ref, sec, true, nil, nil)
	if start, end := loc.jump(-1); loc.kind != sourceLocateUnique || start != utf16Length(raw)-4 || end != start+3 {
		t.Fatalf("wrong occurrence: %+v", loc)
	}
	ref.Hash = "old"
	if loc := locateSource(raw, ref, sec, true, nil, nil); loc.kind != sourceLocateStale {
		t.Fatalf("stale anchor: %+v", loc)
	}
	if loc := locateSource(raw, ref, sec, false, nil, nil); loc.kind != sourceLocateMissing {
		t.Fatalf("missing anchor: %+v", loc)
	}
	anchoredLocation(t, "| 项目 | 降幅（%） | 数量 |\n|---|---|---|\n| `甲|乙` | 19.67 |", genui.SourceAnchor{Quote: "原值 19.67"})
	anchoredLocation(t, "| 项目 | 降幅（%） | 数量 |\n|---|---|---|\n| `甲\\|乙` | 19.67 |", genui.SourceAnchor{Table: 1, Row: 1, Col: 2}, "19.67")
}
