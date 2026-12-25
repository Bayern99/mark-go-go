package nativegenui

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bayern99/mark-go-go/internal/folderaccess"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/usererror"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

var startFolderAccess = folderaccess.Start

var waitFolderAccess = folderaccess.Wait

var folderAccessNeedsWait = folderaccess.NeedsWait

func (p *panel) requestFolderAccess() {
	id, _ := p.settings.GenUI.Active()
	if id == "" {
		return
	}
	startFolderAccess()
}

func (p *panel) waitForFolderAccess() {
	p.requestFolderAccess()
	if waitFolderAccess != nil {
		waitFolderAccess()
	}
}

func agentDidNotAnswer(err error) string {
	if runtime.GOOS == "darwin" && (errors.Is(err, context.DeadlineExceeded) || errors.Is(err, genui.ErrCancelled)) {
		return "The agent did not answer. Allow Documents and Downloads folder access, or choose Open System Settings, then Test & Refresh."
	}
	return "The agent did not answer. Run the command in Terminal, then choose Test & Refresh."
}

func (p *panel) rememberBackend(id string) {
	if p.save == nil || id == "" || p.settings.GenUI.SavedBackend() != "" {
		return
	}
	next, err := p.save(workspace.SettingsPatch{GenUI: &workspace.GenUIPatch{Backend: &id}})
	if err != nil {
		return
	}
	p.settings = next
}

type backendEdit struct {
	command, arguments             string
	commandEdited, argumentsEdited bool
	advancedOpen, advancedChosen   bool
	commandSig                     *ui.Signal[string]
	argumentsSig                   *ui.Signal[string]
	commandEditedSig               *ui.Signal[bool]
	argumentsEditedSig             *ui.Signal[bool]
	advancedOpenSig                *ui.Signal[bool]
}

func (e *backendEdit) ensureSignals() {
	if e.commandSig == nil {
		e.commandSig = ui.NewSignal(e.command)
	}
	if e.argumentsSig == nil {
		e.argumentsSig = ui.NewSignal(e.arguments)
	}
	if e.commandEditedSig == nil {
		e.commandEditedSig = ui.NewSignal(e.commandEdited)
	}
	if e.argumentsEditedSig == nil {
		e.argumentsEditedSig = ui.NewSignal(e.argumentsEdited)
	}
	if e.advancedOpenSig == nil {
		e.advancedOpenSig = ui.NewSignal(e.advancedOpen)
	}
}

func (e *backendEdit) syncSignals() {
	if e.commandSig != nil {
		e.commandSig.Set(e.command)
	}
	if e.argumentsSig != nil {
		e.argumentsSig.Set(e.arguments)
	}
	if e.commandEditedSig != nil {
		e.commandEditedSig.Set(e.commandEdited)
	}
	if e.argumentsEditedSig != nil {
		e.argumentsEditedSig.Set(e.argumentsEdited)
	}
	if e.advancedOpenSig != nil {
		e.advancedOpenSig.Set(e.advancedOpen)
	}
}

type backendStatus struct {
	probe         genui.ProbeResult
	catalog       genui.ModelCatalog
	searchedDirs  []string
	tested        bool
	busy          bool
	waitingFolder atomic.Bool
}

func (p *panel) revision() *ui.Signal[uint64] {
	if p.rev == nil {
		p.rev = ui.NewSignal(uint64(0))
	}
	return p.rev
}

func (p *panel) bump() {
	if p.rev != nil {
		p.rev.Set(p.rev.Peek() + 1)
	}
}

func (p *panel) status(id string) *backendStatus {
	if p.backends == nil {
		p.backends = map[string]*backendStatus{}
	}
	s := p.backends[id]
	if s == nil {
		s = &backendStatus{}
		p.backends[id] = s
	}
	return s
}

func (p *panel) editFor(id string) *backendEdit {
	if p.edits == nil {
		p.edits = map[string]*backendEdit{}
	}
	edit := p.edits[id]
	if edit == nil {
		edit = &backendEdit{}
		p.edits[id] = edit
	}
	backend := p.settings.GenUI.For(id)
	if !edit.commandEdited {
		edit.command = backend.Command
	}
	if !edit.argumentsEdited {
		encoded, _ := json.Marshal(append([]string{}, backend.Args...))
		edit.arguments = string(encoded)
	}
	if !edit.advancedChosen {
		edit.advancedOpen = id == genui.BackendCustom
		edit.advancedChosen = true
	}
	return edit
}

func (p *panel) syncEdit(id string) {
	if edit := p.edits[id]; edit != nil {
		backend := p.settings.GenUI.For(id)
		if !edit.commandEdited {
			edit.command = backend.Command
		}
		if !edit.argumentsEdited {
			encoded, _ := json.Marshal(append([]string{}, backend.Args...))
			edit.arguments = string(encoded)
		}
		edit.syncSignals()
	}
}

func parseArguments(text string) ([]string, error) {
	var values []*string
	invalid := usererror.New(`Enter a JSON array of strings, for example ["--profile","My Profile"].`)
	if err := json.Unmarshal([]byte(text), &values); err != nil || values == nil {
		return nil, invalid
	}
	args := make([]string, len(values))
	for i, value := range values {
		if value == nil {
			return nil, invalid
		}
		args[i] = *value
	}
	return args, nil
}

func (p *panel) selectBackend(id string) {
	if p.save == nil {
		return
	}
	next, err := p.save(workspace.SettingsPatch{GenUI: &workspace.GenUIPatch{Backend: &id}})
	if err != nil {
		p.fail("The backend could not be switched. Try again.", err)
		return
	}
	p.clearFailure()
	p.settings = next
	p.setupChecks.reset()
	p.setupLoads.reset()
	p.refreshLightReadiness()
	p.syncEdit(id)
	p.requestFolderAccess()
	p.bump()
}

func (p *panel) saveBackend(id string, patch workspace.GenUIBackendPatch) {
	if p.save == nil {
		return
	}
	next, err := p.save(workspace.SettingsPatch{GenUI: &workspace.GenUIPatch{Backends: map[string]workspace.GenUIBackendPatch{
		id: patch,
	}}})
	if err != nil {
		p.fail("The backend settings were not saved. Try again.", err)
		return
	}
	p.clearFailure()
	p.settings = next
	p.syncEdit(id)
	p.requestFolderAccess()
	p.bump()
}

func (p *panel) selectBackendOption(id string, choice workspace.GenUIBackendPatch) {
	state := p.status(id)
	confirm := p.confirmSelection
	if state.busy || confirm == nil {
		return
	}
	state.busy = true
	p.clearFailure()
	p.bump()
	go func() {
		catalog, updated, err := confirm(id, choice)
		p.after(func() {
			state := p.status(id)
			state.busy = false
			if err != nil {
				p.fail("The agent did not accept the change. Choose a model it offers.", err)
				return
			}
			p.settings = updated
			state.catalog = catalog
			p.bump()
		})
	}()
}

func (p *panel) backendBlocked(id string) bool {
	if !p.backendSetUp(id) {
		return true
	}
	switch p.status(id).probe.Status {
	case genui.AgentMissing, genui.AgentLoginRequired, genui.AgentOutdated, genui.AgentFailed:
		return true
	}
	return false
}

func (p *panel) pluginReadiness() (readiness.Readiness, bool) {
	id, _ := p.settings.GenUI.Active()
	if !p.backendSetUp(id) {
		return readiness.Readiness{}, false
	}
	return p.status(id).probe.Readiness(id, nil, time.Time{}), true
}

func (p *panel) backendSetUp(id string) bool {
	if id == "" {
		return false
	}
	return id != genui.BackendCustom || strings.TrimSpace(p.settings.GenUI.For(id).Command) != ""
}

func readinessProbe(result readiness.Readiness) genui.ProbeResult {
	probe := genui.ProbeResult{
		Executable: result.Executable,
		Version:    result.Version,
		Detail:     result.Detail,
		Status:     genui.AgentUnknown,
	}
	if result.Action != nil {
		probe.Hint = result.Action.Label
	}
	switch result.State {
	case readiness.Ready:
		probe.Status = genui.AgentReady
	case readiness.NeedsLogin:
		probe.Status = genui.AgentLoginRequired
	case readiness.Outdated:
		probe.Status = genui.AgentOutdated
	case readiness.NotInstalled:
		probe.Status = genui.AgentMissing
	case readiness.Broken:
		probe.Status = genui.AgentFailed
	}
	return probe
}

type lightReadiness struct {
	result     readiness.Readiness
	configured bool
}

func (p *panel) refreshLightReadiness() {
	if p.checkReadiness == nil {
		return
	}
	results := make(map[string]lightReadiness, len(genui.Backends))
	for _, backend := range genui.OrderedBackends() {
		result, configured := p.checkReadiness(backend.ID)
		results[backend.ID] = lightReadiness{result: result, configured: configured}
	}
	p.applyLightReadiness(results)
}

func (p *panel) applyLightReadiness(results map[string]lightReadiness) {
	for _, backend := range genui.OrderedBackends() {
		state := p.status(backend.ID)
		previousExecutable := state.probe.Executable
		checked := results[backend.ID]
		if !checked.configured {
			state.probe = genui.ProbeResult{}
			state.searchedDirs = nil
			state.tested = false
			continue
		}
		state.searchedDirs = append([]string(nil), checked.result.SearchedDirs...)
		probe := readinessProbe(checked.result)
		if probe.Status == genui.AgentMissing || probe.Executable != previousExecutable {
			state.tested = false
		}
		if state.tested {
			probe = genui.ModelProbeResult(backend.ID, probe, state.catalog, nil)
		}
		state.probe = probe
	}
	active, _ := p.settings.GenUI.Active()
	if active == "" {
		for _, backend := range genui.OrderedBackends() {
			if !backendInstalled(p.status(backend.ID).probe.Status) {
				continue
			}
			p.settings.GenUI.Backend = backend.ID
			break
		}
	}
	p.bump()
}

func backendInstalled(status genui.AgentStatus) bool {
	switch status {
	case genui.AgentReady, genui.AgentLoginRequired, genui.AgentUnknown, genui.AgentOutdated, genui.AgentFailed:
		return true
	default:
		return false
	}
}

func (p *panel) reloadAndCheckReadiness() {
	if p.reloadSettings != nil {
		p.settings = p.reloadSettings()
	}
	p.refreshLightReadiness()
}

func (p *panel) probeOnFocus() {
	p.reloadAndCheckReadiness()
	id, _ := p.settings.GenUI.Active()
	if !p.backendSetUp(id) {
		return
	}
	state := p.status(id)
	if !state.tested || state.busy || state.probe.Status == genui.AgentMissing {
		return
	}
	p.testConnection(id, false)
}

func (p *panel) noteGenerationFailure(err error, id string) {
	if err == nil || id == "" {
		return
	}
	state := p.status(id)
	next := genui.GenerationProbeResult(state.probe, err)
	if sameProbeResult(state.probe, next) {
		return
	}
	state.probe = next
	p.bump()
}

func sameProbeResult(a, b genui.ProbeResult) bool {
	return a.Status == b.Status && a.Executable == b.Executable && a.Version == b.Version && a.Detail == b.Detail && a.Hint == b.Hint && slices.Equal(a.AuthMethods, b.AuthMethods)
}

func (p *panel) testConnection(id string, refreshModels bool) {
	p.testConnectionDone(id, refreshModels, nil)
}

func (p *panel) testConnectionDone(id string, refreshModels bool, done func(error)) {
	state := p.status(id)
	if state.busy || !p.backendSetUp(id) {
		if done != nil {
			err := usererror.New("Another backend check is already running.")
			if !p.backendSetUp(id) {
				err = usererror.New("Choose and install a backend first.")
			}
			done(err)
		}
		return
	}
	state.busy = true
	state.waitingFolder.Store(folderAccessNeedsWait())
	p.clearFailure()
	p.bump()
	probe, refresh := p.probe, p.refresh
	go func() {
		p.waitForFolderAccess()
		state.waitingFolder.Store(false)
		var result genui.ProbeResult
		var probeErr error
		if probe != nil {
			result, probeErr = probe(id)
		}
		var catalog genui.ModelCatalog
		var refreshErr error
		if refreshModels && probeErr == nil && result.Status != genui.AgentMissing && result.Status != genui.AgentOutdated && refresh != nil {
			catalog, refreshErr = refresh(id)
		}
		p.after(func() {
			state := p.status(id)
			state.busy = false
			state.waitingFolder.Store(false)
			state.tested = true
			if probeErr == nil {
				state.probe = result
			} else {
				state.probe = genui.GenerationProbeResult(state.probe, probeErr)
			}
			if refreshModels && refresh != nil && refreshErr == nil && (catalog.Models != nil || catalog.CurrentModel != "") {
				state.catalog = catalog
			}
			state.probe = genui.ModelProbeResult(id, state.probe, state.catalog, refreshErr)
			err := firstError(probeErr, refreshErr)
			if err != nil {
				p.fail(agentDidNotAnswer(err), err)
			} else {
				p.rememberBackend(id)
				p.clearFailure()
			}
			if done != nil {
				done(err)
			}
			p.bump()
		})
	}()
}

func (p *panel) signInInTerminal(id string) {
	signIn := p.signIn
	if signIn == nil {
		return
	}
	go func() {
		err := signIn(id)
		p.after(func() {
			if err != nil {
				p.fail("Sign-in did not finish. Run the sign-in command in Terminal, then choose Test & Refresh.", err)
				return
			}
			p.clearFailure()
			p.bump()
		})
	}()
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *panel) fail(notice string, err error) {
	var typed *genui.GenError
	if errors.As(err, &typed) {
		p.settingsMessage = strings.TrimSpace(typed.Message + " " + typed.Hint)
		p.settingsDetail = typed.Detail
		p.bump()
		return
	}
	p.settingsMessage = notice
	p.settingsDetail = strings.TrimSpace(err.Error())
	p.bump()
}

func (p *panel) clearFailure() {
	p.settingsMessage, p.settingsDetail = "", ""
	p.bump()
}

func (p *panel) after(fn func()) {
	if p.runOnUI != nil {
		p.runOnUI(fn)
		return
	}
	p.pending.add(fn)
}

func (p *panel) bindPending(c *ui.Context) {
	if c == nil {
		return
	}
	if p.pending.setPost(func() { c.Post(p.applyPending) }) {
		c.Post(p.applyPending)
	}
}

func (p *panel) applyPending() {
	runs := p.pending.take()
	for _, run := range runs {
		run()
	}
}

type pendingUpdates struct {
	mu   sync.Mutex
	runs []func()
	post func()
}

func (q *pendingUpdates) setPost(post func()) bool {
	q.mu.Lock()
	q.post = post
	hasPending := len(q.runs) > 0
	q.mu.Unlock()
	return hasPending
}

func (q *pendingUpdates) add(run func()) {
	q.mu.Lock()
	q.runs = append(q.runs, run)
	post := q.post
	q.mu.Unlock()
	if post != nil {
		post()
	}
}

func (q *pendingUpdates) take() []func() {
	q.mu.Lock()
	runs := q.runs
	q.runs = nil
	q.mu.Unlock()
	return runs
}
