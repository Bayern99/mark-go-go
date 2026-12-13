package nativefeynman

import (
	"fmt"
	"slices"
	"testing"
)

func TestModelChoicesShowEachAvailableModelOnce(t *testing.T) {
	const (
		current = "anthropic/claude-current"
		pinned  = "anthropic/claude-pinned"
		recent  = "anthropic/claude-recent"
		other   = "anthropic/claude-other"
		hidden  = "anthropic/claude-hidden"
	)
	p := &panel{}
	p.setModelList(pinnedModelsPreference, []string{pinned, pinned, "missing/pinned"})
	p.setModelList(recentModelsPreference, []string{pinned, recent, recent, "missing/recent"})
	p.setModelList(hiddenModelsPreference, []string{current, hidden})
	picker := researchPicker{key: "model", current: current, items: []researchPickerItem{
		{value: current, label: "Claude Current", provider: "anthropic", current: true},
		{value: pinned, label: "Claude Pinned", provider: "anthropic"},
		{value: recent, label: "Claude Recent", provider: "anthropic"},
		{value: recent, label: "Claude Recent returned twice", provider: "anthropic"},
		{value: other, label: "Claude Other", provider: "anthropic"},
		{value: hidden, label: "Claude Hidden", provider: "anthropic"},
	}}
	state := &researchPickerState{}
	rows := p.pickerRows(picker, state)
	var values, headings []string
	for _, row := range rows {
		values = append(values, row.item.value)
		headings = append(headings, row.section)
	}
	if want := []string{pinned, recent, current, other}; !slices.Equal(values, want) {
		t.Fatalf("model order = %v, want %v", values, want)
	}
	if want := []string{"Pinned", "Recent", "Anthropic", ""}; !slices.Equal(headings, want) {
		t.Fatalf("headings = %v, want %v", headings, want)
	}
	if !rows[2].item.current {
		t.Fatal("hidden current model lost its selected status")
	}
	state.query = "hidden"
	if rows := p.pickerRows(picker, state); len(rows) != 0 {
		t.Fatalf("search exposed hidden models: %v", rows)
	}
	state.query = "CURRENT"
	if rows := p.pickerRows(picker, state); len(rows) != 1 || rows[0].item.value != current || !rows[0].item.current {
		t.Fatalf("search did not retain the hidden current model: %v", rows)
	}
}

func TestModelChoicesSearchAcrossProvidersAndPreserveFullIDs(t *testing.T) {
	const (
		first  = "openrouter/acme/sonnet:preview@2026-12-12"
		second = "amazon-bedrock/acme/sonnet:preview@2026-12-12"
		local  = "local-sandbox:shared"
	)
	p := &panel{}
	p.rememberModel(second)
	picker := researchPicker{key: "model", items: []researchPickerItem{
		{value: first, label: "Sonnet Preview", provider: "openrouter", description: "Use OpenRouter Sonnet"},
		{value: second, label: "Sonnet Preview", provider: "amazon-bedrock", description: "Use Amazon Bedrock Sonnet"},
		{value: local, label: "Local model", detail: "Custom description supplied by the agent"},
	}}
	for i := range 240 {
		picker.items = append(picker.items, researchPickerItem{
			value: fmt.Sprintf("local/model-%03d", i), label: fmt.Sprintf("Other model %03d", i), provider: "local",
		})
	}
	state := &researchPickerState{query: "sonnet:preview@2026-12-12"}
	rows := p.pickerRows(picker, state)
	if len(rows) != 2 || rows[0].item.value != second || rows[1].item.value != first {
		t.Fatalf("same-named cross-provider models were lost or had their IDs changed: %v", rows)
	}
	if !rows[0].showProvider || !rows[1].showProvider || rows[0].label() == rows[1].label() {
		t.Fatalf("search results do not distinguish the two providers: %v", rows)
	}
	state.query = "PREVIEW Bedrock Amazon"
	if rows := p.pickerRows(picker, state); len(rows) != 1 || rows[0].item.value != second {
		t.Fatalf("provider and model search did not find the intended model: %v", rows)
	}
	state.query = ""
	var headings []string
	for _, row := range p.pickerRows(picker, state) {
		if row.section != "" {
			headings = append(headings, row.section)
		}
		if row.item.value == local && (row.showProvider || row.item.detail != "Custom description supplied by the agent") {
			t.Fatalf("fallback option's description was treated as a provider: %v", row)
		}
	}
	if want := []string{"Recent", "Local", "OpenRouter", "Models"}; !slices.Equal(headings, want) {
		t.Fatalf("headings = %v, want %v", headings, want)
	}
}

func TestModelChoicesRefreshWhenTheCatalogOrPreferencesChange(t *testing.T) {
	p := &panel{}
	picker := researchPicker{key: "model", items: []researchPickerItem{
		{value: "local/alpha", provider: "local", label: "Alpha", current: true},
		{value: "local/beta", provider: "local", label: "Beta"},
	}}
	state := &researchPickerState{}
	p.pickerRows(picker, state)
	picker.items[0].current = false
	picker.items[1].current = true
	picker.items[1].label = "Beta revised"
	rows := p.pickerRows(picker, state)
	if len(rows) != 2 || rows[0].item.current || !rows[1].item.current || rows[1].item.label != "Beta revised" {
		t.Fatalf("catalog edits on the existing slice did not reach the picker: %v", rows)
	}
	p.toggleModelPinned("local/beta")
	rows = p.pickerRows(picker, state)
	if rows[0].section != "Pinned" || rows[0].item.value != "local/beta" {
		t.Fatalf("pinning a model left the old order in place: %v", rows)
	}
	p.setModelShown("local/alpha", false)
	if rows := p.pickerRows(picker, state); len(rows) != 1 || rows[0].item.value != "local/beta" {
		t.Fatalf("hiding a model left the old choices in place: %v", rows)
	}
}
