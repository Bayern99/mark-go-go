package rope

import (
	"strings"
	"testing"
)

func TestTextLineOfMatchesPrefix(t *testing.T) {
	cases := []string{
		"",
		"single",
		"\n",
		"\n\n\n",
		"alpha\nbeta\ngamma",
		"你好\n世界\n😀🎉\nend",
		strings.Repeat("line 0123456789 世界 😀\n", 400),
	}
	for _, s := range cases {
		txt := New(s)
		for _, off := range []int{-5, -1, 0, 1, txt.Len() / 3, txt.Len() / 2, txt.Len() - 1, txt.Len(), txt.Len() + 5} {
			got := txt.LineOf(off)
			want := Prefix(txt.Root(), off).Lines
			if got != want {
				t.Fatalf("len=%d off=%d: LineOf=%d want=%d", txt.Len(), off, got, want)
			}
		}
		if txt.Len() <= 64 {
			for off := 0; off <= txt.Len(); off++ {
				got := txt.LineOf(off)
				want := Prefix(txt.Root(), off).Lines
				if got != want {
					t.Fatalf("len=%d off=%d: LineOf=%d want=%d", txt.Len(), off, got, want)
				}
			}
		}
	}
}
