package portrait_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestAsyncResultTimesOnlyAnUnchangedConclusion(t *testing.T) {
	var operation portrait.AsyncOperation
	var now time.Time
	app := ui.NewTester(onChrome(func() {
		now = ui.Current().Now()
		portrait.AsyncResult("refresh-result", &operation)
	}), 480, 80)
	operation.Start()
	operation.Finish("", errors.New("Still not installed"), now)
	app.Frame()
	status, ok := app.AccessByRole(ui.RoleStatus, "Still not installed")
	if !ok {
		t.Fatalf("initial result = %q, want the conclusion without a time", app.Texts())
	}
	settled := region(app.Image(), status.Bounds)

	app.Advance(portrait.Motion.Jump + time.Millisecond)
	app.Frame()
	app.Frame()
	retry := now.Add(portrait.Motion.Jump + time.Millisecond)
	operation.Start()
	operation.Finish("", errors.New("Still not installed"), retry)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleStatus, "Still not installed · "+retry.Format("15:04:05")); !ok {
		t.Fatalf("unchanged conclusion after a retry = %q, want its completion time", app.Texts())
	}
	if differs(settled, region(app.Image(), status.Bounds)) == 0 {
		t.Fatal("identical completed result was not highlighted again")
	}

	operation.Start()
	operation.Finish("Installation found", nil, retry.Add(time.Minute))
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleStatus, "Installation found"); !ok {
		t.Fatalf("advanced result = %q, want the new state without a time", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestAsyncButtonShowsImmediateFeedbackAndRefreshesRepeatedResults(t *testing.T) {
	var operation portrait.AsyncOperation
	presses := 0
	app := ui.NewTester(onChrome(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			portrait.AsyncButton("refresh", "Refresh", "Refresh research files", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary},
				PendingTitle: "Refreshing…",
				State:        &operation,
				OnPress:      func() { presses++ },
			})
			portrait.AsyncResult("refresh-result", &operation)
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
	if !app.HasText("No research files") || app.HasText("No research files · 12:03:41") {
		t.Fatalf("a fresh empty result = %q, want it without a time", app.Texts())
	}

	if err := app.Click("Refresh research files"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	second := first.Add(2 * time.Second)
	operation.Finish("No research files", nil, second)
	app.Frame()
	if !app.HasText("No research files · 12:03:43") || app.HasText("No research files · 12:03:41") {
		t.Fatalf("an identical result = %q, want only its own completion time", app.Texts())
	}

	if err := app.Click("Refresh research files"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	operation.Finish("", errors.New("Still not installed"), second)
	app.Frame()
	failure, ok := app.AccessByRole(ui.RoleStatus, "Still not installed")
	if !ok || app.HasText("Still not installed · 12:03:43") {
		t.Fatalf("failure result = %+v, present=%t, texts=%q; want a new conclusion without a time", failure, ok, app.Texts())
	}
	failurePixels := region(app.Image(), failure.Bounds)

	operation.Start()
	operation.Finish("Still not installed", nil, second)
	app.Frame()
	success, ok := app.AccessByRole(ui.RoleStatus, "Still not installed")
	if !ok {
		t.Fatal("success comparison result is missing")
	}
	if differs(failurePixels, region(app.Image(), success.Bounds)) == 0 {
		t.Fatal("failure and success result lines use the same semantic color")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestAsyncOperationResetDiscardsTheCompletedResult(t *testing.T) {
	var operation portrait.AsyncOperation
	app := ui.NewTester(onChrome(func() {
		portrait.AsyncResult("refresh-result", &operation)
	}), 480, 80)
	now := time.Date(2026, time.March, 8, 12, 3, 41, 0, time.UTC)
	operation.Start()
	operation.Finish("Installation found", nil, now)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleStatus, "Installation found"); !ok {
		t.Fatal("completed result is missing before Reset")
	}

	operation.Reset()
	app.Frame()
	if operation.Running() {
		t.Fatal("Reset kept the operation running")
	}
	if _, ok := app.AccessByRole(ui.RoleStatus, "Installation found"); ok {
		t.Fatal("Reset kept the completed result")
	}

	if !operation.Start() {
		t.Fatal("a reset operation could not start again")
	}
	operation.Finish("Installation found", nil, now.Add(time.Minute))
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleStatus, "Installation found"); !ok {
		t.Fatalf("result after Reset = %q, want the conclusion without the earlier comparison", app.Texts())
	}
	operation.Start()
	operation.Finish("Installation found", nil, now.Add(2*time.Minute))
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleStatus, "Installation found · 12:05:41"); !ok {
		t.Fatalf("retried result after Reset = %q, want its completion time", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestAsyncResultSkipsTheHighlightUnderReduceMotion(t *testing.T) {
	var operation portrait.AsyncOperation
	var now time.Time
	app := ui.NewTesterWith(onChrome(func() {
		now = ui.Current().Now()
		portrait.AsyncResult("refresh-result", &operation)
	}), 480, 80, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	operation.Start()
	operation.Finish("Still not installed", nil, now)
	app.Frame()
	status, ok := app.AccessByRole(ui.RoleStatus, "Still not installed")
	if !ok {
		t.Fatal("result is missing")
	}
	fresh := region(app.Image(), status.Bounds)
	app.Advance(portrait.Motion.Jump + time.Millisecond)
	app.Frame()
	if differs(fresh, region(app.Image(), status.Bounds)) != 0 {
		t.Fatal("result line changed after the highlight duration under Reduce Motion; it should land without the highlight")
	}
	uitest.AssertReactiveClean(t, app)
}
