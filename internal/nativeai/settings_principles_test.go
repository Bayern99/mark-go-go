package nativeai

import (
	"os"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/agentguide"
	"github.com/Bayern99/mark-go-go/internal/ipc"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestExternalAgentsHidesPathsAndConfigUntilAdvancedExpands(t *testing.T) {
	cases := []struct {
		name      string
		setup     func(t *testing.T, p *panel)
		installed bool
	}{
		{
			name: "ready_installed_listening",
			setup: func(t *testing.T, p *panel) {
				if err := p.install.Install(); err != nil {
					t.Fatal(err)
				}
				p.settings.ExternalIPC = true
			},
			installed: true,
		},
		{
			name:  "not_installed_off",
			setup: func(*testing.T, *panel) {},
		},
		{
			name: "foreign_binary",
			setup: func(t *testing.T, p *panel) {
				if err := os.MkdirAll(p.install.Dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p.install.Path(), []byte("#!/bin/sh\necho foreign\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "ipc_enabled_not_answering",
			setup: func(t *testing.T, p *panel) {
				if err := p.install.Install(); err != nil {
					t.Fatal(err)
				}
				p.settings.ExternalIPC = true
				p.channel.Listening = func() bool { return false }
			},
			installed: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := testPanel(t)
			tc.setup(t, p)
			app := pageTesterSize(p, "", 960, 1800)

			installPath := shortPath(p.install.Path())
			socketPath := shortPath(ipc.SocketPath(p.userData))
			hidden := []string{installPath, socketPath, agentguide.MCPConfig}

			uitest.HiddenBehindDisclosure(t, app, ui.Rect{}, "Advanced", portrait.Motion.Expand, hidden...)
			if tc.installed {
				uitest.NoVisibleStrings(t, app, ui.Rect{}, buildCommand)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestExternalAgentsRepeatsNoActionOrFailureReason(t *testing.T) {
	cases := []struct {
		name           string
		expandAdvanced bool
		setup          func(t *testing.T, p *panel)
		actionAllow    []uitest.RepeatAllow
	}{
		{
			name: "ready_collapsed",
			setup: func(t *testing.T, p *panel) {
				if err := p.install.Install(); err != nil {
					t.Fatal(err)
				}
				p.settings.ExternalIPC = true
			},
		},
		{
			name:           "ready_advanced_expanded",
			expandAdvanced: true,
			setup: func(t *testing.T, p *panel) {
				if err := p.install.Install(); err != nil {
					t.Fatal(err)
				}
				p.settings.ExternalIPC = true
			},
			actionAllow: []uitest.RepeatAllow{{
				Role:          ui.RoleButton,
				Label:         "Copy",
				ContainerRole: ui.RoleGroup,
				Containers:    []string{"Copy connection", "Skill", "MCP (stdio)"},
			}},
		},
		{
			name:  "not_installed_collapsed",
			setup: func(*testing.T, *panel) {},
		},
		{
			name: "not_answering_collapsed",
			setup: func(t *testing.T, p *panel) {
				if err := p.install.Install(); err != nil {
					t.Fatal(err)
				}
				p.settings.ExternalIPC = true
				p.channel.Listening = func() bool { return false }
			},
		},
		{
			name:           "not_answering_advanced_expanded",
			expandAdvanced: true,
			setup: func(t *testing.T, p *panel) {
				if err := p.install.Install(); err != nil {
					t.Fatal(err)
				}
				p.settings.ExternalIPC = true
				p.channel.Listening = func() bool { return false }
			},
			actionAllow: []uitest.RepeatAllow{{
				Role:          ui.RoleButton,
				Label:         "Copy",
				ContainerRole: ui.RoleGroup,
				Containers:    []string{"Copy connection", "Skill", "MCP (stdio)"},
			}},
		},
		{
			name: "unshipped_build",
			setup: func(_ *testing.T, p *panel) {
				p.install.Source = ""
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := testPanel(t)
			tc.setup(t, p)
			app := pageTesterSize(p, "", 960, 1800)
			if tc.expandAdvanced {
				openAdvanced(t, app)
			}

			uitest.NoRepeatedActions(t, app, ui.Rect{}, tc.actionAllow...)
			uitest.NoRepeatedText(t, app, ui.Rect{})
			uitest.NoRepeatedReasonGroups(t, app, ui.Rect{},
				[]string{"Another copy of Mark Go Go may already be listening"},
				[]string{"This build does not carry the markgogo command"},
				[]string{"Another program's markgogo is at this path"},
				[]string{"No external agent has used the socket"},
			)
			uitest.AssertReactiveClean(t, app)
		})
	}
}
