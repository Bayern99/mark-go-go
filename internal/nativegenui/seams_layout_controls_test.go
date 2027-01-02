package nativegenui_test

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestExplicitWidthRowsDoNotAutoWrapMultiButtonChildren(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  string
	}{
		{"Row", `Row([Button("Alpha"), Button("Bravo"), Button("Charlie")], gap: 2, width: 300)`},
		{"BoxRowNamed", `Box([Button("Alpha"), Button("Bravo"), Button("Charlie")], direction: "row", gap: 2, width: 300)`},
		{"BoxRowPositional", `Box([Button("Alpha"), Button("Bravo"), Button("Charlie")], "row", 2, 0, null, null, false, 300)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := shownSized(t, statementView(t, `root = Col([`+tc.row+`])`), 380, 600)
			a := accessBounds(t, tt, "Alpha")
			b := accessBounds(t, tt, "Bravo")
			c := accessBounds(t, tt, "Charlie")
			assertSameLine(t, "Alpha", a, "Bravo", b)
			assertSameLine(t, "Bravo", b, "Charlie", c)
			if b.X < a.X+a.W-0.5 || c.X < b.X+b.W-0.5 {
				t.Fatalf("buttons not ordered left to right: a=%+v b=%+v c=%+v", a, b, c)
			}
			for _, label := range []string{"Alpha", "Bravo", "Charlie"} {
				assertInViewport(t, label, accessBounds(t, tt, label), 380, 1)
			}
		})
	}
}

func TestExplicitWidthRowWithoutWidthStillAutoWrapsMultiButtonChildren(t *testing.T) {
	tt := shownSized(t, statementView(t,
		`root = Col([Row([Button("Alpha"), Button("Bravo"), Button("Charlie")], gap: 2)], width: 120)`), 380, 600)
	a := accessBounds(t, tt, "Alpha")
	b := accessBounds(t, tt, "Bravo")
	if b.Y <= a.Y {
		t.Fatalf("control Row without width should auto-wrap buttons: a=%+v b=%+v", a, b)
	}
}

func TestBoxRowWrapsFlexColumnsInNarrowViewportAndKeepsDesktopRow(t *testing.T) {
	stmts := []string{
		`root = Col([Box([Col([Title("68.50"), Text("Subtotal")], flex: 1), Col([Title("140.25"), Text("Total")], flex: 1)], direction: "row", gap: 3)])`,
	}
	narrow := shownSized(t, statementView(t, stmts...), 380, 900)
	assertNoViewportOverflow(t, narrow, 380)
	left := accessBounds(t, narrow, "68.50")
	right := accessBounds(t, narrow, "140.25")
	assertInViewport(t, "left column", left, 380, 200)
	assertInViewport(t, "right column", right, 380, 200)
	if right.Y < left.Y+left.H-0.5 {
		t.Fatalf("Box(direction: row) flex columns did not stack at 380: left=%+v right=%+v", left, right)
	}
	if leftDiff := right.X - left.X; leftDiff < -1 || leftDiff > 1 {
		t.Fatalf("stacked Box columns do not share left edge: left=%+v right=%+v", left, right)
	}

	desktop := shownSized(t, statementView(t, stmts...), 720, 900)
	assertNoViewportOverflow(t, desktop, 720)
	dLeft := accessBounds(t, desktop, "68.50")
	dRight := accessBounds(t, desktop, "140.25")
	assertSameLine(t, "left column", dLeft, "right column", dRight)
	if dRight.X < dLeft.X+dLeft.W-0.5 {
		t.Fatalf("Box(direction: row) flex columns not side by side at 720: left=%+v right=%+v", dLeft, dRight)
	}
}

func TestBoxRowWithExplicitWidthDoesNotWrapFlexColumns(t *testing.T) {
	tt := shownSized(t, statementView(t,
		`root = Col([Box([Col([Title("68.50"), Text("Subtotal")], flex: 1), Col([Title("140.25"), Text("Total")], flex: 1)], direction: "row", gap: 3, width: 340)])`), 380, 900)
	left := accessBounds(t, tt, "68.50")
	right := accessBounds(t, tt, "140.25")
	assertSameLine(t, "left column", left, "right column", right)
}

func TestDynamicPressablePopoverTriggerAcrossReactiveActionUpdates(t *testing.T) {
	tt := shownSized(t, statementView(t,
		`$armed = false`,
		`$n = 0`,
		`tile = Pressable([Text("DynTileLabel")], $armed ? @Set($n, $n + 1) : null, padding: 2)`,
		`root = Col([Popover(tile, [Text("DynPopoverBody")]), Button("ToggleArmed", @Set($armed, !$armed)), Text("N:" + $n), Text("ARMED:" + $armed)])`,
	), 720, 600)

	assertClosed := func(wantN string) {
		t.Helper()
		got := texts(tt)
		if strings.Contains(got, "DynPopoverBody") || !strings.Contains(got, wantN) {
			t.Fatalf("expected closed popover with %s, got:\n%s", wantN, got)
		}
	}
	assertOpen := func(wantN string) {
		t.Helper()
		got := texts(tt)
		if !strings.Contains(got, "DynPopoverBody") || !strings.Contains(got, wantN) {
			t.Fatalf("expected open popover with %s, got:\n%s", wantN, got)
		}
	}
	clickTile := func() {
		t.Helper()
		if err := tt.Click("DynTileLabel"); err != nil {
			t.Fatalf("click DynTileLabel: %v", err)
		}
		tt.Frame()
		tt.Frame()
	}

	assertClosed("N:0")
	clickTile()
	assertOpen("N:0")
	clickTile()
	assertClosed("N:0")

	if err := tt.Click("ToggleArmed"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	clickTile()
	assertOpen("N:1")
	clickTile()
	assertClosed("N:2")

	if err := tt.Click("ToggleArmed"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	clickTile()
	assertOpen("N:2")
	clickTile()
	assertClosed("N:2")
}

func TestDynamicPressablePopoverTriggerInitiallyArmedThenNull(t *testing.T) {
	tt := shownSized(t, statementView(t,
		`$armed = true`,
		`$n = 0`,
		`tile = Pressable([Text("DynArmedTile")], $armed ? @Set($n, $n + 1) : null, padding: 2)`,
		`root = Col([Popover(tile, [Text("ArmedPopoverBody")]), Button("DisarmTile", @Set($armed, false)), Text("N:" + $n)])`,
	), 720, 600)

	if err := tt.Click("DynArmedTile"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := texts(tt); !strings.Contains(got, "N:1") || !strings.Contains(got, "ArmedPopoverBody") {
		t.Fatalf("initial armed click must run action and open popover:\n%s", got)
	}

	if err := tt.Click("DynArmedTile"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := texts(tt); strings.Contains(got, "ArmedPopoverBody") || !strings.Contains(got, "N:2") {
		t.Fatalf("second armed click must run action and close popover:\n%s", got)
	}

	if err := tt.Click("DisarmTile"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if err := tt.Click("DynArmedTile"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := texts(tt); !strings.Contains(got, "ArmedPopoverBody") || !strings.Contains(got, "N:2") {
		t.Fatalf("disarmed click while closed must open popover without action:\n%s", got)
	}
	if err := tt.Click("DynArmedTile"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := texts(tt); strings.Contains(got, "ArmedPopoverBody") || !strings.Contains(got, "N:2") {
		t.Fatalf("disarmed click while open must close popover without action:\n%s", got)
	}
}

func TestStaticActionlessPressableRemainsNonInteractiveOutsidePopover(t *testing.T) {
	plain := shownSized(t, statementView(t,
		`root = Table(["Action"], [[Pressable([Text("StaticCellTile")], null)]])`,
	), 720, 600)
	if _, ok := plain.AccessByRole(ui.RoleButton, "StaticCellTile"); ok {
		t.Fatal("static actionless Pressable inside table cell must stay non-interactive")
	}

	tt := shownSized(t, statementView(t,
		`root = Col([Popover(Pressable([Text("StaticPopTile")], null), [Text("StaticPopBody")])])`,
	), 720, 600)
	if err := tt.Click("StaticPopTile"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := texts(tt); !strings.Contains(got, "StaticPopBody") {
		t.Fatalf("static Popover(Pressable(null)) must toggle open:\n%s", got)
	}
	if err := tt.Click("StaticPopTile"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := texts(tt); strings.Contains(got, "StaticPopBody") {
		t.Fatalf("static Popover(Pressable(null)) second click must toggle closed:\n%s", got)
	}
}
