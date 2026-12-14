package nativeui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

func failingPreferenceStore(t *testing.T, values map[string]string) (*Window, string) {
	t.Helper()
	dir := t.TempDir()
	blocked := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(blocked, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := newTestWindow()
	w.preferences = &preferenceStore{
		dir: blocked, values: values, windows: map[*Window]bool{},
	}
	valid := filepath.Join(dir, "valid")
	if err := os.Mkdir(valid, 0o700); err != nil {
		t.Fatal(err)
	}
	return w, valid
}

func TestSetPreferenceRollsBackFailedWriteAndAllowsRetry(t *testing.T) {
	w, valid := failingPreferenceStore(t, map[string]string{"key": "old"})
	w.SetPreference("key", "new")
	if got := w.preferences.values["key"]; got != "old" {
		t.Fatalf("failed write left in-memory value %q, want old", got)
	}
	if w.state.Message.Peek() == "" {
		t.Fatal("failed preference write did not surface an error")
	}
	w.SetPreference("key", "new")
	if got := w.preferences.values["key"]; got != "old" || w.state.Message.Peek() == "" {
		t.Fatalf("same-value retry left value %q and failure %q", got, w.state.Message.Peek())
	}
	w.preferences.dir = valid
	w.SetPreference("key", "new")
	if w.state.Message.Peek() != "" || w.preferences.values["key"] != "new" {
		t.Fatalf("successful retry left value %q and failure %q", w.preferences.values["key"], w.state.Message.Peek())
	}
	data, err := os.ReadFile(w.preferences.path())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"key":"new"`) {
		t.Fatalf("saved preferences = %s", data)
	}
}

func TestResetPreferencesRollsBackFailedWrite(t *testing.T) {
	w, valid := failingPreferenceStore(t, map[string]string{"a": "1", "b": "2"})
	w.ResetPreferences("a")
	if w.preferences.values["a"] != "1" || w.preferences.values["b"] != "2" || w.state.Message.Peek() == "" {
		t.Fatalf("failed reset left values %v and failure %q", w.preferences.values, w.state.Message.Peek())
	}
	w.preferences.dir = valid
	w.ResetPreferences("a")
	if _, ok := w.preferences.values["a"]; ok || w.preferences.values["b"] != "2" || w.state.Message.Peek() != "" {
		t.Fatalf("successful reset left values %v and failure %q", w.preferences.values, w.state.Message.Peek())
	}
}

func TestVisualPreferencesKeepTheLatestSnapshotAcrossWritesAndResets(t *testing.T) {
	dir := t.TempDir()
	p := &preferenceStore{dir: dir, values: map[string]string{"other": "kept"}}
	w := newTestWindow()
	w.preferences = p
	w.attachNative(&mygo.Window{})
	mode := "mgo.viewMode:/library/notes.md"
	w.SetPreference(mode, "markdown")
	w.SetPreference(sidebarWidthPreference, "324")
	w.SetPreference(mode, "preview")
	w.SetPreference("other", "kept")
	w.SetPreference("editor", "saved")
	read := func() map[string]string {
		t.Helper()
		data, err := os.ReadFile(p.path())
		if err != nil {
			t.Fatal(err)
		}
		var values map[string]string
		if err := json.Unmarshal(data, &values); err != nil {
			t.Fatal(err)
		}
		return values
	}
	if got := read(); got[mode] != "preview" || got[sidebarWidthPreference] != "324" || got["editor"] != "saved" || got["other"] != "kept" {
		t.Fatalf("later preferences overwritten: %v", got)
	}
	w.SetPreference(mode, "markdown")
	w.SetPreference(researchWidthPreference, "405")
	w.ResetPreferences(mode)
	if got := read(); got[mode] != "" || got[researchWidthPreference] != "405" || got[sidebarWidthPreference] != "324" {
		t.Fatalf("reset raced a previous save: %v", got)
	}
}

func TestFailedVisualSaveKeepsLiveLayoutAndSupportsRetry(t *testing.T) {
	w, valid := failingPreferenceStore(t, map[string]string{sidebarWidthPreference: "220"})
	w.attachNative(&mygo.Window{})
	w.SetPreference(sidebarWidthPreference, "312")
	w.SetPreference(researchHiddenPreference, "on")
	if err := w.FlushPreferences(); err == nil || w.Preference(sidebarWidthPreference) != "312" || w.Preference(researchHiddenPreference) != "on" {
		t.Fatalf("failed write lost live settings or warning: %v, failure %v", w.preferences.values, err)
	}
	w.preferences.dir = valid
	w.SetPreference(sidebarWidthPreference, "312")
	if err := w.FlushPreferences(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(valid, "portrait.json"))
	if err != nil || !strings.Contains(string(data), `"mgo.sidebarWidth":"312"`) || !strings.Contains(string(data), `"mgo.research.hidden":"on"`) {
		t.Fatalf("retry did not save latest display settings: %s %v", data, err)
	}
}
