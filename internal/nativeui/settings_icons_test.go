package nativeui

import "testing"

func TestBuiltInSettingsCategoriesHaveBoldIcons(t *testing.T) {
	shell := NewShell()
	shell.state = NewShellState(Model{})
	pages := shell.nativeSettingsPages(Actions{}, Slots{})
	want := map[string]bool{
		"general": true, "appearance": true, "editor": true, "shortcuts": true,
		"plugins": true, "export": true, "diagnostics": true,
	}
	count := 0
	for _, page := range pages {
		if page.Plugin != "" {
			continue
		}
		count++
		if !want[page.ID] {
			t.Errorf("unexpected built-in top-level page %q", page.ID)
		}
		if !page.Icon.SupportsTile() {
			t.Errorf("%s: icon has no Bold tile path", page.ID)
		}
		delete(want, page.ID)
	}
	if count != 7 {
		t.Errorf("built-in top-level pages = %d, want 7", count)
	}
	for id := range want {
		t.Errorf("missing built-in top-level page %q", id)
	}
}
