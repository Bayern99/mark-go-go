package nativefeynman

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p *panel) alphaSettings() {
	c := ui.Current()
	s := p.state
	cliRev := s.cliRevSignal()
	settingsSection("alphaXiv", "Account", "Paper search and annotation account.", func() {
		ui.Dynamic(func() {
			_ = cliRev.Get()
			tok := portrait.TokensOf(c)
			if s.alphaStatus == nil {
				portrait.SettingsStatus("alphaXiv status has not loaded.", tok.Tones.Neutral)
			} else if s.alphaStatus.Parsed {
				label, tone := s.alphaStatus.StatusText, tok.Tones.Neutral
				if s.alphaStatus.LoggedIn {
					label, tone = "Signed in", tok.Tones.Success
					if s.alphaStatus.Account != "" {
						label += " as " + s.alphaStatus.Account
					}
				}
				if label != "" {
					portrait.SettingsStatus(label, tone)
				}
			} else {
				resultText("alphaXiv status", s.alphaStatus.Command, s.alphaStatus.RawOutput, s.alphaStatus.Error)
			}
			ui.Row().Style(style.Wrap(true), style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
				portrait.ButtonWith("Sign in to alphaXiv in Terminal", "Sign in to alphaXiv using Terminal", portrait.ButtonSpec{
					Look: portrait.ActionSecondary, Disabled: s.cliBusy,
				}).OnClick(func() {
					p.launchWizard("alpha_login", "")
				})
				if s.alphaStatus != nil && s.alphaStatus.LoggedIn {
					portrait.ButtonWith("Log out", "Log out from alphaXiv", portrait.ButtonSpec{
						Look: portrait.ActionSecondary, DangerText: true, Size: portrait.Sizes.Regular, Disabled: s.cliBusy,
					}).OnClick(func() {
						p.runSettingsUpdate(func() (func(), error) {
							result, err := p.host.CLIAlphaLogout(p.window.Context(), s.root)
							return func() { s.cliResult = firstNonEmpty(result.Summary, result.RawOutput) }, err
						})
						p.loadSettings(s.root)
					})
				}
				portrait.ButtonWith("Open alphaXiv research", "Open alphaXiv search and paper tools", portrait.ButtonSpec{
					Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular,
				}).OnClick(func() {
					s.setSelectedTab("alpha")
				})
			})
		})
	})
}

func searchProviderOptions(current string) []portrait.Option {
	options := []portrait.Option{{Value: "auto", Label: "Auto"}, {Value: "exa", Label: "Exa"}, {Value: "brave", Label: "Brave"}, {Value: "tavily", Label: "Tavily"}}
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

func (p *panel) searchSettings() {
	s := p.state
	cliRev := s.cliRevSignal()
	providerSig := p.searchProviderSignal()
	keySig := p.searchKeySignal()
	ui.Watch(providerSig.Get, func(v, _ string) { p.searchProvider = v })
	ui.Watch(keySig.Get, func(v, _ string) { p.searchKey = v })

	settingsSection("Web search", "Provider & API key", "Provider routing and saved authentication.", func() {
		ui.Dynamic(func() {
			_ = cliRev.Get()
			if s.searchStatus != nil {
				if s.searchStatus.Parsed {
					for _, entry := range s.searchStatus.Entries {
						ui.Row().Style(style.Gap(5)).Children(func() {
							text(portrait.Type.Meta, entry.Key).Style(style.Grow(1), style.TextColor(style.Palette.TextMuted))
							text(portrait.Type.Meta, entry.Value).Style(style.TextColor(style.Palette.Text))
						})
					}
					for _, provider := range strings.Split(s.searchStatus.SavedAPIKeys, ",") {
						provider = strings.TrimSpace(provider)
						if provider == "" || provider == "none" {
							continue
						}
						provider := provider
						trigger := portrait.ButtonWith("Clear "+provider+" API key", "Remove the saved "+provider+" API key", portrait.ButtonSpec{
							Look: portrait.ActionSecondary, DangerText: true, Size: portrait.Sizes.Regular, Disabled: s.cliBusy,
						}).Style(style.AlignSelf(style.Start))
						p.confirmOnClick("clear-search-key:"+provider, trigger, portrait.ConfirmSpec{
							Title:        "Clear API key?",
							Body:         "Remove the saved " + provider + " API key? This action cannot be undone.",
							ConfirmLabel: "Clear API key",
							OnConfirm:    func() { p.clearSearchKey(provider) },
						})
					}
				} else {
					resultText("Web search status", s.searchStatus.Command, s.searchStatus.RawOutput, s.searchStatus.Error)
				}
			}
		})
		portrait.FormRow("Provider", "", func() {
			portrait.Select(providerSig, searchProviderOptions(providerSig.Peek()), portrait.SelectSpec{
				Label: "Search provider", Placeholder: "Choose a provider", Width: portrait.Form.SelectMax,
			}).Key("feynman-search-provider")
		})
		portrait.FormRow("API key", "", func() {
			input("feynman-search-key", "Optional API key", keySig, "Leave blank to use existing authentication", func(entry *ui.TextInputElement) {
				entry.Password(true)
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
			portrait.ButtonWith("Reset to Auto", "Reset search routing to automatic", portrait.ButtonSpec{
				Look: portrait.ActionSecondary, DangerText: true, Size: portrait.Sizes.Regular,
			}).Disabled(func() bool {
				_ = cliRev.Get()
				return s.cliBusy
			}).OnClick(func() {
				p.resetSearchSettings()
			})
			portrait.ButtonWith("Save", "Set the selected web search provider and API key", portrait.ButtonSpec{
				Look: portrait.ActionPrimary, Size: portrait.Sizes.Regular,
				DisabledFunc: func() bool {
					_ = cliRev.Get()
					return s.cliBusy || strings.TrimSpace(providerSig.Get()) == ""
				},
			}).OnClick(func() {
				p.runSettingsUpdate(func() (func(), error) {
					result, err := p.host.CLISearchAction(p.window.Context(), s.root, "set", strings.TrimSpace(providerSig.Peek()), strings.TrimSpace(keySig.Peek()))
					status, statusErr := p.host.CLISearchStatus(p.window.Context(), s.root)
					return func() {
						s.cliResult = firstNonEmpty(result.Summary, result.RawOutput)
						s.searchStatus = &status
						p.setSearchKey("")
					}, errorsJoin(err, statusErr)
				})
			})
		})
	})
}
