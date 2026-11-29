// Package nativeai is Settings / External Agents: what an external agent can
// use, how to install the markgogo command, and how to connect a harness.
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

	advancedTitle    = "Advanced"
	advancedKeywords = "advanced"

	mcpTitle    = "MCP (stdio)"
	mcpNote     = "The shim forwards a client's standard input and output to the same socket, so a client that only speaks MCP over stdio needs this one line. It carries no port and no token."
	mcpKeywords = "mcp stdio shim configuration server"
)

// Channel reports this app's local socket the way the page shows it.
type Channel struct {
	// Listening reports whether the app answers on its socket now.
	Listening func() bool
	// LastCall reports the most recent request the socket answered: the client
	// that sent it and when. ok is false when nothing has called yet.
	LastCall func() (source string, at time.Time, ok bool)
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
}

// Install registers the page in every window of the app.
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
		workspace.SettingsChanged.Listen(win.Native(), func(next workspace.Settings) {
			p.settings = next
		})
		return nativeui.Panels{Settings: []nativeui.SettingsPage{p.settingsPage()}}
	}
}

func (p *panel) settingsPage() nativeui.SettingsPage {
	return nativeui.SettingsPage{
		ID: pageID, Section: "Workspace", Label: pageLabel,
		Icon: portrait.IconPlugs, Order: 220,
		Keywords: []string{"ai integration external agents external agent cli markgogo install ipc socket mcp skill prompt codex pi"},
		Dirty:    func() bool { return p.settings.ExternalIPC },
		Reset:    func() { p.setExternalIPC(false) },
		Draw:     p.drawSettingsPage,
	}
}

func (p *panel) drawSettingsPage(c *ui.Context, q nativeui.SettingsQuery) {
	if p.message != "" {
		portrait.Alert(c, portrait.Tones.Danger, pageLabel, p.message)
	}
	p.drawIntro(c, q)
	p.drawTasks(c, q)
	p.drawAdvanced(c, q)
}

func (p *panel) drawIntro(c *ui.Context, q nativeui.SettingsQuery) {
	if !q.Match(pageLabel, introNote, introKeywords) {
		return
	}
	portrait.Caption(c, introNote).FillWidth().MinWidth(0).Wrap()
}

func (p *panel) drawTasks(c *ui.Context, q nativeui.SettingsQuery) {
	command := p.command()
	harness := agentguide.HarnessByID(p.harness)
	externalNote := p.externalNote()
	showExternal := q.Match(externalTitle, externalNote, externalKeywords)
	showAgent := q.Match(agentTitle, agentDescription, agentKeywords)
	showPrompt := q.Match(promptTitle, harness.PromptSummary, promptKeywords)
	showCommand := q.Match(commandTitle, command.description, commandKeywords)
	if !showExternal && !showAgent && !showPrompt && !showCommand {
		return
	}
	portrait.SettingsCardGroup(c, "", func(rows *portrait.Rows) {
		if showExternal {
			rows.Row(portrait.RowSpec{Title: externalTitle, Description: externalNote}, func() {
				on := p.settings.ExternalIPC
				if portrait.Switch(c.Key("ai-external-ipc"), &on).Label(externalTitle).Changed() {
					p.setExternalIPC(on)
				}
			})
		}
		if showAgent {
			rows.Row(portrait.RowSpec{Title: agentTitle, Description: agentDescription}, func() {
				options := make([]portrait.Option, 0, len(agentguide.Harnesses))
				for _, item := range agentguide.Harnesses {
					options = append(options, portrait.Option{Value: item.ID, Label: item.Name})
				}
				portrait.Select(c.Key("ai-agent"), &p.harness, options, portrait.SelectSpec{Label: agentTitle})
			})
		}
		if showPrompt {
			rows.Row(portrait.RowSpec{Title: promptTitle, Description: harness.PromptSummary}, func() {
				if portrait.PrimaryButton(c, "Copy prompt", "Copy the prompt for "+harness.Name).Clicked() {
					p.copy(c, "Copied prompt", agentguide.Prompt(harness.ID, ipc.SocketPath(p.userData)))
				}
			})
		}
		if showCommand {
			installed := p.install.State() == agentcli.StateInstalled
			rows.Row(portrait.RowSpec{Title: commandTitle, Description: command.description, Stacked: !p.install.Shipped()}, func() {
				ui.Row(c).Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
					portrait.SettingsStatus(c, command.status, command.tone)
					if installed {
						if portrait.ButtonWith(c, "Uninstall", "Uninstall the markgogo command", portrait.ButtonSpec{Look: portrait.ActionSecondary, DangerText: true}).Clicked() {
							p.removeCommand()
						}
						return
					}
					install := portrait.ButtonWith(c, "Install", "Install the markgogo command", portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: !p.install.Shipped()})
					if install.Clicked() {
						p.addCommand()
					}
				})
				if !p.install.Shipped() {
					portrait.OutputBlock(c, "Build command", buildCommand)
					portrait.Caption(c, pathNote).Wrap()
				}
			})
		}
	})
}

func (p *panel) drawAdvanced(c *ui.Context, q nativeui.SettingsQuery) {
	harness := agentguide.HarnessByID(p.harness)
	skill := p.skill()
	socket := p.socket()
	calls := p.calls()
	showAdvanced := q.Match(advancedTitle, "", advancedKeywords)
	showPath := q.Match(pathTitle, pathDescription, pathKeywords)
	showSocket := q.Match(socketTitle, socket.description, socketKeywords)
	showCalls := q.Match(callsTitle, calls, callsKeywords)
	showConnect := q.Match(connectTitle, harness.Summary+" "+harness.Connect, connectKeywords)
	showSkill := q.Match(skillTitle, skill, skillKeywords)
	showMCP := q.Match(mcpTitle, mcpNote, mcpKeywords)
	if !showAdvanced && !showPath && !showSocket && !showCalls && !showConnect && !showSkill && !showMCP {
		return
	}
	if q.Active() {
		p.advancedOpen = true
	}
	portrait.Disclosure(c.Key("ai-advanced"), advancedTitle, &p.advancedOpen, portrait.DisclosureSpec{Instant: q.Active(), Flush: true}, func() {
		portrait.SettingsCardGroup(c, "", func(rows *portrait.Rows) {
			if showPath {
				rows.Row(portrait.RowSpec{Title: pathTitle, Description: pathDescription, Stacked: true}, func() {
					portrait.Type.CodeSmall.Apply(ui.Text(c, shortPath(p.install.Path()))).TextColor(portrait.Colors.Ink2).Selectable().Wrap()
				})
			}
			if showSocket {
				rows.Row(portrait.RowSpec{Title: socketTitle, Description: socket.description, Stacked: true}, func() {
					ui.Row(c).FillWidth().Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
						portrait.SettingsStatus(c, socket.status, socket.tone)
						portrait.Type.CodeSmall.Apply(ui.Text(c, shortPath(ipc.SocketPath(p.userData)))).TextColor(portrait.Colors.Ink2).Selectable()
					})
				})
			}
			if showCalls {
				rows.Row(portrait.RowSpec{Title: callsTitle, Description: calls}, nil)
			}
			if showConnect {
				rows.Row(portrait.RowSpec{Title: connectTitle, Description: harness.Summary}, func() {
					if portrait.ButtonWith(c, "Copy", "Copy what connects "+harness.Name, portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, Leading: portrait.IconCopy}).Clicked() {
						p.copy(c, "Copied connection", harness.Connect)
					}
				})
			}
			if showSkill {
				rows.Row(portrait.RowSpec{Title: skillTitle, Description: skill}, func() {
					ui.Row(c).Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
						if portrait.SecondaryButton(c, "Install SKILL.md", "Install SKILL.md").Clicked() {
							p.installSkill()
						}
						if portrait.ButtonWith(c, "Copy", "Copy SKILL.md", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, Leading: portrait.IconCopy}).Clicked() {
							p.copy(c, "Copied SKILL.md", agentguide.Skill())
						}
					})
				})
			}
			if showMCP {
				rows.Row(portrait.RowSpec{Title: mcpTitle, Description: mcpNote, Stacked: true}, func() {
					portrait.OutputBlock(c, "MCP configuration", agentguide.MCPConfig)
				})
			}
		})
	})
}

// command is the state of the markgogo command the page describes.
type commandState struct {
	status, description string
	tone                portrait.Tone
}

func (p *panel) command() commandState {
	state := p.install.State()
	switch {
	case !p.install.Shipped():
		return commandState{
			status: "Not in this build", tone: portrait.Tones.Warning,
			description: "This build does not carry the markgogo command. Build it from a checkout of github.com/Bayern99/mark-go-go.",
		}
	case state == agentcli.StateInstalled:
		return commandState{
			status: "Installed", tone: portrait.Tones.Success,
			description: "Linked from this app into your own bin folder.",
		}
	case state == agentcli.StateForeign:
		return commandState{
			status: "In the way", tone: portrait.Tones.Warning,
			description: "Another program's markgogo is at this path. Mark Go Go leaves it alone; remove it yourself to install this app's command.",
		}
	default:
		return commandState{
			status: "Not installed", tone: portrait.Tones.Neutral,
			description: "Link the markgogo command this app carries into your own bin folder, so a harness can run it.",
		}
	}
}

func (p *panel) externalNote() string {
	socket := p.socket()
	if p.settings.ExternalIPC && !p.listening() {
		return socket.status + ". " + socket.description
	}
	return externalDescription
}

// socket is what the page says about the local channel now.
type socketState struct {
	status, description string
	tone                portrait.Tone
}

func (p *panel) socket() socketState {
	if p.listening() {
		return socketState{
			status: "Listening", tone: portrait.Tones.Success,
			description: "Answering below. The folder and the socket belong to your user alone.",
		}
	}
	if p.settings.ExternalIPC {
		return socketState{
			status: "Not answering", tone: portrait.Tones.Warning,
			description: "The switch is on, but nothing answers on the socket. Another copy of Mark Go Go may already be listening; quit it, then switch this off and on again.",
		}
	}
	return socketState{
		status: "Off", tone: portrait.Tones.Neutral,
		description: "Not listening. The switch above opens it.",
	}
}

// calls describes the last external request, or says nobody has called yet.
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
		p.message = err.Error()
		return
	}
	p.message = ""
}

func (p *panel) removeCommand() {
	if err := p.install.Uninstall(); err != nil {
		p.message = err.Error()
		return
	}
	p.message = ""
}

func (p *panel) setExternalIPC(on bool) {
	if p.save == nil {
		p.message = "Mark Go Go cannot save this setting."
		return
	}
	next, err := p.save(workspace.SettingsPatch{ExternalIPC: &on})
	if err != nil {
		p.message = err.Error()
		return
	}
	p.settings, p.message = next, ""
}

func (p *panel) installSkill() {
	if _, err := agentguide.InstallSkill(p.userData); err != nil {
		p.message = err.Error()
		return
	}
	p.message = ""
}

// copy puts text on the clipboard and says so; an empty harness line copies
// nothing.
func (p *panel) copy(c *ui.Context, title, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	c.WriteClipboard(text)
	portrait.Notify(c, portrait.ToastSpec{ID: pageID + "-" + title, Tone: portrait.Tones.Success, Title: title})
}

// shortPath names a path under the home folder with a ~, so a long library
// path stays readable in a row.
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
