package nativegenui

import (
	"strconv"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func sourceChildrenOf(t *testing.T, view *Surface) any {
	t.Helper()
	var found any
	var walk func(any)
	walk = func(value any) {
		if found != nil {
			return
		}
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				walk(item)
			}
		case *openuilang.Object:
			for _, key := range v.Keys {
				walk(v.Values[key])
			}
		case *openuilang.Element:
			if v == nil {
				return
			}
			if v.Type == "Source" {
				found = props{v.Props}.value("children")
				return
			}
			walk(v.Props)
		}
	}
	walk(view.tree)
	if found == nil {
		t.Fatal("missing source children")
	}
	return found
}

func TestSourceNeedsGroupSharedDAGFinishesQuickly(t *testing.T) {
	statements := []string{`root = Col([lead])`, `lead = Source(["s"], [s30])`, `s0 = Text("x")`}
	for i := 1; i <= 30; i++ {
		statements = append(statements, "s"+strconv.Itoa(i)+" = Col([s"+strconv.Itoa(i-1)+", s"+strconv.Itoa(i-1)+"])")
	}
	view, err := Open(candidateJSON(t, a2Document, a2Sources, statements))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if sourceNeedsGroup(sourceChildrenOf(t, view)) {
		t.Fatal("plain shared text DAG should stay unframed")
	}
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Fatalf("sourceNeedsGroup on N=30 shared DAG took %v", elapsed)
	}
}

func TestNumericMeasureKeepsUnitsAndRejectsProse(t *testing.T) {
	for _, text := range []string{"6,000 元", "1.89 秒", "9.6%", "28.4%", "12 ms", "3 kg"} {
		if filled, numeric := numericColumnCell(text); !filled || !numeric {
			t.Errorf("%q should stay numeric, filled=%v numeric=%v", text, filled, numeric)
		}
	}
	for _, text := range []string{"2 + 4", "3 + 3", "1、3、5 格", "2026-12-24", "1.2.3", "192.168.1.1", "404 Not Found", "1. 确认范围", "30.68 秒降到 21.96 秒", "100% 不可接受", "3-5 天", "88,000 元（不计入）", "9,000 元 + 调试费用"} {
		if _, numeric := numericColumnCell(text); numeric {
			t.Errorf("%q should not count as a numeric cell", text)
		}
	}
}

func TestTableCellLabelRejectsInlineTextRuns(t *testing.T) {
	view, err := Open(candidateJSON(t, a2Document, a2Sources, []string{
		`root = Col([Table(["Item"], [[Text(["高于上限 ", "1,000"])]])])`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var cell any
	var walk func(any)
	walk = func(value any) {
		if cell != nil {
			return
		}
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				walk(item)
			}
		case *openuilang.Object:
			for _, key := range v.Keys {
				walk(v.Values[key])
			}
		case *openuilang.Element:
			if v == nil {
				return
			}
			if v.Type == "Text" {
				p := props{v.Props}
				if _, ok := p.value("text").([]any); ok {
					cell = v
					return
				}
			}
			walk(v.Props)
		}
	}
	walk(view.tree)
	if cell == nil {
		t.Fatal("missing inline text runs")
	}
	if label, ok := tableCellLabel(cell); ok {
		t.Fatalf("inline text runs labeled %q, want a non-text cell", label)
	}
}

func TestSingleFormNeedsAGroup(t *testing.T) {
	view, err := Open(candidateJSON(t, a2Document, a2Sources, []string{
		`root = Col([lead])`,
		`lead = Source(["s"], [Form([Input("form", "Form field"), Button("Save")])])`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !sourceNeedsGroup(sourceChildrenOf(t, view)) {
		t.Fatal("a single form should stay grouped")
	}
}
