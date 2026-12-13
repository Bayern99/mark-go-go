package nativeui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/export/pdf"
	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
)

func TestMarkdownPDFExportRendersPrintsAndWritesPDF(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Guide.md")
	w := pluginWindow(map[string]string{KeepDarkPDFPreference: "on", PaperSizePreference: "letter"})
	w.shell.dark = true
	w.snapshot = workspace.WorkspaceSnapshot{ActiveID: "doc", Documents: []workspace.DocumentInfo{{ID: "doc", Name: "Guide.md", Path: path}}}
	w.documents = map[string]*openDocument{"doc": {source: nativeeditor.New("# Guide\n\nHello PDF.")}}

	previousSupport := supportsPDFBackground
	previousPrint := PrintPDF
	previousDialog := saveExportDialog
	t.Cleanup(func() {
		supportsPDFBackground = previousSupport
		PrintPDF = previousPrint
		saveExportDialog = previousDialog
	})
	supportsPDFBackground = func() bool { return true }
	var printedHTML string
	var printedOpts pdf.Options
	PrintPDF = func(_ context.Context, html []byte, opts pdf.Options) ([]byte, error) {
		printedHTML, printedOpts = string(html), opts
		return []byte("%PDF-1.7\nfake"), nil
	}
	target := filepath.Join(dir, "Chosen")
	saveExportDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		if opts.DefaultPath != filepath.Join(dir, "Guide.pdf") || len(opts.Filters) != 1 || opts.Filters[0].Name != "PDF Document" || len(opts.Filters[0].Extensions) != 1 || opts.Filters[0].Extensions[0] != "pdf" {
			t.Errorf("save options = %+v", opts)
		}
		return target, nil
	}
	waitForFeedbackEvent(t, w.exportMarkdown("markdown-pdf", false), "Markdown PDF export did not finish")
	if toast := exportToast(t, w); toast.ID != "export" || !strings.Contains(toast.Title, "Chosen.pdf") {
		t.Fatalf("export toast = %+v", toast)
	}
	if !strings.Contains(printedHTML, "<html") || !strings.Contains(printedHTML, "Hello PDF.") || strings.Contains(printedHTML, "requestAnimationFrame") {
		t.Fatalf("printed HTML = %s", printedHTML)
	}
	if printedOpts.Paper != pdf.PaperLetter || !printedOpts.Background {
		t.Fatalf("printed options = %+v", printedOpts)
	}
	data, err := os.ReadFile(target + ".pdf")
	if err != nil || string(data) != "%PDF-1.7\nfake" {
		t.Fatalf("saved PDF = %q, %v", data, err)
	}
}

func TestMarkdownPDFCancelDialogBeforePrinting(t *testing.T) {
	w := pluginWindow(map[string]string{})
	w.snapshot = workspace.WorkspaceSnapshot{ActiveID: "doc", Documents: []workspace.DocumentInfo{{ID: "doc", Name: "Guide.md", Path: filepath.Join(t.TempDir(), "Guide.md")}}}
	w.documents = map[string]*openDocument{"doc": {source: nativeeditor.New("# Guide")}}

	previousPrint := PrintPDF
	previousDialog := saveExportDialog
	t.Cleanup(func() {
		PrintPDF = previousPrint
		saveExportDialog = previousDialog
	})
	printed := false
	PrintPDF = func(context.Context, []byte, pdf.Options) ([]byte, error) {
		printed = true
		return nil, nil
	}
	dialogOpened := false
	saveExportDialog = func(mygo.SaveDialogOptions) (string, error) {
		dialogOpened = true
		return "", mygo.ErrCanceled
	}
	waitForFeedbackEvent(t, w.exportMarkdown("markdown-pdf", false), "canceling the save dialog did not finish the export")
	if !dialogOpened {
		t.Fatal("save dialog was not invoked")
	}
	if printed {
		t.Fatal("canceling the save dialog still started PDF printing")
	}
}
