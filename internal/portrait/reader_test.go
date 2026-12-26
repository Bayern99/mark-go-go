package portrait_test

import (
	"math"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
)

func TestReaderTypography(t *testing.T) {
	for _, invalid := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		if portrait.ReaderFor(invalid) != portrait.ReaderFor(16) {
			t.Errorf("invalid %v did not use default typography", invalid)
		}
	}
	for _, size := range []float32{15, 16, 18, 22} {
		f := portrait.ReaderFor(size)
		scale := size / 16
		title := portrait.Type.Title
		styled := f.Style(title)
		if styled.Size != title.Size*scale || styled.Leading != title.Leading*scale || styled.Tracking != title.Tracking*scale || styled.Family != title.Family {
			t.Errorf("%v pt title style %+v", size, styled)
		}
		for name, base := range map[string]float32{"xs": 12, "sm": 14, "md": 16, "lg": 18} {
			if got, _ := f.Text(name, false, false); got != base*scale {
				t.Errorf("%v pt %s size %v, want %v", size, name, got, base*scale)
			}
		}
		if points, line := f.Text("md", true, false); points != 15*scale || line != float32(22)/15 {
			t.Errorf("%v pt compact %v/%v", size, points, line)
		}
		if points, line := f.Text("lg", false, true); points != 13*scale || line != float32(18)/13 {
			t.Errorf("%v pt subtitle %v/%v", size, points, line)
		}
		if points, line, tracking := f.Title("3xl", true); points != 25*scale || line != 1.2 || tracking != float32(-0.8)*scale {
			t.Errorf("%v pt compact title %v/%v/%v", size, points, line, tracking)
		}
		if f.BadgeHeight != 26*scale || f.SubtitleHeight != 18*scale || f.Field != 14*scale {
			t.Errorf("%v pt badge dimensions %+v", size, f)
		}
	}
}
