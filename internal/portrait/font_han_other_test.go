//go:build !darwin

package portrait_test

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
)

const wantFontHan = "IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI"

func TestFontStacksPutTheBundledHanFamilyFirst(t *testing.T) {
	han := strings.Split(portrait.FontHan, ", ")
	if !strings.HasPrefix(portrait.FontHan, "IBM Plex Sans SC, ") || portrait.FontHan != wantFontHan {
		t.Fatalf("FontHan = %q, want IBM Plex Sans SC first: %q", portrait.FontHan, wantFontHan)
	}
	if len(han) != 3 || han[0] != "IBM Plex Sans SC" || han[1] != "PingFang SC" || han[2] != "Microsoft YaHei UI" {
		t.Fatalf("Han order = %q, want IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI", portrait.FontHan)
	}
	for _, tc := range []struct{ name, got, want string }{
		{"FontSans", portrait.FontSans, "Inter, " + wantFontHan},
		{"FontDisplay", portrait.FontDisplay, "Inter Display, Inter, " + wantFontHan},
		{"FontMono", portrait.FontMono, "IBM Plex Mono, " + wantFontHan},
	} {
		if !strings.HasSuffix(tc.got, portrait.FontHan) || tc.got != tc.want {
			t.Errorf("%s = %q, want %q ending with %q", tc.name, tc.got, tc.want, portrait.FontHan)
		}
	}
}
