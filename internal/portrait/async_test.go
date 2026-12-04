package portrait_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestAsyncResultHighlightsAnIdenticalResultAgain(t *testing.T) {
	var operation portrait.AsyncOperation
	app := ui.NewTester(onChrome(func(c *ui.Context) {
		portrait.AsyncResult(c, "refresh-result", &operation)
	}), 480, 80)
	now := app.Now()
	operation.Start()
	operation.Finish("Still not installed", errors.New("Still not installed"), now)
	app.Frame()
	status, ok := app.AccessByRole(ui.RoleStatus, "Still not installed · "+now.Format("15:04:05"))
	if !ok {
		t.Fatal("initial result is missing")
	}
	app.Advance(portrait.Motion.Jump + time.Millisecond)
	app.Frame()
	row := status.Bounds
	settled := region(app.Image(), row)

	now = now.Add(portrait.Motion.Jump + time.Millisecond)
	operation.Start()
	operation.Finish("", errors.New("Still not installed"), now)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleStatus, "Still not installed · "+now.Format("15:04:05")); !ok {
		t.Fatal("repeated result is missing")
	}
	if differs(settled, region(app.Image(), row)) == 0 {
		t.Fatal("identical completed result was not highlighted again")
	}
}

func TestAsyncButtonShowsImmediateFeedbackAndRefreshesRepeatedResults(t *testing.T) {
	var operation portrait.AsyncOperation
	presses := 0
	app := ui.NewTester(onChrome(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			portrait.AsyncButton(c, "refresh", "Refresh", "Refresh research files", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary},
				PendingTitle: "Refreshing…",
				State:        &operation,
				OnPress:      func() { presses++ },
			})
			portrait.AsyncResult(c, "refresh-result", &operation)
		})
	}), 640, 160)
	app.Frame()
	if err := app.Click("Refresh research files"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	button, ok := app.AccessByRole(ui.RoleButton, "Refresh research files")
	if !ok || !button.Disabled || !button.Busy || !button.Focused {
		t.Fatalf("pending button = %+v, present=%t; want focused, disabled and busy", button, ok)
	}
	if !app.HasText("Refreshing…") || presses != 1 {
		t.Fatalf("pending title or press count missing: presses=%d", presses)
	}
	_ = app.Click("Refresh research files")
	app.Frame()
	if presses != 1 {
		t.Fatalf("pending action submitted %d times", presses)
	}

	first := time.Date(2026, time.March, 8, 12, 3, 41, 0, time.UTC)
	operation.Finish("No research files", nil, first)
	app.Frame()
	if !app.HasText("No research files · 12:03:41") {
		t.Fatal("completed empty result has no explicit timestamped result line")
	}

	if err := app.Click("Refresh research files"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	second := first.Add(2 * time.Second)
	operation.Finish("No research files", nil, second)
	app.Frame()
	if !app.HasText("No research files · 12:03:43") || app.HasText("No research files · 12:03:41") {
		t.Fatal("an identical result did not replace its completion time")
	}

	if err := app.Click("Refresh research files"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	operation.Finish("", errors.New("Still not installed"), second)
	app.Frame()
	failure, ok := app.AccessByRole(ui.RoleStatus, "Still not installed · 12:03:43")
	if !ok || !app.HasText("Still not installed · 12:03:43") {
		t.Fatalf("failure result = %+v, present=%t", failure, ok)
	}
	failurePixels := region(app.Image(), failure.Bounds)

	operation.Start()
	operation.Finish("Still not installed", nil, second)
	app.Frame()
	success, ok := app.AccessByRole(ui.RoleStatus, "Still not installed · 12:03:43")
	if !ok {
		t.Fatal("success comparison result is missing")
	}
	if differs(failurePixels, region(app.Image(), success.Bounds)) == 0 {
		t.Fatal("failure and success result lines use the same semantic color")
	}
}

func TestAsyncOperationResetDiscardsTheCompletedResult(t *testing.T) {
	var operation portrait.AsyncOperation
	app := ui.NewTester(onChrome(func(c *ui.Context) {
		portrait.AsyncResult(c, "refresh-result", &operation)
	}), 480, 80)
	now := time.Date(2026, time.March, 8, 12, 3, 41, 0, time.UTC)
	operation.Start()
	operation.Finish("Installation found", nil, now)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleStatus, "Installation found · 12:03:41"); !ok {
		t.Fatal("completed result is missing before Reset")
	}

	operation.Reset()
	app.Frame()
	if operation.Running() {
		t.Fatal("Reset kept the operation running")
	}
	if _, ok := app.AccessByRole(ui.RoleStatus, "Installation found · 12:03:41"); ok {
		t.Fatal("Reset kept the completed result")
	}

	if !operation.Start() {
		t.Fatal("a reset operation could not start again")
	}
	operation.Finish("", nil, now.Add(time.Minute))
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleStatus, "Completed · 12:04:41"); !ok {
		t.Fatalf("result after Reset = %q", app.Texts())
	}
}

func TestAsyncResultSkipsTheHighlightUnderReduceMotion(t *testing.T) {
	var operation portrait.AsyncOperation
	app := ui.NewTesterWith(onChrome(func(c *ui.Context) {
		portrait.AsyncResult(c, "refresh-result", &operation)
	}), 480, 80, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	now := app.Now()
	operation.Start()
	operation.Finish("Still not installed", nil, now)
	app.Frame()
	status, ok := app.AccessByRole(ui.RoleStatus, "Still not installed · "+now.Format("15:04:05"))
	if !ok {
		t.Fatal("result is missing")
	}
	fresh := region(app.Image(), status.Bounds)
	app.Advance(portrait.Motion.Jump + time.Millisecond)
	app.Frame()
	if differs(fresh, region(app.Image(), status.Bounds)) != 0 {
		t.Fatal("result line changed after the highlight duration under Reduce Motion; it should land without the highlight")
	}
}
