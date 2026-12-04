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
	if status == statusConnecting || reconnecting {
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
		p.state.status = statusOffline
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
		p.loadSettings(p.state.root)
	}
	p.reconnect()
}

func (p *panel) setupCard(c *ui.Context, compact bool) {
	state := p.readiness.State
	if !feynmanDependencyReadiness(state).setup {
		return
	}
	key := "feynman-cli-setup"
	label := "Feynman CLI setup"
	title := "Feynman CLI is not installed"
	switch state {
	case readiness.NeedsLogin:
		key = "feynman-models-setup"
		label = "Feynman models setup"
		title = "No models available"
	case readiness.Outdated:
		title = "Feynman CLI is outdated"
	case readiness.Broken:
		title = "Feynman CLI cannot run"
	}
	if compact {
		key += "-compact"
	}
	card := portrait.RaisedCard(c.Key(key)).Role(ui.RoleGroup).Label(label).FillWidth().Gap(portrait.Form.Gap).Padding(portrait.Form.PadX).Radius(portrait.Radii.L)
	card.Children(func() {
		text(c, portrait.Type.UI, title).FontWeight(600).TextColor(portrait.Colors.Ink).Wrap()
		if !compact {
			text(c, portrait.Type.Meta, p.readiness.Detail).TextColor(portrait.Colors.Ink2).Wrap()
			if len(p.readiness.SearchedDirs) > 0 {
				text(c, portrait.Type.Meta, "Searched: "+strings.Join(p.readiness.SearchedDirs, ", ")).TextColor(portrait.Colors.Ink2).Wrap()
			}
			ui.Row(c).Wrap().Gap(portrait.Form.Gap).Children(func() {
				if state == readiness.NeedsLogin {
					if portrait.ButtonWith(c.Key("research-control-Run Setup in Terminal"), "Run Setup in Terminal", "Launch the Feynman setup wizard in Terminal", portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: p.state.cliBusy}).Clicked() {
						p.launchWizard("setup", "")
					}
					return
				}
				portrait.AsyncButton(c, "research-control-Check again", "Check again", "Check Feynman CLI again", portrait.AsyncButtonSpec{
					Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary},
					PendingTitle: "Checking…",
					State:        p.asyncOperation(asyncCheckReadiness),
					OnPress:      p.checkReadinessAgain,
				})
				if p.readiness.Action != nil && p.readiness.Action.URL != "" {
					address := p.readiness.Action.URL
					if portrait.ButtonWith(c.Key("feynman-install-guide"), "Installation guide", "Open the Feynman installation guide", portrait.ButtonSpec{Look: portrait.ActionSecondary}).Clicked() {
						c.OpenURL(address)
					}
				}
			})
			portrait.AsyncResult(c, "research-check-readiness-result", p.asyncOperation(asyncCheckReadiness))
			return
		}
		if draft := strings.TrimSpace(p.state.draft); draft != "" {
			text(c, portrait.Type.Meta, "Draft kept · “"+draft+"”").TextColor(portrait.Colors.Ink2).MaxLines(2).Ellipsis("…").Wrap()
		}
		if portrait.ButtonWith(c.Key("feynman-open-settings"), "Open Feynman settings", "Open Feynman settings", portrait.ButtonSpec{Look: portrait.Link, Size: portrait.Sizes.Compact}).AlignSelf(ui.Start).Clicked() {
			p.openSettings("models", c.KeyboardInput())
		}
	})
}
