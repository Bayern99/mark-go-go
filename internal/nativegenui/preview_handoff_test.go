package nativegenui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

const a2Document = "# 生成与阅读质量优化\n\n## 测量方法\n\n固定三项任务，每题优化前后各跑两次，原文与请求相同。计时从 run.start 到 run.end，包括 ACP 配置、模型和工具往返、校验与原子提交。计时在读者后续阅读操作之前结束。此轮同时改动多项功能。\n\n## 分项耗时\n\n| 任务 | 原均值（秒） | 优化后均值（秒） |\n| --- | ---: | ---: |\n| 测试统计 | 19.67 | 17.78 |\n| 文件路由与别名 | 34.16 | 20.46 |\n| 官方文档与实现差异 | 38.20 | 27.64 |\n\n## 汇总\n\n每组六次的平均生成耗时从 30.68 秒降到 21.96 秒，降幅 28.4%。本轮没有组织真人阅读速度实验。\n"

var a2Sources = map[string]genui.StatementSource{
	"summary": {Heading: "汇总", Occurrence: 1},
	"method":  {Heading: "测量方法", Occurrence: 1},
	"parts":   {Heading: "分项耗时", Occurrence: 1},
}

var a2Statements = []string{
	`root = Col([lead, switcher, detail])`,
	`lead = Source(["summary","method"], [Text("平均生成耗时从 30.68 秒降至 21.96 秒。计时到提交结束。")])`,
	`$unit = "pct"`,
	`switcher = Source(["summary"], [SegmentedControl($unit, [{value:"pct",label:"降幅"},{value:"sec",label:"节省秒数"}]), Text($unit == "pct" ? @Format(@Percent(30.68 - 21.96, 30.68), "percent", 1) : @Format(30.68 - 21.96, "number", 2) + " 秒")])`,
	`detail = Source(["parts"], [Table(["任务",$unit == "pct" ? "降幅" : "节省秒数"], @Each([{name:"测试统计",a:19.67,b:17.78},{name:"文件路由与别名",a:34.16,b:20.46},{name:"官方文档与实现差异",a:38.20,b:27.64}], "r", [r.name,$unit == "pct" ? @Format(@Percent(r.a - r.b,r.a), "percent", 1) : @Format(r.a - r.b, "number", 2) + " 秒"]))])`,
}

const b2Document = "# 排练厅改造\n\n## 甲方案\n\n设备 88,000 元，布线 6,000 元，安装 5,000 元，调试 3,000 元。已含相位校准。\n\n## 乙方案\n\n设备 95,000 元，布线与安装合计 9,000 元，调试费用另计，未列金额。调试项目含相位校准。\n\n## 丙方案\n\n设备 80,000 元，布线 8,000 元，安装 4,000 元，调试 4,000 元。已含相位校准。\n\n## 范围\n\n施工预算上限为 15,000 元，计算布线、安装和调试，不含设备。另有待讨论的 17,000 元预算方案。\n"

var b2Sources = map[string]genui.StatementSource{
	"jia":   {Heading: "甲方案", Occurrence: 1},
	"yi":    {Heading: "乙方案", Occurrence: 1},
	"bing":  {Heading: "丙方案", Occurrence: 1},
	"scope": {Heading: "范围", Occurrence: 1},
}

var b2Statements = []string{
	`root = Col([summary, controls, vendor_jia, vendor_yi, vendor_bing, notes])`,
	`$budget = "15000"`,
	`summary = Source(["scope"], [Text($budget == "17000" ? "17,000 元内可确认符合的是甲和丙。乙缺调试价，仍待核。" : "15,000 元内可确认符合的是甲。乙缺调试价，丙超出 1,000 元。")])`,
	`controls = Source(["scope"], [SegmentedControl($budget, [{value:"15000",label:"15,000 元"},{value:"17000",label:"17,000 元"}])])`,
	`vendor_jia = Source(["jia"], [Card([Title("甲方案", "sm"), Text("施工合计 14,000 元（布线 6,000 + 安装 5,000 + 调试 3,000）"), Badge("甲：符合", "success")])])`,
	`vendor_yi = Source(["yi"], [Card([Title("乙方案", "sm"), Text("已知布线与安装 9,000 元；调试费用另计，未列金额"), Badge("乙：待核", "warning")])])`,
	`vendor_bing = Source(["bing"], [Card([Title("丙方案", "sm"), Text("施工合计 16,000 元（布线 8,000 + 安装 4,000 + 调试 4,000）"), Badge($budget == "17000" ? "丙：符合" : "丙：超出 1,000 元", $budget == "17000" ? "success" : "danger")])])`,
	`notes = Source(["scope"], [Card([Title("核算边界", "sm"), Text("仅计布线、安装与调试，剔除设备购置费；未知金额不按零计。")])])`,
}

func candidateJSON(t *testing.T, rawDoc string, sources map[string]genui.StatementSource, statements []string) string {
	t.Helper()
	sections := workspace.ExtractSections(rawDoc)
	byHeading := map[headingKey]string{}
	for _, sec := range sections {
		byHeading[headingKey{name: workspace.NormalizeHeadingText(sec.Heading), occurrence: sec.Occurrence}] = sec.Hash
	}
	wireSources := map[string]map[string]any{}
	for id, src := range sources {
		occ := max(1, src.Occurrence)
		entry := map[string]any{"heading": src.Heading, "occurrence": occ}
		if hash := byHeading[headingKey{name: workspace.NormalizeHeadingText(src.Heading), occurrence: occ}]; hash != "" {
			entry["hash"] = hash
		}
		wireSources[id] = entry
	}
	payload := map[string]any{
		"version":  3,
		"language": genui.StatementLanguage,
		"sources":  wireSources,
		"a2ui": []map[string]any{{
			"version": "1.0",
			"createSurface": map[string]any{
				"surfaceId":  "view",
				"catalogId":  genui.StatementCatalogID,
				"components": statements,
			},
		}},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func partialCandidateBytes(t *testing.T, sources map[string]genui.StatementSource, statements []string, openTail string) []byte {
	t.Helper()
	srcBytes, err := json.Marshal(sources)
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, stmt := range statements {
		encoded, err := json.Marshal(stmt)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, string(encoded))
	}
	body := `{"sources":` + string(srcBytes) + `,"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":[` + strings.Join(parts, ",")
	if openTail != "" {
		if len(parts) > 0 {
			body += ","
		}
		body += openTail
	}
	return []byte(body)
}

func TestPreviewHandoffA2PreservesSelectionDetailFocusAndMilestonesAcrossBothCommitOrders(t *testing.T) {
	for _, order := range []string{"file_then_callback", "callback_then_file"} {
		t.Run(order, func(t *testing.T) {
			traceRoot := t.TempDir()
			base := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
			elapsed := time.Duration(0)
			tracer, err := genui.NewUITracer(traceRoot, func() time.Time { return base.Add(elapsed) })
			if err != nil {
				t.Fatal(err)
			}
			run, err := tracer.StartRun("doc", "a2-"+order, "a2", base)
			if err != nil {
				t.Fatal(err)
			}
			if err := run.Record(genui.UIEvent{Event: "request"}); err != nil {
				t.Fatal(err)
			}

			v := &documentView{loaded: true}
			v.index(a2Document)
			p := &panel{
				win:   testWindow(),
				views: map[string]*documentView{"doc": v},
				observeGenUI: func(docID string, ev genui.UIEvent) {
					if err := tracer.Record(docID, ev); err != nil {
						t.Fatalf("recording UI event %+v: %v", ev, err)
					}
				},
			}
			doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
			app := ui.NewTester(func() {
				p.drawReader(v, doc, a2Document, v.run.active())
			}, 760, 680)
			app.Frame()

			v.run.start(func() {})
			v.lastIDs = nil
			v.answerRecorded = false
			v.committedInRun = false
			v.awaitingCommit = false

			elapsed = 120 * time.Millisecond
			_ = run.Record(genui.UIEvent{Event: "file"})
			_ = run.Record(genui.UIEvent{Event: "chunk"})
			elapsed = 160 * time.Millisecond
			firstChunk := partialCandidateBytes(t, a2Sources, a2Statements[:4], `"detail = Source([\"parts\"],`)
			firstPreview := genui.ReadStatementPreview(firstChunk)
			v.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Text: "Writing the view", Preview: &firstPreview})
			app.Frame()
			app.Frame()

			if !app.HasText("平均生成耗时从 30.68 秒降至 21.96 秒。计时到提交结束。") || !app.HasText("28.4%") {
				t.Fatalf("preview before table lacked first verifiable answer: %v", app.Texts())
			}

			elapsed = 280 * time.Millisecond
			if err := app.Click("节省秒数"); err != nil {
				t.Fatalf("selecting 节省秒数 in preview: %v", err)
			}
			app.Frame()
			app.Frame()

			assertA2Seconds := func(step string, requireTable bool) {
				t.Helper()
				if !app.HasText("8.72 秒") || app.HasText("28.4%") {
					t.Fatalf("%s: expected 8.72 秒 instead of 28.4%%, got texts: %v", step, app.Texts())
				}
				seg, ok := app.AccessByRole(ui.RoleRadio, "节省秒数")
				if !ok {
					seg, ok = app.AccessNamed("节省秒数")
				}
				if !ok || !seg.Checked {
					t.Fatalf("%s: 节省秒数 lost checked state: %+v (ok=%v)", step, seg, ok)
				}
				if !app.Focused("节省秒数") {
					t.Fatalf("%s: 节省秒数 lost keyboard focus", step)
				}
				if requireTable {
					for _, cell := range []string{"测试统计", "1.89 秒", "文件路由与别名", "13.7 秒", "官方文档与实现差异", "10.56 秒"} {
						if !app.HasText(cell) {
							t.Fatalf("%s: missing table cell %q in %v", step, cell, app.Texts())
						}
					}
				}
			}

			assertA2Seconds("during preview after user choice", false)

			elapsed = 410 * time.Millisecond
			_ = run.Record(genui.UIEvent{Event: "chunk"})
			fullChunk := partialCandidateBytes(t, a2Sources, a2Statements, "")
			fullChunk = append(fullChunk, []byte(`]}}]}`)...)
			fullPreview := genui.ReadStatementPreview(fullChunk)
			v.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Text: "Writing the view", Preview: &fullPreview})
			app.Frame()
			app.Frame()
			assertA2Seconds("after detail statement appended in preview", true)

			elapsed = 550 * time.Millisecond
			committed := genui.ViewEvent{
				ID:     "doc",
				Exists: true,
				Text:   candidateJSON(t, a2Document, a2Sources, a2Statements),
			}
			if order == "file_then_callback" {
				p.updated(committed)
				app.Frame()
				app.Frame()
				assertA2Seconds("after file commit before completion callback", true)
				v.finished(nil)
				app.Frame()
				app.Frame()
				assertA2Seconds("after completion callback following file commit", true)
			} else {
				v.finished(nil)
				app.Frame()
				app.Frame()
				assertA2Seconds("after completion callback before file commit", true)
				p.updated(committed)
				app.Frame()
				app.Frame()
				assertA2Seconds("after file commit following completion callback", true)
			}

			elapsed = 820 * time.Millisecond
			if err := app.Click("降幅"); err != nil {
				t.Fatalf("switching back to 降幅 after commit: %v", err)
			}
			app.Frame()
			app.Frame()
			if !app.HasText("28.4%") || app.HasText("8.72 秒") {
				t.Fatalf("post-commit switch back to 降幅 failed: %v", app.Texts())
			}

			rawTrace, err := os.ReadFile(filepath.Join(traceRoot, "runs", "a2-"+order, "ui.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			var events []string
			for _, line := range strings.Split(strings.TrimSpace(string(rawTrace)), "\n") {
				var rec genui.UITraceRecord
				if err := json.Unmarshal([]byte(line), &rec); err != nil {
					t.Fatal(err)
				}
				events = append(events, rec.Event+":"+rec.Verdict)
			}
			want := []string{"request:", "file:", "chunk:", "answer:preview", "action:preview", "chunk:", "commit:ok", "retained:retained", "action:committed"}
			if !slices.Equal(events, want) {
				t.Fatalf("UI trace milestones = %v, want %v", events, want)
			}
		})
	}
}

func TestPreviewHandoffB2PreservesBudgetScrollAndRecomputesOnRevert(t *testing.T) {
	v := &documentView{loaded: true}
	v.index(b2Document)
	var recorded []string
	p := &panel{
		win:   testWindow(),
		views: map[string]*documentView{"b2": v},
		observeGenUI: func(_ string, ev genui.UIEvent) {
			recorded = append(recorded, ev.Event+":"+ev.Verdict)
		},
	}
	doc := workspace.DocumentInfo{ID: "b2", Name: "b2.md", Path: "/tmp/b2.md"}
	app := ui.NewTester(func() {
		p.drawReader(v, doc, b2Document, v.run.active())
	}, 640, 320)
	app.Frame()

	v.run.start(func() {})
	v.lastIDs = nil
	midChunk := partialCandidateBytes(t, b2Sources, b2Statements[:7], `"notes = Source([\"scope\"],`)
	midPreview := genui.ReadStatementPreview(midChunk)
	v.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Text: "Writing the view", Preview: &midPreview})
	app.Frame()
	app.Frame()

	if !app.HasText("甲：符合") || !app.HasText("乙：待核") || !app.HasText("丙：超出 1,000 元") {
		t.Fatalf("initial 15,000 budget judgements wrong: %v", app.Texts())
	}

	if err := app.Click("17,000 元"); err != nil {
		t.Fatalf("switching budget to 17,000 元 in preview: %v", err)
	}
	app.Frame()
	app.Frame()
	if !app.HasText("丙：符合") || !app.HasText("乙：待核") || app.HasText("丙：超出 1,000 元") {
		t.Fatalf("switching to 17,000 元 in preview did not update 丙 while keeping 乙 pending: %v", app.Texts())
	}

	v.reader().scrollState().ScrollTo(0, 120)
	app.Frame()
	app.Frame()
	scrolledY := v.reader().scrollState().Y()
	if scrolledY <= 0 {
		t.Fatalf("expected non-zero scroll in preview, got %v", scrolledY)
	}

	p.updated(genui.ViewEvent{
		ID:     "b2",
		Exists: true,
		Text:   candidateJSON(t, b2Document, b2Sources, b2Statements),
	})
	v.finished(nil)
	app.Frame()
	app.Frame()

	if !app.HasText("丙：符合") || !app.HasText("乙：待核") || !app.HasText("核算边界") {
		t.Fatalf("committed handoff lost 17,000 元 budget state or appended notes: %v", app.Texts())
	}
	if gotY := v.reader().scrollState().Y(); gotY != scrolledY {
		t.Fatalf("committed handoff reset scroll Y from %v to %v", scrolledY, gotY)
	}

	v.reader().scrollState().ScrollTo(0, 0)
	app.Frame()
	app.Frame()
	if err := app.Click("15,000 元"); err != nil {
		t.Fatalf("reverting budget to 15,000 元 after commit: %v", err)
	}
	app.Frame()
	app.Frame()
	if !app.HasText("丙：超出 1,000 元") || app.HasText("丙：符合") || !app.HasText("15,000 元内可确认符合的是甲。乙缺调试价，丙超出 1,000 元。") {
		t.Fatalf("post-commit revert to 15,000 元 did not recompute 丙 difference: %v", app.Texts())
	}
	wantEvents := []string{"answer:preview", "action:preview", "commit:ok", "retained:retained", "action:committed"}
	if !slices.Equal(recorded, wantEvents) {
		t.Fatalf("B2 UI events = %v, want %v", recorded, wantEvents)
	}
}

func TestPreviewHandoffRetainsValidStateUpdatesUntouchedDefaultsAndWithdrawsInvalidatedConclusions(t *testing.T) {
	v := &documentView{loaded: true}
	v.index(a2Document)
	var recorded []string
	p := &panel{
		win:   testWindow(),
		views: map[string]*documentView{"doc": v},
		observeGenUI: func(_ string, ev genui.UIEvent) {
			recorded = append(recorded, ev.Event+":"+ev.Verdict)
		},
	}
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	app := ui.NewTester(func() {
		p.drawReader(v, doc, a2Document, v.run.active())
	}, 760, 760)
	app.Frame()

	previewStmts := []string{
		`root = Col([unitBox, tierBox, capBox, defaultBox, tempBox])`,
		`$unit = "pct"`,
		`$tier = "standard"`,
		`$cap = 15`,
		`$untouchedLabel = "草稿口径"`,
		`$tempFilter = "off"`,
		`unitBox = Card([SegmentedControl($unit, [{value:"pct",label:"降幅"},{value:"sec",label:"节省秒数"}]), Text($unit == "sec" ? "保留有效秒数视图" : "默认百分比视图")])`,
		`tierBox = Card([SegmentedControl($tier, [{value:"standard",label:"常规口径"},{value:"legacy",label:"旧临时口径"}]), Text($tier == "legacy" ? "旧临时口径推导结论" : "常规口径结论")])`,
		`capBox = Card([Slider($cap, 10, 30, 5, "阈值", "秒"), Text("阈值结论 " + $cap)])`,
		`defaultBox = Card([Text("基线标签：" + $untouchedLabel)])`,
		`tempBox = Card([SegmentedControl($tempFilter, [{value:"off",label:"全部"},{value:"only_fast",label:"仅快项"}]), Text($tempFilter == "only_fast" ? "仅快项临时结论" : "全部项")])`,
	}

	v.run.start(func() {})
	preview := genui.StatementPreview{Sources: a2Sources, Statements: previewStmts}
	v.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Preview: &preview})
	app.Frame()
	app.Frame()

	for _, label := range []string{"节省秒数", "旧临时口径", "仅快项"} {
		if err := app.Click(label); err != nil {
			t.Fatalf("clicking %s in preview: %v", label, err)
		}
		app.Frame()
	}
	slider, ok := app.AccessNamed("阈值")
	if !ok {
		t.Fatal("missing 阈值 slider in preview")
	}
	box := slider.Bounds
	app.Press(ui.Point{X: box.X + box.W*0.25, Y: box.Y + box.H/2}, 0)
	app.MoveTo(ui.Point{X: box.X + box.W*0.95, Y: box.Y + box.H/2})
	app.Release(ui.Point{X: box.X + box.W*0.95, Y: box.Y + box.H/2})
	app.Frame()
	app.Frame()

	if !app.HasText("保留有效秒数视图") || !app.HasText("旧临时口径推导结论") || !app.HasText("阈值结论 30") || !app.HasText("仅快项临时结论") {
		t.Fatalf("preview edits did not render expected conclusions: %v", app.Texts())
	}

	committedStmts := []string{
		`root = Col([unitBox, tierBox, capBox, defaultBox])`,
		`$unit = "pct"`,
		`$tier = "standard"`,
		`$cap = 15`,
		`$untouchedLabel = "正式审定口径"`,
		`unitBox = Card([SegmentedControl($unit, [{value:"pct",label:"降幅"},{value:"sec",label:"节省秒数"}]), Text($unit == "sec" ? "保留有效秒数视图" : "默认百分比视图")])`,
		`tierBox = Card([SegmentedControl($tier, [{value:"standard",label:"常规口径"},{value:"strict",label:"严格口径"}]), Text($tier == "strict" ? "严格口径结论" : "常规口径结论")])`,
		`capBox = Card([Slider($cap, 10, 20, 5, "阈值", "秒"), Text("阈值结论 " + $cap)])`,
		`defaultBox = Card([Text("基线标签：" + $untouchedLabel)])`,
	}

	p.updated(genui.ViewEvent{
		ID:     "doc",
		Exists: true,
		Text:   candidateJSON(t, a2Document, a2Sources, committedStmts),
	})
	v.finished(nil)
	app.Frame()
	app.Frame()

	if !app.HasText("保留有效秒数视图") {
		t.Fatalf("valid user choice ($unit=sec) was lost on commit: %v", app.Texts())
	}
	if !app.HasText("基线标签：正式审定口径") {
		t.Fatalf("untouched default ($untouchedLabel) did not update on commit: %v", app.Texts())
	}
	for _, withdrawn := range []string{"旧临时口径推导结论", "阈值结论 30", "仅快项临时结论", "never defined"} {
		if app.HasText(withdrawn) {
			t.Fatalf("invalidated conclusion %q was not withdrawn: %v", withdrawn, app.Texts())
		}
	}
	if !app.HasText("常规口径结论") || !app.HasText("阈值结论 15") {
		t.Fatalf("invalidated controls did not reset to valid defaults: %v", app.Texts())
	}
	if afterSlider, ok := app.AccessNamed("阈值"); !ok || afterSlider.Now != 15 {
		t.Fatalf("reset slider Now = %v (ok=%v), want 15", afterSlider.Now, ok)
	}

	joined := strings.Join(app.Texts(), "\n")
	if strings.Contains(joined, "$") || strings.Contains(joined, "root/") {
		t.Fatalf("invalidation notice exposed an internal name or path:\n%s", joined)
	}
	if strings.Contains(joined, "已重置") || strings.Contains(joined, "已移除") || strings.Contains(joined, "临时状态") {
		t.Fatalf("invalidation notice still used the old wording:\n%s", joined)
	}
	choiceNotice := "This choice was reset because the view changed."
	rangeNotice := "Reset “阈值” to fit the new range."
	if !app.HasText(choiceNotice) || !app.HasText(rangeNotice) {
		t.Fatalf("missing nearby English reset notices in:\n%s", joined)
	}
	if app.HasText("only_fast") || app.HasText("tempFilter") || app.HasText("This value was reset") {
		t.Fatalf("removed preview state still showed a reader notice: %v", app.Texts())
	}
	texts := app.Texts()
	choiceAt, rangeAt, tierAt, capAt, afterCap := -1, -1, -1, -1, -1
	for i, text := range texts {
		switch {
		case text == "严格口径" && tierAt < 0:
			tierAt = i
		case text == choiceNotice && choiceAt < 0:
			choiceAt = i
		case text == "阈值" && capAt < 0:
			capAt = i
		case text == rangeNotice && rangeAt < 0:
			rangeAt = i
		case strings.Contains(text, "基线标签：正式审定口径") && afterCap < 0:
			afterCap = i
		}
	}
	if tierAt < 0 || choiceAt < 0 || capAt < 0 || rangeAt < 0 || afterCap < 0 || !(tierAt < choiceAt && choiceAt < capAt && capAt < rangeAt && rangeAt < afterCap) {
		t.Fatalf("reset notices were not next to their controls: tier=%d choice=%d cap=%d range=%d after=%d texts=%v", tierAt, choiceAt, capAt, rangeAt, afterCap, texts)
	}
	if !slices.Contains(recorded, "retained:partial") {
		t.Fatalf("expected retained:partial in UI events, got %v", recorded)
	}

	if err := app.Click("严格口径"); err != nil {
		t.Fatalf("clicking new valid option 严格口径 after reset: %v", err)
	}
	app.Frame()
	app.Frame()
	if !app.HasText("严格口径结论") || app.HasText(choiceNotice) {
		t.Fatalf("selecting new valid option did not clear option invalidation notice: %v", app.Texts())
	}
	if !app.HasText(rangeNotice) {
		t.Fatalf("changing another control cleared the slider reset notice: %v", app.Texts())
	}
}

func TestPreviewHandoffCancelAndFailureRestoreCommittedStateAndScroll(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		verdict string
	}{
		{name: "cancelled", err: context.Canceled, verdict: "cancelled"},
		{name: "failed", err: errors.New("candidate validation failed"), verdict: "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &documentView{loaded: true}
			v.index(b2Document)
			var recorded []string
			p := &panel{
				win:   testWindow(),
				views: map[string]*documentView{"b2": v},
				observeGenUI: func(_ string, ev genui.UIEvent) {
					recorded = append(recorded, ev.Event+":"+ev.Verdict)
				},
			}
			doc := workspace.DocumentInfo{ID: "b2", Name: "b2.md", Path: "/tmp/b2.md"}
			p.updated(genui.ViewEvent{
				ID:     "b2",
				Exists: true,
				Text:   candidateJSON(t, b2Document, b2Sources, b2Statements),
			})
			app := ui.NewTester(func() {
				p.drawReader(v, doc, b2Document, v.run.active())
			}, 640, 320)
			app.Frame()
			app.Frame()

			if err := app.Click("17,000 元"); err != nil {
				t.Fatal(err)
			}
			v.reading.scrollState().ScrollTo(0, 96)
			app.Frame()
			app.Frame()
			wantScroll := v.reading.scrollState().Y()
			if wantScroll <= 0 || !app.HasText("丙：符合") {
				t.Fatalf("pre-run committed state not established: scroll=%v texts=%v", wantScroll, app.Texts())
			}

			v.run.start(func() {})
			v.lastIDs = nil
			provisional := genui.StatementPreview{
				Sources: a2Sources,
				Statements: []string{
					`root = Col([SegmentedControl($unit, [{value:"pct",label:"降幅"},{value:"sec",label:"节省秒数"}]), Text("临时生成草稿 " + $unit)])`,
					`$unit = "pct"`,
				},
			}
			v.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Preview: &provisional})
			app.Frame()
			app.Frame()
			if err := app.Click("节省秒数"); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			if !app.HasText("临时生成草稿 sec") {
				t.Fatalf("provisional preview did not respond before %s: %v", tc.name, app.Texts())
			}

			v.finished(tc.err)
			app.Frame()
			app.Frame()

			if app.HasText("临时生成草稿 sec") || !app.HasText("丙：符合") || app.HasText("丙：超出 1,000 元") {
				t.Fatalf("%s did not restore committed 17,000 元 reader state: %v", tc.name, app.Texts())
			}
			if gotScroll := v.reading.scrollState().Y(); gotScroll != wantScroll {
				t.Fatalf("%s restored scroll Y = %v, want %v", tc.name, gotScroll, wantScroll)
			}
			if !slices.Contains(recorded, "abandon:"+tc.verdict) {
				t.Fatalf("%s did not emit abandon:%s in %v", tc.name, tc.verdict, recorded)
			}
		})
	}
}

func TestPreviewHandoffIsolatesDocumentsAndStaleRunIDs(t *testing.T) {
	vA := &documentView{loaded: true}
	vA.index(a2Document)
	vB := &documentView{loaded: true}
	vB.index(b2Document)
	activeDoc := workspace.DocumentInfo{ID: "doc-a", Name: "a2.md", Path: "/tmp/a2.md"}
	p := &panel{
		win: nativeui.SceneWindow(workspace.WorkspaceSnapshot{
			ActiveID:  "doc-a",
			Documents: []workspace.DocumentInfo{activeDoc, {ID: "doc-b", Name: "b2.md", Path: "/tmp/b2.md"}},
		}, workspace.NavSnapshot{}, nil, a2Document, portrait.DefaultSpace, false),
		views: map[string]*documentView{"doc-a": vA, "doc-b": vB},
	}

	vA.run.start(func() {})
	staleRunID := vA.run.currentID()
	aPreview := genui.StatementPreview{Sources: a2Sources, Statements: a2Statements[:4]}
	vA.progressed(genui.GenerateProgress{Preview: &aPreview})

	appA := ui.NewTester(func() {
		p.drawReader(vA, activeDoc, a2Document, vA.run.active())
	}, 760, 640)
	appA.Frame()
	appA.Frame()
	if err := appA.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	appA.Frame()

	vB.run.start(func() {})
	bPreview := genui.StatementPreview{Sources: b2Sources, Statements: b2Statements[:7]}
	vB.progressed(genui.GenerateProgress{Preview: &bPreview})
	docB := workspace.DocumentInfo{ID: "doc-b", Name: "b2.md", Path: "/tmp/b2.md"}
	appB := ui.NewTester(func() {
		p.drawReader(vB, docB, b2Document, vB.run.active())
	}, 760, 640)
	appB.Frame()
	appB.Frame()
	if err := appB.Click("17,000 元"); err != nil {
		t.Fatal(err)
	}
	appB.Frame()

	vB.finished(context.Canceled)
	appB.Frame()
	appA.Frame()
	if !appA.HasText("8.72 秒") {
		t.Fatalf("cancelling doc-b polluted doc-a preview state: %v", appA.Texts())
	}

	p.updated(genui.ViewEvent{ID: "doc-a", Exists: true, Text: candidateJSON(t, a2Document, a2Sources, a2Statements)})
	vA.finished(nil)
	appA.Frame()
	appA.Frame()
	if vA.run.is(staleRunID) {
		t.Fatal("completed run still matched stale runID")
	}

	done := make(chan error, 1)
	uiq := queuePanelUI(p)
	p.launchGeneration = func(context.Context, string, genui.GenerateRequest, func(genui.GenerateProgress) error) <-chan error {
		return done
	}
	p.generate(vA, nil, "")
	currentRunID := vA.run.currentID()
	if !vA.run.active() || vA.run.is(staleRunID) || !vA.run.is(currentRunID) {
		t.Fatalf("generate did not start a new run: active=%v stale=%d current=%d", vA.run.active(), staleRunID, currentRunID)
	}
	if p.views["doc-a"] == vA && vA.run.is(staleRunID) {
		vA.finished(errors.New("stale failure from previous run"))
	}
	appA.Frame()
	if vA.run.failed() || !vA.run.active() || !appA.HasText("8.72 秒") {
		t.Fatalf("stale run callback corrupted active view: failed=%v active=%v texts=%v", vA.run.failed(), vA.run.active(), appA.Texts())
	}
	finishQueuedGeneration(t, uiq, done, vA)
}

func TestPreviewHandoffUndoRestoresPristinePreviousViewAndClosedPanelReopensAtDefaults(t *testing.T) {
	v := &documentView{loaded: true}
	v.index(b2Document)
	panelOpen := true
	var recorded []string
	p := &panel{
		win:   testWindow(),
		views: map[string]*documentView{"b2": v},
		isGenUIOpen: func(id string) bool {
			return id == "b2" && panelOpen
		},
		observeGenUI: func(_ string, ev genui.UIEvent) {
			recorded = append(recorded, ev.Event+":"+ev.Verdict)
		},
	}
	doc := workspace.DocumentInfo{ID: "b2", Name: "b2.md", Path: "/tmp/b2.md"}
	app := ui.NewTester(func() {
		_ = v.revision().Get()
		p.drawReader(v, doc, b2Document, v.busy(doc))
	}, 640, 480)

	v1Text := candidateJSON(t, a2Document, a2Sources, a2Statements)
	p.updated(genui.ViewEvent{ID: "b2", Exists: true, Text: v1Text})
	app.Frame()
	app.Frame()
	if err := app.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	app.Frame()

	v.run.start(func() {})
	bPreview := genui.StatementPreview{Sources: b2Sources, Statements: b2Statements[:7]}
	v.progressed(genui.GenerateProgress{Preview: &bPreview})
	app.Frame()
	app.Frame()
	if err := app.Click("17,000 元"); err != nil {
		t.Fatal(err)
	}
	v.reading.scrollState().ScrollTo(0, 110)
	app.Frame()
	app.Frame()

	panelOpen = false
	v.focusRequest = true
	v.setOptions(true)
	v.closePanel()
	p.observeUI("b2", genui.UIEvent{Event: "abandon", Verdict: "closed"})
	if !v.panelClosed || v.focusRequest || v.options {
		t.Fatalf("closing panel left focus or popover state active: closed=%v focus=%v options=%v", v.panelClosed, v.focusRequest, v.options)
	}

	latePreview := genui.StatementPreview{Sources: b2Sources, Statements: b2Statements}
	v.progressed(genui.GenerateProgress{Preview: &latePreview})
	if v.preview != nil {
		t.Fatal("background progress mounted preview while panel was closed")
	}

	v2Text := candidateJSON(t, b2Document, b2Sources, b2Statements)
	p.updated(genui.ViewEvent{ID: "b2", Exists: true, CanUndo: true, Text: v2Text})
	v.finished(nil)
	if !v.panelClosed {
		t.Fatal("background commit silently reopened closed GenUI panel")
	}
	if !slices.Contains(recorded, "commit:closed") {
		t.Fatalf("expected commit:closed while panel closed, got %v", recorded)
	}

	panelOpen = true
	v.panelClosed = false
	v.bump()
	app.Frame()
	app.Frame()

	if !app.HasText("丙：超出 1,000 元") || app.HasText("丙：符合") {
		t.Fatalf("reopened panel retained provisional closed-panel choice instead of default 15,000 元: %v", app.Texts())
	}
	if gotY := v.reading.scrollState().Y(); gotY != 0 {
		t.Fatalf("reopened panel scroll Y = %v, want 0", gotY)
	}

	if err := app.Click("17,000 元"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("丙：符合") {
		t.Fatal("reopened panel could not switch to 17,000 元")
	}

	v.snapshot.CanUndo = true
	p.undoView = func(context.Context, string) error {
		p.updated(genui.ViewEvent{ID: "b2", Exists: true, Text: v1Text})
		return nil
	}
	app.Frame()
	if err := app.Click("GenUI options"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if err := app.Click("Restore previous view"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if !app.HasText("28.4%") || app.HasText("8.72 秒") {
		t.Fatalf("restoring previous view did not return to V1 pristine default 28.4%%: %v", app.Texts())
	}
}

func TestPreviewHandoffCallbackThenFileCoversClosedOneShotAndAwaitingCommitActions(t *testing.T) {
	vClosed := &documentView{loaded: true, panelClosed: true}
	vClosed.index(b2Document)
	var closedRecorded []string
	pClosed := &panel{
		win:         testWindow(),
		views:       map[string]*documentView{"b2": vClosed},
		isGenUIOpen: func(string) bool { return false },
		observeGenUI: func(_ string, ev genui.UIEvent) {
			closedRecorded = append(closedRecorded, ev.Event+":"+ev.Verdict)
		},
	}
	vClosed.bindPanel(pClosed, "b2")
	vClosed.run.start(func() {})
	vClosed.finished(nil)
	pClosed.updated(genui.ViewEvent{
		ID:     "b2",
		Exists: true,
		Text:   candidateJSON(t, b2Document, b2Sources, b2Statements),
	})
	if !slices.Equal(closedRecorded, []string{"commit:closed"}) {
		t.Fatalf("closed-panel callback_then_file events = %v, want [commit:closed]", closedRecorded)
	}

	vOneShot := &documentView{loaded: true}
	vOneShot.index(a2Document)
	var oneShotRecorded []string
	pOneShot := &panel{
		win:   testWindow(),
		views: map[string]*documentView{"doc": vOneShot},
		observeGenUI: func(_ string, ev genui.UIEvent) {
			oneShotRecorded = append(oneShotRecorded, ev.Event+":"+ev.Verdict)
		},
	}
	doc := workspace.DocumentInfo{ID: "doc", Name: "a2.md", Path: "/tmp/a2.md"}
	appOneShot := ui.NewTester(func() {
		pOneShot.drawReader(vOneShot, doc, a2Document, vOneShot.run.active())
	}, 760, 640)
	pOneShot.updated(genui.ViewEvent{
		ID:     "doc",
		Exists: true,
		Text:   candidateJSON(t, a2Document, a2Sources, a2Statements),
	})
	appOneShot.Frame()
	appOneShot.Frame()
	if err := appOneShot.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	appOneShot.Frame()
	oneShotRecorded = nil

	vOneShot.run.start(func() {})
	vOneShot.finished(nil)
	pOneShot.updated(genui.ViewEvent{
		ID:     "doc",
		Exists: true,
		Text:   candidateJSON(t, a2Document, a2Sources, a2Statements),
	})
	appOneShot.Frame()
	appOneShot.Frame()
	if !appOneShot.HasText("28.4%") || appOneShot.HasText("8.72 秒") {
		t.Fatalf("one-shot full generation without preview leaked previous view edits: %v", appOneShot.Texts())
	}
	if !slices.Equal(oneShotRecorded, []string{"commit:ok"}) {
		t.Fatalf("one-shot callback_then_file events = %v, want [commit:ok]", oneShotRecorded)
	}

	vGap := &documentView{loaded: true}
	vGap.index(a2Document)
	var gapRecorded []string
	pGap := &panel{
		win:   testWindow(),
		views: map[string]*documentView{"gap": vGap},
		observeGenUI: func(_ string, ev genui.UIEvent) {
			gapRecorded = append(gapRecorded, ev.Event+":"+ev.Verdict)
		},
	}
	docGap := workspace.DocumentInfo{ID: "gap", Name: "a2.md", Path: "/tmp/a2.md"}
	appGap := ui.NewTester(func() {
		pGap.drawReader(vGap, docGap, a2Document, vGap.run.active())
	}, 760, 640)
	appGap.Frame()

	vGap.run.start(func() {})
	fullPreview := genui.StatementPreview{Sources: a2Sources, Statements: a2Statements}
	vGap.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Preview: &fullPreview})
	appGap.Frame()
	appGap.Frame()
	vGap.finished(nil)
	if err := appGap.Click("节省秒数"); err != nil {
		t.Fatal(err)
	}
	appGap.Frame()
	pGap.updated(genui.ViewEvent{
		ID:     "gap",
		Exists: true,
		Text:   candidateJSON(t, a2Document, a2Sources, a2Statements),
	})
	appGap.Frame()
	appGap.Frame()
	if !appGap.HasText("8.72 秒") {
		t.Fatalf("action during awaitingCommit window was lost on commit: %v", appGap.Texts())
	}
	wantGap := []string{"answer:preview", "action:preview", "commit:ok", "retained:retained"}
	if !slices.Equal(gapRecorded, wantGap) {
		t.Fatalf("awaitingCommit action order = %v, want %v", gapRecorded, wantGap)
	}
}
