package nativeui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestSettingsStateTransitions(t *testing.T) {
	homeTarget := returnHomeSettings()
	editorTarget := returnEditor("doc-1")
	emptyTarget := settingsReturnTarget{}

	cases := []struct {
		name              string
		start             settingsState
		event             settingsEvent
		captured          settingsReturnTarget
		wantPhase         settingsPhase
		wantTarget        settingsReturnTarget
		wantChanged       bool
		wantEnter         bool
		wantRestore       bool
		wantRestoreTarget settingsReturnTarget
		wantVisSet        bool
		wantVisible       bool
	}{
		{
			name:        "closed open captures target and enters",
			start:       settingsState{phase: settingsClosed},
			event:       settingsEventOpen,
			captured:    editorTarget,
			wantPhase:   settingsEntering,
			wantTarget:  editorTarget,
			wantChanged: true,
			wantEnter:   true,
			wantVisSet:  true,
			wantVisible: true,
		},
		{
			name:        "closed open with empty target still enters",
			start:       settingsState{phase: settingsClosed},
			event:       settingsEventOpen,
			captured:    emptyTarget,
			wantPhase:   settingsEntering,
			wantTarget:  emptyTarget,
			wantChanged: true,
			wantEnter:   true,
			wantVisSet:  true,
			wantVisible: true,
		},
		{
			name:      "closed entered is ignored",
			start:     settingsState{phase: settingsClosed},
			event:     settingsEventEntered,
			wantPhase: settingsClosed,
		},
		{
			name:      "closed close is ignored",
			start:     settingsState{phase: settingsClosed},
			event:     settingsEventClose,
			wantPhase: settingsClosed,
		},
		{
			name:      "closed close discard is ignored",
			start:     settingsState{phase: settingsClosed},
			event:     settingsEventCloseDiscardFocus,
			wantPhase: settingsClosed,
		},
		{
			name:      "closed returned is ignored",
			start:     settingsState{phase: settingsClosed},
			event:     settingsEventReturned,
			wantPhase: settingsClosed,
		},
		{
			name:       "entering open is ignored and preserves target",
			start:      settingsState{phase: settingsEntering, returnTarget: homeTarget},
			event:      settingsEventOpen,
			captured:   editorTarget,
			wantPhase:  settingsEntering,
			wantTarget: homeTarget,
		},
		{
			name:        "entering entered settles to open",
			start:       settingsState{phase: settingsEntering, returnTarget: editorTarget},
			event:       settingsEventEntered,
			wantPhase:   settingsOpen,
			wantTarget:  editorTarget,
			wantChanged: true,
		},
		{
			name:              "entering close returns immediately with target",
			start:             settingsState{phase: settingsEntering, returnTarget: editorTarget},
			event:             settingsEventClose,
			wantPhase:         settingsReturning,
			wantChanged:       true,
			wantRestore:       true,
			wantRestoreTarget: editorTarget,
			wantVisSet:        true,
			wantVisible:       false,
		},
		{
			name:        "entering close discard drops target",
			start:       settingsState{phase: settingsEntering, returnTarget: homeTarget},
			event:       settingsEventCloseDiscardFocus,
			wantPhase:   settingsReturning,
			wantChanged: true,
			wantRestore: true,
			wantVisSet:  true,
			wantVisible: false,
		},
		{
			name:       "entering returned is ignored",
			start:      settingsState{phase: settingsEntering, returnTarget: editorTarget},
			event:      settingsEventReturned,
			wantPhase:  settingsEntering,
			wantTarget: editorTarget,
		},
		{
			name:       "open open is ignored and preserves target",
			start:      settingsState{phase: settingsOpen, returnTarget: editorTarget},
			event:      settingsEventOpen,
			captured:   homeTarget,
			wantPhase:  settingsOpen,
			wantTarget: editorTarget,
		},
		{
			name:       "open entered is ignored",
			start:      settingsState{phase: settingsOpen, returnTarget: editorTarget},
			event:      settingsEventEntered,
			wantPhase:  settingsOpen,
			wantTarget: editorTarget,
		},
		{
			name:              "open close returns and yields target",
			start:             settingsState{phase: settingsOpen, returnTarget: homeTarget},
			event:             settingsEventClose,
			wantPhase:         settingsReturning,
			wantChanged:       true,
			wantRestore:       true,
			wantRestoreTarget: homeTarget,
			wantVisSet:        true,
			wantVisible:       false,
		},
		{
			name:        "open close discard returns with empty target",
			start:       settingsState{phase: settingsOpen, returnTarget: editorTarget},
			event:       settingsEventCloseDiscardFocus,
			wantPhase:   settingsReturning,
			wantChanged: true,
			wantRestore: true,
			wantVisSet:  true,
			wantVisible: false,
		},
		{
			name:       "open returned is ignored",
			start:      settingsState{phase: settingsOpen, returnTarget: editorTarget},
			event:      settingsEventReturned,
			wantPhase:  settingsOpen,
			wantTarget: editorTarget,
		},
		{
			name:        "returning open re-enters and captures new target",
			start:       settingsState{phase: settingsReturning},
			event:       settingsEventOpen,
			captured:    homeTarget,
			wantPhase:   settingsEntering,
			wantTarget:  homeTarget,
			wantChanged: true,
			wantEnter:   true,
			wantVisSet:  true,
			wantVisible: true,
		},
		{
			name:      "returning entered is ignored",
			start:     settingsState{phase: settingsReturning},
			event:     settingsEventEntered,
			wantPhase: settingsReturning,
		},
		{
			name:      "returning close is ignored",
			start:     settingsState{phase: settingsReturning},
			event:     settingsEventClose,
			wantPhase: settingsReturning,
		},
		{
			name:      "returning close discard is ignored",
			start:     settingsState{phase: settingsReturning},
			event:     settingsEventCloseDiscardFocus,
			wantPhase: settingsReturning,
		},
		{
			name:        "returning returned settles to closed",
			start:       settingsState{phase: settingsReturning},
			event:       settingsEventReturned,
			wantPhase:   settingsClosed,
			wantChanged: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transitionSettings(tc.start, tc.event, tc.captured)
			if got.next.phase != tc.wantPhase || got.next.returnTarget != tc.wantTarget {
				t.Fatalf("next = %+v, want phase=%s target=%+v", got.next, tc.wantPhase, tc.wantTarget)
			}
			if got.changed != tc.wantChanged || got.enter != tc.wantEnter || got.restore != tc.wantRestore || got.restoreTarget != tc.wantRestoreTarget {
				t.Fatalf("transition = %+v, want changed=%v enter=%v restore=%v restoreTarget=%+v",
					got, tc.wantChanged, tc.wantEnter, tc.wantRestore, tc.wantRestoreTarget)
			}
			if got.visibilitySet != tc.wantVisSet || got.visible != tc.wantVisible {
				t.Fatalf("visibility = (%v, %v), want (%v, %v)", got.visibilitySet, got.visible, tc.wantVisSet, tc.wantVisible)
			}
		})
	}
}

func TestSettingsOpenCloseOpenInsideSingleBatchRunsCaptureAndRestore(t *testing.T) {
	shell := NewShell()
	model := Model{
		Workspace: workspace.WorkspaceSnapshot{
			Page: workspace.WindowPageWorkspace, Kind: "folder", Name: "Notes", Root: "/notes", ActiveID: "doc-1",
			Documents: []workspace.DocumentInfo{{ID: "doc-1", Name: "One.md", ViewMode: "markdown"}},
		},
	}
	var editorEl ui.Element
	editorText := ui.NewSignal("")
	var changes []bool
	shell.onSettingsChange = func(open bool) { changes = append(changes, open) }

	app := ui.NewTester(func() {
		shell.MountModel(model, Actions{
			CommandFocus: func() *ui.Element { return &editorEl },
		}, Slots{
			Document: func() {
				editorEl = ui.TextInputBase(editorText).Key("doc").Label("Editor")
			},
		})
	}, 1280, 820)
	app.Frame()
	if err := app.Click("Editor"); err != nil {
		t.Fatal(err)
	}

	shell.mountedCtx.Post(func() {
		shell.OpenSettings("general")
		shell.closeSettings()
		shell.OpenSettings("appearance")
	})
	app.Frame()

	if len(changes) != 3 || !changes[0] || changes[1] || !changes[2] {
		t.Fatalf("onSettingsChange sequence = %v, want [true false true]", changes)
	}
	st := shell.settingsPanel.Peek()
	if st.phase != settingsEntering && st.phase != settingsOpen {
		t.Fatalf("settings phase after batch = %s, want entering or open", st.phase)
	}
	if st.returnTarget.kind != settingsReturnEditor || st.returnTarget.documentID != "doc-1" {
		t.Fatalf("settings return target after batch = %+v, want editor return target", st.returnTarget)
	}
	app.Frame()
	if got := shell.settingsPanel.Peek().phase; got != settingsOpen {
		t.Fatalf("phase after frame = %s, want open", got)
	}
}
