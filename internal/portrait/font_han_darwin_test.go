//go:build darwin

package portrait_test

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
)

const wantFontHan = "PingFang SC, IBM Plex Sans SC, Microsoft YaHei UI"

func TestFontStacksPutPingFangFirstOnMacOS(t *testing.T) {
	if !strings.HasPrefix(portrait.FontHan, "PingFang SC, ") || portrait.FontHan != wantFontHan {
		t.Fatalf("FontHan = %q, want PingFang SC first: %q", portrait.FontHan, wantFontHan)
	}
	for _, tc := range []struct{ name, got, prefix string }{
		{"FontSans", portrait.FontSans, "Inter, "},
		{"FontDisplay", portrait.FontDisplay, "Inter Display, Inter, "},
		{"FontMono", portrait.FontMono, "IBM Plex Mono, "},
	} {
		if tc.got != tc.prefix+wantFontHan {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.prefix+wantFontHan)
		}
	}
}

func TestMacOSSansStackDrawsHanInPingFang(t *testing.T) {
	got, gotInk := glyphInk(t, portrait.FontSans, "写")
	want, wantInk := glyphInk(t, "PingFang SC", "写")
	if got.Empty() || want.Empty() || got != want || gotInk < wantInk*9/10 || gotInk > wantInk*11/10 {
		t.Fatalf("写 in FontSans has ink box %v (%d), want PingFang SC %v (%d)", got, gotInk, want, wantInk)
	}
}
