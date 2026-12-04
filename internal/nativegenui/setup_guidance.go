package nativegenui

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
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
	if p.setupRequired() {
		p.setupStarted = true
	}
	if !p.setupDismissed && (p.setupRequired() || p.setupStarted && !p.currentDocumentHasView()) {
		p.drawSetupCard(c, false)
	}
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

func (p *panel) drawSetupCard(c *ui.Context, compact bool) ui.Element {
	key := "genui-setup"
	if compact {
		key += "-compact"
	}
	card := portrait.RaisedCard(c.Key(key)).Role(ui.RoleGroup).Label("GenUI setup").FillWidth().Gap(portrait.Form.Gap).Padding(portrait.Form.PadX).Radius(portrait.Radii.L)
	card.Children(func() {
		if compact {
			portrait.Type.UI.Apply(ui.Text(c, p.setupProgress())).FontWeight(600).TextColor(portrait.Colors.Ink).Wrap()
			portrait.Type.Meta.Apply(ui.Text(c, p.setupReason())).TextColor(portrait.Colors.Ink2).Wrap()
			setup := portrait.ButtonWith(c.Key("genui-open-setup"), "Set up GenUI…", "Set up GenUI…", portrait.ButtonSpec{Look: portrait.ActionPrimary}).AlignSelf(ui.Start)
			if setup.Clicked() {
				p.setupDismissed = false
				p.openGenUISettings(c.KeyboardInput())
			}
			return
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			portrait.Type.Title.Apply(ui.Text(c, "Set up GenUI")).TextColor(portrait.Colors.Ink).Grow(1)
			if portrait.QuietIconButton(c, portrait.IconX, "Dismiss GenUI setup").Clicked() {
				p.setupDismissed = true
			}
		})
		active, _ := p.settings.GenUI.Active()
		state := p.status(active)
		check, load := p.setupChecks.operation(active), p.setupLoads.operation(active)
		p.drawBackendChoices(c, active, check.Running() || load.Running())
		if active == "" {
			portrait.AsyncButton(c, "genui-setup-check", "Check again", "Check again", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: load.Running()},
				PendingTitle: "Checking…",
				State:        check,
				OnPress:      p.checkSetupReadiness,
			}).AlignSelf(ui.Start)
			portrait.AsyncResult(c, "genui-setup-check-result", check)
			return
		}
		info, _ := genui.BackendByID(active)
		installed := p.backendSetUp(active) && backendInstalled(state.probe.Status)
		setupStep(c, "Install "+info.Name, installed)
		portrait.Type.Meta.Apply(ui.Text(c, info.InstallHint)).TextColor(portrait.Colors.Ink2).Wrap()
		if len(state.searchedDirs) > 0 && !installed {
			portrait.Type.Meta.Apply(ui.Text(c, "Searched: "+strings.Join(state.searchedDirs, ", "))).TextColor(portrait.Colors.Ink2).Wrap()
		}
		portrait.OutputBlock(c, info.Name+" self-check", setupSelfCheck(active, p.settings.GenUI.For(active)))
		if url := setupGuideURL(active); url != "" {
			if portrait.ButtonWith(c.Key("genui-open-guide"), "Open guide", "Open "+info.Name+" guide", portrait.ButtonSpec{Look: portrait.ActionSecondary}).AlignSelf(ui.Start).Clicked() {
				c.OpenURL(url)
			}
		}
		ui.Row(c).Wrap().Gap(portrait.Form.Gap).Children(func() {
			portrait.AsyncButton(c, "genui-setup-check", "Check again", "Check again", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: load.Running() || state.busy},
				PendingTitle: "Checking…",
				State:        check,
				OnPress:      p.checkSetupReadiness,
			})
			loadLook := portrait.ActionPrimary
			if len(state.catalog.Models) > 0 {
				loadLook = portrait.ActionSecondary
			}
			portrait.AsyncButton(c, "genui-setup-load", "Load models", "Load models", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: loadLook, Disabled: !installed || check.Running() || state.busy},
				PendingTitle: "Loading models…",
				State:        load,
				OnPress:      func() { p.loadSetupModels(active) },
			})
		})
		portrait.AsyncResult(c, "genui-setup-check-result", check)
		setupStep(c, "Load models", len(state.catalog.Models) > 0)
		portrait.Type.Meta.Apply(ui.Text(c, setupLoadNote)).TextColor(portrait.Colors.Ink2).Wrap()
		portrait.AsyncResult(c, "genui-setup-load-result", load)
		if state.probe.Status == genui.AgentLoginRequired {
			setupStep(c, "Sign in to "+info.Name, false)
			portrait.Type.Meta.Apply(ui.Text(c, loginHint(info))).TextColor(portrait.Colors.Ink2).Wrap()
			if active == genui.BackendPi {
				if p.setupProvider == "" {
					p.setupProvider = p.settings.GenUI.For(active).Provider
				}
				field := portrait.TextField(c.Key("genui-pi-provider"), &p.setupProvider, portrait.FieldSpec{Label: "Pi provider", Placeholder: "provider"})
				field.Frame().MaxWidth(portrait.Form.ListMax)
				provider := strings.TrimSpace(p.setupProvider)
				commandProvider := provider
				if commandProvider == "" {
					commandProvider = "<provider>"
				}
				portrait.OutputBlock(c, "Pi sign-in command", strings.Join(append(append([]string{info.LoginCommand}, info.LoginArgs...), commandProvider), " "))
				signIn := portrait.ButtonWith(c.Key("genui-setup-sign-in"), "Sign in in Terminal", "Sign in in Terminal", portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: provider == ""}).AlignSelf(ui.Start)
				if signIn.Clicked() {
					p.saveBackend(active, workspace.GenUIBackendPatch{Provider: &provider})
					if p.settingsMessage == "" {
						p.signInInTerminal(active)
					}
				}
			} else if info.LoginCommand != "" {
				if portrait.ButtonWith(c.Key("genui-setup-sign-in"), "Sign in in Terminal", "Sign in in Terminal", portrait.ButtonSpec{Look: portrait.ActionSecondary}).AlignSelf(ui.Start).Clicked() {
					p.signInInTerminal(active)
				}
			}
		} else {
			setupStep(c, "Sign in if needed", state.probe.Status == genui.AgentReady)
		}
		var v *documentView
		hasDocument := false
		if p.currentDocument != nil {
			v, _, hasDocument = p.currentDocument()
			hasDocument = hasDocument && v != nil
		}
		setupStep(c, "Generate reading view", documentHasView(v))
		generateLook := portrait.ActionSecondary
		if len(state.catalog.Models) > 0 {
			generateLook = portrait.ActionPrimary
		}
		generate := portrait.ButtonWith(c.Key("genui-setup-generate"), "Generate reading view", "Generate reading view", portrait.ButtonSpec{
			Look:     generateLook,
			Disabled: !hasDocument || p.backendBlocked(active) || check.Running() || load.Running() || state.busy || v.run.active(),
		}).AlignSelf(ui.Start)
		if generate.Clicked() && p.startGeneration != nil {
			p.startGeneration(v, nil)
		}
	})
	return card
}

func setupStep(c *ui.Context, title string, done bool) {
	if done {
		title = "✓ " + title
	}
	portrait.Type.UI.Apply(ui.Text(c, title)).TextColor(portrait.Colors.Ink).Wrap()
}

func (p *panel) drawBackendChoices(c *ui.Context, active string, pending bool) {
	setupStep(c, "Choose a backend", active != "" && p.backendSetUp(active))
	backends := append([]genui.Backend(nil), genui.OrderedBackends()...)
	sort.SliceStable(backends, func(i, j int) bool {
		return backendInstalled(p.status(backends[i].ID).probe.Status) && !backendInstalled(p.status(backends[j].ID).probe.Status)
	})
	for _, backend := range backends {
		detail := setupBackendDescription(backend.ID) + " · " + strings.TrimPrefix(p.backendOptionLabel(backend), backend.Name+" · ")
		row := portrait.ListRow(c.Key("genui-setup-backend-"+backend.ID), portrait.ListRowSpec{
			Title: backend.Name, Detail: detail, Label: "Choose " + backend.Name + " backend", Selected: active == backend.ID,
			Disabled: pending,
		})
		if row.Clicked() {
			p.selectBackend(backend.ID)
		}
	}
}

func setupBackendDescription(id string) string {
	switch id {
	case genui.BackendCodex:
		return "Connects over ACP; model and reasoning effort follow the options the session declares."
	case genui.BackendPi:
		return "Talks directly to pi --mode rpc with an app-supplied guard extension."
	case genui.BackendAntigravity:
		return "Connects over ACP."
	default:
		return "Uses any agent that speaks ACP over standard input and output."
	}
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

func (p *panel) setupProgress() string {
	active, _ := p.settings.GenUI.Active()
	if active == "" {
		return "Step 1 · Choose a backend"
	}
	info, _ := genui.BackendByID(active)
	state := p.status(active)
	if !p.backendSetUp(active) || state.probe.Status == genui.AgentMissing {
		return "Step 2 · Install " + info.Name
	}
	if state.probe.Status == genui.AgentLoginRequired {
		return "Step 4 · Sign in to " + info.Name
	}
	if len(state.catalog.Models) == 0 {
		return "Step 3 · Load models"
	}
	return "Step 5 · Generate your first reading view"
}

func (p *panel) setupReason() string {
	active, _ := p.settings.GenUI.Active()
	if active == "" {
		return "No GenUI backend is set up."
	}
	state := p.status(active)
	if state.probe.Detail != "" {
		return state.probe.Detail
	}
	info, _ := genui.BackendByID(active)
	if state.probe.Status == genui.AgentMissing {
		return info.InstallHint
	}
	if state.catalog.Models == nil {
		return setupLoadNote
	}
	return "The backend is ready; generate the first view from Settings."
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
		result.Finish("", errors.New("Readiness checks are unavailable."), p.setupNow())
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
			if active, _ := p.settings.GenUI.Active(); active == started {
				p.settings = settings
			}
			p.applyLightReadiness(results)
			active, _ := p.settings.GenUI.Active()
			if active == "" || p.status(active).probe.Status == genui.AgentMissing {
				result.Finish("", errors.New("No installed GenUI backend was found."), p.setupNow())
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
