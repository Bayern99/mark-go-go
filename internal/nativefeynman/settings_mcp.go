package nativefeynman

import (
	"net/url"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p *panel) mcpSettings() {
	c := ui.Current()
	s := p.state
	cliRev := s.cliRevSignal()
	addOpenSig := p.mcpAddOpenSignal()
	nameSig := p.serverNameSignal()
	transportSig := p.serverTransportSignal()
	urlSig := p.serverURLSignal()
	cmdSig := p.serverCommandSignal()
	argsSig := p.serverArgsSignal()
	envSig := p.serverEnvSignal()
	cwdSig := p.serverCwdSignal()
	headersSig := p.serverHeadersSignal()
	exposureSig := p.serverExposureSignal()
	descSig := p.serverDescSignal()
	bearerSig := p.serverBearerEnvSignal()
	localSig := p.serverLocalSignal()

	ui.Watch(nameSig.Get, func(v, _ string) { p.serverName = v })
	ui.Watch(transportSig.Get, func(v, _ string) { p.serverTransport = v })
	ui.Watch(urlSig.Get, func(v, _ string) { p.serverURL = v })
	ui.Watch(cmdSig.Get, func(v, _ string) { p.serverCommand = v })
	ui.Watch(argsSig.Get, func(v, _ string) { p.serverArgs = v })
	ui.Watch(envSig.Get, func(v, _ string) { p.serverEnv = v })
	ui.Watch(cwdSig.Get, func(v, _ string) { p.serverCwd = v })
	ui.Watch(headersSig.Get, func(v, _ string) { p.serverHeaders = v })
	ui.Watch(exposureSig.Get, func(v, _ string) { p.serverExposure = v })
	ui.Watch(descSig.Get, func(v, _ string) { p.serverDescription = v })
	ui.Watch(bearerSig.Get, func(v, _ string) { p.serverBearerEnv = v })
	ui.Watch(localSig.Get, func(v, _ bool) { p.serverLocal = v })

	transportIdx := ui.NewSignal(0)
	if transportSig.Peek() == "stdio" {
		transportIdx = ui.NewSignal(1)
	}
	ui.Watch(transportIdx.Get, func(idx, _ int) {
		if idx == 1 {
			transportSig.Set("stdio")
		} else {
			transportSig.Set("http")
		}
	})

	portrait.SettingsCardGroup("MCP Servers", func(rows *portrait.Rows) {
		rows.Row(portrait.RowSpec{Title: "Configured servers"}, func() {
			ui.Show(func() bool { return !addOpenSig.Get() }, func() {
				portrait.PrimaryButton("Add server…", "Open the add MCP server form").OnClick(func() {
					p.setMCPAddOpen(true)
				})
			})
		})
		ui.Dynamic(func() {
			_ = cliRev.Get()
			tok := portrait.TokensOf(c)
			if s.mcpServers != nil {
				if !s.mcpServers.Parsed {
					rows.Row(portrait.RowSpec{Title: s.mcpServers.Command, Stacked: true}, func() {
						resultText("MCP server list", s.mcpServers.Command, s.mcpServers.RawOutput, s.mcpServers.Error)
					})
				} else if len(s.mcpServers.Servers) == 0 {
					rows.Row(portrait.RowSpec{Title: "No MCP servers configured."}, nil)
				} else {
					for _, server := range s.mcpServers.Servers {
						server := server
						rows.Row(portrait.RowSpec{Title: server.Name, Description: strings.Join([]string{server.Scope, server.Transport}, " · ")}, func() {
							ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
								if server.Status != "" {
									tone := tok.Tones.Neutral
									if strings.EqualFold(server.Status, "Ready") {
										tone = tok.Tones.Success
									}
									portrait.SettingsStatus(server.Status, tone).Style(style.MaxWidth(portrait.Form.SelectMin))
								}
								trigger := portrait.ButtonWith("Remove", "Remove MCP server "+server.Name, portrait.ButtonSpec{
									Look: portrait.ActionSecondary, DangerText: true, Size: portrait.Sizes.Regular, Disabled: s.cliBusy,
								})
								p.confirmOnClick("remove-mcp:"+server.Scope+":"+server.Name, trigger, portrait.ConfirmSpec{
									Title:        "Remove MCP server?",
									Body:         "Remove “" + server.Name + "” from Feynman? This action cannot be undone.",
									ConfirmLabel: "Remove",
									OnConfirm:    func() { p.removeMCPServer(server) },
								})
							})
						})
					}
				}
			}
		})
		ui.Show(addOpenSig, func() {
			transportErrorFn := func() string {
				tr := transportSig.Get()
				if tr == "" {
					tr = "http"
				}
				return mcpTransportValidation(tr, urlSig.Get(), cmdSig.Get())
			}
			showTransportErrorFn := func() bool {
				tr := transportSig.Get()
				if tr == "" {
					tr = "http"
				}
				errMsg := mcpTransportValidation(tr, urlSig.Get(), cmdSig.Get())
				return errMsg != "" && ((tr == "stdio" && strings.TrimSpace(cmdSig.Get()) != "") || (tr != "stdio" && strings.TrimSpace(urlSig.Get()) != ""))
			}
			ui.Column().Key("feynman-mcp-add-form").Style(
				style.Gap(portrait.Form.Gap),
				style.Padding(portrait.Settings.RowPadY, portrait.Settings.RowPadX),
				portrait.BorderColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Line }),
				style.BorderWidth(portrait.Hairline, 0, 0, 0),
			).Children(func() {
				portrait.FormRow("Name", "", func() { input("feynman-mcp-name", "Server name", nameSig, "Name") })
				portrait.FormRow("Transport", "", func() {
					portrait.Segmented(transportIdx, []string{"HTTP", "Stdio"}, "MCP transport").Key("research-transport")
				})
				ui.Show(func() bool { return transportSig.Get() == "stdio" }, func() {
					portrait.FormRow("Command", "", func() {
						validatedInput("feynman-mcp-command", "Command", cmdSig, "Command path", showTransportErrorFn)
						ui.Show(showTransportErrorFn, func() {
							ui.Text(transportErrorFn).Style(
								portrait.Type.Meta.Attr(),
								style.TextColor(style.Palette.TextMuted),
								style.Padding(portrait.Form.HelpGap, 0, 0, 0),
								style.Wrap(true),
							)
						})
					})
					portrait.FormRow("Arguments", "", func() { input("feynman-mcp-args", "Arguments", argsSig, "Space separated arguments") })
					portrait.FormRow("Environment", "One KEY=value pair per line.", func() {
						area("feynman-mcp-env", "Environment variables", envSig, "KEY=value, one per line", portrait.Form.AreaMin)
					})
					portrait.FormRow("Working folder", "", func() { input("feynman-mcp-cwd", "Working folder", cwdSig, "Optional working directory") })
				}, func() {
					portrait.FormRow("URL", "", func() {
						validatedInput("feynman-mcp-url", "HTTP URL", urlSig, "https://…", showTransportErrorFn)
						ui.Show(showTransportErrorFn, func() {
							ui.Text(transportErrorFn).Style(
								portrait.Type.Meta.Attr(),
								style.TextColor(style.Palette.TextMuted),
								style.Padding(portrait.Form.HelpGap, 0, 0, 0),
								style.Wrap(true),
							)
						})
					})
					portrait.FormRow("Headers", "One Header: value pair per line.", func() {
						area("feynman-mcp-headers", "Headers", headersSig, "Header: value, one per line", portrait.Form.AreaMin)
					})
				})
				ui.Row().Style(style.Wrap(true), style.Gap(portrait.Form.Gap)).Children(func() {
					portrait.FormRow("Exposure", "How server tools appear to the model.", func() {
						portrait.Select(exposureSig, []portrait.Option{{Value: "", Label: "Default"}, {Value: "direct", Label: "Direct"}}, portrait.SelectSpec{Label: "Exposure", Width: portrait.Form.SelectMin})
					})
					portrait.FormRow("Description", "", func() {
						input("feynman-mcp-description", "Description", descSig, "Optional description")
					})
				})
				ui.Show(func() bool {
					tr := transportSig.Get()
					return tr == "" || tr == "http"
				}, func() {
					portrait.FormRow("Bearer token env var", "", func() {
						input("feynman-mcp-bearer-env", "Bearer token environment variable", bearerSig, "Optional environment variable name")
					})
				})
				portrait.FormRow("Project-local", "Save this server to the project instead of your user configuration.", func() {
					portrait.Checkbox(localSig, "Project-local configuration").Key("feynman-mcp-local")
				})
				ui.Row().Style(style.Justify(style.End), style.Gap(portrait.Form.Gap)).Children(func() {
					portrait.SecondaryButton("Cancel", "Cancel adding MCP server").OnClick(func() {
						p.setMCPAddOpen(false)
					})
					portrait.ButtonWith("Add server", "Add MCP server to Feynman", portrait.ButtonSpec{
						Look: portrait.ActionPrimary, Size: portrait.Sizes.Regular,
						DisabledFunc: func() bool {
							_ = cliRev.Get()
							return s.cliBusy || mcpServerValidation(nameSig.Get(), transportErrorFn()) != ""
						},
					}).OnClick(func() {
						p.addMCPServer()
					})
				})
			})
		})
	})
}

func validatedInput(key, label string, value *ui.Signal[string], placeholder string, invalid func() bool) ui.Element {
	field := portrait.TextField(value, portrait.FieldSpec{Label: label, Placeholder: placeholder, Size: portrait.Form.Field, InvalidFunc: invalid})
	field.Frame().Key(key).Style(style.Width(style.Fill), style.MinWidth(0))
	return field.Frame()
}

func mcpTransportValidation(transport, serverURL, command string) string {
	if transport == "stdio" {
		if strings.TrimSpace(command) == "" {
			return "Enter a stdio command."
		}
		return ""
	}
	parsed, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "Enter a valid http:// or https:// URL with a host."
	}
	return ""
}

func mcpServerValidation(name, transportError string) string {
	if strings.TrimSpace(name) == "" {
		return "Enter a server name."
	}
	return transportError
}

func (p *panel) removeMCPServer(server feynman.CLIMCPServer) {
	s := p.state
	p.runSettingsUpdate(func() (func(), error) {
		result, err := p.host.CLIMCPRemove(p.window.Context(), s.root, server.Name, server.Scope == "project")
		rows, rowsErr := p.host.CLIMCPList(p.window.Context(), s.root)
		return func() {
			s.cliResult = firstNonEmpty(result.Summary, result.RawOutput)
			s.mcpServers = &rows
		}, errorsJoin(err, rowsErr)
	})
}

func (p *panel) addMCPServer() {
	root := p.state.root
	transport := p.serverTransport
	if transport == "" {
		transport = "http"
	}
	if mcpServerValidation(p.serverName, mcpTransportValidation(transport, p.serverURL, p.serverCommand)) != "" {
		return
	}
	inputValue := feynman.CLIMCPAddInput{
		Name:              strings.TrimSpace(p.serverName),
		Transport:         transport,
		URL:               strings.TrimSpace(p.serverURL),
		Headers:           splitLines(p.serverHeaders),
		BearerTokenEnvVar: strings.TrimSpace(p.serverBearerEnv),
		Command:           strings.TrimSpace(p.serverCommand),
		Args:              strings.Fields(p.serverArgs),
		Env:               splitLines(p.serverEnv),
		Cwd:               strings.TrimSpace(p.serverCwd),
		Exposure:          strings.TrimSpace(p.serverExposure),
		Description:       strings.TrimSpace(p.serverDescription),
		Local:             p.serverLocal,
	}
	p.runSettingsUpdate(func() (func(), error) {
		result, err := p.host.CLIMCPAdd(p.window.Context(), root, inputValue)
		rows, rowsErr := p.host.CLIMCPList(p.window.Context(), root)
		return func() {
			p.state.cliResult = firstNonEmpty(result.Summary, result.RawOutput)
			p.state.mcpServers = &rows
		}, errorsJoin(err, rowsErr)
	})
}
