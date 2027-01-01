package nativegenui_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func assertControlsFitHorizontally(t *testing.T, tt *ui.Tester, width int) {
	t.Helper()
	tree := tt.Access()
	all := tt.AccessAll()
	n := min(len(tree.Nodes), len(all))
	rootScroll := -1
	for i := 0; i < n; i++ {
		if all[i].Role == ui.RoleScroll {
			rootScroll = i
			break
		}
	}
	skip := func(idx int) bool {
		for p := tree.Nodes[idx].Parent; p >= 0 && p < n; p = tree.Nodes[p].Parent {
			r := all[p].Role
			if r == ui.RoleTable || (r == ui.RoleScroll && p != rootScroll) {
				return true
			}
		}
		return false
	}
	for i := 0; i < n; i++ {
		if skip(i) {
			continue
		}
		switch all[i].Role {
		case ui.RoleButton, ui.RoleTextField, ui.RoleCheckBox, ui.RoleRadio,
			ui.RoleMenuButton, ui.RolePopUpButton, ui.RoleSlider, ui.RoleLink,
			ui.RoleSwitch, ui.RoleTab:
		default:
			continue
		}
		raw := tree.Nodes[i].Bounds
		fb := ui.Rect{X: float32(raw.X), Y: float32(raw.Y), W: float32(raw.W), H: float32(raw.H)}
		vb := all[i].Bounds
		if fb.W < 1 || fb.H < 1 {
			t.Fatalf("control %q has zero size %+v at width %d", all[i].Name, fb, width)
		}
		if fb.X < -1 || fb.X+fb.W > float32(width)+1.5 || vb.W < fb.W-2 {
			t.Fatalf("control %q clipped or outside viewport: full=%+v visible=%+v width=%d", all[i].Name, fb, vb, width)
		}
	}
}

func TestSmallHeightBoxKeepsWrappedSegmentedControlVisible(t *testing.T) {
	stmts := []string{
		`$tab = "one"`,
		`root = Box([Row([Icon("compass", "lg"), Title("Harbor Guide", "xl"), Spacer(), SegmentedControl($tab, ["Alpha", "Bravo", "Charlie", "Delta"], false)], 2, "center")], "col", 2, 2, "#eef2ff", "md", true, null, 2)`,
	}
	for _, width := range []int{380, 720, 1080} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			tt := shownSized(t, statementView(t, stmts...), width, 900)
			assertNoViewportOverflow(t, tt, width)
			assertControlsFitHorizontally(t, tt, width)
			for _, label := range []string{"Alpha", "Bravo", "Charlie", "Delta"} {
				seg, ok := tt.AccessByRole(ui.RoleRadio, label)
				if !ok || seg.Offscreen || seg.Bounds.W < 40 {
					t.Fatalf("segment %q not fully visible at %d: ok=%v info=%+v", label, width, ok, seg)
				}
			}
			if err := tt.Click("Bravo"); err != nil {
				t.Fatalf("Bravo segment not clickable at %d: %v", width, err)
			}
		})
	}
}

func TestNarrowCenteredRailKeepsPressableButtonsUnclipped(t *testing.T) {
	stmts := []string{
		`$section = "mail"`,
		`rail = Col([Pressable([Col([Icon("inbox"), Text("Inbox")], align: "center")], @Set($section, "inbox"), padding: 2), Pressable([Col([Icon("folder"), Text("Files")], align: "center")], @Set($section, "files"), padding: 2)], width: 20, padding: 2, align: "center", background: "#1e293b")`,
		`root = Row([rail, Col([Text("Panel body")])], gap: 0, background: "#ffffff", radius: "lg")`,
	}
	for _, width := range []int{380, 720, 1080} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			tt := shownSized(t, statementView(t, stmts...), width, 900)
			assertNoViewportOverflow(t, tt, width)
			assertControlsFitHorizontally(t, tt, width)
			if err := tt.Click("Files"); err != nil {
				t.Fatalf("Files pressable not clickable at %d: %v", width, err)
			}
		})
	}
}

func TestCenteredColumnKeepsWideBoxChildrenInViewport(t *testing.T) {
	stmts := []string{
		`body = Col([Button("Open detail"), Table(["Region", "Segment", "Channel", "Quarter", "Amount", "Owner"], [["North", "Enterprise", "Direct", "Q1", "1200", "Team Alpha"]])], gap: 2)`,
		`card = Box([body], "col", 2, 4, "#f8fafc", "md", true)`,
		`root = Col([card, Text("Footer note")], align: "center")`,
	}
	for _, width := range []int{380, 720} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			tt := shownSized(t, statementView(t, stmts...), width, 900)
			assertControlsFitHorizontally(t, tt, width)
			if err := tt.Click("Open detail"); err != nil {
				t.Fatalf("Open detail not clickable at %d: %v", width, err)
			}
		})
	}
}

func TestSpacerToolbarRowWrapsButtonsInNarrowColumn(t *testing.T) {
	stmts := []string{
		`card = Col([Row([Badge("4.9 rating"), Spacer(), Button("Reserve coach")], align: "center")], width: 150, padding: 2, radius: "md", background: "#ffffff")`,
		`root = Col([card])`,
	}
	tt := shownSized(t, statementView(t, stmts...), 380, 900)
	assertControlsFitHorizontally(t, tt, 380)
	if err := tt.Click("Reserve coach"); err != nil {
		t.Fatalf("Reserve coach not clickable: %v", err)
	}
}

func TestRowWithTwoActionsWrapsPopoverTriggerWhole(t *testing.T) {
	stmts := []string{
		`root = Col([Row([Text("https://example.com/shared"), Button("Copy"), Popover(Button("QR"), [Text("Scan")])], align: "center")], width: 88, padding: 4)`,
	}
	for _, width := range []int{380, 1080} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			tt := shownSized(t, statementView(t, stmts...), width, 900)
			assertControlsFitHorizontally(t, tt, width)
		})
	}
}

func TestRowRepeatedNamedPressableWrapsLikeIndependentPressables(t *testing.T) {
	collect := func(t *testing.T, stmts ...string) []ui.Rect {
		t.Helper()
		tt := shownSized(t, statementView(t, stmts...), 240, 600)
		var rects []ui.Rect
		for _, info := range tt.AccessAll() {
			if info.Name == "Action item" {
				rects = append(rects, info.Bounds)
			}
		}
		if len(rects) != 3 {
			t.Fatalf("expected 3 pressable labels, got %d (%+v); texts=%v", len(rects), rects, tt.Texts())
		}
		return rects
	}
	shared := collect(t,
		`p = Pressable([Text("Action item")], null)`,
		`root = Col([Row([p, p, p])])`,
	)
	independent := collect(t,
		`root = Col([Row([Pressable([Text("Action item")], null), Pressable([Text("Action item")], null), Pressable([Text("Action item")], null)])])`,
	)
	for i := range shared {
		if shared[i] != independent[i] {
			t.Fatalf("pressable %d bounds differ: shared=%+v independent=%+v (all shared=%+v)", i, shared[i], independent[i], shared)
		}
	}
	if shared[0].Y == shared[1].Y && shared[1].Y == shared[2].Y {
		t.Fatalf("expected narrow row to wrap pressables onto multiple lines, all at y=%v", shared[0].Y)
	}
}

func TestFlexShareColumnsKeepKPIColumnsSideBySideAtDesktop(t *testing.T) {
	cols := `Col([Title("68.50"), Text("Subtotal")], flex: 1), Col([Title("140.25"), Text("Total")], flex: 1), Col([Title("9.25"), Text("Tax")], flex: 1), Col([Title("218.00"), Text("Grand total")], flex: 1)`
	for _, tc := range []struct {
		name  string
		items string
		want  int
	}{
		{"three", `Col([Title("68.50"), Text("Subtotal")], flex: 1), Col([Title("140.25"), Text("Total")], flex: 1), Col([Title("9.25"), Text("Tax")], flex: 1)`, 3},
		{"four", cols, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stmts := []string{`root = Row([` + tc.items + `], gap: 3)`}
			tt := shownSized(t, statementView(t, stmts...), 720, 900)
			assertNoViewportOverflow(t, tt, 720)
			labels := []string{"68.50", "140.25", "9.25", "218.00"}[:tc.want]
			first := accessBounds(t, tt, labels[0])
			for _, lbl := range labels[1:] {
				b := accessBounds(t, tt, lbl)
				assertSameLine(t, labels[0], first, lbl, b)
			}
		})
	}
	narrow := shownSized(t, statementView(t,
		`root = Row([`+cols+`], gap: 3)`), 380, 900)
	assertNoViewportOverflow(t, narrow, 380)
	assertControlsFitHorizontally(t, narrow, 380)
	if !strings.Contains(strings.Join(narrow.Texts(), " "), "Grand total") {
		t.Fatal("missing KPI labels at 380")
	}
}
