package nativeui

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

var DiagnosticsReport func() string

func copyDiagnostics(c *ui.Context) {
	if DiagnosticsReport == nil {
		return
	}
	text := DiagnosticsReport()
	if strings.TrimSpace(text) == "" {
		return
	}
	c.WriteClipboard(text)
	portrait.Notify(c, portrait.ToastSpec{ID: "settings-copy-diagnostics", Tone: portrait.Tones.Success, Title: "Copied diagnostics"})
}
