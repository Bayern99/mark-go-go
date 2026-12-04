package nativegenui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

const (
	backendTitle       = "Backend"
	backendDescription = "The agent that makes a document's reading view."
	refreshNote        = "Test & Refresh reads the agent's model list. It does not submit a generation request or your document text, though the agent may record the session in its own state."
	backendKeywords    = "backend agent backend codex antigravity custom pi"
	refreshKeywords    = "test refresh models"
	loginKeywords      = "sign in login terminal"
	customLoginNote    = "The agent signs in with its own command."
	piReadyNote        = "Pi is ready. `pi --mode rpc` keeps reads and writes in a temporary folder."
	piConnectionNote   = "Pi runs `pi --mode rpc` with reads and writes kept in a temporary folder. "
	modelKeywords      = "model"
	effortKeywords     = "reasoning effort thought level"
	commandKeywords    = "agent command arguments"
	argumentsKeywords  = "arguments agent command"
	advancedTitle      = "Advanced"
)

func (p *panel) settingsPage() nativeui.SettingsPage {
	return nativeui.SettingsPage{
		ID: "genui", Plugin: "genui", DefaultSection: true, Label: "GenUI", Icon: portrait.IconSparkle, Order: 210,
		Keywords: []string{"genui generation backend agent model reasoning effort codex antigravity custom", "The command the backend runs.", "How long the model may think before answering."},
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
			p.saveBackend(id, workspace.GenUIBackendPatch{
				Model:        &defaults.Model,
				Provider:     &defaults.Provider,
				Command:      &defaults.Command,
				Args:         &defaults.Args,
				ThoughtLevel: &defaults.ThoughtLevel,
			})
			if edit := p.edits[id]; edit != nil {
				edit.commandEdited, edit.argumentsEdited = false, false
			}
		},
		DrawHead: p.drawSetupHead,
		Draw:     p.drawSettingsPage,
	}
}

func (p *panel) drawSettingsPage(c *ui.Context, q nativeui.SettingsQuery) {
	id, backend := p.settings.GenUI.Active()
	info, _ := genui.BackendByID(id)
	state := p.status(id)
	login := loginHint(info)
	showBackend := q.Match(backendTitle, backendDescription, backendKeywords)
	showRefresh := q.Match("Test & Refresh", refreshNote, refreshKeywords)
	showLogin := p.backendSetUp(id) && info.LoginCommand != "" && (state.probe.Status == genui.AgentLoginRequired || state.probe.Status == genui.AgentUnknown) &&
		q.Match("Sign in in Terminal", login, loginKeywords)
	showModel := q.Match("Model", "The model the backend uses.", modelKeywords)
	showEffort := len(effortLevels(state.catalog, genui.ModelOption{ID: backend.Model, Provider: backend.Provider}.Key())) > 0 &&
		q.Match("Reasoning effort", "How long the model may think before answering.", effortKeywords)
	showCommand := id != "" && q.Match("Agent command", "The command the backend runs.", commandKeywords)
	showArgs := id != "" && id != genui.BackendPi && q.Match("Arguments", "The arguments that make the command speak ACP.", argumentsKeywords)
	if q.Active() && !showBackend && !showRefresh && !showLogin && !showModel && !showEffort && !showCommand && !showArgs {
		return
	}
	if p.settingsMessage != "" {
		portrait.Alert(c, portrait.Tones.Danger, "GenUI settings", p.settingsMessage)
	}
	if showBackend || showRefresh || showLogin || showModel || showEffort {
		p.drawDefaults(c, id, backend, info, showBackend, showRefresh, showLogin, showModel, showEffort)
	}
	p.drawAdvanced(c, q, id, backend, showCommand, showArgs)
}

func (p *panel) drawDefaults(c *ui.Context, id string, backend workspace.GenUIBackend, info genui.Backend, showBackend, showRefresh, showLogin, showModel, showEffort bool) {
	state := p.status(id)
	saved := genui.ModelOption{ID: backend.Model, Provider: backend.Provider}
	levels := effortLevels(state.catalog, saved.Key())
	portrait.SettingsCardGroup(c, "", func(rows *portrait.Rows) {
		if showBackend {
			rows.Row(portrait.RowSpec{Title: backendTitle, Description: backendDescription}, func() {
				ui.Row(c).Gap(portrait.Form.HelpGap).AlignItems(ui.Center).Children(func() {
					selected := id
					options := make([]portrait.Option, 0, len(genui.Backends))
					for _, item := range genui.OrderedBackends() {
						options = append(options, portrait.Option{Value: item.ID, Label: p.backendOptionLabel(item)})
					}
					before := selected
					portrait.Select(c.Key("genui-backend"), &selected, options, portrait.SelectSpec{Label: backendTitle})
					if selected != before {
						p.selectBackend(selected)
					}
					p.drawBackendStatus(c, id).Shrink(0)
				})
			})
		}
		if showModel {
			rows.Row(portrait.RowSpec{Title: "Model", Description: modelDescription(state.catalog, backend)}, func() {
				if !p.backendSetUp(id) {
					portrait.Type.UI.Apply(ui.Text(c, "—")).TextColor(portrait.Colors.Ink2)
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
				before := selected
				portrait.Select(c, &selected, options, portrait.SelectSpec{Label: "Model"}).Disabled(state.busy)
				if selected != before {
					for _, option := range models {
						if option.Key() == selected {
							empty := ""
							p.selectBackendOption(id, workspace.GenUIBackendPatch{Model: &option.ID, Provider: &option.Provider, ThoughtLevel: &empty})
							break
						}
					}
				}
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
				}
				before := selected
				portrait.Select(c, &selected, options, portrait.SelectSpec{Label: "Reasoning effort"}).Disabled(state.busy)
				if selected != before {
					p.selectBackendOption(id, workspace.GenUIBackendPatch{ThoughtLevel: &selected})
				}
			})
		}
		if showRefresh {
			rows.Row(portrait.RowSpec{Title: "Test & Refresh", Description: connectionDescription(state, info)}, func() {
				check, load := p.setupChecks.operation(id), p.setupLoads.operation(id)
				ui.Column(c).Gap(portrait.Form.HelpGap).Children(func() {
					ui.Row(c).Gap(portrait.Form.HelpGap).AlignItems(ui.Center).Children(func() {
						button := portrait.ButtonWith(c, "Test & Refresh", "Test & Refresh", portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: state.busy || !p.backendSetUp(id) || check.Running() || load.Running()})
						if button.Clicked() {
							p.testConnection(id, true)
						}
						portrait.AsyncButton(c, "genui-settings-check", "Check again", "Check again", portrait.AsyncButtonSpec{
							Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: load.Running() || state.busy},
							PendingTitle: "Checking…",
							State:        check,
							OnPress:      p.checkSetupReadiness,
						})
					})
					portrait.AsyncResult(c, "genui-settings-check-result", check)
				})
			})
		}
		if showLogin {
			rows.Row(portrait.RowSpec{Title: "Sign in in Terminal", Description: loginHint(info)}, func() {
				if portrait.SecondaryButton(c, "Sign in in Terminal", "Sign in in Terminal").Clicked() {
					p.signInInTerminal(id)
				}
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

func statusLook(status genui.ProbeResult) (string, portrait.Tone) {
	switch status.Status {
	case genui.AgentReady:
		return "Ready", portrait.Tones.Success
	case genui.AgentLoginRequired:
		return "Needs sign-in", portrait.Tones.Warning
	case genui.AgentUnknown:
		return "Unverified", portrait.Tones.Neutral
	case genui.AgentOutdated:
		return "Update needed", portrait.Tones.Danger
	case genui.AgentMissing:
		return "Not installed", portrait.Tones.Danger
	case genui.AgentFailed:
		return "Not working", portrait.Tones.Danger
	default:
		return "Not checked", portrait.Tones.Neutral
	}
}

func (p *panel) backendOptionLabel(backend genui.Backend) string {
	if !p.backendSetUp(backend.ID) {
		return backend.Name + " · Not set up"
	}
	label, _ := statusLook(p.status(backend.ID).probe)
	if label == "Unverified" {
		label = "Installed"
	}
	return backend.Name + " · " + label
}

func (p *panel) drawBackendStatus(c *ui.Context, id string) ui.Element {
	state := p.status(id)
	if !p.backendSetUp(id) {
		return portrait.SettingsStatus(c, "Not set up", portrait.Tones.Neutral)
	}
	label, tone := statusLook(state.probe)
	if state.busy {
		label, tone = "Testing…", portrait.Tones.Neutral
	}
	return portrait.SettingsStatus(c, label, tone).Busy(state.busy)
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

func (p *panel) drawAdvanced(c *ui.Context, q nativeui.SettingsQuery, id string, backend workspace.GenUIBackend, showCommand, showArgs bool) {
	if !showCommand && !showArgs {
		return
	}
	edit := p.editFor(id)
	if q.Active() {
		edit.advancedOpen = true
	}
	info, _ := genui.BackendByID(id)
	portrait.Disclosure(c.Key("genui-advanced-"+id), advancedTitle, &edit.advancedOpen, portrait.DisclosureSpec{Instant: q.Active(), Flush: true}, func() {
		portrait.SettingsCardGroup(c, "", func(rows *portrait.Rows) {
			if showCommand {
				rows.Row(portrait.RowSpec{Title: "Agent command", Stacked: true}, func() {
					ui.Row(c).FillWidth().Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
						field := portrait.TextField(c, &edit.command, portrait.FieldSpec{Label: "Agent command", Placeholder: "Agent command", Size: portrait.Form.FieldCompact})
						field.Frame().Grow(1).MinWidth(0)
						field.Input().OnChange(func() { edit.commandEdited = true })
						p.drawSaveCommand(c, id, edit)
					})
				})
			}
			if showArgs {
				rows.Row(portrait.RowSpec{Title: "Arguments", Description: "The arguments that make the command speak ACP.", Stacked: true}, func() {
					ui.Row(c).FillWidth().Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
						field := portrait.TextField(c, &edit.arguments, portrait.FieldSpec{Label: "Arguments", Placeholder: `["acp"]`, Size: portrait.Form.FieldCompact})
						field.Frame().Grow(1).MinWidth(0)
						field.Input().OnChange(func() { edit.argumentsEdited = true })
						save := portrait.ButtonWith(c, "Save arguments", "Save arguments", portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: !edit.argumentsEdited})
						if save.Clicked() {
							args, err := parseArguments(edit.arguments)
							if err != nil {
								p.settingsMessage = err.Error()
							} else {
								p.saveBackend(id, workspace.GenUIBackendPatch{Args: &args})
								edit.argumentsEdited = false
							}
						}
					})
				})
			}
		})
		if prompt := backendPrompt(info); prompt != "" {
			portrait.Caption(c, prompt)
		}
		if backend.Command == "" && id == genui.BackendCustom {
			portrait.Caption(c, "Set the command to the ACP agent you run.")
		}
	})
}

func (p *panel) drawSaveCommand(c *ui.Context, id string, edit *backendEdit) {
	save := portrait.ButtonWith(c, "Save command", "Save command", portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: !edit.commandEdited || strings.TrimSpace(edit.command) == ""})
	if save.Clicked() {
		p.saveBackend(id, workspace.GenUIBackendPatch{Command: &edit.command})
		edit.commandEdited = false
	}
}
