package portrait

import (
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type transitionMaterial struct{ name string }

func (*transitionMaterial) PaintMaterial(*ui.Painter, ui.Rect, [4]float32) {}

func TestSurfaceMixPreservesMaterialsAtEndpointsAndChoosesBetweenThem(t *testing.T) {
	fromMaterial := &transitionMaterial{name: "from"}
	toMaterial := &transitionMaterial{name: "to"}
	from := Surface{
		From: s.Hex("#102030"), To: s.Hex("#203040"),
		Shadows: Shadows{out(0, 1, 2, 0, black(0.1))}, material: fromMaterial,
	}
	to := Surface{
		From: s.Hex("#8090A0"), To: s.Hex("#90A0B0"),
		Shadows: Shadows{out(0, 3, 6, -1, black(0.4))}, material: toMaterial,
	}
	for _, amount := range []float32{-1, 0} {
		if got := from.Mix(to, amount); !reflect.DeepEqual(got, from) {
			t.Errorf("Mix(%v) = %+v, want the exact start surface", amount, got)
		}
	}
	for _, amount := range []float32{1, 2} {
		if got := from.Mix(to, amount); !reflect.DeepEqual(got, to) {
			t.Errorf("Mix(%v) = %+v, want the exact end surface", amount, got)
		}
	}
	for _, test := range []struct {
		amount   float32
		material ui.Material
	}{{0.01, fromMaterial}, {0.49, fromMaterial}, {0.5, toMaterial}, {0.99, toMaterial}} {
		got := from.Mix(to, test.amount)
		if got.material != test.material {
			t.Errorf("Mix(%v) material = %v, want %v", test.amount, got.material, test.material)
		}
		if got.From != mix(from.From, to.From, test.amount) || got.To != mix(from.To, to.To, test.amount) {
			t.Errorf("Mix(%v) did not interpolate its fills", test.amount)
		}
		if !reflect.DeepEqual(got.Shadows, from.Shadows.Mix(to.Shadows, test.amount)) {
			t.Errorf("Mix(%v) did not interpolate its shadows", test.amount)
		}
	}
}

func TestActionReliefConsolidatesToThreeLayers(t *testing.T) {
	base := feedback{
		rest:  flat(s.Hex("#FFFFFF"), in(0, 1, 0, 0, white(0.9)), in(0, 0, 0, 0.5, black(0.1)), out(0, 1, 2, 0, black(0.05)), out(0, 2, 6, -2, black(0.04))),
		hover: flat(s.Hex("#F5F5F5"), in(0, 1, 0, 0, white(0.9)), in(0, 0, 0, 0.5, black(0.1)), out(0, 1, 2, 0, black(0.05)), out(0, 2, 6, -2, black(0.04))),
		press: flat(s.Hex("#E5E5E5"), in(0, 1, 0, 0, white(0.9)), in(0, 0, 0, 0.5, black(0.1)), out(0, 1, 2, 0, black(0.05)), out(0, 2, 6, -2, black(0.04))),
		ink:   s.Hex("#1D1B1C"), hoverInk: s.Hex("#1D1B1C"), sink: 0.98,
	}
	for _, tc := range []struct {
		name    string
		primary bool
	}{{"secondary", false}, {"primary", true}} {
		for _, dark := range []bool{false, true} {
			got := actionRelief(base, tc.primary, dark)
			for state, surface := range map[string]Surface{"rest": got.rest, "hover": got.hover, "press": got.press} {
				if len(surface.Shadows) != 3 {
					t.Fatalf("%s dark=%v %s has %d shadow layers, want 3", tc.name, dark, state, len(surface.Shadows))
				}
				if !surface.Shadows[0].Inset || surface.Shadows[0].Y != 1 ||
					!surface.Shadows[1].Inset || surface.Shadows[1].Y >= 0 ||
					surface.Shadows[2].Inset {
					t.Errorf("%s dark=%v %s relief = %+v, want top highlight, bottom bevel lip, and drop shadow", tc.name, dark, state, surface.Shadows)
				}
			}
		}
	}
}

func TestPromotedMaterialsUseTheExpectedBacking(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tok := Resolve(DefaultSpace, dark)
		for name, material := range map[string]Glass{"Glass": tok.Materials.Glass, "GlassOverlay": tok.Materials.GlassOverlay} {
			if !material.optical || material.Blur != 0 {
				t.Errorf("%s dark=%v is not backed only by the Regular optical shader", name, dark)
			}
		}
		if tok.Materials.PaperCapsule.material != nil {
			t.Errorf("PaperCapsule dark=%v has offscreen material %T, want solid surface", dark, tok.Materials.PaperCapsule.material)
		}
	}
}
