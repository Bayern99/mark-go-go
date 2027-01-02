package nativegenui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

func openTestReading(t *testing.T, stmts ...string) *Reading {
	t.Helper()
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("library: %v", err)
	}
	program := lib.Parse(strings.Join(stmts, "\n"))
	s := newStatementSurface(program, nil, "", stmts, openuilang.NewSession())
	if s.tree == nil {
		t.Fatalf("nil tree (errors: %v)", program.Errors)
	}
	r := &Reading{}
	r.Load(s)
	return r
}

func TestValidRejectsUnmatchedFormScopeAndBoundsSharedDAG(t *testing.T) {
	t.Run("unmatched scope does not pass as valid empty form", func(t *testing.T) {
		r := openTestReading(t,
			`$name = ""`,
			`f1 = Form([Input($name, "Name", "text", "", {required: true})])`,
			`root = Col([f1])`,
		)
		if r.valid(formScopeRef{form: "missing", scope: "missing\x00root/99\x001"}) {
			t.Fatalf("unmatched form scope must not validate as empty form")
		}
		if r.valid(formScopeRef{form: "f1", scope: "f1\x00root/0\x00999"}) {
			t.Fatalf("mismatched form site scope must not validate as empty form")
		}
		if r.valid(formScopeRef{form: "f1", scope: "f1"}) {
			t.Fatalf("malformed non-scoped key must not validate")
		}
	})

	t.Run("matched rule-free form validates cleanly", func(t *testing.T) {
		r := openTestReading(t,
			`$memo = ""`,
			`f1 = Form([Input($memo, "Memo")])`,
			`root = Col([f1])`,
		)
		formEl := r.surface.tree.Props.Values["children"].([]any)[0].(*openuilang.Element)
		scope := formScopeID(formEl, "root/0")
		if !r.valid(formScopeRef{form: formIdentity(formEl, "root/0"), scope: scope}) {
			t.Fatalf("matched rule-free form should validate")
		}
	})

	t.Run("deep shared field DAG aborts conservatively within tight time bound", func(t *testing.T) {
		stmts := []string{
			`n0 = Input("ok", "Item", "text", "", {required: true})`,
		}
		for i := 1; i <= 25; i++ {
			stmts = append(stmts, fmt.Sprintf("n%d = Col([n%d, n%d])", i, i-1, i-1))
		}
		stmts = append(stmts, `f1 = Form([n25])`, `root = Col([f1])`)
		r := openTestReading(t, stmts...)
		formEl := r.surface.tree.Props.Values["children"].([]any)[0].(*openuilang.Element)
		scope := formScopeID(formEl, "root/0")

		start := time.Now()
		ok := r.valid(formScopeRef{form: formIdentity(formEl, "root/0"), scope: scope})
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("shared field DAG validation took too long: %v", elapsed)
		}
		if ok {
			t.Fatalf("over-budget form verification must abort conservatively")
		}
	})

	t.Run("sibling huge shared DAG does not starve target form verification", func(t *testing.T) {
		stmts := []string{
			`d0 = Form([Input("", "Other", "text", "", {required: true})])`,
		}
		for i := 1; i <= 25; i++ {
			stmts = append(stmts, fmt.Sprintf("d%d = Col([d%d, d%d])", i, i-1, i-1))
		}
		stmts = append(stmts,
			`$target = "ok"`,
			`f2 = Form([Input($target, "Target", "text", "", {required: true})])`,
			`root = Col([d25, f2])`,
		)
		r := openTestReading(t, stmts...)
		formEl := r.surface.tree.Props.Values["children"].([]any)[1].(*openuilang.Element)
		scope := formScopeID(formEl, "root/1")

		start := time.Now()
		ok := r.valid(formScopeRef{form: formIdentity(formEl, "root/1"), scope: scope})
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("target form validation with sibling DAG took too long: %v", elapsed)
		}
		if !ok {
			t.Fatalf("valid target form should verify despite sibling shared DAG")
		}
	})

	t.Run("field deeper than maxStatementDepth causes conservative abort", func(t *testing.T) {
		stmts := []string{
			`$secret = ""`,
			`d0 = Input($secret, "Deep", "text", "", {required: true})`,
		}
		for i := 1; i <= maxStatementDepth+2; i++ {
			stmts = append(stmts, fmt.Sprintf("d%d = Col([d%d])", i, i-1))
		}
		stmts = append(stmts, fmt.Sprintf("f1 = Form([d%d])", maxStatementDepth+2), `root = Col([f1])`)
		r := openTestReading(t, stmts...)
		formEl := r.surface.tree.Props.Values["children"].([]any)[0].(*openuilang.Element)
		scope := formScopeID(formEl, "root/0")

		if r.valid(formScopeRef{form: formIdentity(formEl, "root/0"), scope: scope}) {
			t.Fatalf("form truncated by maxStatementDepth must conservatively abort")
		}
	})

	t.Run("shared slice DAG inside form stops within budget and aborts conservatively", func(t *testing.T) {
		stmts := []string{
			`a0 = [Text("x"), Text("x")]`,
		}
		for i := 1; i <= 20; i++ {
			stmts = append(stmts, fmt.Sprintf("a%d = [a%d, a%d]", i, i-1, i-1))
		}
		stmts = append(stmts, `f1 = Form([a20])`, `root = Col([f1])`)
		r := openTestReading(t, stmts...)
		formEl := r.surface.tree.Props.Values["children"].([]any)[0].(*openuilang.Element)
		scope := formScopeID(formEl, "root/0")

		start := time.Now()
		ok := r.valid(formScopeRef{form: formIdentity(formEl, "root/0"), scope: scope})
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("shared slice DAG took too long: %v", elapsed)
		}
		if ok {
			t.Fatalf("over-budget shared slice DAG inside form must conservatively abort")
		}
	})
}
