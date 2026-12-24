package nativegenui_test

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativegenui"
)

func TestLayoutV1LeavesPlainSourceTextUnframed(t *testing.T) {
	view := statementView(t, `root = Col([Source(["s"], [Text("Figures stay in the reading flow")])])`)
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "")
	v0, _ := shown(t, view, 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) {
			_ = n
		}
	})
	base, ok := v0.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("V0 did not show the source text")
	}
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "v1")
	v1, text := shown(t, view, 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) {
			_ = n
		}
	})
	if !strings.Contains(text, "Figures stay in the reading flow") {
		t.Fatalf("V1 hid the source text:\n%s", text)
	}
	got, ok := v1.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("V1 did not show the source text")
	}
	if got.X >= base.X {
		t.Fatalf("V1 text starts at %v, V0 starts at %v; plain source text should lose the card inset", got.X, base.X)
	}
}

func TestLayoutV1KeepsGroupedComparisonFramed(t *testing.T) {
	view := statementView(t, `root = Col([Source(["s"], [Grid([Card([Text("Left")]), Card([Text("Right")])], 2, 160, 2)])])`)
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "")
	v0, _ := shown(t, view, 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	base, ok := v0.Find("Left")
	if !ok {
		t.Fatal("V0 did not show the comparison")
	}
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "v1")
	v1, _ := shown(t, view, 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := v1.Find("Left")
	if !ok {
		t.Fatal("V1 did not show the comparison")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("V1 comparison starts at %v, V0 at %v; grouped comparison should stay framed", got.X, base.X)
	}
}

func TestLayoutV1StillOffersSources(t *testing.T) {
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "v1")
	view := statementView(t, `root = Col([Source(["s"], [Text("Figures")])])`)
	var offered []string
	_, text := shown(t, view, 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) {
			offered = n.Sources
		}
	})
	if len(offered) != 1 || offered[0] != "s" || !strings.Contains(text, "Figures") {
		t.Fatalf("offered %v, shown:\n%s", offered, text)
	}
}

func TestLayoutV2RightAlignsAmountColumns(t *testing.T) {
	stmt := `root = Col([Table(["Item", "Amount"], [["Cable", "6,000 元"], ["Install", "12,000 元"]])])`
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "")
	v0, _ := shown(t, statementView(t, stmt), 640, nil)
	short0, ok := v0.Find("6,000 元")
	if !ok {
		t.Fatal("V0 missing amount")
	}
	long0, ok := v0.Find("12,000 元")
	if !ok {
		t.Fatal("V0 missing longer amount")
	}
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "v2")
	v2, text := shown(t, statementView(t, stmt), 640, nil)
	if !strings.Contains(text, "Amount（元）") {
		t.Fatalf("V2 header missing unit:\n%s", text)
	}
	short, ok := v2.Find("6,000 元")
	if !ok {
		t.Fatal("V2 missing amount")
	}
	long, ok := v2.Find("12,000 元")
	if !ok {
		t.Fatal("V2 missing longer amount")
	}
	if abs(int(short.X+short.W)-int(long.X+long.W)) > 1 {
		t.Errorf("V2 amount cells end at %v and %v", short.X+short.W, long.X+long.W)
	}
	if abs(int(short0.X+short0.W)-int(long0.X+long0.W)) <= 1 && abs(int(short.X)-int(short0.X)) <= 1 {
		t.Log("V0 already right-aligned these amounts")
	}
}

func TestLayoutV2ReadsTextAmountCells(t *testing.T) {
	stmt := `root = Col([Table(["Item", "Saved"], [["Cable", Text("1.89 秒")], ["Install", Text("13.7 秒")]])])`
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "v2")
	v2, text := shown(t, statementView(t, stmt), 640, nil)
	if !strings.Contains(text, "Saved（秒）") {
		t.Fatalf("V2 header missing unit from Text cells:\n%s", text)
	}
	short, ok := v2.Find("1.89 秒")
	if !ok {
		t.Fatal("V2 missing short Text amount")
	}
	long, ok := v2.Find("13.7 秒")
	if !ok {
		t.Fatal("V2 missing longer Text amount")
	}
	if abs(int(short.X+short.W)-int(long.X+long.W)) > 1 {
		t.Errorf("V2 Text amount cells end at %v and %v", short.X+short.W, long.X+long.W)
	}
}

func TestDefaultLayoutStaysV0(t *testing.T) {
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "unexpected")
	view := statementView(t, `root = Col([Source(["s"], [Text("Figures stay in the reading flow")])])`)
	got, _ := shown(t, view, 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	t.Setenv("MARKGOGO_GENUI_LAYOUT", "")
	base, _ := shown(t, view, 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	a, ok := got.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("unknown layout hid the source text")
	}
	b, ok := base.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("default layout hid the source text")
	}
	if abs(int(a.X)-int(b.X)) > 1 {
		t.Fatalf("unknown layout starts at %v, default at %v", a.X, b.X)
	}
}
