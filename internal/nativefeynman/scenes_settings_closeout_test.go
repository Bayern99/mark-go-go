package nativefeynman

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func settingsCloseoutScenes(audit bool) []shellScene {
	openAdvanced := func(app *ui.Tester) { _ = app.Click("Advanced") }
	scrollAdvanced := func(app *ui.Tester) {
		openAdvanced(app)
		app.Advance(time.Second)
		if content, ok := app.AccessNamed("Settings content"); ok {
			app.Scroll(ui.Point{X: content.Bounds.X + content.Bounds.W/2, Y: content.Bounds.Y + content.Bounds.H/2}, 0, 460)
		}
	}
	pages := []shellScene{
		{name: "general", settings: "general", witness: []string{"Default navigation view", "Default view"}},
		{name: "appearance", settings: "appearance", witness: []string{"Theme", "Wu Xing Space", "Space: Metal–Water"}},
		{name: "settings_external_agents_default", settings: "ai-integration", witness: []string{"Copy prompt", "Command Line Tool"}},
		{name: "plugins", settings: "plugins", witness: []string{"Configure Feynman Research", "Configure GenUI"}},
		{name: "feynman_models", settings: "models", witness: []string{"Feynman sections", "Service tier"}},
		{name: "settings_genui_custom", settings: "genui", witness: []string{"Agent command", "Save command", "Arguments"}},
		{name: "general_narrow", width: 560, height: 720, settings: "general", witness: []string{"Settings category", "Search settings", "Default view"}},
	}
	var scenes []shellScene
	for _, space := range []string{"JiaWood", "BingFire", "WuEarth", "MetalWater"} {
		for _, dark := range []bool{false, true} {
			if audit && !(space == "JiaWood" && !dark) {
				continue
			}
			scenes = appendSettingsLooks(scenes, pages, space, dark)
		}
	}
	extra := []shellScene{
		{name: "editor", settings: "editor", witness: []string{"Reading line width", "Line numbers"}},
		{name: "shortcuts", settings: "shortcuts", witness: []string{"Keyboard shortcuts"}},
		{name: "export", settings: "export", witness: []string{"Paper size", "Pandoc path"}},
		{name: "diagnostics", settings: "diagnostics", witness: []string{"Preferences file", "Reset all settings"}},
		{name: "feynman_general", settings: "plugins/feynman/general", witness: []string{"Show research panel"}},
		{name: "feynman_search", settings: "search", witness: []string{"Search provider"}},
		{name: "feynman_mcp", settings: "mcp", witness: []string{"library-catalogue"}},
		{name: "feynman_packages", settings: "packages", witness: []string{"Package name"}},
		{name: "feynman_diagnostics", settings: "plugins/feynman/diagnostics", witness: []string{"Run feynman doctor"}},
		{name: "feynman_narrow", width: 560, height: 720, settings: "models", witness: []string{"Settings category", "Feynman section", "Service tier"}},
		{name: "settings_genui_default", settings: "genui", witness: []string{"Backend", "Test & Refresh"}},
		{name: "settings_external_agents_advanced", settings: "ai-integration", act: openAdvanced, witness: []string{"Install path", "MCP (stdio)"}},
		{name: "settings_external_agents_advanced_lower", settings: "ai-integration", act: scrollAdvanced, witness: []string{"Install path", "MCP (stdio)"}},
		{name: "search_results", settings: "plugins", act: func(app *ui.Tester) {
			app.Key(0, ui.KeySlash)
			app.Type("default")
		}, witness: []string{"Search results", "Default navigation view", "Default view"}},
	}
	scenes = appendSettingsLooks(scenes, extra, "JiaWood", false)
	if !audit {
		scenes = appendSettingsLooks(scenes, extra, "MetalWater", true)
	}
	return scenes
}

func appendSettingsLooks(scenes, pages []shellScene, space string, dark bool) []shellScene {
	suffix := "_light"
	if dark {
		suffix = "_dark"
	}
	for _, sc := range pages {
		sc.name += "_" + space + suffix
		sc.mode, sc.space, sc.dark, sc.feynman = "preview", space, dark, true
		if sc.width == 0 {
			sc.width, sc.height = 1280, 820
		}
		if strings.HasPrefix(sc.name, "feynman_") {
			sc.research = sceneFeynmanDetail
		}
		scenes = append(scenes, sc)
	}
	return scenes
}
