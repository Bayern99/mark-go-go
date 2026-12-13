package nativeui

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

var DiagnosticsReport func() string

func copyDiagnostics() {
	if DiagnosticsReport == nil {
		return
	}
	text := DiagnosticsReport()
	if strings.TrimSpace(text) == "" {
		return
	}
	c := ui.Current()
	c.WriteClipboard(text)
	portrait.Notify(portrait.ToastSpec{ID: "settings-copy-diagnostics", Tone: portrait.TokensOf(c).Tones.Success, Title: "Copied diagnostics"})
}
