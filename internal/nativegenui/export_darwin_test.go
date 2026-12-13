package nativegenui

import (
	"context"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/export/pdf"
	"github.com/Bayern99/mark-go-go/internal/macos"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

func TestV3PDFExportUsesSnapshotAndPDFOptions(t *testing.T) {
	surface := exportStatementView(t, `$text = "snapshot before"`, `root = Text($text)`)
	view := &documentView{}
	view.reading.Load(surface)
	win := &nativeui.Window{}
	win.SetPreference("mgo.appearance", "Dark")
	win.SetPreference(nativeui.KeepDarkPDFPreference, "on")
	win.SetPreference(nativeui.PaperSizePreference, "letter")
	panel := &panel{win: win}
	saved := captureGenUISavePDF(t)
	previousPrint := nativeui.PrintPDF
	t.Cleanup(func() { nativeui.PrintPDF = previousPrint })
	nativeui.PrintPDF = func(_ context.Context, html []byte, opts pdf.Options) ([]byte, error) {
		text := string(html)
		if !strings.Contains(text, "snapshot before") || strings.Contains(text, "changed after snapshot") {
			t.Errorf("PDF did not print the captured snapshot: %s", text)
		}
		if opts.Paper != pdf.PaperLetter || opts.Background != macos.SupportsPDFBackground() {
			t.Errorf("PDF options = %+v", opts)
		}
		return []byte("%PDF-genui"), nil
	}
	panel.exportPDF(view, workspace.DocumentInfo{Name: "Guide.md", Path: "guide.md"}, false)
	surface.Session.Set("$text", "changed after snapshot")
	result := waitGenUISave(t, saved)
	if string(result.Data) != "%PDF-genui" {
		t.Fatalf("saved PDF result = %q", result.Data)
	}
}

func TestGenUIPDFExportFailureShowsAlertWithFullError(t *testing.T) {
	assertGenUIExportFailureShowsAlert(t, (*panel).exportPDF)
}
