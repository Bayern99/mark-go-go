package nativeui

import "testing"

func TestSourceFocusTransitions(t *testing.T) {
	cases := []struct {
		name      string
		start     sourceFocusState
		event     sourceFocusEvent
		wantState sourceFocusState
		wantFocus bool
	}{
		{
			name:      "idle request becomes pending",
			start:     sourceFocusIdle,
			event:     sourceFocusEventRequest,
			wantState: sourceFocusPending,
		},
		{
			name:      "idle tab focus suppresses next request",
			start:     sourceFocusIdle,
			event:     sourceFocusEventTabFocused,
			wantState: sourceFocusSuppressedByTab,
		},
		{
			name:      "idle apply is noop",
			start:     sourceFocusIdle,
			event:     sourceFocusEventApply,
			wantState: sourceFocusIdle,
		},
		{
			name:      "idle clear stays idle",
			start:     sourceFocusIdle,
			event:     sourceFocusEventClear,
			wantState: sourceFocusIdle,
		},
		{
			name:      "pending request stays pending",
			start:     sourceFocusPending,
			event:     sourceFocusEventRequest,
			wantState: sourceFocusPending,
		},
		{
			name:      "pending tab focus overrides to suppressed",
			start:     sourceFocusPending,
			event:     sourceFocusEventTabFocused,
			wantState: sourceFocusSuppressedByTab,
		},
		{
			name:      "pending apply focuses editor and resets to idle",
			start:     sourceFocusPending,
			event:     sourceFocusEventApply,
			wantState: sourceFocusIdle,
			wantFocus: true,
		},
		{
			name:      "pending clear resets to idle without focusing",
			start:     sourceFocusPending,
			event:     sourceFocusEventClear,
			wantState: sourceFocusIdle,
		},
		{
			name:      "suppressed request consumes suppression without focusing",
			start:     sourceFocusSuppressedByTab,
			event:     sourceFocusEventRequest,
			wantState: sourceFocusIdle,
		},
		{
			name:      "suppressed tab focus stays suppressed",
			start:     sourceFocusSuppressedByTab,
			event:     sourceFocusEventTabFocused,
			wantState: sourceFocusSuppressedByTab,
		},
		{
			name:      "suppressed apply clears without focusing",
			start:     sourceFocusSuppressedByTab,
			event:     sourceFocusEventApply,
			wantState: sourceFocusIdle,
		},
		{
			name:      "suppressed clear resets to idle",
			start:     sourceFocusSuppressedByTab,
			event:     sourceFocusEventClear,
			wantState: sourceFocusIdle,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transitionSourceFocus(tc.start, tc.event)
			if got.next != tc.wantState || got.focusEditor != tc.wantFocus {
				t.Fatalf("transition(%s, %v) = (%s, focus=%v), want (%s, focus=%v)",
					tc.start, tc.event, got.next, got.focusEditor, tc.wantState, tc.wantFocus)
			}
		})
	}
}
