package nativeupdate

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestUpdatesPageFollowsDesignPrinciples(t *testing.T) {
	checkedAt := time.Date(2026, 12, 20, 8, 30, 0, 0, time.Local)
	const rawCheckError = "Get https://api.example.invalid/releases: dial tcp 198.51.100.7:443: i/o timeout"
	const rawDownloadError = "copying payload: unexpected EOF at offset 4194304"

	cases := []struct {
		name        string
		state       State
		rawError    string
		expectNotes bool
	}{
		{
			name:  "idle",
			state: State{Phase: PhaseIdle, CurrentVersion: "1.4.0"},
		},
		{
			name:  "checking",
			state: State{Phase: PhaseChecking, CurrentVersion: "1.4.0"},
		},
		{
			name:  "up_to_date_first",
			state: State{Phase: PhaseUpToDate, CurrentVersion: "1.4.0", CheckedAt: checkedAt},
		},
		{
			name:  "up_to_date_repeat",
			state: State{Phase: PhaseUpToDate, CurrentVersion: "1.4.0", CheckedAt: checkedAt, RepeatUpToDate: true},
		},
		{
			name:        "available_with_notes",
			state:       State{Phase: PhaseAvailable, CurrentVersion: "1.4.0", Version: "1.5.0", Notes: testNotes},
			expectNotes: true,
		},
		{
			name:        "downloading",
			state:       State{Phase: PhaseDownloading, CurrentVersion: "1.4.0", Version: "1.5.0", Downloaded: 3*1024*1024 + 512*1024, Total: 12 * 1024 * 1024, Notes: testNotes},
			expectNotes: true,
		},
		{
			name:        "ready",
			state:       State{Phase: PhaseReady, CurrentVersion: "1.4.0", Version: "1.5.0", Notes: testNotes},
			expectNotes: true,
		},
		{
			name:  "unsupported",
			state: State{Phase: PhaseUnsupported, CurrentVersion: "1.4.0"},
		},
		{
			name:     "error_collapsed",
			state:    State{Phase: PhaseError, CurrentVersion: "1.4.0", ErrorSummary: "Could not reach the update server.", ErrorDetail: rawCheckError},
			rawError: rawCheckError,
		},
		{
			name:        "error_with_candidate_collapsed",
			state:       State{Phase: PhaseError, CurrentVersion: "1.4.0", Version: "1.5.0", HasCandidate: true, DownloadFailed: true, ErrorSummary: "The download did not finish.", ErrorDetail: rawDownloadError, Notes: testNotes},
			rawError:    rawDownloadError,
			expectNotes: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := renderScene(t, tc.state, Controller{}, true, nil, "")

			uitest.NoRepeatedActions(t, app, ui.Rect{})
			uitest.NoRepeatedText(t, app, ui.Rect{})
			if tc.rawError != "" {
				uitest.HiddenBehindDisclosure(t, app, ui.Rect{}, "Update diagnostics", portrait.Motion.Expand, tc.rawError)
			}
			if tc.expectNotes {
				notesInfo, ok := app.AccessByRole(ui.RoleDisclosure, "What's new in 1.5.0")
				if !ok || !notesInfo.Expanded {
					t.Errorf("release notes disclosure not open by default: %+v, %v", notesInfo, ok)
				}
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestUpdatesPageStaysPrincipledAcrossLiveTransitions(t *testing.T) {
	checkedAt := time.Date(2026, 12, 20, 11, 15, 0, 0, time.Local)
	states := []State{
		{Phase: PhaseIdle, CurrentVersion: "1.4.0"},
		{Phase: PhaseChecking, CurrentVersion: "1.4.0"},
		{Phase: PhaseUpToDate, CurrentVersion: "1.4.0", CheckedAt: checkedAt},
		{Phase: PhaseAvailable, CurrentVersion: "1.4.0", Version: "1.5.0", Notes: testNotes},
		{Phase: PhaseDownloading, CurrentVersion: "1.4.0", Version: "1.5.0", Downloaded: 1024 * 1024, Total: 8 * 1024 * 1024, Notes: testNotes},
		{Phase: PhaseReady, CurrentVersion: "1.4.0", Version: "1.5.0", Notes: testNotes},
		{Phase: PhaseError, CurrentVersion: "1.4.0", ErrorSummary: "Could not check for updates.", ErrorDetail: testDetail},
	}

	var push func(State)
	ctrl := Controller{
		State: func() State { return states[0] },
		Subscribe: func(fn func(State)) func() {
			push = fn
			return func() {}
		},
	}
	win := &nativeui.Window{}
	page := Install(ctrl)(win).Settings[0]

	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
			page.Draw(nativeui.SettingsQuery{})
		})
	}, 900, 1600)
	t.Cleanup(app.Close)
	app.Frame()

	for i, st := range states {
		if i > 0 {
			push(st)
			app.Frame()
		}
		uitest.NoRepeatedActions(t, app, ui.Rect{})
		uitest.NoRepeatedText(t, app, ui.Rect{})
		uitest.AssertReactiveClean(t, app)
	}

	if app.HasText(testDetail) {
		t.Fatalf("diagnostics detail surfaced without opening Update diagnostics: %q", app.Texts())
	}
}
