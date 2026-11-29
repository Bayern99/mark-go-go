package nativeai

import (
	"github.com/Bayern99/mark-go-go/internal/agentguide"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

func SceneSettingsPage() nativeui.SettingsPage {
	p := &panel{harness: agentguide.HarnessCodex, settings: workspace.DefaultSettings()}
	return p.settingsPage()
}
