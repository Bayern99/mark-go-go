package nativeui

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/export"
	"github.com/Bayern99/mark-go-go/internal/export/pandoc"
	"github.com/Bayern99/mark-go-go/internal/export/pdf"
	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func exportToast(t *testing.T, w *Window) portrait.ToastSpec {
	t.Helper()
	w.showNotices()
	if len(w.toasts) != 1 {
		t.Fatalf("export reported %d results, want one", len(w.toasts))
	}
	return w.toasts[0]
}

func TestReaderNotesPreferenceDefaultsOffAndSynchronizes(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { delete(preferenceStores, dir) })
	first := newTestWindow()
	first.preferences = preferencesFor(dir)
	second := newTestWindow()
	second.preferences = preferencesFor(dir)
	if first.IncludeReaderNotes() || second.IncludeReaderNotes() {
		t.Fatal("Reader Notes default to enabled")
	}
	previous := AfterReaderNotesChange
	previousExport := AfterExportPreferenceChange
	t.Cleanup(func() {
		AfterReaderNotesChange = previous
		AfterExportPreferenceChange = previousExport
	})
	changes := 0
	exportChanges := 0
	AfterReaderNotesChange = func(bool) { changes++ }
	AfterExportPreferenceChange = func() { exportChanges++ }
	first.SetPreference(ReaderNotesPreference, "on")
	if !second.IncludeReaderNotes() || changes != 1 || exportChanges != 1 {
		t.Fatalf("shared preference = %v, changes = %d, export changes = %d", second.IncludeReaderNotes(), changes, exportChanges)
	}
	data, err := os.ReadFile(filepath.Join(dir, "portrait.json"))
	if err != nil || !strings.Contains(string(data), `"mgo.export.readerNotes":"on"`) {
		t.Fatalf("portrait.json = %s, %v", data, err)
	}
	second.SetPreference(ReaderNotesPreference, "off")
	if first.IncludeReaderNotes() || changes != 2 || exportChanges != 2 {
		t.Fatalf("disabled preference = %v, changes = %d, export changes = %d", first.IncludeReaderNotes(), changes, exportChanges)
	}
	first.SetPreference(KeepDarkPDFPreference, "on")
	if !second.KeepDarkPDFEnabled() || !ProfileKeepDarkPDFEnabled(dir) || exportChanges != 3 {
		t.Fatalf("Keep Dark preference = %v, profile = %v, export changes = %d", second.KeepDarkPDFEnabled(), ProfileKeepDarkPDFEnabled(dir), exportChanges)
	}
	first.ResetPreferences(KeepDarkPDFPreference)
	if second.KeepDarkPDFEnabled() || exportChanges != 4 {
		t.Fatalf("Keep Dark reset = %v, export changes = %d", second.KeepDarkPDFEnabled(), exportChanges)
	}
}

func TestPandocPathPreferenceTriggersAsyncProbeAndMenuRefresh(t *testing.T) {
	w := pluginWindow(map[string]string{})
	w.preferences.windows[w] = true
	previousProbe := ProbePandoc
	previousChange := AfterExportPreferenceChange
	t.Cleanup(func() {
		ProbePandoc = previousProbe
		AfterExportPreferenceChange = previousChange
	})
	ProbePandoc = func(_ context.Context, path string, _ ...[]string) pandoc.Status {
		return pandoc.Status{Available: true, Path: path, Version: "3.13"}
	}
	refreshed := make(chan struct{}, 2)
	AfterExportPreferenceChange = func() { refreshed <- struct{}{} }
	w.SetPreference(PandocPathPreference, "/custom/pandoc")
	for i := 0; i < 2; i++ {
		select {
		case <-refreshed:
		case <-time.After(5 * time.Second):
			t.Fatal("Pandoc preference did not refresh the menu and probe")
		}
	}
	status := ProfilePandocStatus("")
	if !status.Available || status.Path != "/custom/pandoc" || status.Version != "3.13" {
		t.Fatalf("cached Pandoc status = %+v", status)
	}
}

func TestExportOptionsCapturePortraitAndDocument(t *testing.T) {
	w := pluginWindow(map[string]string{ReaderNotesPreference: "on", spacePreference: "Water"})
	w.shell.dark = true
	w.snapshot = workspace.WorkspaceSnapshot{ActiveID: "doc", Documents: []workspace.DocumentInfo{{ID: "doc", Name: "Guide.md", Path: filepath.Join("docs", "Guide.md")}}}
	options := w.ExportOptions("Guide")
	if options.SpaceName != "RenWater" || !options.Dark || !options.PrintLight || !options.IncludeNotes || options.BaseDir != "docs" || options.Title != "Guide" {
		t.Fatalf("options = %+v", options)
	}
	for _, tc := range []struct{ ext, want string }{{".html", filepath.Join("docs", "Guide.html")}, {".pdf", filepath.Join("docs", "Guide.pdf")}} {
		if got := exportPath(filepath.Join("docs", "Guide.md"), "Guide.md", tc.ext); got != tc.want {
			t.Fatalf("exportPath(%q) = %q, want %q", tc.ext, got, tc.want)
		}
	}
}

func TestSavedWaterAliasOverridesTheEarthSlotForUIAndExport(t *testing.T) {
	root := "/Users/ada/Field Notes"
	w := pluginWindow(map[string]string{spacePreference + root: "Water"})
	w.snapshot = workspace.WorkspaceSnapshot{Kind: "folder", Root: root}
	model := Model{Workspace: w.snapshot, Spaces: map[string]string{root: "Water"}}
	if got := spaceOf(model).Name; got != "RenWater" {
		t.Fatalf("UI Space = %q, want RenWater", got)
	}
	if got := w.ExportOptions("Guide").SpaceName; got != "RenWater" {
		t.Fatalf("export Space = %q, want RenWater", got)
	}
}

func TestExportPDFOptions(t *testing.T) {
	previous := supportsPDFBackground
	t.Cleanup(func() { supportsPDFBackground = previous })
	for _, tc := range []struct {
		name                      string
		dark, keep, support       bool
		wantLight, wantBackground bool
	}{
		{name: "light appearance", keep: true, support: true, wantLight: true},
		{name: "dark defaults to light paper", dark: true, support: true, wantLight: true},
		{name: "dark preference preserves dark", dark: true, keep: true, support: true, wantBackground: true},
		{name: "old macOS forces light paper", dark: true, keep: true, wantLight: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			supportsPDFBackground = func() bool { return tc.support }
			value := "off"
			if tc.keep {
				value = "on"
			}
			w := pluginWindow(map[string]string{KeepDarkPDFPreference: value, PaperSizePreference: "letter"})
			w.shell.dark = tc.dark
			exportOpts, pdfOpts := w.ExportPDFOptions("Guide")
			if exportOpts.Dark != tc.dark || exportOpts.PrintLight != tc.wantLight || !exportOpts.OfflineImages || pdfOpts.Background != tc.wantBackground || pdfOpts.Paper != pdf.PaperLetter {
				t.Fatalf("export = %+v, PDF = %+v", exportOpts, pdfOpts)
			}
		})
	}
	if PaperSize("") != pdf.PaperA4 || PaperSize("a4") != pdf.PaperA4 || PaperSize("letter") != pdf.PaperLetter || PaperSize("invalid") != pdf.PaperA4 {
		t.Fatal("paper size preference did not map to A4 or Letter")
	}
}

func TestExportSettingsPaperSizeAndReset(t *testing.T) {
	shell := NewShell()
	model := Model{Preferences: map[string]string{}}
	state := NewShellState(model)
	shell.state = state
	var reset []string
	actions := Actions{
		SetPreference: func(key, value string) {
			model.Preferences[key] = value
			state.Preferences.Set(maps.Clone(model.Preferences))
		},
		ResetPreferences: func(keys ...string) {
			reset = append(reset, keys...)
			for _, key := range keys {
				delete(model.Preferences, key)
			}
			state.Preferences.Set(maps.Clone(model.Preferences))
		},
	}
	page := settingsPageByID(shell.nativeSettingsPages(actions, Slots{}), "export")
	if page.ID != "export" || page.Section != "Workspace" || page.Label != "Export" || page.Order != 220 || page.Draw == nil || page.Reset == nil || page.Dirty == nil {
		t.Fatalf("Export settings page = %+v", page)
	}
	querySig := ui.NewSignal("")
	app := ui.NewTester(func() {
		ui.Dynamic(func() {
			page.Draw(SettingsQuery{Text: querySig.Get(), state: &settingsSearchState{}})
		})
	}, 640, 400)
	app.Frame()
	if !app.HasText("PDF") || !app.HasText("Paper size") {
		t.Fatalf("Export settings = %v", app.Texts())
	}
	if err := app.Click("US Letter"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if model.Preferences[PaperSizePreference] != "letter" || !page.Dirty() {
		t.Fatalf("paper preference = %v, dirty = %v", model.Preferences, page.Dirty())
	}
	page.Reset()
	if len(reset) != 2 || reset[0] != PaperSizePreference || reset[1] != PandocPathPreference || page.Dirty() {
		t.Fatalf("reset = %v, preferences = %v", reset, model.Preferences)
	}
	querySig.Set("paper")
	app.Frame()
	if !app.HasText("Paper size") {
		t.Fatal("Settings search did not find Paper size")
	}
	querySig.Set("unrelated")
	app.Frame()
	if app.HasText("Paper size") {
		t.Fatal("unrelated Settings search left Paper size visible")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPandocExportUnavailableShowsPortraitDialogWithoutSavePanel(t *testing.T) {
	w := pluginWindow(map[string]string{})
	w.snapshot = workspace.WorkspaceSnapshot{ActiveID: "doc", Documents: []workspace.DocumentInfo{{ID: "doc", Name: "Guide.md", Path: filepath.Join(t.TempDir(), "Guide.md")}}}
	w.documents = map[string]*openDocument{"doc": {source: nativeeditor.New("# Guide")}}
	previousProbe := ProbePandoc
	previousDialog := saveExportDialog
	t.Cleanup(func() {
		ProbePandoc = previousProbe
		saveExportDialog = previousDialog
	})
	ProbePandoc = func(context.Context, string, ...[]string) pandoc.Status {
		return pandoc.Status{Error: "Pandoc was not found", InstallHint: pandoc.InstallCommand}
	}
	saveCalled := make(chan struct{}, 1)
	saveExportDialog = func(mygo.SaveDialogOptions) (string, error) {
		saveCalled <- struct{}{}
		return "", nil
	}
	waitForFeedbackEvent(t, w.exportMarkdown("markdown-docx", false), "Pandoc export did not finish")
	w.runOnDraw()
	if d := w.activeDialog(); d == nil || d.kind != dialogPandoc || !strings.Contains(d.body, "Pandoc was not found") {
		t.Fatalf("dialog = %+v", d)
	}
	select {
	case <-saveCalled:
		t.Fatal("save panel opened before Pandoc was available")
	default:
	}
}

func TestPandocGuidanceCopiesCommandAndOpensExportSettings(t *testing.T) {
	w := newTestWindow()
	w.showDialog(newWindowDialog(windowDialog{kind: dialogPandoc, title: "Pandoc is required", body: "Pandoc was not found"}), false)
	app := ui.NewTester(func() { w.DrawDialog() }, 640, 400)
	app.Frame()
	for _, text := range []string{"Pandoc is required", "Pandoc was not found", "Download page", "Open Settings", "Close"} {
		if !app.HasText(text) {
			t.Errorf("Pandoc guidance missing %q: %v", text, app.Texts())
		}
	}
	if pandoc.InstallCommand != "" {
		for _, text := range []string{pandoc.InstallCommand, "Copy command"} {
			if !app.HasText(text) {
				t.Errorf("Pandoc guidance missing %q: %v", text, app.Texts())
			}
		}
		if err := app.Click("Copy command"); err != nil {
			t.Fatal(err)
		}
		if app.Clipboard() != pandoc.InstallCommand {
			t.Fatalf("clipboard = %q", app.Clipboard())
		}
	} else if app.HasText("Copy command") {
		t.Fatal("Pandoc guidance offered Copy command without an install command")
	}
	if err := app.Click("Download page"); err != nil {
		t.Fatal(err)
	}
	openedURLs := app.OpenedURLs()
	if len(openedURLs) != 1 || openedURLs[0] != pandoc.InstallGuideURL {
		t.Fatalf("opened URLs = %v, want %q", openedURLs, pandoc.InstallGuideURL)
	}
	if err := app.Click("Open Settings"); err != nil {
		t.Fatal(err)
	}
	if !w.shell.isSettingsOpen() || w.shell.settingsTab.Peek() != "export" || w.activeDialog() != nil {
		t.Fatalf("Open Settings state = open %v, tab %q, dialog %+v", w.shell.isSettingsOpen(), w.shell.settingsTab.Peek(), w.activeDialog())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPandocExportRendersAfterSaveChoice(t *testing.T) {
	dir := t.TempDir()
	w := pluginWindow(map[string]string{PandocPathPreference: "/custom/pandoc"})
	w.snapshot = workspace.WorkspaceSnapshot{ActiveID: "doc", Documents: []workspace.DocumentInfo{{ID: "doc", Name: "Guide.md", Path: filepath.Join(dir, "Guide.md")}}}
	w.documents = map[string]*openDocument{"doc": {source: nativeeditor.New("# Guide")}}
	previousProbe := ProbePandoc
	previousRender := RenderPandoc
	previousDialog := saveExportDialog
	previousWrite := writeExportFile
	t.Cleanup(func() {
		ProbePandoc = previousProbe
		RenderPandoc = previousRender
		saveExportDialog = previousDialog
		writeExportFile = previousWrite
	})
	ProbePandoc = func(_ context.Context, path string, _ ...[]string) pandoc.Status {
		if path != "/custom/pandoc" {
			t.Errorf("probe path = %q", path)
		}
		return pandoc.Status{Available: true, Path: path, Version: "3.13"}
	}
	saveExportDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		if opts.DefaultPath != filepath.Join(dir, "Guide.docx") || len(opts.Filters) != 1 || opts.Filters[0].Name != "Word Document" {
			t.Errorf("save options = %+v", opts)
		}
		return filepath.Join(dir, "chosen.docx"), nil
	}
	RenderPandoc = func(_ context.Context, source, formatID string, _ export.Options, status ...pandoc.Status) (export.Result, error) {
		if source != "# Guide" || formatID != "markdown-docx" || len(status) != 1 || status[0].Path != "/custom/pandoc" {
			t.Errorf("RenderPandoc arguments = %q %q %+v", source, formatID, status)
		}
		return export.Result{Data: []byte("docx")}, nil
	}
	writeExportFile = func(path string, data []byte) error {
		if path != filepath.Join(dir, "chosen.docx") || string(data) != "docx" {
			t.Errorf("write = %q %q", path, data)
		}
		return nil
	}
	waitForFeedbackEvent(t, w.exportMarkdown("markdown-docx", false), "Pandoc export did not finish")
	if toast := exportToast(t, w); toast.ID != "export" || !strings.Contains(toast.Title, "chosen.docx") {
		t.Fatalf("export toast = %+v", toast)
	}
}

func TestWriteExportWritesLaTeXAttachments(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Guide.tex")
	previousWrite := writeExportFile
	t.Cleanup(func() { writeExportFile = previousWrite })
	var writes []string
	writeExportFile = func(path string, data []byte) error {
		writes = append(writes, path)
		return previousWrite(path, data)
	}
	w := newTestWindow()
	w.WriteExport(target, export.Result{Data: []byte("\\includegraphics{guide-assets/image-1.png}"), Attachments: []export.Attachment{{Name: "guide-assets/image-1.png", Data: []byte("png")}}}, false)
	if len(writes) != 1 || writes[0] != target {
		t.Fatalf("writes = %v, want only %s", writes, target)
	}
	data, err := os.ReadFile(filepath.Join(dir, "guide-assets", "image-1.png"))
	if err != nil || string(data) != "png" {
		t.Fatalf("attachment = %q, %v", data, err)
	}

	nextDir, err := chooseUniqueAssetDir(dir, "Guide.tex")
	if err != nil || nextDir != "guide-assets-2" {
		t.Fatalf("chooseUniqueAssetDir = %q, %v", nextDir, err)
	}

	conflictTarget := filepath.Join(dir, "Conflict.tex")
	writes = nil
	w.WriteExport(conflictTarget, export.Result{Data: []byte("should not write"), Attachments: []export.Attachment{{Name: "guide-assets/image-2.png", Data: []byte("shared dir")}}}, false)
	if len(writes) != 0 {
		t.Fatalf("main file was written despite existing attachment directory: %v", writes)
	}
	if _, err := os.Stat(conflictTarget); !os.IsNotExist(err) {
		t.Fatalf("conflict target should not exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "guide-assets", "image-2.png")); !os.IsNotExist(err) {
		t.Fatalf("shared attachment directory accepted a second export's file: %v", err)
	}

	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "escape-assets")); err == nil {
		escapeTarget := filepath.Join(dir, "Escape.tex")
		w.WriteExport(escapeTarget, export.Result{Data: []byte("should not write"), Attachments: []export.Attachment{{Name: "escape-assets/image-1.png", Data: []byte("x")}}}, false)
		if _, err := os.Stat(filepath.Join(outside, "image-1.png")); !os.IsNotExist(err) {
			t.Fatal("attachment escaped through symlink")
		}
		if _, err := os.Stat(escapeTarget); !os.IsNotExist(err) {
			t.Fatal("main file was written despite symlink escape")
		}
	}
}

func TestFormatExportWarningsCapsHugeLists(t *testing.T) {
	warnings := make([]string, 60)
	for i := range warnings {
		warnings[i] = strings.Repeat("w", 400)
	}
	formatted := formatExportWarnings(warnings)
	if len(formatted) > 4100 || !strings.Contains(formatted, "more warnings") {
		t.Fatalf("formatted warnings length = %d, text = %q", len(formatted), formatted)
	}
}

func TestCanceledPandocProbeClearsCheckingAndPreservesStatus(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() {
		pandocCache.Lock()
		delete(pandocCache.entries, dir)
		pandocCache.Unlock()
	})
	gen1, _ := beginPandocProbe(dir, "", context.Background())
	want := pandoc.Status{Available: true, Path: "/opt/homebrew/bin/pandoc", Version: "3.13"}
	if !finishPandocProbe(dir, "", gen1, want) {
		t.Fatal("initial finishPandocProbe returned false")
	}
	gen2, _ := beginPandocProbe(dir, "", context.Background())
	if !ProfilePandocChecking(dir) {
		t.Fatal("expected checking=true during probe")
	}
	if !cancelPandocProbe(dir, "", gen2) {
		t.Fatal("cancelPandocProbe did not clear active generation")
	}
	if ProfilePandocChecking(dir) || ProfilePandocStatus(dir) != want {
		t.Fatalf("after cancel: checking=%v status=%+v", ProfilePandocChecking(dir), ProfilePandocStatus(dir))
	}
	gen3, _ := beginPandocProbe(dir, "", context.Background())
	if cancelPandocProbe(dir, "", gen2) || !ProfilePandocChecking(dir) {
		t.Fatalf("stale cancel cleared newer generation %d", gen3)
	}
}

func TestExportNoticeWaitsForTheDrawThread(t *testing.T) {
	w := newTestWindow()
	w.exportDone(export.Result{Warnings: []string{"Mermaid diagram 1 failed"}}, filepath.Join(t.TempDir(), "Guide.docx"), nil, false)
	if len(w.toasts) != 0 {
		t.Fatalf("export built its toast off the draw thread: %+v", w.toasts)
	}
	w.showNotices()
	if len(w.toasts) != 1 || w.toasts[0].Action != "Details" || !strings.Contains(w.toasts[0].Title, "1 warnings") {
		t.Fatalf("toasts = %+v", w.toasts)
	}
}

func TestExportWarningsDetailsOpensPortraitAlert(t *testing.T) {
	w := newTestWindow()
	w.exportDone(export.Result{Warnings: []string{"Mermaid diagram 1 failed", "Remote image omitted"}}, filepath.Join(t.TempDir(), "Guide.docx"), nil, false)
	w.showNotices()
	if len(w.toasts) != 1 || w.toasts[0].Action != "Details" || w.toasts[0].OnAction == nil || !strings.Contains(w.toasts[0].Title, "2 warnings") {
		t.Fatalf("warning toast = %+v", w.toasts)
	}
	w.toasts[0].OnAction(false)
	if d := w.activeDialog(); d == nil || d.kind != dialogAlert || d.title != "Export warnings" || !strings.Contains(d.body, "Mermaid diagram 1 failed") || !strings.Contains(d.body, "Remote image omitted") {
		t.Fatalf("warning details dialog = %+v", d)
	}
}

func TestExportFailureShowsCloseableAlertWithFullError(t *testing.T) {
	w := newTestWindow()
	detail := strings.Repeat("pandoc could not write the attached figure ", 8)
	if len(detail) < 300 {
		t.Fatalf("fixture is %d bytes, want ≥300", len(detail))
	}
	w.exportDone(export.Result{}, "", errors.New(detail), true)
	w.runOnDraw()
	w.showNotices()
	if len(w.toasts) != 0 {
		t.Fatalf("export failure toasted %+v", w.toasts)
	}
	if d := w.activeDialog(); d == nil || d.kind != dialogAlert || d.title != "Export failed" || d.body != detail {
		t.Fatalf("export failure dialog = %+v", d)
	}
	app := ui.NewTester(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill),
			portrait.BackgroundStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Paper }),
		)
		w.DrawDialog()
	}, 640, 480)
	app.Frame()
	if !app.HasText("Export failed") || !app.HasText(detail) {
		t.Fatalf("alert truncated the error: %v", app.Texts())
	}
	first := app.Image().RGBAAt(630, 470)
	app.Advance(200 * time.Millisecond)
	if last := app.Image().RGBAAt(630, 470); first != last {
		t.Fatalf("keyboard export failure scrim changed from %v to %v", first, last)
	}
	if err := app.Click("Dismiss alert"); err != nil {
		t.Fatal(err)
	}
	if w.DialogOpen() {
		t.Fatal("OK did not close the export failure alert")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestExportSettingsPandocPathStatusAndRefresh(t *testing.T) {
	shell := NewShell()
	model := Model{Preferences: map[string]string{}, PandocStatus: "Pandoc 3.13 (/opt/homebrew/bin/pandoc)"}
	state := NewShellState(model)
	shell.state = state
	refreshed := 0
	actions := Actions{
		SetPreference: func(key, value string) {
			model.Preferences[key] = value
			state.Preferences.Set(maps.Clone(model.Preferences))
		},
		ResetPreferences: func(keys ...string) {
			for _, key := range keys {
				delete(model.Preferences, key)
			}
			state.Preferences.Set(maps.Clone(model.Preferences))
		},
		RefreshPandoc: func() { refreshed++ },
	}
	page := settingsPageByID(shell.nativeSettingsPages(actions, Slots{}), "export")
	querySig := ui.NewSignal("")
	app := ui.NewTester(func() {
		ui.Dynamic(func() {
			page.Draw(SettingsQuery{Text: querySig.Get(), state: &settingsSearchState{}})
		})
	}, 640, 560)
	app.Frame()
	for _, text := range []string{"Pandoc", "Pandoc path", "Pandoc 3.13 (/opt/homebrew/bin/pandoc)", "Test & Refresh"} {
		if !app.HasText(text) {
			t.Errorf("Export settings missing %q: %v", text, app.Texts())
		}
	}
	if err := app.Click("Test & Refresh"); err != nil {
		t.Fatal(err)
	}
	if refreshed != 1 {
		t.Fatalf("RefreshPandoc calls = %d", refreshed)
	}
	field, ok := app.AccessByRole(ui.RoleTextField, "Pandoc path")
	if !ok {
		t.Fatal("Pandoc path text field is missing")
	}
	app.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2})
	app.Type("/custom/pandoc")
	app.Frame()
	if model.Preferences[PandocPathPreference] != "/custom/pandoc" || !page.Dirty() {
		t.Fatalf("Pandoc preferences = %v", model.Preferences)
	}
	querySig.Set("pandoc")
	app.Frame()
	if !app.HasText("Pandoc path") || app.HasText("Paper size") {
		t.Fatalf("Pandoc search results = %v", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}
