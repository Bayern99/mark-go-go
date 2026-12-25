package nativegenui

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/folderaccess"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	backendGroup         = "Backend"
	backendTitle         = "Agent backend"
	backendDescription   = "The agent that makes a document's reading view."
	refreshNote          = "Test & Refresh reads the agent's model list. It does not submit a generation request or your document text, though the agent may record the session in its own state."
	backendKeywords      = "backend agent backend codex antigravity custom pi"
	refreshKeywords      = "test refresh models"
	loginKeywords        = "sign in login terminal"
	customLoginNote      = "The agent signs in with its own command."
	piReadyNote          = "Pi is ready. `pi --mode rpc` keeps reads and writes in a temporary folder."
	piConnectionNote     = "Pi runs `pi --mode rpc` with reads and writes kept in a temporary folder. "
	modelKeywords        = "model"
	effortKeywords       = "reasoning effort thought level"
	commandKeywords      = "agent command arguments"
	argumentsKeywords    = "arguments agent command"
	connectionTitle      = "Connection"
	generationTitle      = "Generation"
	advancedTitle        = "Advanced"
	advancedDetails      = "Command and arguments"
	privacyTitle         = "Privacy"
	folderAccessTitle    = "Documents and Downloads"
	folderAccessNote     = "macOS may ask to access Documents and Downloads because the agent CLI reads its own configuration. Choose Allow."
	folderAccessKeywords = "documents downloads folder access allow permission privacy"
	folderAccessWaitNote = "Waiting for macOS folder access…"
	diskAccessTitle      = "Full Disk Access"
	diskAccessNote       = "Lets generation read agent workspace folders without extra prompts."
	diskAccessKeywords   = "full disk access privacy documents downloads folder permission"
	diskAccessButton     = "Open System Settings"
)

func genuiSettingsKeywords() []string {
	keywords := []string{"genui generation backend agent model reasoning effort codex antigravity custom", "The command the backend runs.", "How long the model may think before answering."}
	if runtime.GOOS == "darwin" {
		keywords = append(keywords, folderAccessKeywords, diskAccessKeywords)
	}
	return keywords
}

func (p *panel) settingsPage() nativeui.SettingsPage {
	return nativeui.SettingsPage{
		ID: "genui", Plugin: "genui", DefaultSection: true, Label: "GenUI", Icon: portrait.IconSparkle, Order: 210,
		Keywords: genuiSettingsKeywords(),
		Dirty: func() bool {
			id, backend := p.settings.GenUI.Active()
			defaults := workspace.DefaultSettings().GenUI.For(id)
			return backend.Model != defaults.Model || backend.Provider != defaults.Provider || backend.Command != defaults.Command ||
				backend.ThoughtLevel != defaults.ThoughtLevel || !slices.Equal(backend.Args, defaults.Args)
		},
		Reset: func() {
			id, _ := p.settings.GenUI.Active()
			if id == "" {
				return
			}
			defaults := workspace.DefaultSettings().GenUI.For(id)
			if edit := p.edits[id]; edit != nil {
				edit.commandEdited, edit.argumentsEdited = false, false
			}
			p.saveBackend(id, workspace.GenUIBackendPatch{
				Model:        &defaults.Model,
				Provider:     &defaults.Provider,
				Command:      &defaults.Command,
				Args:         &defaults.Args,
				ThoughtLevel: &defaults.ThoughtLevel,
			})
		},
		DrawHead: p.drawSetupHead,
		Draw:     p.drawSettingsPage,
	}
}

func (p *panel) drawSettingsPage(q nativeui.SettingsQuery) {
	c := ui.Current()
	p.bindPending(c)
	rev := p.revision()
	failureOpen := ui.NewSignal(false)
	ui.Dynamic(func() {
		_ = rev.Get()
		tok := portrait.TokensOf(c)
		id, backend := p.settings.GenUI.Active()
		info, _ := genui.BackendByID(id)
		state := p.status(id)
		login := loginHint(info)
		showBackend := q.Match(backendTitle, backendDescription, backendKeywords)
		showModel := q.Match("Model", "The model the backend uses.", modelKeywords)
		showEffort := len(effortLevels(state.catalog, genui.ModelOption{ID: backend.Model, Provider: backend.Provider}.Key())) > 0 &&
			q.Match("Reasoning effort", "How long the model may think before answering.", effortKeywords)
		showRefresh := q.Match("Test & Refresh", refreshNote, refreshKeywords)
		showLogin := p.signInRowShown(id, info) && q.Match("Sign in in Terminal", login, loginKeywords)
		showCommand := id != "" && q.Match("Agent command", "The command the backend runs.", commandKeywords)
		showArgs := id != "" && id != genui.BackendPi && q.Match("Arguments", "The arguments that make the command speak ACP.", argumentsKeywords)
		showDisk := runtime.GOOS == "darwin" && (q.Match(folderAccessTitle, folderAccessNote, folderAccessKeywords) || q.Match(diskAccessTitle, diskAccessNote, diskAccessKeywords))
		if q.Active() && !showBackend && !showModel && !showEffort && !showRefresh && !showLogin && !showCommand && !showArgs && !showDisk {
			return
		}
		if p.settingsMessage != "" {
			ui.Column().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap)).Children(func() {
				portrait.Alert(tok.Tones.Danger, "GenUI settings", p.settingsMessage)
				if p.settingsDetail != "" {
					ui.Column().Key("genui-settings-failure").Children(func() {
						portrait.Disclosure("Failure details", failureOpen, portrait.DisclosureSpec{}, func() {
							portrait.OutputBlock("Agent error", p.settingsDetail)
						}).Key("genui-settings-failure-details")
					})
				}
			})
		}
		p.drawBackendCards(tok, showBackend, id)
		p.drawConnection(q, id, info, showRefresh, showLogin)
		p.drawGeneration(id, backend, showModel, showEffort)
		p.drawPrivacy(showDisk)
		p.drawAdvanced(q, id, backend, showCommand, showArgs)
	})
}

func (p *panel) signInRowShown(id string, backend genui.Backend) bool {
	if !p.backendSetUp(id) || backend.LoginCommand == "" {
		return false
	}
	switch p.status(id).probe.Status {
	case genui.AgentLoginRequired:
		return !p.setupCardShown()
	case genui.AgentUnknown:
		return true
	}
	return false
}

func (p *panel) drawBackendCards(tok *portrait.Tokens, showBackend bool, active string) {
	if !showBackend {
		return
	}
	portrait.SettingsCardGroup(backendGroup, func(rows *portrait.Rows) {
		rows.Row(portrait.RowSpec{Title: backendTitle, Description: backendDescription, Stacked: true}, func() {
			grid := ui.Column().Role(ui.RoleRadioGroup).Label(backendTitle).Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap))
			grid.Children(func() {
				backends := genui.OrderedBackends()
				for start := 0; start < len(backends); start += 2 {
					ui.Row().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap), s.Align(s.Stretch)).Children(func() {
						for column := 0; column < 2 && start+column < len(backends); column++ {
							backend := backends[start+column]
							p.backendCard(tok, backend, backend.ID == active)
						}
					})
				}
			})
		})
	})
}

func (p *panel) backendCard(tok *portrait.Tokens, backend genui.Backend, selected bool) {
	border := tok.GenUI.BackendCardBorder
	padding := portrait.Form.PadX
	if selected {
		border = tok.GenUI.SelectionBorder
		padding -= tok.GenUI.BackendCardSelectedInset
	}
	cardStyle := s.Of(
		s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(tok.GenUI.BackendCardHeight),
		s.Align(s.Start), s.Padding(padding), s.Radius(portrait.Radii.M), s.BorderWidth(border),
	)
	var colorAttr s.Attr
	if selected {
		colorAttr = s.Of(s.BorderColor(tok.Colors.Accent), s.Background(tok.Colors.Paper))
	} else {
		colorAttr = s.Of(s.BorderColor(tok.Colors.Line), s.Background(tok.Colors.Paper), s.Hover(s.Background(tok.Colors.Fill)))
	}
	card := ui.ButtonBase().Key("backend-"+backend.ID).Role(ui.RoleRadio).Label(backend.Name+" backend").
		Description("Status: "+p.backendStatusLabel(backend.ID)).Checked(selected).AccessSelected(selected).
		Style(cardStyle, colorAttr)
	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
				portrait.Label(backend.Name).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
				p.drawBackendStatus(tok, backend.ID).Style(s.NoShrink(true))
				if selected {
					portrait.Glyph(portrait.IconCheckCircle, portrait.IconSizes.M, tok.Colors.Accent).Style(s.NoShrink(true))
				}
			})
			portrait.Type.CodeSmall.Apply(ui.Text(backendPrompt(backend))).Style(
				s.TextColor(tok.Colors.Ink2), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"),
			)
		})
	})
	card.OnClick(func() {
		if !selected || p.settings.GenUI.SavedBackend() == "" {
			p.selectBackend(backend.ID)
		}
	})
}

func (p *panel) drawConnection(q nativeui.SettingsQuery, id string, backend genui.Backend, showRefresh, showLogin bool) {
	if !showRefresh && !showLogin {
		return
	}
	state := p.status(id)
	portrait.SettingsCardGroup(connectionTitle, func(rows *portrait.Rows) {
		if showRefresh {
			rows.Row(portrait.RowSpec{Title: "Test & Refresh", Description: p.connectionRowDescription(id, backend)}, func() {
				look := portrait.ActionPrimary
				if p.setupCardShown() {
					look = portrait.ActionSecondary
				}
				check, load := p.setupChecks.operation(id), p.setupLoads.operation(id)
				button := portrait.ButtonWith("Test & Refresh", "Test & Refresh", portrait.ButtonSpec{Look: look, Disabled: state.busy || !p.backendSetUp(id) || check.Running() || load.Running()})
				button.OnClick(func() {
					p.testConnection(id, true)
				})
			})
		}
		if showLogin {
			rows.Row(portrait.RowSpec{Title: "Sign in in Terminal", Description: loginHint(backend)}, func() {
				portrait.SecondaryButton("Sign in in Terminal", "Sign in in Terminal").OnClick(func() {
					p.signInInTerminal(id)
				})
			})
		}
	})
}

func (p *panel) connectionRowDescription(id string, backend genui.Backend) string {
	state := p.status(id)
	if state.waitingFolder.Load() {
		return folderAccessWaitNote
	}
	if state.busy {
		return "Testing the command and asking the agent for its models…"
	}
	if p.setupCardShown() || (p.settingsMessage != "" && state.probe.Detail == p.settingsMessage) {
		return refreshNote
	}
	return connectionDescription(state, backend)
}

func (p *panel) drawGeneration(id string, backend workspace.GenUIBackend, showModel, showEffort bool) {
	if !showModel && !showEffort {
		return
	}
	state := p.status(id)
	saved := genui.ModelOption{ID: backend.Model, Provider: backend.Provider}
	levels := effortLevels(state.catalog, saved.Key())
	portrait.SettingsCardGroup(generationTitle, func(rows *portrait.Rows) {
		if showModel {
			rows.Row(portrait.RowSpec{Title: "Model", Description: modelDescription(state.catalog, backend)}, func() {
				if !p.backendSetUp(id) {
					portrait.Type.UI.Apply(ui.Text("—")).Style(portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink2 }))
					return
				}
				models := offeredModels(backend, state.catalog)
				options := make([]portrait.Option, 0, len(models))
				for _, model := range models {
					label := model.Name
					if strings.TrimSpace(label) == "" {
						label = model.ID
					}
					if model.Provider != "" {
						label += " · " + model.Provider
					}
					options = append(options, portrait.Option{Value: model.Key(), Label: label})
				}
				if len(options) == 0 {
					return
				}
				selected := saved.Key()
				if saved.ID == "" {
					selected = state.catalog.CurrentModelKey()
				}
				selectedSig := ui.NewSignal(selected)
				portrait.Select(selectedSig, options, portrait.SelectSpec{Label: "Model"}).Disabled(state.busy)
				mounted := false
				ui.Watch(selectedSig.Get, func(next, prev string) {
					if !mounted {
						mounted = true
						return
					}
					if next == prev || next == selected {
						return
					}
					for _, option := range models {
						if option.Key() == next {
							empty := ""
							p.selectBackendOption(id, workspace.GenUIBackendPatch{Model: &option.ID, Provider: &option.Provider, ThoughtLevel: &empty})
							break
						}
					}
				})
			})
		}
		if showEffort && len(levels) > 0 {
			rows.Row(portrait.RowSpec{Title: "Reasoning effort"}, func() {
				options := make([]portrait.Option, 0, len(levels))
				for _, level := range levels {
					label := level.Name
					if label == "" {
						label = level.Value
					}
					options = append(options, portrait.Option{Value: level.Value, Label: label})
				}
				selected := backend.ThoughtLevel
				if selected == "" {
					selected = state.catalog.ThoughtLevel
					if id != genui.BackendPi && slices.ContainsFunc(levels, func(level genui.Choice) bool {
						return level.Value == genui.DefaultACPThoughtLevel
					}) {
						selected = genui.DefaultACPThoughtLevel
					}
				}
				selectedSig := ui.NewSignal(selected)
				portrait.Select(selectedSig, options, portrait.SelectSpec{Label: "Reasoning effort"}).Disabled(state.busy)
				mounted := false
				ui.Watch(selectedSig.Get, func(next, prev string) {
					if !mounted {
						mounted = true
						return
					}
					if next == prev || next == selected {
						return
					}
					choice := next
					p.selectBackendOption(id, workspace.GenUIBackendPatch{ThoughtLevel: &choice})
				})
			})
		}
	})
}

func backendPrompt(backend genui.Backend) string {
	switch backend.ID {
	case genui.BackendCodex:
		return "codex-acp"
	case genui.BackendAntigravity:
		return "agy acp"
	case genui.BackendPi:
		return "pi --mode rpc"
	case genui.BackendCustom:
		return "Your own ACP agent over stdio"
	default:
		return strings.TrimSpace(backend.Command + " " + strings.Join(backend.Args, " "))
	}
}

func statusLabel(status genui.ProbeResult) string {
	switch status.Status {
	case genui.AgentReady:
		return "Ready"
	case genui.AgentLoginRequired:
		return "Needs sign-in"
	case genui.AgentUnknown:
		return "Unverified"
	case genui.AgentOutdated:
		return "Update needed"
	case genui.AgentMissing:
		return "Not installed"
	case genui.AgentFailed:
		return "Not working"
	default:
		return "Not checked"
	}
}

func statusLook(tok *portrait.Tokens, status genui.ProbeResult) (string, portrait.Tone) {
	label := statusLabel(status)
	switch status.Status {
	case genui.AgentReady:
		return label, tok.Tones.Success
	case genui.AgentLoginRequired:
		return label, tok.Tones.Warning
	case genui.AgentOutdated, genui.AgentMissing, genui.AgentFailed:
		return label, tok.Tones.Danger
	default:
		return label, tok.Tones.Neutral
	}
}

func (p *panel) backendStatusLabel(id string) string {
	state := p.status(id)
	if !p.backendSetUp(id) {
		return "Not set up"
	}
	if state.busy {
		return "Testing…"
	}
	return statusLabel(state.probe)
}

func (p *panel) drawBackendStatus(tok *portrait.Tokens, id string) ui.Element {
	state := p.status(id)
	if !p.backendSetUp(id) {
		return portrait.SettingsStatus("Not set up", tok.Tones.Neutral)
	}
	label, tone := statusLook(tok, state.probe)
	if state.busy {
		label, tone = "Testing…", tok.Tones.Neutral
	}
	return portrait.SettingsStatus(label, tone).Busy(state.busy)
}

func offeredModels(backend workspace.GenUIBackend, catalog genui.ModelCatalog) []genui.ModelOption {
	if catalog.Models != nil {
		return catalog.Models
	}
	if backend.ModelOptions != nil {
		return backend.ModelOptions
	}
	options := make([]genui.ModelOption, 0, len(backend.Models))
	for _, id := range backend.Models {
		option := genui.ModelOption{ID: id}
		if id == backend.Model {
			option.Provider = backend.Provider
		}
		options = append(options, option)
	}
	return options
}

func modelDescription(catalog genui.ModelCatalog, backend workspace.GenUIBackend) string {
	models := offeredModels(backend, catalog)
	if len(models) == 0 {
		return "Test & Refresh to load the models the backend offers."
	}
	saved := genui.ModelOption{ID: backend.Model, Provider: backend.Provider}
	if saved.ID != "" && !slices.ContainsFunc(models, func(model genui.ModelOption) bool { return model.Key() == saved.Key() }) {
		return fmt.Sprintf("The backend no longer offers %q; it will use its own current model.", saved.ID)
	}
	return "The model the backend uses."
}

func effortLevels(catalog genui.ModelCatalog, model string) []genui.Choice {
	if len(catalog.ThoughtLevels) == 0 {
		return nil
	}
	if model != "" && catalog.CurrentModel != "" && model != catalog.CurrentModelKey() {
		return nil
	}
	return catalog.ThoughtLevels
}

func loginHint(backend genui.Backend) string {
	if backend.LoginCommand == "" {
		return customLoginNote
	}
	return backend.LoginHint
}

func connectionDescription(state *backendStatus, backend genui.Backend) string {
	if state.waitingFolder.Load() {
		return folderAccessWaitNote
	}
	if state.busy {
		return "Testing the command and asking the agent for its models…"
	}
	if state.probe.Detail != "" {
		return state.probe.Detail
	}
	if state.probe.Hint != "" {
		return state.probe.Hint
	}
	if backend.ID == genui.BackendPi {
		if state.probe.Status == genui.AgentReady {
			return piReadyNote
		}
		return piConnectionNote + backend.InstallHint
	}
	if !backend.Ready {
		return backend.InstallHint
	}
	return refreshNote
}

func (p *panel) drawPrivacy(showDisk bool) {
	if runtime.GOOS != "darwin" || !showDisk {
		return
	}
	c := ui.Current()
	portrait.SettingsCardGroup(privacyTitle, func(rows *portrait.Rows) {
		rows.Row(portrait.RowSpec{Title: folderAccessTitle, Description: folderAccessNote}, nil)
		rows.Row(portrait.RowSpec{Title: diskAccessTitle, Description: diskAccessNote}, func() {
			portrait.SecondaryButton(diskAccessButton, diskAccessButton).OnClick(func() {
				c.OpenURL(folderaccess.FullDiskAccessURL)
			})
		})
	})
}

func (p *panel) drawAdvanced(q nativeui.SettingsQuery, id string, backend workspace.GenUIBackend, showCommand, showArgs bool) {
	if !showCommand && !showArgs {
		return
	}
	edit := p.editFor(id)
	if q.Active() {
		edit.advancedOpen = true
	}
	edit.ensureSignals()
	openSig := edit.advancedOpenSig
	if q.Active() && !openSig.Peek() {
		openSig = ui.NewSignal(true)
	}
	ui.Watch(openSig.Get, func(open, _ bool) {
		edit.advancedOpen = open
	})
	info, _ := genui.BackendByID(id)
	ui.Column().Style(s.Width(s.Fill), s.Gap(portrait.Settings.HeadingGap)).Children(func() {
		portrait.GroupHeading(advancedTitle)
		card := portrait.RaisedCard().Key("genui-advanced-card-"+id).Style(
			s.Width(s.Fill), s.Overflow(s.Clip), s.Padding(portrait.Settings.RowPadY, portrait.Settings.RowPadX),
		)
		card.Children(func() {
			portrait.Disclosure(advancedDetails, openSig, portrait.DisclosureSpec{Instant: q.Active(), Flush: true}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap)).Children(func() {
					if showCommand {
						ui.Column().Style(s.Width(s.Fill), s.Gap(portrait.Form.HelpGap)).Children(func() {
							portrait.Label("Agent command")
							ui.Row().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
								field := portrait.TextField(edit.commandSig, portrait.FieldSpec{Label: "Agent command", Placeholder: "Agent command", Size: portrait.Form.FieldCompact})
								field.Frame().Style(s.Grow(1), s.MinWidth(0))
								field.Input().OnChange(func() {
									edit.command = edit.commandSig.Peek()
									edit.commandEdited = true
									edit.commandEditedSig.Set(true)
								})
								p.drawSaveCommand(id, edit)
							})
							portrait.Caption("The command the backend runs.")
						})
					}
					if showArgs {
						ui.Column().Style(s.Width(s.Fill), s.Gap(portrait.Form.HelpGap)).Children(func() {
							portrait.Label("Arguments")
							ui.Row().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
								field := portrait.TextField(edit.argumentsSig, portrait.FieldSpec{Label: "Arguments", Placeholder: `["acp"]`, Size: portrait.Form.FieldCompact})
								field.Frame().Style(s.Grow(1), s.MinWidth(0))
								field.Input().OnChange(func() {
									edit.arguments = edit.argumentsSig.Peek()
									edit.argumentsEdited = true
									edit.argumentsEditedSig.Set(true)
								})
								save := portrait.ButtonWith("Save arguments", "Save arguments", portrait.ButtonSpec{Look: portrait.ActionSecondary}).
									Disabled(func() bool { return !edit.argumentsEditedSig.Get() })
								save.OnClick(func() {
									raw := edit.argumentsSig.Peek()
									edit.arguments = raw
									args, err := parseArguments(raw)
									if err != nil {
										p.settingsMessage, p.settingsDetail = err.Error(), ""
										p.bump()
									} else {
										edit.argumentsEdited = false
										edit.argumentsEditedSig.Set(false)
										p.saveBackend(id, workspace.GenUIBackendPatch{Args: &args})
									}
								})
							})
							portrait.Caption("The arguments that make the command speak ACP.")
						})
					}
					if prompt := backendPrompt(info); prompt != "" {
						portrait.Caption(prompt)
					}
					if backend.Command == "" && id == genui.BackendCustom {
						portrait.Caption("Set the command to the ACP agent you run.")
					}
				})
			}).Key("genui-advanced-" + id)
		})
	})
}

func (p *panel) drawSaveCommand(id string, edit *backendEdit) {
	save := portrait.ButtonWith("Save command", "Save command", portrait.ButtonSpec{Look: portrait.ActionSecondary}).
		Disabled(func() bool { return !edit.commandEditedSig.Get() || strings.TrimSpace(edit.commandSig.Get()) == "" })
	save.OnClick(func() {
		cmd := edit.commandSig.Peek()
		edit.command = cmd
		edit.commandEdited = false
		edit.commandEditedSig.Set(false)
		p.saveBackend(id, workspace.GenUIBackendPatch{Command: &cmd})
	})
}
