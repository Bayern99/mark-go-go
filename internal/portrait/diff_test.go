package portrait_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
)

func TestDiffTokensMatchTheirLockedValues(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	d := tok.Diff
	for _, tc := range []struct {
		name          string
		got           portrait.TypeStyle
		size, leading float32
		family        string
	}{
		{"range", d.Range, 12, 12 * 1.3, portrait.FontMono},
		{"lines", d.Lines, 12, 12 * 1.45, portrait.FontMono},
		{"conflict", d.Conflict, 12, 16, portrait.FontSans},
	} {
		if tc.got.Size != tc.size || !near(tc.got.Leading, tc.leading) || tc.got.Family != tc.family || tc.got.Tracking != 0 {
			t.Errorf("%s = %+v, want %v/%v in %q", tc.name, tc.got, tc.size, tc.leading, tc.family)
		}
	}
	if !sameColor(d.Delete, s.RGBA(171, 55, 47, 0.10)) {
		t.Errorf("delete %+v", d.Delete)
	}
	if !sameColor(d.Insert, tok.Colors.Success.Alpha(0.12)) {
		t.Errorf("insert %+v", d.Insert)
	}
	if !near(d.NumberWidth, 21.6) || !near(d.SigilWidth, 10.8) {
		t.Errorf("columns %v %v, want 21.6 10.8", d.NumberWidth, d.SigilWidth)
	}
}
