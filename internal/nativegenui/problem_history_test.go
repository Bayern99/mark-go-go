package nativegenui

import (
	"math"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/egoist/mygo/ui"
)

func syntheticStatementSurface(t *testing.T, lines ...string) *Surface {
	t.Helper()
	library, err := genuikit.Library()
	if err != nil {
		t.Fatal(err)
	}
	program := library.Parse(strings.Join(lines, "\n"))
	s := newStatementSurface(program, nil, "", lines, openuilang.NewSession())
	if s.tree == nil {
		t.Fatal("surface has nil tree")
	}
	return s
}

func assertWhiteboxCleanReactive(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Fatalf("unexpected owned signal writes: %v", got)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("unexpected untracked reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("unexpected static effects: %v", got)
	}
}

func TestProblemHistoryBoundedAcrossDynamicLabels(t *testing.T) {
	t.Run("bound and statement-named fields stay constant size", func(t *testing.T) {
		surface := syntheticStatementSurface(t,
			`$n = 0`,
			`$val = ""`,
			`$done = 0`,
			`named = Input("", "Named " + $n, "text", "", {required: true})`,
			`root = Col([Form([Input($val, "Bound " + $n, "text", "", {required: true}), named, Button("Submit", @Submit(@Set($done, $done + 1)))]), Button("Next", @Set($n, $n + 1))])`,
		)
		var reading Reading
		reading.Load(surface)
		tt := ui.NewTester(reading.View, 640, 480)
		t.Cleanup(tt.Close)

		for range 80 {
			if err := tt.Click("Submit"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("Next"); err != nil {
				t.Fatal(err)
			}
		}
		if got := len(reading.problems); got != 2 {
			t.Fatalf("len(reading.problems) = %d, want 2 (no accumulation by dynamic labels)", got)
		}
		if got := len(reading.problemMeta); got != 2 {
			t.Fatalf("len(reading.problemMeta) = %d, want 2", got)
		}
		assertWhiteboxCleanReactive(t, tt)
	})

	t.Run("anonymous unbound dynamic labels stay bounded", func(t *testing.T) {
		surface := syntheticStatementSurface(t,
			`$n = 0`,
			`$done = 0`,
			`root = Col([Form([Input("", "Step " + $n, "text", "", {required: true}), Button("Submit", @Submit(@Set($done, $done + 1)))]), Button("Next", @Set($n, $n + 1))])`,
		)
		var reading Reading
		reading.Load(surface)
		tt := ui.NewTester(reading.View, 640, 480)
		t.Cleanup(tt.Close)

		for range 90 {
			if err := tt.Click("Submit"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("Next"); err != nil {
				t.Fatal(err)
			}
		}
		if got := len(reading.problems); got > maxAnonProblems {
			t.Fatalf("len(reading.problems) = %d, want <= %d", got, maxAnonProblems)
		}
		if got := len(reading.problemMeta); got != len(reading.problems) {
			t.Fatalf("meta count %d != problems count %d", got, len(reading.problems))
		}
	})

	t.Run("component textMount releases on unmount and reload", func(t *testing.T) {
		surface := syntheticStatementSurface(t,
			`$show = true`,
			`$val = "hi"`,
			`root = Col([$show ? Input($val, "Name") : Text("gone"), Button("Toggle", @Set($show, !$show))])`,
		)
		var reading Reading
		reading.Load(surface)
		tt := ui.NewTester(reading.View, 640, 480)
		t.Cleanup(tt.Close)

		st := reading.states["root/0"]
		if st == nil || st.textMount == nil {
			t.Fatalf("expected active textMount on mounted input, got %+v", st)
		}
		if err := tt.Click("Toggle"); err != nil {
			t.Fatal(err)
		}
		if st.textMount != nil || st.editing {
			t.Fatalf("expected textMount released on unmount, got mount=%v editing=%v", st.textMount, st.editing)
		}
		if err := tt.Click("Toggle"); err != nil {
			t.Fatal(err)
		}
		if st.textMount == nil {
			t.Fatal("expected textMount re-established on remount")
		}
		prevMount := st.textMount
		reading.Load(surface)
		if st.textMount == prevMount {
			t.Fatal("expected Load(surface) to replace prior textMount")
		}
		reading.Load(nil)
		if st.textMount != nil {
			t.Fatal("expected Load(nil) to clear textMount")
		}
	})
}

func TestProblemValueScalarAndCompositeSemantics(t *testing.T) {
	distinct := []any{nil, "", "a", "b", "0", "true", float64(0), float64(1), float64(2), false, true, openuilang.NewObject()}
	tokens := make([]problemValue, len(distinct))
	for i, v := range distinct {
		tokens[i] = problemValueOf(v)
	}
	for i := range tokens {
		for j := i + 1; j < len(tokens); j++ {
			if tokens[i] == tokens[j] {
				t.Fatalf("expected distinct problemValue for %#v and %#v, both got %+v", distinct[i], distinct[j], tokens[i])
			}
		}
	}

	if problemValueOf(float64(0)) != problemValueOf(math.Copysign(0, -1)) {
		t.Fatal("expected +0 and -0 to match")
	}
	if problemValueOf(math.NaN()) != problemValueOf(math.NaN()) {
		t.Fatal("expected NaN to match NaN")
	}

	large := strings.Repeat("x", 64*1024)
	largeTok := problemValueOf(large)
	if largeTok.kind != problemValString || unsafe.StringData(largeTok.str) != unsafe.StringData(large) {
		t.Fatal("expected large string token to share backing memory without copying")
	}

	sharedList := []any{float64(1), float64(2)}
	for range 32 {
		sharedList = []any{sharedList, sharedList}
	}
	cyclicObj := openuilang.NewObject()
	cyclicObj.Set("self", cyclicObj)
	cyclicSlice := make([]any, 1)
	cyclicSlice[0] = cyclicSlice

	for _, composite := range []any{sharedList, cyclicObj, cyclicSlice} {
		tok := problemValueOf(composite)
		if tok.kind != problemValOther {
			t.Fatalf("expected problemValOther for %T, got %+v", composite, tok)
		}
	}

	boxed := []any{nil, large, float64(42.5), true, sharedList, cyclicObj}
	allocs := testing.AllocsPerRun(100, func() {
		for _, v := range boxed {
			_ = problemValueOf(v)
		}
	})
	if allocs != 0 {
		t.Fatalf("problemValueOf allocated %.1f times per run, want 0", allocs)
	}
}

func TestCompositeAndScalarValidationHistory(t *testing.T) {
	t.Run("cyclic and shared composite values block submit in constant time and clear cleanly", func(t *testing.T) {
		surface := syntheticStatementSurface(t,
			`$bad = 1`,
			`$strict = true`,
			`$done = 0`,
			`rules = $strict ? {numeric: true} : {numeric: false}`,
			`root = Col([Form([Input($bad, "Num", "text", "", rules), Button("Submit", @Submit(@Set($done, $done + 1)))]), Row([Button("Relax", @Set($strict, false)), Button("Tighten", @Set($strict, true)), Button("ResetBad", @Reset($bad))]), Text("done:" + $done)])`,
		)
		cyclic := openuilang.NewObject()
		shared := []any{float64(1), float64(2)}
		for range 30 {
			shared = []any{shared, shared}
		}
		cyclic.Set("self", cyclic)
		cyclic.Set("dag", shared)
		surface.Session.Set("$bad", cyclic)

		var reading Reading
		reading.Load(surface)
		tt := ui.NewTester(reading.View, 640, 480)
		t.Cleanup(tt.Close)

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "Must be a number") || !slices.Contains(tt.Texts(), "done:0") {
			t.Fatalf("invalid composite must block submit and show error, got %q", strings.Join(tt.Texts(), " | "))
		}

		if err := tt.Click("Relax"); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tt.Texts(), "Must be a number") {
			t.Fatalf("relaxed rules should clear error, got %q", strings.Join(tt.Texts(), " | "))
		}
		if err := tt.Click("Tighten"); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tt.Texts(), "Must be a number") {
			t.Fatalf("stale error should not resurrect after rule relaxation, got %q", strings.Join(tt.Texts(), " | "))
		}

		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "Must be a number") || !slices.Contains(tt.Texts(), "done:0") {
			t.Fatalf("re-submit on invalid composite must still block, got %q", strings.Join(tt.Texts(), " | "))
		}

		if err := tt.Click("ResetBad"); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tt.Texts(), "Must be a number") {
			t.Fatalf("reset should clear composite error, got %q", strings.Join(tt.Texts(), " | "))
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "done:1") {
			t.Fatalf("valid reset value should submit, got %q", strings.Join(tt.Texts(), " | "))
		}
		assertWhiteboxCleanReactive(t, tt)
	})

	t.Run("unbound nil string number and list transitions do not resurrect stale errors", func(t *testing.T) {
		surface := syntheticStatementSurface(t,
			`$pick = 0`,
			`$listEmpty = true`,
			`$done = 0`,
			`val = $pick == 0 ? null : ($pick == 1 ? "" : ($pick == 2 ? 1 : 2))`,
			`listVal = $listEmpty ? [] : ["ok"]`,
			`root = Col([Row([Button("P0", @Set($pick, 0)), Button("P1", @Set($pick, 1)), Button("P2", @Set($pick, 2)), Button("P3", @Set($pick, 3)), Button("ListFill", @Set($listEmpty, false)), Button("ListClear", @Set($listEmpty, true))]), Form([Input(val, "Score", "number", "", {required: true, min: 10}), Input(listVal, "Items", "text", "", {required: true}), Button("Submit", @Submit(@Set($done, $done + 1)))]), Text("done:" + $done)])`,
		)
		var reading Reading
		reading.Load(surface)
		tt := ui.NewTester(reading.View, 640, 480)
		t.Cleanup(tt.Close)

		if err := tt.Click("ListFill"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "This field is required") || !slices.Contains(tt.Texts(), "done:0") {
			t.Fatalf("expected required error for nil, got %q", strings.Join(tt.Texts(), " | "))
		}
		if err := tt.Click("P1"); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tt.Texts(), "This field is required") {
			t.Fatalf("nil -> empty string change should clear stale error, got %q", strings.Join(tt.Texts(), " | "))
		}
		if err := tt.Click("P0"); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tt.Texts(), "This field is required") {
			t.Fatalf("stale nil error resurrected, got %q", strings.Join(tt.Texts(), " | "))
		}

		if err := tt.Click("P2"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "Must be at least 10") {
			t.Fatalf("expected min 10 error for 1, got %q", strings.Join(tt.Texts(), " | "))
		}
		if err := tt.Click("P3"); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tt.Texts(), "Must be at least 10") {
			t.Fatalf("same-type number change 1 -> 2 should clear stale error, got %q", strings.Join(tt.Texts(), " | "))
		}
		if err := tt.Click("P2"); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tt.Texts(), "Must be at least 10") {
			t.Fatalf("stale number error resurrected, got %q", strings.Join(tt.Texts(), " | "))
		}

		if err := tt.Click("ListClear"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "This field is required") || !slices.Contains(tt.Texts(), "done:0") {
			t.Fatalf("empty list must block submit and show required error, got %q", strings.Join(tt.Texts(), " | "))
		}
		if err := tt.Click("ListFill"); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tt.Texts(), "This field is required") {
			t.Fatalf("non-empty list should clear required error, got %q", strings.Join(tt.Texts(), " | "))
		}
		if err := tt.Click("ListClear"); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tt.Texts(), "This field is required") {
			t.Fatalf("stale list error should not resurrect, got %q", strings.Join(tt.Texts(), " | "))
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.Texts(), "This field is required") || !slices.Contains(tt.Texts(), "done:0") {
			t.Fatalf("empty list must still block submit after clear, got %q", strings.Join(tt.Texts(), " | "))
		}
		assertWhiteboxCleanReactive(t, tt)
	})
}
