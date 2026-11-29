package acp

import "testing"

func TestModelConfirmationTransitions(t *testing.T) {
	tests := []struct {
		name       string
		steps      func(*modelConfirmation)
		wantPhase  modelPhase
		wantTarget string
		wantActual string
		wantDetail string
	}{
		{
			name:      "unrequested ignores updates",
			steps:     func(m *modelConfirmation) { m.note("gpt-5.4", "gpt-5.4") },
			wantPhase: modelUnrequested,
		},
		{
			name: "request then matching update confirms",
			steps: func(m *modelConfirmation) {
				m.request("gpt-5.4")
				m.note("gpt-5.4", "gpt-5.4")
			},
			wantPhase:  modelConfirmed,
			wantTarget: "gpt-5.4",
			wantActual: "gpt-5.4",
		},
		{
			name: "request then mismatching update mismatches",
			steps: func(m *modelConfirmation) {
				m.request("gpt-5.4")
				m.note("claude-sonnet-4-5", "gpt-5.4")
			},
			wantPhase:  modelMismatched,
			wantTarget: "gpt-5.4",
			wantDetail: `The agent reports the model "claude-sonnet-4-5", not the requested "gpt-5.4", so the view was not changed.`,
		},
		{
			name: "mismatch after confirmation keeps the confirmed model",
			steps: func(m *modelConfirmation) {
				m.request("gpt-5.4")
				m.confirm("gpt-5.4")
				m.note("claude-sonnet-4-5", "gpt-5.4")
			},
			wantPhase:  modelMismatched,
			wantTarget: "gpt-5.4",
			wantActual: "gpt-5.4",
			wantDetail: `The agent reports the model "claude-sonnet-4-5", not the requested "gpt-5.4", so the view was not changed.`,
		},
		{
			name: "first mismatch sticks",
			steps: func(m *modelConfirmation) {
				m.request("gpt-5.4")
				m.note("claude-sonnet-4-5", "gpt-5.4")
				m.note("gpt-5.4", "gpt-5.4")
			},
			wantPhase:  modelMismatched,
			wantTarget: "gpt-5.4",
			wantDetail: `The agent reports the model "claude-sonnet-4-5", not the requested "gpt-5.4", so the view was not changed.`,
		},
		{
			name: "confirm after mismatch is ignored",
			steps: func(m *modelConfirmation) {
				m.request("gpt-5.4")
				m.note("claude-sonnet-4-5", "gpt-5.4")
				m.confirm("gpt-5.4")
			},
			wantPhase:  modelMismatched,
			wantTarget: "gpt-5.4",
			wantDetail: `The agent reports the model "claude-sonnet-4-5", not the requested "gpt-5.4", so the view was not changed.`,
		},
		{
			name: "legacy confirmation confirms",
			steps: func(m *modelConfirmation) {
				m.request("gpt-5.4")
				m.confirm("gpt-5.4")
			},
			wantPhase:  modelConfirmed,
			wantTarget: "gpt-5.4",
			wantActual: "gpt-5.4",
		},
		{
			name: "matching update after confirmation refreshes the model",
			steps: func(m *modelConfirmation) {
				m.request("gpt-5.4")
				m.confirm("gpt-5.4")
				m.note("gpt-5.4", "gpt-5.4")
			},
			wantPhase:  modelConfirmed,
			wantTarget: "gpt-5.4",
			wantActual: "gpt-5.4",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := modelConfirmation{}
			tt.steps(&m)
			if m.phase != tt.wantPhase || m.target != tt.wantTarget || m.actual != tt.wantActual || m.detail != tt.wantDetail {
				t.Fatalf("state = %+v, want phase %v target %q actual %q detail %q", m, tt.wantPhase, tt.wantTarget, tt.wantActual, tt.wantDetail)
			}
		})
	}
}

func TestModelPhaseStrings(t *testing.T) {
	words := map[modelPhase]string{
		modelUnrequested: "unrequested",
		modelRequested:   "requested",
		modelConfirmed:   "confirmed",
		modelMismatched:  "mismatched",
	}
	for phase, want := range words {
		if got := phase.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", phase, got, want)
		}
	}
}
