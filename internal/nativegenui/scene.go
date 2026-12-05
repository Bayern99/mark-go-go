package nativegenui

import (
	"path/filepath"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func SceneSettingsPage(settings workspace.Settings) nativeui.SettingsPage {
	return SceneSettings(SceneSettingsState{Settings: settings})
}

type SceneSettingsState struct {
	Settings     workspace.Settings
	Status       genui.ProbeResult
	Catalog      genui.ModelCatalog
	Message      string
	Detail       string
	SearchedDirs []string
	Unset        bool
}

func sceneBackendSettings() workspace.Settings {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendAntigravity
	return settings
}

func SceneSettings(state SceneSettingsState) nativeui.SettingsPage {
	settings := state.Settings
	if settings.GenUI.Backend == "" && !state.Unset {
		settings = sceneBackendSettings()
	}
	p := &panel{settings: settings, settingsMessage: state.Message, settingsDetail: state.Detail}
	id, _ := p.settings.GenUI.Active()
	if state.Status.Status != "" || state.Catalog.Models != nil {
		s := p.status(id)
		s.probe = state.Status
		s.catalog = state.Catalog
		s.searchedDirs = append([]string(nil), state.SearchedDirs...)
		s.tested = true
	}
	return p.settingsPage()
}

func SceneRequest(c *ui.Context, request string) {
	v := &documentView{request: request, loaded: true}
	p := &panel{settings: sceneBackendSettings()}
	d := workspace.DocumentInfo{Path: "Field Notes.md"}
	p.drawReader(c, v, d, "", false)
}

func SceneUnsetReader(c *ui.Context) {
	v := &documentView{loaded: true}
	p := &panel{settings: workspace.DefaultSettings()}
	d := workspace.DocumentInfo{Path: "Field Notes.md", Name: "Field Notes.md"}
	p.drawReader(c, v, d, "# Field notes\n\nReview the findings from the first visit.\n", false)
}

func SceneFailure(c *ui.Context, message, hint, detail string) {
	v := &documentView{loaded: true}
	v.run = generationRun{phase: runFailed, failure: &genui.GenerateFailure{Message: message, Hint: hint, Detail: detail}}
	p := &panel{settings: sceneBackendSettings()}
	d := workspace.DocumentInfo{Path: "ch05-s05-jade-hybrid-ceramics.md"}
	p.drawReader(c, v, d, "", false)
}

func SceneReading(data string) (*Reading, error) {
	surface, err := Open(data)
	if err != nil {
		return nil, err
	}
	r := &Reading{}
	r.Load(surface)
	return r, nil
}

func SceneReaderPanel(data, raw string, failure *genui.GenerateFailure) (func(*ui.Context), error) {
	return SceneReaderPanelNamed(data, raw, "Field Notes.md", failure)
}

func SceneReaderPanelNamed(data, raw, path string, failure *genui.GenerateFailure) (func(*ui.Context), error) {
	surface, err := Open(data)
	if err != nil {
		return nil, err
	}
	v := &documentView{loaded: true}
	if failure != nil {
		v.run = generationRun{phase: runFailed, failure: failure}
	}
	v.reading.Load(surface)
	v.index(raw)
	p := &panel{settings: sceneBackendSettings()}
	d := workspace.DocumentInfo{Path: path, Name: filepath.Base(path)}
	return func(c *ui.Context) { p.drawReader(c, v, d, raw, false) }, nil
}
