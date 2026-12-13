//go:build !darwin

package nativegenui

import (
	"context"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/export/pdf"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

func TestGenUIPDFExportReportsAnUnavailableFormat(t *testing.T) {
	view := &documentView{}
	view.reading.Load(exportStatementView(t, `root = Text("Guide")`))
	window := &nativeui.Window{}
	previousNotify, previousChoose, previousPrint := genUINotify, genUIChoosePath, nativeui.PrintPDF
	t.Cleanup(func() {
		genUINotify, genUIChoosePath, nativeui.PrintPDF = previousNotify, previousChoose, previousPrint
	})
	var notice portrait.ToastSpec
	genUINotify = func(_ *nativeui.Window, spec portrait.ToastSpec) { notice = spec }
	genUIChoosePath = func(*nativeui.Window, string, string) (string, error) {
		t.Error("unavailable PDF export asked for a destination")
		return "", nil
	}
	nativeui.PrintPDF = func(context.Context, []byte, pdf.Options) ([]byte, error) {
		t.Error("unavailable PDF export invoked the printer")
		return nil, nil
	}

	(&panel{win: window}).exportPDF(view, workspace.DocumentInfo{Path: "guide.md"}, false)
	if notice.Tone != portrait.Resolve(portrait.DefaultSpace, false).Tones.Warning || notice.Title != "Built-in PDF export is currently available on macOS." {
		t.Fatalf("unavailable format notice = %+v", notice)
	}
}
