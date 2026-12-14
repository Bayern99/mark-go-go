package nativefeynman

import (
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/egoist/mygo/ui"
)

type connectionStatus string

const (
	statusOffline    connectionStatus = "offline"
	statusQueued     connectionStatus = "queued"
	statusConnecting connectionStatus = "connecting"
	statusReady      connectionStatus = "ready"
	statusWorking    connectionStatus = "working"
)

type connectionEvent uint8

const (
	connectionRequested connectionEvent = iota
	connectionStarted
	connectionEstablished
	conversationSelected
	turnStarted
	turnFinished
	connectionLost
)

func (s *paneState) transition(event connectionEvent) {
	switch event {
	case connectionRequested:
		if s.status == statusOffline {
			s.setStatus(statusQueued)
			s.setError("")
		}
	case connectionStarted:
		if s.status == statusQueued {
			s.setStatus(statusConnecting)
		}
	case connectionEstablished:
		if s.status == statusConnecting {
			s.setStatus(statusReady)
		}
	case conversationSelected:
		if s.status == statusReady {
			s.setStatus(statusConnecting)
		}
	case turnStarted:
		if s.status == statusReady || s.status == statusConnecting {
			s.setStatus(statusWorking)
		}
	case turnFinished:
		if s.status == statusWorking {
			s.setStatus(statusReady)
			s.setProgress("")
			s.finishStreamingMessages()
		}
	case connectionLost:
		s.setStatus(statusOffline)
		s.setProgress("")
		s.setPermission(nil)
		s.finishStreamingMessages()
	}
}

func (s connectionStatus) acceptsUpdates() bool {
	return s == statusReady || s == statusWorking || s == statusConnecting
}

func (s connectionStatus) connecting() bool { return s == statusQueued || s == statusConnecting }

type message struct {
	kind      string
	text      string
	messageID string
	image     string
	notify    string
	tool      feynman.ResearchTool
	steps     []feynman.ResearchPlanEntry
}

type chatMsg struct {
	id        uint64
	index     int
	kind      string
	messageID string
	notify    string
	text      *ui.Signal[string]
	done      *ui.Signal[bool]
	image     *ui.Signal[string]
	tool      *ui.Signal[feynman.ResearchTool]
	steps     *ui.Signal[[]feynman.ResearchPlanEntry]
}

type statusEntry struct {
	key, value string
}

type widgetEntry struct {
	key   string
	lines []string
}

type paneState struct {
	root          string
	status        connectionStatus
	error         string
	progress      string
	title         string
	messages      []message
	commands      []feynman.ResearchCommand
	configs       []feynman.ResearchConfig
	models        []feynman.ResearchModel
	modelOptions  []researchPickerItem
	thinking      []string
	thinkingLevel string
	session       feynman.ResearchSessionState
	stats         feynman.ResearchSessionStats
	hasStats      bool
	queue         feynman.ResearchQueueState
	permission    *feynman.ResearchUpdate
	suggested     string
	statuses      map[string]string
	widgets       map[string]feynman.ResearchUpdate
	artifacts     []review.ResearchArtifact
	filesLoading  bool
	filesError    string
	filesRequest  uint64
	sources       []string
	draft         string
	failedDraft   string
	failedSources []string
	includeDoc    bool
	selectedTab   string
	actionsOrigin actionsOrigin
	sessionsOpen  bool
	sessionRows   []feynman.ResearchConversation
	sessionFilter string
	renameDraft   string
	searchMode    string
	searchResult  *feynman.CLIAlphaSearchResult
	paperResult   *feynman.CLIAlphaPaperResult
	cliResult     string
	cliError      string
	cliBusy       bool
	cliStatus     *feynman.CLIStatusResult
	doctorResult  *feynman.CLIDoctorResult
	setupPreview  *feynman.CLICommandResult
	alphaStatus   *feynman.CLIAlphaStatusResult
	searchStatus  *feynman.CLISearchStatusResult
	cliModels     *feynman.CLIModelListResult
	packages      *feynman.CLIPackageListResult
	mcpServers    *feynman.CLIMCPListResult
	inputValues   map[string]string
	alphaOutput   string
	operations    map[string]*portrait.AsyncOperation

	submissionHint string

	nextMsgID         uint64
	chatItems         []*chatMsg
	msgListSig        *ui.Signal[[]*chatMsg]
	msgMarkSig        *ui.Signal[chatMark]
	statusSig         *ui.Signal[connectionStatus]
	errorSig          *ui.Signal[string]
	progressSig       *ui.Signal[string]
	titleSig          *ui.Signal[string]
	selectedTabSig    *ui.Signal[string]
	draftSig          *ui.Signal[string]
	includeDocSig     *ui.Signal[bool]
	sourcesSig        *ui.Signal[[]string]
	failedDraftSig    *ui.Signal[string]
	failedSourcesSig  *ui.Signal[[]string]
	suggestedSig      *ui.Signal[string]
	submissionHintSig *ui.Signal[string]
	actionsOriginSig  *ui.Signal[actionsOrigin]
	sessionsOpenSig   *ui.Signal[bool]
	sessionRowsSig    *ui.Signal[[]feynman.ResearchConversation]
	sessionFilterSig  *ui.Signal[string]
	renameDraftSig    *ui.Signal[string]
	queueSig          *ui.Signal[feynman.ResearchQueueState]
	permissionSig     *ui.Signal[*feynman.ResearchUpdate]
	statusesSig       *ui.Signal[[]statusEntry]
	widgetsSig        *ui.Signal[[]widgetEntry]
	artifactsSig      *ui.Signal[[]review.ResearchArtifact]
	filesLoadingSig   *ui.Signal[bool]
	filesErrorSig     *ui.Signal[string]
	configRevSig      *ui.Signal[uint64]
	cliRevSig         *ui.Signal[uint64]
	asyncRevSig       *ui.Signal[uint64]
}

func newPaneState(root string) *paneState {
	return &paneState{
		root:        fsutil.CanonicalPath(root),
		status:      statusOffline,
		queue:       feynman.ResearchQueueState{},
		statuses:    make(map[string]string),
		widgets:     make(map[string]feynman.ResearchUpdate),
		inputValues: make(map[string]string),
		operations:  make(map[string]*portrait.AsyncOperation),
		selectedTab: "chat",
		searchMode:  "relevance",
	}
}

func (s *paneState) statusSignal() *ui.Signal[connectionStatus] {
	if s.statusSig == nil {
		s.statusSig = ui.NewSignal(s.status)
	}
	return s.statusSig
}

func (s *paneState) setStatus(v connectionStatus) {
	s.status = v
	if s.statusSig != nil {
		s.statusSig.Set(v)
	}
}

func (s *paneState) errorSignal() *ui.Signal[string] {
	if s.errorSig == nil {
		s.errorSig = ui.NewSignal(s.error)
	}
	return s.errorSig
}

func (s *paneState) setError(v string) {
	s.error = v
	if s.errorSig != nil {
		s.errorSig.Set(v)
	}
}

func (s *paneState) progressSignal() *ui.Signal[string] {
	if s.progressSig == nil {
		s.progressSig = ui.NewSignal(s.progress)
	}
	return s.progressSig
}

func (s *paneState) setProgress(v string) {
	s.progress = v
	if s.progressSig != nil {
		s.progressSig.Set(v)
	}
}

func (s *paneState) titleSignal() *ui.Signal[string] {
	if s.titleSig == nil {
		s.titleSig = ui.NewSignal(s.title)
	}
	return s.titleSig
}

func (s *paneState) setTitle(v string) {
	s.title = v
	if s.titleSig != nil {
		s.titleSig.Set(v)
	}
}

func (s *paneState) selectedTabSignal() *ui.Signal[string] {
	if s.selectedTabSig == nil {
		s.selectedTabSig = ui.NewSignal(s.selectedTab)
	}
	return s.selectedTabSig
}

func (s *paneState) setSelectedTab(v string) {
	s.selectedTab = v
	if s.selectedTabSig != nil {
		s.selectedTabSig.Set(v)
	}
}

func (s *paneState) draftSignal() *ui.Signal[string] {
	if s.draftSig == nil {
		s.draftSig = ui.NewSignal(s.draft)
	}
	return s.draftSig
}

func (s *paneState) setDraft(v string) {
	s.draft = v
	if s.draftSig != nil {
		s.draftSig.Set(v)
	}
}

func (s *paneState) includeDocSignal() *ui.Signal[bool] {
	if s.includeDocSig == nil {
		s.includeDocSig = ui.NewSignal(s.includeDoc)
	}
	return s.includeDocSig
}

func (s *paneState) setIncludeDoc(v bool) {
	s.includeDoc = v
	if s.includeDocSig != nil {
		s.includeDocSig.Set(v)
	}
}

func (s *paneState) sourcesSignal() *ui.Signal[[]string] {
	if s.sourcesSig == nil {
		s.sourcesSig = ui.NewSignalFunc(slices.Clone(s.sources), slices.Equal)
	}
	return s.sourcesSig
}

func (s *paneState) setSources(v []string) {
	s.sources = v
	if s.sourcesSig != nil {
		s.sourcesSig.Set(slices.Clone(v))
	}
}

func (s *paneState) failedDraftSignal() *ui.Signal[string] {
	if s.failedDraftSig == nil {
		s.failedDraftSig = ui.NewSignal(s.failedDraft)
	}
	return s.failedDraftSig
}

func (s *paneState) setFailedDraft(v string) {
	s.failedDraft = v
	if s.failedDraftSig != nil {
		s.failedDraftSig.Set(v)
	}
}

func (s *paneState) failedSourcesSignal() *ui.Signal[[]string] {
	if s.failedSourcesSig == nil {
		s.failedSourcesSig = ui.NewSignalFunc(slices.Clone(s.failedSources), slices.Equal)
	}
	return s.failedSourcesSig
}

func (s *paneState) setFailedSources(v []string) {
	s.failedSources = v
	if s.failedSourcesSig != nil {
		s.failedSourcesSig.Set(slices.Clone(v))
	}
}

func (s *paneState) suggestedSignal() *ui.Signal[string] {
	if s.suggestedSig == nil {
		s.suggestedSig = ui.NewSignal(s.suggested)
	}
	return s.suggestedSig
}

func (s *paneState) setSuggested(v string) {
	s.suggested = v
	if s.suggestedSig != nil {
		s.suggestedSig.Set(v)
	}
}

func (s *paneState) submissionHintSignal() *ui.Signal[string] {
	if s.submissionHintSig == nil {
		s.submissionHintSig = ui.NewSignal(s.submissionHint)
	}
	return s.submissionHintSig
}

func (s *paneState) setSubmissionHint(v string) {
	s.submissionHint = v
	if s.submissionHintSig != nil {
		s.submissionHintSig.Set(v)
	}
}

func (s *paneState) actionsOriginSignal() *ui.Signal[actionsOrigin] {
	if s.actionsOriginSig == nil {
		s.actionsOriginSig = ui.NewSignal(s.actionsOrigin)
	}
	return s.actionsOriginSig
}

func (s *paneState) setActionsOrigin(v actionsOrigin) {
	s.actionsOrigin = v
	if s.actionsOriginSig != nil {
		s.actionsOriginSig.Set(v)
	}
}

func (s *paneState) sessionsOpenSignal() *ui.Signal[bool] {
	if s.sessionsOpenSig == nil {
		s.sessionsOpenSig = ui.NewSignal(s.sessionsOpen)
	}
	return s.sessionsOpenSig
}

func (s *paneState) setSessionsOpen(v bool) {
	s.sessionsOpen = v
	if s.sessionsOpenSig != nil {
		s.sessionsOpenSig.Set(v)
	}
}

func (s *paneState) sessionRowsSignal() *ui.Signal[[]feynman.ResearchConversation] {
	if s.sessionRowsSig == nil {
		s.sessionRowsSig = ui.NewSignalFunc(slices.Clone(s.sessionRows), nil)
	}
	return s.sessionRowsSig
}

func (s *paneState) setSessionRows(v []feynman.ResearchConversation) {
	s.sessionRows = v
	if s.sessionRowsSig != nil {
		s.sessionRowsSig.Set(slices.Clone(v))
	}
}

func (s *paneState) sessionFilterSignal() *ui.Signal[string] {
	if s.sessionFilterSig == nil {
		s.sessionFilterSig = ui.NewSignal(s.sessionFilter)
	}
	return s.sessionFilterSig
}

func (s *paneState) renameDraftSignal() *ui.Signal[string] {
	if s.renameDraftSig == nil {
		s.renameDraftSig = ui.NewSignal(s.renameDraft)
	}
	return s.renameDraftSig
}

func (s *paneState) setRenameDraft(v string) {
	s.renameDraft = v
	if s.renameDraftSig != nil {
		s.renameDraftSig.Set(v)
	}
}

func (s *paneState) queueSignal() *ui.Signal[feynman.ResearchQueueState] {
	if s.queueSig == nil {
		s.queueSig = ui.NewSignalFunc(s.queue, nil)
	}
	return s.queueSig
}

func (s *paneState) setQueue(v feynman.ResearchQueueState) {
	s.queue = v
	if s.queueSig != nil {
		s.queueSig.Set(v)
	}
}

func (s *paneState) permissionSignal() *ui.Signal[*feynman.ResearchUpdate] {
	if s.permissionSig == nil {
		s.permissionSig = ui.NewSignal(s.permission)
	}
	return s.permissionSig
}

func (s *paneState) setPermission(v *feynman.ResearchUpdate) {
	s.permission = v
	if s.permissionSig != nil {
		s.permissionSig.Set(v)
	}
}

func (s *paneState) statusEntries() []statusEntry {
	if len(s.statuses) == 0 {
		return nil
	}
	out := make([]statusEntry, 0, len(s.statuses))
	for k, v := range s.statuses {
		out = append(out, statusEntry{key: k, value: v})
	}
	slices.SortFunc(out, func(a, b statusEntry) int { return strings.Compare(a.key, b.key) })
	return out
}

func (s *paneState) statusesSignal() *ui.Signal[[]statusEntry] {
	if s.statusesSig == nil {
		s.statusesSig = ui.NewSignalFunc(s.statusEntries(), slices.Equal)
	}
	return s.statusesSig
}

func (s *paneState) notifyStatuses() {
	if s.statusesSig != nil {
		s.statusesSig.Set(s.statusEntries())
	}
}

func (s *paneState) widgetEntries() []widgetEntry {
	if len(s.widgets) == 0 {
		return nil
	}
	out := make([]widgetEntry, 0, len(s.widgets))
	for k, v := range s.widgets {
		out = append(out, widgetEntry{key: k, lines: slices.Clone(v.WidgetLines)})
	}
	slices.SortFunc(out, func(a, b widgetEntry) int { return strings.Compare(a.key, b.key) })
	return out
}

func (s *paneState) widgetsSignal() *ui.Signal[[]widgetEntry] {
	if s.widgetsSig == nil {
		s.widgetsSig = ui.NewSignalFunc(s.widgetEntries(), nil)
	}
	return s.widgetsSig
}

func (s *paneState) notifyWidgets() {
	if s.widgetsSig != nil {
		s.widgetsSig.Set(s.widgetEntries())
	}
}

func (s *paneState) artifactsSignal() *ui.Signal[[]review.ResearchArtifact] {
	if s.artifactsSig == nil {
		s.artifactsSig = ui.NewSignalFunc(slices.Clone(s.artifacts), nil)
	}
	return s.artifactsSig
}

func (s *paneState) setArtifacts(v []review.ResearchArtifact) {
	s.artifacts = v
	if s.artifactsSig != nil {
		s.artifactsSig.Set(slices.Clone(v))
	}
}

func (s *paneState) filesLoadingSignal() *ui.Signal[bool] {
	if s.filesLoadingSig == nil {
		s.filesLoadingSig = ui.NewSignal(s.filesLoading)
	}
	return s.filesLoadingSig
}

func (s *paneState) setFilesLoading(v bool) {
	s.filesLoading = v
	if s.filesLoadingSig != nil {
		s.filesLoadingSig.Set(v)
	}
}

func (s *paneState) filesErrorSignal() *ui.Signal[string] {
	if s.filesErrorSig == nil {
		s.filesErrorSig = ui.NewSignal(s.filesError)
	}
	return s.filesErrorSig
}

func (s *paneState) setFilesError(v string) {
	s.filesError = v
	if s.filesErrorSig != nil {
		s.filesErrorSig.Set(v)
	}
}

func (s *paneState) configRevSignal() *ui.Signal[uint64] {
	if s.configRevSig == nil {
		s.configRevSig = ui.NewSignal(uint64(0))
	}
	return s.configRevSig
}

func (s *paneState) bumpConfig() {
	if s.configRevSig != nil {
		s.configRevSig.Set(s.configRevSig.Peek() + 1)
	}
}

func (s *paneState) cliRevSignal() *ui.Signal[uint64] {
	if s.cliRevSig == nil {
		s.cliRevSig = ui.NewSignal(uint64(0))
	}
	return s.cliRevSig
}

func (s *paneState) bumpCLI() {
	if s.cliRevSig != nil {
		s.cliRevSig.Set(s.cliRevSig.Peek() + 1)
	}
}

func (s *paneState) asyncRevSignal() *ui.Signal[uint64] {
	if s.asyncRevSig == nil {
		s.asyncRevSig = ui.NewSignal(uint64(0))
	}
	return s.asyncRevSig
}

func (s *paneState) bumpAsync() {
	if s.asyncRevSig != nil {
		s.asyncRevSig.Set(s.asyncRevSig.Peek() + 1)
	}
}

func (s *paneState) newChatMsg(index int, m message, streaming bool) *chatMsg {
	s.nextMsgID++
	return &chatMsg{
		id:        s.nextMsgID,
		index:     index,
		kind:      m.kind,
		messageID: m.messageID,
		notify:    m.notify,
		text:      ui.NewSignal(m.text),
		done:      ui.NewSignal(!streaming),
		image:     ui.NewSignal(m.image),
		tool:      ui.NewSignalFunc(m.tool, nil),
		steps:     ui.NewSignalFunc(slices.Clone(m.steps), nil),
	}
}

func (s *paneState) ensureChatItems() {
	if len(s.chatItems) == len(s.messages) {
		return
	}
	s.rebuildChatItems()
}

func (s *paneState) rebuildChatItems() {
	items := make([]*chatMsg, len(s.messages))
	for i, m := range s.messages {
		streaming := i == len(s.messages)-1 && s.status == statusWorking
		items[i] = s.newChatMsg(i, m, streaming)
	}
	s.chatItems = items
	if s.msgListSig != nil {
		s.msgListSig.Set(slices.Clone(s.chatItems))
	}
	if s.msgMarkSig != nil {
		s.msgMarkSig.Set(chatMarkOf(s.messages))
	}
}

func (s *paneState) msgListSignal() *ui.Signal[[]*chatMsg] {
	if s.msgListSig == nil {
		s.ensureChatItems()
		s.msgListSig = ui.NewSignalFunc(slices.Clone(s.chatItems), slices.Equal)
	}
	return s.msgListSig
}

func (s *paneState) msgMarkSignal() *ui.Signal[chatMark] {
	if s.msgMarkSig == nil {
		s.msgMarkSig = ui.NewSignal(chatMarkOf(s.messages))
	}
	return s.msgMarkSig
}

func (s *paneState) finishStreamingMessages() {
	for _, item := range s.chatItems {
		if !item.done.Peek() {
			item.done.Set(true)
		}
	}
}

func (s *paneState) appendMessage(m message) {
	s.ensureChatItems()
	s.finishStreamingMessages()
	idx := len(s.messages)
	s.messages = append(s.messages, m)
	streaming := s.status == statusWorking
	s.chatItems = append(s.chatItems, s.newChatMsg(idx, m, streaming))
	if s.msgListSig != nil {
		s.msgListSig.Set(slices.Clone(s.chatItems))
	}
	if s.msgMarkSig != nil {
		s.msgMarkSig.Set(chatMarkOf(s.messages))
	}
}

func (s *paneState) appendToLastText(delta string) {
	n := len(s.messages)
	if n == 0 {
		return
	}
	s.ensureChatItems()
	s.messages[n-1].text += delta
	if len(s.chatItems) == n {
		s.chatItems[n-1].text.Set(s.messages[n-1].text)
	}
	if s.msgMarkSig != nil {
		s.msgMarkSig.Set(chatMarkOf(s.messages))
	}
}

func (s *paneState) restoreDraft(rawDraft string, sources []string) {
	if s.draft == "" && len(s.sources) == 0 {
		s.setDraft(rawDraft)
		s.setSources(append([]string(nil), sources...))
		return
	}
	s.setFailedDraft(rawDraft)
	s.setFailedSources(append([]string(nil), sources...))
}

func (s *paneState) resetConversation() {
	s.messages = nil
	s.chatItems = nil
	if s.msgListSig != nil {
		s.msgListSig.Set(nil)
	}
	if s.msgMarkSig != nil {
		s.msgMarkSig.Set(chatMark{})
	}
	s.commands = nil
	s.configs = nil
	s.models = nil
	s.modelOptions = nil
	s.thinking = nil
	s.thinkingLevel = ""
	s.session = feynman.ResearchSessionState{}
	s.stats = feynman.ResearchSessionStats{}
	s.hasStats = false
	s.setQueue(feynman.ResearchQueueState{})
	s.setTitle("")
	s.setPermission(nil)
	s.setSuggested("")
	s.statuses = make(map[string]string)
	s.notifyStatuses()
	s.widgets = make(map[string]feynman.ResearchUpdate)
	s.notifyWidgets()
	s.setProgress("")
	s.setSources(nil)
	s.setFailedDraft("")
	s.setFailedSources(nil)
	s.bumpConfig()
}

func (s *paneState) receive(update feynman.ResearchUpdate) {
	if update.Root == "" || fsutil.CanonicalPath(update.Root) != s.root {
		return
	}
	text := update.Text
	switch update.Kind {
	case "reset":
		s.resetConversation()
	case "assistant", "user", "thought":
		n := len(s.messages)
		if n > 0 && update.Kind != "user" {
			last := &s.messages[n-1]
			if last.kind == update.Kind && last.messageID == update.MessageID && last.image == "" && update.Image == "" {
				s.appendToLastText(text)
				break
			}
		}
		s.appendMessage(message{kind: update.Kind, text: text, messageID: update.MessageID, image: update.Image})
	case "notice":
		if text != "" {
			s.appendMessage(message{kind: "notice", text: text, notify: update.NotifyType})
		}
	case "notify":
		body := update.Message
		if body == "" {
			body = text
		}
		if body != "" {
			s.appendMessage(message{kind: "notice", text: body, notify: update.NotifyType})
		}
	case "tool":
		if update.Tool != nil {
			s.mergeTool(*update.Tool)
		}
	case "plan":
		s.ensureChatItems()
		if n := len(s.messages); n > 0 && s.messages[n-1].kind == "plan" {
			steps := append([]feynman.ResearchPlanEntry(nil), update.Plan...)
			s.messages[n-1].steps = steps
			if len(s.chatItems) == n {
				s.chatItems[n-1].steps.Set(slices.Clone(steps))
			}
		} else {
			s.appendMessage(message{kind: "plan", steps: append([]feynman.ResearchPlanEntry(nil), update.Plan...)})
		}
	case "session", "setTitle":
		title := update.Title
		if title == "" {
			title = text
		}
		s.setTitle(title)
	case "config":
		if update.Config != nil {
			s.configs = append([]feynman.ResearchConfig(nil), update.Config...)
		}
		if update.Models != nil {
			s.models = append([]feynman.ResearchModel(nil), update.Models...)
			s.modelOptions = nil
		}
		if update.ThinkingLevels != nil {
			s.thinking = append([]string(nil), update.ThinkingLevels...)
		}
		if update.ThinkingLevel != "" {
			s.thinkingLevel = update.ThinkingLevel
		}
		if update.State != nil {
			s.session = *update.State
			if s.session.ThinkingLevel != "" {
				s.thinkingLevel = s.session.ThinkingLevel
			}
		}
		s.bumpConfig()
	case "usage":
		if update.Stats != nil {
			s.stats, s.hasStats = *update.Stats, true
		}
	case "queue":
		if update.Queue != nil {
			s.setQueue(*update.Queue)
		}
	case "progress":
		s.setProgress(text)
		if update.EventType == "agent_start" || update.EventType == "turn_start" {
			s.transition(turnStarted)
		}
	case "compactionStart":
		progress := text
		if progress == "" {
			progress = "Compacting conversation context…"
		}
		s.setProgress(progress)
	case "compactionEnd":
		s.setProgress("")
		if text != "" {
			tone := "error"
			if update.Aborted {
				tone = "warning"
			}
			s.appendMessage(message{kind: "notice", text: text, notify: tone})
		} else if update.Compaction != nil && update.Compaction.Summary != "" {
			s.appendMessage(message{kind: "notice", text: "Conversation context compacted."})
		}
	case "retryStart":
		progress := text
		if update.RetryAttempt > 0 {
			progress = "Retrying (" + itoa(update.RetryAttempt)
			if update.RetryMaxAttempts > 0 {
				progress += "/" + itoa(update.RetryMaxAttempts)
			}
			progress += ")…"
		} else if progress == "" {
			progress = "Retrying…"
		}
		s.setProgress(progress)
	case "retryEnd":
		s.setProgress("")
		if !update.RetrySuccess && text != "" {
			s.appendMessage(message{kind: "notice", text: text, notify: "error"})
		}
	case "agentSettled":
		s.setProgress("")
		s.transition(turnFinished)
		status := "interrupted"
		if update.Aborted {
			status = "cancelled"
		}
		s.reconcilePendingSteps(status)
	case "commands":
		s.commands = append([]feynman.ResearchCommand(nil), update.Commands...)
		s.bumpConfig()
	case "setStatus":
		key := update.StatusKey
		if key == "" {
			key = update.Key
		}
		if key != "" {
			if text == "" {
				delete(s.statuses, key)
			} else {
				s.statuses[key] = text
			}
			s.notifyStatuses()
		}
	case "setWidget":
		key := update.WidgetKey
		if key == "" {
			key = update.Key
		}
		if key != "" {
			lines := update.WidgetLines
			if lines == nil && text != "" {
				lines = strings.Split(text, "\n")
			}
			if len(lines) == 0 {
				delete(s.widgets, key)
			} else {
				copy := update
				copy.WidgetLines = append([]string(nil), lines...)
				s.widgets[key] = copy
			}
			s.notifyWidgets()
		}
	case "permission", "select", "confirm", "input", "editor":
		copy := update
		copy.Options = append([]feynman.ResearchOption(nil), update.Options...)
		s.setPermission(&copy)
	case "editorText", "set_editor_text":
		if strings.TrimSpace(s.draft) == "" {
			s.setDraft(text)
		} else if text != "" && text != s.draft {
			s.setSuggested(text)
		}
	case "permissionDone":
		if s.permission != nil && s.permission.RequestID == update.RequestID {
			s.setPermission(nil)
		}
	case "error":
		s.transition(connectionLost)
		s.statuses = make(map[string]string)
		s.notifyStatuses()
		s.setError(text)
		s.reconcilePendingSteps("interrupted")
	}
}

func (s *paneState) reconcilePendingSteps(status string) {
	s.ensureChatItems()
	for i := range s.messages {
		item := &s.messages[i]
		switch item.kind {
		case "tool":
			if !terminalResearchStep(item.tool.Status) {
				item.tool.Status = status
				if i < len(s.chatItems) {
					s.chatItems[i].tool.Set(item.tool)
				}
			}
		case "plan":
			changed := false
			for j := range item.steps {
				if !terminalResearchStep(item.steps[j].Status) {
					item.steps[j].Status = status
					changed = true
				}
			}
			if changed && i < len(s.chatItems) {
				s.chatItems[i].steps.Set(slices.Clone(item.steps))
			}
		}
	}
}

func terminalResearchStep(status string) bool {
	switch status {
	case "completed", "failed", "error", "cancelled", "canceled", "interrupted":
		return true
	default:
		return false
	}
}

func (s *paneState) mergeTool(patch feynman.ResearchTool) {
	s.ensureChatItems()
	for i := len(s.messages) - 1; i >= 0; i-- {
		if s.messages[i].kind != "tool" || s.messages[i].tool.ToolCallID != patch.ToolCallID {
			continue
		}
		current := &s.messages[i].tool
		if patch.Title != "" {
			current.Title = patch.Title
		}
		if patch.Kind != "" {
			current.Kind = patch.Kind
		}
		if patch.Status != "" {
			current.Status = patch.Status
		}
		if patch.Input != "" {
			current.Input = patch.Input
		}
		if patch.Output != "" {
			current.Output = patch.Output
		}
		if patch.ExitCode != nil {
			current.ExitCode = patch.ExitCode
		}
		if patch.DurationMs != 0 {
			current.DurationMs = patch.DurationMs
		}
		if patch.Locations != nil {
			current.Locations = append([]feynman.ResearchToolLocation(nil), patch.Locations...)
		}
		if patch.Images != nil {
			current.Images = append([]string(nil), patch.Images...)
		}
		if patch.Diffs != nil {
			current.Diffs = append([]feynman.ResearchToolDiff(nil), patch.Diffs...)
		}
		current.TerminalDelta += patch.TerminalDelta
		if len(current.TerminalDelta) > 65536 {
			current.TerminalDelta = current.TerminalDelta[len(current.TerminalDelta)-65536:]
		}
		if i < len(s.chatItems) {
			s.chatItems[i].tool.Set(*current)
		}
		return
	}
	s.appendMessage(message{kind: "tool", tool: patch})
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits [20]byte
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[index:])
}
