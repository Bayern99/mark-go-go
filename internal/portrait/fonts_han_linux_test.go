//go:build linux

package portrait_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait/hanfonts"
)

func TestRegisterFontsBundlesTheHanFamilyOnLinux(t *testing.T) {
	if !registeredFamilies()[hanfonts.Family] {
		t.Fatalf("Linux build does not register the bundled Han family %q", hanfonts.Family)
	}
}
