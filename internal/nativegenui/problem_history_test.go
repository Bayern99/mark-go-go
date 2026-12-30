package nativegenui

import (
	"strings"
	"testing"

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
		if got := tt.OwnedWrites(); len(got) != 0 {
			t.Fatalf("unexpected owned signal writes: %v", got)
		}
		if got := tt.Untracked(); len(got) != 0 {
			t.Fatalf("unexpected untracked reads: %v", got)
		}
		if got := tt.StaticEffects(); len(got) != 0 {
			t.Fatalf("unexpected static effects: %v", got)
		}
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
