package nativeui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestHomeEntryStateTransitions(t *testing.T) {
	plate := &ui.Bitmap{}
	metal := mustSpace(t, "MetalWater")
	wood := mustSpace(t, "JiaWood")
	srcLight := homeEntryPlateSnapshot{plate: plate, space: metal, dark: false}

	cases := []struct {
		name        string
		start       homeEntryState
		ev          homeEntryEvent
		wantPhase   entryPhase
		wantOutcome homeEntryOutcome
		wantAnim    homeEntryAnimAction
		wantPlate   *ui.Bitmap
		wantOpacity float32
		wantKey     bool
	}{
		{
			name:        "note keyboard while idle records flag",
			start:       homeEntryState{phase: entryIdle},
			ev:          homeEntryEvent{kind: entryEventNoteKeyboard, keyboard: true},
			wantPhase:   entryIdle,
			wantOutcome: entryTransitioned,
			wantKey:     true,
		},
		{
			name:        "note keyboard while active is ignored",
			start:       homeEntryState{phase: entryFading, plate: plate, space: metal, opacity: 0.5},
			ev:          homeEntryEvent{kind: entryEventNoteKeyboard, keyboard: true},
			wantPhase:   entryFading,
			wantOutcome: entryIgnored,
			wantPlate:   plate,
			wantOpacity: 0.5,
		},
		{
			name:        "hold from idle on home enters waiting",
			start:       homeEntryState{phase: entryIdle, keyboard: true},
			ev:          homeEntryEvent{kind: entryEventHold, page: workspace.WindowPageHome},
			wantPhase:   entryWaiting,
			wantOutcome: entryTransitioned,
			wantKey:     true,
		},
		{
			name:        "hold off home is ignored",
			start:       homeEntryState{phase: entryIdle},
			ev:          homeEntryEvent{kind: entryEventHold, page: workspace.WindowPageWorkspace},
			wantPhase:   entryIdle,
			wantOutcome: entryIgnored,
		},
		{
			name:        "hold when already waiting is ignored",
			start:       homeEntryState{phase: entryWaiting},
			ev:          homeEntryEvent{kind: entryEventHold, page: workspace.WindowPageHome},
			wantPhase:   entryWaiting,
			wantOutcome: entryIgnored,
		},
		{
			name:        "queue from idle on home enters queued",
			start:       homeEntryState{phase: entryIdle},
			ev:          homeEntryEvent{kind: entryEventQueue, page: workspace.WindowPageHome},
			wantPhase:   entryQueued,
			wantOutcome: entryTransitioned,
		},
		{
			name:        "queue from idle off home is ignored",
			start:       homeEntryState{phase: entryIdle},
			ev:          homeEntryEvent{kind: entryEventQueue, page: workspace.WindowPageWorkspace},
			wantPhase:   entryIdle,
			wantOutcome: entryIgnored,
		},
		{
			name:        "queue from waiting advances even when already on workspace",
			start:       homeEntryState{phase: entryWaiting, plate: plate, space: metal, opacity: 1},
			ev:          homeEntryEvent{kind: entryEventQueue, page: workspace.WindowPageWorkspace},
			wantPhase:   entryQueued,
			wantOutcome: entryTransitioned,
			wantPlate:   plate,
			wantOpacity: 1,
		},
		{
			name:        "queue while active is ignored",
			start:       homeEntryState{phase: entryStart, plate: plate, space: metal, opacity: 1},
			ev:          homeEntryEvent{kind: entryEventQueue, page: workspace.WindowPageHome},
			wantPhase:   entryStart,
			wantOutcome: entryIgnored,
			wantPlate:   plate,
			wantOpacity: 1,
		},
		{
			name:        "prepare while idle is ignored",
			start:       homeEntryState{phase: entryIdle},
			ev:          homeEntryEvent{kind: entryEventPrepare, source: srcLight, target: metal, allowed: true},
			wantPhase:   entryIdle,
			wantOutcome: entryIgnored,
		},
		{
			name:        "prepare while waiting captures plate and holds opacity 1",
			start:       homeEntryState{phase: entryWaiting},
			ev:          homeEntryEvent{kind: entryEventPrepare, source: srcLight, target: metal, allowed: true},
			wantPhase:   entryWaiting,
			wantOutcome: entryTransitioned,
			wantAnim:    entryAnimJumpOne,
			wantPlate:   plate,
			wantOpacity: 1,
		},
		{
			name:        "prepare while queued starts at opacity 1 and clears keyboard",
			start:       homeEntryState{phase: entryQueued, keyboard: true},
			ev:          homeEntryEvent{kind: entryEventPrepare, source: srcLight, target: metal, allowed: true},
			wantPhase:   entryStart,
			wantOutcome: entryTransitioned,
			wantAnim:    entryAnimJumpOne,
			wantPlate:   plate,
			wantOpacity: 1,
			wantKey:     false,
		},
		{
			name:        "prepare with missing plate falls back with release",
			start:       homeEntryState{phase: entryQueued},
			ev:          homeEntryEvent{kind: entryEventPrepare, source: homeEntryPlateSnapshot{space: metal}, target: metal, allowed: true},
			wantPhase:   entryIdle,
			wantOutcome: entryFallbackRelease,
			wantAnim:    entryAnimJumpZero,
		},
		{
			name:        "prepare with different target space falls back with clear",
			start:       homeEntryState{phase: entryQueued},
			ev:          homeEntryEvent{kind: entryEventPrepare, source: srcLight, target: wood, allowed: true},
			wantPhase:   entryIdle,
			wantOutcome: entryFallbackClear,
			wantAnim:    entryAnimJumpZero,
		},
		{
			name:        "prepare disallowed by reduced motion falls back with release",
			start:       homeEntryState{phase: entryQueued},
			ev:          homeEntryEvent{kind: entryEventPrepare, source: srcLight, target: metal, allowed: false},
			wantPhase:   entryIdle,
			wantOutcome: entryFallbackRelease,
			wantAnim:    entryAnimJumpZero,
		},
		{
			name:        "prepare while active and still matching is ignored",
			start:       homeEntryState{phase: entryFading, plate: plate, space: metal, opacity: 0.4},
			ev:          homeEntryEvent{kind: entryEventPrepare, target: metal, allowed: true},
			wantPhase:   entryFading,
			wantOutcome: entryIgnored,
			wantPlate:   plate,
			wantOpacity: 0.4,
		},
		{
			name:        "prepare while active with appearance mismatch releases",
			start:       homeEntryState{phase: entryFading, plate: plate, space: metal, dark: false, opacity: 0.4},
			ev:          homeEntryEvent{kind: entryEventPrepare, target: metal, dark: true, allowed: true},
			wantPhase:   entryIdle,
			wantOutcome: entryFallbackRelease,
			wantAnim:    entryAnimJumpZero,
		},
		{
			name:        "painted in start advances to fading",
			start:       homeEntryState{phase: entryStart, plate: plate, space: metal, opacity: 1},
			ev:          homeEntryEvent{kind: entryEventPainted},
			wantPhase:   entryFading,
			wantOutcome: entryTransitioned,
			wantAnim:    entryAnimFadeToZero,
			wantPlate:   plate,
			wantOpacity: 1,
		},
		{
			name:        "painted outside start is ignored",
			start:       homeEntryState{phase: entryFading, plate: plate, space: metal, opacity: 0.5},
			ev:          homeEntryEvent{kind: entryEventPainted},
			wantPhase:   entryFading,
			wantOutcome: entryIgnored,
			wantPlate:   plate,
			wantOpacity: 0.5,
		},
		{
			name:        "opacity update while fading updates opacity",
			start:       homeEntryState{phase: entryFading, plate: plate, space: metal, opacity: 1},
			ev:          homeEntryEvent{kind: entryEventSetOpacity, opacity: 0.45, settled: false},
			wantPhase:   entryFading,
			wantOutcome: entryTransitioned,
			wantPlate:   plate,
			wantOpacity: 0.45,
		},
		{
			name:        "opacity zero settled finishes and releases",
			start:       homeEntryState{phase: entryFading, plate: plate, space: metal, opacity: 0.1},
			ev:          homeEntryEvent{kind: entryEventSetOpacity, opacity: 0, settled: true},
			wantPhase:   entryIdle,
			wantOutcome: entryFallbackRelease,
			wantAnim:    entryAnimJumpZero,
		},
		{
			name:        "opacity update while idle is ignored",
			start:       homeEntryState{phase: entryIdle},
			ev:          homeEntryEvent{kind: entryEventSetOpacity, opacity: 0.5},
			wantPhase:   entryIdle,
			wantOutcome: entryIgnored,
		},
		{
			name:        "clear resets active state",
			start:       homeEntryState{phase: entryFading, plate: plate, space: metal, dark: true, opacity: 0.3},
			ev:          homeEntryEvent{kind: entryEventClear},
			wantPhase:   entryIdle,
			wantOutcome: entryTransitioned,
			wantAnim:    entryAnimJumpZero,
		},
		{
			name:        "clear when already empty is ignored",
			start:       homeEntryState{},
			ev:          homeEntryEvent{kind: entryEventClear},
			wantPhase:   entryIdle,
			wantOutcome: entryIgnored,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transitionHomeEntry(tc.start, tc.ev)
			if got.outcome != tc.wantOutcome || got.anim != tc.wantAnim {
				t.Fatalf("result = (outcome %v, anim %v), want (%v, %v)", got.outcome, got.anim, tc.wantOutcome, tc.wantAnim)
			}
			if got.next.phase != tc.wantPhase || got.next.plate != tc.wantPlate || got.next.opacity != tc.wantOpacity || got.next.keyboard != tc.wantKey {
				t.Fatalf("next = %+v, want phase=%s plate=%p opacity=%v key=%v", got.next, tc.wantPhase, tc.wantPlate, tc.wantOpacity, tc.wantKey)
			}
			if got.next.phase == entryIdle && (got.next.plate != nil || got.next.opacity != 0 || got.next.space != (portrait.Space{}) || got.next.dark) {
				t.Fatalf("idle state retained side data: %+v", got.next)
			}
		})
	}
}
