package portrait

import "testing"

func TestLegacySpaceAssignmentStaysOnTheFrozenEightSlots(t *testing.T) {
	wantSlots := [...]string{"FiveElements", "MetalWater", "WoodFire", "Earth", "Metal", "Wood", "Water", "Fire"}
	if len(legacySpaceSlots) != 8 {
		t.Fatalf("automatic assignment pool has %d slots, want 8", len(legacySpaceSlots))
	}
	for i, want := range wantSlots {
		if legacySpaceSlots[i] != want {
			t.Errorf("legacySpaceSlots[%d] = %q, want %q", i, legacySpaceSlots[i], want)
		}
	}
	for _, tc := range []struct {
		root, want string
	}{
		{root: "/Users/ada/Books", want: "FiveElements"},
		{root: "/Users/ada/Journal", want: "MetalWater"},
		{root: "/Users/ada/Manuscript", want: "WoodFire"},
		{root: "/Users/ada/Field Notes", want: "WuEarth"},
		{root: "/Users/ada/Studio", want: "GengMetal"},
		{root: "/Users/ada/Atlas", want: "JiaWood"},
		{root: "/Users/ada/Handbook", want: "RenWater"},
		{root: "/Users/ada/Ledger", want: "BingFire"},
		{root: "", want: "FiveElements"},
	} {
		t.Run(tc.root, func(t *testing.T) {
			if got := SpaceFor(tc.root); got.Name != tc.want {
				t.Errorf("SpaceFor(%q) = %q, want %q", tc.root, got.Name, tc.want)
			}
		})
	}
}

func TestLegacyAliasesResolveIntoTheClosedSet(t *testing.T) {
	if len(legacySpaceAliases) != 5 {
		t.Fatalf("legacy alias count = %d, want 5", len(legacySpaceAliases))
	}
	for alias, canonical := range map[string]string{
		"Wood": "JiaWood", "Fire": "BingFire", "Earth": "WuEarth", "Metal": "GengMetal", "Water": "RenWater",
	} {
		got, ok := SpaceNamed(alias)
		if !ok || got.Name != canonical {
			t.Errorf("SpaceNamed(%q) = %q, %v, want %q", alias, got.Name, ok, canonical)
		}
		found := false
		for _, space := range Spaces {
			if space == got {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("SpaceNamed(%q) returned a Space outside the closed set", alias)
		}
	}
}

func TestResolveSpacePrefersSavedNamesIncludingForAnEmptyRoot(t *testing.T) {
	if got := ResolveSpace("", "RenWater"); got.Name != "RenWater" {
		t.Errorf("empty-root saved Space = %q, want RenWater", got.Name)
	}
	if got := ResolveSpace("/Users/ada/Field Notes", "Water"); got.Name != "RenWater" {
		t.Errorf("saved Water over the earth slot = %q, want RenWater", got.Name)
	}
	if got := ResolveSpace("", "Nowhere"); got != DefaultSpace {
		t.Errorf("unknown empty-root Space = %q, want %q", got.Name, DefaultSpace.Name)
	}
	if got := ResolveSpace("/Users/ada/Field Notes", "Nowhere"); got.Name != "WuEarth" {
		t.Errorf("unknown saved Space = %q, want the frozen root assignment WuEarth", got.Name)
	}
}
