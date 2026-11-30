package nativeai

import "testing"

func TestExternalAgentsHasBoldIcon(t *testing.T) {
	page := (&panel{}).settingsPage()
	if page.Label != pageLabel || page.Icon.Glyph == "" {
		t.Fatalf("External Agents page = %+v", page)
	}
	if !page.Icon.SupportsTile() {
		t.Fatal("External Agents icon has no Bold tile path")
	}
}
