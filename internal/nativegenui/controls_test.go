package nativegenui_test

import (
	"image"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativegenui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func texts(tt *ui.Tester) string {
	tt.Frame()
	tt.Frame()
	var names []string
	for _, el := range tt.AccessAll() {
		names = append(names, el.Name, el.Description)
	}
	return strings.Join(names, "\n")
}

func TestDraggingASliderUpdatesTheTextAndChartThatDependOnIt(t *testing.T) {
	view := statementView(t,
		`$months = 2`,
		`root = Col([Slider($months, 0, 10, 1, "Months", "mo"), Text("Total " + @Format($months * 150, "currency", 0)), Chart("bar", @Each(@Range(0, $months), "m", {month: "M" + m, cost: 150}), "month", ["cost"])])`)
	tt, before := shown(t, view, 600, nil)
	if !strings.Contains(before, "Total $300") {
		t.Fatalf("the starting total is missing in\n%s", before)
	}
	slider, ok := tt.AccessNamed("Months")
	if !ok {
		t.Fatalf("no slider named Months in\n%s", before)
	}
	box := slider.Bounds
	tt.Press(ui.Point{X: box.X + box.W*0.2, Y: box.Y + box.H/2}, 0)
	tt.MoveTo(ui.Point{X: box.X + box.W*0.8, Y: box.Y + box.H/2})
	tt.Release(ui.Point{X: box.X + box.W*0.8, Y: box.Y + box.H/2})
	after := texts(tt)
	if !strings.Contains(after, "Total $1,200") || !strings.Contains(after, "M7") {
		t.Errorf("dragging to 8 months did not update the total and the chart:\n%s", after)
	}
}

func TestAFormChecksItsRulesBeforeAnActionThatSends(t *testing.T) {
	view := statementView(t,
		`$email = ""`, `$sent = 0`,
		`root = Col([Form([Input($email, "Email", "text", "you@example.com", {required: true, email: true}), Button("Subscribe", Action([@Set($sent, $sent + 1), @ToAssistant("Subscribe me")]))]), Text("Sent " + $sent)])`)
	tt, _ := shown(t, view, 600, nil)
	if err := tt.Click("Subscribe"); err != nil {
		t.Fatal(err)
	}
	if got := texts(tt); !strings.Contains(got, "This field is required") || !strings.Contains(got, "Sent 0") {
		t.Fatalf("an empty required field did not stop the action:\n%s", got)
	}
	if err := tt.Click("Email, required"); err != nil {
		t.Fatal(err)
	}
	tt.Type("not an address")
	tt.Click("Subscribe")
	if got := texts(tt); !strings.Contains(got, "Please enter a valid email") || !strings.Contains(got, "Sent 0") {
		t.Fatalf("a malformed address did not stop the action:\n%s", got)
	}
	tt.Click("Email, required")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("ada@example.com")
	tt.Click("Subscribe")
	got := texts(tt)
	if strings.Contains(got, "Please enter") || !strings.Contains(got, "Sent 1") {
		t.Errorf("a valid address did not run the action:\n%s", got)
	}
	if len(tt.OpenedURLs()) != 0 {
		t.Errorf("sending to the assistant opened %v", tt.OpenedURLs())
	}
}

func TestARequiredCheckboxExposesItsInvalidState(t *testing.T) {
	view := statementView(t,
		`$agreed = false`,
		`root = Col([Form([Checkbox($agreed, "I agree", false, {required: true}), Button("Subscribe", @ToAssistant("subscribe"))])])`)
	tt, _ := shown(t, view, 600, nil)
	if err := tt.Click("Subscribe"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	box, ok := tt.AccessByRole(ui.RoleCheckBox, "I agree, required")
	if !ok || !box.Invalid {
		t.Fatalf("required unchecked checkbox = %+v, %v; want invalid", box, ok)
	}
	if err := tt.Click("I agree, required"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	box, _ = tt.AccessByRole(ui.RoleCheckBox, "I agree, required")
	if !box.Checked || box.Invalid {
		t.Fatalf("checked checkbox = %+v; want checked and valid", box)
	}
}

func TestControlsKeepTheirStateOutOfTheViewFile(t *testing.T) {
	path := "testdata/trip.report.md.genui.json"
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	view := statementView(t,
		`$done = false`, `$plan = "a"`, `$n = 1`,
		`root = Col([Checkbox($done, "Booked", true), SegmentedControl($plan, [{value: "a", label: "Basic"}, {value: "b", label: "Plus"}]), RadioGroup($plan, ["a", "b"], "Plan", "pills"), Button("More", @Set($n, $n + 1)), Button("Ask", @ToAssistant("more")), Button("Docs", @OpenUrl("https://example.com/docs")), Button("Script", @OpenUrl("javascript:alert(1)")), Text(($done ? "Booked" : "Open") + " " + $plan + " " + $n)])`)
	tt, got := shown(t, view, 600, nil)
	if !strings.Contains(got, "Open a 1") {
		t.Fatalf("starting state is missing in\n%s", got)
	}
	for _, name := range []string{"Booked", "Plus", "More", "Ask", "Docs", "Script"} {
		if err := tt.Click(name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		tt.Frame()
	}
	if got := texts(tt); !strings.Contains(got, "Booked b 2") {
		t.Errorf("the controls did not change the page:\n%s", got)
	}
	if opened := tt.OpenedURLs(); len(opened) != 1 || opened[0] != "https://example.com/docs" {
		t.Errorf("opened %v, want only the web address", opened)
	}
	reopened := statementView(t, `$n = 1`, `root = Col([Text("n " + $n)])`)
	if _, got := shown(t, reopened, 600, nil); !strings.Contains(got, "n 1") {
		t.Errorf("a reopened view did not start from its defaults:\n%s", got)
	}
	if now, _ := os.ReadFile(path); string(now) != string(saved) {
		t.Error("interaction wrote to a view file")
	}
}

func TestATimerCountsItsSecondsDownAndACelebrationStaysStillUnderReducedMotion(t *testing.T) {
	view := statementView(t,
		`$left = 3`,
		`root = Col([Timer($left, "Rest"), Text($left == 0 ? "Time is up" : "Left " + $left), Celebration($left == 0), Flashcard("Bonjour", "Hello", "French")])`)
	var reader nativegenui.Reading
	reader.Load(view)
	tt := ui.NewTester(reader.View, 600, 600)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	if got := texts(tt); !strings.Contains(got, "00:03") || !strings.Contains(got, "Bonjour") {
		t.Fatalf("the timer and card are missing in\n%s", got)
	}
	tt.Click("Start")
	for range 3 {
		tt.Advance(time.Second)
		tt.Frame()
	}
	if got := texts(tt); !strings.Contains(got, "Time is up") || !strings.Contains(got, "00:00") {
		t.Errorf("the timer did not reach zero:\n%s", got)
	}
	if tt.FrameRequested() {
		t.Error("a frame is still pending under reduced motion")
	}
	tt.Click("Bonjour")
	if got := texts(tt); !strings.Contains(got, "Hello") {
		t.Errorf("the card did not flip:\n%s", got)
	}
}

func TestPressingTheTextInsideAPressableOrAFlashcardCounts(t *testing.T) {
	view := statementView(t, `$n = 0`,
		`root = Col([Pressable([Text("Tap this tile")], @Set($n, $n + 1)), Text("Taps " + $n), Flashcard([Text("Front words")], [Text("Back words")])])`)
	tt, _ := shown(t, view, 600, nil)
	for _, name := range []string{"Tap this tile", "Front words"} {
		box, ok := tt.Find(name)
		if !ok {
			t.Fatalf("%q is not shown", name)
		}
		tt.Press(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, 0)
		tt.Release(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
		tt.Frame()
	}
	if got := texts(tt); !strings.Contains(got, "Taps 1") || !strings.Contains(got, "back side") {
		t.Errorf("pressing the text did nothing:\n%s", got)
	}
}

func TestANumberFieldWithoutAVariableStaysEmptyOnceCleared(t *testing.T) {
	view := statementView(t, `root = Col([Form([Input(5, "Seats", "number", null, {required: true}), Button("Book", @ToAssistant("book"))])])`)
	tt, _ := shown(t, view, 600, nil)
	tt.Click("Seats, required")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Click("Book")
	if got := texts(tt); !strings.Contains(got, "This field is required") {
		t.Errorf("the cleared field passed its required rule:\n%s", got)
	}
}

func TestLoadingAViewAgainStopsItsRunningTimer(t *testing.T) {
	lines := []string{`$left = 30`, `root = Col([Timer($left, "Rest")])`}
	var reader nativegenui.Reading
	reader.Load(statementView(t, lines...))
	tt := ui.NewTester(reader.View, 600, 400)
	tt.Frame()
	tt.Click("Start")
	tt.Advance(2 * time.Second)
	tt.Frame()
	reader.Load(statementView(t, lines...))
	tt.Advance(5 * time.Second)
	if got := texts(tt); !strings.Contains(got, "00:28") || !strings.Contains(got, "Start") {
		t.Errorf("the reloaded timer kept running, or lost the time it had reached:\n%s", got)
	}
}

const termSlider = `Slider($months, 1, 24, 1, "Term", "mo", [{value: 1, label: "1 mo"}, {value: 6, label: "6 mo"}, {value: 12, label: "12 mo"}, {value: 24, label: "24 mo"}])`

func TestASlidersMarkLabelsSitWhereTheirValuesAreOnTheTrack(t *testing.T) {
	for _, width := range []int{760, 340} {
		tt, _ := shown(t, statementView(t, `$months = 8`, `root = Col([`+termSlider+`])`), width, nil)
		slider, ok := tt.AccessNamed("Term")
		if !ok {
			t.Fatalf("width %d: no slider named Term", width)
		}
		track := slider.Bounds
		center := func(label string) float32 {
			box, ok := tt.Find(label)
			if !ok {
				t.Fatalf("width %d: %q is not shown", width, label)
			}
			if box.X < track.X-1 || box.X+box.W > track.X+track.W+1 {
				t.Errorf("width %d: %q spans %v to %v, outside the track %v to %v", width, label, box.X, box.X+box.W, track.X, track.X+track.W)
			}
			return box.X + box.W/2
		}
		first, six, twelve, last := center("1 mo"), center("6 mo"), center("12 mo"), center("24 mo")
		month := (twelve - six) / 6
		if month < 4 {
			t.Fatalf("width %d: 6 and 12 are %v apart", width, twelve-six)
		}
		if lo := six - 5*month; lo < track.X || lo > track.X+16 {
			t.Errorf("width %d: 6 and 12 put 1 at %v, the track starts at %v", width, lo, track.X)
		}
		if hi := twelve + 12*month; hi > track.X+track.W || hi < track.X+track.W-16 {
			t.Errorf("width %d: 6 and 12 put 24 at %v, the track ends at %v", width, hi, track.X+track.W)
		}
		if first > six-4*month || last < twelve+11*month {
			t.Errorf("width %d: the end marks sit at %v and %v, more than a month from 1 and 24", width, first, last)
		}
	}
}

func TestASlidersMarkLabelsNeverTouchEachOther(t *testing.T) {
	for name, slider := range map[string]struct {
		marks          string
		byValue, shown []string
	}{
		"a label touching the one before it": {`{value: 0, label: "0%"}, {value: 48, label: "48%"}, {value: 50, label: "50%"}, {value: 100, label: "100%"}`, []string{"0%", "48%", "50%", "100%"}, []string{"0%", "48%", "100%"}},
		"a label touching the last one":      {`{value: 0, label: "0%"}, {value: 50, label: "50%"}, {value: 98, label: "98%"}, {value: 100, label: "100%"}`, []string{"0%", "50%", "98%", "100%"}, []string{"0%", "50%", "100%"}},
		"marks listed out of value order":    {`{value: 100, label: "100%"}, {value: 50, label: "50%"}, {value: 0, label: "0%"}, {value: 48, label: "48%"}`, []string{"0%", "48%", "50%", "100%"}, []string{"0%", "48%", "100%"}},
		"labels with room between them":      {`{value: 0, label: "0%"}, {value: 25, label: "25%"}, {value: 50, label: "50%"}, {value: 75, label: "75%"}, {value: 100, label: "100%"}`, []string{"0%", "25%", "50%", "75%", "100%"}, []string{"0%", "25%", "50%", "75%", "100%"}},
	} {
		for _, width := range []int{760, 340} {
			tt, _ := shown(t, statementView(t, `$share = 20`, `root = Col([Slider($share, 0, 100, 1, "Share", "%", [`+slider.marks+`])])`), width, nil)
			var found []string
			before, end := "", float32(math.Inf(-1))
			for _, label := range slider.byValue {
				box, ok := tt.Find(label)
				if !ok || box.W == 0 {
					continue
				}
				if box.X <= end {
					t.Errorf("%s, width %d: %q starts at %v, %q before it ends at %v", name, width, label, box.X, before, end)
				}
				found, before, end = append(found, label), label, box.X+box.W
			}
			if !slices.Equal(found, slider.shown) {
				t.Errorf("%s, width %d: the labels shown are %q, want %q", name, width, found, slider.shown)
			}
		}
	}
}

func TestClickingASlidersTrackSetsTheValueThere(t *testing.T) {
	tt, before := shown(t, statementView(t, `$months = 8`, `root = Col([`+termSlider+`, Text("Pay for " + $months + " months")])`), 760, nil)
	if !strings.Contains(before, "Pay for 8 months") {
		t.Fatalf("the starting text is missing in\n%s", before)
	}
	slider, _ := tt.AccessNamed("Term")
	for _, mark := range []struct{ label, want string }{{"12 mo", "Pay for 12 months"}, {"6 mo", "Pay for 6 months"}, {"24 mo", "Pay for 24 months"}, {"1 mo", "Pay for 1 months"}} {
		label, ok := tt.Find(mark.label)
		if !ok {
			t.Fatalf("%q is not shown", mark.label)
		}
		tt.ClickAt(ui.Point{X: label.X + label.W/2, Y: slider.Bounds.Y + slider.Bounds.H/2})
		if got := texts(tt); !strings.Contains(got, mark.want) {
			t.Errorf("a click on the track above %q did not give %q:\n%s", mark.label, mark.want, got)
		}
	}
}

func TestPressingSpaceOrEnterOnASliderLeavesItsValueWhereItWas(t *testing.T) {
	tt, before := shown(t, statementView(t, `$months = 8`, `root = Col([`+termSlider+`, Text("Pay for " + $months + " months")])`), 760, nil)
	if !strings.Contains(before, "Pay for 8 months") {
		t.Fatalf("the starting text is missing in\n%s", before)
	}
	slider, _ := tt.AccessNamed("Term")
	track := slider.Bounds
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Term") {
		t.Fatal("Tab did not focus the slider")
	}
	tt.MoveTo(ui.Point{X: track.X + track.W*0.9, Y: track.Y + track.H/2})
	for name, key := range map[string]ui.Key{"Space": ui.KeySpace, "Enter": ui.KeyEnter} {
		tt.Key(0, key)
		if got := texts(tt); !strings.Contains(got, "Pay for 8 months") {
			t.Errorf("%s with the pointer resting over the track moved the value:\n%s", name, got)
		}
	}
	tt.Key(0, ui.KeyRight)
	if got := texts(tt); !strings.Contains(got, "Pay for 9 months") {
		t.Errorf("the right arrow did not move the focused slider one step:\n%s", got)
	}
	last, ok := tt.Find("24 mo")
	if !ok {
		t.Fatal("the last mark is not shown")
	}
	tt.ClickAt(ui.Point{X: last.X + last.W/2, Y: track.Y + track.H/2})
	if got := texts(tt); !strings.Contains(got, "Pay for 24 months") {
		t.Errorf("a click on the track of the focused slider did not set the value there:\n%s", got)
	}
	tt.Key(0, ui.KeySpace)
	if got := texts(tt); !strings.Contains(got, "Pay for 24 months") {
		t.Errorf("Space after a click moved the value:\n%s", got)
	}
}

func shade(t *testing.T, img *image.RGBA, x, y float32) int {
	t.Helper()
	at := image.Pt(int(x), int(y))
	if !at.In(img.Rect) {
		t.Fatalf("%v is outside the %v window", at, img.Rect)
	}
	pixel := img.RGBAAt(at.X, at.Y)
	return (int(pixel.R) + int(pixel.G) + int(pixel.B)) / 3
}

const planChoice = `SegmentedControl($plan, [{value: "a", label: "Basic"}, {value: "b", label: "Plus"}, {value: "c", label: "Team"}])`

func TestTheChosenSegmentIsRaisedAboveARecessedTrack(t *testing.T) {
	for _, block := range []string{"", ", true"} {
		statement := strings.TrimSuffix(planChoice, ")") + block + ")"
		tt, _ := shown(t, statementView(t, `$plan = "b"`, `root = Col([`+statement+`])`), 520, nil)
		img := tt.Image()
		edge := func(name string) (int, ui.AccessInfo) {
			segment, ok := tt.AccessByRole(ui.RoleRadio, name)
			if !ok {
				t.Fatalf("no segment named %s", name)
			}
			return shade(t, img, segment.Bounds.X+5, segment.Bounds.Y+segment.Bounds.H/2), segment
		}
		chosen, plus := edge("Plus")
		if !plus.Checked {
			t.Errorf("block %q: Plus is not reported as chosen", block)
		}
		first, basic := edge("Basic")
		last, _ := edge("Team")
		page := shade(t, img, basic.Bounds.X+40, basic.Bounds.Y+basic.Bounds.H+30)
		if first != last {
			t.Errorf("block %q: the segments not chosen are shaded %d and %d", block, first, last)
		}
		if chosen-first < 16 {
			t.Errorf("block %q: the chosen segment is shaded %d and the others %d, too close to tell apart", block, chosen, first)
		}
		if page-first < 16 {
			t.Errorf("block %q: the track is shaded %d on a page shaded %d, not recessed", block, first, page)
		}
	}
}

func TestChoosingASegmentMovesTheChoiceAtOnceUnderReducedMotion(t *testing.T) {
	view := func() *nativegenui.Surface {
		return statementView(t, `$plan = "a"`, `root = Col([`+planChoice+`, Text("Plan " + $plan)])`)
	}
	chosen := func(tt *ui.Tester) string {
		tt.Frame()
		names := ""
		for _, el := range tt.AccessAll() {
			if el.Role == ui.RoleRadio && el.Checked {
				names += el.Name
			}
		}
		return names
	}
	var still nativegenui.Reading
	still.Load(view())
	tt := ui.NewTester(still.View, 520, 300)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("Team"); err != nil {
		t.Fatal(err)
	}
	if tt.FrameRequested() {
		t.Error("a transition is playing under reduced motion")
	}
	if got := chosen(tt); got != "Team" || !tt.HasText("Plan c") {
		t.Errorf("under reduced motion %q is chosen and the page shows %v", got, tt.Texts())
	}
	var moving nativegenui.Reading
	moving.Load(view())
	tt = ui.NewTester(moving.View, 520, 300)
	tt.Frame()
	tt.Click("Team")
	if !tt.FrameRequested() {
		t.Error("the choice does not slide to the new segment when motion is allowed")
	}
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Error("the transition never ends")
	}
	if got := chosen(tt); got != "Team" {
		t.Errorf("after the transition %q is chosen", got)
	}
}

func TestSavedGhostButtonHasARaisedFaceAndStillActs(t *testing.T) {
	view := statementView(t, `$count = 0`, `root = Col([Button("Count", @Set($count, $count + 1), "ghost"), Text("Count is " + $count)])`)
	app, _ := shown(t, view, 600, nil)
	button, ok := app.AccessByRole(ui.RoleButton, "Count")
	if !ok {
		t.Fatal("the saved ghost button did not render")
	}
	x, y := int(button.Bounds.X+button.Bounds.W/2), int(button.Bounds.Y+button.Bounds.H)
	img := app.Image()
	if edge, canvas := img.RGBAAt(x, y-1), img.RGBAAt(x+int(button.Bounds.W)+6, y-1); edge == canvas {
		t.Errorf("Count has no visible bottom edge: button and canvas are both %v", edge)
	}
	if err := app.Click("Count"); err != nil {
		t.Fatal(err)
	}
	if got := texts(app); !strings.Contains(got, "Count is 1") {
		t.Errorf("the saved action did not run: %s", got)
	}
}

func TestCelebrationAnimatesOnPainterFramesAndStopsCleanly(t *testing.T) {
	view := statementView(t,
		`$done = false`,
		`root = Col([Button("Finish", @Set($done, true)), Celebration($done)])`)
	var reader nativegenui.Reading
	reader.Load(view)
	tt := ui.NewTester(reader.View, 400, 320)
	tt.Frame()
	if err := tt.Click("Finish"); err != nil {
		t.Fatal(err)
	}
	if !tt.FrameRequested() {
		t.Fatal("celebration did not schedule painter animation frames")
	}
	tt.Advance(200 * time.Millisecond)
	early := tt.Image()
	tt.Advance(100 * time.Millisecond)
	later := tt.Image()
	diff := 0
	for i := 0; i+3 < len(early.Pix); i += 4 {
		if early.Pix[i] != later.Pix[i] || early.Pix[i+1] != later.Pix[i+1] || early.Pix[i+2] != later.Pix[i+2] {
			diff++
		}
	}
	if diff == 0 {
		t.Fatal("celebration confetti did not advance between animation frames")
	}
	tt.Advance(portrait.Motion.Celebration)
	if tt.FrameRequested() {
		t.Fatal("celebration kept scheduling animation frames after its duration")
	}
}
