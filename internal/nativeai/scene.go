package nativeai

import (
	"github.com/Bayern99/mark-go-go/internal/agentcli"
	"github.com/Bayern99/mark-go-go/internal/agentguide"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

type SceneSettingsState struct {
	Install     agentcli.Installer
	Channel     Channel
	UserDataDir string
	Settings    workspace.Settings
	Harness     string
}

func SceneSettingsPage() nativeui.SettingsPage {
	return SceneSettings(SceneSettingsState{Settings: workspace.DefaultSettings()})
}

func SceneSettings(state SceneSettingsState) nativeui.SettingsPage {
	harness := state.Harness
	if harness == "" {
		harness = agentguide.HarnessCodex
	}
	p := &panel{
		install:  state.Install,
		channel:  state.Channel,
		userData: state.UserDataDir,
		settings: state.Settings,
		harness:  harness,
	}
	return p.settingsPage()
}
