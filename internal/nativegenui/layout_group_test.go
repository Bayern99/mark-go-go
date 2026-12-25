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
