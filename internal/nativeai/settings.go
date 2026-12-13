package nativeai

import (
	"os"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agentcli"
	"github.com/Bayern99/mark-go-go/internal/agentguide"
	"github.com/Bayern99/mark-go-go/internal/ipc"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	pageID    = "ai-integration"
	pageLabel = "External Agents"

	introNote     = "Connect an external agent to this window. A GenUI backend is not one: it signs in in Settings / Plugins / GenUI and only ever writes a document's reading view."
	introKeywords = "external agent genui backend"

	agentTitle       = "Agent"
	agentDescription = "Pick the harness you are connecting. The prompt and the connection follow the one you choose."
	agentKeywords    = "agent harness codex pi other"

	promptTitle    = "Copy prompt"
	promptKeywords = "prompt instructions copy"

	connectTitle    = "Copy connection"
	connectKeywords = "connect command copy"

	skillTitle    = "Skill"
	skillKeywords = "skill md instructions install copy"

	commandTitle    = "Command Line Tool"
	commandKeywords = "command cli markgogo install uninstall go build path"
	buildCommand    = "go build -o ~/.local/bin/markgogo ./cmd/markgogo"
	pathNote        = "Keep ~/.local/bin on your PATH."
	pathTitle       = "Install path"
	pathDescription = "Where a harness finds the command. Mark Go Go writes nothing else: no sudo, no /usr/local/bin, no shell profile."
	pathKeywords    = "path folder bin local"

	externalTitle       = "Allow external agents"
	externalDescription = "Listen on this app's own socket for the markgogo command and the agents you connect. Off until you turn it on."
	externalKeywords    = "external agents ipc socket enable listen"

	socketTitle    = "Socket"
	socketKeywords = "socket listen status ipc"

	callsTitle    = "Last external call"
	callsKeywords = "last call client source time agent"

	connectionTitle  = "Connection"
	advancedTitle    = "Advanced"
	advancedKeywords = "advanced"

	mcpTitle    = "MCP (stdio)"
	mcpNote     = "The shim forwards a client's standard input and output to the same socket, so a client that only speaks MCP over stdio needs this one line. It carries no port and no token."
	mcpKeywords = "mcp stdio shim configuration server"
)

type Channel struct {
	Listening func() bool
	LastCall  func() (source string, at time.Time, ok bool)
}

type panel struct {
	install  agentcli.Installer
	channel  Channel
	userData string
	settings workspace.Settings
	save     func(workspace.SettingsPatch) (workspace.Settings, error)

	harness      string
	advancedOpen bool
	message      string

	settingsSig *ui.Signal[workspace.Settings]
	harnessSig  *ui.Signal[string]
	advancedSig *ui.Signal[bool]
	messageSig  *ui.Signal[string]
	versionSig  *ui.Signal[uint64]
}

func (p *panel) ensureSignals() {
	if p.settingsSig == nil {
		p.settingsSig = ui.NewSignalFunc(p.settings, func(a, b workspace.Settings) bool {
			return a.ExternalIPC == b.ExternalIPC
		})
	}
	if p.harnessSig == nil {
		p.harnessSig = ui.NewSignal(p.harness)
	}
	if p.advancedSig == nil {
		p.advancedSig = ui.NewSignal(p.advancedOpen)
	}
	if p.messageSig == nil {
		p.messageSig = ui.NewSignal(p.message)
	}
	if p.versionSig == nil {
		p.versionSig = ui.NewSignal(uint64(0))
	}
}

func (p *panel) setSettings(next workspace.Settings) {
	p.settings = next
	if p.settingsSig != nil {
		p.settingsSig.Set(next)
	}
}

func (p *panel) setMessage(msg string) {
	p.message = msg
	if p.messageSig != nil {
		p.messageSig.Set(msg)
	}
}

func (p *panel) bump() {
	if p.versionSig != nil {
		p.versionSig.Set(p.versionSig.Peek() + 1)
	}
}

func Install(host *workspace.Service, channel Channel) func(*nativeui.Window) nativeui.Panels {
	return func(win *nativeui.Window) nativeui.Panels {
		p := &panel{
			install:  agentcli.Default(),
			channel:  channel,
			userData: host.UserDataDir(),
			harness:  agentguide.HarnessCodex,
		}
		p.settings, _ = host.GetSettings()
		p.save = host.SetSettings
		p.ensureSignals()
		workspace.SettingsChanged.Listen(win.Native(), func(next workspace.Settings) {
			p.setSettings(next)
		})
		return nativeui.Panels{Settings: []nativeui.SettingsPage{p.settingsPage()}}
	}
}

func (p *panel) settingsPage() nativeui.SettingsPage {
	p.ensureSignals()
	return nativeui.SettingsPage{
		ID: pageID, Section: "Workspace", Label: pageLabel,
		Icon: portrait.IconPlugs, Order: 220,
		Keywords: []string{"ai integration external agents external agent cli markgogo install ipc socket mcp skill prompt codex pi"},
		Dirty:    func() bool { return p.settingsSig.Get().ExternalIPC },
		Reset:    func() { p.setExternalIPC(false) },
		Draw:     p.drawSettingsPage,
	}
}

func (p *panel) drawSettingsPage(q nativeui.SettingsQuery) {
	p.ensureSignals()
	c := ui.Current()
	ui.Show(func() bool { return p.messageSig.Get() != "" }, func() {
		ui.Dynamic(func() {
			portrait.Alert(portrait.TokensOf(c).Tones.Danger, pageLabel, p.messageSig.Get())
		})
	})
	p.drawIntro(q)
	p.drawTasks(q)
	p.drawAdvanced(q)
}

func (p *panel) drawIntro(q nativeui.SettingsQuery) {
	if !q.Match(pageLabel, introNote, introKeywords) {
		return
	}
	portrait.Caption(introNote).Style(s.Width(s.Fill), s.MinWidth(0), s.Wrap(true))
}

func (p *panel) drawTasks(q nativeui.SettingsQuery) {
	c := ui.Current()
	initialSettings := p.settingsSig.Peek()
	initialCommand := p.command(portrait.ToneScale{})
	initialHarness := agentguide.HarnessByID(p.harnessSig.Peek())
	initialNote := p.externalNote(initialSettings)
	showExternal := q.Match(externalTitle, initialNote, externalKeywords)
	showAgent := q.Match(agentTitle, agentDescription, agentKeywords)
	showPrompt := q.Match(promptTitle, initialHarness.PromptSummary, promptKeywords)
	showCommand := q.Match(commandTitle, initialCommand.description, commandKeywords)
	if !showExternal && !showAgent && !showPrompt && !showCommand {
		return
	}

	onSig := ui.NewSignal(initialSettings.ExternalIPC)
	ui.Watch(func() bool { return p.settingsSig.Get().ExternalIPC }, func(v, _ bool) {
		if onSig.Peek() != v {
			onSig.Set(v)
		}
	})
	ui.Watch(onSig.Get, func(v, prev bool) {
		if v != prev && v != p.settingsSig.Peek().ExternalIPC {
			p.setExternalIPC(v)
			if p.settingsSig.Peek().ExternalIPC != v {
				onSig.Set(p.settingsSig.Peek().ExternalIPC)
			}
		}
	})
	ui.Watch(p.harnessSig.Get, func(v, _ string) {
		p.harness = v
	})

	externalNoteMemo := ui.NewMemo(func() string {
		return p.externalNote(p.settingsSig.Get())
	})

	options := make([]portrait.Option, 0, len(agentguide.Harnesses))
	for _, item := range agentguide.Harnesses {
		options = append(options, portrait.Option{Value: item.ID, Label: item.Name})
	}

	ui.Dynamic(func() {
		tok := portrait.TokensOf(c)
		note := externalNoteMemo.Get()
		harness := agentguide.HarnessByID(p.harnessSig.Get())
		_ = p.versionSig.Get()
		command := p.command(tok.Tones)
		installed := p.install.State() == agentcli.StateInstalled

		portrait.SettingsCardGroup(connectionTitle, func(rows *portrait.Rows) {
			if showExternal {
				rows.Row(portrait.RowSpec{Title: externalTitle, Description: note}, func() {
					portrait.Switch(onSig).Key("ai-external-ipc").Label(externalTitle)
				})
			}
			if showAgent {
				rows.Row(portrait.RowSpec{Title: agentTitle, Description: agentDescription}, func() {
					portrait.Select(p.harnessSig, options, portrait.SelectSpec{Label: agentTitle}).Key("ai-agent")
				})
			}
			if showPrompt {
				rows.Row(portrait.RowSpec{Title: promptTitle, Description: harness.PromptSummary}, func() {
					portrait.PrimaryButton("Copy prompt", "Copy the prompt for "+harness.Name).OnClick(func() {
						p.copy(c, "Copied prompt", agentguide.Prompt(harness.ID, ipc.SocketPath(p.userData)))
					})
				})
			}
			if showCommand {
				rows.Row(portrait.RowSpec{Title: commandTitle, Description: command.description, Stacked: !p.install.Shipped()}, func() {
					ui.Row().Style(s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
						portrait.SettingsStatus(command.status, command.tone)
						if installed {
							portrait.ButtonWith("Uninstall", "Uninstall the markgogo command", portrait.ButtonSpec{Look: portrait.ActionSecondary, DangerText: true}).OnClick(func() {
								p.removeCommand()
							})
							return
						}
						portrait.ButtonWith("Install", "Install the markgogo command", portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: !p.install.Shipped()}).OnClick(func() {
							p.addCommand()
						})
					})
					if !p.install.Shipped() {
						portrait.OutputBlock("Build command", buildCommand)
						portrait.Caption(pathNote).Style(s.Wrap(true))
					}
				})
			}
		})
	})
}

func (p *panel) drawAdvanced(q nativeui.SettingsQuery) {
	c := ui.Current()
	initialSettings := p.settingsSig.Peek()
	initialHarness := agentguide.HarnessByID(p.harnessSig.Peek())
	initialSkill := p.skill()
	initialSocket := p.socket(initialSettings, portrait.ToneScale{})
	initialCalls := p.calls()
	showAdvanced := q.Match(advancedTitle, "", advancedKeywords)
	showPath := q.Match(pathTitle, pathDescription, pathKeywords)
	showSocket := q.Match(socketTitle, initialSocket.description, socketKeywords)
	showCalls := q.Match(callsTitle, initialCalls, callsKeywords)
	showConnect := q.Match(connectTitle, initialHarness.Summary+" "+initialHarness.Connect, connectKeywords)
	showSkill := q.Match(skillTitle, initialSkill, skillKeywords)
	showMCP := q.Match(mcpTitle, mcpNote, mcpKeywords)
	if !showAdvanced && !showPath && !showSocket && !showCalls && !showConnect && !showSkill && !showMCP {
		return
	}
	open := p.advancedSig
	if q.Active() {
		p.advancedOpen = true
		open = ui.NewSignal(true)
	}
	ui.Watch(open.Get, func(v, _ bool) {
		p.advancedOpen = v
	})
	portrait.Disclosure(advancedTitle, open, portrait.DisclosureSpec{Instant: q.Active(), Flush: true}, func() {
		ui.Dynamic(func() {
			tok := portrait.TokensOf(c)
			settings := p.settingsSig.Get()
			harness := agentguide.HarnessByID(p.harnessSig.Get())
			_ = p.versionSig.Get()
			socket := p.socket(settings, tok.Tones)
			skill := p.skill()
			calls := p.calls()

			portrait.SettingsCardGroup(advancedTitle, func(rows *portrait.Rows) {
				if showPath {
					rows.Row(portrait.RowSpec{Title: pathTitle, Description: pathDescription, Stacked: true}, func() {
						ui.Text(shortPath(p.install.Path())).Style(
							portrait.Type.CodeSmall.Attr(),
							portrait.ColorStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Ink2 }),
							s.Wrap(true),
						).Selectable()
					})
				}
				if showSocket {
					description := socket.description
					if settings.ExternalIPC && !p.listening() && (!q.Active() || q.Matches(externalTitle, p.externalNote(settings), externalKeywords)) {
						description = "The folder and the socket belong to your user alone."
					}
					rows.Row(portrait.RowSpec{Title: socketTitle, Description: description, Stacked: true}, func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
							portrait.SettingsStatus(socket.status, socket.tone)
							ui.Text(shortPath(ipc.SocketPath(p.userData))).Style(
								portrait.Type.CodeSmall.Attr(),
								portrait.ColorStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Ink2 }),
							).Selectable()
						})
					})
				}
				if showCalls {
					rows.Row(portrait.RowSpec{Title: callsTitle, Description: calls}, nil)
				}
				if showConnect {
					rows.Row(portrait.RowSpec{Title: connectTitle, Description: harness.Summary}, func() {
						portrait.ButtonWith("Copy", "Copy what connects "+harness.Name, portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, Leading: portrait.IconCopy}).OnClick(func() {
							p.copy(c, "Copied connection", harness.Connect)
						})
					})
				}
				if showSkill {
					rows.Row(portrait.RowSpec{Title: skillTitle, Description: skill}, func() {
						ui.Row().Style(s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
							portrait.SecondaryButton("Install SKILL.md", "Install SKILL.md").OnClick(func() {
								p.installSkill()
							})
							portrait.ButtonWith("Copy", "Copy SKILL.md", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, Leading: portrait.IconCopy}).OnClick(func() {
								p.copy(c, "Copied SKILL.md", agentguide.Skill())
							})
						})
					})
				}
				if showMCP {
					rows.Row(portrait.RowSpec{Title: mcpTitle, Description: mcpNote, Stacked: true}, func() {
						portrait.OutputBlock("MCP configuration", agentguide.MCPConfig)
					})
				}
			})
		})
	}).Key("ai-advanced")
}

type commandState struct {
	status, description string
	tone                portrait.Tone
}

func (p *panel) command(tones portrait.ToneScale) commandState {
	state := p.install.State()
	switch {
	case !p.install.Shipped():
		return commandState{
			status: "Not in this build", tone: tones.Warning,
			description: "This build does not carry the markgogo command. Build it from a checkout of github.com/Bayern99/mark-go-go.",
		}
	case state == agentcli.StateInstalled:
		return commandState{
			status: "Installed", tone: tones.Success,
			description: "Linked from this app into your own bin folder.",
		}
	case state == agentcli.StateForeign:
		return commandState{
			status: "In the way", tone: tones.Warning,
			description: "Another program's markgogo is at this path. Mark Go Go leaves it alone; remove it yourself to install this app's command.",
		}
	default:
		return commandState{
			status: "Not installed", tone: tones.Neutral,
			description: "Link the markgogo command this app carries into your own bin folder, so a harness can run it.",
		}
	}
}

func (p *panel) externalNote(settings workspace.Settings) string {
	socket := p.socket(settings, portrait.ToneScale{})
	if settings.ExternalIPC && !p.listening() {
		return socket.status + ". " + socket.description
	}
	return externalDescription
}

type socketState struct {
	status, description string
	tone                portrait.Tone
}

func (p *panel) socket(settings workspace.Settings, tones portrait.ToneScale) socketState {
	if p.listening() {
		return socketState{
			status: "Listening", tone: tones.Success,
			description: "Answering below. The folder and the socket belong to your user alone.",
		}
	}
	if settings.ExternalIPC {
		return socketState{
			status: "Not answering", tone: tones.Warning,
			description: "The switch is on, but nothing answers on the socket. Another copy of Mark Go Go may already be listening; quit it, then switch this off and on again.",
		}
	}
	return socketState{
		status: "Off", tone: tones.Neutral,
		description: "Not listening. The switch above opens it.",
	}
}

func (p *panel) calls() string {
	if p.channel.LastCall != nil {
		if source, at, ok := p.channel.LastCall(); ok {
			return source + " · " + at.UTC().Format("2006-01-02 15:04 UTC")
		}
	}
	return "No external agent has used the socket since Mark Go Go started."
}

func (p *panel) listening() bool {
	return p.channel.Listening != nil && p.channel.Listening()
}

func (p *panel) skill() string {
	path := agentguide.SkillPath(p.userData)
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return "Written to " + shortPath(path) + ". Copy it into the place your harness reads skills from."
	}
	return "Writes SKILL.md into Mark Go Go's own folder; Mark Go Go does not write into another program's configuration."
}

func (p *panel) addCommand() {
	if err := p.install.Install(); err != nil {
		p.setMessage(err.Error())
		return
	}
	p.setMessage("")
	p.bump()
}

func (p *panel) removeCommand() {
	if err := p.install.Uninstall(); err != nil {
		p.setMessage(err.Error())
		return
	}
	p.setMessage("")
	p.bump()
}

func (p *panel) setExternalIPC(on bool) {
	if p.save == nil {
		p.setMessage("Mark Go Go cannot save this setting.")
		return
	}
	next, err := p.save(workspace.SettingsPatch{ExternalIPC: &on})
	if err != nil {
		p.setMessage(err.Error())
		return
	}
	p.setSettings(next)
	p.setMessage("")
}

func (p *panel) installSkill() {
	if _, err := agentguide.InstallSkill(p.userData); err != nil {
		p.setMessage(err.Error())
		return
	}
	p.setMessage("")
	p.bump()
}

func (p *panel) copy(c *ui.Context, title, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	c.WriteClipboard(text)
	portrait.Notify(portrait.ToastSpec{ID: pageID + "-" + title, Tone: portrait.TokensOf(c).Tones.Success, Title: title})
}

func shortPath(path string) string {
	if path == "" {
		return "Not set"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	return strings.Replace(path, home+string(os.PathSeparator), "~"+string(os.PathSeparator), 1)
}
