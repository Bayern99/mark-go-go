package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/appupdate"
	"github.com/Bayern99/mark-go-go/internal/appversion"
	"github.com/Bayern99/mark-go-go/internal/diagnostics"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
)

func TestModulePath(t *testing.T) {
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(mod), "module github.com/Bayern99/mark-go-go\n") {
		t.Fatalf("go.mod does not declare module github.com/Bayern99/mark-go-go:\n%s", mod)
	}
}

func TestCompositionRootServicesRequireWindowContext(t *testing.T) {
	svc := workspace.NewService()
	adapter := workspaceAdapter{svc: svc}
	if _, err := adapter.WindowWorkspace(context.Background(), "/tmp"); err == nil {
		t.Fatal("expected error without caller window")
	}
	if err := adapter.EditableDocument(context.Background(), "doc-1", "/tmp/a.md"); err == nil {
		t.Fatal("expected error without caller window")
	}
	if _, err := adapter.CheckpointDocument(context.Background(), "doc-1", "/tmp/a.md"); err == nil {
		t.Fatal("expected error without caller window")
	}
}

func TestAppVersionMatchesTheShippedVersion(t *testing.T) {
	raw, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct{ Version string }
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if appversion.Version != config.Version {
		t.Fatalf("appversion.Version = %q, mygo.json ships %q", appversion.Version, config.Version)
	}
}

func TestAppVersionIsCalendarVersion(t *testing.T) {
	pattern := regexp.MustCompile(`^[0-9]{2}\.(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])\.[1-9][0-9]*$`)
	if !pattern.MatchString(appversion.Version) {
		t.Fatalf("appversion.Version = %q, want YY.MMDD.R calendar version", appversion.Version)
	}
	datePart := appversion.Version[:2] + appversion.Version[3:7]
	parsed, err := time.Parse("060102", datePart)
	if err != nil || parsed.Format("060102") != datePart {
		t.Fatalf("appversion.Version = %q has an invalid MMDD date", appversion.Version)
	}
}

func TestMygoJSONSignsThroughTheBundleSignCommand(t *testing.T) {
	raw, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		MacOS struct {
			SignCommand string `json:"signCommand"`
		} `json:"macos"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if config.MacOS.SignCommand != "go run ./scripts/sign-macos %1" {
		t.Fatalf("macos.signCommand = %q", config.MacOS.SignCommand)
	}
}

func TestMygoJSONDeclaresFolderUsageDescriptions(t *testing.T) {
	raw, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		MacOS struct {
			InfoPlist map[string]any `json:"infoPlist"`
		} `json:"macos"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"NSDocumentsFolderUsageDescription",
		"NSDownloadsFolderUsageDescription",
		"NSDesktopFolderUsageDescription",
	} {
		value, _ := config.MacOS.InfoPlist[key].(string)
		if strings.TrimSpace(value) == "" {
			t.Fatalf("mygo.json is missing %s", key)
		}
	}
}

func TestDiagnosticsReportTheCrashLogWhereTheAppWritesIt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	mygo.App.SetName("Mark Go Go")
	logs, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		t.Fatal(err)
	}
	report := diagnostics.App(diagnostics.AppInput{AppVersion: appversion.Version})
	if want := diagnostics.RedactHome(home, filepath.Join(logs, "crash.log")); report.CrashLog.Path != want {
		t.Fatalf("crash log path = %q, want %q", report.CrashLog.Path, want)
	}
}

func TestRecentLabelsTellSameNamedFilesApart(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths []string
		want  []string
	}{
		{
			name:  "distinct names keep their file name",
			paths: []string{"/work/notes/draft.md", "/work/notes/plan.md"},
			want:  []string{"draft.md", "plan.md"},
		},
		{
			name:  "one shared folder is not enough",
			paths: []string{"/work/notes/draft.md", "/personal/notes/draft.md"},
			want:  []string{"work/notes/draft.md", "personal/notes/draft.md"},
		},
		{
			name:  "only the colliding names grow",
			paths: []string{"/a/b/draft.md", "/a/b/plan.md", "/c/d/draft.md"},
			want:  []string{"b/draft.md", "plan.md", "d/draft.md"},
		},
		{
			name:  "three files with one name",
			paths: []string{"/one/draft.md", "/two/draft.md", "/three/draft.md"},
			want:  []string{"one/draft.md", "two/draft.md", "three/draft.md"},
		},
		{
			name:  "a name no folder can tell apart keeps its path",
			paths: []string{"/draft.md", "draft.md"},
			want:  []string{"/draft.md", "draft.md"},
		},
		{
			name:  "filesystem root preserves a visible label",
			paths: []string{"/", "/work/notes/draft.md"},
			want:  []string{"/", "draft.md"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := recentLabels(tc.paths)
			if len(got) != len(tc.want) {
				t.Fatalf("labels = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("labels = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestViewMenuUsesCommandEForPreviewMarkdownToggle(t *testing.T) {
	menu := buildMenu(workspace.NewService(), true)
	var toggle, focus *mygo.MenuItem
	var walk func([]*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, item := range items {
			if item.Accelerator == "CmdOrCtrl+/" {
				t.Errorf("%s still owns Command-/, which belongs to Toggle Comment", item.Label)
			}
			if item.Label == "Toggle Edit / Source" {
				toggle = item
			}
			if item.ID == nativeui.FocusMenuID {
				focus = item
			}
			walk(item.Submenu)
		}
	}
	walk(menu.Items())
	if toggle == nil || toggle.Accelerator != "CmdOrCtrl+E" {
		t.Fatalf("Edit / Source toggle = %+v, want Command-E", toggle)
	}
	if focus == nil || focus.Label != "Toggle Focus Mode" || focus.Accelerator != "CmdOrCtrl+Shift+F" || focus.Type != mygo.MenuItemCheckbox || focus.Click == nil {
		t.Fatalf("Focus menu item = %+v, want checkbox with Command-Shift-F", focus)
	}
}

func TestBuildMenuUsesSettingsCenterDeepLinks(t *testing.T) {
	menu := buildMenu(workspace.NewService(), true)
	labels := map[string]bool{}
	var walk func([]*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, item := range items {
			labels[item.Label] = true
			if item.Label == "Space" || item.Label == "Appearance" {
				t.Errorf("View menu still has a %s editor", item.Label)
			}
			walk(item.Submenu)
		}
	}
	walk(menu.Items())
	for _, label := range []string{"Settings…", "Appearance…", "Checkpoints…", "Help", "Keyboard Shortcuts"} {
		if !labels[label] {
			t.Errorf("menu is missing %q", label)
		}
	}
}

func TestFileMenuIncludesPDFExportAndPreferences(t *testing.T) {
	previous := supportsPDFBackground
	supportsPDFBackground = func() bool { return true }
	t.Cleanup(func() { supportsPDFBackground = previous })
	menu := buildMenu(nil, false)
	var exportMenu *mygo.MenuItem
	var walk func([]*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, item := range items {
			if item.Label == "Export" {
				exportMenu = item
			}
			walk(item.Submenu)
		}
	}
	walk(menu.Items())
	if exportMenu == nil || len(exportMenu.Submenu) != 11 {
		t.Fatalf("Export submenu = %+v", exportMenu)
	}
	if exportMenu.Submenu[0].Label != "HTML…" || exportMenu.Submenu[0].ClickWithKeyboard == nil {
		t.Fatalf("HTML export item = %+v", exportMenu.Submenu[0])
	}
	if exportMenu.Submenu[1].Label != "PDF…" || exportMenu.Submenu[1].ClickWithKeyboard == nil {
		t.Fatalf("PDF export item = %+v", exportMenu.Submenu[1])
	}
	for i, tc := range []struct{ id, label string }{
		{"export.markdown-docx", "Word (.docx)…"},
		{"export.markdown-pptx", "PowerPoint (.pptx)…"},
		{"export.markdown-epub", "EPUB…"},
		{"export.markdown-rtf", "RTF…"},
		{"export.markdown-latex", "LaTeX…"},
	} {
		item := exportMenu.Submenu[i+3]
		if item.ID != tc.id || item.Label != tc.label || item.Subtitle != "Requires Pandoc" || item.ClickWithKeyboard == nil || item.Disabled {
			t.Errorf("Pandoc export item %d = %+v", i, item)
		}
	}
	notes := exportMenu.Submenu[9]
	if notes.Label != "Include Reader Notes" || notes.Type != mygo.MenuItemCheckbox || notes.Click == nil || notes.Checked {
		t.Fatalf("Reader Notes item = %+v", notes)
	}
	keepDark := exportMenu.Submenu[10]
	if keepDark.ID != "export.keepDarkPDF" || keepDark.Label != "Keep Dark Theme for PDF" || keepDark.Type != mygo.MenuItemCheckbox || keepDark.Click == nil || keepDark.Checked || keepDark.Disabled {
		t.Fatalf("Keep Dark item = %+v", keepDark)
	}
}

func TestKeepDarkPDFMenuItemRequiresMacOS13Dot3(t *testing.T) {
	previous := supportsPDFBackground
	supportsPDFBackground = func() bool { return false }
	t.Cleanup(func() { supportsPDFBackground = previous })
	menu := buildMenu(nil, false)
	item := menu.ItemByID("export.keepDarkPDF")
	if item == nil || !item.Disabled || item.ToolTip != "Requires macOS 13.3 or later" {
		t.Fatalf("Keep Dark item = %+v", item)
	}
}

func TestViewMenuGenUIItemTracksThePluginPreference(t *testing.T) {
	menu := buildMenu(nil, false)
	item := menu.ItemByID("view.genui")
	if item == nil {
		t.Fatal("View is missing the GenUI item")
	}
	if item.IsEnabled() {
		t.Fatal("GenUI remained available while the plugin was off")
	}
	updateGenUIMenu(menu, true)
	if !item.IsEnabled() {
		t.Fatal("GenUI remained unavailable after the plugin was enabled")
	}
	updateGenUIMenu(menu, false)
	if item.IsEnabled() {
		t.Fatal("GenUI remained available after the plugin was disabled")
	}
}

func TestFolderAccessStartsOnlyAfterABackendIsSelected(t *testing.T) {
	calls := 0
	orig := startFolderAccess
	startFolderAccess = func() { calls++ }
	t.Cleanup(func() { startFolderAccess = orig })

	startFolderAccessIfReady(true, workspace.DefaultSettings())
	if calls != 0 {
		t.Fatalf("startup probed with no backend selected: %d", calls)
	}

	detected := workspace.DefaultSettings()
	detected.GenUI.Backend = "codex"
	startFolderAccessIfReady(true, detected)
	if calls != 0 {
		t.Fatalf("startup probed an auto-detected backend that was never saved: %d", calls)
	}

	settings := workspace.SettingsWithSavedBackend("codex")
	startFolderAccessIfReady(false, settings)
	if calls != 0 {
		t.Fatalf("startup probed while GenUI was off: %d", calls)
	}

	startFolderAccessIfReady(true, settings)
	if calls != 1 {
		t.Fatalf("startup probes = %d, want 1 after a backend is selected", calls)
	}
}

func TestFolderAccessWaitsUntilAfterStart(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	ready := strings.Index(text, "mygo.App.WhenReady(")
	after := strings.Index(text, "AfterStart:")
	if ready < 0 || after < 0 {
		t.Fatal("main.go is missing WhenReady or AfterStart")
	}
	readyBody := text[ready:]
	if i := strings.Index(readyBody, "err := mygo.App.Run()"); i >= 0 {
		readyBody = readyBody[:i]
	}
	if strings.Contains(readyBody, "startFolderAccess") || strings.Contains(readyBody, "startSavedBackendFolderAccess") {
		t.Fatal("folder access starts in WhenReady, before the main window is shown")
	}
	if !strings.Contains(text[after:after+180], "RestoreAfterStart") || !strings.Contains(text[after:after+180], "startSavedBackendFolderAccess") {
		t.Fatal("folder access must start after RestoreAfterStart has shown the main window")
	}
}

func TestViewMenuResearchWaitsForAnEligibleWindow(t *testing.T) {
	item := buildMenu(nil, false).ItemByID(nativeui.ResearchMenuID)
	if item == nil || item.IsEnabled() || item.Accelerator != "CmdOrCtrl+Alt+0" || item.Click == nil {
		t.Fatalf("View menu research item = %+v", item)
	}
}

type fakeUpdaterCandidate struct {
	info      appupdate.ReleaseInfo
	installed int
}

func (c *fakeUpdaterCandidate) Info() appupdate.ReleaseInfo { return c.info }
func (c *fakeUpdaterCandidate) Install(context.Context, func(int64, int64)) error {
	c.installed++
	return nil
}

type fakeUpdaterBackend struct {
	current    string
	enabled    bool
	rolledBack string
	checks     int
	relaunches int
	checkFn    func(context.Context) (appupdate.Candidate, error)
}

func (b *fakeUpdaterBackend) CurrentVersion() string { return b.current }
func (b *fakeUpdaterBackend) Enabled() bool          { return b.enabled }
func (b *fakeUpdaterBackend) Check(ctx context.Context) (appupdate.Candidate, error) {
	b.checks++
	if b.checkFn != nil {
		return b.checkFn(ctx)
	}
	return nil, nil
}
func (b *fakeUpdaterBackend) RolledBack() string { return b.rolledBack }
func (b *fakeUpdaterBackend) Relaunch()          { b.relaunches++ }

func TestMygoJSONConfiguresSignedGitHubUpdates(t *testing.T) {
	raw, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Updates struct {
			PublicKey string `json:"publicKey"`
			GitHub    string `json:"github"`
		} `json:"updates"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if config.Updates.GitHub != "Bayern99/mark-go-go" {
		t.Fatalf("updates.github = %q, want Bayern99/mark-go-go", config.Updates.GitHub)
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(config.Updates.PublicKey))
	if err != nil {
		t.Fatalf("updates.publicKey is not strict base64: %v", err)
	}
	if len(decoded) != ed25519.PublicKeySize {
		t.Fatalf("updates.publicKey length = %d, want %d", len(decoded), ed25519.PublicKeySize)
	}
}

func TestAppMenuIncludesCheckForUpdatesAndTracksPhase(t *testing.T) {
	cand := &fakeUpdaterCandidate{info: appupdate.ReleaseInfo{Version: "27.0201.1"}}
	backend := &fakeUpdaterBackend{
		current: "27.0101.1",
		enabled: true,
		checkFn: func(context.Context) (appupdate.Candidate, error) {
			return cand, nil
		},
	}
	svc := appupdate.NewService(backend)
	menu := buildMenuWithUpdates(nil, false, svc)
	items := menu.Items()
	if len(items) == 0 || items[0].Role != mygo.RoleAppMenu {
		t.Fatalf("first menu is not RoleAppMenu: %+v", items)
	}
	sub := items[0].Submenu
	if len(sub) < 2 || sub[0].Role != mygo.RoleAbout || sub[1].ID != checkUpdatesMenuID {
		t.Fatalf("Check for Updates item is not right after RoleAbout: %+v", sub)
	}
	item := menu.ItemByID(checkUpdatesMenuID)
	if item.Label != "Check for Updates…" {
		t.Fatalf("initial label = %q", item.Label)
	}
	for _, tc := range []struct {
		snap appupdate.Snapshot
		want string
	}{
		{appupdate.Snapshot{Phase: appupdate.PhaseChecking}, "Checking for Updates…"},
		{appupdate.Snapshot{Phase: appupdate.PhaseAvailable, Version: "27.0201.1"}, "Update Available (27.0201.1)…"},
		{appupdate.Snapshot{Phase: appupdate.PhaseDownloading}, "Downloading Update…"},
		{appupdate.Snapshot{Phase: appupdate.PhaseReady}, "Restart to Update…"},
	} {
		updateCheckUpdatesMenu(menu, tc.snap)
		if item.Label != tc.want {
			t.Errorf("label for %s = %q, want %q", tc.snap.Phase, item.Label, tc.want)
		}
	}
	svc.CheckManual(context.Background())
	checksBeforeClick := backend.checks
	item.ClickWithKeyboard(item, nil, false)
	time.Sleep(25 * time.Millisecond)
	if backend.checks != checksBeforeClick {
		t.Fatalf("clicking Update Available triggered extra check: before=%d after=%d", checksBeforeClick, backend.checks)
	}
	if !shouldAutoCheckOnOpen(appupdate.Snapshot{Phase: appupdate.PhaseIdle}) || !shouldAutoCheckOnOpen(appupdate.Snapshot{Phase: appupdate.PhaseUpToDate}) || !shouldAutoCheckOnOpen(appupdate.Snapshot{Phase: appupdate.PhaseError}) {
		t.Fatal("expected idle, up-to-date, and check-error states to auto-check on open")
	}
	if shouldAutoCheckOnOpen(appupdate.Snapshot{Phase: appupdate.PhaseAvailable}) || shouldAutoCheckOnOpen(appupdate.Snapshot{Phase: appupdate.PhaseDownloading}) || shouldAutoCheckOnOpen(appupdate.Snapshot{Phase: appupdate.PhaseError, DownloadFailed: true, HasCandidate: true}) {
		t.Fatal("expected available, downloading, and download-error states not to auto-check on open")
	}
	svc.Download(context.Background())
	if item.ClickWithKeyboard == nil {
		t.Fatal("check updates menu item missing click handler")
	}
	item.ClickWithKeyboard(item, nil, false)
	if backend.relaunches != 1 {
		t.Fatalf("relaunches after clicking Restart to Update… = %d, want 1", backend.relaunches)
	}
}

func TestUpdaterStartupRespectsAutoCheckAndReportsRollback(t *testing.T) {
	cand := &fakeUpdaterCandidate{info: appupdate.ReleaseInfo{Version: "27.0201.1", Notes: "Bug fixes"}}
	backend := &fakeUpdaterBackend{
		current:    "27.0101.1",
		enabled:    true,
		rolledBack: "27.0102.1",
		checkFn: func(context.Context) (appupdate.Candidate, error) {
			return cand, nil
		},
	}
	svc := appupdate.NewService(backend)

	var rollbacks []string
	notifyRolledBackUpdate(svc, func(v string) { rollbacks = append(rollbacks, v) })
	notifyRolledBackUpdate(svc, func(v string) { rollbacks = append(rollbacks, v) })
	if len(rollbacks) != 1 || rollbacks[0] != "27.0102.1" {
		t.Fatalf("rollbacks = %v, want [27.0102.1]", rollbacks)
	}

	var notices []appupdate.Snapshot
	checkStartupUpdates(context.Background(), false, svc, func(snap appupdate.Snapshot) {
		notices = append(notices, snap)
	})
	if backend.checks != 0 || len(notices) != 0 {
		t.Fatalf("disabled auto-check ran checks=%d notices=%d", backend.checks, len(notices))
	}

	checkStartupUpdates(context.Background(), true, svc, func(snap appupdate.Snapshot) {
		notices = append(notices, snap)
	})
	checkStartupUpdates(context.Background(), true, svc, func(snap appupdate.Snapshot) {
		notices = append(notices, snap)
	})
	if backend.checks != 1 || len(notices) != 1 || notices[0].Version != "27.0201.1" {
		t.Fatalf("startup check checks=%d notices=%+v", backend.checks, notices)
	}
	if cand.installed != 0 {
		t.Fatalf("background check auto-downloaded update: installed=%d", cand.installed)
	}
	if svc.Snapshot().Phase != appupdate.PhaseAvailable {
		t.Fatalf("phase = %s, want available", svc.Snapshot().Phase)
	}

	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	ready := strings.Index(text, "mygo.App.WhenReady(")
	after := strings.Index(text, "AfterStart:")
	if ready < 0 || after < 0 {
		t.Fatal("main.go is missing WhenReady or AfterStart")
	}
	readyBody := text[ready:]
	if i := strings.Index(readyBody, "err := mygo.App.Run()"); i >= 0 {
		readyBody = readyBody[:i]
	}
	if strings.Contains(readyBody, "startUpdaterAfterStart") || strings.Contains(readyBody, "CheckBackground") {
		t.Fatal("updater startup check runs in WhenReady before AfterStart")
	}
	if !strings.Contains(text[after:after+220], "startUpdaterAfterStart") {
		t.Fatal("AfterStart does not call startUpdaterAfterStart")
	}
}
