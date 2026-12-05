package nativefeynman

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/nativekit"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

type Extension struct {
	Research *feynman.ResearchHost
	Review   *review.Service
}

func NewExtension(research *feynman.ResearchHost, reviewService *review.Service) func(*nativeui.Window) nativeui.Panels {
	return Extension{Research: research, Review: reviewService}.Attach
}

func (e Extension) Attach(window *nativeui.Window) nativeui.Panels {
	p := &panel{window: window, host: e.Research, review: e.Review, state: newPaneState(""), serverTransport: "http", serverExposure: "direct", alphaMode: "semantic", collapsed: make(map[string]*bool)}
	p.refreshReadiness()
	window.Native().OnFocus(p.windowFocused)
	feynman.Updated.Listen(window.Native(), p.researchUpdated)
	feynman.FocusRequested.Listen(window.Native(), p.focusRequested)
	review.ResearchFilePublished.Listen(window.Native(), p.filePublished)
	return nativeui.Panels{
		Research:        p.draw,
		Settings:        p.settingsPages(),
		PluginReadiness: map[string]func() (readiness.Readiness, bool){"feynman": p.pluginReadiness},
		Changed:         p.syncConnection,
		Closed:          p.close,
	}
}

type panel struct {
	window               *nativeui.Window
	host                 *feynman.ResearchHost
	settingsCLI          settingsCLI
	review               *review.Service
	state                *paneState
	connected            string
	settingsRoot         string
	settingsLoadedRoot   string
	settingsLoadedAt     time.Time
	closed               bool
	chatScroll           ui.ScrollState
	chatFollow           bool
	chatReady            bool
	chatLastY            float32
	chatLastMaxY         float32
	chatSeen             chatMark
	filesScroll          ui.ScrollState
	alphaScroll          ui.ScrollState
	commandQuery         string
	commandSelection     nativekit.CommandSelection
	commandCaret         int
	actionsFocusFilter   bool
	actionsFocusDraft    bool
	questionText         string
	questionPick         string
	questionFind         string
	permissionID         string
	questionPending      bool
	collapsed            map[string]*bool
	pickerStates         map[string]*researchPickerState
	pickerFocus          string
	localPrefs           map[string]string
	cliPassword          string
	searchKey            string
	mcpAddOpen           bool
	sessionMenu          bool
	serverLocal          bool
	serverArgs           string
	serverEnv            string
	serverHeaders        string
	serverTransport      string
	serverExposure       string
	serverName           string
	serverURL            string
	serverCommand        string
	serverCwd            string
	serverDescription    string
	serverBearerEnv      string
	sessionView          string
	forkMessages         []feynman.ResearchForkMessage
	researchTree         *feynman.ResearchTree
	loginProvider        string
	tierValue            string
	tierLoaded           bool
	searchProvider       string
	packageTarget        string
	modelTarget          string
	alphaQuery           string
	alphaMode            string
	alphaPaperID         string
	alphaQuestion        string
	alphaRepoURL         string
	alphaFilePath        string
	alphaNoteInput       string
	alphaFullText        bool
	alphaAnnotation      *feynman.CLIAlphaAnnotateResult
	alphaAskResult       *feynman.CLICommandResult
	alphaCodeResult      *feynman.CLICommandResult
	decodedImages        map[string]decodedDataImage
	mdCacheKey           markdownCacheKey
	assistantMDOptions   *markdown.Options
	thoughtMDOptions     *markdown.Options
	confirmationOpen     bool
	confirmationSpec     portrait.ConfirmSpec
	confirmationReturns  map[string]*ui.Handle
	activeDocument       func() workspace.DocumentInfo
	loadResearchDocument func(string) (workspace.Snapshot, error)
	submitPrompt         func(root, prompt, documentID, base string, sources []string) (string, error)
	now                  func() time.Time
	connectFn            func(func(error))
	filesDone            func([]review.ResearchArtifact, error)
	spawnFn              func(func())
	pending              pendingUpdates
	readinessFn          func() readiness.Readiness
	sessionReadinessFn   func() readiness.Readiness
	readiness            readiness.Readiness
	doctorFn             func() (feynman.CLIDoctorResult, error)
	previewFn            func() (feynman.CLICommandResult, error)
	alphaAnnotateFn      func(string, string, string) (feynman.CLIAlphaAnnotateResult, error)
}

func (p *panel) collapsibleState(key string) *bool {
	if p.collapsed == nil {
		p.collapsed = make(map[string]*bool)
	}
	if p.collapsed[key] == nil {
		p.collapsed[key] = new(bool)
	}
	return p.collapsed[key]
}

func (p *panel) syncConnection() {
	p.connectRoot(false)
}

func (p *panel) reconnect() {
	p.state.error = ""
	p.state.submissionHint = ""
	done := func(err error) {
		if err != nil {
			p.state.error = err.Error()
		}
		p.finishAsync(asyncReconnect, "Connected", err)
	}
	if p.connectFn != nil {
		p.connectFn(done)
		return
	}
	p.connectRoot(true, done)
}

func (p *panel) connectRoot(force bool, done ...func(error)) {
	if p.closed || p.host == nil || p.window.Native() == nil {
		finishDone(done, errFeynmanUnavailable)
		return
	}
	root := p.window.Workspace().Root
	if !p.window.PluginEnabled("feynman") || root == "" {
		p.disconnect(root == "")
		finishDone(done, errNoResearchFolder)
		return
	}
	root = p.stateRoot(root)
	if feynmanDependencyReadiness(p.readiness.State).missingCLI {
		if p.connected != "" || p.state.root != root {
			p.disconnect(false)
		}
		if p.state.root != root {
			p.switchRoot(root)
		}
		p.state.status = statusOffline
		finishDone(done, errors.New(p.readiness.Detail))
		return
	}
	if root == p.connected && !force {
		finishDone(done, nil)
		return
	}
	if force && p.state.status == statusConnecting {
		finishDone(done, errAlreadyConnecting)
		return
	}
	previous := p.connected
	p.connected = root
	if previous != root && p.state.root != root {
		p.switchRoot(root)
	}
	p.state.status = statusConnecting
	p.state.error = ""
	p.window.Native().Invalidate()
	ctx := p.window.Context()
	p.spawn(func() {
		if previous != "" {
			_ = p.host.Disconnect(ctx, previous)
		}
		err := p.host.Connect(ctx, root)
		if err != nil {
			p.updateSession(root, func() {
				p.state.status = statusOffline
				p.state.error = err.Error()
				finishDone(done, err)
			})
			return
		}
		_ = p.host.WatchFocus(ctx, root)
		state, stateErr := p.host.State(ctx, root)
		sessions, sessionsErr := p.host.Sessions(ctx, root)
		stats, statsErr := p.host.SessionStats(ctx, root)
		files, filesErr := p.host.Artifacts(ctx, root)
		commands, commandsErr := p.host.Commands(ctx, root)
		p.updateSession(root, func() {
			if p.state.status == statusConnecting {
				p.state.status = statusReady
			}
			p.refreshReadiness()
			if stateErr == nil {
				p.state.session = state
				p.state.title = state.SessionName
			}
			if sessionsErr == nil {
				p.state.sessionRows = sessions
			}
			if statsErr == nil {
				p.state.stats, p.state.hasStats = stats, true
			}
			if filesErr == nil {
				p.state.artifacts = files
			} else {
				p.state.filesError = filesErr.Error()
			}
			if commandsErr == nil {
				p.state.commands = commands
			}
			finishDone(done, nil)
		})
	})
}

func (p *panel) stateRoot(root string) string {
	return fsutil.CanonicalPath(root)
}

func (p *panel) disconnect(clearRoot bool) {
	if p.connected != "" {
		previous := p.connected
		p.connected = ""
		if p.state != nil {
			p.state.status = statusOffline
		}
		if p.host != nil && p.window != nil {
			p.spawn(func() { _ = p.host.Disconnect(p.window.Context(), previous) })
		}
	}
	if clearRoot && p.state != nil && p.state.root != "" {
		p.switchRoot("")
	}
}

func (p *panel) resetQuestionState() {
	p.questionText = ""
	p.questionPick = ""
	p.questionFind = ""
	p.permissionID = ""
	p.questionPending = false
}

func (p *panel) resetSessionViews() {
	p.decodedImages = nil
	p.sessionView = ""
	p.forkMessages = nil
	p.researchTree = nil
	p.resetQuestionState()
}

func (p *panel) switchRoot(root string) {
	p.settingsRoot = ""
	p.invalidateSettingsCache()
	p.filesDone = nil
	p.confirmationOpen = false
	p.confirmationSpec = portrait.ConfirmSpec{}
	p.state = newPaneState(root)
	p.resetSessionViews()
}

func (p *panel) update(root string, change func()) {
	p.onMain(func() { p.applyUpdate(root, change, false) })
}

func (p *panel) updateSession(root string, change func()) {
	p.onMain(func() { p.applyUpdate(root, change, true) })
}

func (p *panel) onMain(run func()) {
	if win := p.window.Native(); win != nil {
		win.Update(run)
		return
	}
	p.pending.add(run)
}

func (p *panel) applyPending() {
	for _, run := range p.pending.take() {
		run()
	}
}

type pendingUpdates struct {
	mu   sync.Mutex
	runs []func()
}

func (q *pendingUpdates) add(run func()) {
	q.mu.Lock()
	q.runs = append(q.runs, run)
	q.mu.Unlock()
}

func (q *pendingUpdates) take() []func() {
	q.mu.Lock()
	runs := q.runs
	q.runs = nil
	q.mu.Unlock()
	return runs
}

func (p *panel) applyUpdate(root string, change func(), session bool) {
	win := p.window.Native()
	if win != nil && win.IsDestroyed() {
		return
	}
	if p.closed || p.state == nil || p.state.root != root || (session && p.connected != root) {
		return
	}
	change()
	if win != nil {
		win.Invalidate()
	}
}

func (p *panel) spawn(run func()) {
	if p.spawnFn != nil {
		p.spawnFn(run)
		return
	}
	go run()
}

func (p *panel) researchUpdated(update feynman.ResearchUpdate) {
	if p.state == nil || update.Root == "" || fsutil.CanonicalPath(update.Root) != p.state.root {
		return
	}
	if update.Kind == "reset" {
		p.resetSessionViews()
		p.chatFollow = true
	}
	p.state.receive(update)
	if update.Kind == "agentSettled" {
		p.refreshFiles(p.state.root)
	}
	if p.window != nil {
		if win := p.window.Native(); win != nil {
			win.Invalidate()
		}
	}
}

func (p *panel) filePublished(event review.ResearchFilePublishedEvent) {
	root := fsutil.CanonicalPath(event.WorkspaceRoot)
	if root != p.state.root {
		return
	}
	if p.state.status == statusWorking {
		files := append(p.state.artifacts, event.File)
		p.state.artifacts = dedupeArtifacts(files)
		p.window.Native().Invalidate()
		return
	}
	p.refreshFiles(root)
}

func (p *panel) focusRequested(event feynman.ResearchFocusEvent) {
	if feynmanDependencyReadiness(p.refreshReadiness().State).missingCLI {
		return
	}
	root := fsutil.CanonicalPath(event.Root)
	if root != p.state.root {
		return
	}
	if p.host == nil {
		return
	}
	if p.state.status == statusReady || p.state.status == statusWorking {
		p.spawn(func() {
			if _, err := p.host.RefreshModels(p.window.Context(), root); err == nil {
				p.updateSession(root, func() { p.refreshReadiness() })
			}
		})
	}
}

func (p *panel) refreshFilesFeedback() {
	done := func(files []review.ResearchArtifact, err error) {
		if err != nil {
			p.state.filesError = err.Error()
		} else {
			p.state.artifacts = files
			p.state.filesError = ""
		}
		p.finishAsync(asyncFilesRefresh, researchFilesResult(len(files)), err)
	}
	p.refreshFiles(p.state.root, done)
}

func (p *panel) refreshFiles(root string, done ...func([]review.ResearchArtifact, error)) {
	if len(done) > 0 && done[0] != nil {
		p.filesDone = done[0]
	}
	complete := p.filesDone
	p.state.filesRequest++
	request := p.state.filesRequest
	p.state.filesLoading = true
	p.state.filesError = ""
	p.spawn(func() {
		files, err := p.host.Artifacts(p.window.Context(), root)
		p.update(root, func() {
			if p.state.filesRequest != request {
				return
			}
			p.state.filesLoading = false
			if err != nil {
				p.state.filesError = err.Error()
			} else if complete == nil {
				p.state.artifacts = files
			}
			if complete != nil {
				p.filesDone = nil
				complete(files, err)
			}
		})
	})
}

func dedupeArtifacts(files []review.ResearchArtifact) []review.ResearchArtifact {
	byPath := make(map[string]review.ResearchArtifact, len(files))
	for _, file := range files {
		byPath[file.Path] = file
	}
	result := make([]review.ResearchArtifact, 0, len(byPath))
	for _, file := range byPath {
		result = append(result, file)
	}
	slices.SortFunc(result, func(a, b review.ResearchArtifact) int { return strings.Compare(a.Path, b.Path) })
	return result
}

func (p *panel) close() {
	p.closed = true
	p.decodedImages = nil
	if root := p.connected; root != "" && p.host != nil {
		p.connected = ""
		ctx := p.window.Context()
		p.spawn(func() { _ = p.host.Disconnect(ctx, root) })
	}
}

func (p *panel) draw(c *ui.Context) {
	p.applyPending()
	p.syncConnection()
	s := p.state
	ui.Column(c.Key("feynman-pane")).Fill().MinWidth(0).Children(func() {
		p.header(c)
		if s.root == "" {
			portrait.Empty(c, portrait.EmptySpec{Icon: portrait.IconFolderOpen, Title: "Open a workspace folder"})
			return
		}
		p.tabs(c)
		if s.error != "" && !p.composerReadiness().setup && ((s.selectedTab != "" && s.selectedTab != "chat") || s.status != statusOffline) {
			portrait.Alert(c, portrait.Tones.Danger, "Research error", s.error, portrait.AlertAction{Label: "Dismiss", OnAction: func() { s.error = "" }})
		}
		switch s.selectedTab {
		case "files":
			p.files(c)
		case "alpha":
			p.alphaXiv(c)
		default:
			p.chat(c)
		}
	})
	p.drawConfirmation(c)
}

func (p *panel) openSettings(tab string, keyboard bool) {
	if p.state != nil && p.state.root != "" && !p.settingsFresh(p.state.root) {
		p.loadSettings(p.state.root)
	}
	if p.window != nil {
		p.window.OpenSettings(tab, keyboard)
	}
}

func (p *panel) heading(c *ui.Context) {
	s := p.state
	portrait.Glyph(c, portrait.IconAtom, portrait.IconSizes.M, portrait.Colors.Accent).Shrink(0)
	name := s.root
	if i := strings.LastIndex(name, "/"); i >= 0 && i+1 < len(name) {
		name = name[i+1:]
	}
	if s.title != "" {
		name += " · " + s.title
	}
	status, tone := p.statusLook()
	tip := status
	if name != "" {
		tip = name + " · " + status
	}
	portrait.Tooltip(c, text(c, portrait.Type.Small, "Research").FontWeight(600).TextColor(portrait.Colors.Ink).MaxLines(1), tip)
	if s.status == statusWorking {
		portrait.Spinner(c, "Feynman is working")
		text(c, portrait.Type.Meta, status).TextColor(portrait.Colors.Ink3).Label("Feynman connection status").MaxLines(1)
	} else {
		dot := ui.Box(c.Key("feynman-status-dot")).Size(6, 6).Radius(portrait.Radii.Pill).
			Background(tone.Solid).Role(ui.RoleStatus).Label("Feynman connection status").Value(status).Shrink(0)
		portrait.Tooltip(c, dot, tip)
	}
	ui.Row(c).Grow(1)
}

func (p *panel) header(c *ui.Context) {
	s := p.state
	_, height := c.Size()
	var heading ui.Element
	connect := func() {
		if p.connected == "" && s.root != "" && s.status == statusOffline && !p.composerReadiness().setup && toolButton(c, "Connect", "Connect Feynman to this workspace", true, false).Clicked() {
			p.syncConnection()
		}
	}
	history := func() ui.Element {
		button := portrait.ButtonWith(c.Key("research-tool-History"), "", "Workspace conversation history", portrait.ButtonSpec{
			Look:     portrait.Quiet,
			Size:     portrait.Sizes.Regular,
			Leading:  portrait.IconClockCounterClockwise,
			Selected: s.sessionsOpen,
		}).Expanded(s.sessionsOpen)
		if button.Clicked() {
			s.sessionsOpen = !s.sessionsOpen
			if s.sessionsOpen {
				p.loadSessions(s.root)
			}
		}
		popoverWidth := portrait.Form.MenuMin
		if panelWidth := heading.Bounds().W; panelWidth > 0 {
			popoverWidth = min(portrait.Form.MenuMax, panelWidth-portrait.Sizes.Regular-portrait.Form.Gap-2*portrait.Shell.PageInset)
		}
		maxHeight := max(portrait.Form.AreaCompact, min(portrait.Form.ListMax, height-2*portrait.Shell.PageBar-2*portrait.Form.PopoverPad))
		popover := portrait.PopoverWithSpec(c, button, &s.sessionsOpen, portrait.PopoverSpec{Width: popoverWidth, MaxHeight: maxHeight}, func() {
			p.sessions(c)
		})
		popover.Label("Workspace conversation history").Margin(portrait.Shell.PageBar, 0, 0, 0).AttachTo(button, ui.AnchorBottomEnd, ui.AnchorTopEnd)
		return button
	}
	settingsBtn := func() {
		if portrait.QuietIconButton(c, portrait.IconGear, "Feynman settings").Clicked() {
			p.openSettings("models", c.KeyboardInput())
		}
	}
	heading = ui.Row(c.Key("feynman-heading")).Height(portrait.Shell.PageBar).Gap(6).AlignItems(ui.Center).Padding(0, 4)
	heading.Children(func() {
		p.heading(c)
		connect()
		history()
		settingsBtn()
	})
}

func (p *panel) tabs(c *ui.Context) {
	s := p.state
	portrait.Track(c, "feynman tabs", func(t *portrait.Segments) {
		for _, tab := range []struct{ id, label string }{{"chat", "Chat"}, {"files", "Files"}, {"alpha", "alphaXiv"}} {
			selected := s.selectedTab == tab.id || (tab.id == "chat" && s.selectedTab != "files" && s.selectedTab != "alpha")
			button := t.Segment(c, tab.label, tab.label, selected).Grow(1).Role(ui.RoleTab).AccessSelected(selected)
			if button.Clicked() {
				s.selectedTab = tab.id
				if tab.id == "files" {
					p.refreshFiles(s.root)
				}
				if tab.id == "alpha" && s.cliStatus == nil {
					p.loadSettings(s.root)
				}
			}
		}
	}).Label("Research sections").Margin(2, 0, 6, 0)
}
