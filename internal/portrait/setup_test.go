package portrait_test

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

type setupSample struct {
	check, load portrait.AsyncOperation
	provider    string
}

func (s *setupSample) draw(c *ui.Context) {
	portrait.SetupCard(c, "setup-sample", portrait.SetupCardSpec{
		Title: "Set up GenUI",
		Label: "GenUI setup",
		Trailing: func() {
			portrait.QuietIconButton(c, portrait.IconX, "Dismiss GenUI setup")
		},
		Build: func(setup *portrait.Setup) {
			setup.Step(portrait.SetupStep{
				Status: "Ready", Tone: portrait.Tones.Success,
				Title:  "Install Codex",
				Detail: "Reads only the Codex command; nothing is sent.",
				Actions: []portrait.SetupAction{
					{Key: "guide", Title: "Open guide", Label: "Open the Codex guide", Spec: portrait.ButtonSpec{Look: portrait.ActionSecondary}},
					{Key: "check", Title: "Check again", Label: "Check again", Spec: portrait.ButtonSpec{Look: portrait.ActionPrimary}, State: &s.check},
				},
				Result:    &s.check,
				Diagnosis: "Searched folders",
				Details:   func() { portrait.Caption(c, "Searched: /usr/local/bin, /opt/homebrew/bin") },
			})
			setup.Step(portrait.SetupStep{
				Status: "Next", Tone: portrait.Tones.Neutral,
				Title:   "Load models",
				Actions: []portrait.SetupAction{{Key: "load", Title: "Load models", Label: "Load models", Spec: portrait.ButtonSpec{Look: portrait.ActionSecondary}, State: &s.load}},
				Slot: func() {
					field := portrait.TextField(c.Key("provider"), &s.provider, portrait.FieldSpec{Label: "Pi provider", Placeholder: "provider", Size: portrait.Form.FieldCompact})
					field.Frame().MaxWidth(portrait.Form.MenuMin)
				},
				Result: &s.load,
			})
		},
	})
}

func setupScreen(t *testing.T, width int) (*ui.Tester, *setupSample) {
	t.Helper()
	sample := &setupSample{}
	app := ui.NewTester(onChrome(sample.draw), width, 620)
	app.Frame()
	return app, sample
}

func TestSetupStepKeepsItsStatusTitleAndActionsOnOneRow(t *testing.T) {
	for _, width := range []int{1280, 720} {
		app, _ := setupScreen(t, width)
		uitest.SameRow(t,
			uitest.Access(t, app, ui.RoleStatus, "Ready"),
			uitest.Text(t, app, "Install Codex"),
			uitest.Access(t, app, ui.RoleButton, "Open the Codex guide"),
			uitest.Access(t, app, ui.RoleButton, "Check again"),
		)
		uitest.SameRow(t,
			uitest.Access(t, app, ui.RoleStatus, "Next"),
			uitest.Access(t, app, ui.RoleButton, "Load models"),
			uitest.Access(t, app, ui.RoleTextField, "Pi provider"),
		)
		uitest.LeftAligns(t,
			uitest.Access(t, app, ui.RoleStatus, "Ready"),
			uitest.Access(t, app, ui.RoleStatus, "Next"),
		)
	}
}

func TestSetupStepShowsOnlyAStepsActionWhenItsTitleRepeats(t *testing.T) {
	app, _ := setupScreen(t, 1280)
	action := uitest.Access(t, app, ui.RoleButton, "Load models")
	if title, ok := app.FindText("Load models"); ok && !uitest.Inside(title, action.Bounds) {
		t.Fatalf("the step repeats its title at %+v beside the action at %+v", title, action.Bounds)
	}
	step, ok := app.AccessByRole(ui.RoleGroup, "Load models")
	if !ok || step.Bounds.H < action.Bounds.H {
		t.Fatalf("the step = %+v, present=%t; want it to keep its identity around the action", step, ok)
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Install Codex"); ok {
		t.Fatal("a step title became a button")
	}
}

func TestSetupStepPutsItsResultRightAfterItsAction(t *testing.T) {
	app, sample := setupScreen(t, 1280)
	now := app.Now()
	sample.check.Start()
	sample.check.Finish("Installation found", nil, now)
	app.Frame()
	result := uitest.Access(t, app, ui.RoleStatus, "Installation found")
	check := uitest.Access(t, app, ui.RoleButton, "Check again")
	uitest.SameRow(t, check, result)

	app.Advance(portrait.Motion.Jump + time.Millisecond)
	retry := now.Add(portrait.Motion.Jump + time.Millisecond)
	sample.check.Start()
	sample.check.Finish("Installation found", nil, retry)
	app.Frame()
	result = uitest.Access(t, app, ui.RoleStatus, "Installation found · "+retry.Format("15:04:05"))
	uitest.SameRow(t, uitest.Access(t, app, ui.RoleButton, "Check again"), result)
	if _, ok := app.AccessByRole(ui.RoleStatus, "Installation found"); ok {
		t.Fatal("an unchanged conclusion after a retry dropped its completion time")
	}
}

func TestSetupStepKeepsItsDiagnosisCollapsed(t *testing.T) {
	app, _ := setupScreen(t, 1280)
	if _, ok := app.FindText("Searched: /usr/local/bin, /opt/homebrew/bin"); ok {
		t.Fatal("a diagnosis fills the card instead of a collapsed disclosure")
	}
	trigger := uitest.Access(t, app, ui.RoleDisclosure, "Searched folders")
	if trigger.Expanded {
		t.Fatal("the diagnosis starts expanded")
	}
	app.Click("Searched folders")
	app.Frame()
	if !app.HasText("Searched: /usr/local/bin, /opt/homebrew/bin") {
		t.Fatalf("the expanded diagnosis = %v, want the searched folders", app.Texts())
	}
	if !uitest.Access(t, app, ui.RoleDisclosure, "Searched folders").Expanded {
		t.Fatal("the expanded diagnosis does not report its state")
	}
}

func TestSetupCardShowsEachOperationOnce(t *testing.T) {
	app, _ := setupScreen(t, 1280)
	card := uitest.Access(t, app, ui.RoleGroup, "GenUI setup")
	uitest.UniqueActions(t, app, card.Bounds)
}
