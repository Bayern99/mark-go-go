package acp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/genui"
)

var acpClientInfo = map[string]string{"name": ClientName, "version": ClientVersion}

var acpInitializeParams = map[string]any{
	"protocolVersion": ProtocolVersion,
	"clientInfo":      acpClientInfo,
	"clientCapabilities": map[string]any{
		"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
		"terminal": false,
	},
}

const defaultGenerationTimeout = genui.DefaultGenerationTimeout

const PromptActivityTimeout = 90 * time.Second

const acpPromptCancelAckTimeout = time.Second

const acpSessionCloseTimeout = time.Second

var thoughtOptionIDs = []string{traceThoughtID, "thoughtLevel", "reasoning_effort"}

var thoughtOptionCategories = []string{traceThoughtID, "thoughtLevel", "reasoning_effort", "reasoning"}

type ModelUpdater interface {
	SetModels(backend string, models []string) error
}

type SelectionUpdater interface {
	SetSelection(backend, model, thoughtLevel string) error
}

type GenerationJob struct {
	Req          genui.GenerateRequest
	Backend      string
	AgentCommand string
	Args         []string
	Model        string
	ViewPath     string
	Now          func() time.Time
	Models       ModelUpdater
	Selection    SelectionUpdater
	Timeout      time.Duration

	Env []string

	BeforeWrite func([]byte) error

	Validate func(context.Context, []byte) error

	Observe func(event string, payload any)

	ThoughtLevel string

	AgentCache *ProcessCache

	Prepare func(context.Context, genui.GenerateRequest, string) (string, func([]byte) ([]byte, error), error)

	PromptActivityTimeout time.Duration
}

func (j GenerationJob) promptActivityTimeout() time.Duration {
	if j.PromptActivityTimeout > 0 {
		return j.PromptActivityTimeout
	}
	return PromptActivityTimeout
}

func PromptIdleFailure() *genui.GenError {
	if runtime.GOOS != "darwin" {
		return genui.NewFailure(
			genui.FailTimeout,
			"Generation stopped because the agent stayed silent.",
			"Retry, or check the agent in GenUI settings.",
		)
	}
	return genui.NewFailure(
		genui.FailTimeout,
		"Generation may be waiting for macOS folder access.",
		"Allow the prompt, or enable Mark Go Go under Files and Folders (or Full Disk Access) in macOS System Settings, then retry.",
	)
}

func ResolveAgentCommand(command string) (string, error) {
	return resolveAgentCommand(command, nil)
}

func resolveAgentCommand(command string, env []string) (string, error) {
	if resolved, ok := fsutil.ResolveExecutable(command, fsutil.WithUserBinPath(env), nil); ok {
		return resolved, nil
	}
	return "", genui.NewFailure(genui.FailAgentNotFound, fmt.Sprintf("Could not find the agent command %q.", command), genui.HintAgentNotFound)
}

func RunGeneration(ctx context.Context, job GenerationJob, progress func(genui.GenerateProgress) error) (err error) {
	if progress == nil {
		progress = func(genui.GenerateProgress) error { return nil }
	}
	trace := newGenerationTrace(&job)
	if trace != nil {
		defer func() { trace.end(err) }()
	}
	runner := &turnRunner{job: job, trace: trace}
	defer func() {
		if closeErr := runner.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	orchestrator := &genui.Orchestrator{
		Runner:            runner,
		Req:               job.Req,
		ViewPath:          job.ViewPath,
		Model:             job.Model,
		ThoughtLevel:      job.ThoughtLevel,
		Now:               job.Now,
		Timeout:           job.Timeout,
		Validate:          job.Validate,
		BeforeWrite:       job.BeforeWrite,
		Prompt:            job.Prepare,
		OnDir:             func(dir string) { trace.runStart(&job, dir) },
		Artifact:          trace.artifactOrView,
		Observe:           trace.emit,
		MaxRepairAttempts: 1,
	}
	var sent func(genui.GenerateProgress) error = progress
	if trace != nil {
		sent = trace.phases(progress)
	}
	return orchestrator.Run(ctx, sent)
}

func (r *turnRunner) startAgent(dir string) error {
	if r.agent != nil {
		return nil
	}
	resolved, err := resolveAgentCommand(r.job.AgentCommand, r.job.Env)
	if err != nil {
		return err
	}
	r.resolved = resolved
	if r.job.AgentCache != nil {
		lease, err := r.job.AgentCache.lease(resolved, r.job.Args, r.job.Env)
		if err != nil {
			return genui.NewFailure(genui.FailAgentNotFound, fmt.Sprintf("Could not start the agent command %q: %v.", r.job.AgentCommand, err), genui.HintAgentNotFound)
		}
		r.lease = lease
		r.agent = lease.agent
		if lease.reused {
			r.trace.agentReused(resolved, lease.args, r.agent.PID(), lease.cwd, lease.startedAt, lease.idleSince)
		} else {
			r.trace.agentStart(resolved, lease.args, r.agent.PID(), lease.cwd)
		}
	} else {
		cmd := exec.Command(resolved, r.job.Args...)
		cmd.Dir = dir
		cmd.Env = fsutil.WithUserBinPath(r.job.Env)
		r.agent, err = NewAgent(cmd, fsutil.NewLimitBuffer(4<<10))
		if err != nil {
			return genui.NewFailure(genui.FailAgentNotFound, fmt.Sprintf("Could not start the agent command %q: %v.", r.job.AgentCommand, err), genui.HintAgentNotFound)
		}
		r.trace.agentStart(resolved, cmd.Args, r.agent.PID(), dir)
	}
	var observe func(direction string, line []byte)
	if r.trace != nil {
		observe = func(direction string, line []byte) {
			if direction == Received && !r.trace.acceptsInbound(line) {
				return
			}
			event := TraceACPSent
			if direction == Received {
				event = TraceACPReceived
			}
			r.trace.emit(event, &traceACPPayload{Direction: direction, Line: json.RawMessage(line)})
		}
	}
	r.agent.SetHandlers(r.handleRequest, r.handleNotification, observe)
	if r.lease == nil || !r.lease.reused {
		r.agent.Start()
	}
	return nil
}

func (r *turnRunner) Close() error {
	if r == nil {
		return nil
	}
	if r.agent != nil {
		r.agent.SetHandlers(nil, nil, nil)
	}
	if r.lease != nil {
		r.lease.release(r.sessionClosed)
		r.lease = nil
		r.agent = nil
		return nil
	}
	if r.agent != nil {
		r.agent.Kill()
		r.agent = nil
	}
	return nil
}

func (r *turnRunner) resetForTurn() {
	if r.agent != nil || r.lease != nil {
		_ = r.Close()
	}
	r.sessionClosed = false
	r.setSessionID("")
	r.cancelMu.Lock()
	r.cancelAcknowledged = false
	r.cancelMu.Unlock()
	r.modelMu.Lock()
	r.model = modelConfirmation{}
	r.modelMu.Unlock()
	r.optionsMu.Lock()
	r.options = nil
	r.optionsMu.Unlock()
	r.legacyModels = nil
	r.abortOnce = sync.Once{}
	r.abortReason = ""
	r.replyMu.Lock()
	r.reply.Reset()
	r.replyMu.Unlock()
}

func (r *turnRunner) Probe(ctx context.Context) (genui.ProbeResult, error) {
	return Probe(ctx, r.probeConfig())
}

func (r *turnRunner) ListModels(ctx context.Context) (genui.ModelCatalog, error) {
	return ListModels(ctx, SessionConfig{ProbeConfig: r.probeConfig()})
}

func (r *turnRunner) probeConfig() ProbeConfig {
	return ProbeConfig{
		Backend: r.job.Backend,
		Command: r.job.AgentCommand,
		Args:    r.job.Args,
		Env:     r.job.Env,
	}
}

func (r *turnRunner) ExecuteTurn(ctx context.Context, turn genui.Turn) (genui.TurnResult, error) {
	var none genui.TurnResult
	r.resetForTurn()
	r.turn = turn
	r.dir = turn.Dir
	r.abortCh = make(chan struct{})
	r.toolCalls = make(map[string]toolCallState)
	if err := r.startAgent(turn.Dir); err != nil {
		return none, err
	}
	var initialized struct {
		ProtocolVersion   int             `json:"protocolVersion"`
		AgentInfo         json.RawMessage `json:"agentInfo"`
		AgentCapabilities json.RawMessage `json:"agentCapabilities"`
		AuthMethods       json.RawMessage `json:"authMethods"`
	}
	if r.lease != nil && r.lease.reused {
		handshake := r.lease.initialize
		initialized.ProtocolVersion = handshake.protocolVersion
		initialized.AgentInfo = handshake.agentInfo
		initialized.AgentCapabilities = handshake.agentCapabilities
		initialized.AuthMethods = handshake.authMethods
		r.trace.initializeCached(acpClientInfo, ProtocolVersion, handshake.protocolVersion, handshake.agentInfo, handshake.agentCapabilities, handshake.authMethods, handshake.raw, r.lease.agent.PID(), r.lease.startedAt, r.lease.cwd)
	} else {
		var initRaw json.RawMessage
		var initRawPtr *json.RawMessage
		if r.trace != nil || r.lease != nil {
			initRawPtr = &initRaw
		}
		if err := r.callAgent(ctx, "initialize", acpInitializeParams, &initialized, initRawPtr); err != nil {
			return none, err
		}
		r.trace.initialized(initRaw, acpClientInfo, ProtocolVersion, initialized.ProtocolVersion, initialized.AgentInfo, initialized.AgentCapabilities, initialized.AuthMethods)
		if r.lease != nil {
			r.lease.storeInitialize(initRaw, initialized.ProtocolVersion, initialized.AgentInfo, initialized.AgentCapabilities, initialized.AuthMethods)
		}
	}
	if initialized.ProtocolVersion != ProtocolVersion {
		return none, genui.AgentErrorf("The agent speaks ACP protocol version %d, but this app speaks version %d.", initialized.ProtocolVersion, ProtocolVersion)
	}

	var opened struct {
		SessionID     string          `json:"sessionId"`
		ConfigOptions json.RawMessage `json:"configOptions"`
		Models        json.RawMessage `json:"models"`
	}
	var openedRaw json.RawMessage
	var openedRawPtr *json.RawMessage
	if r.trace != nil {
		openedRawPtr = &openedRaw
	}
	if err := r.callAgent(ctx, "session/new", map[string]any{
		"cwd":        r.dir,
		"mcpServers": []any{},
	}, &opened, openedRawPtr); err != nil {
		return none, err
	}
	if r.lease != nil {
		if err := r.lease.acceptSession(opened.SessionID); err != nil {
			return none, err
		}
	}
	r.setSessionID(opened.SessionID)
	r.trace.sessionNew(openedRaw, opened.SessionID)
	r.noteOptions(opened.ConfigOptions)
	r.legacyModels = legacyModelValues(opened.Models)
	if models := configValues(opened.ConfigOptions, "model"); len(models) > 0 && r.job.Models != nil {
		_ = r.job.Models.SetModels(r.job.Backend, models)
	}
	if err := r.step(genui.PhaseStarting, genui.PhaseStarting.CanonicalText()); err != nil {
		return none, err
	}

	requestedModel, effortFromID := genui.SplitModelID(turn.Model)
	requestedThought := turn.ThoughtLevel
	if requestedThought == "" {
		requestedThought = effortFromID
	}
	if requestedThought == "" {
		requestedThought = genui.DefaultACPThoughtLevel
	}
	if err := r.applyModel(ctx, requestedModel); err != nil {
		return none, err
	}
	if err := r.applyThoughtLevel(ctx, requestedThought); err != nil {
		return none, err
	}
	if err := r.confirmedSelection(); err != nil {
		return none, err
	}

	r.trace.prompt(turn.Prompt)
	var turned struct {
		StopReason string `json:"stopReason"`
	}
	var turnedRaw json.RawMessage
	var turnedRawPtr *json.RawMessage
	if r.trace != nil {
		turnedRawPtr = &turnedRaw
	}
	if err := r.callAgent(ctx, "session/prompt", map[string]any{
		"sessionId": r.session(),
		"prompt":    []map[string]any{{"type": "text", "text": turn.Prompt}},
	}, &turned, turnedRawPtr); err != nil {
		if errors.Is(err, genui.ErrCancelled) && r.turnWasAcknowledged() {
			r.settleSession()
		}
		return none, err
	}
	r.trace.promptResult(turnedRaw)
	switch turned.StopReason {
	case "", "end_turn":
	case "cancelled":
		r.settleSession()
		return none, genui.ErrCancelled
	case "refusal":
		r.settleSession()
		refused := genui.NewFailure(genui.FailAgentMessage, "The agent declined to make the view.", genui.HintAgentMessage)
		refused.Detail = genui.CutRunes(strings.TrimSpace(r.lastReply()), genui.MaxDetailRunes)
		return none, refused
	case "max_tokens", "max_turn_requests":
		r.settleSession()
		stopped := genui.NewFailure(genui.FailAgentMessage, "The agent stopped before finishing the view.", genui.HintAgentMessage)
		stopped.Detail = genui.CutRunes(strings.TrimSpace(r.lastReply()), genui.MaxDetailRunes)
		return none, stopped
	default:
		r.settleSession()
		stopped := genui.NewFailure(genui.FailAgentMessage, fmt.Sprintf("The agent stopped before finishing the view (%s).", turned.StopReason), genui.HintAgentMessage)
		stopped.Detail = genui.CutRunes(strings.TrimSpace(r.lastReply()), genui.MaxDetailRunes)
		return none, stopped
	}
	if err := r.modelProblem(); err != nil {
		r.settleSession()
		return none, err
	}
	if r.lease == nil {
		r.agent.Kill()
	} else if !r.settleSession() {
		r.agent.Kill()
	}
	return genui.TurnResult{Model: r.modelStamp(), Reply: r.lastReply()}, nil
}

func (r *turnRunner) step(phase genui.Phase, text string) error {
	if r.turn.Progress == nil {
		return nil
	}
	return r.turn.Progress(genui.GenerateProgress{Phase: phase, Text: text})
}

func (r *turnRunner) applyModel(ctx context.Context, requested string) error {
	if requested == "" {
		return nil
	}
	if opt, ok := findConfigOptionIn(r.currentOptions(), []string{traceModelOption}, []string{traceModelOption}); ok {
		r.markModelRequested(requested)
		var setRaw json.RawMessage
		if err := r.callAgent(ctx, "session/set_config_option", map[string]any{
			"sessionId": r.session(),
			"configId":  opt.ID,
			"value":     requested,
		}, nil, &setRaw); err != nil {
			r.trace.configSetError(opt.ID, requested, err)
			offered := opt.values()
			var ge *genui.GenError
			if len(offered) > 0 && errors.As(err, &ge) && ge.Kind == genui.FailAgentError {
				invalid := genui.NewFailure(genui.FailModelInvalid, fmt.Sprintf("The agent does not know the model %q.", requested), genui.HintModelInvalid)
				invalid.Models = offered
				return invalid
			}
			return err
		}
		r.trace.configSetResponse(opt.ID, requested, setRaw)
		r.noteOptions(configOptionsField(setRaw))
		r.noteModelOptions(configOptionsField(setRaw))
		return r.modelProblem()
	}
	if len(r.legacyModels) == 0 {
		r.trace.configSetSkipped(traceModelOption, requested, "the agent's session/new declared no model option and no legacy model list")
		return nil
	}
	value := requested
	if !slices.Contains(r.legacyModels, value) && slices.Contains(r.legacyModels, r.job.Model) {
		value = r.job.Model
	}
	r.markModelRequested(value)
	if err := r.callAgent(ctx, "session/set_model", map[string]any{
		"sessionId": r.session(),
		"modelId":   value,
	}, nil, nil); err != nil {
		r.trace.configSetError(traceModelOption, value, err)
		var ge *genui.GenError
		if !slices.Contains(r.legacyModels, value) && errors.As(err, &ge) && ge.Kind == genui.FailAgentError {
			invalid := genui.NewFailure(genui.FailModelInvalid, fmt.Sprintf("The agent does not know the model %q.", value), genui.HintModelInvalid)
			invalid.Models = r.legacyModels
			return invalid
		}
		return err
	}
	r.trace.configSetSkipped(traceModelOption, value, "the agent declared no model option, so the model was set through the legacy session/set_model")
	r.confirmModel(value)
	return nil
}

func (r *turnRunner) applyThoughtLevel(ctx context.Context, requested string) error {
	if requested == "" {
		return nil
	}
	opt, ok := findThoughtOption(r.currentOptions())
	if !ok {
		r.trace.configSetSkipped(traceThoughtID, requested, "the agent's current configOptions have no thought_level option")
		return nil
	}
	offered := opt.values()
	if !slices.Contains(offered, requested) {
		r.trace.configSetSkipped(opt.ID, requested, fmt.Sprintf("the agent's %s option does not offer %q; it offers %s", opt.ID, requested, strings.Join(genui.QuoteAll(offered), ", ")))
		return nil
	}
	var setRaw json.RawMessage
	if err := r.callAgent(ctx, "session/set_config_option", map[string]any{
		"sessionId": r.session(),
		"configId":  opt.ID,
		"value":     requested,
	}, nil, &setRaw); err != nil {
		r.trace.configSetError(opt.ID, requested, err)
		return err
	}
	r.trace.configSetResponse(opt.ID, requested, setRaw)
	r.noteOptions(configOptionsField(setRaw))
	return nil
}

func findThoughtOption(raw json.RawMessage) (acpConfigOption, bool) {
	return findConfigOptionIn(raw, thoughtOptionIDs, thoughtOptionCategories)
}

func (r *turnRunner) confirmedSelection() error {
	if r.job.Selection == nil {
		return nil
	}
	r.modelMu.Lock()
	model := r.model.actual
	confirmed := r.model.phase == modelConfirmed
	r.modelMu.Unlock()
	if !confirmed || model == "" {
		return nil
	}
	thought := ""
	requested := strings.TrimSpace(r.turn.ThoughtLevel)
	if requested != "" {
		if actual, ok := r.thoughtActual(); ok && actual == requested {
			thought = actual
		}
	}
	_ = r.job.Selection.SetSelection(r.job.Backend, model, thought)
	return nil
}

type modelPhase uint8

const (
	modelUnrequested modelPhase = iota
	modelRequested
	modelConfirmed
	modelMismatched
)

func (p modelPhase) String() string {
	switch p {
	case modelRequested:
		return "requested"
	case modelConfirmed:
		return "confirmed"
	case modelMismatched:
		return "mismatched"
	default:
		return "unrequested"
	}
}

type modelConfirmation struct {
	phase  modelPhase
	target string
	actual string
	detail string
}

func (m *modelConfirmation) request(target string) {
	if m.phase != modelMismatched {
		m.phase = modelRequested
	}
	m.target = target
}

func (m *modelConfirmation) confirm(model string) {
	if m.phase == modelMismatched {
		return
	}
	m.phase = modelConfirmed
	m.actual = model
}

func (m *modelConfirmation) note(actual, target string) {
	if m.phase == modelUnrequested || m.phase == modelMismatched {
		return
	}
	if actual != target {
		m.phase = modelMismatched
		m.detail = fmt.Sprintf("The agent reports the model %q, not the requested %q, so the view was not changed.", actual, target)
		return
	}
	m.phase = modelConfirmed
	m.actual = actual
}

var _ genui.Runner = (*turnRunner)(nil)

type turnRunner struct {
	job  GenerationJob
	dir  string
	turn genui.Turn

	trace    *generationTrace
	resolved string

	agent *Agent
	lease *acpLease

	sessionMu     sync.RWMutex
	sessionID     string
	sessionClosed bool

	cancelMu           sync.Mutex
	cancelAcknowledged bool

	modelMu sync.Mutex
	model   modelConfirmation

	optionsMu sync.Mutex
	options   json.RawMessage

	legacyModels []string

	toolCalls map[string]toolCallState

	abortCh     chan struct{}
	abortOnce   sync.Once
	abortReason string

	replyMu sync.Mutex
	reply   strings.Builder

	promptWatchMu sync.Mutex
	promptWatch   chan struct{}
}

var testHookMu sync.Mutex

var holdUsageUpdate func()

var holdAgentCallResult func(string)

func setHoldUsageUpdate(fn func()) {
	testHookMu.Lock()
	holdUsageUpdate = fn
	testHookMu.Unlock()
}

func setHoldAgentCallResult(fn func(string)) {
	testHookMu.Lock()
	holdAgentCallResult = fn
	testHookMu.Unlock()
}

func usageUpdateHold() func() {
	testHookMu.Lock()
	defer testHookMu.Unlock()
	return holdUsageUpdate
}

func agentCallResultHold() func(string) {
	testHookMu.Lock()
	defer testHookMu.Unlock()
	return holdAgentCallResult
}

func watchesPromptActivity(method string) bool {
	return method == "session/prompt" || method == "session/new"
}

func (r *turnRunner) callAgent(ctx context.Context, method string, params any, result any, raw *json.RawMessage) error {
	if ctx.Err() != nil {
		return genui.ErrCancelled
	}
	var idle <-chan time.Time
	var timer *time.Timer
	watching := watchesPromptActivity(method)
	if watching {
		r.armPromptWatch()
		timer = time.NewTimer(r.job.promptActivityTimeout())
		defer timer.Stop()
		idle = timer.C
	}
	ch := make(chan error, 1)
	go func() {
		err := r.agent.CallCapturing(method, params, result, raw)
		if hold := agentCallResultHold(); hold != nil {
			hold(method)
		}
		ch <- err
	}()
	for {
		var activity <-chan struct{}
		if watching && method == "session/prompt" {
			activity = r.promptActivity()
		}
		select {
		case err := <-ch:
			select {
			case <-r.abortCh:
				r.disarmPromptWatch()
				return genui.AgentError(r.abortReason)
			default:
			}
			r.disarmPromptWatch()
			return r.agentCallResult(method, err)
		case <-ctx.Done():
			r.disarmPromptWatch()
			r.cancelPromptTurn(method, ch)
			return genui.ErrCancelled
		case <-r.abortCh:
			r.disarmPromptWatch()
			return genui.AgentError(r.abortReason)
		case <-idle:
			if watching && (method == "session/new" || r.claimPromptIdle()) {
				r.disarmPromptWatch()
				r.cancelPromptTurn(method, ch)
				if r.agent != nil {
					r.agent.Kill()
				}
				return PromptIdleFailure()
			}
			idle = nil
			watching = false
		case <-activity:
			if timer != nil {
				timer.Stop()
			}
			watching = false
			idle = nil
		}
	}
}

func (r *turnRunner) armPromptWatch() {
	r.promptWatchMu.Lock()
	r.promptWatch = make(chan struct{})
	r.promptWatchMu.Unlock()
}

func (r *turnRunner) disarmPromptWatch() {
	r.promptWatchMu.Lock()
	r.promptWatch = nil
	r.promptWatchMu.Unlock()
}

func (r *turnRunner) promptActivity() <-chan struct{} {
	r.promptWatchMu.Lock()
	defer r.promptWatchMu.Unlock()
	return r.promptWatch
}

func (r *turnRunner) claimPromptIdle() bool {
	r.promptWatchMu.Lock()
	defer r.promptWatchMu.Unlock()
	if r.promptWatch == nil {
		return false
	}
	select {
	case <-r.promptWatch:
		return false
	default:
		r.promptWatch = nil
		return true
	}
}

func (r *turnRunner) notePromptActivity() {
	r.promptWatchMu.Lock()
	ch := r.promptWatch
	if ch == nil {
		r.promptWatchMu.Unlock()
		return
	}
	select {
	case <-ch:
	default:
		close(ch)
	}
	r.promptWatchMu.Unlock()
}

func (r *turnRunner) agentCallResult(method string, err error) error {
	if err == nil {
		return nil
	}
	var rpc *RPCError
	if !errors.As(err, &rpc) {
		if genui.IsAuthError(0, err.Error()) {
			return r.authRequired(err.Error())
		}
		return genui.AgentError(err.Error())
	}
	switch {
	case genui.IsAuthError(rpc.Code, rpc.Message):
		return r.authRequired(rpc.Message)
	case method == "session/prompt":
		stopped := genui.NewFailure(genui.FailAgentMessage, "The agent stopped with an error.", genui.HintAgentMessage)
		stopped.Detail = genui.CutRunes(rpc.Message, genui.MaxDetailRunes)
		return stopped
	default:
		return genui.AgentErrorf("The agent answered %s with an error: %s", method, rpc.Message)
	}
}

func (r *turnRunner) authRequired(detail string) error {
	if b, ok := genui.BackendByID(r.job.Backend); ok && b.LoginHint != "" {
		e := genui.NewFailure(genui.FailAuthRequired, "The agent is not signed in.", b.LoginHint)
		e.Detail = genui.CutRunes(detail, genui.MaxDetailRunes)
		return e
	}
	return genui.AuthRequired(r.job.AgentCommand, detail)
}

func (r *turnRunner) cancelPromptTurn(method string, done <-chan error) {
	sessionID := r.session()
	if method != "session/prompt" || sessionID == "" || r.agent == nil {
		return
	}
	r.agent.CancelTurn(sessionID)
	timer := time.NewTimer(acpPromptCancelAckTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err == nil {
			r.markCancelAcknowledged()
		}
	case <-r.abortCh:
	case <-timer.C:
	}
}

func (r *turnRunner) markCancelAcknowledged() {
	r.cancelMu.Lock()
	r.cancelAcknowledged = true
	r.cancelMu.Unlock()
}

func (r *turnRunner) turnWasAcknowledged() bool {
	r.cancelMu.Lock()
	defer r.cancelMu.Unlock()
	return r.cancelAcknowledged
}

func (r *turnRunner) settleSession() bool {
	if r.lease == nil {
		return true
	}
	if r.sessionClosed {
		return true
	}
	sessionID := r.session()
	if sessionID == "" || !r.lease.supportsClose() {
		return false
	}
	if !r.closeSessionBounded(sessionID) {
		return false
	}
	r.sessionClosed = true
	return true
}

func (r *turnRunner) closeSessionBounded(sessionID string) bool {
	done := make(chan error, 1)
	go func() {
		done <- r.agent.Call("session/close", map[string]any{"sessionId": sessionID}, nil)
	}()
	timer := time.NewTimer(acpSessionCloseTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err == nil
	case <-timer.C:
		return false
	}
}

func (r *turnRunner) abort(msg string) {
	r.abortOnce.Do(func() {
		r.abortReason = msg
		close(r.abortCh)
		if r.agent != nil {
			r.agent.CancelTurn(r.session())
			go r.agent.Kill()
		}
	})
}

func (r *turnRunner) lastReply() string {
	r.replyMu.Lock()
	defer r.replyMu.Unlock()
	return r.reply.String()
}

func (r *turnRunner) setSessionID(id string) {
	r.sessionMu.Lock()
	r.sessionID = id
	r.sessionMu.Unlock()
}

func (r *turnRunner) session() string {
	r.sessionMu.RLock()
	defer r.sessionMu.RUnlock()
	return r.sessionID
}

func (r *turnRunner) noteOptions(options json.RawMessage) {
	if len(options) == 0 {
		return
	}
	r.optionsMu.Lock()
	r.options = cloneRaw(options)
	r.optionsMu.Unlock()
}

func (r *turnRunner) currentOptions() json.RawMessage {
	r.optionsMu.Lock()
	defer r.optionsMu.Unlock()
	return cloneRaw(r.options)
}

func (r *turnRunner) confirmModel(model string) {
	r.modelMu.Lock()
	defer r.modelMu.Unlock()
	r.model.confirm(model)
}

func (r *turnRunner) noteModelOptions(options json.RawMessage) {
	if r.job.Model == "" || len(options) == 0 {
		return
	}
	r.modelMu.Lock()
	unrequested := r.model.phase == modelUnrequested
	r.modelMu.Unlock()
	if unrequested {
		return
	}
	opt, ok := findConfigOption(options, traceModelOption)
	if !ok {
		return
	}
	current, ok := opt.current()
	if !ok {
		return
	}
	actual, ok := configString(current)
	if !ok {
		return
	}
	r.modelMu.Lock()
	defer r.modelMu.Unlock()
	target := r.model.target
	if target == "" {
		target = r.job.Model
	}
	r.model.note(actual, target)
}

func (r *turnRunner) markModelRequested(requested string) {
	r.modelMu.Lock()
	r.model.request(requested)
	r.modelMu.Unlock()
}

func (r *turnRunner) thoughtActual() (string, bool) {
	opt, ok := findThoughtOption(r.currentOptions())
	if !ok {
		return "", false
	}
	current, ok := opt.current()
	if !ok {
		return "", false
	}
	return configString(current)
}

func (r *turnRunner) modelProblem() error {
	if r.job.Model == "" {
		return nil
	}
	r.modelMu.Lock()
	defer r.modelMu.Unlock()
	if r.model.phase == modelMismatched {
		return genui.AgentError(r.model.detail)
	}
	return nil
}

func (r *turnRunner) modelStamp() string {
	r.modelMu.Lock()
	defer r.modelMu.Unlock()
	return r.model.actual
}

func (r *turnRunner) notificationBelongsToSession(params json.RawMessage) bool {
	var p struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(params, &p) != nil || p.SessionID == "" {
		return true
	}
	return p.SessionID == r.session()
}

func (r *turnRunner) handleNotification(method string, params json.RawMessage) {
	if !r.notificationBelongsToSession(params) {
		return
	}
	if method == "session/config_option_update" {
		var p struct {
			ConfigOptions json.RawMessage `json:"configOptions"`
		}
		_ = json.Unmarshal(params, &p)
		opts := p.ConfigOptions
		if len(opts) == 0 {
			var upd struct {
				Update struct {
					ConfigOptions json.RawMessage `json:"configOptions"`
				} `json:"update"`
			}
			_ = json.Unmarshal(params, &upd)
			opts = upd.Update.ConfigOptions
		}
		r.trace.configOptionUpdate(method, params, opts)
		r.noteOptions(opts)
		r.noteModelOptions(opts)
		return
	}
	if method != "session/update" {
		return
	}
	var upd struct {
		Update struct {
			SessionUpdate string `json:"sessionUpdate"`
			Content       *struct {
				Text string `json:"text"`
			} `json:"content"`
			ConfigOptions json.RawMessage `json:"configOptions"`
			ToolCallID    string          `json:"toolCallId"`
			Name          string          `json:"name"`
			Kind          string          `json:"kind"`
			Title         string          `json:"title"`
			Status        string          `json:"status"`
			Locations     []Location      `json:"locations"`
			Used          float64         `json:"used"`
		} `json:"update"`
	}
	if json.Unmarshal(params, &upd) != nil {
		return
	}
	u := upd.Update
	if u.SessionUpdate == "usage_update" {
		if hold := usageUpdateHold(); hold != nil {
			hold()
		}
	}
	if u.SessionUpdate == "usage_update" {
		if u.Used > 0 {
			r.notePromptActivity()
		}
	} else if promptActivityKind(u.SessionUpdate) {
		r.notePromptActivity()
	}
	switch u.SessionUpdate {
	case "agent_message_chunk":
		if u.Content != nil {
			r.replyMu.Lock()
			r.reply.WriteString(u.Content.Text)
			r.replyMu.Unlock()
		}
	case "agent_thought_chunk":
		_ = r.step(genui.PhaseThinking, genui.PhaseThinking.CanonicalText())
	case "config_option_update":
		opts := u.ConfigOptions
		if len(opts) == 0 {
			opts = configOptionsField(params)
		}
		r.trace.configOptionUpdate(method, params, opts)
		r.noteOptions(opts)
		r.noteModelOptions(opts)
	case "tool_call", "tool_call_update":
		r.handleToolCall(u.ToolCallID, u.Kind, u.Title, u.Name, u.Locations)
	}
}

func promptActivityKind(kind string) bool {
	switch kind {
	case "agent_thought_chunk", "agent_message_chunk", "tool_call", "tool_call_update", "plan":
		return true
	default:
		return false
	}
}

type toolCallState struct {
	kind      string
	locations []Location
}

func notificationToolAllowed(dir, kind string, locations []string) bool {
	if kind == "" {
		for _, loc := range locations {
			if !notificationPathInside(dir, loc) {
				return false
			}
		}
		return true
	}
	switch kind {
	case "think":
		return true
	case "read", "search", "edit":
		for _, loc := range locations {
			if !genui.AgentToolAllowed(dir, kind, []string{loc}) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func notificationPathInside(dir, loc string) bool {
	resolved := fsutil.ResolveToolPath(dir, loc)
	rel, err := filepath.Rel(dir, resolved)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (r *turnRunner) handleToolCall(id, kind, title, name string, locations []Location) {
	prior := r.toolCalls[id]
	effectiveKind := kind
	if effectiveKind == "" {
		effectiveKind = prior.kind
	}
	effectiveLocations := locations
	if len(effectiveLocations) == 0 && (kind == "" || kind == prior.kind) {
		effectiveLocations = prior.locations
	}
	state := prior
	if kind != "" {
		state.kind = kind
	}
	if len(locations) > 0 {
		state.locations = locations
	} else if kind != "" && kind != prior.kind {
		state.locations = nil
	}
	if id != "" {
		r.toolCalls[id] = state
	}

	paths := make([]string, len(effectiveLocations))
	for i, loc := range effectiveLocations {
		paths[i] = loc.Path
	}
	if !notificationToolAllowed(r.dir, effectiveKind, paths) {
		stopped := cmp.Or(title, name, id, effectiveKind, "a tool call")
		r.abort(fmt.Sprintf("The agent tried to use %q outside its folder, so the run was stopped and the view was not changed.", stopped))
		return
	}
	switch effectiveKind {
	case "read", "search":
		_ = r.step(genui.PhaseReading, genui.PhaseReading.CanonicalText())
	case "edit":
		_ = r.step(genui.PhaseWriting, genui.PhaseWriting.CanonicalText())
	}
}

func (r *turnRunner) handleRequest(method string, params json.RawMessage) (any, *RPCError) {
	if method != "session/request_permission" {
		return nil, &RPCError{Code: -32601, Message: "method not found"}
	}
	if !r.notificationBelongsToSession(params) {
		return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}, nil
	}
	r.notePromptActivity()
	var req struct {
		ToolCall struct {
			Kind      string     `json:"kind"`
			Title     string     `json:"title"`
			Locations []Location `json:"locations"`
		} `json:"toolCall"`
		Options []PermissionOption `json:"options"`
	}
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, &RPCError{Code: -32602, Message: "invalid params"}
	}
	paths := make([]string, len(req.ToolCall.Locations))
	for i, loc := range req.ToolCall.Locations {
		paths[i] = loc.Path
	}
	option := choosePermissionOption(req.Options, genui.AgentToolAllowed(r.dir, req.ToolCall.Kind, paths))
	if option == "" {
		return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}, nil
	}
	return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": option}}, nil
}

func choosePermissionOption(options []PermissionOption, allowed bool) string {
	preferred, kindPrefix := "allow_once", "allow_"
	if !allowed {
		preferred, kindPrefix = "reject_once", "reject_"
	}
	fallback := ""
	for _, o := range options {
		if o.Kind == preferred {
			return o.OptionID
		}
		if fallback == "" && strings.HasPrefix(o.Kind, kindPrefix) {
			fallback = o.OptionID
		}
	}
	return fallback
}

func legacyModelValues(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var listed struct {
		AvailableModels []struct {
			ModelID string `json:"modelId"`
			ID      string `json:"id"`
		} `json:"availableModels"`
	}
	if json.Unmarshal(raw, &listed) != nil {
		return nil
	}
	values := make([]string, 0, len(listed.AvailableModels))
	for _, m := range listed.AvailableModels {
		id := cmp.Or(strings.TrimSpace(m.ModelID), strings.TrimSpace(m.ID))
		if id != "" {
			values = append(values, id)
		}
	}
	return values
}

func configValues(raw json.RawMessage, id string) []string {
	if len(raw) == 0 {
		return nil
	}
	var opts []struct {
		ID      string `json:"id"`
		Options []struct {
			Value any `json:"value"`
		} `json:"options"`
	}
	if json.Unmarshal(raw, &opts) != nil {
		return nil
	}
	for _, opt := range opts {
		if opt.ID != id {
			continue
		}
		values := make([]string, 0, len(opt.Options))
		for _, o := range opt.Options {
			if s, ok := o.Value.(string); ok {
				values = append(values, s)
			} else if o.Value != nil {
				values = append(values, fmt.Sprintf("%v", o.Value))
			}
		}
		return values
	}
	return nil
}

func hashSection(text string, sec genui.SectionRef) (string, bool) {
	return genui.SectionHashOf(text, sec)
}

func utf16Len(s string) int { return genui.UTF16Len(s) }

func hashUTF16Range(text string, start, end int) (string, bool) {
	return genui.SectionHashOf(text, genui.SectionRef{Start: start, End: end})
}
