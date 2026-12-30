package nativegenui_test

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativegenui"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func shownSized(t *testing.T, view *nativegenui.Surface, width, height int) *ui.Tester {
	t.Helper()
	var reader nativegenui.Reading
	reader.Load(view)
	tt := ui.NewTester(reader.View, float32(width), float32(height))
	t.Cleanup(func() { uitest.AssertReactiveClean(t, tt) })
	tt.Frame()
	tt.Frame()
	return tt
}

func accessBounds(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	info, ok := tt.AccessNamed(name)
	if !ok {
		t.Fatalf("missing accessible element %q in %v", name, tt.Texts())
	}
	return info.Bounds
}

func assertInViewport(t *testing.T, label string, box ui.Rect, viewportWidth int, minWidth float32) {
	t.Helper()
	if box.W <= 0 || box.H <= 0 {
		t.Fatalf("%s has non-positive bounds %+v", label, box)
	}
	if box.W < minWidth {
		t.Fatalf("%s width %.1f < minimum %.1f (bounds=%+v, viewport=%d)", label, box.W, minWidth, box, viewportWidth)
	}
	if box.X < -0.5 || box.X+box.W > float32(viewportWidth)+0.5 {
		t.Fatalf("%s bounds %+v exceed viewport [0, %d]", label, box, viewportWidth)
	}
}

func assertSameLine(t *testing.T, leftName string, left ui.Rect, rightName string, right ui.Rect) {
	t.Helper()
	if right.X < left.X+left.W-0.5 {
		t.Fatalf("%s %+v is not to the right of %s %+v", rightName, right, leftName, left)
	}
	leftMid := left.Y + left.H/2
	rightMid := right.Y + right.H/2
	if math.Abs(float64(leftMid-rightMid)) > float64(max(left.H, right.H)) {
		t.Fatalf("%s %+v and %s %+v are not on the same line", leftName, left, rightName, right)
	}
}

func TestBoxFlexInVerticalContainersKeepsControlsReachableAndSubmittable(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
	}{
		{
			name: "Col > Box(flex:1) > Form controls",
			statements: []string{
				`$name = ""`,
				`$role = ""`,
				`$saved = ""`,
				`fields = Box([Input($name, "Full name", "text", "Ada Lovelace", {required: true}), Select($role, [{value: "eng", label: "Engineering"}, {value: "ops", label: "Operations"}], "Team", "Pick team", {required: true}), Button("Save", @Submit(@Set($saved, $name + ":" + $role)))], "col", 2, 2, "surface", "md", true, null, null, 1)`,
				`root = Col([Form([fields]), Text("RESULT:" + $saved)])`,
			},
		},
		{
			name: "Col > Box(flex:1) > Form directly",
			statements: []string{
				`$name = ""`,
				`$role = ""`,
				`$saved = ""`,
				`formBox = Box([Form([Input($name, "Full name", "text", "Ada Lovelace", {required: true}), Select($role, [{value: "eng", label: "Engineering"}, {value: "ops", label: "Operations"}], "Team", "Pick team", {required: true}), Button("Save", @Submit(@Set($saved, $name + ":" + $role)))])], "col", 2, 2, "surface", "md", true, null, null, 1)`,
				`root = Col([formBox, Text("RESULT:" + $saved)])`,
			},
		},
		{
			name: "Static List > Form > Box(flex:1)",
			statements: []string{
				`$name = ""`,
				`$role = ""`,
				`$saved = ""`,
				`fields = Box([Input($name, "Full name", "text", "Ada Lovelace", {required: true}), Select($role, [{value: "eng", label: "Engineering"}, {value: "ops", label: "Operations"}], "Team", "Pick team", {required: true}), Button("Save", @Submit(@Set($saved, $name + ":" + $role)))], "col", 2, 2, "surface", "md", true, null, null, 1)`,
				`root = Col([List([ListItem("Profile", null, null, [Form([fields])])]), Text("RESULT:" + $saved)])`,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := shownSized(t, statementView(t, tc.statements...), 720, 900)

			inputBox := accessBounds(t, tt, "Full name, required")
			selectBox := accessBounds(t, tt, "Team, required")
			submitBox := accessBounds(t, tt, "Save")

			assertInViewport(t, "Full name", inputBox, 720, 80)
			assertInViewport(t, "Team", selectBox, 720, 80)
			assertInViewport(t, "Save", submitBox, 720, 1)

			if err := tt.Click("Save"); err != nil {
				t.Fatal(err)
			}
			if got := texts(tt); !strings.Contains(got, "This field is required") || strings.Contains(got, "RESULT:Ada:eng") {
				t.Fatalf("empty required fields should block submit:\n%s", got)
			}

			if err := tt.Click("Full name, required"); err != nil {
				t.Fatal(err)
			}
			tt.Type("Ada")
			tt.Frame()

			if err := tt.Click("Team, required"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if err := tt.Click("Engineering"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()

			if err := tt.Click("Save"); err != nil {
				t.Fatal(err)
			}
			if got := texts(tt); !strings.Contains(got, "RESULT:Ada:eng") {
				t.Fatalf("submit did not update result:\n%s", got)
			}
		})
	}
}

func TestBoxFlexInVerticalCardRowPreservesNaturalHeight(t *testing.T) {
	view := statementView(t,
		`$val = ""`,
		`$hits = 0`,
		`shortCard = Card([Box([Input($val, "Quick note"), Button("Ping", @Set($hits, $hits + 1))], "col", 2, 0, null, null, false, null, null, 1), Caption("Short footer")])`,
		`tallCard = Card([Title("Tall card", "md"), Text("This card has enough copy to stretch the sibling card vertically when both cards sit side by side in a row."), Text("Extra line to keep this card taller than the short card.")])`,
		`root = Col([Row([shortCard, tallCard], 4), Text("OUT:" + $val + "|" + $hits)])`,
	)
	tt := shownSized(t, view, 720, 900)
	assertInViewport(t, "Quick note", accessBounds(t, tt, "Quick note"), 720, 80)
	assertInViewport(t, "Ping", accessBounds(t, tt, "Ping"), 720, 1)

	if err := tt.Click("Quick note"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello")
	if err := tt.Click("Ping"); err != nil {
		t.Fatal(err)
	}
	if got := texts(tt); !strings.Contains(got, "OUT:hello|1") {
		t.Fatalf("controls inside vertical flex Box in stretched Card failed:\n%s", got)
	}
}

func TestBoxFlexInCrowdedRowKeepsInputUsableAndEditable(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
	}{
		{
			name: "dynamic Row with flex Box(col) wrapping Input",
			statements: []string{
				`$q = ""`,
				`$tab = "all"`,
				`searchBox = Box([Input($q, "Search", "text", "Find items")], "col", 0, 0, null, null, false, null, null, 1)`,
				`root = Col([Row([Title("Issues", "md"), Button("All", @Set($tab, "all")), Button("Open", @Set($tab, "open")), Button("Review", @Set($tab, "review")), Button("Blocked", @Set($tab, "blocked")), Button("Closed", @Set($tab, "closed")), searchBox], 2), Text("Q:" + $q + "|TAB:" + $tab)])`,
			},
		},
		{
			name: "dynamic Row with flex Box(row) wrapping Input",
			statements: []string{
				`$q = ""`,
				`$tab = "all"`,
				`searchBox = Box([Input($q, "Search", "text", "Find items")], "row", 1, 0, null, null, false, null, null, 1)`,
				`root = Col([Row([Title("Issues", "md"), Button("All", @Set($tab, "all")), Button("Open", @Set($tab, "open")), Button("Review", @Set($tab, "review")), Button("Blocked", @Set($tab, "blocked")), Button("Closed", @Set($tab, "closed")), searchBox], 2), Text("Q:" + $q + "|TAB:" + $tab)])`,
			},
		},
		{
			name: "static List > Row with flex Box wrapping Input",
			statements: []string{
				`$q = ""`,
				`$tab = "all"`,
				`searchBox = Box([Input($q, "Search", "text", "Find items")], "col", 0, 0, null, null, false, null, null, 1)`,
				`root = Col([List([ListItem("Filter", null, null, [Row([Button("All", @Set($tab, "all")), Button("Open", @Set($tab, "open")), Button("Review", @Set($tab, "review")), Button("Blocked", @Set($tab, "blocked")), searchBox], 2)])]), Text("Q:" + $q + "|TAB:" + $tab)])`,
			},
		},
	}

	for _, tc := range cases {
		for _, width := range []int{720, 380, 320} {
			t.Run(tc.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				tt := shownSized(t, statementView(t, tc.statements...), width, 900)
				inputBox := accessBounds(t, tt, "Search")
				assertInViewport(t, "Search", inputBox, width, 80)
				for _, btn := range []string{"All", "Open", "Review", "Blocked"} {
					assertInViewport(t, btn, accessBounds(t, tt, btn), width, 1)
				}
				if err := tt.Click("Search"); err != nil {
					t.Fatal(err)
				}
				tt.Type("latency")
				if err := tt.Click("Open"); err != nil {
					t.Fatal(err)
				}
				if got := texts(tt); !strings.Contains(got, "Q:latency|TAB:open") {
					t.Fatalf("width %d: typing into flex Box Input failed:\n%s", width, got)
				}
			})
		}
	}
}

func TestBoxHorizontalFlexSplitAndDecorativeZeroBoundsUnchanged(t *testing.T) {
	view := statementView(t,
		`$note = ""`,
		`split = Row([Box([Text("Left pane")], "col", 0, 0, null, null, false, null, null, 1), Box([Text("Right pane")], "col", 0, 0, null, null, false, null, null, 2)], 0)`,
		`zeroW = Box([], "col", 0, 0, "border", null, false, 0, 2)`,
		`zeroH = Box([], "col", 0, 0, "border", null, false, 40, 0)`,
		`root = Col([split, zeroW, zeroH, Input($note, "Note")])`,
	)
	tt := shownSized(t, view, 720, 600)
	left := boxOf(t, tt, "Left pane")
	right := boxOf(t, tt, "Right pane")
	assertSameLine(t, "Left pane", left, "Right pane", right)
	contentWidth := float32(720 - 48)
	expectedSplitX := float32(24) + contentWidth/3
	if math.Abs(float64(right.X-expectedSplitX)) > 4 {
		t.Fatalf("horizontal 1:2 flex split placed Right pane at x=%.1f, want ~%.1f (left=%+v right=%+v)", right.X, expectedSplitX, left, right)
	}
	assertInViewport(t, "Note", accessBounds(t, tt, "Note"), 720, 80)
}

func TestResponsiveHeaderAndToolbarRowAndBoxWrapAllControlsIntoViewport(t *testing.T) {
	toolbarItems := func(heading string) string {
		return `[` + heading + `, Button("Overview", @Set($nav, "overview")), Button("Backlog", @Set($nav, "backlog")), Button("Active", @Set($nav, "active")), Button("Reviews", @Set($nav, "reviews")), Button("Archive", @Set($nav, "archive")), Input($query, "Search", "text", "Filter"), Select($status, [{value: "all", label: "All"}, {value: "open", label: "Open"}, {value: "done", label: "Done"}], "Status"), DatePicker($due, "Due date")]`
	}

	cases := []struct {
		name      string
		container string
	}{
		{"Row with Title", `Row(` + toolbarItems(`Title("Project Board", "md")`) + `, 2)`},
		{"Box(row) with Title", `Box(` + toolbarItems(`Title("Project Board", "md")`) + `, "row", 2)`},
		{"Row with Text", `Row(` + toolbarItems(`Text("Project Board")`) + `, 2)`},
		{"Box(row) with Text", `Box(` + toolbarItems(`Text("Project Board")`) + `, "row", 2)`},
		{"Static List > Row", `List([ListItem("Controls", null, null, [Row(` + toolbarItems(`Text("Project Board")`) + `, 2)])])`},
		{"Static List > Box(row)", `List([ListItem("Controls", null, null, [Box(` + toolbarItems(`Text("Project Board")`) + `, "row", 2)])])`},
	}

	navButtons := []string{"Overview", "Backlog", "Active", "Reviews", "Archive"}
	for _, tc := range cases {
		for _, width := range []int{720, 380, 320} {
			t.Run(tc.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				view := statementView(t,
					`$nav = "overview"`,
					`$query = ""`,
					`$status = "all"`,
					`$due = "2026-06-15"`,
					`root = Col([`+tc.container+`, Text("STATE:" + $nav + "|" + $query + "|" + $status + "|" + $due)])`,
				)
				tt := shownSized(t, view, width, 900)

				for _, label := range navButtons {
					assertInViewport(t, label, accessBounds(t, tt, label), width, 1)
				}
				assertInViewport(t, "Search", accessBounds(t, tt, "Search"), width, 80)
				assertInViewport(t, "Status", accessBounds(t, tt, "Status"), width, 80)
				assertInViewport(t, "Due date", accessBounds(t, tt, "Due date"), width, 80)

				if err := tt.Click("Search"); err != nil {
					t.Fatal(err)
				}
				tt.Type("cache")
				tt.Frame()

				if err := tt.Click("Reviews"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()

				if err := tt.Click("Status"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if err := tt.Click("Done"); err != nil {
					t.Fatal(err)
				}
				if got := texts(tt); !strings.Contains(got, "STATE:reviews|cache|done|2026-06-15") {
					t.Fatalf("width %d: toolbar interaction did not update state:\n%s", width, got)
				}
			})
		}
	}
}

func TestSliderTextAreaAndCrowdedNavRowKeepControlsReachable(t *testing.T) {
	for _, width := range []int{720, 380, 320} {
		t.Run("SliderAndTextArea/"+strconv.Itoa(width), func(t *testing.T) {
			view := statementView(t,
				`$limit = 4`,
				`$notes = ""`,
				`root = Col([Row([Slider($limit, 0, 10, 1, "Limit"), TextArea($notes, "Notes", "Details", 2)], 2), Text("VAL:" + $limit + "|" + $notes)])`,
			)
			tt := shownSized(t, view, width, 900)
			assertInViewport(t, "Limit", accessBounds(t, tt, "Limit"), width, 80)
			assertInViewport(t, "Notes", accessBounds(t, tt, "Notes"), width, 80)
			if err := tt.Click("Notes"); err != nil {
				t.Fatal(err)
			}
			tt.Type("ok")
			if got := texts(tt); !strings.Contains(got, "VAL:4|ok") {
				t.Fatalf("width %d: TextArea in Row did not update:\n%s", width, got)
			}
		})

		t.Run("CrowdedNavButtons/"+strconv.Itoa(width), func(t *testing.T) {
			for name, container := range map[string]string{
				"Row":      `Row([Text("Sections"), Button("Dashboard", @Set($pick, "d")), Button("Analytics", @Set($pick, "a")), Button("Settings", @Set($pick, "s")), Button("Billing", @Set($pick, "b"))], 2)`,
				"Box(row)": `Box([Text("Sections"), Button("Dashboard", @Set($pick, "d")), Button("Analytics", @Set($pick, "a")), Button("Settings", @Set($pick, "s")), Button("Billing", @Set($pick, "b"))], "row", 2)`,
			} {
				t.Run(name, func(t *testing.T) {
					view := statementView(t,
						`$pick = ""`,
						`root = Col([`+container+`, Text("PICK:" + $pick)])`,
					)
					tt := shownSized(t, view, width, 900)
					for _, label := range []string{"Dashboard", "Analytics", "Settings", "Billing"} {
						assertInViewport(t, label, accessBounds(t, tt, label), width, 1)
					}
					if err := tt.Click("Billing"); err != nil {
						t.Fatal(err)
					}
					if got := texts(tt); !strings.Contains(got, "PICK:b") {
						t.Fatalf("width %d: clicking wrapped Billing button failed:\n%s", width, got)
					}
				})
			}
		})
	}
}

func TestExplicitWrapFalseIsHonoredOnRowAndBox(t *testing.T) {
	items := `[Title("Header", "md"), Button("Overview"), Button("Backlog"), Button("Settings"), Input($q, "Search")]`
	cases := []struct {
		name      string
		autoStmt  string
		noWrapStm string
	}{
		{
			name:      "dynamic Row",
			autoStmt:  `root = Col([Row(` + items + `, 2)])`,
			noWrapStm: `root = Col([Row(` + items + `, 2, "center", "start", false)])`,
		},
		{
			name:      "dynamic Box(row)",
			autoStmt:  `root = Col([Box(` + items + `, "row", 2)])`,
			noWrapStm: `root = Col([Box(` + items + `, "row", 2, 0, null, null, false, null, null, null, "center", "start", false)])`,
		},
		{
			name:      "static List > Row",
			autoStmt:  `root = Col([List([ListItem("Bar", null, null, [Row(` + items + `, 2)])])])`,
			noWrapStm: `root = Col([List([ListItem("Bar", null, null, [Row(` + items + `, 2, "center", "start", false)])])])`,
		},
		{
			name:      "static List > Box(row)",
			autoStmt:  `root = Col([List([ListItem("Bar", null, null, [Box(` + items + `, "row", 2)])])])`,
			noWrapStm: `root = Col([List([ListItem("Bar", null, null, [Box(` + items + `, "row", 2, 0, null, null, false, null, null, null, "center", "start", false)])])])`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := shownSized(t, statementView(t, `$q = ""`, tc.autoStmt), 320, 900)
			wFirst := accessBounds(t, wrapped, "Overview")
			wLast := accessBounds(t, wrapped, "Search")
			if wLast.Y < wFirst.Y+wFirst.H-1 {
				t.Fatalf("auto-wrap did not wrap Search %+v below Overview %+v", wLast, wFirst)
			}

			noWrap := shownSized(t, statementView(t, `$q = ""`, tc.noWrapStm), 320, 900)
			nFirst := accessBounds(t, noWrap, "Overview")
			nLast := accessBounds(t, noWrap, "Search")
			if nLast.Y >= nFirst.Y+nFirst.H-1 {
				t.Fatalf("explicit wrap:false still wrapped Search %+v below Overview %+v", nLast, nFirst)
			}
		})
	}
}

func TestSimpleSingleLineRowsStayOnOneLineWhenRoomy(t *testing.T) {
	view := statementView(t,
		`root = Col([Row([Caption("Owner"), Spacer(), Text("Ada")]), Row([Text("Status"), Spacer(), Badge("OK")]), Row([Text("Run check"), Button("Execute")])])`,
	)
	tt := shownSized(t, view, 720, 600)

	assertSameLine(t, "Owner", boxOf(t, tt, "Owner"), "Ada", boxOf(t, tt, "Ada"))
	assertSameLine(t, "Status", boxOf(t, tt, "Status"), "OK", boxOf(t, tt, "OK"))
	assertSameLine(t, "Run check", boxOf(t, tt, "Run check"), "Execute", accessBounds(t, tt, "Execute"))
}

func TestReactiveStateChangesPreserveResponsiveReachability(t *testing.T) {
	for _, width := range []int{720, 380} {
		t.Run("width/"+strconv.Itoa(width), func(t *testing.T) {
			view := statementView(t,
				`$show = false`,
				`$q = ""`,
				`$status = "all"`,
				`$due = "2026-07-01"`,
				`flexSlot = Box([$show ? Input($q, "Filter query", "text", "Search") : Text("Idle")], "col", 0, 0, null, null, false, null, null, 1)`,
				`bar = Row([Text("Workspace"), Button("Toggle filters", @Set($show, !$show)), $show ? Button("Open") : null, $show ? Button("Closed") : null, $show ? Button("Mine") : null, flexSlot, $show ? Select($status, [{value: "all", label: "All"}, {value: "open", label: "Open"}], "State") : null, $show ? DatePicker($due, "Target date") : null], 2)`,
				`root = Col([bar, Text("LIVE:" + $q + "|" + $status + "|" + ($show ? "on" : "off"))])`,
			)
			tt := shownSized(t, view, width, 900)
			assertInViewport(t, "Toggle filters", accessBounds(t, tt, "Toggle filters"), width, 1)
			if !tt.HasText("Idle") {
				t.Fatalf("initial idle state missing: %v", tt.Texts())
			}

			if err := tt.Click("Toggle filters"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()

			for _, btn := range []string{"Toggle filters", "Open", "Closed", "Mine"} {
				assertInViewport(t, btn, accessBounds(t, tt, btn), width, 1)
			}
			assertInViewport(t, "Filter query", accessBounds(t, tt, "Filter query"), width, 80)
			assertInViewport(t, "State", accessBounds(t, tt, "State"), width, 80)
			assertInViewport(t, "Target date", accessBounds(t, tt, "Target date"), width, 80)

			if err := tt.Click("Filter query"); err != nil {
				t.Fatal(err)
			}
			tt.Type("urgent")
			tt.Frame()
			if got := texts(tt); !strings.Contains(got, "LIVE:urgent|all|on") {
				t.Fatalf("width %d: typing into dynamically shown Input failed:\n%s", width, got)
			}

			if err := tt.Click("Toggle filters"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()
			if !tt.HasText("Idle") || !strings.Contains(texts(tt), "LIVE:urgent|all|off") {
				t.Fatalf("width %d: collapsing filters lost state or failed to return to Idle:\n%s", width, texts(tt))
			}

			if err := tt.Click("Toggle filters"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()
			assertInViewport(t, "Filter query reopened", accessBounds(t, tt, "Filter query"), width, 80)
			assertInViewport(t, "State reopened", accessBounds(t, tt, "State"), width, 80)
			assertInViewport(t, "Target date reopened", accessBounds(t, tt, "Target date"), width, 80)
		})
	}
}

func TestWrappedRadioGroupAndSourceWideSymmetryInRow(t *testing.T) {
	for _, width := range []int{720, 380} {
		t.Run("width/"+strconv.Itoa(width), func(t *testing.T) {
			view := statementView(t,
				`$tier = "low"`,
				`$q = ""`,
				`direct = RadioGroup($tier, [{value: "low", label: "Low"}, {value: "high", label: "High"}], "Direct Tier", "pills")`,
				`wrapped = Box([RadioGroup($tier, [{value: "low", label: "Low"}, {value: "high", label: "High"}], "Wrapped Tier", "pills")], "col", 0, 0)`,
				`root = Col([Row([direct, wrapped, Input($q, "Note")], 2), Text("TIER:" + $tier + "|Q:" + $q)])`,
			)
			tt := shownSized(t, view, width, 900)
			assertInViewport(t, "Direct Tier", accessBounds(t, tt, "Direct Tier"), width, 80)
			assertInViewport(t, "Wrapped Tier", accessBounds(t, tt, "Wrapped Tier"), width, 80)
			assertInViewport(t, "Note", accessBounds(t, tt, "Note"), width, 80)
		})
	}
}
