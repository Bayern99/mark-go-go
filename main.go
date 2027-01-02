package main

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/appupdate"
	"github.com/Bayern99/mark-go-go/internal/appversion"
	"github.com/Bayern99/mark-go-go/internal/desktop"
	"github.com/Bayern99/mark-go-go/internal/diagnostics"
	"github.com/Bayern99/mark-go-go/internal/folderaccess"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/ipc"
	"github.com/Bayern99/mark-go-go/internal/macos"
	"github.com/Bayern99/mark-go-go/internal/mcp"
	"github.com/Bayern99/mark-go-go/internal/nativeai"
	"github.com/Bayern99/mark-go-go/internal/nativefeynman"
	"github.com/Bayern99/mark-go-go/internal/nativegenui"
	"github.com/Bayern99/mark-go-go/internal/nativereview"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/nativeupdate"
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
)

var documentAutosave = mygo.AutosaveInPlace
var supportsPDFBackground = macos.SupportsPDFBackground
var startFolderAccess = folderaccess.Start
var openExternalURL = func(url string) error { return mygo.Shell.OpenExternal(url) }
var updaterStartupDelay = 4 * time.Second
var activeUpdateService *appupdate.Service
var pendingRollbackMu sync.Mutex
var pendingRollbackVersion string

type workspaceAdapter struct{ svc *workspace.Service }

func (a workspaceAdapter) WindowWorkspace(ctx context.Context, root string) (feynman.WorkspaceRef, error) {
	ref, err := a.svc.WindowWorkspace(ctx, root)
	if err != nil {
		return feynman.WorkspaceRef{}, err
	}
	return feynman.WorkspaceRef{Root: ref.Root, Window: ref.Window}, nil
}
func (a workspaceAdapter) EditableDocument(ctx context.Context, root, documentID string) error {
	return a.svc.EditableDocument(ctx, root, documentID)
}
func (a workspaceAdapter) UserDataDir() string { return a.svc.UserDataDir() }
func (a workspaceAdapter) CheckpointDocument(ctx context.Context, documentID, path string) (review.CheckpointDoc, error) {
	doc, err := a.svc.CheckpointDocument(ctx, documentID, path)
	if err != nil {
		return review.CheckpointDoc{}, err
	}
	return review.CheckpointDoc{WorkspaceRoot: doc.WorkspaceRoot, Path: doc.Path, Content: doc.Content, Edited: doc.Edited, Conflict: doc.Conflict, Deleted: doc.Deleted}, nil
}

type diagnosticsAdapter struct {
	host     *workspace.Service
	research *feynman.ResearchManager
	external *mcp.ExternalServer
}

func (a *diagnosticsAdapter) DiagnosticsReport(root string) diagnostics.Report {
	settings, err := a.host.GetSettings()
	if err != nil {
		settings = workspace.DefaultSettings()
	}
	backends := make([]diagnostics.GenUIBackend, 0, len(genui.Backends))
	for _, backend := range genui.Backends {
		stored := settings.GenUI.For(backend.ID)
		backends = append(backends, diagnostics.GenUIBackend{ID: backend.ID, Name: backend.Name, Command: stored.Command, Args: stored.Args})
	}
	dir := a.host.UserDataDir()
	socket := ipc.SocketPath(dir)
	listening := false
	if a.external != nil {
		if path := a.external.SocketPath(); path != "" {
			socket = path
		}
		listening = a.external.Listening()
	}
	return diagnostics.App(diagnostics.AppInput{
		AppVersion:     appversion.Version,
		ExternalIPC:    diagnostics.ExternalIPC{Enabled: settings.ExternalIPC, Listening: listening, Socket: socket},
		GenUI:          backends,
		FeynmanSession: a.research.SessionReadiness(root),
		PandocPath:     diagnostics.PandocPath(dir),
	})
}

func (a *diagnosticsAdapter) reportText() string {
	root := ""
	if roots := a.host.MCPOpenRoots(); len(roots) > 0 {
		root = roots[0]
	}
	return a.DiagnosticsReport(root).JSONText()
}

func main() {
	if dir := strings.TrimSpace(os.Getenv(ipc.UserDataEnv)); dir != "" {
		mygo.App.SetPath(mygo.PathUserData, dir)
	}
	host := workspace.NewService()
	host.SetAutosave(documentAutosave)
	configureReadBench(host)
	updateSvc := appupdate.NewDefaultService()
	activeUpdateService = updateSvc
	unsubscribeMenu := updateSvc.Subscribe(func(snap appupdate.Snapshot) {
		if mygo.App.IsReady() {
			updateCheckUpdatesMenu(mygo.App.Menu(), snap)
		}
	})
	defer unsubscribeMenu()
	mygo.App.OnBeforeQuit(host.OnBeforeQuit)
	ds := mygo.NewDocuments(mygo.DocumentsOptions[string]{
		Types: []mygo.DocumentType{{Name: "Markdown Document", Extensions: []string{"md", "markdown"}}},
		Read: func(r io.Reader) (string, error) {
			b, err := io.ReadAll(r)
			return string(b), err
		},
		Write: func(w io.Writer, text string) error { _, err := io.WriteString(w, text); return err },
		Equal: func(a, b string) bool { return a == b }, Autosave: documentAutosave, NoUntitled: true,
		Window: func(doc *mygo.Document[string]) *mygo.Window { return host.OpenWindow(doc) },
		Command: func(role mygo.MenuRole, doc *mygo.Document[string], win *mygo.Window, keyboard bool) bool {
			return host.InterceptCommand(role, doc, win, keyboard)
		},
		DocumentFocused: host.DocumentFocused, DocumentOpened: host.DocumentOpened,
		PathChange: host.PathChangeLock, ReservePath: host.ReservePath,
		BeforeWindowClose: func(win *mygo.Window, keyboard bool) bool { return host.InterceptWindowClose(win, keyboard) },
		AfterStart: func() {
			host.RestoreAfterStart()
			startSavedBackendFolderAccess(host)
			startUpdaterAfterStart(host, updateSvc)
		},
	})
	host.SetDocuments(ds)
	adapter := workspaceAdapter{svc: host}
	reviewSvc := review.NewService()
	research := feynman.NewResearchManager(adapter)
	var plateStore *plates.Store
	if resources, err := mygo.App.Path(mygo.PathResources); err == nil {
		dir := filepath.Join(resources, "plates")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			plateStore = plates.NewFromResources(dir)
		}
	}
	diagnosticsSvc := &diagnosticsAdapter{host: host, research: research}
	externalServer := mcp.NewExternalServer(mcp.Dependencies{
		Workspace:   host,
		Review:      reviewSvc,
		Diagnostics: diagnosticsSvc,
	})
	diagnosticsSvc.external = externalServer
	nativeui.DiagnosticsReport = diagnosticsSvc.reportText
	host.CreateWindow = func(opts mygo.WindowOptions) *mygo.Window {
		return nativeui.NewWindowWithPlates(host, opts, plateStore, func(w *nativeui.Window) nativeui.Panels {
			w.OnExportPreferenceChange(func() { rebuildExportMenu(host) })
			registerWindowUpdater(w, updateSvc)
			return nativeui.Panels{}
		}, nativegenui.Install(host), nativereview.Install(host, reviewSvc, review.NewCheckpointHost(adapter)), nativefeynman.NewExtension(research.Host(), reviewSvc), nativeai.Install(host, nativeai.Channel{
			Listening: externalServer.Listening,
			LastCall:  externalServer.LastCall,
		}), nativeupdate.Install(newUpdateController(updateSvc)))
	}
	mcpServer := mcp.NewServer(mcp.Dependencies{Workspace: host, Review: reviewSvc})
	research.SetBeforeStart(mcpServer.BeforeResearchStart)
	research.SetAfterStop(mcpServer.AfterResearchStop)
	nativeui.AfterWorkspaceChange = func() { refreshMenu(host) }
	nativeui.AfterGenUIPluginChange = func(enabled bool) { updateGenUIMenu(mygo.App.Menu(), enabled) }

	applyExternalIPC := func(s workspace.Settings) {
		if !s.ExternalIPC {
			if err := externalServer.Close(); err != nil {
				log.Printf("markgogo: stop the local MCP channel: %v", err)
			}
			return
		}
		if err := externalServer.Start(); err != nil {
			log.Printf("markgogo: start the local MCP channel: %v", err)
			return
		}
		log.Printf("markgogo: the local MCP channel listens at %s", externalServer.SocketPath())
	}
	host.OnSettingsChanged(applyExternalIPC)
	if settings, err := host.GetSettings(); err == nil {
		applyExternalIPC(settings)
	}

	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(buildMenu(host, nativeui.ProfilePluginEnabled(host.UserDataDir(), "genui")))
		workspace.ApplyNativeEditMenu(false, false)
	})
	err := mygo.App.Run()
	research.Close()
	_ = mcpServer.Close()
	_ = externalServer.Close()
	host.WaitForGenerations(5 * time.Second)
	if !host.WaitForSessionWrites(2 * time.Second) {
		log.Print("markgogo: timed out saving the workspace session")
	} else if err := host.SessionWriteError(); err != nil {
		log.Printf("markgogo: could not save the workspace session: %v", err)
	}
	host.CloseAgentCache()
	if err != nil {
		log.Fatal(err)
	}
}

var menuRecents struct {
	sync.Mutex
	paths []string
	built bool
}

func refreshMenu(host *workspace.Service) {
	if host == nil || !mygo.App.IsReady() {
		return
	}
	mygo.RunOnMain(func() {
		if !mygo.App.IsReady() {
			return
		}
		paths := mygo.App.RecentDocuments()
		menuRecents.Lock()
		same := menuRecents.built && slices.Equal(paths, menuRecents.paths)
		menuRecents.paths, menuRecents.built = slices.Clone(paths), true
		menuRecents.Unlock()
		if same {
			return
		}
		mygo.App.SetMenu(buildMenu(host, nativeui.ProfilePluginEnabled(host.UserDataDir(), "genui")))
		nativeui.ResetAllMenuStates()
	})
}

func recentItems(host *workspace.Service) []*mygo.MenuItem {
	paths := mygo.App.RecentDocuments()
	menuRecents.Lock()
	menuRecents.paths, menuRecents.built = slices.Clone(paths), true
	menuRecents.Unlock()
	labels := recentLabels(paths)
	items := make([]*mygo.MenuItem, 0, len(paths)+2)
	for i, path := range paths {
		path, label := path, labels[i]
		items = append(items, &mygo.MenuItem{Label: label, ToolTip: path, ClickWithKeyboard: func(_ *mygo.MenuItem, win *mygo.Window, keyboard bool) {
			if w := portraitWindow(win); w != nil {
				w.OpenRecentDocument(path, keyboard)
				return
			}
			go func() {
				if _, err := host.Open(desktop.WithWindow(context.Background(), win), path); err != nil {
					log.Printf("markgogo: open recent: %v", err)
				}
			}()
		}})
	}
	if len(items) == 0 {
		return []*mygo.MenuItem{{Label: "No Recent Documents", Disabled: true}}
	}
	return append(items, mygo.Separator(), &mygo.MenuItem{Label: "Clear Recent", Click: func(*mygo.MenuItem, *mygo.Window) {
		if err := mygo.App.ClearRecentDocuments(); err != nil {
			log.Printf("markgogo: clear recent documents: %v", err)
		}
		refreshMenu(host)
	}})
}

func recentLabels(paths []string) []string {
	parts := make([][]string, len(paths))
	depth := make([]int, len(paths))
	for i, path := range paths {
		cleaned := filepath.ToSlash(filepath.Clean(path))
		trimmed := strings.TrimPrefix(cleaned, "/")
		if trimmed == "" || strings.HasSuffix(trimmed, "/") {
			parts[i] = []string{cleaned}
		} else {
			parts[i] = strings.Split(trimmed, "/")
		}
		depth[i] = 1
	}
	labels := make([]string, len(paths))
	for {
		shared := map[string]int{}
		for i := range paths {
			labels[i] = strings.Join(parts[i][len(parts[i])-depth[i]:], "/")
			shared[labels[i]]++
		}
		grew := false
		for i := range paths {
			if shared[labels[i]] > 1 && depth[i] < len(parts[i]) {
				depth[i]++
				grew = true
			}
		}
		if !grew {
			break
		}
	}
	shared := map[string]int{}
	for _, label := range labels {
		shared[label]++
	}
	for i, label := range labels {
		if shared[label] > 1 {
			labels[i] = paths[i]
		}
	}
	return labels
}

func startSavedBackendFolderAccess(host *workspace.Service) {
	if host == nil {
		return
	}
	settings, err := host.GetSettings()
	if err != nil {
		return
	}
	startFolderAccessIfReady(nativeui.ProfilePluginEnabled(host.UserDataDir(), "genui"), settings)
}

func startFolderAccessIfReady(genuiEnabled bool, settings workspace.Settings) {
	if !genuiEnabled {
		return
	}
	if settings.GenUI.SavedBackend() == "" {
		return
	}
	startFolderAccess()
}

func portraitWindow(win *mygo.Window) *nativeui.Window {
	if w := nativeui.WindowFor(win); w != nil {
		return w
	}
	return nativeui.FrontWindow()
}

const (
	genUIMenuID        = "view.genui"
	checkUpdatesMenuID = "app.checkUpdates"
)

func toNativeUpdateState(snap appupdate.Snapshot) nativeupdate.State {
	return nativeupdate.State{
		Phase:             nativeupdate.Phase(snap.Phase),
		CurrentVersion:    snap.CurrentVersion,
		Version:           snap.Version,
		Notes:             snap.Notes,
		Downloaded:        snap.Downloaded,
		Total:             snap.Total,
		CheckedAt:         snap.CheckedAt,
		RepeatUpToDate:    snap.RepeatUpToDate,
		RolledBackVersion: snap.RolledBackVersion,
		ErrorSummary:      snap.ErrorSummary,
		ErrorDetail:       snap.ErrorDetail,
		ReleasesURL:       snap.ReleasesURL,
		HasCandidate:      snap.HasCandidate,
		DownloadFailed:    snap.DownloadFailed,
	}
}

func newUpdateController(svc *appupdate.Service) nativeupdate.Controller {
	return nativeupdate.Controller{
		State: func() nativeupdate.State {
			return toNativeUpdateState(svc.Snapshot())
		},
		Subscribe: func(fn func(nativeupdate.State)) func() {
			return svc.Subscribe(func(snap appupdate.Snapshot) {
				fn(toNativeUpdateState(snap))
			})
		},
		Check: func() {
			go svc.CheckManual(context.Background())
		},
		Download: func() {
			go svc.Download(context.Background())
		},
		Cancel:  svc.CancelDownload,
		Restart: func() { svc.Restart() },
		OpenReleases: func() {
			url := strings.TrimSpace(svc.Snapshot().ReleasesURL)
			if url == "" {
				url = appupdate.DefaultReleasesURL
			}
			if err := openExternalURL(url); err != nil {
				log.Printf("markgogo: open releases page: %v", err)
			}
		},
	}
}

func runOnMain(fn func()) {
	if mygo.App.IsReady() {
		mygo.RunOnMain(fn)
		return
	}
	fn()
}

func readAutoCheckOnMain(host *workspace.Service) bool {
	if host == nil {
		return false
	}
	if !mygo.App.IsReady() {
		return nativeui.ProfileAutoUpdateCheckEnabled(host.UserDataDir())
	}
	ch := make(chan bool, 1)
	mygo.RunOnMain(func() {
		ch <- nativeui.ProfileAutoUpdateCheckEnabled(host.UserDataDir())
	})
	return <-ch
}

func shouldAutoCheckOnOpen(snap appupdate.Snapshot) bool {
	switch snap.Phase {
	case appupdate.PhaseIdle, appupdate.PhaseUpToDate:
		return true
	case appupdate.PhaseError:
		return !snap.DownloadFailed
	default:
		return false
	}
}

func deliverRollbackToast(w *nativeui.Window, version string) {
	if w == nil || version == "" {
		return
	}
	w.NotifyAsync(portrait.ToastSpec{
		ID:     "appupdate-rollback-" + version,
		Tone:   portrait.Resolve(portrait.DefaultSpace, false).Tones.Warning,
		Title:  "Update " + version + " failed to start and was rolled back",
		Action: "Details",
		OnAction: func(kb bool) {
			w.OpenSettings(nativeupdate.PageID, kb)
		},
	})
}

func registerWindowUpdater(w *nativeui.Window, svc *appupdate.Service) {
	if w == nil || svc == nil {
		return
	}
	pendingRollbackMu.Lock()
	rolledBack := pendingRollbackVersion
	pendingRollbackVersion = ""
	pendingRollbackMu.Unlock()
	if rolledBack != "" {
		deliverRollbackToast(w, rolledBack)
	}
	w.SetUpdateCommand(func() {
		snap := svc.Snapshot()
		if snap.Phase == appupdate.PhaseReady {
			svc.Restart()
			return
		}
		w.OpenSettings(nativeupdate.PageID, false)
		if shouldAutoCheckOnOpen(snap) {
			go svc.CheckManual(context.Background())
		}
	}, func() string {
		return appupdate.CommandLabel(svc.Snapshot())
	})
}

func handleCheckUpdatesMenu(svc *appupdate.Service, win *mygo.Window, keyboard bool) {
	if svc != nil && svc.Snapshot().Phase == appupdate.PhaseReady {
		svc.Restart()
		return
	}
	if w := portraitWindow(win); w != nil {
		w.OpenSettings(nativeupdate.PageID, keyboard)
	}
	if svc != nil && shouldAutoCheckOnOpen(svc.Snapshot()) {
		go svc.CheckManual(context.Background())
	}
}

func updateCheckUpdatesMenu(menu *mygo.Menu, snap appupdate.Snapshot) {
	label := appupdate.MenuLabel(snap)
	apply := func() {
		if menu != nil {
			if item := menu.ItemByID(checkUpdatesMenuID); item != nil && item.Label != label {
				item.SetLabel(label)
			}
		}
	}
	if !mygo.App.IsReady() {
		apply()
		return
	}
	mygo.RunOnMain(apply)
}

func notifyRolledBackUpdate(svc *appupdate.Service, notify func(version string)) {
	if svc == nil || notify == nil {
		return
	}
	if rolledBack := svc.TakeRolledBack(); rolledBack != "" {
		notify(rolledBack)
	}
}

func checkStartupUpdates(ctx context.Context, autoCheck bool, svc *appupdate.Service, notify func(appupdate.Snapshot)) {
	if !autoCheck || svc == nil {
		return
	}
	snap, shouldNotify := svc.CheckBackground(ctx)
	if shouldNotify && notify != nil {
		notify(snap)
	}
}

func startUpdaterAfterStart(host *workspace.Service, svc *appupdate.Service) {
	if svc == nil {
		return
	}
	notifyRolledBackUpdate(svc, func(version string) {
		runOnMain(func() {
			if w := nativeui.FrontWindow(); w != nil {
				deliverRollbackToast(w, version)
				return
			}
			pendingRollbackMu.Lock()
			pendingRollbackVersion = version
			pendingRollbackMu.Unlock()
		})
	})
	go func() {
		if updaterStartupDelay > 0 {
			time.Sleep(updaterStartupDelay)
		}
		autoCheck := readAutoCheckOnMain(host)
		checkStartupUpdates(context.Background(), autoCheck, svc, func(snap appupdate.Snapshot) {
			runOnMain(func() {
				if w := nativeui.FrontWindow(); w != nil {
					w.NotifyAsync(portrait.ToastSpec{
						ID:     "appupdate-available-" + snap.Version,
						Tone:   portrait.Resolve(portrait.DefaultSpace, false).Tones.Accent,
						Title:  "Mark Go Go " + snap.Version + " is available",
						Action: "View Update",
						OnAction: func(kb bool) {
							w.OpenSettings(nativeupdate.PageID, kb)
						},
					})
				}
			})
		})
	}()
}

func updateGenUIMenu(menu *mygo.Menu, enabled bool) {
	if !mygo.App.IsReady() {
		if menu != nil {
			if item := menu.ItemByID(genUIMenuID); item != nil && item.IsEnabled() != enabled {
				item.SetEnabled(enabled)
			}
		}
		return
	}
	mygo.RunOnMain(func() {
		if menu != nil {
			if item := menu.ItemByID(genUIMenuID); item != nil && item.IsEnabled() != enabled {
				item.SetEnabled(enabled)
			}
		}
	})
}

func rebuildExportMenu(host *workspace.Service) {
	if host == nil || !mygo.App.IsReady() {
		return
	}
	mygo.RunOnMain(func() {
		if !mygo.App.IsReady() {
			return
		}
		mygo.App.SetMenu(buildMenu(host, nativeui.ProfilePluginEnabled(host.UserDataDir(), "genui")))
		nativeui.ResetAllMenuStates()
	})
}

func buildMenu(host *workspace.Service, genuiEnabled bool) *mygo.Menu {
	return buildMenuWithUpdates(host, genuiEnabled, activeUpdateService)
}

func buildMenuWithUpdates(host *workspace.Service, genuiEnabled bool, updates *appupdate.Service) *mygo.Menu {
	withWindow := func(run func(*nativeui.Window)) func(*mygo.MenuItem, *mygo.Window) {
		return func(_ *mygo.MenuItem, win *mygo.Window) {
			if w := portraitWindow(win); w != nil {
				run(w)
			}
		}
	}
	withWindowKeyboard := func(run func(*nativeui.Window, bool)) func(*mygo.MenuItem, *mygo.Window, bool) {
		return func(_ *mygo.MenuItem, win *mygo.Window, keyboard bool) {
			if w := portraitWindow(win); w != nil {
				run(w, keyboard)
			}
		}
	}
	recent := recentItems(host)
	keepDarkSupported := supportsPDFBackground()
	keepDarkTooltip := ""
	if !keepDarkSupported {
		keepDarkTooltip = "Requires macOS 13.3 or later"
	}
	pandocSubtitle := ""
	if host == nil || !nativeui.ProfilePandocStatus(host.UserDataDir()).Available {
		pandocSubtitle = "Requires Pandoc"
	}
	pandocItems := []*mygo.MenuItem{
		{ID: "export.markdown-docx", Label: "Word (.docx)…"},
		{ID: "export.markdown-pptx", Label: "PowerPoint (.pptx)…"},
		{ID: "export.markdown-epub", Label: "EPUB…"},
		{ID: "export.markdown-rtf", Label: "RTF…"},
		{ID: "export.markdown-latex", Label: "LaTeX…"},
	}
	for _, item := range pandocItems {
		formatID := strings.TrimPrefix(item.ID, "export.")
		item.Subtitle = pandocSubtitle
		item.ClickWithKeyboard = withWindowKeyboard(func(w *nativeui.Window, keyboard bool) { w.ExportMarkdown(formatID, keyboard) })
	}
	exportItems := []*mygo.MenuItem{
		{Label: "HTML…", ClickWithKeyboard: withWindowKeyboard(func(w *nativeui.Window, keyboard bool) { w.ExportMarkdown("markdown-html", keyboard) })},
		{Label: "PDF…", ClickWithKeyboard: withWindowKeyboard(func(w *nativeui.Window, keyboard bool) { w.ExportMarkdown("markdown-pdf", keyboard) })},
		mygo.Separator(),
	}
	exportItems = append(exportItems, pandocItems...)
	exportItems = append(exportItems, mygo.Separator(),
		&mygo.MenuItem{ID: "export.readerNotes", Label: "Include Reader Notes", Type: mygo.MenuItemCheckbox, Checked: host != nil && nativeui.ProfileReaderNotesEnabled(host.UserDataDir()), Click: withWindow(func(w *nativeui.Window) {
			value := "on"
			if w.IncludeReaderNotes() {
				value = "off"
			}
			w.SetPreference(nativeui.ReaderNotesPreference, value)
		})},
		&mygo.MenuItem{ID: "export.keepDarkPDF", Label: "Keep Dark Theme for PDF", Type: mygo.MenuItemCheckbox, Checked: host != nil && nativeui.ProfileKeepDarkPDFEnabled(host.UserDataDir()), Disabled: !keepDarkSupported, ToolTip: keepDarkTooltip, Click: withWindow(func(w *nativeui.Window) {
			value := "on"
			if w.KeepDarkPDFEnabled() {
				value = "off"
			}
			w.SetPreference(nativeui.KeepDarkPDFPreference, value)
		})},
	)
	var updateSnap appupdate.Snapshot
	if updates != nil {
		updateSnap = updates.Snapshot()
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			{ID: checkUpdatesMenuID, Label: appupdate.MenuLabel(updateSnap), ClickWithKeyboard: func(_ *mygo.MenuItem, win *mygo.Window, keyboard bool) {
				handleCheckUpdatesMenu(updates, win, keyboard)
			}},
			mygo.Separator(),
			{Label: "Settings…", Accelerator: "CmdOrCtrl+,", ClickWithKeyboard: withWindowKeyboard(func(w *nativeui.Window, keyboard bool) { w.OpenSettings("", keyboard) })},
			mygo.Separator(), {Role: mygo.RoleServices}, mygo.Separator(), {Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(), {Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleFileMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleNew}, {Label: "Open…", Accelerator: "CmdOrCtrl+O", ClickWithKeyboard: func(_ *mygo.MenuItem, win *mygo.Window, keyboard bool) {
				if w := portraitWindow(win); w != nil {
					w.OpenFiles(keyboard)
					return
				}
				go func() {
					if err := host.OpenFiles(desktop.WithWindow(context.Background(), win)); err != nil && !errors.Is(err, mygo.ErrCanceled) {
						log.Printf("markgogo: open files: %v", err)
					}
				}()
			}},
			{Label: "Open Folder…", Accelerator: "CmdOrCtrl+Shift+O", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				go func() { _, _ = host.PickFolder(desktop.WithWindow(context.Background(), win)) }()
			}},
			{Label: "Open Recent", Submenu: recent}, mygo.Separator(), {Role: mygo.RoleClose}, {Role: mygo.RoleSave}, {Role: mygo.RoleSaveAs}, {Role: mygo.RoleDuplicate}, {Role: mygo.RoleRename}, {Role: mygo.RoleMoveTo}, {Role: mygo.RoleRevert},
			mygo.Separator(), {Label: "Export", Submenu: exportItems},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu, Submenu: []*mygo.MenuItem{
			{Label: "Command Bar…", Accelerator: "CmdOrCtrl+K", ClickWithKeyboard: withWindowKeyboard(func(w *nativeui.Window, keyboard bool) { w.OpenCommandBar(keyboard) })}, mygo.Separator(),
			{Label: "Toggle Edit / Source", Accelerator: "CmdOrCtrl+E", Click: withWindow(func(w *nativeui.Window) { w.ToggleMode() })},
			{ID: nativeui.FocusMenuID, Label: "Toggle Focus Mode", Type: mygo.MenuItemCheckbox, Disabled: true, Accelerator: "CmdOrCtrl+Shift+F", Click: withWindow(func(w *nativeui.Window) { w.ToggleFocusMode() })},
			{ID: genUIMenuID, Label: "GenUI", Disabled: !genuiEnabled, Type: mygo.MenuItemRadio, Click: withWindow(func(w *nativeui.Window) { w.SetMode("genui") })},
			mygo.Separator(),
			{Label: "Toggle Sidebar", Accelerator: "CmdOrCtrl+0", Click: withWindow(func(w *nativeui.Window) { w.ToggleSidebar() })},
			{ID: nativeui.ResearchMenuID, Label: "Toggle Research", Disabled: true, Accelerator: "CmdOrCtrl+Alt+0", Click: withWindow(func(w *nativeui.Window) { w.ToggleResearch() })},
			mygo.Separator(),
			{Label: "Appearance…", ClickWithKeyboard: withWindowKeyboard(func(w *nativeui.Window, keyboard bool) { w.OpenSettings("appearance", keyboard) })},
			{Label: "Checkpoints…", Click: withWindow(func(w *nativeui.Window) { w.OpenCheckpoints() })},
			mygo.Separator(), {Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
		{Label: "Help", Submenu: []*mygo.MenuItem{{Label: "Keyboard Shortcuts", ClickWithKeyboard: withWindowKeyboard(func(w *nativeui.Window, keyboard bool) { w.OpenSettings("shortcuts", keyboard) })}}},
	})
}
