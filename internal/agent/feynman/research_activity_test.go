package feynman

import "testing"

func TestResearchActivityTransitions(t *testing.T) {
	tests := []struct {
		name     string
		activity researchActivity
		word     string
		refusal  string
	}{
		{name: "prompting", activity: activityPrompting, word: "research reply", refusal: "Wait for the research reply to finish."},
		{name: "configuring", activity: activityConfiguring, word: "session update", refusal: "Wait for Feynman to finish updating the session."},
		{name: "switching", activity: activitySwitching, word: "conversation switch", refusal: "Wait for the conversation switch to finish."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.activity.String(); got != tt.word {
				t.Fatalf("String() = %q, want %q", got, tt.word)
			}
			if got := tt.activity.refusal().Error(); got != tt.refusal {
				t.Fatalf("refusal() = %q, want %q", got, tt.refusal)
			}

			s := &researchSession{}
			if !s.startActivity(tt.activity) || s.activity != tt.activity {
				t.Fatalf("start activity = %v, want %v", s.activity, tt.activity)
			}
			if s.startActivity(activityPrompting) {
				t.Fatal("a second activity started while one was active")
			}
			other := activityPrompting
			if tt.activity == other {
				other = activitySwitching
			}
			s.finishActivity(other)
			if s.activity != tt.activity {
				t.Fatalf("finishing another activity changed state to %v", s.activity)
			}
			s.finishActivity(tt.activity)
			if s.activity != activityIdle {
				t.Fatalf("finish activity = %v, want idle", s.activity)
			}
			s.finishActivity(tt.activity)
			if s.activity != activityIdle {
				t.Fatalf("stale finish changed state to %v", s.activity)
			}
		})
	}
}
