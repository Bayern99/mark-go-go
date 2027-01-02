package nativeui

import (
	"context"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
)

type Panels struct {
	PrepareGenUIReturn                   func() func()
	GenUI, Research, Checkpoints, Review func()
	Settings                             []SettingsPage
	PluginReadiness                      map[string]func() (readiness.Readiness, bool)
	Changed, Closed                      func()
}

func (w *Window) Active() workspace.DocumentInfo         { return activeDocument(w.snapshot) }
func (w *Window) Workspace() workspace.WorkspaceSnapshot { return w.snapshot }
func (w *Window) PreferenceRevision() uint64             { return w.store().version }
func (w *Window) Context() context.Context               { return w.ctx }
func (w *Window) Native() *mygo.Window                   { return w.win }
func (w *Window) Source() *nativeeditor.Document {
	if d := w.documents[w.snapshot.ActiveID]; d != nil {
		return d.source
	}
	return nil
}
func (w *Window) Publish() error { return w.publish(w.snapshot.ActiveID, 0) }
func (w *Window) Reveal(offset int) {
	w.revealInMode(offset, "preview")
}

func (w *Window) RevealMarkdown(offset int) {
	w.revealInMode(offset, "markdown")
}

func (w *Window) revealInMode(offset int, targetMode string) {
	if w == nil {
		return
	}
	doc := w.Active()
	open := w.documents[doc.ID]
	if open == nil || open.source == nil {
		return
	}
	prevMode := w.viewMode(doc)
	prevSourceMode := open.source.Mode()
	prevReturn := open.returnToGenUI
	returnToGenUI := prevMode == "genui" || prevReturn
	needMode := targetMode == "markdown" || prevMode == "genui"
	if needMode && !w.setMode(targetMode) {
		open.returnToGenUI = prevReturn
		w.syncSignals()
		return
	}
	if err := open.source.Reveal(offset); err != nil {
		if needMode && w.viewMode(w.Active()) != prevMode {
			w.setMode(prevMode)
		}
		if open.source.Mode() != prevSourceMode {
			open.source.SetMode(prevSourceMode)
		}
		open.returnToGenUI = prevReturn
		w.syncSignals()
		w.setFailure(err.Error())
		return
	}
	w.presentWorkspace()
	if returnToGenUI {
		open.returnToGenUI = true
	}
	w.syncSignals()
	for _, notify := range w.changed {
		notify()
	}
}
func (w *Window) SetMode(mode string) {
	if w.setMode(mode) {
		for _, notify := range w.changed {
			notify()
		}
	}
}

func (w *Window) GenUIOpen(documentID string) bool {
	if w == nil || !w.PluginEnabled("genui") {
		return false
	}
	for _, doc := range w.snapshot.Documents {
		if doc.ID == documentID {
			if w.viewMode(doc) == "genui" {
				return true
			}
			if open := w.documents[documentID]; open != nil && open.returnToGenUI {
				return true
			}
			return false
		}
	}
	return true
}

func (w *Window) setMode(mode string) bool {
	if w.snapshot.Page == workspace.WindowPageHome {
		return false
	}
	mode = canonicalViewMode(mode)
	doc := w.Active()
	id := doc.ID
	open := w.documents[id]
	if id == "" || open == nil || open.source == nil {
		return false
	}
	wasReturn := open.returnToGenUI
	open.returnToGenUI = false
	if w.viewMode(doc) == mode {
		if wasReturn {
			w.syncSignals()
		}
		return true
	}
	if mode != "genui" && mode != "read" && mode != "preview" && mode != "markdown" {
		return false
	}
	if mode == "genui" && !w.PluginEnabled("genui") {
		return false
	}
	if err := w.host.SetViewMode(w.ctx, id, mode); err != nil {
		w.setFailure(err.Error())
		return false
	}
	for i := range w.snapshot.Documents {
		if w.snapshot.Documents[i].ID == id {
			w.snapshot.Documents[i].ViewMode = mode
			break
		}
	}
	if mode != "genui" {
		open.source.SetMode(nativeeditor.Mode(mode))
		w.requestSourceFocus()
	}
	if doc.Path != "" {
		w.setPreference("mgo.viewMode:"+doc.Path, mode)
	}
	w.syncSignals()
	return true
}

func (w *Window) ToggleMode() {
	mode := "preview"
	if canonicalViewMode(w.viewMode(w.Active())) != "markdown" {
		mode = "markdown"
	}
	w.SetMode(mode)
}

var pluginsShippedOn = map[string]bool{"genui": true}

func (w *Window) PluginEnabled(name string) bool {
	return pluginEnabled(name, w.Preference("mgo.plugin."+name))
}

func ProfilePluginEnabled(dir, name string) bool {
	return pluginEnabled(name, preferencesFor(dir).values["mgo.plugin."+name])
}

func pluginEnabled(name, flag string) bool {
	if pluginsShippedOn[name] {
		return flag != "off"
	}
	return flag == "on"
}

func canonicalViewMode(mode string) string {
	switch mode {
	case "edit", "richtext":
		return "preview"
	case "source":
		return "markdown"
	default:
		return mode
	}
}

func fallbackMode(mode string, genui bool) string {
	mode = canonicalViewMode(mode)
	if mode == "genui" && !genui {
		return "preview"
	}
	if mode != "read" && mode != "preview" && mode != "markdown" && mode != "genui" {
		return "preview"
	}
	return mode
}

func (w *Window) viewMode(doc workspace.DocumentInfo) string {
	return fallbackMode(doc.ViewMode, w.PluginEnabled("genui"))
}

func (w *Window) syncEditorMode() {
	doc := w.Active()
	if doc.ID == "" {
		return
	}
	mode := w.viewMode(doc)
	if mode != "read" && mode != "preview" && mode != "markdown" {
		return
	}
	if d := w.documents[doc.ID]; d != nil {
		d.source.SetMode(nativeeditor.Mode(mode))
	}
}

type pluginSetting struct {
	name, title, description, keyword, configure string
	on                                           bool
	set                                          func(bool)
}

func pluginSettings(m Model, a Actions) []pluginSetting {
	return []pluginSetting{
		{"Feynman", "Feynman Research", "Side-by-side AI research assistant, models, and MCP tools.", "feynman plugin", "", m.Feynman, a.SetFeynman},
		{"GenUI", "GenUI", "Read-only reading views derived from the Markdown.", "genui generation view plugin", "genui", m.GenUI, a.SetGenUI},
		{"Git", "Git Checkpoints", "Save, diff, and restore local document snapshots.", "git plugin checkpoints", "", m.Git, a.SetGit},
	}
}

func (p pluginSetting) id() string { return strings.ToLower(p.name) }

func (p pluginSetting) settingsRoute(pages []SettingsPage) string {
	if !p.on {
		return ""
	}
	for _, page := range pages {
		if page.Plugin == p.id() && page.Draw != nil && (page.Visible == nil || page.Visible()) {
			return pluginSettingsRoute(p.id())
		}
	}
	if page := settingsPageByID(pages, p.configure); page.ID != "" && (page.Visible == nil || page.Visible()) {
		return p.configure
	}
	return ""
}

func (p pluginSetting) matches(q SettingsQuery) bool {
	return q.Matches(p.title, p.description, p.keyword)
}

func (w *Window) Preference(key string) string { return w.store().values[key] }

func (w *Window) install(p Panels) {
	if p.GenUI != nil {
		w.slots.GenUI = p.GenUI
		w.slots.PrepareGenUIReturn = p.PrepareGenUIReturn
	}
	if p.Research != nil {
		w.slots.Research = p.Research
	}
	if p.Checkpoints != nil {
		w.slots.Checkpoints = p.Checkpoints
	}
	if p.Review != nil {
		w.slots.Review = p.Review
	}
	if len(p.Settings) != 0 {
		w.slots.Settings = append(w.slots.Settings, p.Settings...)
	}
	if len(p.PluginReadiness) != 0 {
		if w.slots.PluginReadiness == nil {
			w.slots.PluginReadiness = map[string]func() (readiness.Readiness, bool){}
		}
		for plugin, current := range p.PluginReadiness {
			w.slots.PluginReadiness[plugin] = current
		}
	}
	if p.Changed != nil {
		w.changed = append(w.changed, p.Changed)
	}
	if p.Closed != nil {
		w.win.OnClosed(p.Closed)
	}
}
