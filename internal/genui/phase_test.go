package genui

import (
	"encoding/json"
	"testing"
)

func TestGenerateProgressPhaseJSONWireBytes(t *testing.T) {
	tests := []struct {
		phase Phase
		text  string
		json  string
	}{
		{phase: PhaseStarting, text: "Agent ready", json: `{"phase":"starting","text":"Agent ready"}`},
		{phase: PhaseThinking, text: "Thinking", json: `{"phase":"thinking","text":"Thinking"}`},
		{phase: PhaseReading, text: "Reading its files", json: `{"phase":"reading","text":"Reading its files"}`},
		{phase: PhaseWriting, text: "Writing the view", json: `{"phase":"writing","text":"Writing the view"}`},
		{phase: PhaseChecking, text: "Checking the view", json: `{"phase":"checking","text":"Checking the view"}`},
		{phase: PhaseFailed, text: "Generation failed", json: `{"phase":"failed","text":"Generation failed"}`},
	}
	for _, tt := range tests {
		t.Run(string(tt.phase), func(t *testing.T) {
			data, err := json.Marshal(GenerateProgress{Phase: tt.phase, Text: tt.text})
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != tt.json {
				t.Fatalf("JSON = %s, want %s", data, tt.json)
			}
		})
	}
}

func TestCanonicalPhaseText(t *testing.T) {
	texts := map[Phase]string{
		PhaseStarting: "Agent ready",
		PhaseThinking: "Thinking",
		PhaseReading:  "Reading its files",
		PhaseWriting:  "Writing the view",
		PhaseChecking: "Checking the view",
	}
	for phase, want := range texts {
		if got := phase.CanonicalText(); got != want {
			t.Errorf("%s.CanonicalText() = %q, want %q", phase, got, want)
		}
	}
}
