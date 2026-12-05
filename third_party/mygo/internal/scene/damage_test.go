package scene

import (
	"image"
	"slices"
	"testing"
)

func TestBackdropAreasAndGrowBackdropsMatchAddBackdrops(t *testing.T) {
	fxBackdrop := &Effect{Backdrop: true}
	fxPlain := &Effect{Backdrop: false}

	s := &Scene{
		Width:  1000,
		Height: 800,
		Scale:  1,
		Effects: []EffectOp{
			{Effect: fxBackdrop, Blur: 10},
			{Effect: fxPlain, Blur: 0},
		},
		Ops: []Op{
			{Kind: OpFill, Rect: Rect{X: 0, Y: 0, W: 1000, H: 800}},
			{Kind: OpEffect, Start: 0, Rect: Rect{X: 50, Y: 50, W: 120, H: 80}},
			{Kind: OpEffect, Start: 1, Rect: Rect{X: 400, Y: 400, W: 200, H: 100}},
		},
	}

	var diff Differ
	diff.Diff(s)

	areas := diff.BackdropAreas(s, nil)
	if len(areas) != 1 {
		t.Fatalf("BackdropAreas count = %d, want 1 (non-backdrop effect excluded)", len(areas))
	}

	// Damage disjoint from the backdrop effect stays untouched (enables partial redraw).
	disjoint := []image.Rectangle{image.Rect(700, 500, 740, 540)}
	gotDisjoint := GrowBackdrops(areas, slices.Clone(disjoint))
	wantDisjoint := diff.AddBackdrops(s, slices.Clone(disjoint))
	if !slices.Equal(gotDisjoint, wantDisjoint) || !slices.Equal(gotDisjoint, disjoint) {
		t.Fatalf("disjoint grow = %v, want %v (AddBackdrops=%v)", gotDisjoint, disjoint, wantDisjoint)
	}

	// Damage overlapping the backdrop effect expands identically to AddBackdrops.
	overlap := []image.Rectangle{image.Rect(160, 120, 220, 180)}
	gotOverlap := GrowBackdrops(areas, slices.Clone(overlap))
	wantOverlap := diff.AddBackdrops(s, slices.Clone(overlap))
	if !slices.Equal(gotOverlap, wantOverlap) {
		t.Fatalf("overlap grow = %v, want %v", gotOverlap, wantOverlap)
	}
	if len(gotOverlap) != 1 || !areas[0].In(gotOverlap[0]) {
		t.Fatalf("overlap grow %v did not include full backdrop area %v", gotOverlap, areas[0])
	}
}
