package nativefeynman

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/nativereview"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func scenePlateStore() *plates.Store {
	dir := filepath.Join("..", "..", "resources", "plates")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil
	}
	return plates.NewFromResources(dir)
}

type shellScene struct {
	name          string
	width, height int
	feynman       bool
	empty         bool
	mode          string
	space         string
	dark          bool
	dialog        string
	settings      string
	witness       []string
	act           func(*ui.Tester)
	actSource     func(*ui.Tester, *nativeeditor.Document)
	research      func(*panel)
	document      string
}

func sceneActions(state *nativeui.ShellState) nativeui.Actions {
	return nativeui.Actions{
		Activate: func(id string) {
			m := state.PeekModel()
			m.Workspace.ActiveID = id
			state.Apply(m)
		},
		SetSpace: func(name string) {
			m := state.PeekModel()
			m.Spaces = map[string]string{m.Workspace.Root: name}
			state.Apply(m)
		},
		SetAppearance: func(a portrait.Appearance) {
			m := state.PeekModel()
			m.Appearance = a
			state.Apply(m)
		},
		SetMode: func(mode string) {
			m := state.PeekModel()
			for i := range m.Workspace.Documents {
				if m.Workspace.Documents[i].ID == m.Workspace.ActiveID {
					m.Workspace.Documents[i].ViewMode = mode
				}
			}
			state.Apply(m)
		},
		Filter: func(q string) {
			m := state.PeekModel()
			m.Search.Query = q
			state.Apply(m)
		},
	}
}

func loadReadmeFixture(t *testing.T) (string, string) {
	t.Helper()
	root := filepath.Join("..", "testdata", "readme")
	md, err := os.ReadFile(filepath.Join(root, "kissaten.md"))
	if err != nil {
		t.Fatal(err)
	}
	view, err := os.ReadFile(filepath.Join(root, "kissaten.md.genui.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(md), string(view)
}

func readmeSceneModel() nativeui.Model {
	m := sceneModel(false, "genui")
	root := "/Users/ada/Field Notes"
	path := root + "/Essays/Kissaten.md"
	m.GenUI = true
	m.Crumbs = workspace.Breadcrumbs(root, path)
	for i := range m.Workspace.Documents {
		if m.Workspace.Documents[i].ID == "a" {
			m.Workspace.Documents[i].Name = "Kissaten.md"
			m.Workspace.Documents[i].Path = path
			m.Workspace.Documents[i].ViewMode = "genui"
		}
	}
	for i := range m.Navigation.Entries {
		if m.Navigation.Entries[i].DocumentID == "a" {
			m.Navigation.Entries[i].Name = "Kissaten.md"
			m.Navigation.Entries[i].Path = path
		}
	}
	return m
}

func readmeScenes() []shellScene {
	return []shellScene{
		{
			name: "hero-genui", width: 1280, height: 820, mode: "genui", space: "JiaWood",
			witness: []string{"Kissaten", "Time is the product", "Independent shops, 2023", "Generate"},
		},
		{
			name: "genui-source", width: 1280, height: 820, mode: "genui", space: "JiaWood",
			witness: []string{"Independent shops, 2023", "Open in Markdown", "Source preview: Shops by prefecture"},
			act: func(app *ui.Tester) {
				if title, ok := app.Find("Independent shops, 2023"); ok {
					app.MoveTo(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H/2})
				}
				app.Frame()
				_ = app.Click("Shops by prefecture")
			},
		},
		{
			name: "focus-reading", width: 1280, height: 820, mode: "read", space: "JiaWood",
			witness: []string{"Markdown reader", "Read", "Toggle focus"},
			actSource: func(app *ui.Tester, source *nativeeditor.Document) {
				source.SetFocusMode(true)
				raw := source.Source()
				if idx := strings.Index(raw, "They sell time"); idx >= 0 {
					pos := len(utf16.Encode([]rune(raw[:idx])))
					_ = source.SelectUTF16(pos, pos)
					app.Frame()
					if r, ok := source.RectUTF16(pos); ok {
						if field, found := app.AccessByRole(ui.RoleTextField, "Markdown reader"); found {
							app.ClickAt(ui.Point{X: field.Bounds.X + r.X + 8, Y: field.Bounds.Y + r.Y + r.H/2})
						}
					}
				}
			},
		},
		{
			name: "feynman-review", width: 1280, height: 820, feynman: true, mode: "preview", space: "JiaWood",
			witness: []string{"Change proposals", "Accept hunk", "Apply decisions"},
		},
		{
			name: "appearance-spaces", width: 1280, height: 820, mode: "preview", space: "JiaWood", settings: "appearance",
			witness: []string{"Theme", "Wu Xing Space", "Space: Jia Wood"},
		},
	}
}

func sceneList() []shellScene {
	return []shellScene{
		{name: "main", width: 1280, height: 820, mode: "preview"},
		{name: "agent", width: 1440, height: 900, feynman: true, mode: "preview"},
		{name: "markdown", width: 1280, height: 820, mode: "markdown"},
		{name: "outline", width: 1280, height: 820, mode: "preview", act: func(app *ui.Tester) { _ = app.Click("Outline") }},
		{name: "sidebar_hidden", width: 1280, height: 820, mode: "preview", act: func(app *ui.Tester) { app.Key(ui.Cmd, ui.Key0) }},
		{name: "command_bar", width: 1280, height: 820, mode: "preview", act: func(app *ui.Tester) { app.Key(ui.Cmd, ui.KeyK) }},
		{name: "command_search", width: 1280, height: 820, mode: "preview", act: func(app *ui.Tester) {
			app.Key(ui.Cmd, ui.KeyK)
			app.Type("sh")
			app.Key(0, ui.KeyDown)
		}},
		{name: "narrow", width: 560, height: 720, mode: "preview"},
		{name: "narrow_drawer", width: 560, height: 720, mode: "preview", act: func(app *ui.Tester) { _ = app.Click("Show navigation") }},
		{name: "welcome", width: 1280, height: 820, empty: true, mode: "preview"},
		{name: "settings_general_fiveelements_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "FiveElements", act: openSettingsScene("general")},
		{name: "settings_general_jiawood_dark", width: 1440, height: 900, feynman: true, mode: "preview", space: "JiaWood", dark: true, act: openSettingsScene("general")},
		{name: "document_tree_command_fiveelements_light", width: 1280, height: 820, mode: "preview", space: "FiveElements", act: func(app *ui.Tester) { app.Key(ui.Cmd, ui.KeyK) }},
		{name: "document_tree_command_jiawood_dark", width: 1280, height: 820, mode: "preview", space: "JiaWood", dark: true, act: func(app *ui.Tester) { app.Key(ui.Cmd, ui.KeyK) }},
	}
}

func openSettingsScene(category string) func(*ui.Tester) {
	return func(app *ui.Tester) {
		app.Key(ui.Cmd, ui.KeyComma)
		app.Frame()
		switch category {
		case "Models & Providers", "Search & Papers", "MCP Servers", "Packages":
			_ = app.Click("Plugins")
			app.Frame()
			_ = app.Click("Configure Feynman Research")
			app.Frame()
		case "GenUI":
			_ = app.Click("Plugins")
			app.Frame()
			_ = app.Click("Configure GenUI")
			app.Frame()
			return
		}
		if category != "" && category != "general" {
			_ = app.Click(category)
		}
	}
}

func pluginPageScenes() []shellScene {
	sizes := []struct {
		suffix        string
		width, height int
	}{{"1280", 1280, 820}, {"720", 720, 820}}
	var scenes []shellScene
	for _, size := range sizes {
		scenes = append(scenes,
			shellScene{name: "plugins_list_" + size.suffix, width: size.width, height: size.height, mode: "preview", space: "JiaWood", settings: "plugins", witness: []string{"GenUI", "Configure GenUI"}},
			shellScene{name: "settings_genui_ready_" + size.suffix, width: size.width, height: size.height, mode: "preview", space: "JiaWood", settings: "genui", witness: []string{"Back to Plugins"}},
			shellScene{name: "settings_genui_unset_" + size.suffix, width: size.width, height: size.height, mode: "preview", space: "JiaWood", settings: "genui", witness: []string{"Back to Plugins", "Set up GenUI"}},
			shellScene{name: "settings_genui_missing_" + size.suffix, width: size.width, height: size.height, mode: "preview", space: "JiaWood", settings: "genui", witness: []string{"Back to Plugins", "Set up GenUI"}},
			shellScene{name: "settings_feynman_missing_" + size.suffix, width: size.width, height: size.height, feynman: true, mode: "preview", space: "JiaWood", settings: "plugins/feynman/models", research: sceneFeynmanMissing, witness: []string{"Back to Plugins", "Feynman CLI is not installed"}},
			shellScene{name: "settings_feynman_no_models_" + size.suffix, width: size.width, height: size.height, feynman: true, mode: "preview", space: "JiaWood", settings: "plugins/feynman/models", research: sceneFeynmanNoModels, witness: []string{"Back to Plugins", "No models available"}},
			shellScene{name: "settings_feynman_empty_models_" + size.suffix, width: size.width, height: size.height, feynman: true, mode: "preview", space: "JiaWood", settings: "plugins/feynman/models", research: sceneFeynmanEmptyModels, witness: []string{"Back to Plugins", "No models yet"}},
			shellScene{name: "genui_empty_" + size.suffix, width: size.width, height: size.height, mode: "genui", space: "JiaWood", witness: []string{"Set up GenUI…"}},
		)
	}
	return scenes
}

func sceneFeynmanMissing(p *panel) {
	sceneSettings(p)
	p.state.cliModels = nil
	missing := readiness.Readiness{
		Dependency:   "Feynman CLI",
		State:        readiness.NotInstalled,
		Detail:       "The Feynman CLI executable feynman was not found.",
		SearchedDirs: []string{"/opt/homebrew/bin", "/usr/local/bin", "/Users/ada/.local/bin"},
		Action:       &readiness.Action{Label: "Install Feynman CLI using the installation guide.", URL: "https://feynman.is/docs/getting-started/setup"},
	}
	p.readiness = missing
	p.readinessFn = func() readiness.Readiness { return missing }
}

func sceneFeynmanNoModels(p *panel) {
	sceneSettings(p)
	p.state.cliModels = &feynman.CLIModelListResult{Parsed: true, Models: []feynman.CLIModelEntry{}}
	login := needsLoginReadiness()
	p.readiness = login
	p.readinessFn = func() readiness.Readiness { return login }
}

func sceneFeynmanEmptyModels(p *panel) {
	sceneSettings(p)
	p.state.cliModels = &feynman.CLIModelListResult{Parsed: true, Models: []feynman.CLIModelEntry{}}
	p.state.models = nil
	ready := readiness.Readiness{Dependency: "Feynman CLI", State: readiness.Ready, Detail: "Feynman CLI is installed.", CheckedAt: time.Now()}
	p.readiness = ready
	p.readinessFn = func() readiness.Readiness { return ready }
}

func genuiSettingsScenes() []shellScene {
	witness := []string{"Back to Plugins", "Backend", "Test & Refresh", "Advanced"}
	return []shellScene{
		{name: "settings_genui_default", width: 1440, height: 900, mode: "preview", space: "MetalWater", settings: "genui", witness: witness},
		{name: "settings_genui_signin", width: 1440, height: 900, mode: "preview", space: "WoodFire", settings: "genui", witness: append(append([]string{}, witness...), "Sign in in Terminal")},
		{name: "settings_genui_custom", width: 1440, height: 900, mode: "preview", space: "JiaWood", settings: "genui", witness: []string{"Back to Plugins", "Backend", "Agent command", "Arguments"}},
		{name: "settings_genui_models_failed", width: 1440, height: 900, mode: "preview", space: "GengMetal", settings: "genui", witness: []string{"Back to Plugins", "Backend", "The agent did not answer."}},
		{name: "settings_genui_narrow", width: 640, height: 720, mode: "preview", space: "MetalWater", settings: "genui", witness: []string{"Back to Plugins", "Backend"}},
	}
}

func settingsShellScenes() []shellScene {
	pages := []struct{ id, witness string }{
		{"general", "Default view"},
		{"appearance", "Wu Xing Space"},
		{"editor", "Markdown source"},
		{"shortcuts", "Keyboard shortcuts"},
		{"plugins", "Configure GenUI"},
		{"diagnostics", "Reset all settings"},
	}
	sizes := []struct {
		suffix        string
		width, height int
	}{{"wide", 1280, 820}, {"narrow", 720, 820}}
	var scenes []shellScene
	for _, size := range sizes {
		for _, page := range pages {
			scenes = append(scenes, shellScene{
				name: "settings_" + page.id + "_" + size.suffix, width: size.width, height: size.height,
				mode: "preview", space: "JiaWood", settings: page.id,
				witness: []string{"Settings navigation", "Close settings", page.witness},
			})
		}
		scenes = append(scenes, shellScene{
			name: "settings_navigation_" + size.suffix, width: size.width, height: size.height,
			mode: "preview", space: "JiaWood", settings: "general",
			witness: []string{"Settings navigation", "Close settings", "Default view"},
			act: func(app *ui.Tester) {
				app.SetTitleBar(ui.TitleBar{Left: 78})
				app.Frame()
			},
		})
	}
	return scenes
}

func settingsPageScenes() []shellScene {
	var scenes []shellScene
	for _, look := range []struct {
		suffix, space string
		dark          bool
	}{{"JiaWood_light", "JiaWood", false}, {"MetalWater_dark", "MetalWater", true}} {
		scenes = append(scenes,
			shellScene{name: "general_" + look.suffix, width: 1280, height: 820, mode: "preview", settings: "general", space: look.space, dark: look.dark, witness: []string{"Default navigation view", "Default view"}},
			shellScene{name: "appearance_" + look.suffix, width: 1280, height: 820, mode: "preview", settings: "appearance", space: look.space, dark: look.dark, witness: []string{"Theme", "Wu Xing Space", "Space: Metal–Water"}},
		)
	}
	return append(scenes,
		shellScene{name: "plugins_JiaWood_light", width: 1280, height: 820, feynman: true, mode: "preview", space: "JiaWood", settings: "plugins", witness: []string{"Configure Feynman Research", "Configure GenUI"}},
		shellScene{name: "feynman_MetalWater_dark", width: 1280, height: 820, feynman: true, mode: "preview", space: "MetalWater", dark: true, settings: "models", research: sceneFeynmanDetail, witness: []string{"Feynman sections", "Service tier"}},
		shellScene{name: "general_narrow_JiaWood_light", width: 560, height: 720, mode: "preview", space: "JiaWood", settings: "general", witness: []string{"Settings category", "Close settings", "Default view"}},
	)
}

func fixSettingsPagesScenes() []shellScene {
	var scenes []shellScene
	for _, appearance := range []struct {
		space, suffix string
		dark          bool
	}{{"JiaWood", "_light", false}, {"MetalWater", "_dark", true}} {
		scenes = append(scenes,
			shellScene{name: "settings_genui_default" + appearance.suffix, width: 1440, height: 900, mode: "preview", space: appearance.space, dark: appearance.dark, settings: "genui", witness: []string{"Back to Plugins", "Backend", "Test & Refresh"}},
			shellScene{name: "settings_genui_narrow" + appearance.suffix, width: 640, height: 720, mode: "preview", space: appearance.space, dark: appearance.dark, settings: "genui", witness: []string{"Back to Plugins", "Backend"}},
			shellScene{name: "settings_genui_custom" + appearance.suffix, width: 1440, height: 900, mode: "preview", space: appearance.space, dark: appearance.dark, settings: "genui", witness: []string{"Back to Plugins", "Agent command", "Arguments"}},
			shellScene{name: "settings_external_agents_default" + appearance.suffix, width: 1440, height: 900, mode: "preview", space: appearance.space, dark: appearance.dark, settings: "ai-integration", witness: []string{"Copy prompt", "Not in this build", "Build command"}},
			shellScene{name: "settings_external_agents_advanced" + appearance.suffix, width: 1440, height: 900, mode: "preview", space: appearance.space, dark: appearance.dark, settings: "ai-integration", witness: []string{"Install path", "A sandboxed tool: the shim reaches the same socket, but the sandbox has to allow it."}, act: func(app *ui.Tester) { _ = app.Click("Advanced") }},
			shellScene{name: "settings_feynman_detail" + appearance.suffix, width: 1440, height: 900, feynman: true, mode: "preview", space: appearance.space, dark: appearance.dark, research: sceneFeynmanDetail, settings: "plugins/feynman/models", witness: []string{"Back to Plugins", "Service tier"}},
			shellScene{name: "settings_search_genui" + appearance.suffix, width: 1440, height: 900, mode: "preview", space: appearance.space, dark: appearance.dark, settings: "plugins", witness: []string{"Search results", "Configure GenUI"}, act: func(app *ui.Tester) {
				app.Key(0, ui.KeySlash)
				app.Type("genui")
			}},
		)
	}
	return scenes
}

func materialCloseoutScenes() []shellScene {
	var scenes []shellScene
	for _, appearance := range []struct {
		space, suffix string
		dark          bool
	}{{"JiaWood", "_JiaWood_light", false}, {"MetalWater", "_MetalWater_dark", true}} {
		for _, section := range []struct {
			name, page, mode string
			witness          []string
			act              func(*ui.Tester)
		}{
			{"settings_plugins", "plugins", "preview", []string{"Optional plugins", "Configure Feynman Research", "Configure GenUI"}, nil},
			{"feynman_models", "plugins/feynman/models", "preview", []string{"Service tier", "Set default", "Log out"}, nil},
			{"feynman_mcp", "plugins/feynman/mcp", "preview", []string{"library-catalogue", "reading-notes", "Remove MCP server library-catalogue"}, nil},
			{"settings_genui_default", "genui", "preview", []string{"Backend", "Test & Refresh", "Advanced"}, nil},
			{"settings_genui_custom", "genui", "preview", []string{"Agent command", "Arguments", "Save command", "Save arguments"}, nil},
			{"settings_external_agents_default", "ai-integration", "preview", []string{"Copy prompt", "Command Line Tool"}, nil},
			{"settings_external_agents_advanced", "ai-integration", "preview", []string{"Install path", "MCP (stdio)", "Copy what connects Codex"}, func(app *ui.Tester) { _ = app.Click("Advanced") }},
			{"settings_external_agents_advanced_lower", "ai-integration", "preview", []string{"Copy what connects Codex", "MCP (stdio)"}, func(app *ui.Tester) {
				_ = app.Click("Advanced")
				app.Advance(time.Second)
				if content, ok := app.AccessNamed("Settings content"); ok {
					app.Scroll(ui.Point{X: content.Bounds.X + content.Bounds.W/2, Y: content.Bounds.Y + content.Bounds.H/2}, 0, 460)
				}
			}},
			{"settings_appearance", "appearance", "preview", []string{"Theme", "Appearance"}, nil},
			{"genui_panel_saved", "", "genui", []string{"Reading notes", "Generate", "Remove marker", "Show method", "Add note"}, func(app *ui.Tester) {
				if title, ok := app.Find("Reading notes"); ok {
					app.MoveTo(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H/2})
				}
			}},
			{"genui_panel_failed", "", "genui", []string{"Reading notes", "Generation failed", "Retry", "Generation failure details"}, nil},
			{"genui_panel_failed_details", "", "genui", []string{"Reading notes", "Generation failed", "Timed out waiting for the agent response."}, func(app *ui.Tester) { _ = app.Click("Generation failure details") }},
		} {
			scenes = append(scenes, shellScene{
				name: section.name + appearance.suffix, width: 1440, height: 900,
				space: appearance.space, dark: appearance.dark, feynman: section.page != "",
				mode: section.mode, settings: section.page, research: sceneFeynmanDetail,
				witness: section.witness, act: section.act,
			})
		}
	}
	return scenes
}

const materialReaderStatements = `{
  "version": 3,
  "language": "openui-lang/1.0",
  "sources": {"notes": {"heading": "Field notes"}},
  "a2ui": [{
    "version": "1.0",
    "createSurface": {
      "surfaceId": "view",
      "catalogId": "markgogo.dev:genui/v3",
      "components": [
        "root = Source([\"notes\"], [Card([Title(\"Reading notes\", \"lg\"), Text(\"Review the findings from the first visit.\"), Row([Button(\"Show method\", null, \"ghost\"), Button(\"Remove marker\", null, \"outline\", \"danger\")])])])"
      ]
    }
  }]
}`

func feynmanSettingsScenes() []shellScene {
	var scenes []shellScene
	for _, section := range []struct{ name, witness string }{
		{"general", "Show research panel"}, {"models", "Service tier"},
		{"search", "Search provider"}, {"mcp", "Open the add MCP server form"},
		{"packages", "Package name"}, {"diagnostics", "Run feynman doctor"},
	} {
		scenes = append(scenes, shellScene{
			name: "feynman_settings_" + section.name, width: 1440, height: 900,
			feynman: true, mode: "preview", space: "MetalWater", research: sceneFeynmanDetail,
			settings: "plugins/feynman/" + section.name, witness: []string{"Back to Plugins", section.witness},
		})
	}
	return append(scenes,
		shellScene{name: "feynman_settings_models_dark", width: 1440, height: 900, feynman: true, mode: "preview", space: "MetalWater", dark: true, research: sceneSettings, settings: "models", witness: []string{"Back to Plugins", "Service tier"}},
		shellScene{name: "feynman_settings_narrow", width: 640, height: 720, feynman: true, mode: "preview", space: "MetalWater", research: sceneSettings, settings: "models", witness: []string{"Back to Plugins", "Feynman section"}},
		shellScene{name: "feynman_settings_disabled_link", width: 1440, height: 900, mode: "preview", space: "MetalWater", settings: "tools", witness: []string{"Optional plugins", "Enable Feynman"}},
	)
}

func fixMaterialScenes() []shellScene {
	var scenes []shellScene
	for _, appearance := range []struct {
		space, suffix string
		dark          bool
	}{{"JiaWood", "_JiaWood_light", false}, {"MetalWater", "_MetalWater_dark", true}} {
		scenes = append(scenes,
			shellScene{
				name: "sidebar_files" + appearance.suffix, width: 1440, height: 900,
				space: appearance.space, dark: appearance.dark, mode: "preview",
				witness: []string{"Quiet Software.md", "Essays"},
				act:     func(app *ui.Tester) { _ = app.Click("Essays") },
			},
			shellScene{
				name: "sidebar_outline" + appearance.suffix, width: 1440, height: 900,
				space: appearance.space, dark: appearance.dark, mode: "preview",
				witness: []string{"Principles", "Outline"},
				act: func(app *ui.Tester) {
					_ = app.Click("Outline")
					_ = app.Click("Principles")
				},
			},
			shellScene{
				name: "sidebar_search" + appearance.suffix, width: 1440, height: 900,
				space: appearance.space, dark: appearance.dark, mode: "preview",
				witness: []string{"Quiet Software.md", "Good tools recede."},
				act: func(app *ui.Tester) {
					_ = app.Click("Filter files")
					_ = app.Click("Filter files and headings")
					app.Type("Quiet")
				},
			},
			shellScene{
				name: "feynman_search" + appearance.suffix, width: 1440, height: 900,
				space: appearance.space, dark: appearance.dark, feynman: true, mode: "preview",
				settings: "plugins/feynman/search", research: sceneSearchPapers,
				witness: []string{"Back to Plugins", "Search provider", "Sign in to alphaXiv in Terminal", "Save"},
			},
			shellScene{
				name: "feynman_packages" + appearance.suffix, width: 1440, height: 900,
				space: appearance.space, dark: appearance.dark, feynman: true, mode: "preview",
				settings: "plugins/feynman/packages", research: sceneFeynmanDetail,
				witness: []string{"Back to Plugins", "Package name", "Update"},
			},
			shellScene{
				name: "feynman_diagnostics" + appearance.suffix, width: 1440, height: 900,
				space: appearance.space, dark: appearance.dark, feynman: true, mode: "preview",
				settings: "plugins/feynman/diagnostics", research: sceneFeynmanDetail,
				witness: []string{"Back to Plugins", "Verify Preview", "Run Setup in Terminal", "Refresh"},
			},
			shellScene{
				name: "genui_panel_note" + appearance.suffix, width: 1440, height: 900,
				space: appearance.space, dark: appearance.dark, mode: "genui",
				witness: []string{"Reading notes", "Save note", "Generate"},
				act: func(app *ui.Tester) {
					if title, ok := app.Find("Reading notes"); ok {
						app.MoveTo(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H/2})
					}
					app.Advance(time.Second)
					_ = app.Click("Add note")
					app.Advance(300 * time.Millisecond)
					_ = app.Click("Reader note")
					app.Type("Draft note")
				},
			},
			shellScene{
				name: "feynman_queue" + appearance.suffix, width: 1440, height: 900,
				space: appearance.space, dark: appearance.dark, feynman: true, mode: "preview",
				research: sceneQueuedResearch,
				witness:  []string{"Clear queue", "Queue · 1 steering · 1 follow-up"},
			},
		)
	}
	return scenes
}

func sceneSearchPapers(p *panel) {
	sceneFeynmanDetail(p)
	p.state.alphaStatus = &feynman.CLIAlphaStatusResult{Parsed: true}
}

func sceneQueuedResearch(p *panel) {
	p.state.queue = feynman.ResearchQueueState{
		Steering: []string{"Tighten the opening sentence."},
		FollowUp: []string{"What should the next heading cover?"},
	}
}

func sceneFeynmanDetail(p *panel) {
	sceneSettings(p)
	p.searchProvider = "auto"
	p.state.searchStatus = &feynman.CLISearchStatusResult{Parsed: true, Configured: true, SavedAPIKeys: "exa"}
	p.state.alphaStatus = &feynman.CLIAlphaStatusResult{Parsed: true, LoggedIn: true, Account: "reader@example.com"}
	p.state.mcpServers = &feynman.CLIMCPListResult{Parsed: true, Servers: []feynman.CLIMCPServer{
		{Name: "library-catalogue", Scope: "Project", Transport: "http", Status: "Ready"},
		{Name: "reading-notes", Scope: "Global", Transport: "stdio", Status: "Ready"},
	}}
	p.state.packages = &feynman.CLIPackageListResult{Parsed: true, Packages: []feynman.CLIPackageEntry{
		{Name: "reading-journal", Description: "Keep a record of sources and notes", Kind: "Workflow", Installed: true},
		{Name: "paper-notes", Description: "Annotate papers as you read", Kind: "Skill"},
	}}
	p.state.cliStatus.Sections = []feynman.CLISection{{Title: "Runtime"}}
	p.state.doctorResult = &feynman.CLIDoctorResult{Parsed: true, Healthy: true}
}

func wuxingScenes() []shellScene {
	var scenes []shellScene
	for _, space := range sceneSpaces() {
		for _, dark := range []bool{false, true} {
			suffix := "_light"
			if dark {
				suffix = "_dark"
			}
			scenes = append(scenes,
				shellScene{name: space + suffix, width: 1440, height: 1100, feynman: true, mode: "preview", space: space, dark: dark},
				shellScene{name: "welcome_" + space + suffix, width: 1280, height: 820, empty: true, mode: "preview", space: space, dark: dark},
			)
		}
	}
	scenes = append(scenes,
		shellScene{name: "welcome_light", width: 1280, height: 820, empty: true, mode: "preview", space: "JiaWood"},
		shellScene{name: "welcome_dark", width: 1280, height: 820, empty: true, mode: "preview", space: "MetalWater", dark: true},
		shellScene{name: "sidebar_footer_light", width: 1280, height: 820, mode: "preview", space: "JiaWood"},
		shellScene{name: "sidebar_footer_dark", width: 1280, height: 820, mode: "preview", space: "MetalWater", dark: true},
		shellScene{name: "command_bar_dark", width: 1280, height: 820, mode: "preview", space: "WoodFire", dark: true, act: func(app *ui.Tester) { app.Key(ui.Cmd, ui.KeyK); app.Type("space") }},
		shellScene{name: "markdown_dark", width: 1280, height: 820, mode: "markdown", space: "FiveElements", dark: true},
		shellScene{name: "feynman_picker_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "JiaWood", research: sceneModels, act: openModelPicker},
		shellScene{name: "feynman_picker_dark", width: 1440, height: 900, feynman: true, mode: "preview", space: "JiaWood", dark: true, research: sceneModels, act: openModelPicker},
		shellScene{name: "settings_general_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "WoodFire", act: openSettingsScene("general")},
		shellScene{name: "settings_appearance_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "WoodFire", act: openSettingsScene("Appearance")},
		shellScene{name: "settings_appearance_dark", width: 1440, height: 900, feynman: true, mode: "preview", space: "WoodFire", dark: true, act: openSettingsScene("Appearance")},
		shellScene{name: "settings_appearance_narrow_light", width: 784, height: 820, mode: "preview", space: "WoodFire", act: openSettingsScene("Appearance")},
		shellScene{name: "settings_editor_dark", width: 1440, height: 900, feynman: true, mode: "preview", space: "MetalWater", dark: true, act: openSettingsScene("Editor")},
		shellScene{name: "settings_models_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "MetalWater", research: sceneSettings, act: openSettingsScene("Models & Providers")},
		shellScene{name: "settings_models_dark", width: 1440, height: 900, feynman: true, mode: "preview", space: "FiveElements", dark: true, research: sceneSettings, act: openSettingsScene("Models & Providers")},
		shellScene{name: "settings_mcp_add_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "JiaWood", research: sceneSettings, act: func(app *ui.Tester) {
			openSettingsScene("MCP Servers")(app)
			app.Frame()
			_ = app.Click("Open the add MCP server form")
		}},
		shellScene{name: "settings_search_dark", width: 1440, height: 900, feynman: true, mode: "preview", space: "MetalWater", dark: true, research: sceneSettings, act: func(app *ui.Tester) { openSettingsScene("general")(app); app.Key(0, ui.KeySlash); app.Type("key") }},
		shellScene{name: "settings_narrow_light", width: 640, height: 720, feynman: true, mode: "preview", space: "WoodFire", act: openSettingsScene("general")},
		shellScene{name: "workspace_menu_light", width: 1280, height: 820, mode: "preview", space: "JiaWood", act: func(app *ui.Tester) { _ = app.Click("Switch workspace") }},
		shellScene{name: "workspace_menu_dark", width: 1280, height: 820, mode: "preview", space: "JiaWood", dark: true, act: func(app *ui.Tester) { _ = app.Click("Switch workspace") }},
		shellScene{name: "feynman_history_dark", width: 1440, height: 900, feynman: true, mode: "preview", space: "MetalWater", dark: true, research: sceneHistory},
		shellScene{name: "feynman_actions_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "JiaWood", research: sceneActionCommands, act: func(app *ui.Tester) { _ = app.Click("Browse workflows, skills and extensions") }},
		shellScene{name: "feynman_question_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "WoodFire", research: sceneQuestion},
		shellScene{name: "feynman_files_dark", width: 1440, height: 900, feynman: true, mode: "preview", space: "MetalWater", dark: true, research: sceneFiles},
		shellScene{name: "alpha_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "JiaWood", research: sceneAlpha},
		shellScene{name: "checkpoints_light", width: 1280, height: 820, mode: "preview", space: "JiaWood", act: func(app *ui.Tester) { _ = app.Click("Checkpoints") }},
		shellScene{name: "checkpoints_same_light", width: 1280, height: 820, mode: "preview", space: "JiaWood", act: func(app *ui.Tester) { _ = app.Click("Checkpoints") }},
		shellScene{name: "checkpoints_reused_light", width: 1280, height: 820, mode: "preview", space: "JiaWood", act: func(app *ui.Tester) { _ = app.Click("Checkpoints") }},
		shellScene{name: "proposals_dark", width: 1280, height: 820, mode: "preview", space: "MetalWater", dark: true},
		shellScene{name: "find_bar_dark", width: 1280, height: 820, mode: "markdown", space: "MetalWater", dark: true, act: func(app *ui.Tester) { _ = app.Click("Markdown source"); app.Key(ui.Cmd, ui.KeyF); app.Type("Markdown") }},
		shellScene{name: "genui_request_light", width: 1280, height: 820, mode: "genui", space: "WoodFire"},
		shellScene{name: "sidebar_drilled_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "FiveElements", act: func(app *ui.Tester) { _ = app.Click("Essays") }},
		shellScene{name: "dense_sidebar_genui_failure_light", width: 1680, height: 1127, feynman: true, mode: "genui", space: "GengMetal", research: sceneNoticeAndIncludeDoc},
		shellScene{name: "feynman_working_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "JiaWood", research: sceneWorkingComposer},
		shellScene{name: "feynman_files_empty_light", width: 1440, height: 900, feynman: true, mode: "preview", space: "MetalWater", research: sceneFilesEmpty},
	)
	return append(scenes, pass2Scenes()...)
}

func materialRolloutScenes() []shellScene {
	var scenes []shellScene
	for _, theme := range []struct {
		space string
		dark  bool
	}{{"JiaWood", false}, {"MetalWater", true}} {
		suffix := "_light"
		if theme.dark {
			suffix = "_dark"
		}
		for _, sc := range []shellScene{
			{name: "material_main"},
			{name: "material_command", act: func(app *ui.Tester) { app.Key(ui.Cmd, ui.KeyK) }},
			{name: "material_confirm", dialog: "revert_confirm"},
			{name: "material_general", feynman: true, act: openSettingsScene("general")},
			{name: "material_editor", feynman: true, act: openSettingsScene("Editor")},
			{name: "material_research", feynman: true, research: func(p *panel) {
				sceneActionCommands(p)
				p.state.draft = "Compare the notes on page materials."
			}},
		} {
			sc.name += "_" + theme.space + suffix
			sc.space, sc.dark, sc.mode = theme.space, theme.dark, "preview"
			sc.width, sc.height = 1280, 820
			scenes = append(scenes, sc)
		}
	}
	return scenes
}

func pass2Scenes() []shellScene {
	var scenes []shellScene
	for _, dark := range []bool{false, true} {
		suffix, space := "_light", "JiaWood"
		if dark {
			suffix, space = "_dark", "MetalWater"
		}
		for _, name := range []string{"unsaved_single", "unsaved_multi", "conflict_decision", "readonly_decision", "rename_prompt", "move_picker", "revert_confirm", "quit_failed"} {
			scenes = append(scenes, shellScene{name: name + suffix, width: 1280, height: 820, mode: "preview", space: space, dark: dark, dialog: name})
		}
		for _, tc := range []struct {
			name string
			act  func(*ui.Tester)
		}{{"context_menu_editor", func(app *ui.Tester) { _ = app.RightClick("Markdown Preview") }}, {"context_menu_sidebar", func(app *ui.Tester) { _ = app.RightClick("Reading List.md") }}, {"text_field_edit_menu", func(app *ui.Tester) {
			openSettingsScene("general")(app)
			app.Frame()
			_ = app.RightClick("Search settings")
		}}} {
			scenes = append(scenes, shellScene{name: tc.name + suffix, width: 1280, height: 820, mode: "preview", space: space, dark: dark, act: tc.act})
		}
		scenes = append(scenes,
			shellScene{name: "link_hover" + suffix, width: 1280, height: 820, mode: "preview", space: space, dark: dark, actSource: sceneLinkHover},
			shellScene{name: "link_edit" + suffix, width: 1280, height: 820, mode: "preview", space: space, dark: dark, actSource: func(app *ui.Tester, source *nativeeditor.Document) {
				sceneLinkHover(app, source)
				_ = app.Click("Edit link")
			}},
			shellScene{name: "preview_organs" + suffix, width: 1440, height: 1800, mode: "preview", space: space, dark: dark, document: previewOrgansDocument},
			shellScene{name: "chat_markdown_organs" + suffix, width: 1440, height: 1600, feynman: true, mode: "preview", space: space, dark: dark, research: sceneChatOrgans},
			shellScene{name: "genui_controls" + suffix, width: 1280, height: 900, mode: "genui", space: space, dark: dark},
			shellScene{name: "diff" + suffix, width: 1280, height: 820, mode: "preview", space: space, dark: dark, act: func(app *ui.Tester) { _ = app.Click("Checkpoints") }},
		)
		for _, page := range []string{"Shortcuts", "Search & Papers", "Packages", "Plugins", "GenUI", "External Agents", "Diagnostics"} {
			name := strings.ToLower(strings.ReplaceAll(page, " & ", "_"))
			name = strings.ReplaceAll(name, " ", "_")
			scenes = append(scenes, shellScene{name: "settings_" + name + suffix, width: 1440, height: 900, feynman: true, mode: "preview", space: space, dark: dark, research: sceneSettings, act: openSettingsScene(page)})
		}
	}
	return scenes
}

const previewOrgansDocument = `# Preview Organs

- [x] Completed task uses accent and muted text
- [ ] Open task has a centered box
- Ordinary bullet shares the marker column

> A three-pixel accent bar and a soft wash hold the quote together.

![Framed image](data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAGAAAABACAYAAADlNHIOAAAAoklEQVR42u3bsQkAIAwEQCdyIzdySXsLN9AhAhHxitQPf+WTUlvfkRtrhu73/AIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAkACjwbj4AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAACQAaBAixgAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAPAfoECLGAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAeD7/AI0y3AxAAZkoAAAAAElFTkSuQmCC)

| Organ | Treatment |
| --- | --- |
| Header | Tinted and semibold |
| Cells | Token padding |

> [!NOTE]
> Note uses the Space accent.

> [!TIP]
> Tip uses the Wu Xing success tone.

> [!IMPORTANT]
> Important has its own mixed tone.

> [!WARNING]
> Warning is amber.

> [!CAUTION]
> Caution is the danger tone.

---

` + "```go\nfunc calm() string {\n\treturn \"shared syntax\"\n}\n```" + `
`

func sceneFolders() []workspace.NavEntry {
	root := "/Users/ada/Field Notes"
	folder := func(name, rel string, depth int) workspace.NavEntry {
		return workspace.NavEntry{ID: "folder:" + rel, Kind: "folder", Name: name, Path: root + "/" + rel, Parent: ".", Depth: depth, MarkdownCount: 2, FolderState: workspace.FolderOpen}
	}
	return []workspace.NavEntry{
		folder("Essays", "Essays", 0),
		folder("Plans", "Plans", 0),
		folder("Archive", "Archive", 0),
		folder("Exports", "Archive/Exports", 1),
	}
}

func sceneReview(identical, reused bool) nativereview.SceneState {
	root := "/Users/ada/Field Notes"
	path := root + "/Essays/Quiet Software.md"
	hunks := []review.DiffHunk{{
		ID: "h1", Header: "@@ -3,3 +3,4 @@", OldStart: 3, OldLines: 3, NewStart: 3, NewLines: 4,
		Lines: []review.DiffLine{
			{Kind: review.DiffLineContext, Text: "", OldLine: 3, NewLine: 3},
			{Kind: review.DiffLineDelete, Text: "The window stays in front.", OldLine: 4},
			{Kind: review.DiffLineInsert, Text: "The page stays in front.", NewLine: 4},
			{Kind: review.DiffLineInsert, Text: "Everything else waits at the edge.", NewLine: 5},
			{Kind: review.DiffLineContext, Text: "", OldLine: 5, NewLine: 6},
		},
	}}
	proposal := review.ChangeProposal{
		ID: "p1", Revision: 1, WorkspaceRoot: root, DocumentID: "a", Path: path,
		Source: "Feynman Research", Summary: "Tighten the introduction and keep the checklist.",
		Hunks: hunks, CreatedAt: time.Now().UnixMilli(),
	}
	comparison := &review.Comparison{Hunks: hunks}
	checkpointDiffs := map[string]review.CheckpointDiff{
		"c1": {Added: 2, Removed: 1},
		"c2": {Identical: true},
	}
	if identical {
		comparison = &review.Comparison{Identical: true}
		checkpointDiffs = map[string]review.CheckpointDiff{
			"c1": {Identical: true},
			"c2": {Added: 2, Removed: 1},
		}
	}
	state := nativereview.SceneState{
		Proposals: review.ReviewUpdateEvent{WorkspaceRoot: root, Revision: 1, Proposals: []review.ChangeProposal{proposal, {
			ID: "p2", Revision: 1, WorkspaceRoot: root, Path: root + "/Reading List.md",
			Source: "Feynman Research", Summary: "Add the two books read this week.",
		}}},
		Compared:        proposal,
		Comparison:      comparison,
		CheckpointDiffs: checkpointDiffs,
		Checkpoints: []review.Checkpoint{
			{ID: "c1", CreatedAt: time.Date(2026, 1, 14, 9, 30, 0, 0, time.Local).UnixMilli(), Label: "Quiet beginning", Backend: "git", Source: "git:HEAD"},
			{ID: "c2", CreatedAt: time.Date(2026, 1, 14, 10, 15, 0, 0, time.Local).UnixMilli(), Label: "Before review", Backend: "local"},
		},
	}
	if reused {
		state.Checkpoints = []review.Checkpoint{state.Checkpoints[1], state.Checkpoints[0]}
		state.Reused = &state.Checkpoints[0]
	}
	return state
}

const sceneStatements = `{
  "version": 3,
  "language": "openui-lang/1.0",
  "sources": {},
  "a2ui": [
    {
      "version": "1.0",
      "createSurface": {
        "surfaceId": "view",
        "catalogId": "markgogo.dev:genui/v3",
        "components": [
          "$title = \"A calm reader\"",
          "$request = \"A multiline request with Portrait field chrome.\"",
          "$view = \"\"",
          "$width = 64",
          "$checked = true",
          "$source = \"paper\"",
          "$date = \"2026-01-14\"",
          "$section = \"summary\"",
          "form = Form([Input($title, \"Title\", null, \"Reading view title\"), TextArea($request, \"Request\", \"What should the view contain?\", 3), Select($view, [{value: \"preview\", label: \"Preview\"}, {value: \"markdown\", label: \"Markdown\"}], \"View\", \"Choose…\"), Slider($width, 0, 100, 1, \"Reading width\"), Checkbox($checked, \"Show sources\"), RadioGroup($source, [{value: \"paper\", label: \"Published paper\"}, {value: \"notes\", label: \"Local notes\"}], \"Source\"), DatePicker($date, \"Publication date\"), SegmentedControl($section, [{value: \"summary\", label: \"Summary\"}, {value: \"evidence\", label: \"Evidence\"}]), Row([Button(\"Generate\", null, \"solid\"), Button(\"Delete\", null, \"outline\", \"danger\")])])",
          "root = Col([Title(\"GenUI Reader Controls\", \"lg\"), form])"
        ]
      }
    }
  ]
}`

func sceneChatOrgans(p *panel) {
	p.state.messages = []message{{kind: "assistant", messageID: "organs", text: previewOrgansDocument}}
}

func TestPass2SceneCoverage(t *testing.T) {
	scenes := pass2Scenes()
	if len(scenes) < 44 {
		t.Fatalf("Pass 2 has %d scenes, want at least 44", len(scenes))
	}
	dialogs := 0
	for _, sc := range scenes {
		if sc.dialog != "" {
			dialogs++
		}
	}
	if dialogs != 16 {
		t.Fatalf("dialog scenes = %d, want the eight dialogs in both appearances", dialogs)
	}
}

func TestReadmeSceneCoverage(t *testing.T) {
	scenes := readmeScenes()
	if len(scenes) != 5 {
		t.Fatalf("readme scenes = %d, want 5", len(scenes))
	}
	want := []string{"hero-genui", "genui-source", "focus-reading", "feynman-review", "appearance-spaces"}
	for i, name := range want {
		if scenes[i].name != name {
			t.Fatalf("readme scene %d = %q, want %q", i, scenes[i].name, name)
		}
	}
}

func sceneHistory(p *panel) {
	p.state.sessionsOpen = true
	p.state.sessionRows = []feynman.ResearchConversation{{ID: "current", Title: "Quiet software", Current: true, Preview: "Current research"}, {ID: "older", Title: "Reading notes", Preview: "An earlier conversation"}}
}
func sceneActionCommands(p *panel) {
	p.state.commands = []feynman.ResearchCommand{{Name: "summarize", Description: "Summarize the active document", Source: "workflow"}, {Name: "review", Description: "Review the document for clarity", Source: "skill"}}
}
func sceneQuestion(p *panel) {
	p.state.permission = &feynman.ResearchUpdate{Kind: "select", RequestID: "scene", Text: "Choose a source for the next pass", Options: []feynman.ResearchOption{{ID: "notes", Name: "Local notes"}, {ID: "paper", Name: "Published paper"}}}
}
func sceneFiles(p *panel) {
	p.state.selectedTab = "files"
	p.state.artifacts = []review.ResearchArtifact{{Path: "research/summary.md", Target: "Summary.md", Proposal: true}, {Path: "research/notes.md", Target: "Notes.md"}}
}
func sceneFilesEmpty(p *panel) {
	p.state.selectedTab = "files"
	p.state.artifacts = nil
}
func sceneNoticeAndIncludeDoc(p *panel) {
	p.state.commands = []feynman.ResearchCommand{{Name: "summarize", Description: "Summarize the active document", Source: "workflow"}}
	p.state.includeDoc = true
	p.state.messages = []message{
		{kind: "notice", messageID: "n1", text: "The previous Feynman session is no longer available. Starting a new conversation."},
	}
}
func sceneWorkingComposer(p *panel) {
	p.state.commands = []feynman.ResearchCommand{{Name: "summarize", Description: "Summarize the active document", Source: "workflow"}}
	p.state.status = statusWorking
	p.state.includeDoc = true
	p.state.draft = "Compare the two ceramic styles in section 5."
}
func sceneAlpha(p *panel) {
	p.state.selectedTab = "alpha"
	p.alphaQuery = "quiet software"
	p.state.searchResult = &feynman.CLIAlphaSearchResult{Parsed: true, Mode: "semantic", Papers: []feynman.CLIAlphaPaper{{ID: "2401.00001", Title: "Calm Interfaces for Focused Work", Authors: "Ada Lovelace", Summary: "A study of readable, receding tool surfaces."}}}
}
func sceneLinkHover(app *ui.Tester, source *nativeeditor.Document) {
	position := strings.Index(sceneDocument, "Project") + 1
	if bounds, ok := source.RectUTF16(position); ok {
		if editor, found := app.AccessByRole(ui.RoleTextField, "Markdown Preview"); found {
			bounds.X += editor.Bounds.X
			bounds.Y += editor.Bounds.Y
		}
		app.MoveTo(ui.Point{X: bounds.X + 0.1, Y: bounds.Y + bounds.H/2})
		app.Advance(time.Second)
		app.Frame()
	}
}

func openModelPicker(app *ui.Tester) {
	_ = app.Click("Model")
	app.Frame()
}

func sceneModels(p *panel) {
	s := p.state
	s.models = []feynman.ResearchModel{
		{ID: "claude-sonnet-4-5", Name: "Claude Sonnet 4.5", Provider: "anthropic"},
		{ID: "claude-opus-4-1", Name: "Claude Opus 4.1", Provider: "anthropic"},
		{ID: "claude-haiku-4-5", Name: "Claude Haiku 4.5", Provider: "anthropic"},
		{ID: "gpt-5.4", Name: "GPT-5.4", Provider: "openai"},
		{ID: "gpt-5.4-mini", Name: "GPT-5.4 mini", Provider: "openai"},
		{ID: "o5", Name: "o5", Provider: "openai"},
		{ID: "gemini-3-pro", Name: "Gemini 3 Pro", Provider: "google"},
		{ID: "gemini-3-flash", Name: "Gemini 3 Flash", Provider: "google"},
		{ID: "grok-5", Name: "Grok 5", Provider: "xai"},
		{ID: "deepseek-v4", Name: "DeepSeek V4", Provider: "openrouter"},
		{ID: "qwen-4-max", Name: "Qwen 4 Max", Provider: "openrouter"},
		{ID: "llama-5", Name: "Llama 5 70B", Provider: "ollama"},
	}
	p.toggleModelPinned("anthropic/claude-opus-4-1")
	p.rememberModel("openai/gpt-5.4")
	p.rememberModel("anthropic/claude-sonnet-4-5")
}

func sceneSettings(p *panel) {
	sceneModels(p)
	s := p.state
	s.selectedTab = "chat"
	s.cliModels = &feynman.CLIModelListResult{Parsed: true, Tier: "priority", Models: []feynman.CLIModelEntry{
		{ID: "claude-sonnet-4-5", Provider: "anthropic", Name: "Claude Sonnet 4.5", Current: true},
		{ID: "claude-opus-4-1", Provider: "anthropic", Name: "Claude Opus 4.1"},
		{ID: "gpt-5.4", Provider: "openai", Name: "GPT-5.4"},
		{ID: "gpt-5.4-mini", Provider: "openai", Name: "GPT-5.4 mini"},
	}}
	s.cliStatus = &feynman.CLIStatusResult{Parsed: true, ServiceTier: "priority"}
	p.setModelShown("openai/gpt-5.4-mini", false)
}

func sceneSpaces() []string {
	if only := os.Getenv("MGG_SCENES_SPACE"); only != "" {
		return []string{only}
	}
	return []string{"FiveElements", "JiaWood", "BingFire", "WuEarth", "GengMetal", "RenWater", "YiWood", "DingFire", "JiEarth", "XinMetal", "GuiWater", "WaterWood", "WoodFire", "FireEarth", "EarthMetal", "MetalWater"}
}
