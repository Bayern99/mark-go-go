package nativeai

import (
	"github.com/Bayern99/mark-go-go/internal/agentguide"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

// SceneSettingsPage is the External Agents settings page drawn by the same
// code as the installed page, for the acceptance scenes.
func SceneSettingsPage() nativeui.SettingsPage {
	p := &panel{harness: agentguide.HarnessCodex, settings: workspace.DefaultSettings()}
	return p.settingsPage()
}
