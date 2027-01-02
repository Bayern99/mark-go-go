package nativegenui_test

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPopoverTriggerWithActionRunsActionAndToggles(t *testing.T) {
	cases := []struct {
		name    string
		trigger string
		label   string
	}{
		{"Button", `Button("Options", @Set($n, $n + 1))`, "Options"},
		{"IconButton", `IconButton("gear", @Set($n, $n + 1), label: "IconOptions")`, "IconOptions"},
		{"Pressable", `Pressable([Text("TileOptions")], @Set($n, $n + 1))`, "TileOptions"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := shownSized(t, statementView(t,
				`$n = 0`,
				`root = Col([Popover(`+tc.trigger+`, [Text("PopoverBody")]), Text("N:" + $n)])`,
			), 720, 600)
			if got := texts(tt); strings.Contains(got, "PopoverBody") || !strings.Contains(got, "N:0") {
				t.Fatalf("unexpected initial state:\n%s", got)
			}
			if err := tt.Click(tc.label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := texts(tt); !strings.Contains(got, "N:1") || !strings.Contains(got, "PopoverBody") {
				t.Fatalf("first click must run action and open popover:\n%s", got)
			}
			if err := tt.Click(tc.label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := texts(tt); !strings.Contains(got, "N:2") || strings.Contains(got, "PopoverBody") {
				t.Fatalf("second click must run action again and close popover:\n%s", got)
			}
		})
	}
}

func TestPopoverTriggerWithoutActionToggles(t *testing.T) {
	cases := []struct {
		name    string
		trigger string
		label   string
	}{
		{"Button", `Button("PlainOptions", null)`, "PlainOptions"},
		{"IconButton", `IconButton("bell", null, label: "PlainAlerts")`, "PlainAlerts"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := shownSized(t, statementView(t,
				`root = Col([Popover(`+tc.trigger+`, [Text("PlainPopoverBody")])])`,
			), 720, 600)
			if err := tt.Click(tc.label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := texts(tt); !strings.Contains(got, "PlainPopoverBody") {
				t.Fatalf("click without action must open popover:\n%s", got)
			}
			if err := tt.Click(tc.label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := texts(tt); strings.Contains(got, "PlainPopoverBody") {
				t.Fatalf("second click without action must close popover:\n%s", got)
			}
		})
	}
}

func TestPopoverTriggerDisabledWithActionDoesNeither(t *testing.T) {
	tt := shownSized(t, statementView(t,
		`$n = 0`,
		`root = Col([`+
			`Popover(Button("DisabledOptions", @Set($n, $n + 1), disabled: true), [Text("DisabledButtonBody")]),`+
			`Popover(IconButton("bell", @Set($n, $n + 10), label: "DisabledBell", disabled: true), [Text("DisabledIconBody")]),`+
			`Text("N:" + $n)`+
			`])`,
	), 720, 600)
	for _, label := range []string{"DisabledOptions", "DisabledBell"} {
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("missing accessible button %q", label)
		}
		tt.ClickAt(info.Bounds.Center())
		tt.Frame()
	}
	if got := texts(tt); !strings.Contains(got, "N:0") || strings.Contains(got, "DisabledButtonBody") || strings.Contains(got, "DisabledIconBody") {
		t.Fatalf("disabled trigger must neither run action nor toggle popover:\n%s", got)
	}
}

func TestPopoverTriggerSubmitTogglesOnlyWhenValidationPasses(t *testing.T) {
	tt := shownSized(t, statementView(t,
		`$name = ""`,
		`$saved = 0`,
		`root = Form([`+
			`Input($name, "Name", "text", "", {required: true}),`+
			`Popover(Button("SubmitOptions", @Submit(@Set($saved, $saved + 1))), [Text("SubmitPopoverBody")]),`+
			`Text("SAVED:" + $saved)`+
			`])`,
	), 720, 600)
	if err := tt.Click("SubmitOptions"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := texts(tt); !strings.Contains(got, "SAVED:0") || strings.Contains(got, "SubmitPopoverBody") || !strings.Contains(got, "This field is required") {
		t.Fatalf("failed validation must block both submit and popover toggle:\n%s", got)
	}

	if err := tt.Click("Name, required"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Ada")
	if err := tt.Click("SubmitOptions"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := texts(tt); !strings.Contains(got, "SAVED:1") || !strings.Contains(got, "SubmitPopoverBody") {
		t.Fatalf("passing validation must run submit and open popover:\n%s", got)
	}
}
