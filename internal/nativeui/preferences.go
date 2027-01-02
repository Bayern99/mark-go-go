package nativeui

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo"
)

const (
	genUIPluginPreference     = "mgo.plugin.genui"
	AutoUpdateCheckPreference = "mgo.updates.autoCheck"
)

func ProfileAutoUpdateCheckEnabled(dir string) bool {
	return preferencesFor(dir).values[AutoUpdateCheckPreference] != "off"
}

func researchPanelRequested(hidden string) bool { return hidden == "off" }

var AfterGenUIPluginChange func(enabled bool)

type preferenceStore struct {
	dir        string
	pathDir    string
	cachedPath string
	values     map[string]string
	windows    map[*Window]bool
	loadError  error
	version    uint64
	visual     visualSave
}

var preferenceStores = map[string]*preferenceStore{}

func preferencesFor(dir string) *preferenceStore {
	if p := preferenceStores[dir]; p != nil {
		return p
	}
	p := &preferenceStore{dir: dir, values: map[string]string{}, windows: map[*Window]bool{}}
	preferenceStores[dir] = p
	if dir == "" {
		return p
	}
	data, err := os.ReadFile(p.path())
	if err == nil {
		p.loadError = json.Unmarshal(data, &p.values)
		if p.values == nil {
			p.values = map[string]string{}
		}
		return p
	}
	if !errors.Is(err, os.ErrNotExist) {
		p.loadError = err
		return p
	}
	if root := legacyStoreRoot(); root != "" {
		p.values, p.loadError = readLegacyPreferences(root)
	}
	if p.loadError == nil {
		p.loadError = p.save()
	}
	return p
}

func (p *preferenceStore) path() string {
	if p.cachedPath == "" || p.pathDir != p.dir {
		p.pathDir = p.dir
		p.cachedPath = filepath.Join(p.dir, "portrait.json")
	}
	return p.cachedPath
}

func (p *preferenceStore) save() error {
	if p.dir == "" {
		return nil
	}
	err := savePreferences(p.path(), p.values)
	if err == nil {
		p.visual = nil
	}
	return err
}

func savePreferences(path string, values map[string]string) error {
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, append(data, '\n'))
}

type visualPhase uint8

const (
	visualSaved visualPhase = iota
	visualWriting
	visualDirty
	visualFailed
)

type visualSave interface {
	phase(version uint64) visualPhase
}

type visualFailure struct{ error }

func (visualFailure) phase(uint64) visualPhase { return visualFailed }

type visualWrite struct {
	version uint64
	done    chan error
}

func (w *visualWrite) phase(version uint64) visualPhase {
	if version != w.version {
		return visualDirty
	}
	return visualWriting
}

func (p *preferenceStore) visualPhase() visualPhase {
	if p.visual == nil {
		return visualSaved
	}
	return p.visual.phase(p.version)
}

func visualPreference(key string) bool {
	switch key {
	case sidebarHiddenPreference, researchHiddenPreference, sidebarWidthPreference,
		researchWidthPreference, sidebarSplitPreference, appearancePreference, artPreference,
		readingSizePreference, readingWidthPreference, codeSizePreference, lineNumbersPreference,
		focusModePreference, focusScopePreference:
		return true
	}
	return strings.HasPrefix(key, "mgo.viewMode:") || strings.HasPrefix(key, spacePreference)
}

func (p *preferenceStore) setVisual(key, value string) {
	p.values[key] = value
	p.version++
	p.advanceVisualWrite(nil)
}

func (p *preferenceStore) advanceVisualWrite(completed *visualWrite) {
	current, _ := p.visual.(*visualWrite)
	if current != completed {
		return
	}
	if completed != nil {
		err := <-completed.done
		if p.visualPhase() != visualDirty {
			p.visual = nil
			if err != nil {
				p.visual = visualFailure{err}
				for w := range p.windows {
					w.syncSignals()
				}
			}
			return
		}
	}
	job := &visualWrite{version: p.version, done: make(chan error, 1)}
	p.visual = job
	path, snapshot := p.path(), maps.Clone(p.values)
	notify := len(p.windows) > 0
	go func() {
		job.done <- savePreferences(path, snapshot)
		if notify {
			mygo.RunOnMain(func() { p.advanceVisualWrite(job) })
		}
	}()
}

func (w *Window) FlushPreferences() error {
	p := w.store()
	for {
		switch state := p.visual.(type) {
		case *visualWrite:
			p.advanceVisualWrite(state)
		case visualFailure:
			return state.error
		default:
			return nil
		}
	}
}

func (w *Window) SetPreference(key, value string) { w.setPreference(key, value) }

func (w *Window) ResetPreferences(keys ...string) {
	w.resetPreferences(func(key string) bool {
		for _, reset := range keys {
			if key == reset {
				return true
			}
		}
		return false
	})
}

func (w *Window) ResetPreferencePrefixes(prefixes ...string) {
	w.resetPreferences(func(key string) bool {
		for _, prefix := range prefixes {
			if strings.HasPrefix(key, prefix) {
				return true
			}
		}
		return false
	})
}

func (w *Window) resetPreferences(match func(string) bool) {
	p := w.store()
	var previous map[string]string
	for key := range p.values {
		if match(key) {
			if previous == nil {
				_ = w.FlushPreferences()
				previous = maps.Clone(p.values)
			}
			delete(p.values, key)
		}
	}
	if previous == nil {
		return
	}
	if err := p.save(); err != nil {
		p.values = previous
		w.setFailure(err.Error())
		return
	}
	p.version++
	w.setFailure("")
	if match(researchWidthPreference) {
		w.shell.rightWidth.Set(portrait.Shell.ResearchWidth)
	}
	if match(researchHiddenPreference) {
		w.shell.syncResearchPreference("")
	}
	if match(sidebarWidthPreference) {
		w.shell.leftWidth.Set(portrait.Shell.SidebarWidth)
	}
	if match(sidebarSplitPreference) {
		w.shell.docsSplit.Set(0)
	}
	if match(sidebarHiddenPreference) {
		w.shell.setHideSidebar(false)
	}
	if match(sidebarViewPreference) {
		w.shell.setOutline(false)
	}
	if previous[genUIPluginPreference] != p.values[genUIPluginPreference] && AfterGenUIPluginChange != nil {
		AfterGenUIPluginChange(w.PluginEnabled("genui"))
	}
	if previous[ReaderNotesPreference] != p.values[ReaderNotesPreference] && AfterReaderNotesChange != nil {
		AfterReaderNotesChange(w.IncludeReaderNotes())
	}
	if previous[ReaderNotesPreference] != p.values[ReaderNotesPreference] || previous[KeepDarkPDFPreference] != p.values[KeepDarkPDFPreference] || previous[PandocPathPreference] != p.values[PandocPathPreference] {
		w.notifyExportPreferenceChange()
	}
	if previous[PandocPathPreference] != p.values[PandocPathPreference] {
		w.RefreshPandoc()
	}
	w.syncSignals()
	for window := range p.windows {
		if window != w {
			window.syncSignals()
		}
		for _, notify := range window.changed {
			notify()
		}
	}
}

func (w *Window) store() *preferenceStore {
	if w.preferences == nil {
		w.preferences = &preferenceStore{values: map[string]string{}, windows: map[*Window]bool{}}
	}
	return w.preferences
}

func (w *Window) setPreference(key, value string) {
	p := w.store()
	visual := visualPreference(key)
	if p.values[key] == value && !(visual && p.visualPhase() == visualFailed) {
		return
	}
	if visual && w.surface.persistVisualPrefs() && p.dir != "" {
		p.setVisual(key, value)
	} else {
		_ = w.FlushPreferences()
		previous, existed := p.values[key]
		p.values[key] = value
		if err := p.save(); err != nil {
			if existed {
				p.values[key] = previous
			} else {
				delete(p.values, key)
			}
			w.setFailure(err.Error())
			return
		}
		p.version++
	}
	w.setFailure("")
	if key == genUIPluginPreference && AfterGenUIPluginChange != nil {
		AfterGenUIPluginChange(w.PluginEnabled("genui"))
	}
	if key == ReaderNotesPreference && AfterReaderNotesChange != nil {
		AfterReaderNotesChange(w.IncludeReaderNotes())
	}
	if key == ReaderNotesPreference || key == KeepDarkPDFPreference || key == PandocPathPreference {
		w.notifyExportPreferenceChange()
	}
	if key == PandocPathPreference {
		w.RefreshPandoc()
	}
	w.syncSignals()
	for window := range p.windows {
		if window != w {
			window.syncSignals()
		}
		if !strings.HasPrefix(key, "mgo.plugin.") {
			for _, notify := range window.changed {
				notify()
			}
		}
	}
}

func (w *Window) setPlugin(name string, value bool) {
	flag := "off"
	if value {
		flag = "on"
	}
	w.setPreference("mgo.plugin."+name, flag)
	for window := range w.store().windows {
		window.updateMenu()
		for _, notify := range window.changed {
			notify()
		}
	}
}

func legacyStoreRoot() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	contents := filepath.Dir(filepath.Dir(exe))
	if filepath.Base(contents) != "Contents" {
		return ""
	}
	id, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIdentifier", "raw", filepath.Join(contents, "Info.plist")).Output()
	if err != nil {
		return ""
	}
	bundle := strings.TrimSpace(string(id))
	if bundle == "" || filepath.Base(bundle) != bundle {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "WebKit", bundle, "WebsiteData", "Default")
}

func readLegacyPreferences(root string) (map[string]string, error) {
	result := map[string]string{}
	files, err := filepath.Glob(filepath.Join(root, "*", "*", "LocalStorage", "localstorage.sqlite3"))
	if err != nil {
		return result, err
	}
	origin := []byte("\x04\x00\x00\x00\x01mygo\x09\x00\x00\x00\x01localhost\x00")
	for _, file := range files {
		origins, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(file)), "origin"))
		if err != nil || !bytes.Equal(origins, bytes.Repeat(origin, 2)) {
			continue
		}
		query := `SELECT key, hex(value) AS value FROM ItemTable WHERE key IN ('mgo.plugin.feynman','mgo.plugin.git','mgo.researchWidth') OR key GLOB 'mgo.viewMode:*' OR key GLOB 'mgo.folds:*' OR key GLOB 'mgo.table-widths:*'`
		data, err := exec.Command("/usr/bin/sqlite3", "-readonly", "-json", file, query).Output()
		if err != nil {
			return result, err
		}
		if len(bytes.TrimSpace(data)) == 0 {
			continue
		}
		var rows []struct{ Key, Value string }
		if err = json.Unmarshal(data, &rows); err != nil {
			return result, err
		}
		for _, row := range rows {
			raw, err := hex.DecodeString(row.Value)
			if err != nil || len(raw)%2 != 0 {
				continue
			}
			units := make([]uint16, len(raw)/2)
			for i := range units {
				units[i] = binary.LittleEndian.Uint16(raw[2*i:])
			}
			result[row.Key] = string(utf16.Decode(units))
		}
	}
	return result, nil
}
