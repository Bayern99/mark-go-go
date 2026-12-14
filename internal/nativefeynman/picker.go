package nativefeynman

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	pinnedModelsPreference = "feynman.models.pinned"
	recentModelsPreference = "feynman.models.recent"
	hiddenModelsPreference = "feynman.models.hidden"
	recentModelLimit       = 5
)

type pickerRow struct {
	section      string
	item         researchPickerItem
	showProvider bool
}

func (r pickerRow) label() string { return r.item.description }

type modelPickerPreferences struct {
	pinned, recent, hidden string
}

type modelPickerCache struct {
	items       []researchPickerItem
	query       string
	preferences modelPickerPreferences
}

var providerNames = map[string]string{
	"anthropic": "Anthropic", "openai": "OpenAI", "openai-codex": "OpenAI Codex", "google": "Google",
	"google-vertex": "Google Vertex", "xai": "xAI", "openrouter": "OpenRouter", "mistral": "Mistral",
	"deepseek": "DeepSeek", "groq": "Groq", "github-copilot": "GitHub Copilot", "amazon-bedrock": "Amazon Bedrock",
	"azure-openai": "Azure OpenAI", "ollama": "Ollama", "lmstudio": "LM Studio", "local": "Local",
}

func providerLabel(provider string) string {
	if name, ok := providerNames[strings.ToLower(provider)]; ok {
		return name
	}
	if provider == "" {
		return "Other"
	}
	first, size := utf8.DecodeRuneInString(provider)
	return string(unicode.ToUpper(first)) + provider[size:]
}

func (p *panel) preference(key string) string {
	if p.window != nil {
		return p.window.Preference(key)
	}
	return p.localPrefs[key]
}

func (p *panel) setPreference(key, value string) {
	if p.window != nil {
		p.window.SetPreference(key, value)
		p.bumpPrefs()
		return
	}
	if p.localPrefs == nil {
		p.localPrefs = map[string]string{}
	}
	p.localPrefs[key] = value
	p.bumpPrefs()
}

func (p *panel) modelList(key string) []string {
	return slices.DeleteFunc(strings.Split(p.preference(key), "\n"), func(v string) bool { return v == "" })
}

func (p *panel) setModelList(key string, values []string) {
	p.setPreference(key, strings.Join(values, "\n"))
}

func (p *panel) modelPinned(model string) bool {
	return slices.Contains(p.modelList(pinnedModelsPreference), model)
}

func (p *panel) toggleModelPinned(model string) {
	pinned := p.modelList(pinnedModelsPreference)
	if i := slices.Index(pinned, model); i >= 0 {
		p.setModelList(pinnedModelsPreference, slices.Delete(pinned, i, i+1))
		return
	}
	p.setModelList(pinnedModelsPreference, append(pinned, model))
}

func (p *panel) modelShown(model string) bool {
	return !slices.Contains(p.modelList(hiddenModelsPreference), model)
}

func (p *panel) setModelShown(model string, shown bool) {
	hidden := slices.DeleteFunc(p.modelList(hiddenModelsPreference), func(v string) bool { return v == model })
	if !shown {
		hidden = append(hidden, model)
	}
	p.setModelList(hiddenModelsPreference, hidden)
}

func (p *panel) rememberModel(model string) {
	recent := slices.DeleteFunc(p.modelList(recentModelsPreference), func(v string) bool { return v == model })
	recent = append([]string{model}, recent...)
	p.setModelList(recentModelsPreference, recent[:min(len(recent), recentModelLimit)])
}

func hiddenModelSet(raw string) map[string]struct{} {
	if raw == "" {
		return nil
	}
	var hidden map[string]struct{}
	for value := range strings.SplitSeq(raw, "\n") {
		if value == "" {
			continue
		}
		if hidden == nil {
			hidden = make(map[string]struct{})
		}
		hidden[value] = struct{}{}
	}
	return hidden
}

func itemShown(item researchPickerItem, hidden map[string]struct{}) bool {
	if item.current || len(hidden) == 0 {
		return true
	}
	_, isHidden := hidden[item.value]
	return !isHidden
}

func (p *panel) pickerRows(picker researchPicker, state *researchPickerState) []pickerRow {
	rows := state.rows[:0]
	if picker.key == "model" {
		prefs := modelPickerPreferences{
			pinned: p.preference(pinnedModelsPreference),
			recent: p.preference(recentModelsPreference),
			hidden: p.preference(hiddenModelsPreference),
		}
		cache := &state.modelCache
		sameItems := slices.Equal(cache.items, picker.items)
		if sameItems && cache.preferences == prefs && cache.query == state.query {
			return state.rows
		}
		if !sameItems {
			cache.items = slices.Clone(picker.items)
		}
		cache.preferences, cache.query = prefs, state.query
		rows = modelPickerRows(rows, picker.items, prefs, state.query)
	} else {
		state.modelCache = modelPickerCache{}
		for _, item := range matchingResearchPickerItems(picker.items, state.query) {
			rows = append(rows, pickerRow{item: item})
		}
	}
	state.rows = rows
	return rows
}

func modelPickerRows(rows []pickerRow, items []researchPickerItem, prefs modelPickerPreferences, query string) []pickerRow {
	hidden := hiddenModelSet(prefs.hidden)
	terms := strings.Fields(strings.ToLower(query))
	capacity := len(items)
	if len(terms) > 0 {
		capacity = min(64, capacity)
	}
	available := make(map[string]int, capacity)
	for i, item := range items {
		if !itemShown(item, hidden) || !modelMatches(item, terms) {
			continue
		}
		if previous, exists := available[item.value]; !exists || item.current && !items[previous].current {
			available[item.value] = i
		}
	}
	appendFavorites := func(values, section string) {
		if len(terms) > 0 {
			section = ""
		}
		for value := range strings.SplitSeq(values, "\n") {
			if position, ok := available[value]; ok {
				item := items[position]
				rows = append(rows, pickerRow{section: section, item: item, showProvider: item.provider != ""})
				delete(available, value)
				section = ""
			}
		}
	}
	appendFavorites(prefs.pinned, "Pinned")
	appendFavorites(prefs.recent, "Recent")
	if len(terms) > 0 {
		for i, item := range items {
			if position, ok := available[item.value]; ok && position == i {
				rows = append(rows, pickerRow{item: item, showProvider: item.provider != ""})
			}
		}
		return rows
	}
	providers := make(map[string][]int)
	for i, item := range items {
		if position, ok := available[item.value]; ok && position == i {
			providers[item.provider] = append(providers[item.provider], i)
		}
	}
	names := make([]string, 0, len(providers))
	for name := range providers {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		if order := strings.Compare(providerLabel(a), providerLabel(b)); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})
	inline := len(rows) == 0 && len(names) == len(available)
	for _, provider := range names {
		if inline && provider != "" {
			rows = append(rows, pickerRow{item: items[providers[provider][0]], showProvider: true})
			continue
		}
		section := providerLabel(provider)
		if provider == "" {
			section = "Models"
		}
		for _, position := range providers[provider] {
			rows = append(rows, pickerRow{section: section, item: items[position]})
			section = ""
		}
	}
	return rows
}

func modelMatches(item researchPickerItem, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	provider := item.provider
	if provider != "" {
		provider += " " + providerLabel(provider)
	}
	search := strings.ToLower(item.label + " " + item.value + " " + item.detail + " " + provider)
	return !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(search, term) })
}
