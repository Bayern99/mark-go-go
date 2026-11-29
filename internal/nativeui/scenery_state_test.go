package nativeui

import "testing"

func TestSceneryPhaseTransitions(t *testing.T) {
	tests := []struct {
		name       string
		phase      sceneryPhase
		beginWant  sceneryPhase
		stepWant   sceneryPhase
		activeWant bool
	}{
		{name: "unset starts once", phase: sceneryUnset, beginWant: sceneryFadeStart, stepWant: sceneryUnset},
		{name: "still starts", phase: sceneryStill, beginWant: sceneryFadeStart, stepWant: sceneryStill},
		{name: "fade start is not restarted", phase: sceneryFadeStart, beginWant: sceneryFadeStart, stepWant: sceneryFading, activeWant: true},
		{name: "fading is not restarted", phase: sceneryFading, beginWant: sceneryFading, stepWant: sceneryFading, activeWant: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.phase.beginFade(); got != tt.beginWant {
				t.Errorf("beginFade() = %v, want %v", got, tt.beginWant)
			}
			if got := tt.phase.step(); got != tt.stepWant {
				t.Errorf("step() = %v, want %v", got, tt.stepWant)
			}
			if got := tt.phase.active(); got != tt.activeWant {
				t.Errorf("active() = %v, want %v", got, tt.activeWant)
			}
			wantClear := sceneryStill
			if tt.phase == sceneryUnset {
				wantClear = sceneryUnset
			}
			if got := tt.phase.clear(); got != wantClear {
				t.Errorf("clear() = %v, want %v", got, wantClear)
			}
		})
	}
	words := map[sceneryPhase]string{
		sceneryUnset:     "unset",
		sceneryStill:     "still",
		sceneryFadeStart: "fade start",
		sceneryFading:    "fading",
	}
	for phase, want := range words {
		if got := phase.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", phase, got, want)
		}
	}
}
