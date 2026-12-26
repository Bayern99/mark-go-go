package nativefeynman

import (
	"context"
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
	"github.com/egoist/mygo/style"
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
	p := &panel{
		window:          window,
		host:            e.Research,
		review:          e.Review,
		state:           newPaneState(""),
		serverTransport: "http",
		serverExposure:  "direct",
		alphaMode:       "semantic",
		collapsed:       make(map[string]*ui.Signal[bool]),
	}
	p.refreshReadiness()
	window.Native().OnFocus(p.windowFocused)
	feynman.Updated.Listen(window.Native(), p.researchUpdated)
	feynman.FocusRequested.Listen(window.Native(), p.focusRequested)
	review.ResearchFilePublished.Listen(window.Native(), p.filePublished)
	return nativeui.Panels{
		Research:        p.draw,
		Settings:        p.settingsPages(),
		PluginReadiness: map[string]func() (readiness.Readiness, bool){"feynman": p.pluginReadiness},
		Changed:         p.workspaceChanged,
		Closed:          p.close,
	}
}

type researchConnection struct {
	cancel context.CancelFunc
}

type panelPhase uint8

const (
	panelDisabled panelPhase = iota
	panelEnabled
	panelClosed
)

type panel struct {
	window               *nativeui.Window
	host                 *feynman.ResearchHost
	settingsCLI          settingsCLI
	review               *review.Service
	state                *paneState
	phase                panelPhase
	connection           *researchConnection
	connectionDone       <-chan struct{}
	settingsRoot         string
	settingsLoadedRoot   string
	settingsLoadedAt     time.Time
	chatScroll           *ui.ScrollState
	chatFollow           bool
	chatReady            bool
	chatLastY            float32
	chatLastMaxY         float32
	chatSeen             chatMark
	filesScroll          *ui.ScrollState
	alphaScroll          *ui.ScrollState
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
	collapsed            map[string]*ui.Signal[bool]
	pickerStates         map[string]*researchPickerState
	pickerKey            string
	localPrefs           map[string]string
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
	confirmationReturns  map[string]*ui.Element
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

	uiCtx               *ui.Context
	stateSig            *ui.Signal[*paneState]
	readinessSig        *ui.Signal[readiness.Readiness]
	chatFollowSig       *ui.Signal[bool]
	chatSeenSig         *ui.Signal[chatMark]
	pickerKeySig        *ui.Signal[string]
	commandQuerySig     *ui.Signal[string]
	commandIndexSig     *ui.Signal[int]
	sessionViewSig      *ui.Signal[string]
	sessionMenuSig      *ui.Signal[bool]
	sessionRevSig       *ui.Signal[uint64]
	mcpAddOpenSig       *ui.Signal[bool]
	confirmationOpenSig *ui.Signal[bool]
	confirmationSpecSig *ui.Signal[portrait.ConfirmSpec]
	prefsRevSig         *ui.Signal[uint64]
	alphaRevSig         *ui.Signal[uint64]
	questionTextSig     *ui.Signal[string]
	questionPickSig     *ui.Signal[string]
	questionFindSig     *ui.Signal[string]
	questionPendingSig  *ui.Signal[bool]
	serverLocalSig      *ui.Signal[bool]
	serverArgsSig       *ui.Signal[string]
	serverEnvSig        *ui.Signal[string]
	serverHeadersSig    *ui.Signal[string]
	serverTransportSig  *ui.Signal[string]
	serverExposureSig   *ui.Signal[string]
	serverNameSig       *ui.Signal[string]
	serverURLSig        *ui.Signal[string]
	serverCommandSig    *ui.Signal[string]
	serverCwdSig        *ui.Signal[string]
	serverDescSig       *ui.Signal[string]
	serverBearerEnvSig  *ui.Signal[string]
	loginProviderSig    *ui.Signal[string]
	tierValueSig        *ui.Signal[string]
	searchProviderSig   *ui.Signal[string]
	searchKeySig        *ui.Signal[string]
	packageTargetSig    *ui.Signal[string]
	alphaQuerySig       *ui.Signal[string]
	alphaModeSig        *ui.Signal[string]
	alphaPaperIDSig     *ui.Signal[string]
	alphaQuestionSig    *ui.Signal[string]
	alphaRepoURLSig     *ui.Signal[string]
	alphaFilePathSig    *ui.Signal[string]
	alphaNoteInputSig   *ui.Signal[string]
	alphaFullTextSig    *ui.Signal[bool]
	activeComposerEdit  *ui.TextAreaElement
}

func (p *panel) chatScrollState() *ui.ScrollState {
	if p.chatScroll == nil {
		p.chatScroll = ui.NewScrollState()
	}
	return p.chatScroll
}

func (p *panel) filesScrollState() *ui.ScrollState {
	if p.filesScroll == nil {
		p.filesScroll = ui.NewScrollState()
	}
	return p.filesScroll
}

func (p *panel) alphaScrollState() *ui.ScrollState {
	if p.alphaScroll == nil {
		p.alphaScroll = ui.NewScrollState()
	}
	return p.alphaScroll
}

func (p *panel) stateSignal() *ui.Signal[*paneState] {
	if p.stateSig == nil {
		p.stateSig = ui.NewSignal(p.state)
	}
	return p.stateSig
}

func (p *panel) readinessSignal() *ui.Signal[readiness.Readiness] {
	if p.readinessSig == nil {
		p.readinessSig = ui.NewSignalFunc(p.readiness, nil)
	}
	return p.readinessSig
}

func (p *panel) chatFollowSignal() *ui.Signal[bool] {
	if p.chatFollowSig == nil {
		initial := p.chatFollow
		if !p.chatReady {
			initial = true
		}
		p.chatFollowSig = ui.NewSignal(initial)
	}
	return p.chatFollowSig
}

func (p *panel) setChatFollow(v bool) {
	p.chatFollow = v
	if p.chatFollowSig != nil && p.chatFollowSig.Peek() != v {
		p.chatFollowSig.Set(v)
	}
}

func (p *panel) chatSeenSignal() *ui.Signal[chatMark] {
	if p.chatSeenSig == nil {
		p.chatSeenSig = ui.NewSignal(p.chatSeen)
	}
	return p.chatSeenSig
}

func (p *panel) setChatSeen(m chatMark) {
	p.chatSeen = m
	if p.chatSeenSig != nil && p.chatSeenSig.Peek() != m {
		p.chatSeenSig.Set(m)
	}
}

func (p *panel) pickerKeySignal() *ui.Signal[string] {
	if p.pickerKeySig == nil {
		p.pickerKeySig = ui.NewSignal(p.pickerKey)
	}
	return p.pickerKeySig
}

func (p *panel) setPickerKey(k string) {
	p.pickerKey = k
	if p.pickerKeySig != nil {
		p.pickerKeySig.Set(k)
	}
}

func (p *panel) commandQuerySignal() *ui.Signal[string] {
	if p.commandQuerySig == nil {
		p.commandQuerySig = ui.NewSignal(p.commandQuery)
	}
	return p.commandQuerySig
}

func (p *panel) setCommandQuery(q string) {
	p.commandQuery = q
	if p.commandQuerySig != nil {
		p.commandQuerySig.Set(q)
	}
}

func (p *panel) commandIndexSignal() *ui.Signal[int] {
	if p.commandIndexSig == nil {
		p.commandIndexSig = ui.NewSignal(p.commandSelection.Index)
	}
	return p.commandIndexSig
}

func (p *panel) syncCommandIndex() {
	if p.commandIndexSig != nil {
		p.commandIndexSig.Set(p.commandSelection.Index)
	}
}

func (p *panel) sessionViewSignal() *ui.Signal[string] {
	if p.sessionViewSig == nil {
		p.sessionViewSig = ui.NewSignal(p.sessionView)
	}
	return p.sessionViewSig
}

func (p *panel) setSessionView(v string) {
	p.sessionView = v
	if p.sessionViewSig != nil {
		p.sessionViewSig.Set(v)
	}
}

func (p *panel) sessionMenuSignal() *ui.Signal[bool] {
	if p.sessionMenuSig == nil {
		p.sessionMenuSig = ui.NewSignal(p.sessionMenu)
	}
	return p.sessionMenuSig
}

func (p *panel) sessionRevSignal() *ui.Signal[uint64] {
	if p.sessionRevSig == nil {
		p.sessionRevSig = ui.NewSignal(uint64(0))
	}
	return p.sessionRevSig
}

func (p *panel) bumpSessionRev() {
	if p.sessionRevSig != nil {
		p.sessionRevSig.Set(p.sessionRevSig.Peek() + 1)
	}
}

func (p *panel) mcpAddOpenSignal() *ui.Signal[bool] {
	if p.mcpAddOpenSig == nil {
		p.mcpAddOpenSig = ui.NewSignal(p.mcpAddOpen)
	}
	return p.mcpAddOpenSig
}

func (p *panel) setMCPAddOpen(v bool) {
	p.mcpAddOpen = v
	if p.mcpAddOpenSig != nil {
		p.mcpAddOpenSig.Set(v)
	}
}

func (p *panel) confirmationOpenSignal() *ui.Signal[bool] {
	if p.confirmationOpenSig == nil {
		p.confirmationOpenSig = ui.NewSignal(p.confirmationOpen)
	}
	return p.confirmationOpenSig
}

func (p *panel) confirmationSpecSignal() *ui.Signal[portrait.ConfirmSpec] {
	if p.confirmationSpecSig == nil {
		p.confirmationSpecSig = ui.NewSignalFunc(p.confirmationSpec, nil)
	}
	return p.confirmationSpecSig
}

func (p *panel) prefsRevSignal() *ui.Signal[uint64] {
	if p.prefsRevSig == nil {
		p.prefsRevSig = ui.NewSignal(uint64(0))
	}
	return p.prefsRevSig
}

func (p *panel) bumpPrefs() {
	if p.prefsRevSig != nil {
		p.prefsRevSig.Set(p.prefsRevSig.Peek() + 1)
	}
}

func (p *panel) alphaRevSignal() *ui.Signal[uint64] {
	if p.alphaRevSig == nil {
		p.alphaRevSig = ui.NewSignal(uint64(0))
	}
	return p.alphaRevSig
}

func (p *panel) bumpAlpha() {
	if p.alphaRevSig != nil {
		p.alphaRevSig.Set(p.alphaRevSig.Peek() + 1)
	}
}

func (p *panel) questionTextSignal() *ui.Signal[string] {
	if p.questionTextSig == nil {
		p.questionTextSig = ui.NewSignal(p.questionText)
	}
	return p.questionTextSig
}

func (p *panel) questionPickSignal() *ui.Signal[string] {
	if p.questionPickSig == nil {
		p.questionPickSig = ui.NewSignal(p.questionPick)
	}
	return p.questionPickSig
}

func (p *panel) questionFindSignal() *ui.Signal[string] {
	if p.questionFindSig == nil {
		p.questionFindSig = ui.NewSignal(p.questionFind)
	}
	return p.questionFindSig
}

func (p *panel) questionPendingSignal() *ui.Signal[bool] {
	if p.questionPendingSig == nil {
		p.questionPendingSig = ui.NewSignal(p.questionPending)
	}
	return p.questionPendingSig
}

func (p *panel) setQuestionPending(v bool) {
	p.questionPending = v
	if p.questionPendingSig != nil {
		p.questionPendingSig.Set(v)
	}
}

func (p *panel) serverLocalSignal() *ui.Signal[bool] {
	if p.serverLocalSig == nil {
		p.serverLocalSig = ui.NewSignal(p.serverLocal)
	}
	return p.serverLocalSig
}

func (p *panel) serverArgsSignal() *ui.Signal[string] {
	if p.serverArgsSig == nil {
		p.serverArgsSig = ui.NewSignal(p.serverArgs)
	}
	return p.serverArgsSig
}

func (p *panel) serverEnvSignal() *ui.Signal[string] {
	if p.serverEnvSig == nil {
		p.serverEnvSig = ui.NewSignal(p.serverEnv)
	}
	return p.serverEnvSig
}

func (p *panel) serverHeadersSignal() *ui.Signal[string] {
	if p.serverHeadersSig == nil {
		p.serverHeadersSig = ui.NewSignal(p.serverHeaders)
	}
	return p.serverHeadersSig
}

func (p *panel) serverTransportSignal() *ui.Signal[string] {
	if p.serverTransportSig == nil {
		t := p.serverTransport
		if t == "" {
			t = "http"
		}
		p.serverTransportSig = ui.NewSignal(t)
	}
	return p.serverTransportSig
}

func (p *panel) serverExposureSignal() *ui.Signal[string] {
	if p.serverExposureSig == nil {
		p.serverExposureSig = ui.NewSignal(p.serverExposure)
	}
	return p.serverExposureSig
}

func (p *panel) serverNameSignal() *ui.Signal[string] {
	if p.serverNameSig == nil {
		p.serverNameSig = ui.NewSignal(p.serverName)
	}
	return p.serverNameSig
}

func (p *panel) serverURLSignal() *ui.Signal[string] {
	if p.serverURLSig == nil {
		p.serverURLSig = ui.NewSignal(p.serverURL)
	}
	return p.serverURLSig
}

func (p *panel) serverCommandSignal() *ui.Signal[string] {
	if p.serverCommandSig == nil {
		p.serverCommandSig = ui.NewSignal(p.serverCommand)
	}
	return p.serverCommandSig
}

func (p *panel) serverCwdSignal() *ui.Signal[string] {
	if p.serverCwdSig == nil {
		p.serverCwdSig = ui.NewSignal(p.serverCwd)
	}
	return p.serverCwdSig
}

func (p *panel) serverDescSignal() *ui.Signal[string] {
	if p.serverDescSig == nil {
		p.serverDescSig = ui.NewSignal(p.serverDescription)
	}
	return p.serverDescSig
}

func (p *panel) serverBearerEnvSignal() *ui.Signal[string] {
	if p.serverBearerEnvSig == nil {
		p.serverBearerEnvSig = ui.NewSignal(p.serverBearerEnv)
	}
	return p.serverBearerEnvSig
}

func (p *panel) loginProviderSignal() *ui.Signal[string] {
	if p.loginProviderSig == nil {
		p.loginProviderSig = ui.NewSignal(p.loginProvider)
	}
	return p.loginProviderSig
}

func (p *panel) tierValueSignal() *ui.Signal[string] {
	if p.tierValueSig == nil {
		p.tierValueSig = ui.NewSignal(p.tierValue)
	}
	return p.tierValueSig
}

func (p *panel) setTierValue(v string) {
	p.tierValue = v
	if p.tierValueSig != nil {
		p.tierValueSig.Set(v)
	}
}

func (p *panel) searchProviderSignal() *ui.Signal[string] {
	if p.searchProviderSig == nil {
		p.searchProviderSig = ui.NewSignal(p.searchProvider)
	}
	return p.searchProviderSig
}

func (p *panel) setSearchProvider(v string) {
	p.searchProvider = v
	if p.searchProviderSig != nil {
		p.searchProviderSig.Set(v)
	}
}

func (p *panel) searchKeySignal() *ui.Signal[string] {
	if p.searchKeySig == nil {
		p.searchKeySig = ui.NewSignal(p.searchKey)
	}
	return p.searchKeySig
}

func (p *panel) setSearchKey(v string) {
	p.searchKey = v
	if p.searchKeySig != nil {
		p.searchKeySig.Set(v)
	}
}

func (p *panel) packageTargetSignal() *ui.Signal[string] {
	if p.packageTargetSig == nil {
		p.packageTargetSig = ui.NewSignal(p.packageTarget)
	}
	return p.packageTargetSig
}

func (p *panel) alphaQuerySignal() *ui.Signal[string] {
	if p.alphaQuerySig == nil {
		p.alphaQuerySig = ui.NewSignal(p.alphaQuery)
	}
	return p.alphaQuerySig
}

func (p *panel) alphaModeSignal() *ui.Signal[string] {
	if p.alphaModeSig == nil {
		m := p.alphaMode
		if m == "" {
			m = "semantic"
		}
		p.alphaModeSig = ui.NewSignal(m)
	}
	return p.alphaModeSig
}

func (p *panel) alphaPaperIDSignal() *ui.Signal[string] {
	if p.alphaPaperIDSig == nil {
		p.alphaPaperIDSig = ui.NewSignal(p.alphaPaperID)
	}
	return p.alphaPaperIDSig
}

func (p *panel) setAlphaPaperID(v string) {
	p.alphaPaperID = v
	if p.alphaPaperIDSig != nil {
		p.alphaPaperIDSig.Set(v)
	}
}

func (p *panel) alphaQuestionSignal() *ui.Signal[string] {
	if p.alphaQuestionSig == nil {
		p.alphaQuestionSig = ui.NewSignal(p.alphaQuestion)
	}
	return p.alphaQuestionSig
}

func (p *panel) alphaRepoURLSignal() *ui.Signal[string] {
	if p.alphaRepoURLSig == nil {
		p.alphaRepoURLSig = ui.NewSignal(p.alphaRepoURL)
	}
	return p.alphaRepoURLSig
}

func (p *panel) alphaFilePathSignal() *ui.Signal[string] {
	if p.alphaFilePathSig == nil {
		p.alphaFilePathSig = ui.NewSignal(p.alphaFilePath)
	}
	return p.alphaFilePathSig
}

func (p *panel) alphaNoteInputSignal() *ui.Signal[string] {
	if p.alphaNoteInputSig == nil {
		p.alphaNoteInputSig = ui.NewSignal(p.alphaNoteInput)
	}
	return p.alphaNoteInputSig
}

func (p *panel) setAlphaNoteInput(v string) {
	p.alphaNoteInput = v
	if p.alphaNoteInputSig != nil {
		p.alphaNoteInputSig.Set(v)
	}
}

func (p *panel) alphaFullTextSignal() *ui.Signal[bool] {
	if p.alphaFullTextSig == nil {
		p.alphaFullTextSig = ui.NewSignal(p.alphaFullText)
	}
	return p.alphaFullTextSig
}

func (p *panel) collapsibleState(key string) *ui.Signal[bool] {
	if p.collapsed == nil {
		p.collapsed = make(map[string]*ui.Signal[bool])
	}
	if p.collapsed[key] == nil {
		p.collapsed[key] = ui.NewSignal(false)
	}
	return p.collapsed[key]
}

func (p *panel) syncConnection() {
	p.connectRoot(false)
}

func (p *panel) workspaceChanged() {
	if p.phase != panelClosed {
		p.syncWorkspace(p.window.Workspace().Root, p.window.PluginEnabled("feynman"))
	}
}

func (p *panel) syncWorkspace(root string, enabled bool) {
	if p.phase == panelClosed {
		return
	}
	root = fsutil.CanonicalPath(root)
	if root != p.state.root {
		p.disconnect()
		p.switchRoot(root)
	} else if !enabled && p.phase == panelEnabled {
		old := p.state
		p.disconnect()
		p.switchRoot(root)
		p.state.setDraft(old.draft)
		p.state.setSources(old.sources)
		p.state.setIncludeDoc(old.includeDoc)
		p.state.setFailedDraft(old.failedDraft)
		p.state.setFailedSources(old.failedSources)
	}
	p.phase = panelDisabled
	if enabled {
		p.phase = panelEnabled
	}
}

func (p *panel) reconnect() {
	p.state.setError("")
	p.state.setSubmissionHint("")
	p.state.bumpAsync()
	done := func(err error) {
		if err != nil {
			p.state.setError(err.Error())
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
	if p.phase == panelClosed || p.host == nil || p.window == nil || p.window.Native() == nil {
		finishDone(done, errFeynmanUnavailable)
		return
	}
	p.workspaceChanged()
	s := p.state
	root := s.root
	if p.phase != panelEnabled || root == "" {
		finishDone(done, errNoResearchFolder)
		return
	}
	if feynmanDependencyReadiness(p.readiness.State).missingCLI() {
		p.disconnect()
		finishDone(done, errors.New(p.readiness.Detail))
		return
	}
	if p.connection != nil && !force {
		finishDone(done, nil)
		return
	}
	if force && s.status.connecting() {
		finishDone(done, errAlreadyConnecting)
		return
	}
	p.disconnect()
	ctx, cancel := context.WithCancel(p.window.Context())
	p.connection = &researchConnection{cancel: cancel}
	s.transition(connectionRequested)
	deliver := p.sessionUpdater()
	update := func(apply func()) {
		deliver(func() {
			if ctx.Err() == nil {
				apply()
			}
		})
	}
	p.queueConnection(func() {
		if ctx.Err() != nil {
			return
		}
		update(func() { s.transition(connectionStarted) })
		err := p.host.Connect(ctx, root)
		if err != nil {
			update(func() {
				s.transition(connectionLost)
				s.setError(err.Error())
				finishDone(done, err)
			})
			return
		}
		if ctx.Err() != nil {
			return
		}
		_ = p.host.WatchFocus(ctx, root)
		state, stateErr := p.host.State(ctx, root)
		sessions, sessionsErr := p.host.Sessions(ctx, root)
		stats, statsErr := p.host.SessionStats(ctx, root)
		files, filesErr := p.host.Artifacts(ctx, root)
		commands, commandsErr := p.host.Commands(ctx, root)
		update(func() {
			s.transition(connectionEstablished)
			p.refreshReadiness()
			if stateErr == nil {
				p.state.session = state
				p.state.setTitle(state.SessionName)
				p.state.bumpConfig()
			}
			if sessionsErr == nil {
				p.state.setSessionRows(sessions)
			}
			if statsErr == nil {
				p.state.stats, p.state.hasStats = stats, true
			}
			if filesErr == nil {
				p.state.setArtifacts(files)
			} else {
				p.state.setFilesError(filesErr.Error())
			}
			if commandsErr == nil {
				p.state.commands = commands
				p.state.bumpConfig()
			}
			finishDone(done, nil)
		})
	})
}

func (p *panel) queueConnection(run func()) {
	previous := p.connectionDone
	done := make(chan struct{})
	p.connectionDone = done
	p.spawn(func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		run()
	})
}

func (p *panel) disconnect() {
	if p.state != nil {
		p.state.transition(connectionLost)
	}
	if p.connection == nil {
		return
	}
	p.connection.cancel()
	p.connection = nil
	if p.host != nil && p.window != nil {
		ctx, root := p.window.Context(), p.state.root
		p.queueConnection(func() { _ = p.host.Disconnect(ctx, root) })
	}
}

func (p *panel) resetQuestionState() {
	p.questionText = ""
	if p.questionTextSig != nil {
		p.questionTextSig.Set("")
	}
	p.questionPick = ""
	if p.questionPickSig != nil {
		p.questionPickSig.Set("")
	}
	p.questionFind = ""
	if p.questionFindSig != nil {
		p.questionFindSig.Set("")
	}
	p.permissionID = ""
	p.setQuestionPending(false)
}

func (p *panel) resetSessionViews() {
	p.closeResearchPickers()
	p.closeActions()
	p.pickerStates = nil
	p.commandCaret = 0
	p.actionsFocusDraft = false
	p.decodedImages = nil
	p.setSessionView("")
	p.forkMessages = nil
	p.researchTree = nil
	p.bumpSessionRev()
	p.resetQuestionState()
}

func (p *panel) switchRoot(root string) {
	p.settingsRoot = ""
	p.invalidateSettingsCache()
	p.filesDone = nil
	p.confirmationOpen = false
	if p.confirmationOpenSig != nil {
		p.confirmationOpenSig.Set(false)
	}
	p.confirmationSpec = portrait.ConfirmSpec{}
	if p.confirmationSpecSig != nil {
		p.confirmationSpecSig.Set(portrait.ConfirmSpec{})
	}
	p.state = newPaneState(root)
	if p.stateSig != nil {
		p.stateSig.Set(p.state)
	}
	p.resetSessionViews()
}

func (p *panel) update(state *paneState, change func()) {
	p.onMain(func() { p.applyUpdate(state, change) })
}

func (p *panel) sessionUpdater() func(func()) {
	s, connection := p.state, p.connection
	return func(apply func()) {
		p.update(s, func() {
			if p.connection == connection {
				apply()
			}
		})
	}
}

func (p *panel) onMain(run func()) {
	if p.window != nil {
		if win := p.window.Native(); win != nil {
			win.Update(run)
			return
		}
	}
	if p.uiCtx != nil {
		p.uiCtx.Post(run)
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

func (p *panel) applyUpdate(state *paneState, change func()) {
	if p.window != nil {
		if win := p.window.Native(); win != nil && win.IsDestroyed() {
			return
		}
	}
	if p.phase == panelClosed || state == nil || p.state != state {
		return
	}
	change()
}

func (p *panel) spawn(run func()) {
	if p.spawnFn != nil {
		p.spawnFn(run)
		return
	}
	go run()
}

func (p *panel) researchUpdated(update feynman.ResearchUpdate) {
	if p.phase == panelClosed || p.state == nil || !p.state.status.acceptsUpdates() || fsutil.CanonicalPath(update.Root) != p.state.root {
		return
	}
	if update.Kind == "reset" {
		p.resetSessionViews()
		p.setChatFollow(true)
	}
	p.state.receive(update)
	if update.Kind == "agentSettled" {
		p.refreshFiles(p.state.root)
	}
}

func (p *panel) filePublished(event review.ResearchFilePublishedEvent) {
	root := fsutil.CanonicalPath(event.WorkspaceRoot)
	if root != p.state.root {
		return
	}
	if p.state.status == statusWorking {
		files := append(p.state.artifacts, event.File)
		p.state.setArtifacts(dedupeArtifacts(files))
		return
	}
	p.refreshFiles(root)
}

func (p *panel) focusRequested(event feynman.ResearchFocusEvent) {
	if feynmanDependencyReadiness(p.refreshReadiness().State).missingCLI() {
		return
	}
	root := fsutil.CanonicalPath(event.Root)
	s := p.state
	if !s.status.acceptsUpdates() || root != s.root {
		return
	}
	if p.host == nil {
		return
	}
	if p.state.status == statusReady || p.state.status == statusWorking {
		update := p.sessionUpdater()
		p.spawn(func() {
			if _, err := p.host.RefreshModels(p.window.Context(), root); err == nil {
				update(func() { p.refreshReadiness() })
			}
		})
	}
}

func (p *panel) refreshFilesFeedback() {
	done := func(files []review.ResearchArtifact, err error) {
		if err != nil {
			p.state.setFilesError(err.Error())
		} else {
			p.state.setArtifacts(files)
			p.state.setFilesError("")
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
	s := p.state
	s.filesRequest++
	request := s.filesRequest
	s.setFilesLoading(true)
	s.setFilesError("")
	p.spawn(func() {
		files, err := p.host.Artifacts(p.window.Context(), root)
		p.update(s, func() {
			if p.state.filesRequest != request {
				return
			}
			p.state.setFilesLoading(false)
			if err != nil {
				p.state.setFilesError(err.Error())
			} else if complete == nil {
				p.state.setArtifacts(files)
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
	p.phase = panelClosed
	p.decodedImages = nil
	p.disconnect()
}

func (p *panel) bindContext(c *ui.Context) {
	if c == nil {
		return
	}
	prev := p.uiCtx
	p.uiCtx = c
	ui.OnCleanup(func() {
		if p.uiCtx == c {
			p.uiCtx = nil
		}
	})
	if prev != c {
		c.Post(func() {
			p.applyPending()
		})
	}
}

func (p *panel) draw() {
	c := ui.Current()
	p.bindContext(c)
	c.Post(func() {
		p.syncConnection()
	})
	stateSig := p.stateSignal()
	readinessSig := p.readinessSignal()
	ui.Column().Key("feynman-pane").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
		ui.Dynamic(func() {
			s := stateSig.Get()
			if s == nil {
				return
			}
			p.header()
			if s.root == "" {
				portrait.Empty(portrait.EmptySpec{Icon: portrait.IconFolderOpen, Title: "Open a workspace folder"})
				return
			}
			p.tabs()
			ui.Show(func() bool {
				_ = readinessSig.Get()
				tab := s.selectedTabSignal().Get()
				status := s.statusSignal().Get()
				errMsg := s.errorSignal().Get()
				return errMsg != "" && !p.composerReadinessReactive().needsSetup() && ((tab != "" && tab != "chat") || status != statusOffline)
			}, func() {
				ui.Dynamic(func() {
					tok := portrait.TokensOf(c)
					portrait.Alert(tok.Tones.Danger, "Research error", s.errorSignal().Get(), portrait.AlertAction{
						Label:    "Dismiss",
						OnAction: func() { s.setError("") },
					})
				})
			})
			ui.Dynamic(func() {
				switch s.selectedTabSignal().Get() {
				case "files":
					p.files()
				case "alpha":
					p.alphaXiv()
				default:
					p.chat()
				}
			})
		})
	})
	p.drawConfirmation()
}

func (p *panel) openSettings(tab string, keyboard bool) {
	if p.state != nil && p.state.root != "" && !p.settingsFresh(p.state.root) {
		p.loadSettings(p.state.root)
	}
	if p.window != nil {
		p.window.OpenSettings(tab, keyboard)
	}
}

func (p *panel) heading() {
	c := ui.Current()
	s := p.state
	readinessSig := p.readinessSignal()
	statusSig := s.statusSignal()
	titleSig := s.titleSignal()
	portrait.Glyph(portrait.IconAtom, portrait.IconSizes.M, style.Palette.Accent).Style(style.NoShrink(true))
	tipText := func() string {
		name := s.root
		if i := strings.LastIndex(name, "/"); i >= 0 && i+1 < len(name) {
			name = name[i+1:]
		}
		if title := titleSig.Get(); title != "" {
			name += " · " + title
		}
		status, _ := researchStatusLook(readinessSig.Get().State, statusOrOffline(statusSig.Get()), portrait.TokensOf(c))
		if name != "" {
			return name + " · " + status
		}
		return status
	}
	portrait.DynamicTooltip(text(portrait.Type.Small, "Research").Style(style.FontWeight(600), style.TextColor(style.Palette.Text), style.MaxLines(1)), tipText)
	ui.Show(func() bool { return statusSig.Get() == statusWorking }, func() {
		portrait.Spinner("Feynman is working")
		ui.Text(func() string {
			status, _ := researchStatusLook(readinessSig.Get().State, statusOrOffline(statusSig.Get()), portrait.TokensOf(c))
			return status
		}).Style(portrait.Type.Meta.Attr(), style.TextColor(style.Palette.TextMuted), style.MaxLines(1)).Label("Feynman connection status")
	}, func() {
		dot := ui.Box().Key("feynman-status-dot").Style(
			style.Width(portrait.Settings.StatusDot),
			style.Height(portrait.Settings.StatusDot),
			style.Radius(portrait.Radii.Pill),
			style.NoShrink(true),
			style.Background(func() style.Color {
				_, tone := researchStatusLook(readinessSig.Get().State, statusOrOffline(statusSig.Get()), portrait.TokensOf(c))
				return tone.Solid
			}),
		).Role(ui.RoleStatus).Label("Feynman connection status").Value(func() string {
			status, _ := researchStatusLook(readinessSig.Get().State, statusOrOffline(statusSig.Get()), portrait.TokensOf(c))
			return status
		})
		portrait.DynamicTooltip(dot, tipText)
	})
	ui.Row().Style(style.Grow(1))
}

func statusOrOffline(status connectionStatus) connectionStatus {
	if status == "" {
		return statusOffline
	}
	return status
}

func (p *panel) header() {
	c := ui.Current()
	s := p.state
	sizeReader := c.Size()
	readinessSig := p.readinessSignal()
	statusSig := s.statusSignal()
	sessionsOpenSig := s.sessionsOpenSignal()
	heading := ui.Row().Key("feynman-heading").Style(style.Height(portrait.Shell.PageBar), style.Gap(6), style.Align(style.Center), style.Padding(0, 4))
	headingSize := heading.Size()
	heading.Children(func() {
		p.heading()
		ui.Show(func() bool {
			_ = readinessSig.Get()
			return p.connection == nil && s.root != "" && statusSig.Get() == statusOffline && !p.composerReadinessReactive().needsSetup()
		}, func() {
			toolButton("Connect", "Connect Feynman to this workspace", true, false).OnClick(func() {
				p.syncConnection()
			})
		})
		historyAnchor := ui.Box().Key("research-tool-History-anchor").Children(func() {
			ui.Dynamic(func() {
				open := sessionsOpenSig.Get()
				button := portrait.ButtonWith("", "Workspace conversation history", portrait.ButtonSpec{
					Look:     portrait.Quiet,
					Size:     portrait.Sizes.Regular,
					Leading:  portrait.IconClockCounterClockwise,
					Selected: open,
				}).Key("research-tool-History").Expanded(open)
				button.OnClick(func() {
					next := !sessionsOpenSig.Peek()
					s.setSessionsOpen(next)
					if next {
						p.loadSessions(s.root)
					}
				})
			})
		})
		popoverWidth := func() float32 {
			w := portrait.Form.MenuMin
			if panelWidth := headingSize.Get().Width; panelWidth > 0 {
				w = min(portrait.Form.MenuMax, panelWidth-portrait.Sizes.Regular-portrait.Form.Gap-2*portrait.Shell.PageInset)
			}
			return w
		}
		maxHeight := func() float32 {
			h := sizeReader.Get().Height
			return max(portrait.Form.AreaCompact, min(portrait.Form.ListMax, h-2*portrait.Shell.PageBar-2*portrait.Form.PopoverPad))
		}
		portrait.PopoverWithSpec(historyAnchor, sessionsOpenSig, portrait.PopoverSpec{
			Width:     portrait.Form.MenuMin,
			Placement: ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: portrait.Shell.PageBar},
			OnPanel: func(panel ui.Element) {
				panel.Label("Workspace conversation history").Style(style.Width(popoverWidth))
			},
		}, func() {
			ui.ScrollView().Style(style.MaxHeight(maxHeight), style.Width(style.Fill)).Children(func() {
				p.sessions()
			})
		})
		portrait.QuietIconButton(portrait.IconGear, "Feynman settings").OnClick(func() {
			p.openSettings("models", c.KeyboardInput())
		})
	})
}

func (p *panel) tabs() {
	s := p.state
	tabSig := s.selectedTabSignal()
	portrait.Track("feynman tabs", func(t *portrait.Segments) {
		for _, tab := range []struct{ id, label string }{{"chat", "Chat"}, {"files", "Files"}, {"alpha", "alphaXiv"}} {
			tab := tab
			selected := func() bool {
				cur := tabSig.Get()
				return cur == tab.id || (tab.id == "chat" && cur != "files" && cur != "alpha")
			}
			button := t.Segment(tab.label, tab.label, selected).Style(style.Grow(1))
			button.OnClick(func() {
				s.setSelectedTab(tab.id)
				if tab.id == "files" {
					p.refreshFiles(s.root)
				}
				if tab.id == "alpha" && s.cliStatus == nil {
					p.loadSettings(s.root)
				}
			})
		}
	}).Label("Research sections").Style(style.Margin(2, 0, 6, 0))
}
