package portrait_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestGroupDoesNotAccumulateHandlesAcrossFrames(t *testing.T) {
	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		portrait.Group("Review actions", func(g *portrait.GroupBuilder) {
			g.Add(portrait.SecondaryButton("Accept", "Accept"))
			g.Add(portrait.SecondaryButton("Reject", "Reject"))
		})
	}, 400, 120)
	for i := 0; i < 100; i++ {
		app.Frame()
	}
	if err := app.Click("Accept"); err != nil {
		t.Fatalf("Accept not clickable after 100 frames: %v", err)
	}
	if err := app.Click("Reject"); err != nil {
		t.Fatalf("Reject not clickable after 100 frames: %v", err)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestConfirmDoesNotStealFocusLaterWhenTriggerDisappeared(t *testing.T) {
	var trigger, other ui.Element
	showTrigger := ui.NewSignal(true)
	open := ui.NewSignal(false)
	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Show(showTrigger.Get, func() {
				portrait.SecondaryButton("Delete", "Delete").Ref(&trigger).OnClick(func() {
					open.Set(true)
				})
			})
			portrait.SecondaryButton("Keep", "Keep").Ref(&other)
		})
		portrait.Confirm(open, portrait.ConfirmSpec{
			Title: "Delete item?", Body: "This cannot be undone.",
			Return: &trigger,
		})
	}, 520, 320)

	app.Frame()
	if err := app.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !open.Peek() {
		t.Fatal("confirm dialog did not open")
	}
	showTrigger.Set(false)
	app.Frame()
	app.Key(0, ui.KeyEscape)
	app.Frame()
	if open.Peek() {
		t.Fatal("confirm dialog did not close on Escape")
	}
	if err := app.Click("Keep"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	showTrigger.Set(true)
	app.Frame()
	keep, ok := app.AccessByRole(ui.RoleButton, "Keep")
	if !ok || !keep.Focused {
		t.Fatalf("Keep lost focus when vanished trigger reappeared: %+v", keep)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestConfirmDoesNotStealFocusLaterWhenTriggerWasDisabled(t *testing.T) {
	var trigger, other ui.Element
	disableTrigger := ui.NewSignal(false)
	open := ui.NewSignal(false)
	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Row().Style(s.Gap(8)).Children(func() {
			del := portrait.SecondaryButton("Delete", "Delete").Ref(&trigger).Disabled(disableTrigger)
			del.OnClick(func() { open.Set(true) })
			portrait.SecondaryButton("Keep", "Keep").Ref(&other)
		})
		portrait.Confirm(open, portrait.ConfirmSpec{
			Title: "Delete item?", Body: "This cannot be undone.",
			Return: &trigger,
		})
	}, 520, 320)

	app.Frame()
	if err := app.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !open.Peek() {
		t.Fatal("confirm dialog did not open")
	}
	disableTrigger.Set(true)
	app.Frame()
	app.Key(0, ui.KeyEscape)
	app.Frame()
	if open.Peek() {
		t.Fatal("confirm dialog did not close on Escape")
	}
	if err := app.Click("Keep"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	disableTrigger.Set(false)
	app.Frame()
	keep, ok := app.AccessByRole(ui.RoleButton, "Keep")
	if !ok || !keep.Focused {
		t.Fatalf("Keep lost focus when previously disabled trigger was re-enabled: %+v", keep)
	}
	uitest.AssertReactiveClean(t, app)
}
