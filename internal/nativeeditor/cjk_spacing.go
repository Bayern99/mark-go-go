package nativeeditor

import (
	"runtime"

	"github.com/Bayern99/mark-go-go/internal/portrait"
)

var previewCJKSpacing bool

func previewCJKSpacingDIPs(size float32) float32 {
	if !previewCJKSpacing || runtime.GOOS != "darwin" {
		return 0
	}
	return portrait.CJKLatinSpacingEm * size
}
