package nativegenui

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/workspace"
)

func TestSourceOperandTable(t *testing.T) {
	raw := "# Data\n\n| 任务 | 原均值（秒） | 优化后均值（秒） |\n|---|---:|---:|\n| 文件路由与别名 | 38.20 | 17.78 |\n| 其他任务 | 17.78 | 17.78 |\n"
	for _, tc := range []struct {
		name, children, want string
		count                int
	}{
		{"header", `Row([Caption("原均值（秒）"), Spacer(), Text("38.20")])`, "38.20", 1},
		{"row with unit", `Row([Caption("文件路由与别名"), Spacer(), Text("17.78 秒")])`, "17.78", 1},
		{"row missing unit", `Text("文件路由与别名"),Text("17.78")`, "", 0},
		{"column", `Row([Caption("其他任务"), Caption("原均值（秒）"), Spacer(), Text("17.78")])`, "其他任务 | 17.78", 1},
		{"both", `Text("其他任务"),Text("优化后均值（秒）"),Text("17.78")`, "其他任务 | 17.78 | 17.78", 1},
		{"ambiguous", `Text("优化后均值（秒）"), Text("17.78")`, "", 2},
		{"missing", `Text("原均值（秒）"),Text("99.99")`, "", 0},
		{"float", `Table(["Task","Time（秒）"],[["文件路由与别名",38.2]])`, "38.20", 1},
		{"formula", `Caption("文件路由与别名 · 衍生计算"),Text("原均值 38.20 秒 − 优化后均值 17.78 秒 = 缩短 20.42 秒")`, "38.20 | 17.78", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, v, app, _ := locateLoadedCard(t, raw, []string{`root = Col([card])`, `card = Source(["d"], [` + tc.children + `])`})
			t.Cleanup(app.Close)
			ns := v.sourceNeedles(Node{ID: "root/0", Sources: []string{"d"}})
			ref, sec, ok := v.source("d")
			loc := locatePreviewSource(Node{popoverContent: true}, raw, ref, sec, ok, ns, v.notes)
			if len(loc.hits) != tc.count {
				t.Fatalf("got %+v", loc)
			}
			if tc.count == 1 {
				_, end := utf16Index(raw, tc.want)
				if loc.hits[0].end != end || !strings.HasSuffix(tc.want, loc.hits[0].text) {
					t.Fatalf("wrong cell %+v", loc)
				}
			}
		})
	}
}

func TestOperandEvidence(t *testing.T) {
	for _, tc := range []struct{ query, body, want string }{
		{"报告写明降幅 28.4%。", "降幅 28.4%。", "28.4%"},
		{"范围：计算布线、安装和调试，不含设备", "施工预算，计算布线、安装和调试，不含设备。", "计算布线、安装和调试，不含设备"},
		{"所选施工预算上限：15,000 元", "上限为 15,000 元", "15,000 元"},
		{"6,000 元 + 5,000 元 + 3,000 元 = 14,000 元", "设备 88,000 元，布线 6,000 元，安装 5,000 元，调试 3,000 元。", "6,000 元，安装 5,000 元，调试 3,000"},
		{"原均值 19.67 秒", "-19.67 秒和 −19.67 秒以及 19.6701 秒", ""},
		{"原均值 19.67 秒", "19.67% 或 19.67％", ""},
		{"原均值 19.67 秒", "<!-- note: 19.67 秒 -->", ""},
		{"原均值 19.67 秒", "19.67 元", ""},
		{"原均值 19.67 秒", "-19.67 秒及 −19.67 秒", ""},
		{"19.67", "19.67 % 与 19.67％", ""},
		{"19.67 秒", "变化−19.67 秒", ""},
		{"原均值 −19.67 秒", "-19.67 秒", "-19.67"},
		{"原均值 19.67 秒", "其他均值 19.67 秒", "19.67"},
		{"原均值 19.67 秒", "19.67 秒与 19.670 秒", ""},
		{"19.67 秒", "19.67 秒，19.670 秒", "multiple"},
		{"布线 6,000 元 + 安装 5,000 元 + 调试 3,000 元 = 14,000 元", "设备 88,000 元，布线 6,000 元，安装 5,000 元，调试 3,000 元。", ""},
	} {
		t.Run(tc.query, func(t *testing.T) {
			raw := "# 范围\n\n" + tc.body + "\n"
			sec := workspace.ExtractSections(raw)[0]
			loc := locatePreviewSource(Node{popoverContent: true}, raw, Reference{}, sec, true, []string{tc.query}, nil)
			if tc.want == "multiple" && loc.kind == sourceLocateMultiple {
				return
			}
			if tc.want == "" && loc.kind == sourceLocateSection {
				return
			}
			if loc.kind != sourceLocateUnique || loc.hits[0].text != tc.want {
				t.Fatalf("%q got %+v", tc.body, loc)
			}
		})
	}
}

func TestPopoverEvidenceBoundaries(t *testing.T) {
	column := func(header, value string) string {
		return "| 项目 | " + header + " |\n|---|---|\n| 测试 | " + value + " |"
	}
	repeated := func(a, b, value, unit string) string {
		return "| 项目 | 值（" + unit + "） |\n|---|---|\n| " + a + " | " + value + " |\n| " + b + " | " + value + " |"
	}
	for _, tc := range []struct{ name, body, query, want string }{
		{"numeric row id", "| 方案 | 数量 |\n|---|---|\n| 2024 | 120 |", "2024", ""},
		{"header only", "| Metric | 2024 秒 | 2025 秒 |\n|---|---|---|\n| Cost | 100 | 120 |", "2024 秒", ""},
		{"header year", column("Cost 2024", "100"), "Cost 2024", ""},
		{"data year", column("2024", "2024"), "Baseline;2024", ""},
		{"row id", "| 项目 | 时间（秒） |\n|---|---|\n| 方案 100 | 19.67 |", "原均值 100 秒", ""},
		{"table prose", "整体均值 19.67 秒（不含测试统计）。\n" + column("时间（秒）", "19.67"), "不含测试统计的整体均值 19.67 秒", ""},
		{"table prose exact label", "整体均值 19.67 秒。\n" + column("时间（秒）", "19.67"), "测试;19.67 秒", "multiple"},
		{"year label", column("2024 均值（秒）", "19.67"), "2024 均值（秒）;19.67", ""},
		{"row and text", column("原均值（秒）", "19.67"), "测试;原均值 19.67 秒", "19.67"},
		{"header and text", column("原均值（秒）", "19.67"), "原均值（秒）;耗时 19.67 秒", "19.67"},
		{"metres", "延迟 100 ms", "距离 100 m", ""},
		{"seconds", "需要 100 steps", "耗时 100 s", ""},
		{"people", "费用 100 人民币", "参与 100 人", ""},
		{"months", "周期 120 个月", "数量 120 个", ""},
		{"rate", "带宽 100 MB/s", "大小 100 MB", ""},
		{"elements", "包含 100 元素", "费用 100 元", ""},
		{"unit as quote", "100 ms", "100 m", ""},
		{"percent column", column("降幅（%）", "19.67"), "原均值 19.67 秒", ""},
		{"hundred million", column("营收（亿元）", "150"), "费用 150 元", ""},
		{"dollars", column("报价（美元）", "19.67"), "原均值 19.67 秒", ""},
		{"currency", column("报价", "€100"), "Widget $100", ""},
		{"milliseconds", column("耗时（毫秒）", "19.67"), "原均值 19.67 秒", ""},
		{"mixed table", "| 项目 | 耗时（秒） | 费用（元） |\n|---|---|---|\n| 测试 | 19.67 | 17.78 |", "19.67 秒 − 17.78 秒 = 1.89 秒", ""},
		{"mixed prose", "温度 6,000 ℃，距离 5,000 米，调试 3,000 元", "6,000 元 + 5,000 元 + 3,000 元 = 14,000 元", ""},
		{"parenthesis", column("时间（秒）", "19.67"), "方案 (A) 耗时 19.67 秒", ""},
		{"trailing", "原表 38.200 秒", "值 38.2 秒", "38.200"},
		{"inverse", "原表 38.2 秒", "值 38.20 秒", "38.2"},
		{"rounding", "原表 38.201 秒", "值 38.2 秒", ""},
		{"grouped", "支出 1,234 元", "费用 1234 元", "1,234"},
		{"ungrouped", "支出 1234 元", "费用 1,234 元", "1234"},
		{"partial", "支出 1,234 元", "费用 234 元", ""},
		{"bad grouping", "支出 1,2345 元", "费用 1234 元", ""},
		{"wide percent", "下降 28.4％", "报告降幅 28.4%", "28.4％"},
		{"plain percent", column("值", "28.4"), "28.4%", ""},
		{"signed percent", "下降 -28.4%", "28.4%", ""},
		{"range unicode", "范围 100−200 秒", "变化 −200 秒", ""},
		{"table identifier", column("差额（元）", "PR-421"), "亏损 -421 元", ""},
		{"table year", column("差额（元）", "2024-2025"), "亏损 -2025 元", ""},
		{"range", "范围 100-200 秒", "变化 -200 秒", ""},
		{"table range", column("耗时（秒）", "100-200"), "变化 -200 秒", ""},
		{"identifier", "PR-421 元", "亏损 -421 元", ""},
		{"year range", "2024-2025 元", "差额 -2025 元", ""},
		{"double minus", "命令行 --200 秒", "变化 -200 秒", ""},
		{"date", column("日期", "2025-03-14"), "采购 2025 元", ""},
		{"date slash", column("日期", "2025/03/14"), "采购 2025 元", ""},
		{"version", column("值", "1.2.3"), "1.2", ""},
		{"version prefix", column("值", "v3.14.2"), "3.14", ""},
		{"ip", column("值", "192.168.1.100"), "100", ""},
		{"two tables", column("耗时（秒）", "19.67") + "\n\n" + column("耗时（秒）", "19.67"), "耗时 19.67 秒", "multiple"},
		{"initial", repeated("A", "B", "100", "ms"), "Average 100 ms", "multiple"},
		{"substring", repeated("in", "out", "120", "ms"), "Baseline 120 ms", "multiple"},
		{"suffix", repeated("统计", "回归", "19.67", "秒"), "耗时统计 19.67 秒", "multiple"},
		{"wrong prefix", "计算布线、安装和调试，不含设备", "别章：计算布线、安装和调试，不含设备", ""},
		{"note header", "<!-- note: | 时间（秒） | -->\n|---|---|---|\n| A | 19.67 | z |", "耗时 19.67 秒", ""},
		{"note body", "<!-- note: 开始\n" + column("时间（秒）", "19.67") + "\n-->", "耗时 19.67 秒", ""},
		{"gap", "费用 6,000 元、888 元、5,000 元", "6,000 元 + 5,000 元 = 11,000 元", ""},
		{"partial formula", "费用 6,000 元", "6,000 元 + 5,000 元 = 11,000 元", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := "# 范围\n\n" + tc.body + "\n"
			sec := workspace.ExtractSections(raw)[0]
			loc := locatePreviewSource(Node{popoverContent: true}, raw, Reference{}, sec, true, strings.Split(tc.query, ";"), nil)
			switch tc.want {
			case "":
				if loc.kind == sourceLocateSection {
					return
				}
			case "multiple":
				if loc.kind == sourceLocateMultiple && len(loc.hits) == 2 {
					return
				}
			default:
				if loc.kind == sourceLocateUnique && loc.hits[0].text == tc.want && (!strings.Contains(tc.body, "|") || loc.hits[0].start >= utf16Length(raw[:strings.Index(raw, "\n|---")])) {
					return
				}
			}
			t.Fatalf("want %q, got %+v", tc.want, loc)
		})
	}
}

func TestSummaryAndChecklistKeepLiteralEvidence(t *testing.T) {
	for _, tc := range []struct{ body, query string }{
		{"调试 3,000 元。", "甲方案（14,000 元）在两个预算下均符合上限（结余由 1,000 元增至 3,000 元）。"},
		{"布线 8,000 元。", "甲方案结余从 1,000 元增至 3,000 元；乙方案的剩余额度从 6,000 元增至 8,000 元。"},
	} {
		raw := "# 报价\n\n" + tc.body + "\n"
		sec := workspace.ExtractSections(raw)[0]
		for _, path := range []string{"root/0", "root/trigger/0", "root/content/0"} {
			loc := locatePreviewSource(Node{ID: path, popoverContent: path == "root/content/0"}, raw, Reference{}, sec, true, []string{tc.query}, nil)
			if loc.kind != sourceLocateSection {
				t.Fatalf("%s got %+v", path, loc)
			}
		}
	}
	raw := "# 报价\n\n支出 1,234 元\n"
	_, v, app, _ := locateLoadedCard(t, strings.Replace(raw, "报价", "Data", 1), []string{`root = Col([card])`, `card = Source(["d"], [Text("支出 1234 元")])`})
	t.Cleanup(app.Close)
	for _, extra := range []string{"Data：支出 1,234 元", "支出 1234 元"} {
		if hits := v.locateNode(Node{ID: "root/content/0", Sources: []string{"d"}}, extra).hits; len(hits) > 0 {
			t.Fatalf("checklist matched %+v", hits)
		}
	}
}

func TestPopoverScopedSectionEvidence(t *testing.T) {
	raw := "# Q1\n\n| 项目 | 数值 |\n|---|---|\n| 成本 | 1234 |\n\n# Q2\n\n| 项目 | 数值 |\n|---|---|\n| 成本 | 1234 |\n"
	sections := workspace.ExtractSections(raw)
	loc := locatePreviewSource(Node{popoverContent: true}, raw, Reference{}, sections[1], true, []string{"1,234"}, nil)
	if loc.kind != sourceLocateUnique || loc.hits[0].start < sections[1].Start {
		t.Fatalf("wrong section %+v", loc)
	}
	live := []liveSource{{section: sections[0]}, {section: sections[1]}}
	if hits := locateNeedles(raw, live, []string{"1234"}, nil, nil, true); len(hits) != 2 {
		t.Fatalf("lost candidates %+v", hits)
	}
	for _, text := range []string{"# 1234 元\n\n其他\n", "1234 元\n=======\n\n其他\n", "## 费用\n\n<!-- note: 1234 元 -->\n"} {
		sec := workspace.ExtractSections(text)[0]
		if got := locatePreviewSource(Node{popoverContent: true}, text, Reference{}, sec, true, []string{"成本 1234 元"}, nil); got.kind != sourceLocateSection {
			t.Fatalf("matched heading or note: %+v", got)
		}
	}
}
