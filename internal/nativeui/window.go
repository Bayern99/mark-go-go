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
	"github.com/egoist/mygo/ui"
)

type openDocument struct {
	returnToGenUI        bool
	crumbPath, crumbRoot string
	crumbs               []workspace.Crumb
	source               *nativeeditor.Document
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
	host             *workspace.Service
	win              *mygo.Window
	ctx              context.Context
	cancel           context.CancelFunc
	snapshot         workspace.WorkspaceSnapshot
	documents        map[string]*openDocument
	focusSource      bool
	failure          string
	toasts           []portrait.ToastSpec
	notices          []toastNotice
	noticeMu         sync.Mutex
	onDraw           []func()
	drawMu           sync.Mutex
	shell            Shell
	slots            Slots
	navigation       workspace.NavSnapshot
	search           workspace.NavSearchResult
	recents          []workspace.RecentWorkspace
	changed          []func()
	preferences      *preferenceStore
	pendingReveal    *workspace.DocReveal
	menuKnown        bool
	menuSig          menuSignature
	prefCacheStore   *preferenceStore
	prefCacheVer     uint64
	prefCacheReady   bool
	readingSize      float32
	codeSize         float32
	readingWidth     float32
	lineNumbers      bool
	appearance       portrait.Appearance
	feynmanOn        bool
	gitOn            bool
	genuiOn          bool
	pandocReady      bool
	pandocDir        string
	pandocVer        uint64
	pandocText       string
	pandocDetail     string
	spaces           map[string]string
	spacesStore      *preferenceStore
	spacesPrefVer    uint64
	spacesRoot       string
	spacesWorkspaces []string
	spacesRecents    []string
	dialog           *windowDialog
	alerts           []*windowDialog
	focusReturn      ui.Handle
	closing          map[string]bool
	sceneFolders     []workspace.NavEntry
	viewKeyboard     bool
	actionsReady     bool
	cachedActions    Actions
	cachedDocSlot    func(*ui.Context)
	splitterStart    *windowSplitSizes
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

func (w *Window) ShowHome() {
	if w == nil {
		return
	}
	if err := w.publish(w.snapshot.ActiveID, 0); err != nil {
		w.failure = err.Error()
		return
	}
	w.menuKnown = false
	if w.snapshot.Page == workspace.WindowPageHome && w.shell.settingsOpen {
		w.shell.closeSettings()
		w.shell.settingsReturnFocus = nil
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
	if w.win != nil {
		w.win.Invalidate()
	}
}

func (w *Window) OpenCheckpoints() {
	if w == nil || !w.PluginEnabled("git") {
		return
	}
	w.shell.checkpoints = true
	if w.win != nil {
		w.win.Invalidate()
	}
}

func (w *Window) OpenCommandBar(keyboard bool) {
	if w == nil {
		return
	}
	if keyboard {
		w.shell.commandShortcut = true
	} else {
		w.shell.command.transition(commandOpening)
	}
	if w.win != nil {
		w.win.Invalidate()
	}
}

func (w *Window) ToggleSidebar() {
	if w == nil {
		return
	}
	width, _ := w.win.ContentSize()
	w.shell.toggleSidebar(float32(width))
	w.shell.sidebarInstant = true
	w.shell.leftKeys.Flip()
	w.shell.rightKeys.Flip()
	if float32(width) >= sidebarDocksAt {
		if w.shell.hideSidebar {
			w.setPreference(sidebarHiddenPreference, "on")
		} else {
			w.setPreference(sidebarHiddenPreference, "")
		}
	}
	if w.win != nil {
		w.win.Invalidate()
	}
}

func (w *Window) ToggleResearch() {
	if w == nil || w.win == nil || !w.canToggleResearch() {
		return
	}
	width, _ := w.win.ContentSize()
	w.shell.syncResearchPreference(w.Preference(researchHiddenPreference))
	w.shell.toggleResearch(float32(width), Actions{SetPreference: w.setPreference})
	w.shell.leftKeys.Flip()
	w.shell.rightKeys.Flip()
	w.win.Invalidate()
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
	w.shell.Plates = plateStore
	w.shell.WindowID = "window-" + strconv.FormatUint(windowSequence.Add(1), 10)
	opts.Content = ui.View(w.View)
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.TrafficLightPosition = &mygo.Point{X: 16, Y: 21}
	}
	mygo.RunOnMain(func() {
		if err := portrait.RegisterFonts(); err != nil {
			w.failure = err.Error()
		}
		w.preferences = preferencesFor(host.UserDataDir())
		if w.preferences.loadError != nil {
			w.failure = w.preferences.loadError.Error()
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
				if presented.Origin == workspace.SwitchFromHome && w.shell.settingsOpen && w.snapshot.ActiveID == "" {
					w.shell.clearHomeWorkspaceEntry()
					return
				}
				if presented.Origin != workspace.PresentInWorkspace {
					w.shell.queueHomeWorkspaceEntry()
				}
				w.shell.hideSidebar = false
				w.shell.outline = false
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
			}
		})
		workspace.SearchReady.Listen(w.win, func(r workspace.NavSearchResult) {
			if r.Root == w.snapshot.Root && r.Query == strings.TrimSpace(w.shell.searchQuery(r.Root)) {
				w.search = r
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
	})
	if w.win == nil {
		w.win = mygo.NewWindow(opts)
	}
	w.RefreshPandoc()
	return w.win
}

func (w *Window) refresh() {
	next, err := w.host.Snapshot(w.ctx)
	if err != nil {
		return
	}
	if w.snapshot.ActiveID != next.ActiveID {
		w.focusSource = true
	}
	rootChanged := w.snapshot.ID == "" || next.Root != w.snapshot.Root
	if next.Page == workspace.WindowPageHome && w.snapshot.Page != workspace.WindowPageHome && w.shell.settingsOpen {
		w.shell.closeSettings()
		w.shell.settingsReturnFocus = nil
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
			delete(w.shell.lists, "outline:"+id)
			delete(w.shell.openCheckpoints, id)
			delete(w.shell.selectedOutline, id)
		}
	}
	if id := next.ActiveID; id != "" && w.documents[id] == nil {
		snap, err := w.host.Load(w.ctx, id)
		if err != nil {
			w.failure = err.Error()
			return
		}
		d := nativeeditor.New(snap.Text)
		d.SetScrollY(snap.ScrollY)
		w.documents[id] = &openDocument{
			source:           d,
			published:        d.Version(),
			reloadVersion:    snap.Version,
			scrollRestore:    snap.State.ScrollRestore,
			lastScrollY:      snap.ScrollY,
			scrollYPublished: true,
		}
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
	w.updateMenu()
}

func (w *Window) reload(s workspace.Snapshot) {
	if d := w.documents[s.ID]; d != nil && s.Version > d.reloadVersion {
		d.source.Reload(s.Text)
		d.reloadVersion, d.published = s.Version, d.source.Version()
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
		w.host.SetDocumentScrollY(id, scrollY)
		d.lastScrollY = scrollY
		d.scrollYPublished = true
	}
	if d.published == d.source.Version() {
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
		w.failure = err.Error()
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
			go w.actionToast(func() error { return w.host.SaveAs(w.ctx, cmd.ID) }, portrait.ToastSpec{ID: "save:" + cmd.ID, Tone: portrait.Tones.Success, Title: "Saved"})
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

func (w *Window) actionToast(run func() error, success portrait.ToastSpec) {
	w.runAction(run, success, nil)
}

func (w *Window) activateAsync(run func() error) {
	go w.runAction(run, portrait.ToastSpec{}, w.shell.pendingActivation)
}

func (w *Window) runAction(run func() error, success portrait.ToastSpec, intent *activationIntent) {
	err := run()
	w.win.Update(func() {
		if err != nil && intent != nil && w.shell.pendingActivation == intent {
			w.shell.pendingActivation = nil
			w.shell.tabFocus, w.shell.documentCapsuleGroup = "", ""
		}
		w.failure = ""
		if err != nil && !errors.Is(err, mygo.ErrCanceled) {
			w.failure = err.Error()
		}
		if err == nil && success.Title != "" {
			w.toasts = append(w.toasts, success)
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
	if w.shell.settingsOpen {
		w.shell.closeSettings()
		w.shell.settingsReturnFocus = nil
		w.shell.clearSceneryFade()
		w.shell.sceneryPhase = sceneryUnset
	}
	w.focusSource = true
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
		rw = portrait.DefaultReadingWidth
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

func (w *Window) View(c *ui.Context) {
	if w.ctx == nil {
		return
	}
	w.runOnDraw()
	c.SetMenuPresentation(ui.PopoverMenus)
	if w.snapshot.ID == "" {
		w.refresh()
	}
	w.syncEditorMode()
	store := w.store()
	w.syncPreferenceCache(store)
	d := w.documents[w.snapshot.ActiveID]
	if d != nil {
		d.source.SetLineNumbers(w.lineNumbers)
	}
	pandocText, pandocDetail := w.pandocStrings(store.dir)
	model := Model{
		Workspace:      w.snapshot,
		Navigation:     w.navigation,
		Recents:        w.recents,
		Search:         w.search,
		Message:        w.failure,
		Feynman:        w.feynmanOn,
		Git:            w.gitOn,
		GenUI:          w.genuiOn,
		Spaces:         w.spacesMap(store),
		Appearance:     w.appearance,
		Preferences:    store.values,
		PreferenceFile: store.path(),
		PandocStatus:   pandocText,
		PandocDetail:   pandocDetail,
	}
	if store.visualPhase() == visualFailed && model.Message == "" {
		model.Message = "Display preferences couldn’t be saved. Your choices still apply in this session."
	}
	if d != nil {
		model.DocumentScrollY = d.source.ScrollY()
	}
	if d != nil {
		doc := w.Active()
		if d.crumbPath != doc.Path || d.crumbRoot != doc.WorkspaceRoot {
			d.crumbPath, d.crumbRoot = doc.Path, doc.WorkspaceRoot
			d.crumbs = workspace.Breadcrumbs(doc.WorkspaceRoot, doc.Path)
		}
		model.ReturnToGenUI = d.returnToGenUI && model.GenUI
		model.Crumbs = d.crumbs
	}
	if d != nil && w.snapshot.Page == workspace.WindowPageWorkspace && w.shell.wantsSections() {
		if d.sections == nil || d.outlineVersion != d.source.Version() {
			d.sections = workspace.ExtractSections(d.source.Source())
			d.outlineVersion = d.source.Version()
		}
		model.Sections = d.sections
		_, head := d.source.SelectionUTF16()
		model.DocumentOffset = head
		model.HasDocumentOffset = true
	}
	w.viewKeyboard = c.KeyboardInput()
	if !w.actionsReady {
		w.initCachedActions()
	}
	slots := w.slots
	slots.Document = w.cachedDocSlot
	actions := w.cachedActions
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
	oldSizes := w.windowSplitSizes()
	portrait.UseEditor(w.readingSize, w.codeSize, w.readingWidth)
	w.showNotices()
	for _, spec := range w.toasts {
		portrait.Notify(c, spec)
	}
	w.toasts = nil
	settingsVisible := w.shell.settingsVisible
	w.shell.Draw(c, model, actions, slots)
	if settingsVisible != w.shell.settingsVisible {
		w.updateMenu()
	}
	w.DrawDialog(c)
	w.saveSplitSizes(c, oldSizes)
}

type windowSplitSizes struct {
	sidebar, research, documents float32
}

func (w *Window) windowSplitSizes() windowSplitSizes {
	return windowSplitSizes{sidebar: w.shell.leftWidth, research: w.shell.rightWidth, documents: w.shell.docsSplit}
}

func (w *Window) saveSplitSizes(c *ui.Context, before windowSplitSizes) {
	if w.shell.splitter == splitDragging {
		if w.splitterStart == nil {
			w.splitterStart = &before
		}
		return
	}
	if w.splitterStart != nil {
		before, w.splitterStart = *w.splitterStart, nil
		if w.shell.splitter != splitCommit {
			w.shell.leftWidth, w.shell.rightWidth, w.shell.docsSplit = before.sidebar, before.research, before.documents
			c.Invalidate()
			return
		}
	}
	if w.shell.splitter != splitCommit {
		return
	}
	after := w.windowSplitSizes()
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

func (w *Window) initCachedActions() {
	noteHomeEntry := func() {
		if w.snapshot.Page == workspace.WindowPageHome {
			w.shell.noteHomeWorkspaceTrigger(w.viewKeyboard)
		}
	}
	documentCommand := func(name string) func(string) {
		return func(id string) {
			w.command(workspace.NativeCommand{Command: name, ID: id, Keyboard: w.viewKeyboard})
		}
	}
	w.cachedDocSlot = func(c *ui.Context) {
		d := w.documents[w.snapshot.ActiveID]
		if d == nil {
			return
		}
		doc := w.Active()
		d.source.SetOpeningImage(w.shell.openingEnabled, w.shell.openingPlate)
		field := d.source.View(c.Key(portrait.BoxKey(doc.ID)), doc.ReadOnly).Grow(1).MinHeight(0).FillWidth().Bind(&w.focusReturn)
		if w.focusSource {
			if !w.shell.focusedTab {
				field.Focus()
			}
			w.shell.focusedTab = false
			w.focusSource = false
		}
		if err := w.publish(doc.ID, 0); err != nil {
			w.failure = err.Error()
		}
	}
	w.cachedActions = Actions{
		Drop: func(paths []string) {
			noteHomeEntry()
			go w.action(func() error { return w.openDropped(paths) })
		},
		RevealPath: func(path string) {
			if err := w.host.RevealPath(w.ctx, path); err != nil {
				w.failure = err.Error()
			}
			w.shell.outline = false
			w.shell.drillTo(w.snapshot.Root, path)
		},
		Activate: func(id string) {
			noteHomeEntry()
			w.activateAsync(func() error { return w.host.Activate(w.ctx, id) })
		},
		ActivateWorkspace: func(id string) {
			noteHomeEntry()
			go w.action(func() error { return w.host.ActivateWorkspace(w.ctx, id) })
		},
		ShowHome: w.ShowHome,
		Resume: func() {
			noteHomeEntry()
			w.Resume()
		},
		CloseDocument:  documentCommand("close"),
		CloseWorkspace: func(id string) { w.requestClose("closeRoot", id, nil, w.viewKeyboard) },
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
			w.OpenFiles(w.viewKeyboard)
		},
		Find: func() {
			if w.snapshot.Page == workspace.WindowPageWorkspace {
				w.win.EditContent("find")
			}
		},
		Undo:           func() { w.command(workspace.NativeCommand{Command: "undo", ID: w.snapshot.ActiveID}) },
		Save:           documentCommand("save"),
		SaveAs:         documentCommand("saveAs"),
		Rename:         documentCommand("rename"),
		Move:           documentCommand("moveTo"),
		Revert:         documentCommand("revert"),
		ExportMarkdown: func(formatID string) { w.exportMarkdown(formatID, w.viewKeyboard) },
		RefreshPandoc:  w.RefreshPandoc,
		CommandFocus:   func() *ui.Handle { return &w.focusReturn },
		OpenRecent: func(path string) {
			noteHomeEntry()
			go w.action(func() error { return w.host.OpenWorkspace(w.ctx, path) })
		},
		ToggleFolder: func(rel string) {
			if err := w.host.ToggleFolder(w.ctx, rel); err != nil {
				w.failure = err.Error()
			}
		},
		Filter:        func(query string) { w.search, _ = w.host.SetFilter(w.ctx, query) },
		SetSpace:      func(name string) { w.setPreference(spacePreference+w.snapshot.Root, name) },
		SetAppearance: func(a portrait.Appearance) { w.setPreference(appearancePreference, string(a)) },
		SetPreference: w.setPreference, ResetPreferences: w.ResetPreferences, ResetPreferencePrefixes: w.ResetPreferencePrefixes,
		RevealPreferences: func() {
			if err := w.host.RevealPath(w.ctx, w.store().path()); err != nil {
				w.failure = err.Error()
			}
		},
		SetFeynman: func(value bool) { w.setPlugin("feynman", value) }, SetGit: func(value bool) { w.setPlugin("git", value) }, SetGenUI: func(value bool) { w.setPlugin("genui", value) },
		SaveConflict:   func(id string) { w.saveConflict(id, w.viewKeyboard) },
		RevertConflict: func(id string) { w.openRevert(id, w.viewKeyboard) },
	}
	w.actionsReady = true
}
