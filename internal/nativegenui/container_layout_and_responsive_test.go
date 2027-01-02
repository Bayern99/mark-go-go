package nativegenui_test

import (
	"image/color"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func assertNoViewportOverflow(t *testing.T, tt *ui.Tester, width int) {
	t.Helper()
	var scrollers []ui.Rect
	for _, el := range tt.AccessAll() {
		if el.Role == ui.RoleScroll && el.Bounds.W > 0 && el.Bounds.H > 0 {
			if el.Bounds.X < -0.5 || el.Bounds.X+el.Bounds.W > float32(width)+0.5 {
				t.Fatalf("RoleScroll bounds %+v exceed viewport width %d", el.Bounds, width)
			}
			scrollers = append(scrollers, el.Bounds)
		}
	}
	for _, el := range tt.AccessAll() {
		if el.Bounds.W <= 0 || el.Bounds.H <= 0 || el.Offscreen {
			continue
		}
		if el.Bounds.X < -0.5 || el.Bounds.X+el.Bounds.W > float32(width)+0.5 {
			t.Fatalf("accessible %v %q bounds %+v exceed viewport width %d (scrollers=%+v)", el.Role, el.Name, el.Bounds, width, scrollers)
		}
	}
}

func findHorizontalScroller(t *testing.T, tt *ui.Tester, near ui.Rect, viewportWidth int) ui.Rect {
	t.Helper()
	var best ui.Rect
	found := false
	for _, el := range tt.AccessAll() {
		if el.Role != ui.RoleScroll || el.Bounds.W <= 0 || el.Bounds.H <= 0 {
			continue
		}
		if el.Bounds.H >= 300 {
			continue
		}
		if el.Bounds.Y <= near.Y+near.H+4 && el.Bounds.Y+el.Bounds.H >= near.Y-4 && el.Bounds.W <= float32(viewportWidth)+0.5 {
			if !found || el.Bounds.H < best.H {
				best = el.Bounds
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("missing horizontal RoleScroll near %+v (viewport=%d)", near, viewportWidth)
	}
	return best
}

func TestFormSharedLayoutPropsRenderAndValidateCleanly(t *testing.T) {
	plainView := statementView(t,
		`$name = ""`,
		`root = Col([Form([Input($name, label: "Name", rules: {required: true})])])`,
	)
	styledView := func() []string {
		return []string{
			`$name = ""`,
			`$email = ""`,
			`$saved = ""`,
			`root = Col([Form([Input($name, label: "Name", rules: {required: true}), Input($email, label: "Email", rules: {required: true, email: true}), Button("Save", @Submit(@Set($saved, $name + ":" + $email)))], gap: 3, padding: 4, background: "surface", radius: "md", border: true), Text("SAVED:" + $saved)])`,
		}
	}

	plainTT := shownSized(t, plainView, 720, 900)
	plainInput := accessBounds(t, plainTT, "Name, required")

	for _, width := range []int{380, 720, 1080} {
		t.Run("styled/"+strconv.Itoa(width), func(t *testing.T) {
			tt := shownSized(t, statementView(t, styledView()...), width, 900)
			assertNoViewportOverflow(t, tt, width)

			nameBox := accessBounds(t, tt, "Name, required")
			emailBox := accessBounds(t, tt, "Email, required")
			saveBox := accessBounds(t, tt, "Save")
			assertInViewport(t, "Name", nameBox, width, 80)
			assertInViewport(t, "Email", emailBox, width, 80)
			assertInViewport(t, "Save", saveBox, width, 1)

			if width == 720 && nameBox.X-plainInput.X < 14 {
				t.Fatalf("Form padding: 4 did not inset Name input: styled.X=%.1f plain.X=%.1f", nameBox.X, plainInput.X)
			}

			if err := tt.Click("Save"); err != nil {
				t.Fatal(err)
			}
			if got := texts(tt); !strings.Contains(got, "This field is required") || strings.Contains(got, "SAVED:Ada") {
				t.Fatalf("width %d: empty required fields should block submit:\n%s", width, got)
			}

			if err := tt.Click("Name, required"); err != nil {
				t.Fatal(err)
			}
			tt.Type("Ada")
			tt.Frame()

			if err := tt.Click("Email, required"); err != nil {
				t.Fatal(err)
			}
			tt.Type("ada@example.com")
			tt.Frame()

			if err := tt.Click("Save"); err != nil {
				t.Fatal(err)
			}
			if got := texts(tt); !strings.Contains(got, "SAVED:Ada:ada@example.com") {
				t.Fatalf("width %d: Form submit did not run:\n%s", width, got)
			}
		})
	}

	t.Run("fixed-width-clamped-at-380", func(t *testing.T) {
		stmts := []string{
			`$u = ""`,
			`$ok = false`,
			`root = Col([Form([Input($u, label: "User", rules: {required: true}), Button("Go", @Submit(@Set($ok, true)), block: true)], gap: 2, padding: 3, background: "surface", radius: "md", border: true, width: 460), Text("OK:" + $ok)])`,
		}
		narrow := shownSized(t, statementView(t, stmts...), 380, 900)
		assertNoViewportOverflow(t, narrow, 380)
		assertInViewport(t, "User", accessBounds(t, narrow, "User, required"), 380, 80)
		assertInViewport(t, "Go", accessBounds(t, narrow, "Go"), 380, 80)

		wide := shownSized(t, statementView(t, stmts...), 720, 900)
		wideGo := accessBounds(t, wide, "Go")
		assertInViewport(t, "Go", wideGo, 720, 380)
	})

	t.Run("static-list-form-with-flex", func(t *testing.T) {
		stmts := []string{
			`$note = ""`,
			`$done = false`,
			`root = Col([List([ListItem("Quick form", children: [Form([Input($note, label: "Note", rules: {required: true}), Button("Submit Note", @Submit(@Set($done, true)))], gap: 3, padding: 4, background: "surface", radius: "md", border: true, flex: 1)])]), Text("DONE:" + $done)])`,
		}
		tt := shownSized(t, statementView(t, stmts...), 380, 900)
		assertNoViewportOverflow(t, tt, 380)
		assertInViewport(t, "Note", accessBounds(t, tt, "Note, required"), 380, 80)
		if err := tt.Click("Note, required"); err != nil {
			t.Fatal(err)
		}
		tt.Type("hi")
		tt.Frame()
		if err := tt.Click("Submit Note"); err != nil {
			t.Fatal(err)
		}
		if got := texts(tt); !strings.Contains(got, "DONE:true") {
			t.Fatalf("static Form with layout props did not submit:\n%s", got)
		}
	})
}

func TestColSharedLayoutPropsInRowAndColNeverCollapseAndClamp(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
		clickBtn   string
		wantText   string
	}{
		{
			name: "Col with flex and width inside Col",
			statements: []string{
				`$hits = 0`,
				`panel = Col([Title("Vertical Panel", size: "md"), Text("Stays tall"), Button("Bump", @Set($hits, $hits + 1))], flex: 1, padding: 4, background: "surface", radius: "md", border: true, width: 300)`,
				`root = Col([panel, Text("HITS:" + $hits)])`,
			},
			clickBtn: "Bump",
			wantText: "HITS:1",
		},
		{
			name: "Col with flex and width inside Row",
			statements: []string{
				`$hits = 0`,
				`left = Col([Title("Left Col", size: "md"), Button("Ping", @Set($hits, $hits + 1))], flex: 1, padding: 4, background: "surface", radius: "md", border: true, width: 300)`,
				`right = Col([Title("Right Col", size: "md"), Text("Details")], flex: 1, padding: 4, background: "surface", radius: "md", border: true, width: 300)`,
				`root = Col([Row([left, right], gap: 2), Text("HITS:" + $hits)])`,
			},
			clickBtn: "Ping",
			wantText: "HITS:1",
		},
		{
			name: "Wide fixed Col clamps at 380",
			statements: []string{
				`$hits = 0`,
				`wideCol = Col([Title("Clamped Col", size: "md"), Button("Tap", @Set($hits, $hits + 1), block: true)], padding: 4, background: "surface", radius: "md", border: true, width: 480)`,
				`root = Col([wideCol, Text("HITS:" + $hits)])`,
			},
			clickBtn: "Tap",
			wantText: "HITS:1",
		},
		{
			name: "Static List Col with flex never collapses",
			statements: []string{
				`$hits = 0`,
				`root = Col([List([ListItem("Group", children: [Col([Text("Static Col"), Button("StaticTap", @Set($hits, $hits + 1))], flex: 1, padding: 3, background: "surface", radius: "md", border: true, width: 300)])]), Text("HITS:" + $hits)])`,
			},
			clickBtn: "StaticTap",
			wantText: "HITS:1",
		},
	}

	for _, tc := range cases {
		for _, width := range []int{380, 720, 1080} {
			t.Run(tc.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				tt := shownSized(t, statementView(t, tc.statements...), width, 900)
				assertNoViewportOverflow(t, tt, width)
				btn := accessBounds(t, tt, tc.clickBtn)
				assertInViewport(t, tc.clickBtn, btn, width, 1)
				if err := tt.Click(tc.clickBtn); err != nil {
					t.Fatal(err)
				}
				if got := texts(tt); !strings.Contains(got, tc.wantText) {
					t.Fatalf("width %d: clicking %q did not produce %q:\n%s", width, tc.clickBtn, tc.wantText, got)
				}
			})
		}
	}
}

func TestCardAndRowSharedLayoutPropsAcrossThreeViewports(t *testing.T) {
	stmts := []string{
		`$picked = ""`,
		`primary = Card([Title("Primary Card", size: "md"), Text("Main body copy"), Button("Pick Primary", @Set($picked, "primary"))], flex: 2, background: "surface-strong", width: 320, radius: "lg")`,
		`aside = Card([Title("Aside Card", size: "md"), Text("No border card"), Button("Pick Aside", @Set($picked, "aside"))], variant: "soft", flex: 1, border: false, radius: "md")`,
		`styledRow = Row([Badge("Live", color: "success"), Text("Toolbar strip"), Button("Action", @Set($picked, "row"))], gap: 2, padding: 2, flex: 1, background: "surface", radius: "md", border: true)`,
		`root = Col([Row([primary, aside], gap: 2), styledRow, Text("PICKED:" + $picked)])`,
	}

	for _, width := range []int{380, 720, 1080} {
		t.Run("layout/"+strconv.Itoa(width), func(t *testing.T) {
			tt := shownSized(t, statementView(t, stmts...), width, 1000)
			assertNoViewportOverflow(t, tt, width)
			for _, label := range []string{"Pick Primary", "Pick Aside", "Action"} {
				assertInViewport(t, label, accessBounds(t, tt, label), width, 1)
			}
			if err := tt.Click("Pick Primary"); err != nil {
				t.Fatal(err)
			}
			if got := texts(tt); !strings.Contains(got, "PICKED:primary") {
				t.Fatalf("width %d: Pick Primary failed:\n%s", width, got)
			}
			if err := tt.Click("Action"); err != nil {
				t.Fatal(err)
			}
			if got := texts(tt); !strings.Contains(got, "PICKED:row") {
				t.Fatalf("width %d: Row Action failed:\n%s", width, got)
			}
		})
	}

	t.Run("card-flex-ratio-and-background-override", func(t *testing.T) {
		ratioView := statementView(t,
			`left = Card([Text("RatioLeft")], flex: 2, background: "#0285ff", border: false, radius: "lg")`,
			`right = Card([Text("RatioRight")], flex: 1)`,
			`root = Col([Row([left, right], gap: 0)])`,
		)
		tt := shownSized(t, ratioView, 720, 600)
		leftBox := boxOf(t, tt, "RatioLeft")
		rightBox := boxOf(t, tt, "RatioRight")
		assertSameLine(t, "RatioLeft", leftBox, "RatioRight", rightBox)
		contentWidth := float32(720 - 48)
		expectedSplitX := float32(24) + contentWidth*2/3
		if math.Abs(float64(rightBox.X-(expectedSplitX+12))) > 8 {
			t.Fatalf("Card 2:1 flex split placed RatioRight at x=%.1f, want ~%.1f (left=%+v right=%+v)", rightBox.X, expectedSplitX+12, leftBox, rightBox)
		}
		if got := svgPixels(tt.Image(), color.RGBA{0x02, 0x85, 0xff, 0xff}).count; got < 100 {
			t.Fatalf("Card explicit background #0285ff painted only %d pixels", got)
		}
	})
}

func TestIconButtonDisabledBlocksClicksAndPopoverTrigger(t *testing.T) {
	view := statementView(t,
		`$x = 0`,
		`$locked = true`,
		`root = Col([`+
			`Row([`+
			`IconButton("trash", @Set($x, $x + 1), label: "Delete", disabled: true),`+
			`IconButton("trash", @Set($x, $x + 10), label: "DeleteActive", disabled: false),`+
			`IconButton("trash", @Set($x, $x + 100), label: "DynamicDelete", disabled: $locked),`+
			`Button("Unlock", @Set($locked, false)),`+
			`Popover(IconButton("bell", null, label: "MutedAlerts", disabled: true), [Text("HiddenPopoverContent")])`+
			`], gap: 2),`+
			`Text("X:" + $x)`+
			`])`,
	)
	tt := shownSized(t, view, 720, 600)

	disabledBtn, ok := tt.AccessByRole(ui.RoleButton, "Delete")
	if !ok || !disabledBtn.Disabled {
		t.Fatalf("Delete IconButton = %+v, ok=%v; want Disabled=true", disabledBtn, ok)
	}
	activeBtn, ok := tt.AccessByRole(ui.RoleButton, "DeleteActive")
	if !ok || activeBtn.Disabled {
		t.Fatalf("DeleteActive IconButton = %+v, ok=%v; want Disabled=false", activeBtn, ok)
	}
	dynBtn, ok := tt.AccessByRole(ui.RoleButton, "DynamicDelete")
	if !ok || !dynBtn.Disabled {
		t.Fatalf("DynamicDelete IconButton = %+v, ok=%v; want initial Disabled=true", dynBtn, ok)
	}

	tt.ClickAt(disabledBtn.Bounds.Center())
	tt.ClickAt(dynBtn.Bounds.Center())
	mutedBtn, ok := tt.AccessByRole(ui.RoleButton, "MutedAlerts")
	if !ok || !mutedBtn.Disabled {
		t.Fatalf("MutedAlerts IconButton = %+v, ok=%v; want Disabled=true", mutedBtn, ok)
	}
	tt.ClickAt(mutedBtn.Bounds.Center())
	tt.Frame()
	if got := texts(tt); !strings.Contains(got, "X:0") || strings.Contains(got, "HiddenPopoverContent") {
		t.Fatalf("disabled IconButtons must ignore clicks and popover toggles:\n%s", got)
	}

	if err := tt.Click("DeleteActive"); err != nil {
		t.Fatal(err)
	}
	if got := texts(tt); !strings.Contains(got, "X:10") {
		t.Fatalf("enabled IconButton did not fire action:\n%s", got)
	}

	if err := tt.Click("Unlock"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	dynBtn, ok = tt.AccessByRole(ui.RoleButton, "DynamicDelete")
	if !ok || dynBtn.Disabled {
		t.Fatalf("DynamicDelete after Unlock = %+v, ok=%v; want Disabled=false", dynBtn, ok)
	}
	if err := tt.Click("DynamicDelete"); err != nil {
		t.Fatal(err)
	}
	if got := texts(tt); !strings.Contains(got, "X:110") {
		t.Fatalf("unlocked IconButton did not fire action:\n%s", got)
	}
}

func TestSvgTextOpacityParsesAndRendersCleanly(t *testing.T) {
	view := statementView(t,
		`root = Col([Svg([`+
			`SvgText("A", 15, 22, size: 16, fill: "#0285ff", anchor: "middle", weight: "semibold", opacity: 0.5),`+
			`SvgText("B", 50, 22, size: 16, fill: "#0285ff", anchor: "middle", weight: "semibold", opacity: 1),`+
			`SvgText("C", 85, 22, size: 16, fill: "#0285ff", anchor: "middle", weight: "semibold", opacity: 0),`+
			`SvgText("D", 15, 44, size: 12, fill: "#0285ff", anchor: "middle", opacity: -0.5),`+
			`SvgText("E", 50, 44, size: 12, fill: "#0285ff", anchor: "middle", opacity: 2.0)`+
			`], "0 0 100 50", label: "Opacity diagram")])`,
	)
	tt, text := shown(t, view, 520, nil)
	for _, forbidden := range []string{"was left out", "not a component", "never defined"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("SvgText opacity reported %q:\n%s", forbidden, text)
		}
	}
	box, ok := tt.AccessByRole(ui.RoleImage, "Opacity diagram")
	if !ok || box.Bounds.W <= 0 || box.Bounds.H <= 0 {
		t.Fatalf("missing Opacity diagram: ok=%v box=%+v", ok, box)
	}
	img := tt.Image()
	bg := img.RGBAAt(int(box.Bounds.X+2), int(box.Bounds.Y+2))
	regionMaxDiff := func(xStart, xEnd, yStart, yEnd float32) int {
		x0 := int(box.Bounds.X + box.Bounds.W*xStart)
		x1 := int(box.Bounds.X + box.Bounds.W*xEnd)
		y0 := int(box.Bounds.Y + box.Bounds.H*yStart)
		y1 := int(box.Bounds.Y + box.Bounds.H*yEnd)
		best := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				px := img.RGBAAt(x, y)
				d := abs(int(px.R)-int(bg.R)) + abs(int(px.G)-int(bg.G)) + abs(int(px.B)-int(bg.B))
				if d > best {
					best = d
				}
			}
		}
		return best
	}
	halfDiff := regionMaxDiff(0.05, 0.25, 0.05, 0.50)
	fullDiff := regionMaxDiff(0.40, 0.60, 0.05, 0.50)
	zeroDiff := regionMaxDiff(0.75, 0.95, 0.05, 0.50)
	negClampedDiff := regionMaxDiff(0.05, 0.25, 0.55, 0.95)
	overClampedDiff := regionMaxDiff(0.40, 0.60, 0.55, 0.95)
	if fullDiff < 120 {
		t.Fatalf("opacity 1 SvgText did not draw visibly: maxDiff=%d", fullDiff)
	}
	if halfDiff <= 20 || halfDiff >= fullDiff-20 {
		t.Fatalf("opacity 0.5 SvgText diff=%d not strictly between background and opacity 1 diff=%d", halfDiff, fullDiff)
	}
	if zeroDiff > 10 {
		t.Fatalf("opacity 0 SvgText drew visible pixels: maxDiff=%d", zeroDiff)
	}
	if negClampedDiff > 10 {
		t.Fatalf("opacity -0.5 SvgText was not clamped to 0: maxDiff=%d", negClampedDiff)
	}
	if overClampedDiff < 120 {
		t.Fatalf("opacity 2.0 SvgText did not draw visibly: maxDiff=%d", overClampedDiff)
	}
}

func TestSegmentedControlResponsiveAcrossViewports(t *testing.T) {
	longOpts := `[{value: "overview", label: "Overview"}, {value: "deployments", label: "Deployments"}, {value: "observability", label: "Observability"}, {value: "incidents", label: "Incidents"}, {value: "compliance", label: "Compliance"}, {value: "architecture", label: "Architecture"}]`

	cases := []struct {
		name       string
		statements []string
	}{
		{
			name: "Col non-block 6 options",
			statements: []string{
				`$tab = "overview"`,
				`root = Col([SegmentedControl($tab, ` + longOpts + `), Text("TAB:" + $tab)])`,
			},
		},
		{
			name: "Row non-block 6 options with sibling Button",
			statements: []string{
				`$tab = "overview"`,
				`root = Col([Row([SegmentedControl($tab, ` + longOpts + `), Button("Reset", @Set($tab, "overview"))], gap: 2), Text("TAB:" + $tab)])`,
			},
		},
		{
			name: "Col block 6 options",
			statements: []string{
				`$tab = "overview"`,
				`root = Col([SegmentedControl($tab, ` + longOpts + `, block: true), Text("TAB:" + $tab)])`,
			},
		},
		{
			name: "Row block 6 options with sibling Button",
			statements: []string{
				`$tab = "overview"`,
				`root = Col([Row([SegmentedControl($tab, ` + longOpts + `, block: true), Button("Reset", @Set($tab, "overview"))], gap: 2), Text("TAB:" + $tab)])`,
			},
		},
		{
			name: "Col align start non-block 6 options",
			statements: []string{
				`$tab = "overview"`,
				`root = Col([Col([SegmentedControl($tab, ` + longOpts + `)], align: "start"), Text("TAB:" + $tab)])`,
			},
		},
	}

	for _, tc := range cases {
		for _, width := range []int{380, 720, 1080} {
			t.Run(tc.name+"/"+strconv.Itoa(width), func(t *testing.T) {
				tt := shownSized(t, statementView(t, tc.statements...), width, 900)
				assertNoViewportOverflow(t, tt, width)

				first, ok := tt.AccessByRole(ui.RoleRadio, "Overview")
				if !ok || first.Bounds.W <= 0 || first.Bounds.H <= 0 {
					t.Fatalf("width %d: missing Overview segment: ok=%v info=%+v", width, ok, first)
				}
				assertInViewport(t, "Overview", first.Bounds, width, 1)

				if err := tt.Click("Deployments"); err != nil {
					t.Fatal(err)
				}
				if got := texts(tt); !strings.Contains(got, "TAB:deployments") {
					t.Fatalf("width %d: clicking Deployments failed:\n%s", width, got)
				}

				last, ok := tt.AccessByRole(ui.RoleRadio, "Architecture")
				if !ok {
					t.Fatalf("width %d: missing Architecture segment", width)
				}
				if last.Offscreen || last.Bounds.W < 10 {
					scroller := findHorizontalScroller(t, tt, first.Bounds, width)
					tt.Scroll(scroller.Center(), 4000, 0)
					tt.Frame()
					tt.Frame()
					last, ok = tt.AccessByRole(ui.RoleRadio, "Architecture")
					if !ok || last.Offscreen || last.Bounds.W <= 0 {
						t.Fatalf("width %d: Architecture remained offscreen after scrolling %+v: ok=%v info=%+v", width, scroller, ok, last)
					}
					assertInViewport(t, "Architecture", last.Bounds, width, 1)
				} else {
					assertInViewport(t, "Architecture", last.Bounds, width, 1)
				}

				if err := tt.Click("Architecture"); err != nil {
					t.Fatal(err)
				}
				if got := texts(tt); !strings.Contains(got, "TAB:architecture") {
					t.Fatalf("width %d: clicking Architecture failed:\n%s", width, got)
				}
			})
		}
	}

	t.Run("block-short-options-fit-without-scrolling-at-380", func(t *testing.T) {
		tt := shownSized(t, statementView(t,
			`$tab = "all"`,
			`root = Col([SegmentedControl($tab, [{value: "all", label: "All"}, {value: "open", label: "Open"}, {value: "done", label: "Done"}], block: true), Text("TAB:" + $tab)])`,
		), 380, 900)
		assertNoViewportOverflow(t, tt, 380)
		for _, label := range []string{"All", "Open", "Done"} {
			seg, ok := tt.AccessByRole(ui.RoleRadio, label)
			if !ok || seg.Offscreen {
				t.Fatalf("segment %q not directly visible at 380: ok=%v info=%+v", label, ok, seg)
			}
			assertInViewport(t, label, seg.Bounds, 380, 60)
		}
		if err := tt.Click("Done"); err != nil {
			t.Fatal(err)
		}
		if got := texts(tt); !strings.Contains(got, "TAB:done") {
			t.Fatalf("clicking Done failed:\n%s", got)
		}
	})
}

func TestRadioGroupPillsAndLongButtonNoOverflowAt380(t *testing.T) {
	view := statementView(t,
		`$choice = "alpha"`,
		`$ran = 0`,
		`root = Col([`+
			`RadioGroup($choice, [`+
			`{value: "alpha", label: "North America"},`+
			`{value: "beta", label: "Western Europe"},`+
			`{value: "gamma", label: "Asia Pacific"},`+
			`{value: "delta", label: "Latin America"},`+
			`{value: "epsilon", label: "Middle East & Africa"}`+
			`], label: "Region", variant: "pills"),`+
			`Button("Export complete quarterly telemetry diagnostics archive to CSV", @Set($ran, $ran + 1)),`+
			`Text("OUT:" + $choice + "|" + $ran)`+
			`])`,
	)
	tt := shownSized(t, view, 380, 900)
	assertNoViewportOverflow(t, tt, 380)

	first := accessBounds(t, tt, "North America")
	last := accessBounds(t, tt, "Middle East & Africa")
	assertInViewport(t, "North America", first, 380, 1)
	assertInViewport(t, "Middle East & Africa", last, 380, 1)
	if last.Y <= first.Y+first.H-1 {
		t.Fatalf("RadioGroup pills did not wrap across lines at 380: first=%+v last=%+v", first, last)
	}

	btn := accessBounds(t, tt, "Export complete quarterly telemetry diagnostics archive to CSV")
	assertInViewport(t, "Long button", btn, 380, 80)

	if err := tt.Click("Middle East & Africa"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Export complete quarterly telemetry diagnostics archive to CSV"); err != nil {
		t.Fatal(err)
	}
	if got := texts(tt); !strings.Contains(got, "OUT:epsilon|1") {
		t.Fatalf("wrapped pill or clamped button click failed:\n%s", got)
	}
}

func TestPopoverTriggerDisabledUnwrapsSourceWrappers(t *testing.T) {
	view := statementView(t,
		`$locked = true`,
		`root = Col([`+
			`Row([`+
			`Popover(Source(["s1"], [IconButton("info", null, label: "Info", disabled: true)]), [Text("Body")]),`+
			`Popover(Source(["s1"], [Source(["s2"], [Button("NestedBtn", null, disabled: true)])]), [Text("NestedBody")]),`+
			`Popover(Source(["s1"], [IconButton("info", null, label: "DynInfo", disabled: $locked)]), [Text("DynBody")]),`+
			`Button("Unlock", @Set($locked, false)),`+
			`Popover(Source(["s1"], [IconButton("info", null, label: "MultiInfo", disabled: true), Text("MultiLabel")]), [Text("MultiBody")])`+
			`], gap: 2),`+
			`List([ListItem("Static", children: [Popover(Source(["s1"], [IconButton("info", null, label: "StaticInfo", disabled: true)]), [Text("StaticBody")])])])`+
			`])`,
	)
	tt := shownSized(t, view, 720, 600)

	for _, name := range []string{"Info", "NestedBtn", "DynInfo", "StaticInfo"} {
		btn, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || !btn.Disabled {
			t.Fatalf("%s = %+v, ok=%v; want Disabled=true", name, btn, ok)
		}
		center := btn.Bounds.Center()
		anchorCount := 0
		for _, node := range tt.AccessAll() {
			if node.Role != ui.RoleButton {
				continue
			}
			if center.X >= node.Bounds.X && center.X <= node.Bounds.X+node.Bounds.W &&
				center.Y >= node.Bounds.Y && center.Y <= node.Bounds.Y+node.Bounds.H {
				anchorCount++
				if !node.Disabled {
					t.Fatalf("%s enclosing RoleButton %+v must be Disabled=true", name, node)
				}
			}
		}
		if anchorCount == 0 {
			t.Fatalf("%s expected at least one RoleButton at %+v", name, center)
		}
		tt.ClickAt(center)
		tt.Frame()
	}
	for _, hidden := range []string{"Body", "NestedBody", "DynBody", "StaticBody"} {
		if got := texts(tt); strings.Contains(got, hidden) {
			t.Fatalf("disabled Source-wrapped Popover trigger opened %q:\n%s", hidden, got)
		}
	}

	if err := tt.Click("Unlock"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	dynBtn, ok := tt.AccessByRole(ui.RoleButton, "DynInfo")
	if !ok || dynBtn.Disabled {
		t.Fatalf("DynInfo after Unlock = %+v, ok=%v; want Disabled=false", dynBtn, ok)
	}
	if err := tt.Click("DynInfo"); err != nil {
		t.Fatal(err)
	}
	if got := texts(tt); !strings.Contains(got, "DynBody") {
		t.Fatalf("unlocked Source-wrapped Popover trigger did not open:\n%s", got)
	}

	if err := tt.Click("MultiLabel"); err != nil {
		t.Fatal(err)
	}
	if got := texts(tt); !strings.Contains(got, "MultiBody") {
		t.Fatalf("multi-child Source Popover trigger should remain enabled:\n%s", got)
	}
}

func TestFixedWidthBoxWithCenteredColumnKeepsControlsInViewport(t *testing.T) {
	stmts := []string{
		`$name = ""`,
		`$topic = ""`,
		`root = Box([Col([Input($name, "Owner"), Form([Input($topic, "Topic"), Button("Save", @Submit(@Set($name, $topic)))])], 3, "center")], "col", 2, 4, "surface", "lg", true, 720)`,
	}
	for _, width := range []int{380, 720} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			tt := shownSized(t, statementView(t, stmts...), width, 900)
			assertNoViewportOverflow(t, tt, width)
			owner := accessBounds(t, tt, "Owner")
			topic := accessBounds(t, tt, "Topic")
			save := accessBounds(t, tt, "Save")
			for _, item := range []struct {
				name string
				box  ui.Rect
				minW float32
			}{{"Owner", owner, 120}, {"Topic", topic, 120}, {"Save", save, 1}} {
				if item.box.X < 0 {
					t.Fatalf("%s x=%.1f is negative at width %d (bounds=%+v)", item.name, item.box.X, width, item.box)
				}
				assertInViewport(t, item.name, item.box, width, item.minW)
			}
			if width == 380 {
				if err := tt.Click("Save"); err != nil {
					t.Fatalf("Save button in clamped centered Box is not clickable at 380: %v", err)
				}
			}
		})
	}
}

func TestFlexColumnsRowStacksBelowReadableWidth(t *testing.T) {
	stmts := []string{
		`root = Row([Col([Title("68.50"), Text("Subtotal")], flex: 1), Col([Title("140.25"), Text("Total")], flex: 1)], gap: 3)`,
	}
	for _, width := range []int{380, 720, 1080} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			tt := shownSized(t, statementView(t, stmts...), width, 900)
			assertNoViewportOverflow(t, tt, width)
			left := accessBounds(t, tt, "68.50")
			right := accessBounds(t, tt, "140.25")
			for _, box := range []ui.Rect{left, right} {
				if box.X < 0 {
					t.Fatalf("column x=%.1f is negative at width %d (bounds=%+v)", box.X, width, box)
				}
				assertInViewport(t, "column", box, width, 1)
			}
			if width == 380 {
				assertInViewport(t, "left column", left, width, 200)
				assertInViewport(t, "right column", right, width, 200)
				if right.Y < left.Y+left.H-0.5 {
					t.Fatalf("columns did not stack vertically at 380: left=%+v right=%+v", left, right)
				}
				if math.Abs(float64(left.X-right.X)) > 1 {
					t.Fatalf("stacked columns do not share a left edge at 380: left=%+v right=%+v", left, right)
				}
			} else {
				assertSameLine(t, "left column", left, "right column", right)
				if right.X < left.X+left.W-0.5 {
					t.Fatalf("columns should stay side by side at %d: left=%+v right=%+v", width, left, right)
				}
			}
		})
	}
}

func TestFlexColumnsRowKeepsExplicitWrapAndFixedWidth(t *testing.T) {
	cases := []struct {
		name string
		root string
	}{
		{"no-wrap", `root = Row([Col([Title("68.50"), Text("Subtotal")], flex: 1), Col([Title("140.25"), Text("Total")], flex: 1)], gap: 3, wrap: false)`},
		{"fixed-width", `root = Row([Col([Title("68.50"), Text("Subtotal")], flex: 1), Col([Title("140.25"), Text("Total")], flex: 1)], gap: 3, width: 680)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := shownSized(t, statementView(t, tc.root), 380, 900)
			assertNoViewportOverflow(t, tt, 380)
			left := accessBounds(t, tt, "68.50")
			right := accessBounds(t, tt, "140.25")
			if right.X < left.X+left.W-0.5 {
				t.Fatalf("%s: columns stacked despite explicit Row layout intent: left=%+v right=%+v", tc.name, left, right)
			}
			if math.Abs(float64(left.Y-right.Y)) > 1 {
				t.Fatalf("%s: columns are not on the same line: left=%+v right=%+v", tc.name, left, right)
			}
		})
	}
}
