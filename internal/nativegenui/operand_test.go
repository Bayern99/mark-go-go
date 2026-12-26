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
		{"row", `Text("文件路由与别名"),Text("17.78")`, "17.78", 1},
		{"column", `Row([Caption("其他任务"), Caption("原均值（秒）"), Spacer(), Text("17.78")])`, "其他任务 | 17.78", 1},
		{"both", `Text("其他任务"),Text("优化后均值（秒）"),Text("17.78")`, "其他任务 | 17.78 | 17.78", 1},
		{"ambiguous", `Text("优化后均值（秒）"), Text("17.78")`, "", 2},
		{"missing", `Text("原均值（秒）"),Text("99.99")`, "", 0},
		{"float", `Table(["Task","Time"],[["文件路由与别名",38.2]])`, "38.20", 1},
		{"formula", `Caption("文件路由与别名 · 衍生计算"),Text("原均值 38.20 秒 − 优化后均值 17.78 秒 = 缩短 20.42 秒")`, "38.20 | 17.78", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, app, loc := locateLoadedCard(t, raw, []string{`root = Col([card])`, `card = Source(["d"], [` + tc.children + `])`})
			t.Cleanup(app.Close)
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
		{"布线 6,000 元 + 安装 5,000 元 + 调试 3,000 元 = 14,000 元", "设备 88,000 元，布线 6,000 元，安装 5,000 元，调试 3,000 元。", "6,000 元，安装 5,000 元，调试 3,000"},
		{"原均值 19.67 秒", "-19.67 秒和 −19.67 秒以及 19.6701 秒", ""},
		{"原均值 19.67 秒", "19.67% 或 19.67％", ""},
		{"原均值 19.67 秒", "<!-- note: 19.67 秒 -->", ""},
		{"原均值 19.67 秒", "19.67 元", ""},
		{"原均值 19.67 秒", "-19.67 秒及 −19.67 秒", ""},
		{"19.67", "19.67 % 与 19.67％", ""},
		{"19.67 秒", "变化−19.67 秒", ""},
		{"原均值 −19.67 秒", "-19.67 秒", "-19.67"},
		{"原均值 19.67 秒", "其他均值 19.67 秒", "19.67"},
		{"原均值 19.67 秒", "19.67 秒与 19.670 秒", "multiple"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			raw := "# 范围\n\n" + tc.body + "\n"
			sec := workspace.ExtractSections(raw)[0]
			loc := locateSource(raw, Reference{}, sec, true, []string{tc.query}, nil)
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
