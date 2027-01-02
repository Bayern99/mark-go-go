package nativegenui_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func findTableAccess(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	for _, el := range tt.AccessAll() {
		if el.Role == ui.RoleTable {
			return el
		}
	}
	t.Fatalf("missing RoleTable in %v", tt.Texts())
	return ui.AccessInfo{}
}

func findTableScrollerNear(tt *ui.Tester, table ui.Rect) (ui.Rect, bool) {
	var best ui.Rect
	found := false
	for _, el := range tt.AccessAll() {
		if el.Role != ui.RoleScroll || el.Bounds.W <= 0 || el.Bounds.H <= 0 {
			continue
		}
		if el.Bounds.Y <= table.Y+4 && el.Bounds.Y+el.Bounds.H >= table.Y+table.H-4 {
			if !found || el.Bounds.W < best.W {
				best = el.Bounds
				found = true
			}
		}
	}
	return best, found
}

func assertNoSortTriggered(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for _, el := range tt.AccessAll() {
		if el.Role == ui.RoleColumnHeader && el.Sort != ui.SortNone {
			t.Fatalf("column header %q unexpectedly sorted (%v) after row action click", el.Name, el.Sort)
		}
	}
}

func assertLayoutButtonPositive(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	box, ok := tt.Find(label)
	if !ok || box.W <= 0 || box.H <= 0 {
		t.Fatalf("button %q missing or collapsed in layout: ok=%v box=%+v", label, ok, box)
	}
	return box
}

func clickTableButton(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	table := findTableAccess(t, tt)
	if table.Bounds.W <= 100 || table.Bounds.H <= 60 {
		t.Fatalf("RoleTable collapsed: %+v", table.Bounds)
	}
	layoutBox := assertLayoutButtonPositive(t, tt, label)
	info, ok := tt.AccessNamed(label)
	if !ok {
		t.Fatalf("missing accessible button %q in %v", label, tt.Texts())
	}
	scroller, hasScroll := findTableScrollerNear(tt, table.Bounds)
	if info.Offscreen || info.Bounds.W < layoutBox.W-1 || info.Bounds.H <= 0 {
		if !hasScroll {
			t.Fatalf("button %q is clipped or offscreen (shown=%+v layout=%+v) without a horizontal table scroller", label, info.Bounds, layoutBox)
		}
		tt.Scroll(ui.Point{X: scroller.X + scroller.W/2, Y: scroller.Y + scroller.H/2}, 4000, 0)
		tt.Frame()
		tt.Frame()
		layoutBox = assertLayoutButtonPositive(t, tt, label)
		info, ok = tt.AccessNamed(label)
		if !ok || info.Offscreen || info.Bounds.W < layoutBox.W-1 || info.Bounds.H <= 0 {
			t.Fatalf("button %q remained clipped or unreachable after scrolling scroller %+v: ok=%v offscreen=%v shown=%+v layout=%+v", label, scroller, ok, info.Offscreen, info.Bounds, layoutBox)
		}
	}
	btn := info.Bounds
	if hasScroll {
		if clipped := btn.Intersect(scroller); clipped.W > 0 && clipped.H > 0 {
			btn = clipped
		}
	}
	tt.ClickAt(ui.Point{X: btn.X + btn.W/2, Y: btn.Y + btn.H/2})
	tt.Frame()
	tt.Frame()
}

func TestWideTableNeverCollapsesAndRowActionsRemainClickableAcrossViewports(t *testing.T) {
	wideTableSingleBtn := `Table(["ID", "Service", "Owner", "Region", "Latency", "Status", "Actions"], [` +
		`["SVC-01", "Auth API", "Ada", "us-east", "18 ms", Badge("Healthy", "success"), Button("Remove Alpha", @Set($picked, "remove-alpha"))],` +
		`["SVC-02", "Billing", "Grace", "eu-west", "42 ms", Badge("Degraded", "warning"), Button("Remove Beta", @Set($picked, "remove-beta"))]` +
		`])`
	wideTableMultiBtn := `Table(["ID", "Service", "Owner", "Region", "Latency", "Status", "Actions"], [` +
		`["SVC-01", "Auth API", "Ada", "us-east", "18 ms", Badge("Healthy", "success"), Row([Button("Edit Alpha", @Set($picked, "edit-alpha")), Button("Delete Alpha", @Set($picked, "delete-alpha"))], 1)],` +
		`["SVC-02", "Billing", "Grace", "eu-west", "42 ms", Badge("Degraded", "warning"), Row([Button("Edit Beta", @Set($picked, "edit-beta")), Button("Delete Beta", @Set($picked, "delete-beta"))], 1)]` +
		`])`

	cases := []struct {
		name               string
		statements         []string
		toggleButton       string
		buttons            []string
		clickButton        string
		wantState          string
		visibleWithoutScrl map[int]bool
	}{
		{
			name: "Box align start with single row Button",
			statements: []string{
				`$picked = "none"`,
				`root = Col([Box([` + wideTableSingleBtn + `], "col", 0, 0, null, null, false, null, null, null, "start"), Text("PICKED:" + $picked)])`,
			},
			buttons:            []string{"Remove Alpha", "Remove Beta"},
			clickButton:        "Remove Alpha",
			wantState:          "PICKED:remove-alpha",
			visibleWithoutScrl: map[int]bool{720: true, 1080: true},
		},
		{
			name: "Box default with Row of two action Buttons",
			statements: []string{
				`$picked = "none"`,
				`root = Col([Box([` + wideTableMultiBtn + `]), Text("PICKED:" + $picked)])`,
			},
			buttons:            []string{"Edit Alpha", "Delete Alpha", "Edit Beta", "Delete Beta"},
			clickButton:        "Delete Alpha",
			wantState:          "PICKED:delete-alpha",
			visibleWithoutScrl: map[int]bool{1080: true},
		},
		{
			name: "Col align start with single row Button",
			statements: []string{
				`$picked = "none"`,
				`root = Col([Col([` + wideTableSingleBtn + `], 2, "start"), Text("PICKED:" + $picked)])`,
			},
			buttons:            []string{"Remove Alpha", "Remove Beta"},
			clickButton:        "Remove Beta",
			wantState:          "PICKED:remove-beta",
			visibleWithoutScrl: map[int]bool{720: true, 1080: true},
		},
		{
			name: "Dynamic ternary initially hidden then shown",
			statements: []string{
				`$show = false`,
				`$picked = "none"`,
				`root = Col([Button("Show Table", @Set($show, true)), $show ? ` + wideTableMultiBtn + ` : Text("Empty"), Text("PICKED:" + $picked)])`,
			},
			toggleButton:       "Show Table",
			buttons:            []string{"Edit Alpha", "Delete Alpha", "Edit Beta", "Delete Beta"},
			clickButton:        "Delete Beta",
			wantState:          "PICKED:delete-beta",
			visibleWithoutScrl: map[int]bool{1080: true},
		},
		{
			name: "Dynamic ternary inside Box align start",
			statements: []string{
				`$show = false`,
				`$picked = "none"`,
				`root = Col([Button("Show Table", @Set($show, true)), Box([$show ? ` + wideTableSingleBtn + ` : Text("Empty")], "col", 0, 0, null, null, false, null, null, null, "start"), Text("PICKED:" + $picked)])`,
			},
			toggleButton:       "Show Table",
			buttons:            []string{"Remove Alpha", "Remove Beta"},
			clickButton:        "Remove Alpha",
			wantState:          "PICKED:remove-alpha",
			visibleWithoutScrl: map[int]bool{720: true, 1080: true},
		},
		{
			name: "Side by side Row sidebarBox and mainTableBox",
			statements: []string{
				`$picked = "none"`,
				`sidebarBox = Box([Title("Filters", "sm"), Text("Active services")], "col", 2, 2, "surface", "md", true, 160)`,
				`mainTableBox = Box([` + wideTableMultiBtn + `], "col", 2, 0, null, null, false, null, null, 1)`,
				`root = Col([Row([sidebarBox, mainTableBox], 3, "start"), Text("PICKED:" + $picked)])`,
			},
			buttons:     []string{"Edit Alpha", "Delete Alpha", "Edit Beta", "Delete Beta"},
			clickButton: "Delete Alpha",
			wantState:   "PICKED:delete-alpha",
		},
		{
			name: "Direct Table beside sidebarBox in Row",
			statements: []string{
				`$picked = "none"`,
				`sidebarBox = Box([Title("Nav", "sm"), Text("Summary")], "col", 2, 2, "surface", "md", true, 150)`,
				`root = Col([Row([sidebarBox, ` + wideTableSingleBtn + `], 3, "start"), Text("PICKED:" + $picked)])`,
			},
			buttons:     []string{"Remove Alpha", "Remove Beta"},
			clickButton: "Remove Alpha",
			wantState:   "PICKED:remove-alpha",
		},
		{
			name: "Box row wrapping wide Table",
			statements: []string{
				`$picked = "none"`,
				`root = Col([Box([` + wideTableSingleBtn + `], "row", 0, 0), Text("PICKED:" + $picked)])`,
			},
			buttons:            []string{"Remove Alpha", "Remove Beta"},
			clickButton:        "Remove Beta",
			wantState:          "PICKED:remove-beta",
			visibleWithoutScrl: map[int]bool{720: true, 1080: true},
		},
		{
			name: "Compact 7-column Table with Edit and Delete fits at 720",
			statements: []string{
				`$picked = "none"`,
				`root = Col([Box([Table(["ID", "Svc", "Owner", "Zone", "p95", "State", "Actions"], [` +
					`["S1", "Auth", "Ada", "us-1", "12ms", Badge("OK", "success"), Row([Button("Edit", @Set($picked, "edit-1")), Button("Delete", @Set($picked, "del-1"))], 1)],` +
					`["S2", "Pay", "Lin", "eu-1", "28ms", Badge("Warn", "warning"), Row([Button("Edit S2", @Set($picked, "edit-2")), Button("Delete S2", @Set($picked, "del-2"))], 1)]` +
					`])], "col", 0, 0, null, null, false, null, null, null, "start"), Text("PICKED:" + $picked)])`,
			},
			buttons:            []string{"Edit", "Delete", "Edit S2", "Delete S2"},
			clickButton:        "Delete",
			wantState:          "PICKED:del-1",
			visibleWithoutScrl: map[int]bool{720: true, 1080: true},
		},
		{
			name: "Count ternary inside Box align start with dynamic rows",
			statements: []string{
				`$rows = [{id: "R1", svc: "Auth", owner: "Ada", reg: "us-east", lat: "18 ms", st: "OK"}, {id: "R2", svc: "Pay", owner: "Grace", reg: "eu-west", lat: "42 ms", st: "Warn"}]`,
				`$picked = "none"`,
				`tbl = Table(["ID", "Service", "Owner", "Region", "Latency", "Status", "Actions"], @Each($rows, "r", [r.id, r.svc, r.owner, r.reg, r.lat, Badge(r.st, "info"), Button("Drop " + r.id, @Set($picked, r.id))]))`,
				`root = Col([Box([@Count($rows) > 0 ? tbl : Text("No rows")], "col", 0, 0, null, null, false, null, null, null, "start"), Text("PICKED:" + $picked)])`,
			},
			buttons:            []string{"Drop R1", "Drop R2"},
			clickButton:        "Drop R2",
			wantState:          "PICKED:R2",
			visibleWithoutScrl: map[int]bool{720: true, 1080: true},
		},
	}

	for _, tc := range cases {
		for _, width := range []int{380, 720, 1080} {
			t.Run(tc.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				tt := shownSized(t, statementView(t, tc.statements...), width, 900)
				if tc.toggleButton != "" {
					if !tt.HasText("Empty") {
						t.Fatalf("expected Empty before toggle: %v", tt.Texts())
					}
					if err := tt.Click(tc.toggleButton); err != nil {
						t.Fatal(err)
					}
					tt.Frame()
					tt.Frame()
				}
				table := findTableAccess(t, tt)
				if table.Bounds.W <= 100 || table.Bounds.H <= 60 {
					t.Fatalf("width %d: RoleTable collapsed to %+v", width, table.Bounds)
				}
				for _, label := range tc.buttons {
					assertLayoutButtonPositive(t, tt, label)
					if tc.visibleWithoutScrl[width] {
						info, ok := tt.AccessNamed(label)
						if !ok || info.Offscreen || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
							t.Fatalf("width %d: expected %q directly visible without scrolling, got ok=%v offscreen=%v bounds=%+v", width, label, ok, info.Offscreen, info.Bounds)
						}
					}
				}
				clickTableButton(t, tt, tc.clickButton)
				assertNoSortTriggered(t, tt)
				if got := texts(tt); !strings.Contains(got, tc.wantState) {
					t.Fatalf("width %d: clicking %q did not produce %q:\n%s", width, tc.clickButton, tc.wantState, got)
				}
			})
		}
	}
}

func TestDynamicTableRowRemovalTransitionsToEmptyAndBack(t *testing.T) {
	for _, width := range []int{380, 720, 1080} {
		t.Run("width/"+strconv.Itoa(width), func(t *testing.T) {
			view := statementView(t,
				`$rows = [{id: "A1", name: "Alpha", owner: "Ada", reg: "us-east", lat: "12 ms"}, {id: "B2", name: "Beta", owner: "Grace", reg: "eu-west", lat: "24 ms"}]`,
				`tbl = Table(["ID", "Service", "Owner", "Region", "Latency", "Actions"], @Each($rows, "r", [r.id, r.name, r.owner, r.reg, r.lat, Button("Delete " + r.id, @Set($rows, @Filter($rows, "id", "!=", r.id)))]))`,
				`root = Col([Row([Button("Restore", @Set($rows, [{id: "C3", name: "Gamma", owner: "Lin", reg: "ap-east", lat: "19 ms"}]))]), Box([@Count($rows) > 0 ? tbl : Text("All cleared")], "col", 0, 0, null, null, false, null, null, null, "start"), Text("COUNT:" + @Count($rows))])`,
			)
			tt := shownSized(t, view, width, 900)
			if !strings.Contains(texts(tt), "COUNT:2") {
				t.Fatalf("initial count wrong:\n%s", texts(tt))
			}

			clickTableButton(t, tt, "Delete A1")
			assertNoSortTriggered(t, tt)
			if !strings.Contains(texts(tt), "COUNT:1") || tt.HasText("Alpha") {
				t.Fatalf("width %d: deleting A1 failed:\n%s", width, texts(tt))
			}

			clickTableButton(t, tt, "Delete B2")
			if !tt.HasText("All cleared") || !strings.Contains(texts(tt), "COUNT:0") {
				t.Fatalf("width %d: deleting last row did not switch to empty state:\n%s", width, texts(tt))
			}

			if err := tt.Click("Restore"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()
			table := findTableAccess(t, tt)
			if table.Bounds.W <= 100 || table.Bounds.H <= 60 {
				t.Fatalf("width %d: restored RoleTable collapsed: %+v", width, table.Bounds)
			}
			assertLayoutButtonPositive(t, tt, "Delete C3")
		})
	}
}

func TestPositionalZeroBoxWithFlexKeepsInteractiveControlsUsable(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
	}{
		{
			name: "dynamic Row with positional zero Box(flex:2)",
			statements: []string{
				`$q = ""`,
				`$s = "all"`,
				`$d = "2026-06-15"`,
				`ctrlBox = Box([Input($q, "Query", "text", "Search"), Select($s, [{value: "all", label: "All"}, {value: "open", label: "Open"}], "State"), DatePicker($d, "Due")], "col", 2, 0, null, 0, false, 0, 0, 2)`,
				`decorZero = Box([], "col", 0, 0, "border", 0, false, 0, 0)`,
				`root = Col([Row([Button("Filter"), ctrlBox], 2), decorZero, Text("OUT:" + $q + "|" + $s + "|" + $d)])`,
			},
		},
		{
			name: "static List > Row with positional zero Box(flex:2)",
			statements: []string{
				`$q = ""`,
				`$s = "all"`,
				`ctrlBox = Box([Input($q, "Query", "text", "Search"), Select($s, [{value: "all", label: "All"}, {value: "open", label: "Open"}], "State")], "col", 2, 0, null, 0, false, 0, 0, 2)`,
				`root = Col([List([ListItem("Controls", null, null, [Row([Button("Filter"), ctrlBox], 2)])]), Text("OUT:" + $q + "|" + $s)])`,
			},
		},
		{
			name: "crowded Row with positional zero Box(flex:2) wrapping Button",
			statements: []string{
				`$q = ""`,
				`$s = "all"`,
				`$clicked = false`,
				`ctrlBox = Box([Input($q, "Query", "text", "Search"), Select($s, [{value: "all", label: "All"}, {value: "open", label: "Open"}], "State")], "col", 2, 0, null, 0, false, 0, 0, 2)`,
				`btnBox = Box([Button("Apply Now", @Set($clicked, true))], "col", 0, 0, null, 0, false, 0, 0, 1)`,
				`decorFlexZero = Box([], "col", 0, 0, "border", 0, false, 0, 0, 1)`,
				`root = Col([Row([Button("Filter"), Button("Export"), Button("Reset"), ctrlBox, btnBox], 2), decorFlexZero, Text("OUT:" + $q + "|" + $s + "|" + $clicked)])`,
			},
		},
		{
			name: "vertical Col with positional zero Box(flex:1)",
			statements: []string{
				`$q = ""`,
				`$s = "all"`,
				`ctrlBox = Box([Input($q, "Query", "text", "Search"), Select($s, [{value: "all", label: "All"}, {value: "open", label: "Open"}], "State")], "col", 2, 0, null, 0, false, 0, 0, 1)`,
				`root = Col([ctrlBox, Text("OUT:" + $q + "|" + $s)])`,
			},
		},
	}

	for _, tc := range cases {
		for _, width := range []int{720, 380} {
			t.Run(tc.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				tt := shownSized(t, statementView(t, tc.statements...), width, 900)
				assertInViewport(t, "Query", accessBounds(t, tt, "Query"), width, 80)
				assertInViewport(t, "State", accessBounds(t, tt, "State"), width, 80)

				if err := tt.Click("Query"); err != nil {
					t.Fatal(err)
				}
				tt.Type("latency")
				tt.Frame()

				if err := tt.Click("State"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if err := tt.Click("Open"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()

				if got := texts(tt); !strings.Contains(got, "OUT:latency|open") {
					t.Fatalf("width %d: editing controls inside positional-zero flex Box failed:\n%s", width, got)
				}
				if tt.HasText("Apply Now") {
					assertInViewport(t, "Apply Now", accessBounds(t, tt, "Apply Now"), width, 1)
					if err := tt.Click("Apply Now"); err != nil {
						t.Fatal(err)
					}
					tt.Frame()
					if got := texts(tt); !strings.Contains(got, "OUT:latency|open|true") {
						t.Fatalf("width %d: clicking button inside positional-zero flex Box failed:\n%s", width, got)
					}
				}
			})
		}
	}
}

func TestNoRawGoPointerOrMapLeakInCardTextAndTable(t *testing.T) {
	view := statementView(t,
		`$x = 0`,
		`$obj = {id: "u1", name: "Ada", active: true}`,
		`$objs = [{id: "u1", name: "Ada"}, {id: "u2", name: "Grace"}]`,
		`$tags = ["go", "ui", 42, true]`,
		`$mixed = ["ok", $obj, null, 7, false]`,
		`root = Col([`+
			`Card([Title("Card check", "sm"), $obj, @Set($x, 1), Text($obj), Text(["Inline ", $obj, " ", @Set($x, 1), " ", true, " ", $mixed, " tail"])]),`+
			`List([$obj, Text("List ok")]),`+
			`Chart("bar", [{cat: $obj, val: 10}, {cat: $mixed, val: 15}, {cat: @Set($x, 1), val: 12}, {cat: "Valid", val: 20}], "cat", ["val"]),`+
			`Table([$obj, Text("ElemHdr"), "Name", "Bool", "Tags", "RawObj", "ObjSlice", "ActCell"], [["ok", "e", "Ada", true, $tags, $obj, $objs, @Set($x, 1)]])`+
			`])`,
	)
	tt := shownSized(t, view, 720, 900)
	got := texts(tt)
	for _, forbidden := range []string{"&{", "map[", "0x"} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("rendered raw Go representation %q in:\n%s", forbidden, got)
		}
	}
	for _, want := range []string{"Card check", "Inline", "tail", "List ok", "Ada", "true", "ok, 7, false", "Valid"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing expected text %q in:\n%s", want, got)
		}
	}
}

func TestComplexDashboardCleanAcrossThreeViewports(t *testing.T) {
	dashboardStatements := []string{
		`$tab = "all"`,
		`$q = ""`,
		`$env = "prod"`,
		`$note = ""`,
		`$saved = ""`,
		`$acted = ""`,
		`header = Row([Title("Service Console", "lg"), Spacer(), Badge("Live", "success"), Button("Refresh", @Set($acted, "refresh"))], 2)`,
		`toolbar = Row([Button("All", @Set($tab, "all")), Button("Alerts", @Set($tab, "alerts")), Button("Deployments", @Set($tab, "deploys")), Box([Input($q, "Filter", "text", "Search services")], "col", 0, 0, null, 0, false, 0, 0, 2), Select($env, [{value: "prod", label: "Production"}, {value: "stage", label: "Staging"}], "Environment")], 2)`,
		`kpis = Grid([Card([Label("Requests"), Title("14.2k", "lg")]), Card([Label("Errors"), Title("0.12%", "lg")]), Card([Label("Latency"), Title("28 ms", "lg")])], 3, 150, 2)`,
		`trend = Card([Title("Throughput", "sm"), Chart("bar", [{day: "Mon", rpm: 1200}, {day: "Tue", rpm: 1450}, {day: "Wed", rpm: 1380}], "day", ["rpm"], "number", false, 160)])`,
		`services = Box([Table(["ID", "Service", "Owner", "Region", "Latency", "Status", "Actions"], [` +
			`["S-1", "Gateway", "Ada", "us-east", "14 ms", Badge("OK", "success"), Button("Inspect S-1", @Set($acted, "inspect-1"))],` +
			`["S-2", "Worker", "Grace", "eu-west", "36 ms", Badge("Warm", "warning"), Button("Inspect S-2", @Set($acted, "inspect-2"))]` +
			`])], "col", 0, 0, null, null, false, null, null, null, "start")`,
		`form = Card([Title("Quick Note", "sm"), Form([Input($note, "Summary", "text", "Add incident note", {required: true}), Button("Submit Note", @Submit(@Set($saved, $note + "@" + $env)))])])`,
		`root = Col([header, toolbar, kpis, trend, services, form, Text("STATUS:" + $tab + "|" + $q + "|" + $env + "|" + $acted + "|" + $saved)])`,
	}

	for _, width := range []int{380, 720, 1080} {
		t.Run("width/"+strconv.Itoa(width), func(t *testing.T) {
			tt := shownSized(t, statementView(t, dashboardStatements...), width, 1600)
			assertInViewport(t, "Refresh", accessBounds(t, tt, "Refresh"), width, 1)
			assertInViewport(t, "Filter", accessBounds(t, tt, "Filter"), width, 80)
			assertInViewport(t, "Environment", accessBounds(t, tt, "Environment"), width, 80)
			assertInViewport(t, "Summary", accessBounds(t, tt, "Summary, required"), width, 80)
			assertInViewport(t, "Submit Note", accessBounds(t, tt, "Submit Note"), width, 1)

			table := findTableAccess(t, tt)
			if table.Bounds.W <= 100 || table.Bounds.H <= 60 {
				t.Fatalf("width %d: dashboard RoleTable collapsed: %+v", width, table.Bounds)
			}

			if err := tt.Click("Alerts"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()

			if err := tt.Click("Filter"); err != nil {
				t.Fatal(err)
			}
			tt.Type("gate")
			tt.Frame()

			if err := tt.Click("Summary, required"); err != nil {
				t.Fatal(err)
			}
			tt.Type("checked")
			tt.Frame()

			if err := tt.Click("Submit Note"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()

			clickTableButton(t, tt, "Inspect S-1")
			assertNoSortTriggered(t, tt)

			got := texts(tt)
			if !strings.Contains(got, "STATUS:alerts|gate|prod|inspect-1|checked@prod") {
				t.Fatalf("width %d: dashboard interactions did not settle:\n%s", width, got)
			}
		})
	}
}

func TestPopoverButtonAndIconButtonTriggersOpenAndRunContentActions(t *testing.T) {
	tt := shownSized(t, statementView(t,
		`$applied = 0`,
		`root = Col([Row([Popover(Button("Help", null), [Text("Guide body"), Button("Apply Guide", @Set($applied, $applied + 1))]), Popover(IconButton("bell", null, "Alerts"), [Text("Zero unread alerts")]), Popover(Pressable([Text("Menu")], null), [Text("Menu choices")])], 2), Text("APPLIED:" + $applied)])`,
	), 720, 900)

	if err := tt.Click("Help"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(texts(tt), "Guide body") {
		t.Fatalf("Popover(Button(..., null)) did not open:\n%s", texts(tt))
	}
	if err := tt.Click("Apply Guide"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(texts(tt), "APPLIED:1") {
		t.Fatalf("button inside Popover content did not update state:\n%s", texts(tt))
	}

	if err := tt.Click("Alerts"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(texts(tt), "Zero unread alerts") {
		t.Fatalf("Popover(IconButton(..., null)) did not open:\n%s", texts(tt))
	}

	if err := tt.Click("Menu"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(texts(tt), "Menu choices") {
		t.Fatalf("Popover(Pressable(..., null)) did not open:\n%s", texts(tt))
	}
}

func TestFixedWidthBoxClampsToNarrowViewport(t *testing.T) {
	stmts := []string{
		`$u = ""`,
		`root = Col([Box([Form([Input($u, "Username", "text", "Enter name", {required: true}), Button("Sign In", @Submit(@Set($u, "ok")), block: true)])], width: 460, padding: 4, border: true)])`,
	}
	narrow := shownSized(t, statementView(t, stmts...), 380, 900)
	assertInViewport(t, "Username", accessBounds(t, narrow, "Username, required"), 380, 80)
	assertInViewport(t, "Sign In", accessBounds(t, narrow, "Sign In"), 380, 80)

	wide := shownSized(t, statementView(t, stmts...), 720, 900)
	wideBtn := accessBounds(t, wide, "Sign In")
	assertInViewport(t, "Sign In", wideBtn, 720, 80)
	if wideBtn.W < 380 {
		t.Fatalf("expected fixed width 460 Box to stay near 460px on 720px viewport, got button width %.1f", wideBtn.W)
	}
}

func TestPositionalZeroFlexBoxWithStaticTextKeepsNonZeroBounds(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
	}{
		{
			name: "vertical Col with positional zero flex KPI Box",
			statements: []string{
				`kpi = Box([Title("KPI"), Text("42")], "col", 1, 2, "surface", "md", true, 0, 0, 1)`,
				`decor = Box([], "col", 0, 0, "border", 0, false, 0, 0, 1)`,
				`root = Col([kpi, decor])`,
			},
		},
		{
			name: "horizontal Row with two positional zero flex KPI Boxes",
			statements: []string{
				`kpiA = Box([Title("KPI"), Text("42")], "col", 1, 2, "surface", "md", true, 0, 0, 1)`,
				`kpiB = Box([Title("Latency"), Text("18ms")], "col", 1, 2, "surface", "md", true, 0, 0, 1)`,
				`root = Col([Row([kpiA, kpiB], 2)])`,
			},
		},
	}

	for _, tc := range cases {
		for _, width := range []int{720, 380} {
			t.Run(tc.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				tt := shownSized(t, statementView(t, tc.statements...), width, 900)
				kpiBox, ok := tt.Find("KPI")
				if !ok || kpiBox.W <= 0 || kpiBox.H <= 0 {
					t.Fatalf("width %d: KPI title missing or collapsed: ok=%v box=%+v", width, ok, kpiBox)
				}
				valBox, ok := tt.Find("42")
				if !ok || valBox.W <= 0 || valBox.H <= 0 {
					t.Fatalf("width %d: 42 text missing or collapsed: ok=%v box=%+v", width, ok, valBox)
				}
			})
		}
	}
}

func TestFieldsInsideCenteredBoxOrStartAlignedColKeepUsableWidth(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
		fields     []string
	}{
		{
			name: "Input and controls inside Box align center width 560",
			statements: []string{
				`$name = ""`,
				`$bio = ""`,
				`$role = "dev"`,
				`$due = "2026-06-15"`,
				`$score = 50`,
				`root = Col([Box([Input($name, "Email", "text", "you@example.com"), TextArea($bio, "Bio"), Select($role, [{value: "dev", label: "Dev"}, {value: "ops", label: "Ops"}], "Role"), DatePicker($due, "Due"), Slider($score, 0, 100, 1, "Score")], gap: 2, padding: 3, background: "surface", radius: "md", border: true, width: 560, align: "center")])`,
			},
			fields: []string{"Email", "Bio", "Role", "Due", "Score"},
		},
		{
			name: "Form inside Box align center width 560",
			statements: []string{
				`$name = ""`,
				`$done = false`,
				`root = Col([Box([Form([Input($name, "Email", "text", "you@example.com", {required: true}), Button("Submit", @Submit(@Set($done, true)))])], gap: 2, padding: 3, background: "surface", radius: "md", border: true, width: 560, align: "center"), Text($done)])`,
			},
			fields: []string{"Email, required"},
		},
		{
			name: "Input inside Col align start",
			statements: []string{
				`$name = ""`,
				`root = Col([Col([Input($name, "Email", "text", "you@example.com")], 2, "start")])`,
			},
			fields: []string{"Email"},
		},
	}

	for _, tc := range cases {
		for _, width := range []int{720, 380} {
			t.Run(tc.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				tt := shownSized(t, statementView(t, tc.statements...), width, 900)
				for _, field := range tc.fields {
					bounds := accessBounds(t, tt, field)
					assertInViewport(t, field, bounds, width, 200)
				}
			})
		}
	}
}
