package nativeupdate

import (
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	testNotes  = "Quicker launch, steadier scrolling in long documents, and fewer background allocations."
	testDetail = "dial tcp 203.0.113.9:443: connect: connection refused"
)

func renderScene(t *testing.T, state State, ctrl Controller, autoCheck bool, setAutoCheck func(bool), query string) (*ui.Tester, nativeui.SettingsPage) {
	t.Helper()
	page := SceneSettings(state, ctrl, autoCheck, setAutoCheck)
	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
			page.Draw(nativeui.SettingsQuery{Text: query})
		})
	}, 960, 1600)
	t.Cleanup(app.Close)
	app.Frame()
	return app, page
}

func clickRole(t *testing.T, app *ui.Tester, role ui.AccessRole, label string) {
	t.Helper()
	info, ok := app.AccessByRole(role, label)
	if !ok {
		t.Fatalf("missing %v %q among %+v", role, label, uitest.Names(app))
	}
	app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	app.Frame()
}

func TestPageMetadata(t *testing.T) {
	page := SceneSettings(State{}, Controller{}, true, nil)
	if page.ID != PageID || PageID != "updates" {
		t.Fatalf("page ID = %q, want updates", page.ID)
	}
	if page.Label != PageLabel || PageLabel != "Updates" {
		t.Fatalf("page label = %q, want Updates", page.Label)
	}
	if page.Section != "Workspace" {
		t.Fatalf("page section = %q, want Workspace", page.Section)
	}
	if page.Order != 230 {
		t.Fatalf("page order = %d, want 230", page.Order)
	}
	if !page.Icon.SupportsTile() || page.Icon != portrait.IconCube {
		t.Fatalf("page icon does not support tiles: %+v", page.Icon)
	}
	if len(page.Keywords) != 1 || !strings.Contains(page.Keywords[0], "changelog") || !strings.Contains(page.Keywords[0], "restart") {
		t.Fatalf("page keywords = %v", page.Keywords)
	}
	if page.Dirty() {
		t.Fatal("default auto-check page reports dirty")
	}
}

func TestPhasesRenderExpectedStatusAndButtons(t *testing.T) {
	checkedAt := time.Date(2026, 12, 20, 9, 41, 0, 0, time.Local)
	cases := []struct {
		name        string
		state       State
		status      string
		buttons     []string
		absent      []string
		disabledBtn string
	}{
		{
			name:    "idle",
			state:   State{Phase: PhaseIdle, CurrentVersion: "1.2.3"},
			status:  "Not checked yet",
			buttons: []string{"Check for updates"},
		},
		{
			name:        "checking",
			state:       State{Phase: PhaseChecking, CurrentVersion: "1.2.3"},
			status:      "Checking for updates…",
			buttons:     []string{"Check for updates"},
			disabledBtn: "Check for updates",
		},
		{
			name:    "up_to_date_first",
			state:   State{Phase: PhaseUpToDate, CurrentVersion: "1.2.3", CheckedAt: checkedAt},
			status:  "Up to date",
			buttons: []string{"Check for updates"},
		},
		{
			name:    "up_to_date_repeat",
			state:   State{Phase: PhaseUpToDate, CurrentVersion: "1.2.3", CheckedAt: checkedAt, RepeatUpToDate: true},
			status:  "Up to date · Checked 09:41",
			buttons: []string{"Check for updates"},
		},
		{
			name:    "available",
			state:   State{Phase: PhaseAvailable, CurrentVersion: "1.2.3", Version: "1.3.0", Notes: testNotes},
			status:  "Mark Go Go 1.3.0 is available",
			buttons: []string{"Check for updates again", "Download update"},
		},
		{
			name:    "downloading_with_total",
			state:   State{Phase: PhaseDownloading, CurrentVersion: "1.2.3", Version: "1.3.0", Downloaded: 1536, Total: 5 * 1024 * 1024},
			status:  "Downloading 1.3.0 (1.5 KB of 5.0 MB)",
			buttons: []string{"Cancel update download"},
		},
		{
			name:    "downloading_unknown_total",
			state:   State{Phase: PhaseDownloading, CurrentVersion: "1.2.3", Version: "1.3.0"},
			status:  "Downloading 1.3.0…",
			buttons: []string{"Cancel update download"},
		},
		{
			name:    "ready",
			state:   State{Phase: PhaseReady, CurrentVersion: "1.2.3", Version: "1.3.0"},
			status:  "Mark Go Go 1.3.0 is ready to install on restart",
			buttons: []string{"Restart to apply update"},
		},
		{
			name:    "unsupported",
			state:   State{Phase: PhaseUnsupported, CurrentVersion: "1.2.3"},
			status:  "In-app updates are not available for this copy",
			buttons: []string{"Open GitHub Releases"},
		},
		{
			name:    "error_default_summary",
			state:   State{Phase: PhaseError, CurrentVersion: "1.2.3"},
			status:  defaultErrorNotice,
			buttons: []string{"Open GitHub Releases", "Retry checking for updates"},
		},
		{
			name:    "error_check_failed_with_stale_candidate",
			state:   State{Phase: PhaseError, CurrentVersion: "1.2.3", Version: "1.3.0", HasCandidate: true, DownloadFailed: false, ErrorSummary: "Could not check for updates.", ErrorDetail: testDetail},
			status:  "Could not check for updates.",
			buttons: []string{"Open GitHub Releases", "Retry checking for updates"},
		},
		{
			name:    "error_custom_summary_with_candidate",
			state:   State{Phase: PhaseError, CurrentVersion: "1.2.3", Version: "1.3.0", HasCandidate: true, DownloadFailed: true, ErrorSummary: "Download interrupted", ErrorDetail: testDetail},
			status:  "Download interrupted",
			buttons: []string{"Open GitHub Releases", "Retry downloading update"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := renderScene(t, tc.state, Controller{}, true, nil, "")
			if !app.HasText(tc.status) {
				t.Fatalf("status %q not shown: %q", tc.status, app.Texts())
			}
			for _, label := range tc.buttons {
				if _, ok := app.AccessByRole(ui.RoleButton, label); !ok {
					t.Errorf("button %q missing: %q", label, app.Texts())
				}
			}
			for _, label := range tc.absent {
				if _, ok := app.AccessByRole(ui.RoleButton, label); ok {
					t.Errorf("unexpected button %q shown", label)
				}
			}
			if tc.disabledBtn != "" {
				info, ok := app.AccessByRole(ui.RoleButton, tc.disabledBtn)
				if !ok || !info.Disabled {
					t.Errorf("button %q = %+v, %v, want disabled", tc.disabledBtn, info, ok)
				}
			}
			if tc.name == "up_to_date_first" && app.HasText("Checked") {
				t.Fatalf("first up-to-date result shows a time: %q", app.Texts())
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestActionButtonsCallTheirControllerCallbacks(t *testing.T) {
	cases := []struct {
		name  string
		state State
		label string
		want  string
	}{
		{name: "idle check", state: State{Phase: PhaseIdle}, label: "Check for updates", want: "check"},
		{name: "up to date check", state: State{Phase: PhaseUpToDate}, label: "Check for updates", want: "check"},
		{name: "available check again", state: State{Phase: PhaseAvailable, Version: "1.3.0"}, label: "Check for updates again", want: "check"},
		{name: "available download", state: State{Phase: PhaseAvailable, Version: "1.3.0"}, label: "Download update", want: "download"},
		{name: "downloading cancel", state: State{Phase: PhaseDownloading, Version: "1.3.0"}, label: "Cancel update download", want: "cancel"},
		{name: "ready restart", state: State{Phase: PhaseReady, Version: "1.3.0"}, label: "Restart to apply update", want: "restart"},
		{name: "unsupported releases", state: State{Phase: PhaseUnsupported}, label: "Open GitHub Releases", want: "releases"},
		{name: "error releases", state: State{Phase: PhaseError}, label: "Open GitHub Releases", want: "releases"},
		{name: "error try again", state: State{Phase: PhaseError}, label: "Retry checking for updates", want: "check"},
		{name: "error candidate releases", state: State{Phase: PhaseError, HasCandidate: true, DownloadFailed: true}, label: "Open GitHub Releases", want: "releases"},
		{name: "error candidate retry download", state: State{Phase: PhaseError, HasCandidate: true, DownloadFailed: true}, label: "Retry downloading update", want: "download"},
		{name: "error check with candidate retries check", state: State{Phase: PhaseError, HasCandidate: true, DownloadFailed: false}, label: "Retry checking for updates", want: "check"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			ctrl := Controller{
				Check:        func() { calls = append(calls, "check") },
				Download:     func() { calls = append(calls, "download") },
				Cancel:       func() { calls = append(calls, "cancel") },
				Restart:      func() { calls = append(calls, "restart") },
				OpenReleases: func() { calls = append(calls, "releases") },
			}
			app, _ := renderScene(t, tc.state, ctrl, true, nil, "")
			clickRole(t, app, ui.RoleButton, tc.label)
			if len(calls) != 1 || calls[0] != tc.want {
				t.Fatalf("calls after clicking %q = %v, want [%s]", tc.label, calls, tc.want)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestCheckingButtonDoesNotCheckAndNilCallbacksDoNotPanic(t *testing.T) {
	called := false
	app, _ := renderScene(t, State{Phase: PhaseChecking}, Controller{Check: func() { called = true }}, true, nil, "")
	clickRole(t, app, ui.RoleButton, "Check for updates")
	if called {
		t.Fatal("disabled Check button ran the check callback")
	}
	app.Close()

	nilApp, _ := renderScene(t, State{Phase: PhaseAvailable, Version: "1.3.0"}, Controller{}, true, nil, "")
	clickRole(t, nilApp, ui.RoleButton, "Check for updates again")
	clickRole(t, nilApp, ui.RoleButton, "Download update")

	errApp, _ := renderScene(t, State{Phase: PhaseError}, Controller{}, true, nil, "")
	clickRole(t, errApp, ui.RoleButton, "Open GitHub Releases")
	clickRole(t, errApp, ui.RoleButton, "Retry checking for updates")
}

func TestUpToDateTimestampFollowsPrincipleSevenAcrossTransitions(t *testing.T) {
	at := time.Date(2026, 12, 20, 14, 5, 0, 0, time.Local)
	st := State{Phase: PhaseUpToDate, CurrentVersion: "1.2.3", CheckedAt: at, RepeatUpToDate: false}
	app, _ := renderScene(t, st, Controller{}, true, nil, "")
	if !app.HasExactText("Up to date") || app.HasText("Checked") || app.HasText("14:05") {
		t.Fatalf("first up-to-date check must not show a time: %q", app.Texts())
	}
	app.Close()

	st.RepeatUpToDate = true
	app, _ = renderScene(t, st, Controller{}, true, nil, "")
	if !app.HasText("Up to date · Checked 14:05") {
		t.Fatalf("repeat up-to-date check must show completion time: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestReleaseNotesShowByDefaultInModeBAndCollapse(t *testing.T) {
	state := State{Phase: PhaseAvailable, CurrentVersion: "1.2.3", Version: "1.3.0", Notes: "\n  " + testNotes + "  \n"}
	app, _ := renderScene(t, state, Controller{}, true, nil, "")

	info, ok := app.AccessByRole(ui.RoleDisclosure, "What's new in 1.3.0")
	if !ok {
		t.Fatalf("release notes disclosure missing: %q", app.Texts())
	}
	if !info.Expanded || !app.HasText(testNotes) {
		t.Fatalf("release notes are not open by default: expanded=%v texts=%q", info.Expanded, app.Texts())
	}
	if app.HasText("What's new in 1.3.0What's new") {
		t.Fatal("release notes heading repeated")
	}

	clickRole(t, app, ui.RoleDisclosure, "What's new in 1.3.0")
	app.Advance(portrait.Motion.Expand)
	app.Frame()

	info, ok = app.AccessByRole(ui.RoleDisclosure, "What's new in 1.3.0")
	if !ok || info.Expanded {
		t.Fatalf("release notes did not collapse: %+v, %v", info, ok)
	}
	if app.HasText(testNotes) {
		t.Fatalf("collapsed release notes still visible: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestReleaseNotesStayCollapsedAcrossSameVersionRecheckAndOpenForNewVersion(t *testing.T) {
	initial := State{Phase: PhaseAvailable, CurrentVersion: "1.2.3", Version: "1.3.0", Notes: testNotes}
	var push func(State)
	ctrl := Controller{
		State: func() State { return initial },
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
	}, 960, 1600)
	t.Cleanup(app.Close)
	app.Frame()

	clickRole(t, app, ui.RoleDisclosure, "What's new in 1.3.0")
	app.Advance(portrait.Motion.Expand)
	app.Frame()

	push(State{Phase: PhaseChecking, CurrentVersion: "1.2.3"})
	app.Frame()
	push(initial)
	app.Advance(portrait.Motion.Expand)
	app.Frame()
	if info, ok := app.AccessByRole(ui.RoleDisclosure, "What's new in 1.3.0"); !ok || info.Expanded {
		t.Fatalf("same-version recheck reopened collapsed notes: %+v, %v", info, ok)
	}

	push(State{Phase: PhaseAvailable, CurrentVersion: "1.2.3", Version: "1.4.0", Notes: "Fresh highlights"})
	app.Advance(portrait.Motion.Expand)
	app.Frame()
	if info, ok := app.AccessByRole(ui.RoleDisclosure, "What's new in 1.4.0"); !ok || !info.Expanded {
		t.Fatalf("new version did not open release notes: %+v, %v", info, ok)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestReleaseNotesNotShownWhenAbsentOrIrrelevant(t *testing.T) {
	app, _ := renderScene(t, State{Phase: PhaseIdle, Notes: testNotes}, Controller{}, true, nil, "")
	if _, ok := app.AccessByRole(ui.RoleDisclosure, "What's new in "); ok || app.HasText(testNotes) {
		t.Fatalf("idle state showed release notes: %q", app.Texts())
	}
	app.Close()

	app, _ = renderScene(t, State{Phase: PhaseAvailable, Version: "1.3.0", Notes: "   \n\t"}, Controller{}, true, nil, "")
	if app.HasText("What's new in") {
		t.Fatalf("blank notes still rendered a disclosure: %q", app.Texts())
	}
}

func TestRollbackNoteShownOnlyAfterARollback(t *testing.T) {
	app, _ := renderScene(t, State{Phase: PhaseIdle, RolledBackVersion: "1.2.9"}, Controller{}, true, nil, "")
	want := "Update 1.2.9 failed to start and was rolled back automatically."
	if !app.HasExactText(want) {
		t.Fatalf("rollback note missing: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
	app.Close()

	app, _ = renderScene(t, State{Phase: PhaseIdle}, Controller{}, true, nil, "")
	if app.HasText("rolled back") {
		t.Fatalf("rollback note shown without a rolled back version: %q", app.Texts())
	}
}

func TestSettingsSearchMatchesAndFiltersRows(t *testing.T) {
	state := State{Phase: PhaseAvailable, CurrentVersion: "1.2.3", Version: "1.3.0"}

	app, _ := renderScene(t, state, Controller{}, true, nil, "restart")
	if !app.HasText("Mark Go Go 1.3.0 is available") {
		t.Fatalf("search restart lost the version row: %q", app.Texts())
	}
	if _, ok := app.AccessByRole(ui.RoleSwitch, autoCheckTitle); ok {
		t.Fatalf("search restart kept the auto-check switch: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
	app.Close()

	app, _ = renderScene(t, state, Controller{}, true, nil, "startup")
	if _, ok := app.AccessByRole(ui.RoleSwitch, autoCheckTitle); !ok {
		t.Fatalf("search startup lost the auto-check switch: %q", app.Texts())
	}
	if app.HasText("Mark Go Go 1.3.0 is available") || app.HasText("Version 1.2.3") {
		t.Fatalf("search startup left the version row: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
	app.Close()

	app, _ = renderScene(t, state, Controller{}, true, nil, "zzqwxnone")
	if app.HasText(groupTitle) || app.HasText(autoCheckTitle) || app.HasText("1.3.0") {
		t.Fatalf("unmatched search left card content: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestAutoCheckSwitchTogglesDirtyAndResetRestores(t *testing.T) {
	var external bool = true
	var calls []bool
	setAuto := func(v bool) {
		external = v
		calls = append(calls, v)
	}
	app, page := renderScene(t, State{Phase: PhaseIdle}, Controller{}, true, setAuto, "")

	clickRole(t, app, ui.RoleSwitch, autoCheckTitle)
	if external || !callsEqual(calls, []bool{false}) {
		t.Fatalf("switch off calls = %v, external = %v", calls, external)
	}
	if !page.Dirty() {
		t.Fatal("turning auto-check off did not mark the page dirty")
	}
	if info, ok := app.AccessByRole(ui.RoleSwitch, autoCheckTitle); !ok || info.Checked {
		t.Fatalf("switch still reports on: %+v, %v", info, ok)
	}

	page.Reset()
	app.Frame()
	if !external || !callsEqual(calls, []bool{false, true}) {
		t.Fatalf("reset calls = %v, external = %v", calls, external)
	}
	if page.Dirty() {
		t.Fatal("reset left the page dirty")
	}
	if info, ok := app.AccessByRole(ui.RoleSwitch, autoCheckTitle); !ok || !info.Checked {
		t.Fatalf("switch not back on after reset: %+v, %v", info, ok)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestInstallSubscribesSyncsPreferencesAndHandlesNilNativeWindow(t *testing.T) {
	state := State{Phase: PhaseIdle, CurrentVersion: "1.2.3"}
	var push func(State)
	unsubscribed := false
	ctrl := Controller{
		State: func() State { return state },
		Subscribe: func(fn func(State)) func() {
			push = fn
			return func() { unsubscribed = true }
		},
	}
	win := &nativeui.Window{}
	panels := Install(ctrl)(win)
	if panels.Closed != nil {
		t.Fatal("Closed callback set for a window with no native window")
	}
	if unsubscribed {
		t.Fatal("subscription ended before close")
	}
	if len(panels.Settings) != 1 {
		t.Fatalf("settings pages = %d, want 1", len(panels.Settings))
	}
	page := panels.Settings[0]

	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
			page.Draw(nativeui.SettingsQuery{})
		})
	}, 960, 1600)
	t.Cleanup(app.Close)
	app.Frame()

	if !app.HasText("Version 1.2.3") || !app.HasText("Not checked yet") {
		t.Fatalf("initial controller state not shown: %q", app.Texts())
	}

	push(State{Phase: PhaseAvailable, CurrentVersion: "1.2.3", Version: "1.3.0", Notes: testNotes})
	app.Frame()
	if !app.HasText("Mark Go Go 1.3.0 is available") || !app.HasText(testNotes) {
		t.Fatalf("subscribed state update not shown or notes hidden: %q", app.Texts())
	}

	push(State{Phase: PhaseError, ErrorDetail: testDetail})
	app.Frame()
	if !app.HasText(defaultErrorNotice) {
		t.Fatalf("error state after push missing: %q", app.Texts())
	}
	if app.HasText(testDetail) {
		t.Fatalf("pushed error leaked diagnostics before disclosure: %q", app.Texts())
	}

	panels.Changed()
	if page.Dirty() {
		t.Fatal("Changed reported dirty with clean auto-check preference")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestInstallHonoursInitialPreferenceWhenReadable(t *testing.T) {
	win := &nativeui.Window{}
	page := Install(Controller{})(win).Settings[0]
	if page.Dirty() {
		t.Fatal("unset preference should default to auto-check on")
	}
	if win.Native() != nil {
		t.Fatal("unexpected native window")
	}
}

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1023, "1023 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{1024 * 1024, "1.0 MB"},
		{5*1024*1024 + 512*1024, "5.5 MB"},
	}
	for _, tc := range cases {
		if got := formatBytes(tc.n); got != tc.want {
			t.Errorf("formatBytes(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func callsEqual(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
