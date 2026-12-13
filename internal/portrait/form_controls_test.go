package portrait_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPortraitFieldsExposeStatesAndEditing(t *testing.T) {
	value := ui.NewSignal("draft")
	query := ui.NewSignal("dark")
	area := ui.NewSignal("notes")
	disabledVal := ui.NewSignal("")
	app := ui.NewTester(onChrome(func() {
		ui.Column().Style(s.Width(260), s.Gap(8)).Children(func() {
			portrait.TextField(value, portrait.FieldSpec{Label: "Service tier", Placeholder: "Tier", Invalid: true}).Frame().Style(s.Width(s.Fill))
			portrait.SearchField(query, portrait.SearchSpec{Label: "Search", Shortcut: []string{"/"}})
			portrait.TextArea(area, portrait.AreaSpec{Label: "Notes", Rows: 2})
			portrait.TextField(disabledVal, portrait.FieldSpec{Label: "Disabled field", Disabled: true})
		})
	}), 520, 300)
	app.Frame()
	if field, ok := app.AccessByRole(ui.RoleTextField, "Service tier"); !ok || !field.Invalid {
		t.Fatalf("invalid field = %+v", field)
	}
	if field, ok := app.AccessByRole(ui.RoleTextField, "Disabled field"); !ok || !field.Disabled {
		t.Fatalf("disabled field = %+v", field)
	}
	if err := app.Click("Clear Search"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if query.Peek() != "" {
		t.Fatalf("clear left query %q", query.Peek())
	}
	if err := app.Click("Service tier"); err != nil {
		t.Fatal(err)
	}
	app.Type(" priority")
	if value.Peek() != "draft priority" {
		t.Fatalf("field value = %q", value.Peek())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPortraitSelectStepperAndSettingsRows(t *testing.T) {
	choice := ui.NewSignal("light")
	resets := 0
	value := ui.NewSignal[float32](16)
	app := ui.NewTester(onChrome(func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			portrait.Select(choice, []portrait.Option{{Value: "light", Label: "Light"}, {Value: "dark", Label: "Dark"}}, portrait.SelectSpec{Label: "Appearance select"})
			portrait.Stepper(value, 15, 18, 1, nil)
			portrait.SettingsCardGroup("Reading", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: "Text size", Description: "Reading size", Reset: func() { resets++ }}, func() {
					portrait.Caption("16 pt")
				})
			})
		})
	}), 560, 320)
	app.Frame()
	if err := app.Click("Appearance select"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if choice.Peek() != "dark" {
		t.Fatalf("select = %q", choice.Peek())
	}
	if err := app.Click("Increase value"); err != nil {
		t.Fatal(err)
	}
	if value.Peek() != 17 {
		t.Fatalf("stepper = %v", value.Peek())
	}
	if err := app.Click("Reset Text size"); err != nil {
		t.Fatal(err)
	}
	if resets != 1 {
		t.Fatalf("resets = %d", resets)
	}
	if _, ok := app.AccessByRole(ui.RoleGroup, "Text size"); !ok {
		t.Fatal("settings row lacks its accessible group")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestStepperKeepsTheReadoutAndClickTargetsBetweenTwoDividers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		dark  bool
		prefs ui.Preferences
	}{
		{name: "light"},
		{name: "dark", dark: true},
		{name: "high contrast", prefs: ui.Preferences{HighContrast: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := ui.NewSignal[float32](18)
			tok := portrait.Resolve(portrait.DefaultSpace, tc.dark)
			app := ui.NewTesterWith(onChromeLook(tok, func() {
				portrait.Stepper(value, 15, 18, 1, func(v float32) string { return fmt.Sprintf("%.0f pt", v) })
			}), 260, 140, ui.TesterOptions{Dark: tc.dark, Preferences: tc.prefs})
			app.Frame()
			button := func(label string) ui.AccessInfo {
				t.Helper()
				info, ok := app.AccessByRole(ui.RoleButton, label)
				if !ok {
					t.Fatalf("missing %q button", label)
				}
				return info
			}
			minus, plus := button("Decrease value"), button("Increase value")
			if minus.Bounds.W != plus.Bounds.W || minus.Bounds.H != plus.Bounds.H || !plus.Disabled {
				t.Fatalf("uneven or incorrectly enabled buttons: %v and %v, plus disabled = %v", minus.Bounds, plus.Bounds, plus.Disabled)
			}
			left, right := minus.Bounds.X+minus.Bounds.W, plus.Bounds.X-1
			text, ok := app.FindText("18 pt")
			if !ok || text.X-left < 6 || right-text.X-text.W < 6 {
				t.Fatalf("readout %v has insufficient room between dividers at %.1f and %.1f", text, left, right)
			}
			y := minus.Bounds.Y + minus.Bounds.H/2
			for _, x := range []float32{left, right} {
				rule := luma(app, int(x), int(y))
				base := luma(app, int(x-2), int(y))
				other := luma(app, int(x+2), int(y))
				if tc.dark && rule <= max(base, other) || !tc.dark && rule >= min(base, other) {
					t.Fatalf("divider %.1f is missing against its adjacent fills: %d, %d, %d", x, base, rule, other)
				}
				app.ClickAt(ui.Point{X: x + 0.5, Y: y})
				if value.Peek() != 18 {
					t.Fatal("clicking a divider changed the value")
				}
			}
			app.ClickAt(ui.Point{X: left - 2, Y: y})
			newText, rendered := app.FindText("17 pt")
			moved := button("Increase value")
			if value.Peek() != 17 || !rendered || newText != text || moved.Disabled || moved.Bounds != plus.Bounds {
				t.Fatalf("size change moved the readout or button: %v, %v, %+v", value.Peek(), newText, moved)
			}
			app.ClickAt(ui.Point{X: plus.Bounds.X + 2, Y: y})
			if value.Peek() != 18 || !button("Increase value").Disabled {
				t.Fatal("clicking the inner edge of the plus key did not reach and stop at the maximum")
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestPortraitDisclosureOutputAndListRow(t *testing.T) {
	open := ui.NewSignal(false)
	clicked := false
	app := ui.NewTester(onChrome(func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			portrait.Disclosure("CLI status", open, portrait.DisclosureSpec{Status: "Healthy"}, func() {
				portrait.Caption("Runtime ready")
			})
			portrait.OutputBlock("Doctor", "No issues")
			portrait.ListRow(portrait.ListRowSpec{Title: "Open document", Detail: "Notes.md"}).OnClick(func() {
				clicked = true
			})
		})
	}), 520, 360)
	app.Frame()
	if app.HasText("Runtime ready") {
		t.Fatal("closed disclosure shows its body")
	}
	if err := app.Click("CLI status"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("Runtime ready") {
		t.Fatal("open disclosure hides its body")
	}
	if err := app.Click("Copy Doctor"); err != nil {
		t.Fatal(err)
	}
	if err := app.Click("Open document"); err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Fatal("list row did not activate")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPortraitDisclosureLandsAtOnceForKeyboard(t *testing.T) {
	open := ui.NewSignal(false)
	app := ui.NewTester(onChrome(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			portrait.Disclosure("Runtime details", open, portrait.DisclosureSpec{}, func() {
				portrait.Caption("Runtime ready")
			})
			portrait.SecondaryButton("Following action", "Following action")
		})
	}), 520, 360)
	app.Frame()
	app.Key(0, ui.KeyTab)
	app.Frame()
	app.Key(0, ui.KeySpace)
	app.Frame()
	if !open.Peek() {
		t.Fatal("Space did not open Disclosure")
	}
	first, ok := app.AccessByRole(ui.RoleButton, "Following action")
	if !ok {
		t.Fatal("Following action not found after opening")
	}
	app.Advance(300 * time.Millisecond)
	app.Frame()
	settled, ok := app.AccessByRole(ui.RoleButton, "Following action")
	if !ok {
		t.Fatal("Following action not found after settling")
	}
	if first.Bounds.Y != settled.Bounds.Y {
		t.Fatalf("keyboard Disclosure animated layout from y=%v to y=%v, want immediate landing", first.Bounds.Y, settled.Bounds.Y)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPortraitDisclosureLandsAtOnceWhenInstant(t *testing.T) {
	open := ui.NewSignal(false)
	instant := ui.NewSignal(false)
	app := ui.NewTester(onChrome(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			portrait.Disclosure("Runtime details", open, portrait.DisclosureSpec{InstantWhen: instant.Peek}, func() {
				portrait.Caption("Runtime ready")
			})
			portrait.SecondaryButton("Following action", "Following action")
		})
	}), 520, 360)
	app.Frame()
	instant.Set(true)
	open.Set(true)
	app.Frame()
	if !app.HasText("Runtime ready") {
		t.Fatal("instant Disclosure hides its body")
	}
	first, ok := app.AccessByRole(ui.RoleButton, "Following action")
	if !ok {
		t.Fatal("Following action not found after opening")
	}
	app.Advance(portrait.Motion.Expand)
	app.Frame()
	settled, ok := app.AccessByRole(ui.RoleButton, "Following action")
	if !ok {
		t.Fatal("Following action not found after settling")
	}
	if first.Bounds.Y != settled.Bounds.Y {
		t.Fatalf("instant Disclosure animated layout from y=%v to y=%v, want immediate landing", first.Bounds.Y, settled.Bounds.Y)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestDisclosureTriggerIsAQuietTitleNotARaisedBar(t *testing.T) {
	open := ui.NewSignal(false)
	app := ui.NewTester(onChrome(func() {
		ui.Column().Style(s.Width(480)).Children(func() {
			portrait.Disclosure("Advanced", open, portrait.DisclosureSpec{}, func() {
				portrait.Caption("Body")
			})
		})
	}), 560, 200)
	app.Frame()
	trigger, ok := app.AccessByRole(ui.RoleDisclosure, "Advanced")
	if !ok {
		t.Fatal("disclosure trigger missing")
	}
	x := int(trigger.Bounds.X + trigger.Bounds.W - 12)
	y := int(trigger.Bounds.Y + trigger.Bounds.H/2)
	chrome := luma(app, int(trigger.Bounds.X)-8, y)
	got := luma(app, x, y)
	if got != chrome {
		t.Fatalf("trigger trailing edge luma %d, want chrome %d (raised bar)", got, chrome)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestDisclosureBodyCardAlignsWithTheCardAbove(t *testing.T) {
	open := ui.NewSignal(true)
	app := ui.NewTester(onChrome(func() {
		ui.Column().Style(s.Width(480), s.Gap(portrait.Settings.GroupGap)).Children(func() {
			portrait.SettingsCardGroup("", func(rows *portrait.Rows) {
				rows.Row(portrait.RowSpec{Title: "Backend", Description: "The agent."}, nil)
			})
			portrait.Disclosure("Advanced", open, portrait.DisclosureSpec{Instant: true, Flush: true}, func() {
				portrait.SettingsCardGroup("", func(rows *portrait.Rows) {
					rows.Row(portrait.RowSpec{Title: "Agent command", Description: "The command."}, nil)
				})
			})
		})
	}), 560, 400)
	app.Frame()
	main, ok := app.AccessByRole(ui.RoleGroup, "Backend")
	if !ok {
		t.Fatal("main card row missing")
	}
	inner, ok := app.AccessByRole(ui.RoleGroup, "Agent command")
	if !ok {
		t.Fatal("disclosure body row missing")
	}
	if inner.Bounds.X != main.Bounds.X {
		t.Fatalf("inner card x=%v, want aligned with main x=%v", inner.Bounds.X, main.Bounds.X)
	}
	if inner.Bounds.W != main.Bounds.W {
		t.Fatalf("inner card w=%v, want same width as main w=%v", inner.Bounds.W, main.Bounds.W)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestTextAreaBareHandsItsEdgeToTheContainer(t *testing.T) {
	for _, tc := range []struct {
		name       string
		bare       bool
		wantBorder bool
	}{
		{"framed", false, true},
		{"bare", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := ui.NewSignal("Reply")
			tt := ui.NewTester(onChrome(func() {
				portrait.TextArea(value, portrait.AreaSpec{Label: "Composer", Rows: 2, Bare: tc.bare})
			}), 320, 200)
			tt.Frame()
			input, ok := tt.AccessByRole(ui.RoleTextField, "Composer")
			if !ok || !input.Multiline {
				t.Fatalf("text area = %+v, found %v", input, ok)
			}
			edge := int(input.Bounds.X - portrait.Form.PadX)
			mid := int(input.Bounds.Y + input.Bounds.H/2)
			chrome := tt.Image().RGBAAt(1, 1)
			got := tt.Image().RGBAAt(edge, mid)
			if tc.wantBorder && got == chrome {
				t.Fatal("framed text area painted no edge")
			}
			if !tc.wantBorder && got != chrome {
				t.Fatalf("bare text area painted %v over the chrome behind it", got)
			}
			inside := tt.Image().RGBAAt(edge+1, mid)
			if !tc.wantBorder && inside != chrome {
				t.Fatalf("bare text area painted its own background %v", inside)
			}
			if tc.wantBorder && inside == chrome {
				t.Fatal("framed text area painted no background")
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}
