package nativeui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Bayern99/mark-go-go/internal/desktop"
	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type openDocument struct {
	returnToGenUI        bool
	crumbPath, crumbRoot string
	crumbs               []workspace.Crumb
	source               *nativeeditor.Document
	tokensBound          bool
	readingPreferenceKey string
	scrollRestore        uint64
	lastScrollY          float32
	scrollYPublished     bool
	published            uint64
	reloadVersion        int
	outlineVersion       uint64
	sections             []workspace.Section
}

type Window struct {
	host                     *workspace.Service
	win                      *mygo.Window
	uiCtx                    *ui.Context
	ctx                      context.Context
	cancel                   context.CancelFunc
	snapshot                 workspace.WorkspaceSnapshot
	documents                map[string]*openDocument
	focusSource              bool
	focusSourceTick          *ui.Signal[uint64]
	failure                  string
	toasts                   []portrait.ToastSpec
	notices                  []toastNotice
	noticeMu                 sync.Mutex
	toastTick                *ui.Signal[uint64]
	onDraw                   []func()
	drawMu                   sync.Mutex
	onDrawTick               *ui.Signal[uint64]
	shell                    Shell
	state                    *ShellState
	editorTokens             *ui.Signal[portrait.EditorTokens]
	slots                    Slots
	navigation               workspace.NavSnapshot
	search                   workspace.NavSearchResult
	recents                  []workspace.RecentWorkspace
	changed                  []func()
	onExportPreferenceChange []func()
	preferences              *preferenceStore
	pendingReveal            *workspace.DocReveal
	menuKnown                bool
	menuSig                  menuSignature
	prefCacheStore           *preferenceStore
	prefCacheVer             uint64
	prefCacheReady           bool
	readingSize              float32
	codeSize                 float32
	readingWidth             float32
	lineNumbers              bool
	appearance               portrait.Appearance
	feynmanOn                bool
	gitOn                    bool
	genuiOn                  bool
	pandocReady              bool
	pandocDir                string
	pandocVer                uint64
	pandocText               string
	pandocDetail             string
	spaces                   map[string]string
	spacesStore              *preferenceStore
	spacesPrefVer            uint64
	spacesRoot               string
	spacesWorkspaces         []string
	spacesRecents            []string
	dialog                   *windowDialog
	dialogSig                *ui.Signal[*windowDialog]
	dialogTick               *ui.Signal[uint64]
	alerts                   []*windowDialog
	focusReturn              ui.Element
	closing                  map[string]bool
	sceneFolders             []workspace.NavEntry
	sceneSpace               portrait.Space
	sceneDark                bool
	sceneThemeSet            bool
	actionsReady             bool
	cachedActions            Actions
	cachedDocSlot            func()
	activeDocTick            *ui.Signal[uint64]
	savedSplits              windowSplitSizes
}

var (
	windowRegistry = map[*mygo.Window]*Window{}
	windowOrder    []*mygo.Window
	windowSequence atomic.Uint64
)

var AfterWorkspaceChange func()

func WindowFor(native *mygo.Window) *Window {
	return windowRegistry[native]
}

func FrontWindow() *Window {
	if w := WindowFor(mygo.FocusedWindow()); w != nil {
		return w
	}
	for i := len(windowOrder) - 1; i >= 0; i-- {
		if w := WindowFor(windowOrder[i]); w != nil {
			return w
		}
	}
	return nil
}

func ResetAllMenuStates() {
	for _, w := range windowRegistry {
		if w != nil {
			w.menuKnown = false
			w.updateMenu()
		}
	}
}

func (w *Window) OnExportPreferenceChange(fn func()) {
	if w == nil || fn == nil {
		return
	}
	w.onExportPreferenceChange = append(w.onExportPreferenceChange, fn)
}

func (w *Window) notifyExportPreferenceChange() {
	if w == nil {
		return
	}
	for _, fn := range w.onExportPreferenceChange {
		fn()
	}
}

func (w *Window) defaultTones() portrait.ToneScale {
	if w != nil && w.uiCtx != nil {
		return tokensPeek(w.uiCtx).Tones
	}
	return portrait.Resolve(portrait.DefaultSpace, false).Tones
}

func (w *Window) ensureState() {
	if w.editorTokens == nil {
		w.editorTokens = ui.NewSignal(portrait.EditorFor(16, 13, portrait.DefaultReadingWidth))
	}
	if w.dialogSig == nil {
		w.dialogSig = ui.NewSignal(w.dialog)
	}
	if w.dialogTick == nil {
		w.dialogTick = ui.NewSignal(uint64(0))
	}
	if w.toastTick == nil {
		w.toastTick = ui.NewSignal(uint64(0))
	}
	if w.onDrawTick == nil {
		w.onDrawTick = ui.NewSignal(uint64(0))
	}
	if w.activeDocTick == nil {
		w.activeDocTick = ui.NewSignal(uint64(0))
	}
	if w.focusSourceTick == nil {
		w.focusSourceTick = ui.NewSignal(uint64(0))
	}
	if w.state == nil {
		w.state = NewShellState(Model{})
	}
}

func (w *Window) EditorTokens() ui.Reader[portrait.EditorTokens] {
	w.ensureState()
	return w.editorTokens
}

func (w *Window) setFailure(msg string) {
	w.failure = msg
	if w.state != nil {
		w.state.Message.Set(w.effectiveMessage())
	}
}

func (w *Window) effectiveMessage() string {
	if w.failure != "" {
		return w.failure
	}
	if w.store().visualPhase() == visualFailed {
		return "Display preferences couldn’t be saved. Your choices still apply in this session."
	}
	return ""
}

func (w *Window) ShowHome() {
	if w == nil {
		return
	}
	if err := w.publish(w.snapshot.ActiveID, 0); err != nil {
		w.setFailure(err.Error())
		return
	}
	w.menuKnown = false
	if w.snapshot.Page == workspace.WindowPageHome && w.shell.isSettingsOpen() {
		w.shell.closeSettings()
		w.shell.settingsReturnFocus = ui.Element{}
	}
	go w.action(func() error { return w.host.ShowHome(w.ctx) })
}

func (w *Window) Resume() {
	if w == nil {
		return
	}
	go w.action(func() error { return w.host.Resume(w.ctx) })
}

func (w *Window) OpenSettings(tab string, _ bool) {
	if w == nil {
		return
	}
	w.shell.OpenSettings(tab)
}

func (w *Window) OpenCheckpoints() {
	if w == nil || !w.PluginEnabled("git") {
		return
	}
	w.shell.setCheckpoints(true)
}

func (w *Window) OpenCommandBar(keyboard bool) {
	if w == nil {
		return
	}
	if keyboard {
		w.shell.commandShortcut = true
		if w.shell.state != nil {
			w.shell.toggleCommand(w.shell.actions)
			w.shell.commandShortcut = false
		}
	} else {
		w.shell.command.transition(commandOpening)
	}
}

func (w *Window) ToggleSidebar() {
	if w == nil {
		return
	}
	var width float32
	if w.win != nil {
		ww, _ := w.win.ContentSize()
		width = float32(ww)
	} else if w.uiCtx != nil {
		width = w.uiCtx.Size().Peek().Width
	}
	w.shell.toggleSidebar(width)
	w.shell.sidebarInstant = true
	w.shell.leftKeys.Flip()
	w.shell.rightKeys.Flip()
	if width >= sidebarDocksAt {
		if w.shell.hideSidebar {
			w.setPreference(sidebarHiddenPreference, "on")
		} else {
			w.setPreference(sidebarHiddenPreference, "")
		}
	}
}

func (w *Window) ToggleResearch() {
	if w == nil || !w.canToggleResearch() {
		return
	}
	var width float32
	if w.win != nil {
		ww, _ := w.win.ContentSize()
		width = float32(ww)
	} else if w.uiCtx != nil {
		width = w.uiCtx.Size().Peek().Width
	} else {
		return
	}
	w.shell.syncResearchPreference(w.Preference(researchHiddenPreference))
	w.shell.toggleResearch(width, Actions{SetPreference: w.setPreference})
	w.shell.leftKeys.Flip()
	w.shell.rightKeys.Flip()
}

func (w *Window) SetSpace(name string) {
	if w == nil {
		return
	}
	w.setPreference(spacePreference+w.snapshot.Root, name)
}

func (w *Window) SetAppearance(a portrait.Appearance) {
	if w == nil {
		return
	}
	w.setPreference(appearancePreference, string(a))
}

const (
	spacePreference      = "mgo.space:"
	appearancePreference = "mgo.appearance"
)

func NewWindow(host *workspace.Service, opts mygo.WindowOptions, extensions ...func(*Window) Panels) *mygo.Window {
	return NewWindowWithPlates(host, opts, nil, extensions...)
}

func NewWindowWithPlates(host *workspace.Service, opts mygo.WindowOptions, plateStore *plates.Store, extensions ...func(*Window) Panels) *mygo.Window {
	w := &Window{host: host, documents: make(map[string]*openDocument)}
	w.ensureState()
	w.shell.Plates = plateStore
	w.shell.WindowID = "window-" + strconv.FormatUint(windowSequence.Add(1), 10)
	opts.Content = ui.View(w.View)
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.TrafficLightPosition = &mygo.Point{X: 16, Y: 21}
	}
	mygo.RunOnMain(func() {
		if err := portrait.RegisterFonts(); err != nil {
			w.setFailure(err.Error())
		}
		w.preferences = preferencesFor(host.UserDataDir())
		if w.preferences.loadError != nil {
			w.setFailure(w.preferences.loadError.Error())
		}
		w.win = mygo.NewWindow(opts)
		w.ctx, w.cancel = context.WithCancel(desktop.WithWindow(context.Background(), w.win))
		workspace.WorkspaceChanged.Listen(w.win, func(snapshot workspace.WorkspaceSnapshot) {
			if snapshot.HomePresentationPending {
				w.shell.holdHomeWorkspaceEntry()
			}
			w.refresh()
			if AfterWorkspaceChange != nil {
				AfterWorkspaceChange()
			}
		})
		workspace.DocumentReloaded.Listen(w.win, w.reload)
		workspace.DocumentPresented.Listen(w.win, func(id string) {
			w.refresh()
			if w.snapshot.Page == workspace.WindowPageWorkspace && w.snapshot.ActiveID == id && w.Source() != nil {
				w.presentWorkspace()
			}
		})
		workspace.WorkspacePresented.Listen(w.win, func(presented workspace.WorkspacePresentation) {
			w.refresh()
			if w.snapshot.Page == workspace.WindowPageWorkspace && fsutil.SameRoot(w.snapshot.Root, presented.Root) {
				if presented.Origin == workspace.SwitchFromHome && w.shell.isSettingsOpen() && w.snapshot.ActiveID == "" {
					w.shell.clearHomeWorkspaceEntry()
					return
				}
				if presented.Origin != workspace.PresentInWorkspace {
					w.shell.queueHomeWorkspaceEntry()
				}
				w.shell.setHideSidebar(false)
				w.shell.setOutline(false)
				if width, _ := w.win.ContentSize(); width < sidebarDocksAt {
					w.shell.showDrawer(drawerNavigation)
				}
				w.presentWorkspace()
			}
		})
		w.listenForCommands()
		w.win.OnFocus(func() {
			w.menuKnown = false
			w.updateMenu()
			if AfterWorkspaceChange != nil {
				AfterWorkspaceChange()
			}
		})
		w.win.OnShow(w.refresh)
		workspace.NavigationChanged.Listen(w.win, func(n workspace.NavSnapshot) {
			if n.Root == w.snapshot.Root {
				w.navigation = n
				if w.state != nil {
					w.state.Navigation.Set(cloneNavSnapshot(n))
				}
			}
		})
		workspace.SearchReady.Listen(w.win, func(r workspace.NavSearchResult) {
			if r.Root == w.snapshot.Root && r.Query == strings.TrimSpace(w.shell.searchQuery(r.Root)) {
				w.search = r
				if w.state != nil {
					w.state.Search.Set(cloneSearchResult(r))
				}
			}
		})
		workspace.DocumentRevealed.Listen(w.win, func(r workspace.DocReveal) { w.pendingReveal = &r; w.applyReveal() })
		for _, attach := range extensions {
			w.install(attach(w))
		}
		w.preferences.windows[w] = true
		windowRegistry[w.win] = w
		windowOrder = append(windowOrder, w.win)
		stopFlush := mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if e.SessionEnding {
				_ = w.FlushPreferences()
			}
		})
		w.win.OnClosed(func() {
			stopFlush()
			if len(w.preferences.windows) == 1 {
				_ = w.FlushPreferences()
			}
			w.shell.releasePlates()
			w.shell.clearSceneryFade()
			if w.shell.Plates != nil {
				w.shell.Plates.ReleaseWindow(w.shell.WindowID)
			}
			if w.cancel != nil {
				w.cancel()
			}
			delete(w.preferences.windows, w)
			if p := w.preferences; len(p.windows) == 0 && preferenceStores[p.dir] == p {
				delete(preferenceStores, p.dir)
			}
			delete(windowRegistry, w.win)
			windowOrder = slices.DeleteFunc(windowOrder, func(native *mygo.Window) bool { return native == w.win })
		})
		w.RefreshPandoc()
	})
	if w.win == nil {
		w.win = mygo.NewWindow(opts)
	}
	return w.win
}

func (w *Window) refresh() {
	if w.host == nil {
		return
	}
	next, err := w.host.Snapshot(w.ctx)
	if err != nil {
		return
	}
	if w.snapshot.ActiveID != next.ActiveID {
		w.requestSourceFocus()
	}
	rootChanged := w.snapshot.ID == "" || next.Root != w.snapshot.Root
	if next.Page == workspace.WindowPageHome && w.snapshot.Page != workspace.WindowPageHome && w.shell.isSettingsOpen() {
		w.shell.closeSettings()
		w.shell.settingsReturnFocus = ui.Element{}
	}
	w.snapshot = next
	if rootChanged {
		w.navigation, _ = w.host.NavSnapshot(w.ctx)
		w.search, _ = w.host.SetFilter(w.ctx, w.shell.queries[next.Root])
		w.recents, _ = w.host.RecentWorkspaces(w.ctx)
	}
	for i := range w.snapshot.Documents {
		doc := &w.snapshot.Documents[i]
		if doc.ViewMode == "" && doc.Path != "" {
			doc.ViewMode = w.Preference("mgo.viewMode:" + doc.Path)
		}
		if doc.ViewMode == "" {
			doc.ViewMode = w.Preference(defaultViewPreference)
		}
		if doc.ViewMode != "markdown" && doc.ViewMode != "genui" {
			doc.ViewMode = "preview"
		}
	}
	for id := range w.documents {
		if !slices.ContainsFunc(next.Documents, func(info workspace.DocumentInfo) bool { return info.ID == id }) {
			delete(w.documents, id)
			delete(w.shell.scrolls, "outline:"+id)
			delete(w.shell.openCheckpoints, id)
			delete(w.shell.selectedOutline, id)
		}
	}
	w.ensureState()
	if id := next.ActiveID; id != "" && w.documents[id] == nil {
		snap, err := w.host.Load(w.ctx, id)
		if err != nil {
			w.setFailure(err.Error())
			return
		}
		d := nativeeditor.New(snap.Text)
		d.SetEditorTokens(w.editorTokens.Get)
		d.SetScrollY(snap.ScrollY)
		w.documents[id] = &openDocument{
			source:           d,
			tokensBound:      true,
			published:        d.Version(),
			reloadVersion:    snap.Version,
			scrollRestore:    snap.State.ScrollRestore,
			lastScrollY:      snap.ScrollY,
			scrollYPublished: true,
		}
		w.activeDocTick.Update(func(v uint64) uint64 { return v + 1 })
	}
	for _, info := range next.Documents {
		if d := w.documents[info.ID]; d != nil {
			directory := ""
			if info.Path != "" {
				directory = filepath.Dir(info.Path)
			}
			d.source.SetImageDirectory(directory)
			if info.ScrollRestore != 0 && d.scrollRestore != info.ScrollRestore {
				d.scrollRestore = info.ScrollRestore
				d.source.SetScrollY(info.RestoredScrollY)
				d.lastScrollY = info.RestoredScrollY
				d.scrollYPublished = true
			}
		}
	}
	if doc := w.Active(); doc.ID != "" && w.documents[doc.ID] != nil {
		open := w.documents[doc.ID]
		key := doc.Path
		if key == "" {
			key = doc.ID
		}
		if open.readingPreferenceKey != key {
			open.readingPreferenceKey = key
			open.source.SetReadingPreferences(w.Preference("mgo.folds:"+key), w.Preference("mgo.table-widths:"+key), func(name, value string) { w.setPreference("mgo."+name+":"+key, value) })
		}
	}
	if doc := w.Active(); doc.ID != "" && w.documents[doc.ID] != nil {
		if mode := w.viewMode(doc); mode != "genui" {
			w.documents[doc.ID].source.SetMode(nativeeditor.Mode(mode))
		}
	}
	w.applyReveal()
	for _, notify := range w.changed {
		notify()
	}
	for _, info := range next.Documents {
		if d := w.documents[info.ID]; d != nil && !info.Edited && !info.Conflict && d.published == d.source.Version() {
			d.source.MarkSaved()
		}
	}
	w.syncSignals()
	w.updateMenu()
}

func (w *Window) requestSourceFocus() {
	w.focusSource = true
	if w.focusSourceTick != nil {
		w.focusSourceTick.Update(func(v uint64) uint64 { return v + 1 })
	}
}

func (w *Window) reload(s workspace.Snapshot) {
	if d := w.documents[s.ID]; d != nil && s.Version > d.reloadVersion {
		d.source.Reload(s.Text)
		d.reloadVersion, d.published = s.Version, d.source.Version()
		w.syncActiveDocumentState(s.ID)
		w.updateMenu()
	}
}

func (w *Window) publish(id string, attempt int) error {
	defer w.updateMenu()
	d := w.documents[id]
	if d == nil {
		return nil
	}
	if w.closing[id] {
		return nil
	}
	scrollY := d.source.ScrollY()
	if !d.scrollYPublished || scrollY != d.lastScrollY {
		if w.host != nil {
			w.host.SetDocumentScrollY(id, scrollY)
		}
		d.lastScrollY = scrollY
		d.scrollYPublished = true
	}
	if d.published == d.source.Version() {
		return nil
	}
	if w.host == nil {
		d.published = d.source.Version()
		return nil
	}
	var err error
	if attempt == 0 {
		err = w.host.Update(w.ctx, id, d.source.Source())
	} else {
		err = w.host.FlushQuit(w.ctx, id, d.source.Source(), attempt)
	}
	if err == nil {
		d.published = d.source.Version()
	}
	return err
}

func (w *Window) listenForCommands() {
	workspace.CommandRequested.Listen(w.win, w.command)
	workspace.QuitFailed.Listen(w.win, func(f workspace.QuitFailure) { w.showAlert(f.Title, f.Body, f.Keyboard) })
}

func (w *Window) command(cmd workspace.NativeCommand) {
	if cmd.Command == "flushQuit" {
		failure := ""
		for id := range w.documents {
			if err := w.publish(id, cmd.Attempt); err != nil {
				failure = err.Error()
				break
			}
		}
		go w.host.PrepareQuit(w.ctx, cmd.Attempt, failure)
		return
	}
	if w.snapshot.Page == workspace.WindowPageHome && cmd.Command != "closeWorkspace" {
		return
	}
	d := w.documents[cmd.ID]
	switch cmd.Command {
	case "undo", "redo":
		w.editCommand(cmd.Command, d)
	}
	if err := w.publish(cmd.ID, 0); err != nil {
		w.setFailure(err.Error())
		return
	}
	switch cmd.Command {
	case "undo", "redo":
		w.updateMenu()
	case "save", "saveAs", "rename", "moveTo", "revert", "duplicate", "close", "closeWorkspace":
		if isCloseDialog(w.dialog) {
			return
		}
		switch cmd.Command {
		case "save":
			w.requestSave(cmd.ID, cmd.Keyboard)
		case "saveAs":
			go w.actionToast(func() error { return w.host.SaveAs(w.ctx, cmd.ID) }, portrait.ToastSpec{ID: "save:" + cmd.ID, Tone: w.defaultTones().Success, Title: "Saved"})
		case "rename":
			w.openRename(cmd.ID, cmd.Keyboard)
		case "moveTo":
			w.openMove(cmd.ID, cmd.Keyboard)
		case "revert":
			w.openRevert(cmd.ID, cmd.Keyboard)
		case "duplicate":
			go w.action(func() error { _, err := w.host.Duplicate(w.ctx, cmd.ID); return err })
		case "close":
			w.requestClose("closeDocument", "", []string{cmd.ID}, cmd.Keyboard)
		case "closeWorkspace":
			w.requestClose("closeWorkspace", "", nil, cmd.Keyboard)
		}
	}
}

func (w *Window) action(run func() error) {
	w.actionToast(run, portrait.ToastSpec{})
}

func (w *Window) Notify(spec portrait.ToastSpec) {
	if w == nil {
		return
	}
	w.toasts = append(w.toasts, spec)
	if w.toastTick != nil {
		w.toastTick.Update(func(v uint64) uint64 { return v + 1 })
	}
}

type toastNotice func() (portrait.ToastSpec, bool)

func (w *Window) notifyLater(notice toastNotice) {
	if w == nil {
		return
	}
	if native := w.Native(); native != nil {
		native.Update(func() { w.showNotice(notice) })
		return
	}
	if w.uiCtx != nil {
		w.uiCtx.Post(func() { w.showNotice(notice) })
		return
	}
	w.noticeMu.Lock()
	w.notices = append(w.notices, notice)
	w.noticeMu.Unlock()
}

func (w *Window) showNotice(notice toastNotice) {
	if spec, ok := notice(); ok {
		w.Notify(spec)
	}
}

func (w *Window) showNotices() {
	w.noticeMu.Lock()
	notices := w.notices
	w.notices = nil
	w.noticeMu.Unlock()
	for _, notice := range notices {
		w.showNotice(notice)
	}
}

func (w *Window) drainToasts() {
	w.showNotices()
	if len(w.toasts) == 0 {
		return
	}
	pending := w.toasts
	w.toasts = nil
	for _, spec := range pending {
		portrait.Notify(spec)
	}
}

func (w *Window) actionToast(run func() error, success portrait.ToastSpec) {
	w.runAction(run, success, nil)
}

func (w *Window) activateAsync(run func() error) {
	go w.runAction(run, portrait.ToastSpec{}, w.shell.pendingActivation)
}

func (w *Window) runAction(run func() error, success portrait.ToastSpec, intent *activationIntent) {
	err := run()
	w.applyOnDraw(func() {
		if err != nil && intent != nil && w.shell.pendingActivation == intent {
			w.shell.pendingActivation = nil
			w.shell.tabFocus = ""
			if w.shell.tabFocusSig != nil {
				w.shell.tabFocusSig.Set("")
			}
			w.shell.setDocumentCapsuleGroup("")
		}
		if err != nil && !errors.Is(err, mygo.ErrCanceled) {
			w.setFailure(err.Error())
		} else {
			w.setFailure("")
		}
		if err == nil && success.Title != "" {
			w.Notify(success)
		}
	})
}

func (w *Window) applyReveal() {
	r := w.pendingReveal
	if r != nil && r.ID == w.snapshot.ActiveID && w.Source() != nil {
		w.pendingReveal = nil
		w.Reveal(r.Offset)
	}
}

func (w *Window) presentWorkspace() {
	if w.shell.isSettingsOpen() {
		w.shell.closeSettings()
		w.shell.settingsReturnFocus = ui.Element{}
		w.shell.clearSceneryFade()
		w.shell.sceneryPhase = sceneryUnset
	}
	w.requestSourceFocus()
}

func (w *Window) openDropped(paths []string) error {
	var failures []error
	for _, path := range paths {
		info, err := os.Stat(path)
		if err == nil {
			switch {
			case info.IsDir():
				err = w.host.OpenWorkspace(w.ctx, path)
			case fsutil.MarkdownName(path):
				_, err = w.host.Open(w.ctx, path)
			default:
				err = fmt.Errorf("%s is not a Markdown file", filepath.Base(path))
			}
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (w *Window) openPath(path string, offset int) {
	w.activateAsync(func() error {
		doc, err := w.host.Open(w.ctx, path)
		if err != nil {
			return err
		}
		if offset >= 0 {
			return w.host.RevealDocument(doc.ID, offset)
		}
		return nil
	})
}

func (w *Window) syncPreferenceCache(store *preferenceStore) {
	if w.prefCacheReady && w.prefCacheStore == store && w.prefCacheVer == store.version {
		return
	}
	rs, _ := strconv.ParseFloat(store.values[readingSizePreference], 32)
	cs, _ := strconv.ParseFloat(store.values[codeSizePreference], 32)
	rw, _ := strconv.ParseFloat(store.values[readingWidthPreference], 32)
	if rs == 0 {
		rs = 16
	}
	if cs == 0 {
		cs = 13
	}
	if rw == 0 {
		rw = float64(portrait.DefaultReadingWidth)
	}
	w.readingSize = float32(rs)
	w.codeSize = float32(cs)
	w.readingWidth = float32(rw)
	w.lineNumbers = store.values[lineNumbersPreference] != "off"
	w.appearance = portrait.AppearanceNamed(store.values[appearancePreference])
	w.feynmanOn = pluginEnabled("feynman", store.values["mgo.plugin.feynman"])
	w.gitOn = pluginEnabled("git", store.values["mgo.plugin.git"])
	w.genuiOn = pluginEnabled("genui", store.values["mgo.plugin.genui"])
	w.prefCacheStore = store
	w.prefCacheVer = store.version
	w.prefCacheReady = true
}

func (w *Window) pandocStrings(dir string) (string, string) {
	ver := pandocCache.version.Load()
	if w.pandocReady && w.pandocDir == dir && w.pandocVer == ver {
		return w.pandocText, w.pandocDetail
	}
	status, checking, ver := profilePandocSnapshot(dir)
	w.pandocText = PandocStatusText(status, checking)
	w.pandocDetail = PandocStatusDetail(status, checking)
	w.pandocDir = dir
	w.pandocVer = ver
	w.pandocReady = true
	return w.pandocText, w.pandocDetail
}

func (w *Window) spacesMatchRoots() bool {
	if len(w.spacesWorkspaces) != len(w.snapshot.Workspaces) || len(w.spacesRecents) != len(w.recents) {
		return false
	}
	for i, root := range w.snapshot.Workspaces {
		if w.spacesWorkspaces[i] != root.Root {
			return false
		}
	}
	for i, recent := range w.recents {
		if w.spacesRecents[i] != recent.Root {
			return false
		}
	}
	return true
}

func (w *Window) spacesMap(store *preferenceStore) map[string]string {
	if w.spaces != nil && w.spacesStore == store && w.spacesPrefVer == store.version && w.spacesRoot == w.snapshot.Root && w.spacesMatchRoots() {
		return w.spaces
	}
	if w.spaces == nil {
		w.spaces = make(map[string]string, len(w.snapshot.Workspaces)+len(w.recents)+1)
	} else {
		clear(w.spaces)
	}
	w.spacesWorkspaces = w.spacesWorkspaces[:0]
	for _, root := range w.snapshot.Workspaces {
		w.spacesWorkspaces = append(w.spacesWorkspaces, root.Root)
		w.spaces[root.Root] = store.values[spacePreference+root.Root]
	}
	w.spacesRecents = w.spacesRecents[:0]
	for _, recent := range w.recents {
		w.spacesRecents = append(w.spacesRecents, recent.Root)
		w.spaces[recent.Root] = store.values[spacePreference+recent.Root]
	}
	w.spaces[w.snapshot.Root] = store.values[spacePreference+w.snapshot.Root]
	w.spacesStore = store
	w.spacesPrefVer = store.version
	w.spacesRoot = w.snapshot.Root
	return w.spaces
}

func (w *Window) syncSignals() {
	if w == nil {
		return
	}
	w.ensureState()
	w.syncEditorMode()
	store := w.store()
	w.syncPreferenceCache(store)
	w.editorTokens.Set(portrait.EditorFor(w.readingSize, w.codeSize, w.readingWidth))
	d := w.documents[w.snapshot.ActiveID]
	if d != nil {
		if !d.tokensBound {
			d.source.SetEditorTokens(w.editorTokens.Get)
			d.tokensBound = true
		}
		d.source.SetLineNumbers(w.lineNumbers)
	}
	pandocText, pandocDetail := w.pandocStrings(store.dir)
	var scrollY float32
	var crumbs []workspace.Crumb
	var returnToGenUI bool
	var sections []workspace.Section
	var docOffset int
	var hasOffset bool
	if d != nil {
		scrollY = d.source.ScrollY()
		doc := w.Active()
		if d.crumbPath != doc.Path || d.crumbRoot != doc.WorkspaceRoot {
			d.crumbPath, d.crumbRoot = doc.Path, doc.WorkspaceRoot
			d.crumbs = workspace.Breadcrumbs(doc.WorkspaceRoot, doc.Path)
		}
		returnToGenUI = d.returnToGenUI && w.genuiOn
		crumbs = d.crumbs
		if w.snapshot.Page == workspace.WindowPageWorkspace && w.shell.wantsSections() {
			if d.sections == nil || d.outlineVersion != d.source.Version() {
				d.sections = workspace.ExtractSections(d.source.Source())
				d.outlineVersion = d.source.Version()
			}
			sections = d.sections
			_, head := d.source.SelectionUTF16()
			docOffset = head
			hasOffset = true
		}
	}
	w.state.Apply(Model{
		ReturnToGenUI:     returnToGenUI,
		DocumentScrollY:   scrollY,
		DocumentOffset:    docOffset,
		HasDocumentOffset: hasOffset,
		Crumbs:            crumbs,
		Workspace:         w.snapshot,
		Navigation:        w.navigation,
		Sections:          sections,
		Recents:           w.recents,
		Search:            w.search,
		Feynman:           w.feynmanOn,
		Git:               w.gitOn,
		GenUI:             w.genuiOn,
		Message:           w.effectiveMessage(),
		Spaces:            w.spacesMap(store),
		Appearance:        w.appearance,
		Preferences:       store.values,
		PreferenceFile:    store.path(),
		PandocStatus:      pandocText,
		PandocDetail:      pandocDetail,
	})
}

func (w *Window) syncActiveDocumentState(docID string) {
	if w == nil || w.state == nil {
		return
	}
	d := w.documents[docID]
	if d == nil || docID != w.snapshot.ActiveID {
		return
	}
	w.state.DocumentScrollY.Set(d.source.ScrollY())
	if w.snapshot.Page == workspace.WindowPageWorkspace && w.shell.wantsSections() {
		if d.sections == nil || d.outlineVersion != d.source.Version() {
			d.sections = workspace.ExtractSections(d.source.Source())
			d.outlineVersion = d.source.Version()
		}
		w.state.Sections.Set(slices.Clone(d.sections))
		_, head := d.source.SelectionUTF16()
		w.state.DocumentOffset.Set(head)
		w.state.HasDocumentOffset.Set(true)
	}
	if err := w.publish(docID, 0); err != nil {
		w.setFailure(err.Error())
	}
}

func (w *Window) View() {
	if w.ctx == nil {
		return
	}
	c := ui.Current()
	w.uiCtx = c
	w.ensureState()
	c.SetMenuPresentation(ui.PopoverMenus)
	var onDrawRev uint64
	ui.Watch(func() uint64 {
		_ = w.onDrawTick.Get()
		onDrawRev++
		return onDrawRev
	}, func(_, prev uint64) {
		w.runOnDraw()
		if prev == 0 {
			if w.snapshot.ID == "" && w.host != nil {
				w.refresh()
			}
			w.syncSignals()
		}
	})
	if !w.shell.ready {
		w.shell.hideSidebar = w.Preference(sidebarHiddenPreference) == "on"
		w.shell.outline = w.Preference(sidebarViewPreference) == "outline"
		if v, err := strconv.ParseFloat(w.Preference(researchWidthPreference), 32); err == nil && v >= float64(portrait.Shell.ResearchMin) && v <= float64(portrait.Shell.ResearchMax) {
			w.shell.rightWidth = float32(v)
		}
		if v, err := strconv.ParseFloat(w.Preference(sidebarWidthPreference), 32); err == nil && v >= float64(portrait.Shell.SidebarMin) && v <= float64(portrait.Shell.SidebarMax) {
			w.shell.leftWidth = float32(v)
		}
		if v, err := strconv.ParseFloat(w.Preference(sidebarSplitPreference), 32); err == nil && v >= float64(portrait.Shell.Row) {
			w.shell.docsSplit = float32(v)
		}
	}
	w.shell.ensureSignals()
	w.savedSplits = w.windowSplitSizes()
	w.shell.onSplitCommit = w.commitSplitSizes
	w.shell.onSettingsChange = func(bool) { w.updateMenu() }

	if !w.actionsReady {
		w.initCachedActions()
	}

	var toastRev uint64
	ui.Watch(func() uint64 {
		_ = w.toastTick.Get()
		toastRev++
		return toastRev
	}, func(_, _ uint64) {
		c.Post(func() {
			if w.uiCtx == c {
				w.drainToasts()
			}
		})
	})
	ui.Watch(func() bool {
		return w.shell.outlineSig.Get() || w.shell.command.visibleReactive()
	}, func(want, _ bool) {
		if want {
			w.syncActiveDocumentState(w.snapshot.ActiveID)
		}
	})

	slots := w.slots
	slots.Document = w.cachedDocSlot
	w.shell.Mount(w.state, w.cachedActions, slots)
	w.DrawDialog()
}

type windowSplitSizes struct {
	sidebar, research, documents float32
}

func (w *Window) windowSplitSizes() windowSplitSizes {
	return windowSplitSizes{sidebar: w.shell.leftWidth, research: w.shell.rightWidth, documents: w.shell.docsSplit}
}

func (w *Window) commitSplitSizes() {
	before := w.savedSplits
	after := w.windowSplitSizes()
	w.savedSplits = after
	if before.research != 0 && before.research != after.research {
		w.setPreference(researchWidthPreference, strconv.Itoa(int(after.research)))
	}
	if before.sidebar != 0 && before.sidebar != after.sidebar {
		w.setPreference(sidebarWidthPreference, strconv.Itoa(int(after.sidebar)))
	}
	if before.documents != after.documents {
		w.setPreference(sidebarSplitPreference, strconv.Itoa(int(after.documents)))
	}
}

func (w *Window) keyboardInput() bool {
	if w.uiCtx != nil {
		return w.uiCtx.KeyboardInput()
	}
	return false
}

func (w *Window) initCachedActions() {
	noteHomeEntry := func() {
		if w.snapshot.Page == workspace.WindowPageHome {
			w.shell.noteHomeWorkspaceTrigger(w.keyboardInput())
		}
	}
	documentCommand := func(name string) func(string) {
		return func(id string) {
			w.command(workspace.NativeCommand{Command: name, ID: id, Keyboard: w.keyboardInput()})
		}
	}
	w.cachedDocSlot = func() {
		c := ui.Current()
		type activeDocKey struct {
			id   string
			tick uint64
		}
		ui.DynamicOn(func() activeDocKey {
			return activeDocKey{id: w.state.Workspace.Get().ActiveID, tick: w.activeDocTick.Get()}
		}, func(k activeDocKey) {
			d := w.documents[k.id]
			if d == nil {
				return
			}
			readOnly := func() bool {
				for _, doc := range w.state.Workspace.Get().Documents {
					if doc.ID == k.id {
						return doc.ReadOnly
					}
				}
				return false
			}
			type openingKey struct {
				enabled bool
				plate   *ui.Bitmap
			}
			ui.Watch(func() openingKey {
				return openingKey{enabled: w.shell.openingEnabledSig.Get(), plate: w.shell.openingPlateSig.Get()}
			}, func(ok, _ openingKey) {
				d.source.SetOpeningImage(ok.enabled, ok.plate)
			})
			field := d.source.ViewReadOnly(readOnly).Key(portrait.BoxKey(k.id)).Ref(&w.focusReturn).
				Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
			ui.Effect(func() {
				_ = w.focusSourceTick.Get()
				if w.focusSource {
					if !w.shell.focusedTab {
						field.Focus()
					}
					w.shell.focusedTab = false
					w.focusSource = false
				}
			})
			ui.Watch(func() int {
				_, head := d.source.SelectionUTF16()
				return head
			}, func(_, _ int) {
				w.syncActiveDocumentState(k.id)
			})
			field.ObserveInput(func(_ ui.InputEvent) {
				c.Post(func() { w.syncActiveDocumentState(k.id) })
			})
			field.OnFocus(func(bool) {
				w.updateMenu()
			})
		})
	}
	w.cachedActions = Actions{
		Drop: func(paths []string) {
			noteHomeEntry()
			go w.action(func() error { return w.openDropped(paths) })
		},
		RevealPath: func(path string) {
			if w.host != nil {
				if err := w.host.RevealPath(w.ctx, path); err != nil {
					w.setFailure(err.Error())
				}
			}
			w.shell.setOutline(false)
			w.shell.drillTo(w.snapshot.Root, path)
		},
		Activate: func(id string) {
			noteHomeEntry()
			if w.host == nil {
				return
			}
			w.activateAsync(func() error { return w.host.Activate(w.ctx, id) })
		},
		ActivateWorkspace: func(id string) {
			noteHomeEntry()
			if w.host == nil {
				return
			}
			go w.action(func() error { return w.host.ActivateWorkspace(w.ctx, id) })
		},
		ShowHome: w.ShowHome,
		Resume: func() {
			noteHomeEntry()
			w.Resume()
		},
		CloseDocument:  documentCommand("close"),
		CloseWorkspace: func(id string) { w.requestClose("closeRoot", id, nil, w.keyboardInput()) },
		OpenPath: func(path string, offset int) {
			noteHomeEntry()
			w.openPath(path, offset)
		},
		Reveal: w.Reveal, SetMode: w.SetMode,
		OpenFolder: func() {
			noteHomeEntry()
			go w.action(func() error { _, err := w.host.PickFolder(w.ctx); return err })
		},
		NewDocument: func() {
			noteHomeEntry()
			go w.action(func() error { _, err := w.host.New(w.ctx); return err })
		},
		OpenFiles: func() {
			noteHomeEntry()
			w.OpenFiles(w.keyboardInput())
		},
		Find: func() {
			if w.snapshot.Page == workspace.WindowPageWorkspace && w.win != nil {
				w.win.EditContent("find")
			}
		},
		Undo:           func() { w.command(workspace.NativeCommand{Command: "undo", ID: w.snapshot.ActiveID}) },
		Save:           documentCommand("save"),
		SaveAs:         documentCommand("saveAs"),
		Rename:         documentCommand("rename"),
		Move:           documentCommand("moveTo"),
		Revert:         documentCommand("revert"),
		ExportMarkdown: func(formatID string) { w.exportMarkdown(formatID, w.keyboardInput()) },
		RefreshPandoc:  w.RefreshPandoc,
		CommandFocus:   func() *ui.Element { return &w.focusReturn },
		OpenRecent: func(path string) {
			noteHomeEntry()
			go w.action(func() error { return w.host.OpenWorkspace(w.ctx, path) })
		},
		ToggleFolder: func(rel string) {
			if err := w.host.ToggleFolder(w.ctx, rel); err != nil {
				w.setFailure(err.Error())
			}
		},
		Filter: func(query string) {
			if w.host == nil {
				return
			}
			w.search, _ = w.host.SetFilter(w.ctx, query)
			if w.state != nil {
				w.state.Search.Set(cloneSearchResult(w.search))
			}
		},
		SetSpace:      func(name string) { w.setPreference(spacePreference+w.snapshot.Root, name) },
		SetAppearance: func(a portrait.Appearance) { w.setPreference(appearancePreference, string(a)) },
		SetPreference: w.setPreference, ResetPreferences: w.ResetPreferences, ResetPreferencePrefixes: w.ResetPreferencePrefixes,
		RevealPreferences: func() {
			if err := w.host.RevealPath(w.ctx, w.store().path()); err != nil {
				w.setFailure(err.Error())
			}
		},
		SetFeynman: func(value bool) { w.setPlugin("feynman", value) }, SetGit: func(value bool) { w.setPlugin("git", value) }, SetGenUI: func(value bool) { w.setPlugin("genui", value) },
		SaveConflict:   func(id string) { w.saveConflict(id, w.keyboardInput()) },
		RevertConflict: func(id string) { w.openRevert(id, w.keyboardInput()) },
	}
	w.actionsReady = true
}
