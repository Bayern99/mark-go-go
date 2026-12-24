package nativegenui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/egoist/mygo/ui"
)

type referenceCase struct {
	id       string
	doc      string
	lookup   bool
	headings []string
}

var referenceCases = []referenceCase{
	{id: "A1-r1", doc: "A.md", lookup: true, headings: []string{"汇总", "测量方法"}},
	{id: "A1-r2", doc: "A.md", lookup: true, headings: []string{"汇总", "测量方法"}},
	{id: "A2-r1", doc: "A.md", headings: []string{"汇总", "分项耗时"}},
	{id: "A2-r2", doc: "A.md", headings: []string{"汇总", "分项耗时"}},
	{id: "B1-r1", doc: "B.md", headings: []string{"范围", "乙方案"}},
	{id: "B1-r2", doc: "B.md", headings: []string{"范围", "乙方案"}},
	{id: "B2-r1", doc: "B.md", headings: []string{"范围", "乙方案"}},
	{id: "B2-r2", doc: "B.md", headings: []string{"范围", "乙方案"}},
	{id: "C1-r1", doc: "C.md", headings: []string{"基本型", "常见偏差"}},
	{id: "C1-r2", doc: "C.md", headings: []string{"基本型", "常见偏差"}},
	{id: "C2-r1", doc: "C.md", lookup: true, headings: []string{"基本型"}},
	{id: "C2-r2", doc: "C.md", lookup: true, headings: []string{"基本型"}},
}

func referenceRoot() string {
	return filepath.Join("testdata", "reference")
}

func loadReference(t *testing.T, id string) (rawDoc, viewJSON string, sources map[string]genui.StatementSource, statements []string) {
	t.Helper()
	var docName string
	for _, c := range referenceCases {
		if c.id == id {
			docName = c.doc
			break
		}
	}
	if docName == "" {
		t.Fatalf("unknown reference view %s", id)
	}
	docBytes, err := os.ReadFile(filepath.Join(referenceRoot(), docName))
	if err != nil {
		t.Fatal(err)
	}
	viewBytes, err := os.ReadFile(filepath.Join(referenceRoot(), id+".genui.json"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := genui.ReadStatementView(viewBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Statements) == 0 {
		t.Fatalf("%s has no statements", id)
	}
	return string(docBytes), string(viewBytes), parsed.Sources, parsed.Statements[0]
}

func hashedReferenceJSON(t *testing.T, id string) (string, string) {
	t.Helper()
	raw, _, sources, statements := loadReference(t, id)
	return raw, candidateJSON(t, raw, sources, statements)
}

func openReference(t *testing.T, id string) (*panel, *documentView, *ui.Tester, string) {
	t.Helper()
	raw, view := hashedReferenceJSON(t, id)
	p, v, _ := locateDoc(raw)
	p.updated(genui.ViewEvent{ID: "doc", Exists: true, Text: view})
	app := locateApp(p)
	app.Frame()
	app.Frame()
	return p, v, app, raw
}

func TestReferenceViewsPassGenerationValidation(t *testing.T) {
	library, err := genuikit.Library()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range referenceCases {
		t.Run(c.id, func(t *testing.T) {
			_, view := hashedReferenceJSON(t, c.id)
			report, err := genui.CheckCandidate(context.Background(), []byte(view))
			if err != nil {
				t.Fatalf("CheckCandidate: %v", err)
			}
			if len(report.Degraded) != 0 {
				t.Fatalf("degraded properties: %+v", report.Degraded)
			}
			parsed, err := genui.ReadStatementView([]byte(view))
			if err != nil {
				t.Fatal(err)
			}
			text := strings.Join(parsed.Statements[0], "\n")
			program := library.Parse(text)
			session := openuilang.NewSession()
			session.Load(program)
			root, problems := session.Render()
			if root == nil {
				t.Fatal("view has no root")
			}
			if len(program.Errors) != 0 || len(program.Unresolved) != 0 {
				t.Fatalf("parse problems: errors=%v unresolved=%v", program.Errors, program.Unresolved)
			}
			for _, problem := range problems {
				if !problem.Degraded {
					t.Fatalf("render problem: %+v", problem)
				}
			}
			if _, err := Open(view); err != nil {
				t.Fatalf("Open: %v", err)
			}
			_, _, app, _ := openReference(t, c.id)
			if strings.Contains(strings.Join(app.Texts(), "\n"), "is not a component this app can show") {
				t.Fatalf("view rendered an unknown component: %v", app.Texts())
			}
		})
	}
}

func TestReferenceLookupViewsHaveNoControls(t *testing.T) {
	for _, c := range referenceCases {
		if !c.lookup {
			continue
		}
		t.Run(c.id, func(t *testing.T) {
			_, _, _, statements := loadReference(t, c.id)
			joined := strings.Join(statements, "\n")
			for _, banned := range []string{"SegmentedControl", "Slider", "Button(", "Pressable", "Checkbox", "RadioGroup", "$"} {
				if strings.Contains(joined, banned) {
					t.Fatalf("lookup view contains %s", banned)
				}
			}
			_, _, app, _ := openReference(t, c.id)
			if c.id[:2] == "A1" {
				if !app.HasText("不可以") || !app.HasText("28.4%") {
					t.Fatalf("A1 first screen missing conclusion: %v", app.Texts())
				}
			}
			if c.id[:2] == "C2" {
				if !app.HasText("第 1 格") {
					t.Fatalf("C2 first screen missing conclusion: %v", app.Texts())
				}
			}
		})
	}
}

func TestReferenceA2SwitchesUnitsAndKeepsFormulas(t *testing.T) {
	for _, id := range []string{"A2-r1", "A2-r2"} {
		t.Run(id, func(t *testing.T) {
			_, _, app, _ := openReference(t, id)
			if !app.HasText("文件路由与别名") || !(app.HasText("40.1%") || app.HasText("40.1")) {
				t.Fatalf("default percent view missing comparison: %v", app.Texts())
			}
			if err := app.Click("节省秒数"); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			app.Frame()
			for _, want := range []string{"1.89", "13.7", "10.56", "8.72"} {
				if !app.HasText(want) {
					t.Fatalf("seconds view missing %s: %v", want, app.Texts())
				}
			}
			if app.HasText("40.1%") {
				t.Fatalf("seconds view still shows percent drop: %v", app.Texts())
			}
		})
	}
}

func TestReferenceBBudgetSwitchKeepsRowOrderAndPendingUnknown(t *testing.T) {
	for _, id := range []string{"B1-r1", "B1-r2", "B2-r1", "B2-r2"} {
		t.Run(id, func(t *testing.T) {
			_, _, app, _ := openReference(t, id)
			texts := strings.Join(app.Texts(), "\n")
			if !strings.Contains(texts, "甲") || !strings.Contains(texts, "待核") || !strings.Contains(texts, "1,000") {
				t.Fatalf("15,000 first screen missing conclusion or pending unknown: %v", app.Texts())
			}
			if strings.Contains(texts, "乙") && strings.Contains(texts, "9,000") && strings.Contains(texts, "符合") {
				if strings.Contains(texts, "乙方案") && strings.Contains(texts, "乙：符合") {
					t.Fatalf("unknown debug price treated as fitting: %v", app.Texts())
				}
			}
			jia := indexOfText(app, "甲方案")
			yi := indexOfText(app, "乙方案")
			bing := indexOfText(app, "丙方案")
			if jia < 0 || yi < 0 || bing < 0 || !(jia < yi && yi < bing) {
				t.Fatalf("row order at 15,000 is not 甲乙丙: %v", app.Texts())
			}
			if err := app.Click("17,000 元"); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			app.Frame()
			after := strings.Join(app.Texts(), "\n")
			if !strings.Contains(after, "丙") || !strings.Contains(after, "符合") || !strings.Contains(after, "待核") {
				t.Fatalf("17,000 view missing updated judgements: %v", app.Texts())
			}
			if strings.Contains(after, "丙超出") || strings.Contains(after, "丙：超出") {
				t.Fatalf("丙 still marked over budget at 17,000: %v", app.Texts())
			}
			jia = indexOfText(app, "甲方案")
			yi = indexOfText(app, "乙方案")
			bing = indexOfText(app, "丙方案")
			if jia < 0 || yi < 0 || bing < 0 || !(jia < yi && yi < bing) {
				t.Fatalf("row order changed after switching to 17,000: %v", app.Texts())
			}
			if !strings.Contains(after, "变化") && !strings.Contains(after, "转为符合") {
				t.Fatalf("changed row was not marked: %v", app.Texts())
			}
		})
	}
}

func TestReferenceC1MovesOnlyLeftSecondHit(t *testing.T) {
	for _, id := range []string{"C1-r1", "C1-r2"} {
		t.Run(id, func(t *testing.T) {
			_, _, app, _ := openReference(t, id)
			if !app.HasText("第 1 格") || !app.HasText("3 + 3") {
				t.Fatalf("basic coincidence missing: %v", app.Texts())
			}
			if err := app.Click("早一格"); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			app.Frame()
			got := strings.Join(app.Texts(), "\n")
			if !strings.Contains(got, "第 1、3 格") && !strings.Contains(got, "第 1、3") {
				t.Fatalf("early hit did not update coincidence: %v", app.Texts())
			}
			if !strings.Contains(got, "2 + 4") && !strings.Contains(got, "2+4") {
				t.Fatalf("early hit did not update cross-cycle spacing: %v", app.Texts())
			}
			if !strings.Contains(got, "右手") {
				t.Fatalf("right-hand hits disappeared: %v", app.Texts())
			}
			if id == "C1-r2" {
				if err := app.Click("第 5 格"); err != nil {
					t.Fatal(err)
				}
				app.Frame()
				app.Frame()
				late := strings.Join(app.Texts(), "\n")
				if !strings.Contains(late, "第 1、5") || !(strings.Contains(late, "4 + 2") || strings.Contains(late, "4+2")) {
					t.Fatalf("pressing cell 5 did not update C1-r2: %v", app.Texts())
				}
			}
		})
	}
}

func TestReferenceSourcePreviewLocatesEvidence(t *testing.T) {
	wants := map[string]string{
		"A1-r1": "本轮没有组织真人阅读速度实验",
		"A1-r2": "本轮没有组织真人阅读速度实验",
		"A2-r1": "30.68",
		"A2-r2": "30.68",
		"B1-r1": "15,000",
		"B1-r2": "15,000",
		"B2-r1": "15,000",
		"B2-r2": "15,000",
		"C1-r1": "六格",
		"C1-r2": "六格",
		"C2-r1": "第 1、4 格",
		"C2-r2": "第 1、4 格",
	}
	for _, c := range referenceCases {
		t.Run(c.id, func(t *testing.T) {
			_, _, app, raw := openReference(t, c.id)
			heading := c.headings[0]
			openSourceHeading(t, app, heading)
			joined := strings.Join(app.Texts(), "\n")
			if app.HasText("Section only") && c.lookup {
				t.Fatalf("lookup source fell back to section only: %v", app.Texts())
			}
			want := wants[c.id]
			if !strings.Contains(joined, want) && !strings.Contains(raw, want) {
				t.Fatalf("preview for %s missing %q: %v", heading, want, app.Texts())
			}
			if !strings.Contains(joined, want) {
				t.Fatalf("preview for %s did not show %q: %v", heading, want, app.Texts())
			}
		})
	}
}

func TestReferenceFirstScreenShowsConclusionAndChangeCondition(t *testing.T) {
	checks := map[string][]string{
		"A1-r1": {"不可以", "阅读"},
		"A1-r2": {"不可以", "阅读速度"},
		"A2-r1": {"文件路由与别名", "降幅"},
		"A2-r2": {"文件路由与别名", "节省秒数"},
		"B1-r1": {"甲", "17,000"},
		"B1-r2": {"甲", "17,000"},
		"B2-r1": {"15,000", "17,000"},
		"B2-r2": {"15,000", "17,000"},
		"C1-r1": {"第 1 格", "早一格"},
		"C1-r2": {"第 1 格", "早一格"},
		"C2-r1": {"第 1 格"},
		"C2-r2": {"第 1 格"},
	}
	for _, c := range referenceCases {
		t.Run(c.id, func(t *testing.T) {
			_, _, app, _ := openReference(t, c.id)
			for _, want := range checks[c.id] {
				if !app.HasText(want) {
					t.Fatalf("first screen missing %q: %v", want, app.Texts())
				}
			}
		})
	}
}

func indexOfText(app *ui.Tester, needle string) int {
	for i, text := range app.Texts() {
		if strings.Contains(text, needle) {
			return i
		}
	}
	return -1
}

func TestReferenceFixtureJSONIsVersion3(t *testing.T) {
	for _, c := range referenceCases {
		raw, err := os.ReadFile(filepath.Join(referenceRoot(), c.id+".genui.json"))
		if err != nil {
			t.Fatal(err)
		}
		var top map[string]any
		if err := json.Unmarshal(raw, &top); err != nil {
			t.Fatal(err)
		}
		if top["version"] != float64(3) || top["language"] != "openui-lang/1.0" {
			t.Fatalf("%s envelope = %#v", c.id, top)
		}
	}
}
