package nativeui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestSceneryFadeTransitions(t *testing.T) {
	five := mustSpace(t, "FiveElements")
	wood := mustSpace(t, "JiaWood")
	fire := mustSpace(t, "BingFire")
	plateA := &ui.Bitmap{}
	plateB := &ui.Bitmap{}

	fiveLight := five.Scenery(false)
	woodLight := wood.Scenery(false)
	midMixed := fiveLight.Mix(woodLight, 0.4)

	cases := []struct {
		name           string
		start          sceneryFadeState
		ev             sceneryEvent
		wantPhase      sceneryPhase
		wantChanged    bool
		wantAnim       sceneryAnimAction
		wantShown      portrait.Space
		wantShownDark  bool
		wantFrom       portrait.Space
		wantFromDark   bool
		wantFromPlate  *ui.Bitmap
		wantFromColors portrait.Scenery
		wantOpacity    float32
	}{
		{
			name:        "unset initial sync becomes still",
			start:       sceneryFadeState{},
			ev:          sceneryEvent{kind: sceneryEventSync, space: five, dark: false, animate: true},
			wantPhase:   sceneryStill,
			wantChanged: true,
			wantAnim:    sceneryAnimNone,
			wantShown:   five,
		},
		{
			name:        "same space and dark is ignored",
			start:       sceneryFadeState{phase: sceneryStill, shown: five, shownDark: false},
			ev:          sceneryEvent{kind: sceneryEventSync, space: five, dark: false, animate: true},
			wantPhase:   sceneryStill,
			wantChanged: false,
			wantShown:   five,
		},
		{
			name:          "sync without animation snaps and jumps to zero",
			start:         sceneryFadeState{phase: sceneryFading, from: five, shown: wood, fromPlate: plateA, opacity: 0.6},
			ev:            sceneryEvent{kind: sceneryEventSync, space: fire, dark: false, animate: false},
			wantPhase:     sceneryStill,
			wantChanged:   true,
			wantAnim:      sceneryAnimJumpZero,
			wantShown:     fire,
			wantFromPlate: nil,
			wantOpacity:   0,
		},
		{
			name:          "sync changing appearance snaps and jumps to zero",
			start:         sceneryFadeState{phase: sceneryStill, shown: five, shownDark: false},
			ev:            sceneryEvent{kind: sceneryEventSync, space: wood, dark: true, animate: true},
			wantPhase:     sceneryStill,
			wantChanged:   true,
			wantAnim:      sceneryAnimJumpZero,
			wantShown:     wood,
			wantShownDark: true,
		},
		{
			name:           "animated color sync from still starts fade at opacity 1",
			start:          sceneryFadeState{phase: sceneryStill, shown: five, shownDark: false},
			ev:             sceneryEvent{kind: sceneryEventSync, space: wood, dark: false, animate: true},
			wantPhase:      sceneryFadeStart,
			wantChanged:    true,
			wantAnim:       sceneryAnimJumpOne,
			wantShown:      wood,
			wantFrom:       five,
			wantFromColors: fiveLight,
			wantOpacity:    1,
		},
		{
			name:           "animated plate sync captures previous plate",
			start:          sceneryFadeState{phase: sceneryStill, shown: five, shownDark: false},
			ev:             sceneryEvent{kind: sceneryEventSync, space: wood, dark: false, plate: plateB, shownPlate: plateA, animate: true},
			wantPhase:      sceneryFadeStart,
			wantChanged:    true,
			wantAnim:       sceneryAnimJumpOne,
			wantShown:      wood,
			wantFrom:       five,
			wantFromPlate:  plateA,
			wantFromColors: fiveLight,
			wantOpacity:    1,
		},
		{
			name:           "rapid color retarget mixes current colors and restarts at fade start",
			start:          sceneryFadeState{phase: sceneryFading, from: five, fromColors: fiveLight, shown: wood, opacity: 0.6},
			ev:             sceneryEvent{kind: sceneryEventSync, space: fire, dark: false, animate: true},
			wantPhase:      sceneryFadeStart,
			wantChanged:    true,
			wantAnim:       sceneryAnimJumpOne,
			wantShown:      fire,
			wantFrom:       five,
			wantFromColors: midMixed,
			wantOpacity:    1,
		},
		{
			name:           "rapid plate retarget keeps original plate and restarts at fade start",
			start:          sceneryFadeState{phase: sceneryFading, from: five, fromPlate: plateA, fromColors: fiveLight, shown: wood, opacity: 0.5},
			ev:             sceneryEvent{kind: sceneryEventSync, space: fire, dark: false, plate: plateB, shownPlate: plateB, animate: true},
			wantPhase:      sceneryFadeStart,
			wantChanged:    true,
			wantAnim:       sceneryAnimJumpOne,
			wantShown:      fire,
			wantFrom:       five,
			wantFromPlate:  plateA,
			wantFromColors: fiveLight,
			wantOpacity:    1,
		},
		{
			name:           "painted in fade start enters fading and starts animation to zero",
			start:          sceneryFadeState{phase: sceneryFadeStart, from: five, fromColors: fiveLight, shown: wood, opacity: 1},
			ev:             sceneryEvent{kind: sceneryEventPainted},
			wantPhase:      sceneryFading,
			wantChanged:    true,
			wantAnim:       sceneryAnimFadeToZero,
			wantShown:      wood,
			wantFrom:       five,
			wantFromColors: fiveLight,
			wantOpacity:    1,
		},
		{
			name:           "painted outside fade start is ignored",
			start:          sceneryFadeState{phase: sceneryFading, from: five, fromColors: fiveLight, shown: wood, opacity: 0.4},
			ev:             sceneryEvent{kind: sceneryEventPainted},
			wantPhase:      sceneryFading,
			wantChanged:    false,
			wantAnim:       sceneryAnimNone,
			wantShown:      wood,
			wantFrom:       five,
			wantFromColors: fiveLight,
			wantOpacity:    0.4,
		},
		{
			name:           "opacity update while fading updates opacity",
			start:          sceneryFadeState{phase: sceneryFading, from: five, fromColors: fiveLight, shown: wood, opacity: 1},
			ev:             sceneryEvent{kind: sceneryEventSetOpacity, opacity: 0.35, settled: false},
			wantPhase:      sceneryFading,
			wantChanged:    true,
			wantShown:      wood,
			wantFrom:       five,
			wantFromColors: fiveLight,
			wantOpacity:    0.35,
		},
		{
			name:        "opacity zero settled finishes fade and clears outgoing data",
			start:       sceneryFadeState{phase: sceneryFading, from: five, fromPlate: plateA, fromColors: fiveLight, shown: wood, opacity: 0.1},
			ev:          sceneryEvent{kind: sceneryEventSetOpacity, opacity: 0, settled: true},
			wantPhase:   sceneryStill,
			wantChanged: true,
			wantAnim:    sceneryAnimJumpZero,
			wantShown:   wood,
			wantOpacity: 0,
		},
		{
			name:        "opacity update while still is ignored",
			start:       sceneryFadeState{phase: sceneryStill, shown: wood},
			ev:          sceneryEvent{kind: sceneryEventSetOpacity, opacity: 0.5},
			wantPhase:   sceneryStill,
			wantChanged: false,
			wantShown:   wood,
		},
		{
			name:          "clear resets active fade to still while preserving shown space",
			start:         sceneryFadeState{phase: sceneryFadeStart, from: five, fromPlate: plateA, fromColors: fiveLight, shown: wood, shownDark: true, opacity: 1},
			ev:            sceneryEvent{kind: sceneryEventClear},
			wantPhase:     sceneryStill,
			wantChanged:   true,
			wantAnim:      sceneryAnimJumpZero,
			wantShown:     wood,
			wantShownDark: true,
		},
		{
			name:        "clear while unset stays unset",
			start:       sceneryFadeState{phase: sceneryUnset},
			ev:          sceneryEvent{kind: sceneryEventClear},
			wantPhase:   sceneryUnset,
			wantChanged: false,
			wantAnim:    sceneryAnimJumpZero,
		},
		{
			name:        "reset returns active fade to unset and drops shown space",
			start:       sceneryFadeState{phase: sceneryFading, from: five, fromPlate: plateA, fromColors: fiveLight, shown: wood, shownDark: true, opacity: 0.4},
			ev:          sceneryEvent{kind: sceneryEventReset},
			wantPhase:   sceneryUnset,
			wantChanged: true,
			wantAnim:    sceneryAnimJumpZero,
		},
		{
			name:           "clear from plate drops retained bitmap only",
			start:          sceneryFadeState{phase: sceneryFading, from: five, fromPlate: plateA, fromColors: fiveLight, shown: wood, opacity: 0.5},
			ev:             sceneryEvent{kind: sceneryEventClearFromPlate},
			wantPhase:      sceneryFading,
			wantChanged:    true,
			wantShown:      wood,
			wantFrom:       five,
			wantFromPlate:  nil,
			wantFromColors: fiveLight,
			wantOpacity:    0.5,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transitionSceneryFade(tc.start, tc.ev)
			if got.changed != tc.wantChanged || got.anim != tc.wantAnim {
				t.Fatalf("result = (changed %v, anim %v), want (%v, %v)", got.changed, got.anim, tc.wantChanged, tc.wantAnim)
			}
			if got.next.phase != tc.wantPhase || got.next.shown != tc.wantShown || got.next.shownDark != tc.wantShownDark ||
				got.next.from != tc.wantFrom || got.next.fromDark != tc.wantFromDark ||
				got.next.fromPlate != tc.wantFromPlate || got.next.fromColors != tc.wantFromColors || got.next.opacity != tc.wantOpacity {
				t.Fatalf("next = %+v, want phase=%s shown=%s(dark=%v) from=%s(dark=%v) plate=%p colors=%+v opacity=%v",
					got.next, tc.wantPhase, tc.wantShown.Name, tc.wantShownDark, tc.wantFrom.Name, tc.wantFromDark, tc.wantFromPlate, tc.wantFromColors, tc.wantOpacity)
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
		wantActive := phase == sceneryFadeStart || phase == sceneryFading
		if got := phase.active(); got != wantActive {
			t.Errorf("%s.active() = %v, want %v", phase, got, wantActive)
		}
	}
}
