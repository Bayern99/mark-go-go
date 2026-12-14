package portrait_test

import (
	"reflect"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
)

func TestFocusRingInnerEdgeMeetsNonTextContrast(t *testing.T) {
	eachLook(t, func(t *testing.T, tok *portrait.Tokens) {
		ring := tok.Rings.Field[0]
		if ring.Spread != 1 || ring.Color != tok.Colors.Accent {
			t.Fatalf("inner focus ring = %+v, want the one-point Accent edge", ring)
		}
		contrast := wcagContrast(wcagColor(ring.Color), wcagColor(tok.Colors.Paper))
		if contrast < 3 {
			t.Errorf("%s/%s focus contrast %.3f, want >= 3", tok.Space.Name, appearanceName(tok.Dark), contrast)
		}
	})
}

func TestRingsMatchTheirBaseline(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	for _, tc := range []struct {
		name string
		got  portrait.Shadows
		want portrait.Shadows
	}{
		{
			name: "field",
			got:  tok.Rings.Field,
			want: portrait.Shadows{
				{Inset: false, X: 0, Y: 0, Blur: 0, Spread: 1, Color: s.Hex("#2E5D8C")},
				{Inset: false, X: 0, Y: 0, Blur: 0, Spread: 3, Color: s.Hex("#2E5D8C").Alpha(0.28)},
			},
		},
		{
			name: "editing",
			got:  tok.Rings.Editing,
			want: portrait.Shadows{
				{Inset: false, X: 0, Y: 0, Blur: 0, Spread: 1, Color: s.Hex("#2E5D8C")},
				{Inset: false, X: 0, Y: 0, Blur: 0, Spread: 3, Color: s.Hex("#2E5D8C").Alpha(0.28)},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !reflect.DeepEqual(tc.got, tc.want) {
				t.Errorf("Rings.%s = %+v, want %+v", tc.name, tc.got, tc.want)
			}
		})
	}
}
