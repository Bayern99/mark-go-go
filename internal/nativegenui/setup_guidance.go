package nativegenui

import (
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/usererror"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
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
		operation = portrait.NewAsyncOperation()
		(*operations)[id] = operation
	}
	return operation
}

func (operations backendOperations) reset() {
	for _, operation := range operations {
		operation.Reset()
	}
}

func (p *panel) drawSetupHead(_ nativeui.SettingsQuery) {
	c := ui.Current()
	p.bindPending(c)
	rev := p.revision()
	documentBusy := ui.NewMemoFunc(func() bool {
		_ = rev.Get()
		if p.currentDocument == nil {
			return false
		}
		v, d, ok := p.currentDocument()
		if !ok || v == nil {
			return false
		}
		_ = v.revision().Get()
		return v.busy(d)
	}, func(a, b bool) bool { return a == b })
	ui.Dynamic(func() {
		_ = rev.Get()
		_ = documentBusy.Get()
		tok := portrait.TokensOf(c)
		if p.setupRequired() {
			p.setupStarted = true
		}
		if p.setupCardShown() {
			p.drawSetupCard(tok)
		}
	})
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

func (p *panel) drawSetupCard(tok *portrait.Tokens) ui.Element {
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
	var d workspace.DocumentInfo
	hasDocument := false
	if p.currentDocument != nil {
		v, d, hasDocument = p.currentDocument()
		hasDocument = hasDocument && v != nil
	}
	next := setupNextStep(setUp, installed, loggedIn, modelsLoaded)
	var chooseResult *portrait.AsyncOperation
	if !setUp {
		chooseResult = check
	}
	return portrait.SetupCard("genui-setup", portrait.SetupCardSpec{
		Title: "Set up GenUI",
		Label: "GenUI setup",
		Trailing: func() {
			portrait.QuietIconButton(portrait.IconX, "Dismiss GenUI setup").OnClick(func() {
				p.setupDismissed = true
				p.bump()
			})
		},
		Build: func(setup *portrait.Setup) {
			setup.Step(portrait.SetupStep{
				Status:  setupStatus(setUp, stepChoose, next),
				Tone:    setupTone(tok, setUp),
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
				Tone:      setupTone(tok, installed),
				Title:     "Install " + info.Name,
				Detail:    installDetail(state, info),
				Actions:   p.installActions(active, info, installed, next, pending, check),
				Result:    check,
				Diagnosis: "Searched folders and the self-check",
				Details:   func() { p.drawDiagnosis(active, state, info) },
			})
			setup.Step(portrait.SetupStep{
				Status: setupStatus(modelsLoaded, stepLoadModels, next),
				Tone:   setupTone(tok, modelsLoaded),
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
			p.drawSignInStep(tok, setup, active, info, loggedIn, installed && modelsLoaded, next, pending)
			setup.Step(portrait.SetupStep{
				Status: setupStatus(documentHasView(v), stepGenerate, next),
				Tone:   setupTone(tok, documentHasView(v)),
				Title:  "Generate reading view",
				Detail: "The reading view is saved beside the document; the Markdown stays the source.",
				Actions: []portrait.SetupAction{{
					Key: "genui-setup-generate", Title: "Generate reading view", Label: "Generate reading view",
					Spec: portrait.ButtonSpec{
						Look:     setupPrimary(next == stepGenerate),
						Disabled: !hasDocument || p.backendBlocked(active) || pending || v.busy(d),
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

func setupTone(tok *portrait.Tokens, done bool) portrait.Tone {
	if done {
		return tok.Tones.Success
	}
	return tok.Tones.Neutral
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

func (p *panel) installActions(id string, info genui.Backend, installed bool, next setupStage, pending bool, check *portrait.AsyncOperation) []portrait.SetupAction {
	c := ui.Current()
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

func (p *panel) drawDiagnosis(id string, state *backendStatus, info genui.Backend) {
	if len(state.searchedDirs) > 0 && !backendInstalled(state.probe.Status) {
		portrait.Caption("Searched: " + strings.Join(state.searchedDirs, ", ")).Style(s.Wrap(true))
	}
	portrait.OutputBlock(info.Name+" self-check", setupSelfCheck(id, p.settings.GenUI.For(id)))
}

func (p *panel) drawSignInStep(tok *portrait.Tokens, setup *portrait.Setup, id string, info genui.Backend, loggedIn, confirmed bool, next setupStage, pending bool) {
	c := ui.Current()
	if loggedIn {
		setup.Step(portrait.SetupStep{Status: setupStatus(confirmed, stepSignIn, next), Tone: setupTone(tok, confirmed), Title: "Sign in if needed"})
		return
	}
	if id == genui.BackendPi {
		if p.setupProvider == "" {
			p.setupProvider = p.settings.GenUI.For(id).Provider
		}
		if p.setupProviderSig == nil {
			p.setupProviderSig = ui.NewSignal(p.setupProvider)
		}
		providerSig := p.setupProviderSig
		piCommand := func(raw string) string {
			provider := strings.TrimSpace(raw)
			return strings.Join(append(append([]string{info.LoginCommand}, info.LoginArgs...), providerOr(provider)), " ")
		}
		step := setup.Step(portrait.SetupStep{
			Status: "Needs sign-in",
			Tone:   tok.Tones.Warning,
			Title:  "Sign in to " + info.Name,
			Slot: func() {
				signInBtn := portrait.ButtonWith("Sign in in Terminal", "Sign in in Terminal", portrait.ButtonSpec{
					Look: setupPrimary(next == stepSignIn),
				}).Key("genui-setup-sign-in").Disabled(func() bool {
					return pending || strings.TrimSpace(providerSig.Get()) == ""
				})
				signInBtn.OnClick(func() {
					provider := strings.TrimSpace(providerSig.Peek())
					if pending || provider == "" {
						return
					}
					p.saveBackend(id, workspace.GenUIBackendPatch{Provider: &provider})
					if p.settingsMessage == "" {
						p.signInInTerminal(id)
					}
				})
				copyBtn := portrait.ButtonWith("Copy", "Copy Pi sign-in command", portrait.ButtonSpec{
					Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, Leading: portrait.IconCopy,
				}).Key("genui-setup-copy-sign-in")
				copyBtn.OnClick(func() {
					c.WriteClipboard(piCommand(providerSig.Peek()))
				})
				field := portrait.TextField(providerSig, portrait.FieldSpec{Label: "Pi provider", Placeholder: "provider", Size: portrait.Form.FieldCompact})
				field.Frame().Key("genui-pi-provider").Style(s.MaxWidth(portrait.Form.ListMax))
				field.Input().OnChange(func() {
					p.setupProvider = providerSig.Peek()
				})
			},
		})
		step.Children(func() {
			ui.Text(func() string {
				return "Run `" + piCommand(providerSig.Get()) + "` in Terminal, then choose Load models again."
			}).Style(
				portrait.Type.Meta.Attr(),
				portrait.ColorStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Ink2 }),
				s.MaxWidth(portrait.Settings.DescriptionMax), s.MaxLines(2), s.Ellipsis("…"),
			)
		})
		return
	}
	step := portrait.SetupStep{
		Status: "Needs sign-in",
		Tone:   tok.Tones.Warning,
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
	setup.Step(step)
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
		p.bump()
		return
	}
	p.bump()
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
				p.bump()
				return
			}
			result.Finish("Installation found", nil, p.setupNow())
			p.bump()
		})
	}()
}

func (p *panel) loadSetupModels(id string) {
	load := p.setupLoads.operation(id)
	p.bump()
	p.testConnectionDone(id, true, func(err error) {
		result := "Models loaded"
		if p.status(id).probe.Status == genui.AgentLoginRequired {
			result = "Sign in required"
		}
		load.Finish(result, err, p.setupNow())
		p.bump()
	})
}
