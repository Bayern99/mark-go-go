package nativefeynman

import (
	"errors"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/egoist/mygo/ui"
)

const asyncCheckReadiness = "check-readiness"

type composerReadiness struct {
	setup      bool
	missingCLI bool
	connecting bool
	reconnect  bool
	reason     string
}

func researchComposerReadiness(state readiness.State, status connectionStatus, reconnecting bool) composerReadiness {
	switch state {
	case readiness.NotInstalled:
		return composerReadiness{setup: true, missingCLI: true, reason: "Feynman CLI is not installed."}
	case readiness.NeedsLogin:
		return composerReadiness{setup: true, reason: "No models available."}
	case readiness.Outdated:
		return composerReadiness{setup: true, reason: "Feynman CLI is outdated."}
	case readiness.Broken:
		return composerReadiness{setup: true, reason: "Feynman CLI cannot run."}
	}
	if status.connecting() || reconnecting {
		return composerReadiness{connecting: true, reconnect: reconnecting, reason: "Feynman is connecting."}
	}
	if status != statusReady && status != statusWorking {
		return composerReadiness{reconnect: true, reason: "Feynman isn't connected."}
	}
	return composerReadiness{}
}

func feynmanDependencyReadiness(state readiness.State) composerReadiness {
	return researchComposerReadiness(state, statusReady, false)
}

func researchStatusLook(state readiness.State, status connectionStatus) (string, portrait.Tone) {
	switch status {
	case statusQueued:
		return string(statusConnecting), portrait.Tones.Warning
	case statusConnecting, statusWorking:
		return string(status), portrait.Tones.Warning
	}
	switch state {
	case readiness.Ready:
		return string(status), statusTone(status)
	case readiness.NotInstalled:
		return "not installed", portrait.Tones.Danger
	case readiness.NeedsLogin:
		return "needs sign-in", portrait.Tones.Warning
	case readiness.Outdated:
		return "outdated", portrait.Tones.Danger
	case readiness.Broken:
		return "broken", portrait.Tones.Danger
	case readiness.Unverified:
		return "unverified", portrait.Tones.Neutral
	case readiness.Checking:
		return "checking", portrait.Tones.Neutral
	default:
		return "not checked", portrait.Tones.Neutral
	}
}

func (p *panel) statusLook() (string, portrait.Tone) {
	status := p.state.status
	if status == "" {
		status = statusOffline
	}
	return researchStatusLook(p.readiness.State, status)
}

func (p *panel) composerReadiness() composerReadiness {
	return researchComposerReadiness(p.readiness.State, p.state.status, p.asyncOperation(asyncReconnect).Running())
}

func (p *panel) pluginReadiness() (readiness.Readiness, bool) {
	return p.readiness, true
}

func (p *panel) refreshReadiness() readiness.Readiness {
	check := p.readinessFn
	if check == nil {
		check = feynman.CheckReadiness
	}
	p.readiness = check()
	if p.readiness.State != readiness.NotInstalled {
		if connection := p.connectionReadiness(); connection.State != "" {
			p.readiness.State = connection.State
			p.readiness.Detail = connection.Detail
			p.readiness.Action = connection.Action
		}
	}
	if feynmanDependencyReadiness(p.readiness.State).missingCLI && p.state != nil {
		p.disconnect()
	}
	if p.window != nil && p.window.Native() != nil {
		p.window.Native().Invalidate()
	}
	return p.readiness
}

func (p *panel) connectionReadiness() readiness.Readiness {
	if p.sessionReadinessFn != nil {
		return p.sessionReadinessFn()
	}
	if p.host == nil || p.state == nil || p.state.root == "" {
		return readiness.Readiness{}
	}
	return p.host.SessionReadiness(p.state.root)
}

func (p *panel) windowFocused() {
	p.refreshReadiness()
}

func (p *panel) checkReadinessAgain() {
	result := p.refreshReadiness()
	if result.State == readiness.NotInstalled {
		p.finishAsync(asyncCheckReadiness, "", errors.New(result.Detail))
		return
	}
	p.finishAsync(asyncCheckReadiness, "Feynman CLI found", nil)
	if p.state == nil || p.state.root == "" || p.window == nil || !p.window.PluginEnabled("feynman") {
		return
	}
	if p.host != nil && !p.state.cliBusy {
		p.settingsRoot = p.state.root
		p.invalidateSettingsCache()
		p.loadSettings(p.state.root)
	}
	p.reconnect()
}

func (p *panel) setupCard(c *ui.Context, compact bool) {
	state := p.readiness.State
	if !feynmanDependencyReadiness(state).setup {
		return
	}
	key, label, title := feynmanSetupLook(state)
	if compact {
		key += "-compact"
	}
	if compact {
		card := portrait.RaisedCard(c.Key(key)).Role(ui.RoleGroup).Label(label).FillWidth().Gap(portrait.Form.Gap).Padding(portrait.Form.PadX).Radius(portrait.Radii.L)
		card.Children(func() {
			text(c, portrait.Type.UI, title).FontWeight(600).TextColor(portrait.Colors.Ink).Wrap()
			if draft := strings.TrimSpace(p.state.draft); draft != "" {
				text(c, portrait.Type.Meta, "Draft kept · “"+draft+"”").TextColor(portrait.Colors.Ink2).MaxLines(2).Ellipsis("…").Wrap()
			}
			if portrait.ButtonWith(c.Key("feynman-open-settings"), "Open Feynman settings", "Open Feynman settings", portrait.ButtonSpec{Look: portrait.Link, Size: portrait.Sizes.Compact}).AlignSelf(ui.Start).Clicked() {
				p.openSettings("models", c.KeyboardInput())
			}
		})
		return
	}
	portrait.SetupCard(c, key, portrait.SetupCardSpec{
		Title: title,
		Label: label,
		Build: func(setup *portrait.Setup) {
			step := portrait.SetupStep{
				Status:  feynmanSetupStatus(state),
				Tone:    feynmanSetupTone(state),
				Title:   feynmanSetupStep(state),
				Detail:  p.setupDetail(state),
				Actions: p.setupActions(c, state),
				Result:  p.asyncOperation(asyncCheckReadiness),
			}
			if state == readiness.NotInstalled && len(p.readiness.SearchedDirs) > 0 {
				step.Diagnosis = "Searched folders"
				step.Details = func() {
					portrait.Caption(c, "Searched: "+strings.Join(p.readiness.SearchedDirs, ", ")).Wrap()
				}
			}
			setup.Step(step)
		},
	})
}

func feynmanSetupLook(state readiness.State) (key, label, title string) {
	key, label, title = "feynman-cli-setup", "Feynman CLI setup", "Feynman CLI is not installed"
	switch state {
	case readiness.NeedsLogin:
		key, label, title = "feynman-models-setup", "Feynman models setup", "No models available"
	case readiness.Outdated:
		title = "Feynman CLI is outdated"
	case readiness.Broken:
		title = "Feynman CLI cannot run"
	}
	return key, label, title
}

func feynmanSetupStatus(state readiness.State) string {
	switch state {
	case readiness.NeedsLogin:
		return "Needs sign-in"
	case readiness.Outdated:
		return "Outdated"
	case readiness.Broken:
		return "Broken"
	default:
		return "Not installed"
	}
}

func feynmanSetupTone(state readiness.State) portrait.Tone {
	if state == readiness.NeedsLogin {
		return portrait.Tones.Warning
	}
	return portrait.Tones.Danger
}

func feynmanSetupStep(state readiness.State) string {
	if state == readiness.NeedsLogin {
		return "Sign in to Feynman"
	}
	return "Install the Feynman CLI"
}

func (p *panel) setupDetail(state readiness.State) string {
	if state == readiness.NeedsLogin {
		return p.readiness.Detail
	}
	switch state {
	case readiness.Outdated:
		return "Update the Feynman CLI, then choose Check again."
	case readiness.Broken:
		return "Fix the Feynman CLI installation, then choose Check again."
	default:
		return "Install the Feynman CLI, then choose Check again."
	}
}

func (p *panel) setupActions(c *ui.Context, state readiness.State) []portrait.SetupAction {
	if state == readiness.NeedsLogin {
		return []portrait.SetupAction{{
			Key: "research-control-Run Setup in Terminal", Title: "Run Setup in Terminal", Label: "Launch the Feynman setup wizard in Terminal",
			Spec:    portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: p.state.cliBusy},
			OnPress: func() { p.launchWizard("setup", "") },
		}}
	}
	actions := []portrait.SetupAction{{
		Key: "research-control-Check again", Title: "Check again", Label: "Check Feynman CLI again",
		Spec:         portrait.ButtonSpec{Look: portrait.ActionPrimary},
		PendingTitle: "Checking…",
		State:        p.asyncOperation(asyncCheckReadiness),
		OnPress:      p.checkReadinessAgain,
	}}
	if p.readiness.Action != nil && p.readiness.Action.URL != "" {
		address := p.readiness.Action.URL
		actions = append(actions, portrait.SetupAction{
			Key: "feynman-install-guide", Title: "Installation guide", Label: "Open the Feynman installation guide",
			Spec:    portrait.ButtonSpec{Look: portrait.ActionSecondary},
			OnPress: func() { c.OpenURL(address) },
		})
	}
	return actions
}
