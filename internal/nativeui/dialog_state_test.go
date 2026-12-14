package nativeui

import "testing"

func TestDialogMachineTransitions(t *testing.T) {
	newClose := func(kind dialogKind, ids ...string) *windowDialog {
		return newWindowDialog(windowDialog{kind: kind, ids: ids})
	}
	newAlert := func(title string) *windowDialog {
		return newWindowDialog(windowDialog{kind: dialogAlert, title: title})
	}
	newPrompt := func(kind dialogKind, id string) *windowDialog {
		return newWindowDialog(windowDialog{kind: kind, id: id})
	}

	cases := []struct {
		name           string
		setup          func(*dialogMachine) *windowDialog
		action         dialogAction
		arg            func(active *windowDialog) *windowDialog
		wantOutcome    dialogOutcome
		wantActiveKind dialogKind
		wantBusy       bool
		wantAlerts     int
		wantClosing    []string
		wantNotClosing []string
	}{
		{
			name:        "show nil dialog is noop",
			action:      dialogActionShow,
			wantOutcome: dialogNoop,
		},
		{
			name:        "show none-kind dialog is noop",
			action:      dialogActionShow,
			arg:         func(*windowDialog) *windowDialog { return newWindowDialog(windowDialog{}) },
			wantOutcome: dialogNoop,
		},
		{
			name:           "show prompt from idle",
			action:         dialogActionShow,
			arg:            func(*windowDialog) *windowDialog { return newPrompt(dialogRename, "a") },
			wantOutcome:    dialogShown,
			wantActiveKind: dialogRename,
		},
		{
			name:           "show close dialog marks ids closing",
			action:         dialogActionShow,
			arg:            func(*windowDialog) *windowDialog { return newClose(dialogCloseWorkspace, "a", "b") },
			wantOutcome:    dialogShown,
			wantActiveKind: dialogCloseWorkspace,
			wantClosing:    []string{"a", "b"},
		},
		{
			name: "replace non-close dialog keeps unrelated closing flags",
			setup: func(m *dialogMachine) *windowDialog {
				m.setClosing([]string{"x"}, true)
				d := newPrompt(dialogRename, "a")
				m.transition(dialogActionShow, d)
				return d
			},
			action:         dialogActionShow,
			arg:            func(*windowDialog) *windowDialog { return newPrompt(dialogMove, "a") },
			wantOutcome:    dialogShown,
			wantActiveKind: dialogMove,
			wantClosing:    []string{"x"},
		},
		{
			name: "alert requested during close dialog is queued",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseDocument, "a")
				m.transition(dialogActionShow, d)
				return d
			},
			action:         dialogActionShow,
			arg:            func(*windowDialog) *windowDialog { return newAlert("disk error") },
			wantOutcome:    dialogQueued,
			wantActiveKind: dialogCloseDocument,
			wantAlerts:     1,
			wantClosing:    []string{"a"},
		},
		{
			name: "non-alert dialog requested during close dialog is explicitly refused",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseRoot, "a", "b")
				m.transition(dialogActionShow, d)
				return d
			},
			action:         dialogActionShow,
			arg:            func(*windowDialog) *windowDialog { return newPrompt(dialogRename, "a") },
			wantOutcome:    dialogRefused,
			wantActiveKind: dialogCloseRoot,
			wantAlerts:     0,
			wantClosing:    []string{"a", "b"},
		},
		{
			name: "second close dialog requested during close dialog is explicitly refused",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseDocument, "a")
				m.transition(dialogActionShow, d)
				return d
			},
			action:         dialogActionShow,
			arg:            func(*windowDialog) *windowDialog { return newClose(dialogCloseWorkspace, "b") },
			wantOutcome:    dialogRefused,
			wantActiveKind: dialogCloseDocument,
			wantClosing:    []string{"a"},
			wantNotClosing: []string{"b"},
		},
		{
			name: "set busy on active close dialog",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseDocument, "a")
				m.transition(dialogActionShow, d)
				return d
			},
			action:         dialogActionSetBusy,
			arg:            func(active *windowDialog) *windowDialog { return active },
			wantOutcome:    dialogBusy,
			wantActiveKind: dialogCloseDocument,
			wantBusy:       true,
			wantClosing:    []string{"a"},
		},
		{
			name: "set busy twice is noop",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseDocument, "a")
				m.transition(dialogActionShow, d)
				m.transition(dialogActionSetBusy, d)
				return d
			},
			action:         dialogActionSetBusy,
			arg:            func(active *windowDialog) *windowDialog { return active },
			wantOutcome:    dialogNoop,
			wantActiveKind: dialogCloseDocument,
			wantBusy:       true,
		},
		{
			name: "set busy on non-close dialog is noop",
			setup: func(m *dialogMachine) *windowDialog {
				d := newPrompt(dialogRename, "a")
				m.transition(dialogActionShow, d)
				return d
			},
			action:         dialogActionSetBusy,
			arg:            func(active *windowDialog) *windowDialog { return active },
			wantOutcome:    dialogNoop,
			wantActiveKind: dialogRename,
			wantBusy:       false,
		},
		{
			name:        "dismiss when empty is noop",
			action:      dialogActionDismiss,
			wantOutcome: dialogNoop,
		},
		{
			name: "dismiss close dialog clears closing and closes when queue empty",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseWorkspace, "a", "b")
				m.transition(dialogActionShow, d)
				return d
			},
			action:         dialogActionDismiss,
			wantOutcome:    dialogClosed,
			wantNotClosing: []string{"a", "b"},
		},
		{
			name: "dismiss close dialog promotes first queued alert in FIFO order",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseWorkspace, "a")
				m.transition(dialogActionShow, d)
				m.transition(dialogActionShow, newAlert("first"))
				m.transition(dialogActionShow, newAlert("second"))
				return d
			},
			action:         dialogActionDismiss,
			wantOutcome:    dialogShown,
			wantActiveKind: dialogAlert,
			wantAlerts:     1,
			wantNotClosing: []string{"a"},
		},
		{
			name: "finish close clears active, busy, and closing without popping alerts yet",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseDocument, "a")
				m.transition(dialogActionShow, d)
				m.transition(dialogActionSetBusy, d)
				m.transition(dialogActionShow, newAlert("queued"))
				return d
			},
			action:         dialogActionFinishClose,
			arg:            func(active *windowDialog) *windowDialog { return active },
			wantOutcome:    dialogClosed,
			wantActiveKind: dialogNone,
			wantBusy:       false,
			wantAlerts:     1,
			wantNotClosing: []string{"a"},
		},
		{
			name: "finish close for non-active dialog clears its closing ids without disturbing active",
			setup: func(m *dialogMachine) *windowDialog {
				m.setClosing([]string{"bg"}, true)
				d := newPrompt(dialogRename, "other")
				m.transition(dialogActionShow, d)
				return d
			},
			action:         dialogActionFinishClose,
			arg:            func(*windowDialog) *windowDialog { return newClose(dialogCloseDocument, "bg") },
			wantOutcome:    dialogNoop,
			wantActiveKind: dialogRename,
			wantNotClosing: []string{"bg"},
		},
		{
			name:        "promote next when empty queue is noop",
			action:      dialogActionPromoteNext,
			wantOutcome: dialogNoop,
		},
		{
			name: "promote next after finish close shows queued alert",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseDocument, "a")
				m.transition(dialogActionShow, d)
				m.transition(dialogActionShow, newAlert("queued"))
				m.transition(dialogActionFinishClose, d)
				return nil
			},
			action:         dialogActionPromoteNext,
			wantOutcome:    dialogShown,
			wantActiveKind: dialogAlert,
			wantAlerts:     0,
		},
		{
			name: "promote next while active dialog exists is noop",
			setup: func(m *dialogMachine) *windowDialog {
				d := newClose(dialogCloseDocument, "a")
				m.transition(dialogActionShow, d)
				m.transition(dialogActionShow, newAlert("queued"))
				return d
			},
			action:         dialogActionPromoteNext,
			wantOutcome:    dialogNoop,
			wantActiveKind: dialogCloseDocument,
			wantAlerts:     1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var m dialogMachine
			var active *windowDialog
			if tc.setup != nil {
				active = tc.setup(&m)
			}
			var arg *windowDialog
			if tc.arg != nil {
				arg = tc.arg(active)
			}
			got := m.transition(tc.action, arg)
			if got.outcome != tc.wantOutcome {
				t.Fatalf("outcome = %v, want %v", got.outcome, tc.wantOutcome)
			}
			var gotKind dialogKind
			if got.active != nil {
				gotKind = got.active.kind
			}
			if gotKind != tc.wantActiveKind {
				t.Fatalf("active kind = %s, want %s", gotKind, tc.wantActiveKind)
			}
			if got.busy != tc.wantBusy {
				t.Fatalf("busy = %v, want %v", got.busy, tc.wantBusy)
			}
			if len(m.alerts) != tc.wantAlerts {
				t.Fatalf("queued alerts = %d, want %d", len(m.alerts), tc.wantAlerts)
			}
			for _, id := range tc.wantClosing {
				if !m.isClosing(id) {
					t.Fatalf("expected %q to be marked closing", id)
				}
			}
			for _, id := range tc.wantNotClosing {
				if m.isClosing(id) {
					t.Fatalf("expected %q not to be marked closing", id)
				}
			}
		})
	}
}
