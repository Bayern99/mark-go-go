//go:build !linux

package portrait_test

import (
	"runtime"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait/hanfonts"
)

func TestRegisterFontsSkipsTheHanFamilyOutsideLinux(t *testing.T) {
	if registeredFamilies()[hanfonts.Family] {
		t.Fatalf("%s build registers the bundled Han family %q, which only Linux packages carry", runtime.GOOS, hanfonts.Family)
	}
}
