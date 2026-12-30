package nativegenui_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativegenui"
	"github.com/egoist/mygo/ui"
)

func focusSlider(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for range 12 {
		acc := tt.Access()
		for _, node := range acc.Nodes {
			if node.ID == acc.Focus && node.Role == ui.RoleSlider {
				return
			}
		}
		tt.Key(0, ui.KeyTab)
	}
	t.Fatalf("could not focus slider via Tab")
}

func sliderInfo(t *testing.T, tt *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleSlider, label)
	if !ok {
		t.Fatalf("slider %q not found in accessibility tree", label)
	}
	return info
}

func assertCleanReactive(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("unexpected owned-scope signal writes: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("unexpected static effects: %v", got)
	}
}

func TestSliderOffGridInitialReadoutMatchesStateAndFormulas(t *testing.T) {
	view := statementView(t,
		`$v = 37`,
		`root = Col([Slider($v, 0, 100, 10, "Amount", "%"), Text("raw=" + $v), Text("double=" + ($v * 2))])`,
	)
	tt, shownText := shown(t, view, 640, nil)
	assertCleanReactive(t, tt)
	got := tt.Texts()
	for _, want := range []string{"37%", "raw=37", "double=74"} {
		if !slices.Contains(got, want) {
			t.Fatalf("expected %q in rendered texts %q", want, got)
		}
	}
	for _, want := range []string{"raw=37", "double=74"} {
		if !strings.Contains(shownText, want) {
			t.Fatalf("expected %q in accessible text %q", want, shownText)
		}
	}
	if slices.Contains(got, "40%") {
		t.Fatalf("off-grid bound value was snapped in readout: %q", got)
	}
	info := sliderInfo(t, tt, "Amount")
	if info.Now != 37 || info.Min != 0 || info.Max != 100 || info.Step != 10 {
		t.Fatalf("slider access state = (now=%v min=%v max=%v step=%v), want (37 0 100 10)", info.Now, info.Min, info.Max, info.Step)
	}
}

func TestSliderMountKeepsDeclaredSessionStatePristine(t *testing.T) {
	surface := statementView(t,
		`$v = 37`,
		`root = Col([Slider($v, 0, 100, 10, "Amount"), Text("raw=" + $v)])`,
	)
	tt, _ := shown(t, surface, 640, nil)
	assertCleanReactive(t, tt)
	if !surface.Session.IsPristine("$v") {
		t.Fatalf("mounting off-grid slider mutated pristine session state")
	}
	val, ok := surface.Session.Get("$v")
	if !ok || val != float64(37) {
		t.Fatalf("session $v = (%v, %v), want (37, true)", val, ok)
	}
	got := tt.Texts()
	if !slices.Contains(got, "37") || !slices.Contains(got, "raw=37") {
		t.Fatalf("want readout 37 and raw=37, got %q", got)
	}
}

func TestSliderOffGridFractionalAndShiftedMinReadout(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
		want       []string
		forbid     string
	}{
		{
			name: "half-step-off",
			statements: []string{
				`$r = 3.75`,
				`root = Col([Slider($r, 0, 10, 0.5, "Rate", "%"), Text("raw=" + $r)])`,
			},
			want:   []string{"3.75%", "raw=3.75"},
			forbid: "4%",
		},
		{
			name: "three-decimal-off-grid",
			statements: []string{
				`$a = 0.125`,
				`root = Col([Slider($a, 0, 1, 0.25, "Alpha"), Text("raw=" + $a)])`,
			},
			want:   []string{"0.125", "raw=0.125"},
			forbid: "0.25",
		},
		{
			name: "shifted-lower-bound",
			statements: []string{
				`$n = 10`,
				`root = Col([Slider($n, 1, 100, 10, "Shift"), Text("raw=" + $n)])`,
			},
			want:   []string{"10", "raw=10"},
			forbid: "11",
		},
		{
			name: "negative-range-off-grid",
			statements: []string{
				`$t = -3.75`,
				`root = Col([Slider($t, -10, 10, 2.5, "Offset"), Text("raw=" + $t)])`,
			},
			want:   []string{"−3.75", "raw=-3.75"},
			forbid: "−5",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view := statementView(t, tc.statements...)
			tt, _ := shown(t, view, 640, nil)
			assertCleanReactive(t, tt)
			got := tt.Texts()
			for _, want := range tc.want {
				if !slices.Contains(got, want) {
					t.Fatalf("expected %q in %q", want, got)
				}
			}
			if slices.Contains(got, tc.forbid) {
				t.Fatalf("unexpected snapped readout %q in %q", tc.forbid, got)
			}
		})
	}
}

func TestSliderKeyboardSteppingFromOffGridAndBounds(t *testing.T) {
	t.Run("step-right-from-above-midpoint-hits-adjacent-step", func(t *testing.T) {
		view := statementView(t,
			`$v = 37`,
			`root = Col([Slider($v, 0, 100, 10, "Level"), Text("raw=" + $v)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		focusSlider(t, tt)
		tt.Key(ui.Cmd, ui.KeyRight)
		got := tt.Texts()
		if !slices.Contains(got, "37") || !slices.Contains(got, "raw=37") {
			t.Fatalf("modified Cmd+Right should not move slider, got %q", got)
		}
		tt.Key(0, ui.KeyRight)
		got = tt.Texts()
		if !slices.Contains(got, "40") || !slices.Contains(got, "raw=40") {
			t.Fatalf("after KeyRight from 37 want 40, got %q", got)
		}
		tt.Key(0, ui.KeyRight)
		got = tt.Texts()
		if !slices.Contains(got, "50") || !slices.Contains(got, "raw=50") {
			t.Fatalf("after second KeyRight want 50, got %q", got)
		}
		tt.Key(0, ui.KeyHome)
		got = tt.Texts()
		if !slices.Contains(got, "0") || !slices.Contains(got, "raw=0") {
			t.Fatalf("after KeyHome want 0, got %q", got)
		}
		tt.Key(0, ui.KeyEnd)
		got = tt.Texts()
		if !slices.Contains(got, "100") || !slices.Contains(got, "raw=100") {
			t.Fatalf("after KeyEnd want 100, got %q", got)
		}
	})

	t.Run("step-left-from-below-midpoint-hits-adjacent-step", func(t *testing.T) {
		view := statementView(t,
			`$v = 33`,
			`root = Col([Slider($v, 0, 100, 10, "Level"), Text("raw=" + $v)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		focusSlider(t, tt)
		tt.Key(0, ui.KeyLeft)
		got := tt.Texts()
		if !slices.Contains(got, "30") || !slices.Contains(got, "raw=30") {
			t.Fatalf("after KeyLeft from 33 want 30, got %q", got)
		}
	})

	t.Run("page-up-and-down-from-off-grid", func(t *testing.T) {
		view := statementView(t,
			`$v = 37`,
			`root = Col([Slider($v, 0, 1000, 10, "Wide"), Text("raw=" + $v)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		focusSlider(t, tt)
		tt.Key(0, ui.KeyPageUp)
		got := tt.Texts()
		if !slices.Contains(got, "130") || !slices.Contains(got, "raw=130") {
			t.Fatalf("after KeyPageUp from 37 want 130, got %q", got)
		}
		tt.Key(0, ui.KeyPageDown)
		got = tt.Texts()
		if !slices.Contains(got, "30") || !slices.Contains(got, "raw=30") {
			t.Fatalf("after KeyPageDown from 130 want 30, got %q", got)
		}
	})

	t.Run("non-divisible-upper-bound-consistent", func(t *testing.T) {
		view := statementView(t,
			`$v = 100`,
			`root = Col([Slider($v, 0, 100, 30, "Cap"), Text("raw=" + $v)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		got := tt.Texts()
		if !slices.Contains(got, "100") || !slices.Contains(got, "raw=100") {
			t.Fatalf("initial max bound want 100, got %q", got)
		}
		focusSlider(t, tt)
		tt.Key(0, ui.KeyLeft)
		got = tt.Texts()
		if !slices.Contains(got, "90") || !slices.Contains(got, "raw=90") {
			t.Fatalf("after KeyLeft from 100 on step 30 want 90, got %q", got)
		}
		tt.Key(0, ui.KeyRight)
		got = tt.Texts()
		if !slices.Contains(got, "100") || !slices.Contains(got, "raw=100") {
			t.Fatalf("after KeyRight from 90 on step 30 want 100, got %q", got)
		}
	})

	t.Run("decimal-step-no-float-drift", func(t *testing.T) {
		view := statementView(t,
			`$r = 0.3`,
			`root = Col([Slider($r, 0, 1, 0.1, "Ratio"), Text("raw=" + $r)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		got := tt.Texts()
		if !slices.Contains(got, "0.3") || !slices.Contains(got, "raw=0.3") {
			t.Fatalf("initial decimal want 0.3, got %q", got)
		}
		focusSlider(t, tt)
		tt.Key(0, ui.KeyRight)
		got = tt.Texts()
		if !slices.Contains(got, "0.4") || !slices.Contains(got, "raw=0.4") {
			t.Fatalf("after KeyRight from 0.3 want 0.4, got %q", got)
		}
		tt.Key(0, ui.KeyLeft)
		got = tt.Texts()
		if !slices.Contains(got, "0.3") || !slices.Contains(got, "raw=0.3") {
			t.Fatalf("after KeyLeft back to 0.3 want 0.3, got %q", got)
		}
	})
}

func TestSliderDragResetAndExternalWriteConsistency(t *testing.T) {
	view := statementView(t,
		`$v = 37`,
		`root = Col([Slider($v, 0, 100, 10, "Amount"), Text("raw=" + $v), Text("double=" + ($v * 2)), Button("Write 53", @Set($v, 53)), Button("Reset", @Reset($v))])`,
	)
	tt, _ := shown(t, view, 640, nil)
	got := tt.Texts()
	if !slices.Contains(got, "37") || !slices.Contains(got, "raw=37") || !slices.Contains(got, "double=74") {
		t.Fatalf("initial state mismatch: %q", got)
	}

	r := sliderInfo(t, tt, "Amount").Bounds
	fromX := r.X + 8 + (r.W-16)*0.37
	toX := r.X + 8 + (r.W-16)*0.62
	tt.Drag(ui.Point{X: fromX, Y: r.Center().Y}, ui.Point{X: toX, Y: r.Center().Y})
	got = tt.Texts()
	if !slices.Contains(got, "60") || !slices.Contains(got, "raw=60") || !slices.Contains(got, "double=120") || !strings.Contains(texts(tt), "raw=60") {
		t.Fatalf("after drag to 62%% want snapped 60, got %q", got)
	}
	if info := sliderInfo(t, tt, "Amount"); info.Now != 60 {
		t.Fatalf("slider Now after drag = %v, want 60", info.Now)
	}

	if err := tt.Click("Reset"); err != nil {
		t.Fatalf("click Reset: %v", err)
	}
	got = tt.Texts()
	if !slices.Contains(got, "37") || !slices.Contains(got, "raw=37") || !slices.Contains(got, "double=74") {
		t.Fatalf("after Reset want original 37, got %q", got)
	}
	if info := sliderInfo(t, tt, "Amount"); info.Now != 37 {
		t.Fatalf("slider Now after Reset = %v, want 37", info.Now)
	}

	if err := tt.Click("Write 53"); err != nil {
		t.Fatalf("click Write 53: %v", err)
	}
	got = tt.Texts()
	if !slices.Contains(got, "53") || !slices.Contains(got, "raw=53") || !slices.Contains(got, "double=106") {
		t.Fatalf("after external @Set(53) want 53, got %q", got)
	}
	if info := sliderInfo(t, tt, "Amount"); info.Now != 53 {
		t.Fatalf("slider Now after external write = %v, want 53", info.Now)
	}

	focusSlider(t, tt)
	tt.Key(0, ui.KeyRight)
	got = tt.Texts()
	if !slices.Contains(got, "60") || !slices.Contains(got, "raw=60") || !slices.Contains(got, "double=120") {
		t.Fatalf("after KeyRight from external 53 want 60, got %q", got)
	}

	if err := tt.Click("Reset"); err != nil {
		t.Fatalf("click Reset second time: %v", err)
	}
	got = tt.Texts()
	if !slices.Contains(got, "37") || !slices.Contains(got, "raw=37") {
		t.Fatalf("after second Reset want 37, got %q", got)
	}
	assertCleanReactive(t, tt)
}

func TestSliderDragReachesNonDivisibleUpperBound(t *testing.T) {
	view := statementView(t,
		`$v = 0`,
		`root = Col([Slider($v, 0, 100, 30, "Cap"), Text("raw=" + $v)])`,
	)
	tt, _ := shown(t, view, 640, nil)
	r := sliderInfo(t, tt, "Cap").Bounds
	tt.ClickAt(ui.Point{X: r.X + r.W - 8, Y: r.Center().Y})
	got := tt.Texts()
	if !slices.Contains(got, "100") || !slices.Contains(got, "raw=100") {
		t.Fatalf("drag to right end on step 30 want 100, got %q", got)
	}
	tt.ClickAt(ui.Point{X: r.X + 8 + (r.W-16)*0.32, Y: r.Center().Y})
	got = tt.Texts()
	if !slices.Contains(got, "30") || !slices.Contains(got, "raw=30") {
		t.Fatalf("drag to 32%% on step 30 want 30, got %q", got)
	}
}

func TestSliderContinuousAndOutOfRangeBounds(t *testing.T) {
	t.Run("continuous-slider-preserves-value", func(t *testing.T) {
		view := statementView(t,
			`$v = 3.75`,
			`root = Col([Slider($v, 0, 10, null, "Free"), Text("raw=" + $v)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		got := tt.Texts()
		if !slices.Contains(got, "3.75") || !slices.Contains(got, "raw=3.75") {
			t.Fatalf("continuous initial want 3.75, got %q", got)
		}
		focusSlider(t, tt)
		tt.Key(0, ui.KeyEnd)
		got = tt.Texts()
		if !slices.Contains(got, "10") || !slices.Contains(got, "raw=10") {
			t.Fatalf("continuous KeyEnd want 10, got %q", got)
		}
	})

	t.Run("out-of-range-not-mutated-on-mount-but-commits-on-user-action", func(t *testing.T) {
		view := statementView(t,
			`$v = 150`,
			`root = Col([Slider($v, 0, 100, 10, "Capped"), Text("raw=" + $v)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		got := tt.Texts()
		if !slices.Contains(got, "100") || !slices.Contains(got, "raw=150") {
			t.Fatalf("out-of-range mount should clamp slider to 100 without mutating state 150, got %q", got)
		}
		focusSlider(t, tt)
		tt.Key(0, ui.KeyEnd)
		got = tt.Texts()
		if !slices.Contains(got, "100") || !slices.Contains(got, "raw=100") {
			t.Fatalf("KeyEnd from out-of-range should commit 100, got %q", got)
		}
	})
}

func TestSliderFinePrecisionNonZeroAndAdjacentSteps(t *testing.T) {
	t.Run("tiny-stepped-values-nonzero-and-distinguishable", func(t *testing.T) {
		view := statementView(t,
			`$v = 0.00000015`,
			`root = Col([Slider($v, 0, 0.000001, 0.0000001, "Fine"), Text("raw=" + $v)])`,
		)
		tt, _ := shown(t, view, 640, nil)
		got := tt.Texts()
		if !slices.Contains(got, "1.5e-7") || slices.Contains(got, "0") {
			t.Fatalf("tiny off-grid value should display 1.5e-7 rather than 0, got %q", got)
		}
		focusSlider(t, tt)
		tt.Key(0, ui.KeyRight)
		got = tt.Texts()
		if !slices.Contains(got, "2e-7") {
			t.Fatalf("after KeyRight from 1.5e-7 want 2e-7, got %q", got)
		}
		tt.Key(0, ui.KeyLeft)
		got = tt.Texts()
		if !slices.Contains(got, "1e-7") {
			t.Fatalf("after KeyLeft from 2e-7 want 1e-7, got %q", got)
		}
	})

	t.Run("high-precision-offset-adjacent-steps-distinguishable", func(t *testing.T) {
		view := statementView(t,
			`$v = 0.5000001`,
			`root = Col([Slider($v, 0.5, 0.500001, 0.0000001, "Offset")])`,
		)
		tt, _ := shown(t, view, 640, nil)
		got := tt.Texts()
		if !slices.Contains(got, "0.5000001") {
			t.Fatalf("expected 0.5000001 in %q", got)
		}
		focusSlider(t, tt)
		tt.Key(0, ui.KeyRight)
		got = tt.Texts()
		if !slices.Contains(got, "0.5000002") {
			t.Fatalf("expected distinct adjacent step 0.5000002 in %q", got)
		}
	})

	t.Run("tiny-continuous-value-not-rounded-to-zero", func(t *testing.T) {
		view := statementView(t,
			`$v = 0.00025`,
			`$w = 0.00000001`,
			`root = Col([Slider($v, 0, 0.001, null, "Small"), Slider($w, 0, 0.001, null, "Tiny")])`,
		)
		tt, _ := shown(t, view, 640, nil)
		got := tt.Texts()
		if !slices.Contains(got, "0.00025") || !slices.Contains(got, "1e-8") {
			t.Fatalf("tiny continuous values collapsed to zero: %q", got)
		}
	})
}

func buildViewJSON(t *testing.T, created []string, updates ...[]string) string {
	t.Helper()
	msgs := []map[string]any{
		{
			"version": genui.TargetA2UIVersion,
			"createSurface": map[string]any{
				"surfaceId":  "view",
				"catalogId":  genui.StatementCatalogID,
				"components": created,
			},
		},
	}
	for _, batch := range updates {
		msgs = append(msgs, map[string]any{
			"version": genui.TargetA2UIVersion,
			"updateComponents": map[string]any{
				"surfaceId":  "view",
				"components": batch,
			},
		})
	}
	raw, err := json.Marshal(map[string]any{
		"version":  genui.StatementViewVersion,
		"language": genui.StatementLanguage,
		"sources":  map[string]any{},
		"a2ui":     msgs,
	})
	if err != nil {
		t.Fatalf("marshal view: %v", err)
	}
	return string(raw)
}

func TestSliderAdoptSessionPreservesReachableUpperBound(t *testing.T) {
	created := []string{
		`$v = 0`,
		`root = Col([ctl, Text("raw=" + $v)])`,
		`ctl = Slider($v, 0, 100, 30, "Cap")`,
	}
	s1, err := nativegenui.Open(buildViewJSON(t, created))
	if err != nil {
		t.Fatalf("open initial view: %v", err)
	}
	reading := &nativegenui.Reading{}
	reading.Load(s1)
	tt := ui.NewTester(reading.View, 640, 480)
	t.Cleanup(tt.Close)

	focusSlider(t, tt)
	tt.Key(0, ui.KeyEnd)
	if got := tt.Texts(); !slices.Contains(got, "100") || !slices.Contains(got, "raw=100") {
		t.Fatalf("expected user-selected upper bound 100, got %q", got)
	}

	s2, err := nativegenui.Open(buildViewJSON(t, created, []string{`root = Col([ctl, Text("migrated=" + $v)])`}))
	if err != nil {
		t.Fatalf("open updated view: %v", err)
	}
	reading.Load(s2)
	tt.Frame()
	if got := tt.Texts(); !slices.Contains(got, "100") || !slices.Contains(got, "migrated=100") {
		t.Fatalf("reachable non-divisible upper bound 100 was reset on migration: %q", got)
	}

	s3, err := nativegenui.Open(buildViewJSON(t, created, []string{
		`ctl = Slider($v, 0, 100, 30, "Cap")`,
		`root = Col([ctl, Text("after=" + $v)])`,
	}, []string{
		`ctl = Slider($v, 0, 120, 30, "Cap")`,
	}))
	if err != nil {
		t.Fatalf("open off-step updated view: %v", err)
	}
	reading.Load(s3)
	tt.Frame()
	if got := tt.Texts(); slices.Contains(got, "after=100") || !slices.Contains(got, "after=0") {
		t.Fatalf("value 100 should reset once max changes to 120 and 100 is off-step, got %q", got)
	}
}
