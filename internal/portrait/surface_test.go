package portrait

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
)

type transitionMaterial struct{ name string }

func (*transitionMaterial) PaintMaterial(*ui.Painter, ui.Rect, [4]float32) {}

func TestSurfaceMixPreservesMaterialsAtEndpointsAndChoosesBetweenThem(t *testing.T) {
	fromMaterial := &transitionMaterial{name: "from"}
	toMaterial := &transitionMaterial{name: "to"}
	from := Surface{
		From: ui.Hex("#102030"), To: ui.Hex("#203040"),
		Shadows: Shadows{out(0, 1, 2, 0, black(0.1))}, material: fromMaterial,
	}
	to := Surface{
		From: ui.Hex("#8090A0"), To: ui.Hex("#90A0B0"),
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

func TestActionReliefOnlyAddsTopHighlightToPrimaryButtons(t *testing.T) {
	base := feedback{
		rest: flat(ui.Hex("#FFFFFF")), hover: flat(ui.Hex("#F5F5F5")), press: flat(ui.Hex("#E5E5E5")),
		ink: ui.Hex("#1D1B1C"), hoverInk: ui.Hex("#1D1B1C"), sink: 0.98,
	}
	secondary := actionRelief(base, false, false)
	for name, surface := range map[string]Surface{"rest": secondary.rest, "hover": secondary.hover, "press": secondary.press} {
		if len(surface.Shadows) != 2 {
			t.Fatalf("secondary %s has %d relief layers, want bottom edge and drop shadow only", name, len(surface.Shadows))
		}
		if !surface.Shadows[0].Inset || surface.Shadows[0].Y >= 0 || surface.Shadows[1].Inset {
			t.Errorf("secondary %s relief = %+v, want bottom edge and drop shadow", name, surface.Shadows)
		}
	}
	primary := actionRelief(base, true, false)
	for name, surface := range map[string]Surface{"rest": primary.rest, "hover": primary.hover, "press": primary.press} {
		if len(surface.Shadows) != 3 || !surface.Shadows[1].Inset || surface.Shadows[1].Y != 1 {
			t.Errorf("primary %s relief = %+v, want its top highlight retained", name, surface.Shadows)
		}
	}
}

func TestPromotedMaterialsUseTheExpectedBacking(t *testing.T) {
	t.Cleanup(func() { Use(DefaultSpace, false) })
	for _, dark := range []bool{false, true} {
		Use(DefaultSpace, dark)
		for name, material := range map[string]Glass{"Glass": Materials.Glass, "GlassOverlay": Materials.GlassOverlay} {
			if !material.optical || material.Blur != 0 {
				t.Errorf("%s dark=%v is not backed only by the Regular optical shader", name, dark)
			}
		}
		capsule, ok := Materials.PaperCapsule.material.(Glass)
		if !ok {
			t.Fatalf("PaperCapsule dark=%v has material %T, want Portrait Glass", dark, Materials.PaperCapsule.material)
		}
		if dark {
			if !capsule.optical || capsule.Tint != Colors.Paper.Alpha(0.15) {
				t.Errorf("dark PaperCapsule = %+v, want Regular optical glass tinted Paper 0.15", capsule)
			}
		} else if capsule.optical || capsule.Blur != 20 || capsule.Tint != white(0.94) {
			t.Errorf("light PaperCapsule = %+v, want Blur 20 with a 0.94 white tint", capsule)
		}
		if capsule.Fallback != Colors.Paper {
			t.Errorf("PaperCapsule dark=%v fallback = %+v, want Paper %+v", dark, capsule.Fallback, Colors.Paper)
		}
	}
}
