package nativefeynman

import (
	"errors"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const asyncCheckReadiness = "check-readiness"

type composerGate uint8

const (
	composerAvailable composerGate = iota
	composerNeedsSetup
	composerMissingCLI
	composerConnecting
	composerReconnecting
	composerDisconnected
)

func (g composerGate) String() string {
	switch g {
	case composerAvailable:
		return "available"
	case composerNeedsSetup:
		return "needs-setup"
	case composerMissingCLI:
		return "missing-cli"
	case composerConnecting:
		return "connecting"
	case composerReconnecting:
		return "reconnecting"
	case composerDisconnected:
		return "disconnected"
	default:
		return "unknown"
	}
}

type composerReadiness struct {
	gate   composerGate
	reason string
}

func (r composerReadiness) needsSetup() bool {
	return r.gate == composerNeedsSetup || r.gate == composerMissingCLI
}

func (r composerReadiness) missingCLI() bool {
	return r.gate == composerMissingCLI
}

func (r composerReadiness) connecting() bool {
	return r.gate == composerConnecting || r.gate == composerReconnecting
}

func (r composerReadiness) offersReconnect() bool {
	return r.gate == composerReconnecting || r.gate == composerDisconnected
}

func researchComposerReadiness(state readiness.State, status connectionStatus, reconnecting bool) composerReadiness {
	switch state {
	case readiness.NotInstalled:
		return composerReadiness{gate: composerMissingCLI, reason: "Feynman CLI is not installed."}
	case readiness.NeedsLogin:
		return composerReadiness{gate: composerNeedsSetup, reason: "No models available."}
	case readiness.Outdated:
		return composerReadiness{gate: composerNeedsSetup, reason: "Feynman CLI is outdated."}
	case readiness.Broken:
		return composerReadiness{gate: composerNeedsSetup, reason: "Feynman CLI cannot run."}
	}
	if status.connecting() || reconnecting {
		if reconnecting {
			return composerReadiness{gate: composerReconnecting, reason: "Feynman is connecting."}
		}
		return composerReadiness{gate: composerConnecting, reason: "Feynman is connecting."}
	}
	if status != statusReady && status != statusWorking {
		return composerReadiness{gate: composerDisconnected, reason: "Feynman isn't connected."}
	}
	return composerReadiness{}
}

func feynmanDependencyReadiness(state readiness.State) composerReadiness {
	return researchComposerReadiness(state, statusReady, false)
}

func researchStatusLook(state readiness.State, status connectionStatus, tok *portrait.Tokens) (string, portrait.Tone) {
	switch status {
	case statusQueued:
		return string(statusConnecting), tok.Tones.Warning
	case statusConnecting, statusWorking:
		return string(status), tok.Tones.Warning
	}
	switch state {
	case readiness.Ready:
		return string(status), statusTone(tok, status)
	case readiness.NotInstalled:
		return "not installed", tok.Tones.Danger
	case readiness.NeedsLogin:
		return "needs sign-in", tok.Tones.Warning
	case readiness.Outdated:
		return "outdated", tok.Tones.Danger
	case readiness.Broken:
		return "broken", tok.Tones.Danger
	case readiness.Unverified:
		return "unverified", tok.Tones.Neutral
	case readiness.Checking:
		return "checking", tok.Tones.Neutral
	default:
		return "not checked", tok.Tones.Neutral
	}
}

func (p *panel) composerReadiness() composerReadiness {
	return researchComposerReadiness(p.readiness.State, p.state.status, p.asyncOperation(asyncReconnect).Running())
}

func (p *panel) composerReadinessReactive() composerReadiness {
	r := p.readinessSignal().Get()
	status := p.state.statusSignal().Get()
	_ = p.state.asyncRevSignal().Get()
	return researchComposerReadiness(r.State, status, p.asyncOperation(asyncReconnect).Running())
}

func (p *panel) pluginReadiness() (readiness.Readiness, bool) {
	return p.readiness, true
}

func (p *panel) setReadiness(r readiness.Readiness) {
	p.readiness = r
	if p.readinessSig != nil {
		p.readinessSig.Set(r)
	}
}

func (p *panel) refreshReadiness() readiness.Readiness {
	check := p.readinessFn
	if check == nil {
		check = feynman.CheckReadiness
	}
	next := check()
	if next.State != readiness.NotInstalled {
		if connection := p.connectionReadiness(); connection.State != "" {
			next.State = connection.State
			next.Detail = connection.Detail
			next.Action = connection.Action
		}
	}
	p.setReadiness(next)
	if feynmanDependencyReadiness(p.readiness.State).missingCLI() && p.state != nil {
		p.disconnect()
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

func (p *panel) setupCard(compact bool) {
	c := ui.Current()
	readinessSig := p.readinessSignal()
	ui.Dynamic(func() {
		r := readinessSig.Get()
		state := r.State
		if !feynmanDependencyReadiness(state).needsSetup() {
			return
		}
		tok := portrait.TokensOf(c)
		key, label, title := feynmanSetupLook(state)
		if compact {
			key += "-compact"
		}
		if compact {
			draftSig := p.state.draftSignal()
			card := portrait.RaisedCard().Key(key).Role(ui.RoleGroup).Label(label).Style(
				s.Width(s.Fill),
				s.Gap(portrait.Form.Gap),
				s.Padding(portrait.Form.PadX),
				s.Radius(portrait.Radii.L),
			)
			card.Children(func() {
				text(portrait.Type.UI, title).Style(s.FontWeight(600), s.TextColor(s.Palette.Text), s.Wrap(true))
				ui.Show(func() bool { return strings.TrimSpace(draftSig.Get()) != "" }, func() {
					ui.Text(func() string {
						return "Draft kept · “" + strings.TrimSpace(draftSig.Get()) + "”"
					}).Style(
						portrait.Type.Meta.Attr(),
						portrait.ColorStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Ink2 }),
						s.MaxLines(2),
						s.Ellipsis("…"),
						s.Wrap(true),
					)
				})
				portrait.ButtonWith("Open Feynman settings", "Open Feynman settings", portrait.ButtonSpec{
					Look: portrait.Link, Size: portrait.Sizes.Compact,
				}).Key("feynman-open-settings").Style(s.AlignSelf(s.Start)).OnClick(func() {
					p.openSettings("models", c.KeyboardInput())
				})
			})
			return
		}
		if p.state != nil {
			_ = p.state.cliRevSignal().Get()
		}
		portrait.SetupCard(key, portrait.SetupCardSpec{
			Title: title,
			Label: label,
			Build: func(setup *portrait.Setup) {
				step := portrait.SetupStep{
					Status:  feynmanSetupStatus(state),
					Tone:    feynmanSetupTone(tok, state),
					Title:   feynmanSetupStep(state),
					Detail:  p.setupDetail(state),
					Actions: p.setupActions(state),
					Result:  p.asyncOperation(asyncCheckReadiness),
				}
				if state == readiness.NotInstalled && len(r.SearchedDirs) > 0 {
					step.Diagnosis = "Searched folders"
					dirs := r.SearchedDirs
					step.Details = func() {
						portrait.Caption("Searched: " + strings.Join(dirs, ", ")).Style(s.Wrap(true))
					}
				}
				setup.Step(step)
			},
		})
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

func feynmanSetupTone(tok *portrait.Tokens, state readiness.State) portrait.Tone {
	if state == readiness.NeedsLogin {
		return tok.Tones.Warning
	}
	return tok.Tones.Danger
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

func (p *panel) setupActions(state readiness.State) []portrait.SetupAction {
	c := ui.Current()
	if state == readiness.NeedsLogin {
		busy := p.state != nil && p.state.cliBusy
		return []portrait.SetupAction{{
			Key: "research-control-Run Setup in Terminal", Title: "Run Setup in Terminal", Label: "Launch the Feynman setup wizard in Terminal",
			Spec:    portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: busy},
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
