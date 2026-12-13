package nativegenui

import (
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/usererror"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

const setupLoadNote = "Load models reads only the model list; it does not send your document."

type backendOperations map[string]*portrait.AsyncOperation

func (operations *backendOperations) operation(id string) *portrait.AsyncOperation {
	if *operations == nil {
		*operations = backendOperations{}
	}
	operation := (*operations)[id]
	if operation == nil {
		operation = &portrait.AsyncOperation{}
		(*operations)[id] = operation
	}
	return operation
}

func (operations backendOperations) reset() {
	for _, operation := range operations {
		operation.Reset()
	}
}

func (p *panel) drawSetupHead(c *ui.Context, _ nativeui.SettingsQuery) {
	p.applyPending()
	if p.setupRequired() {
		p.setupStarted = true
	}
	if p.setupCardShown() {
		p.drawSetupCard(c)
	}
}

func (p *panel) setupCardShown() bool {
	return !p.setupDismissed && (p.setupRequired() || p.setupStarted && !p.currentDocumentHasView())
}

func (p *panel) setupRequired() bool {
	active, _ := p.settings.GenUI.Active()
	return p.backendBlocked(active)
}

func (p *panel) currentDocumentHasView() bool {
	if p.currentDocument == nil {
		return false
	}
	v, _, ok := p.currentDocument()
	return ok && documentHasView(v)
}

func documentHasView(v *documentView) bool {
	return v != nil && (v.snapshot.Exists || v.reading.surface != nil)
}

func (p *panel) drawSetupCard(c *ui.Context) ui.Element {
	active, _ := p.settings.GenUI.Active()
	state := p.status(active)
	info, _ := genui.BackendByID(active)
	check, load := p.setupChecks.operation(active), p.setupLoads.operation(active)
	setUp := p.backendSetUp(active)
	installed := setUp && backendInstalled(state.probe.Status)
	modelsLoaded := len(state.catalog.Models) > 0
	loggedIn := state.probe.Status != genui.AgentLoginRequired
	pending := check.Running() || load.Running() || state.busy
	var v *documentView
	hasDocument := false
	if p.currentDocument != nil {
		v, _, hasDocument = p.currentDocument()
		hasDocument = hasDocument && v != nil
	}
	next := setupNextStep(setUp, installed, loggedIn, modelsLoaded)
	var chooseResult *portrait.AsyncOperation
	if !setUp {
		chooseResult = check
	}
	return portrait.SetupCard(c, "genui-setup", portrait.SetupCardSpec{
		Title: "Set up GenUI",
		Label: "GenUI setup",
		Trailing: func() {
			if portrait.QuietIconButton(c, portrait.IconX, "Dismiss GenUI setup").Clicked() {
				p.setupDismissed = true
			}
		},
		Build: func(setup *portrait.Setup) {
			setup.Step(portrait.SetupStep{
				Status:  setupStatus(setUp, stepChoose, next),
				Tone:    setupTone(setUp),
				Title:   "Choose a backend",
				Detail:  chooseBackendDetail(active, setUp),
				Actions: p.chooseBackendActions(setUp, pending, check),
				Result:  chooseResult,
			})
			if !setUp {
				return
			}
			setup.Step(portrait.SetupStep{
				Status:    setupStatus(installed, stepInstall, next),
				Tone:      setupTone(installed),
				Title:     "Install " + info.Name,
				Detail:    installDetail(state, info),
				Actions:   p.installActions(c, active, info, installed, next, pending, check),
				Result:    check,
				Diagnosis: "Searched folders and the self-check",
				Details:   func() { p.drawDiagnosis(c, active, state, info) },
			})
			setup.Step(portrait.SetupStep{
				Status: setupStatus(modelsLoaded, stepLoadModels, next),
				Tone:   setupTone(modelsLoaded),
				Title:  "Load models",
				Detail: setupLoadNote,
				Actions: []portrait.SetupAction{{
					Key: "genui-setup-load", Title: "Load models", Label: "Load models",
					Spec:         portrait.ButtonSpec{Look: setupPrimary(next == stepLoadModels), Disabled: !installed || pending},
					PendingTitle: "Loading models…",
					State:        load,
					OnPress:      func() { p.loadSetupModels(active) },
				}},
				Result: load,
			})
			setup.Step(p.signInStep(c, active, info, loggedIn, installed && modelsLoaded, next, pending))
			setup.Step(portrait.SetupStep{
				Status: setupStatus(documentHasView(v), stepGenerate, next),
				Tone:   setupTone(documentHasView(v)),
				Title:  "Generate reading view",
				Detail: "The reading view is saved beside the document; the Markdown stays the source.",
				Actions: []portrait.SetupAction{{
					Key: "genui-setup-generate", Title: "Generate reading view", Label: "Generate reading view",
					Spec: portrait.ButtonSpec{
						Look:     setupPrimary(next == stepGenerate),
						Disabled: !hasDocument || p.backendBlocked(active) || pending || v.run.active(),
					},
					OnPress: func() {
						if p.startGeneration != nil {
							p.startGeneration(v, nil)
						}
					},
				}},
			})
		},
	})
}

type setupStage int

const (
	stepChoose setupStage = iota
	stepInstall
	stepLoadModels
	stepSignIn
	stepGenerate
)

func setupNextStep(setUp, installed, loggedIn, modelsLoaded bool) setupStage {
	switch {
	case !setUp:
		return stepChoose
	case !installed:
		return stepInstall
	case !loggedIn:
		return stepSignIn
	case !modelsLoaded:
		return stepLoadModels
	default:
		return stepGenerate
	}
}

func setupStatus(done bool, stage, next setupStage) string {
	switch {
	case done:
		return "Done"
	case stage == next:
		return "Next"
	default:
		return ""
	}
}

func setupTone(done bool) portrait.Tone {
	if done {
		return portrait.Tones.Success
	}
	return portrait.Tones.Neutral
}

func setupPrimary(primary bool) portrait.Look {
	if primary {
		return portrait.ActionPrimary
	}
	return portrait.ActionSecondary
}

func chooseBackendDetail(id string, setUp bool) string {
	if setUp {
		return ""
	}
	if id == genui.BackendCustom {
		return "Set the command your ACP agent runs in Advanced below."
	}
	return "No GenUI backend is set up."
}

func installDetail(state *backendStatus, info genui.Backend) string {
	if backendInstalled(state.probe.Status) {
		return ""
	}
	if state.probe.Detail != "" {
		return state.probe.Detail
	}
	if state.probe.Hint != "" {
		return state.probe.Hint
	}
	return info.InstallHint
}

func (p *panel) chooseBackendActions(setUp, pending bool, check *portrait.AsyncOperation) []portrait.SetupAction {
	if setUp {
		return nil
	}
	return []portrait.SetupAction{{
		Key: "genui-setup-check", Title: "Check again", Label: "Check again",
		Spec:         portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: pending},
		PendingTitle: "Checking…",
		State:        check,
		OnPress:      p.checkSetupReadiness,
	}}
}

func (p *panel) installActions(c *ui.Context, id string, info genui.Backend, installed bool, next setupStage, pending bool, check *portrait.AsyncOperation) []portrait.SetupAction {
	actions := make([]portrait.SetupAction, 0, 2)
	if url := setupGuideURL(id); url != "" {
		address := url
		actions = append(actions, portrait.SetupAction{
			Key: "genui-open-guide", Title: "Open guide", Label: "Open " + info.Name + " guide",
			Spec:    portrait.ButtonSpec{Look: portrait.ActionSecondary},
			OnPress: func() { c.OpenURL(address) },
		})
	}
	look := portrait.ActionPrimary
	if next != stepInstall || installed {
		look = portrait.ActionSecondary
	}
	actions = append(actions, portrait.SetupAction{
		Key: "genui-setup-check", Title: "Check again", Label: "Check again",
		Spec:         portrait.ButtonSpec{Look: look, Disabled: pending},
		PendingTitle: "Checking…",
		State:        check,
		OnPress:      p.checkSetupReadiness,
	})
	return actions
}

func (p *panel) drawDiagnosis(c *ui.Context, id string, state *backendStatus, info genui.Backend) {
	if len(state.searchedDirs) > 0 && !backendInstalled(state.probe.Status) {
		portrait.Caption(c, "Searched: "+strings.Join(state.searchedDirs, ", ")).Wrap()
	}
	portrait.OutputBlock(c, info.Name+" self-check", setupSelfCheck(id, p.settings.GenUI.For(id)))
}

func (p *panel) signInStep(c *ui.Context, id string, info genui.Backend, loggedIn, confirmed bool, next setupStage, pending bool) portrait.SetupStep {
	if loggedIn {
		return portrait.SetupStep{Status: setupStatus(confirmed, stepSignIn, next), Tone: setupTone(confirmed), Title: "Sign in if needed"}
	}
	if id == genui.BackendPi {
		if p.setupProvider == "" {
			p.setupProvider = p.settings.GenUI.For(id).Provider
		}
		provider := strings.TrimSpace(p.setupProvider)
		command := strings.Join(append(append([]string{info.LoginCommand}, info.LoginArgs...), providerOr(provider)), " ")
		return portrait.SetupStep{
			Status:  "Needs sign-in",
			Tone:    portrait.Tones.Warning,
			Title:   "Sign in to " + info.Name,
			Detail:  "Run `" + command + "` in Terminal, then choose Load models again.",
			Actions: p.piSignInActions(c, id, command, provider, next, pending),
			Slot: func() {
				field := portrait.TextField(c.Key("genui-pi-provider"), &p.setupProvider, portrait.FieldSpec{Label: "Pi provider", Placeholder: "provider", Size: portrait.Form.FieldCompact})
				field.Frame().MaxWidth(portrait.Form.ListMax)
			},
		}
	}
	step := portrait.SetupStep{
		Status: "Needs sign-in",
		Tone:   portrait.Tones.Warning,
		Title:  "Sign in to " + info.Name,
		Detail: loginHint(info),
	}
	if info.LoginCommand != "" {
		step.Actions = []portrait.SetupAction{{
			Key: "genui-setup-sign-in", Title: "Sign in in Terminal", Label: "Sign in in Terminal",
			Spec:    portrait.ButtonSpec{Look: setupPrimary(next == stepSignIn), Disabled: pending},
			OnPress: func() { p.signInInTerminal(id) },
		}}
	}
	return step
}

func (p *panel) piSignInActions(c *ui.Context, id, command, provider string, next setupStage, pending bool) []portrait.SetupAction {
	return []portrait.SetupAction{
		{
			Key: "genui-setup-sign-in", Title: "Sign in in Terminal", Label: "Sign in in Terminal",
			Spec: portrait.ButtonSpec{Look: setupPrimary(next == stepSignIn), Disabled: pending || provider == ""},
			OnPress: func() {
				p.saveBackend(id, workspace.GenUIBackendPatch{Provider: &provider})
				if p.settingsMessage == "" {
					p.signInInTerminal(id)
				}
			},
		},
		{
			Key: "genui-setup-copy-sign-in", Title: "Copy", Label: "Copy Pi sign-in command",
			Spec:    portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, Leading: portrait.IconCopy},
			OnPress: func() { c.WriteClipboard(command) },
		},
	}
}

func providerOr(provider string) string {
	if provider == "" {
		return "<provider>"
	}
	return provider
}

func setupSelfCheck(id string, backend workspace.GenUIBackend) string {
	command := strings.TrimSpace(backend.Command)
	if command == "" {
		if info, ok := genui.BackendByID(id); ok {
			command = info.Command
		}
	}
	if command == "" {
		command = "your-acp-agent"
	}
	checks := []string{command + " --version"}
	if id == genui.BackendCodex {
		checks = append(checks, genui.CodexCommand()+" --version")
	}
	return strings.Join(checks, " && ")
}

func setupGuideURL(id string) string {
	switch id {
	case genui.BackendCodex:
		return "https://github.com/openai/codex"
	case genui.BackendPi:
		return "https://github.com/badlogic/pi-mono/tree/main/packages/coding-agent"
	case genui.BackendAntigravity:
		return "https://antigravity.google/"
	default:
		return "https://agentclientprotocol.com/"
	}
}

func (p *panel) setupNow() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

func (p *panel) checkSetupReadiness() {
	started, _ := p.settings.GenUI.Active()
	result := p.setupChecks.operation(started)
	check := p.checkReadiness
	if check == nil {
		result.Finish("", usererror.New("Readiness checks are unavailable."), p.setupNow())
		return
	}
	settings, reload := p.settings, p.reloadSettings
	go func() {
		if reload != nil {
			settings = reload()
		}
		results := make(map[string]lightReadiness, len(genui.Backends))
		for _, backend := range genui.OrderedBackends() {
			found, configured := check(backend.ID)
			results[backend.ID] = lightReadiness{result: found, configured: configured}
		}
		p.after(func() {
			unchanged := false
			if active, _ := p.settings.GenUI.Active(); active == started {
				unchanged = true
				p.settings = settings
			}
			p.applyLightReadiness(results)
			active, _ := p.settings.GenUI.Active()
			if unchanged && active != started {
				result.Reset()
				result = p.setupChecks.operation(active)
			}
			if active == "" || p.status(active).probe.Status == genui.AgentMissing {
				result.Finish("", usererror.New("No installed GenUI backend was found."), p.setupNow())
				return
			}
			result.Finish("Installation found", nil, p.setupNow())
		})
	}()
}

func (p *panel) loadSetupModels(id string) {
	load := p.setupLoads.operation(id)
	p.testConnectionDone(id, true, func(err error) {
		result := "Models loaded"
		if p.status(id).probe.Status == genui.AgentLoginRequired {
			result = "Sign in required"
		}
		load.Finish(result, err, p.setupNow())
	})
}
