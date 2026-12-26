package nativefeynman

import (
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type providerModels struct {
	name     string
	signedIn bool
	models   []feynman.CLIModelEntry
}

func (p *panel) providerGroups() []providerModels {
	s := p.state
	var groups []providerModels
	group := func(name string) *providerModels {
		for i := range groups {
			if groups[i].name == name {
				return &groups[i]
			}
		}
		groups = append(groups, providerModels{name: name})
		return &groups[len(groups)-1]
	}
	if s.cliModels != nil {
		for _, model := range s.cliModels.Models {
			g := group(model.Provider)
			g.signedIn = true
			g.models = append(g.models, model)
		}
	}
	for _, model := range s.models {
		g := group(model.Provider)
		if !slices.ContainsFunc(g.models, func(m feynman.CLIModelEntry) bool { return m.ID == model.ID }) {
			g.models = append(g.models, feynman.CLIModelEntry{ID: model.ID, Provider: model.Provider, Name: researchModelLabel(model)})
		}
	}
	return groups
}

func (p *panel) modelSettings() {
	s := p.state
	cliRev := s.cliRevSignal()
	configRev := s.configRevSignal()
	readinessSig := p.readinessSignal()
	prefsRev := p.prefsRevSignal()
	if !p.tierLoaded {
		if tier := firstNonEmpty(tierOf(s.cliModels), serviceTierOf(s.cliStatus)); tier != "" {
			p.tierValue, p.tierLoaded = tier, true
		}
	}
	tierSig := p.tierValueSignal()
	loginSig := p.loginProviderSignal()
	ui.Watch(tierSig.Get, func(v, _ string) { p.tierValue = v })
	ui.Watch(loginSig.Get, func(v, _ string) { p.loginProvider = v })

	portrait.SettingsCardGroup("Defaults", func(rows *portrait.Rows) {
		rows.Row(portrait.RowSpec{Title: "Service tier"}, func() {
			ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
				portrait.Select(tierSig, serviceTierOptions(tierSig.Peek()), portrait.SelectSpec{
					Label: "Service tier", Placeholder: "Choose a tier", Width: portrait.Form.SelectMin,
				}).Key("feynman-service-tier")
				portrait.ButtonWith("Apply", "Set the Feynman service tier", portrait.ButtonSpec{
					Look: portrait.ActionPrimary,
					DisabledFunc: func() bool {
						_ = cliRev.Get()
						tier := strings.TrimSpace(tierSig.Get())
						unchanged := tier == firstNonEmpty(tierOf(s.cliModels), serviceTierOf(s.cliStatus))
						return s.cliBusy || tier == "" || unchanged
					},
				}).OnClick(func() {
					p.modelAction("tier", strings.TrimSpace(tierSig.Peek()))
				})
			})
		})
	})

	ui.Dynamic(func() {
		_ = cliRev.Get()
		_ = configRev.Get()
		_ = prefsRev.Get()
		r := readinessSig.Get()
		groups := p.providerGroups()
		loadingModels := s.cliBusy && (s.cliModels == nil || len(s.cliModels.Models) == 0)
		if loadingModels {
			portrait.Empty(portrait.EmptySpec{Icon: portrait.IconCube, Title: "Loading models…"}).Busy(true)
		} else if s.cliModels != nil && !s.cliModels.Parsed {
			resultText("Model list", s.cliModels.Command, s.cliModels.RawOutput, s.cliModels.Error)
		} else if len(groups) == 0 && !feynmanDependencyReadiness(r.State).needsSetup() {
			settingsSection("Models", "No models yet", "Sign in to a provider in Terminal.", func() {})
		}
		for _, group := range groups {
			p.providerGroup(group)
		}
	})

	ui.Show(func() bool { return !feynmanDependencyReadiness(readinessSig.Get().State).missingCLI() }, func() {
		portrait.SettingsCardGroup("Add provider", func(rows *portrait.Rows) {
			rows.Row(portrait.RowSpec{Title: "Provider id", Description: "Another provider, such as anthropic."}, func() {
				ui.Row().Style(style.Gap(portrait.Form.Gap)).Children(func() {
					input("feynman-provider-login", "Model provider", loginSig, "Provider id").Style(style.Width(portrait.Form.SelectMin))
					portrait.ButtonWith("Sign in in Terminal", "Sign in to another model provider in Terminal", portrait.ButtonSpec{
						Look: portrait.ActionSecondary,
					}).Disabled(func() bool {
						_ = cliRev.Get()
						return s.cliBusy || strings.TrimSpace(loginSig.Get()) == ""
					}).OnClick(func() {
						p.launchWizard("model_login", strings.TrimSpace(loginSig.Peek()))
					})
				})
			})
		})
	})
}

func serviceTierOptions(current string) []portrait.Option {
	options := []portrait.Option{{Value: "default", Label: "Default"}, {Value: "priority", Label: "Priority"}, {Value: "flex", Label: "Flex"}}
	for _, option := range options {
		if option.Value == current {
			return options
		}
	}
	if strings.TrimSpace(current) != "" {
		options = append(options, portrait.Option{Value: current, Label: current})
	}
	return options
}

func tierOf(r *feynman.CLIModelListResult) string {
	if r == nil {
		return ""
	}
	return r.Tier
}

func serviceTierOf(r *feynman.CLIStatusResult) string {
	if r == nil {
		return ""
	}
	return r.ServiceTier
}

func (p *panel) providerGroup(g providerModels) {
	c := ui.Current()
	tok := portrait.TokensOf(c)
	name := providerLabel(g.name)
	group := portrait.SettingsCardGroup(name, func(rows *portrait.Rows) {
		status, tone := "Not signed in", tok.Tones.Neutral
		if g.signedIn {
			status, tone = "Signed in", tok.Tones.Success
		}
		rows.Row(portrait.RowSpec{Title: "Account"}, func() {
			ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
				portrait.SettingsStatus(status, tone)
				if g.signedIn {
					portrait.ButtonWith("Log out", "Log out of "+name, portrait.ButtonSpec{
						Look: portrait.ActionSecondary, DangerText: true, Size: portrait.Sizes.Regular, Disabled: p.state.cliBusy,
					}).OnClick(func() {
						p.modelAction("logout", g.name)
					})
				} else {
					portrait.ButtonWith("Sign in in Terminal", "Sign in to "+name+" in Terminal", portrait.ButtonSpec{
						Look: portrait.ActionSecondary, Disabled: p.state.cliBusy,
					}).OnClick(func() {
						p.launchWizard("model_login", g.name)
					})
				}
			})
		})
		for _, model := range g.models {
			p.cliModelRow(rows, model)
		}
	})
	group.Role(ui.RoleGroup).Label(name + " models")
}

func (p *panel) cliModelRow(rows *portrait.Rows, model feynman.CLIModelEntry) {
	c := ui.Current()
	tok := portrait.TokensOf(c)
	label := firstNonEmpty(model.Name, model.ID)
	key := model.Provider + "/" + model.ID
	rows.Row(portrait.RowSpec{Title: label, Description: providerLabel(model.Provider)}, func() {
		ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
			if model.Current {
				portrait.SettingsStatus("Default", tok.Tones.Neutral)
			} else {
				portrait.ButtonWith("Set default", "Set "+label+" as the default model", portrait.ButtonSpec{
					Look: portrait.ActionSecondary, Disabled: p.state.cliBusy,
				}).OnClick(func() {
					p.modelAction("set", firstNonEmpty(model.Name, model.ID))
				})
			}
			pinned := p.modelPinned(key)
			verb := "Pin "
			if pinned {
				verb = "Unpin "
			}
			portrait.ButtonWith("", verb+label, portrait.ButtonSpec{
				Look: portrait.Quiet, Size: portrait.Sizes.Regular, Leading: portrait.IconPushPin, Selected: pinned,
			}).Key("pin").Checked(pinned).OnClick(func() {
				p.toggleModelPinned(key)
			})
			ui.Row().Style(style.Gap(portrait.Form.HelpGap), style.Align(style.Center)).Children(func() {
				portrait.Caption("In picker")
				shownSig := ui.NewSignal(p.modelShown(key))
				portrait.Switch(shownSig).Key("shown").Label("Show " + label + " in Picker").OnChange(func() {
					p.setModelShown(key, shownSig.Peek())
				})
			})
		})
	})
}

func (p *panel) modelAction(action, value string) {
	root := p.state.root
	p.runSettingsUpdate(func() (func(), error) {
		result, err := p.host.CLIModelAction(p.window.Context(), root, action, value)
		return func() {
			p.state.cliResult = firstNonEmpty(result.Summary, result.RawOutput)
			p.loadSettings(root)
			if p.state.status == statusReady {
				p.run(func() error { _, err := p.host.RefreshModels(p.window.Context(), root); return err })
			}
		}, err
	})
}
