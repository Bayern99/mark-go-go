package portrait_test

import (
	"image/color"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const confirmTriggerLabel = "Delete conversation"

type confirmFixture struct {
	open        *ui.Signal[bool]
	confirmed   int
	returnFocus ui.Element
}

func newConfirmFixture() *confirmFixture {
	return &confirmFixture{open: ui.NewSignal(false)}
}

func (f *confirmFixture) view() {
	portrait.SetTheme(portrait.DefaultSpace, false)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(24)).Children(func() {
		trigger := portrait.SecondaryButton(confirmTriggerLabel, confirmTriggerLabel).Ref(&f.returnFocus)
		trigger.OnClick(func() { f.open.Set(true) })
	})
	portrait.Confirm(f.open, portrait.ConfirmSpec{
		Title:        "Delete this conversation?",
		Body:         "This action cannot be undone.",
		ConfirmLabel: "Delete",
		CancelLabel:  "Cancel",
		Return:       &f.returnFocus,
		OnConfirm:    func() { f.confirmed++ },
	})
}

func openConfirm(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click(confirmTriggerLabel); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Cancel") {
		t.Fatal("opening Confirm did not focus Cancel")
	}
}

func assertConfirmClosed(t *testing.T, tt *ui.Tester, f *confirmFixture, confirmed int) {
	t.Helper()
	if f.open.Peek() {
		t.Fatal("dialog is still open")
	}
	if f.confirmed != confirmed {
		t.Fatalf("OnConfirm called %d times, want %d", f.confirmed, confirmed)
	}
	if _, ok := tt.AccessByRole(ui.RoleAlertDialog, "Delete this conversation?"); ok {
		t.Fatal("closed dialog remains in the accessibility tree")
	}
	if !tt.Focused(confirmTriggerLabel) {
		t.Fatal("focus was not returned to the dialog trigger")
	}
}

func TestConfirmDefaultsToCancelAndEnterCancels(t *testing.T) {
	f := newConfirmFixture()
	tt := ui.NewTester(f.view, 600, 400)
	tt.Frame()
	openConfirm(t, tt)
	cancel, _ := tt.AccessByRole(ui.RoleButton, "Cancel")
	confirm, _ := tt.AccessByRole(ui.RoleButton, "Delete")
	if !cancel.Focused || confirm.Focused {
		t.Fatalf("Cancel focused = %v, Delete focused = %v", cancel.Focused, confirm.Focused)
	}
	tt.Key(0, ui.KeyEnter)
	assertConfirmClosed(t, tt, f, 0)
	uitest.AssertReactiveClean(t, tt)
}

func TestConfirmEscapeAndBackdropAreCancel(t *testing.T) {
	for _, close := range []string{"escape", "backdrop"} {
		t.Run(close, func(t *testing.T) {
			f := newConfirmFixture()
			tt := ui.NewTester(f.view, 600, 400)
			tt.Frame()
			openConfirm(t, tt)
			if close == "escape" {
				tt.Key(0, ui.KeyEscape)
			} else {
				tt.ClickAt(ui.Point{X: 5, Y: 5})
			}
			assertConfirmClosed(t, tt, f, 0)
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestConfirmButtonsCloseAndOnlyConfirmRunsTheAction(t *testing.T) {
	for _, button := range []string{"Cancel", "Delete"} {
		t.Run(button, func(t *testing.T) {
			f := newConfirmFixture()
			tt := ui.NewTester(f.view, 600, 400)
			tt.Frame()
			openConfirm(t, tt)
			if err := tt.Click(button); err != nil {
				t.Fatal(err)
			}
			want := 0
			if button == "Delete" {
				want = 1
			}
			assertConfirmClosed(t, tt, f, want)
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestConfirmReturnsFocusWhenCallerClosesIt(t *testing.T) {
	f := newConfirmFixture()
	tt := ui.NewTester(f.view, 600, 400)
	tt.Frame()
	openConfirm(t, tt)
	f.open.Set(false)
	tt.Frame()
	assertConfirmClosed(t, tt, f, 0)
	uitest.AssertReactiveClean(t, tt)
}

func TestConfirmAccessibilityGeometryAndScrim(t *testing.T) {
	for _, tc := range []struct {
		width     int
		wantPanel float32
	}{{600, 420}, {300, 252}} {
		f := newConfirmFixture()
		tt := ui.NewTester(f.view, float32(tc.width), 400)
		tt.Frame()
		before := tt.Image().RGBAAt(5, 5)
		openConfirm(t, tt)
		tt.Advance(time.Second)
		dialog, ok := tt.AccessByRole(ui.RoleAlertDialog, "Delete this conversation?")
		if !ok || dialog.Description != "This action cannot be undone." {
			t.Fatalf("dialog accessibility = %+v, %v", dialog, ok)
		}
		if dialog.Bounds.W != tc.wantPanel {
			t.Fatalf("window %d: panel width %v, want %v", tc.width, dialog.Bounds.W, tc.wantPanel)
		}
		after := tt.Image().RGBAAt(5, 5)
		if before.R == after.R || after.R < 220 || after.R > 235 {
			t.Fatalf("scrim changed the paper from %v to %v, want an unblurred 12%% dim", before, after)
		}
		uitest.AssertReactiveClean(t, tt)
	}
}

func TestConfirmUsesRightAlignedCancelThenDangerButton(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	f := newConfirmFixture()
	tt := ui.NewTester(f.view, 600, 400)
	tt.Frame()
	openConfirm(t, tt)
	tt.Advance(time.Second)
	dialog, _ := tt.AccessByRole(ui.RoleAlertDialog, "Delete this conversation?")
	cancel, _ := tt.AccessByRole(ui.RoleButton, "Cancel")
	confirm, _ := tt.AccessByRole(ui.RoleButton, "Delete")
	if cancel.Bounds.X >= confirm.Bounds.X {
		t.Fatalf("Cancel at %+v is not before Delete at %+v", cancel.Bounds, confirm.Bounds)
	}
	if got, want := confirm.Bounds.X+confirm.Bounds.W, dialog.Bounds.X+dialog.Bounds.W-20; got != want {
		t.Fatalf("Delete right edge %v, want panel content edge %v", got, want)
	}
	y := int(cancel.Bounds.Y+cancel.Bounds.H) + 1
	if shadow, panel := luma(tt, int(cancel.Bounds.X+cancel.Bounds.W/2), y), luma(tt, int(cancel.Bounds.X)-8, y); shadow >= panel {
		t.Fatalf("Cancel has no visible relief below its edge: %d on %d", shadow, panel)
	}
	px := tt.Image().RGBAAt(int(confirm.Bounds.X+4), int(confirm.Bounds.Y+confirm.Bounds.H/2))
	want := tok.Tones.Danger.Solid
	if px.R != want.R || px.G != want.G || px.B != want.B {
		t.Fatalf("Delete fill = #%02x%02x%02x, want Danger #%02x%02x%02x", px.R, px.G, px.B, want.R, want.G, want.B)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestDialogShellScrimMotionFollowsInputAndReduceMotion(t *testing.T) {
	for _, tc := range []struct {
		name         string
		keyboard     bool
		reduceMotion bool
		wantPending  bool
	}{
		{name: "pointer", wantPending: true},
		{name: "keyboard", keyboard: true},
		{name: "reduce motion", reduceMotion: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newConfirmFixture()
			tt := ui.NewTesterWith(f.view, 600, 400, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: tc.reduceMotion}})
			tt.Frame()
			if tc.keyboard {
				tt.Key(0, ui.KeyTab)
				tt.Key(0, ui.KeyEnter)
			} else {
				openConfirm(t, tt)
			}
			if !f.open.Peek() || tt.FrameRequested() != tc.wantPending {
				t.Fatalf("open=%v frame requested=%v, want %v", f.open.Peek(), tt.FrameRequested(), tc.wantPending)
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestNestedDialogUsesOnlySubtleScrim(t *testing.T) {
	render := func(nested bool) color.RGBA {
		open := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			portrait.SetTheme(portrait.DefaultSpace, false)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
			portrait.DialogShell("nested", open, portrait.DialogSpec{Label: "Confirm", Glass: true, Nested: nested}, func() {})
		}, 600, 400)
		tt.Frame()
		tt.Advance(time.Second)
		uitest.AssertReactiveClean(t, tt)
		return tt.Image().RGBAAt(5, 5)
	}
	nested, ordinary := render(true), render(false)
	if nested.R <= ordinary.R {
		t.Fatalf("nested scrim %v is not subtler than ordinary scrim %v", nested, ordinary)
	}
}

func TestConfirmKeyboardOpeningSkipsPopupTransition(t *testing.T) {
	f := newConfirmFixture()
	tt := ui.NewTester(f.view, 600, 400)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if !tt.Focused(confirmTriggerLabel) {
		t.Fatal("Tab did not focus the trigger")
	}
	tt.Key(0, ui.KeyEnter)
	if !f.open.Peek() || !tt.Focused("Cancel") {
		t.Fatal("Enter did not open Confirm with Cancel focused")
	}
	if tt.FrameRequested() {
		t.Fatal("keyboard-triggered Confirm scheduled a popup transition")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestConfirmSharesDecisionButtonOrgan(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	for _, tc := range []struct {
		name string
		tone portrait.Tone
		fill s.Color
	}{
		{"danger", tok.Tones.Danger, tok.Tones.Danger.Solid},
		{"warning is not destructive", tok.Tones.Warning, tok.Colors.Accent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := ui.NewSignal(true)
			tt := ui.NewTester(onChrome(func() {
				portrait.Confirm(open, portrait.ConfirmSpec{Title: "Discard draft?", Body: "It cannot be undone.", ConfirmLabel: "Discard", Tone: tc.tone})
			}), 600, 400)
			tt.Frame()
			tt.Advance(time.Second)
			confirm, _ := tt.AccessByRole(ui.RoleButton, "Discard")
			img := tt.Image()
			px := img.RGBAAt(int(confirm.Bounds.X+4), int(confirm.Bounds.Y+confirm.Bounds.H/2))
			if px.R != tc.fill.R || px.G != tc.fill.G || px.B != tc.fill.B {
				t.Fatalf("Discard fill = #%02x%02x%02x, want #%02x%02x%02x", px.R, px.G, px.B, tc.fill.R, tc.fill.G, tc.fill.B)
			}
			if err := tt.Click("Discard"); err != nil {
				t.Fatal(err)
			}
			if open.Peek() {
				t.Fatal("Discard did not close the dialog")
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}
