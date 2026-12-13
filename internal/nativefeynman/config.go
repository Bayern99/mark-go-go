package nativefeynman

import (
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

type researchPickerItem struct {
	provider    string
	value       string
	label       string
	detail      string
	description string
	current     bool
}

type researchPicker struct {
	key      string
	label    string
	current  string
	icon     portrait.Icon
	items    []researchPickerItem
	disabled bool
	onSelect func(value string)
}

const pickerVirtualThreshold = 16

type researchPickerState struct {
	query        string
	cursor       int
	reset        bool
	scrollCursor bool
	focusCursor  bool
	list         ui.ListState
	rows         []pickerRow
	modelCache   modelPickerCache
	viewport     float32
}

func (p *panel) pickerState(key string) *researchPickerState {
	if p.pickerStates == nil {
		p.pickerStates = make(map[string]*researchPickerState)
	}
	if p.pickerStates[key] == nil {
		p.pickerStates[key] = &researchPickerState{}
	}
	return p.pickerStates[key]
}

func researchModelKey(model feynman.ResearchModel) string {
	if model.Provider != "" {
		return model.Provider + "/" + model.ID
	}
	return model.ID
}

func researchModelLabel(model feynman.ResearchModel) string {
	if model.Name != "" {
		return model.Name
	}
	return model.ID
}

func researchLevelLabel(level string) string {
	switch level {
	case "":
		return ""
	case "xhigh":
		return "Extra high"
	default:
		return strings.ToUpper(level[:1]) + level[1:]
	}
}

func isModelConfig(config feynman.ResearchConfig) bool {
	return config.ID == "model" || config.Category == "model"
}

func isThinkingConfig(config feynman.ResearchConfig) bool {
	return config.ID == "thinking_level" || config.Category == "thinking"
}

func configItems(config feynman.ResearchConfig, current string, description func(feynman.ResearchConfigValue) string) []researchPickerItem {
	items := make([]researchPickerItem, 0, len(config.Options))
	for _, option := range config.Options {
		items = append(items, researchPickerItem{
			value: option.Value, label: option.Name, detail: option.Description,
			description: description(option), current: option.Value == current,
		})
	}
	return items
}

func (s *paneState) modelChoices(current string) []researchPickerItem {
	if len(s.modelOptions) != len(s.models) {
		s.modelOptions = make([]researchPickerItem, len(s.models))
		for i, model := range s.models {
			s.modelOptions[i] = researchPickerItem{
				value: researchModelKey(model), label: researchModelLabel(model), provider: model.Provider,
				description: "Use " + model.Provider + " model " + model.ID,
			}
		}
	}
	for i := range s.modelOptions {
		s.modelOptions[i].current = s.modelOptions[i].value == current
	}
	return s.modelOptions
}

func (p *panel) researchConfigPickers() []researchPicker {
	s := p.state
	disabled := s.status != statusReady || s.cliBusy
	pickers := make([]researchPicker, 0, 2+len(s.configs))

	var modelConfig *feynman.ResearchConfig
	for i := range s.configs {
		if isModelConfig(s.configs[i]) {
			modelConfig = &s.configs[i]
			break
		}
	}
	currentModel := ""
	if s.session.Model != nil {
		currentModel = researchModelKey(*s.session.Model)
	} else if modelConfig != nil {
		currentModel = modelConfig.CurrentValue
	}
	var modelItems []researchPickerItem
	if len(s.models) > 0 {
		modelItems = s.modelChoices(currentModel)
	} else if modelConfig != nil {
		modelItems = configItems(*modelConfig, currentModel, func(option feynman.ResearchConfigValue) string {
			return "Use " + option.Name + " as the research model"
		})
	}
	if len(modelItems) > 0 {
		pickers = append(pickers, researchPicker{
			key: "model", label: "Model", current: currentModel, icon: portrait.IconCube,
			items: modelItems, disabled: disabled, onSelect: p.setResearchModel,
		})
	}

	var thinkingConfig *feynman.ResearchConfig
	for i := range s.configs {
		if isThinkingConfig(s.configs[i]) {
			thinkingConfig = &s.configs[i]
			break
		}
	}
	currentThinking := s.thinkingLevel
	if currentThinking == "" {
		currentThinking = s.session.ThinkingLevel
	}
	if currentThinking == "" && thinkingConfig != nil {
		currentThinking = thinkingConfig.CurrentValue
	}
	var thinkingItems []researchPickerItem
	if len(s.thinking) > 0 {
		thinkingItems = make([]researchPickerItem, 0, len(s.thinking))
		for _, level := range s.thinking {
			thinkingItems = append(thinkingItems, researchPickerItem{
				value: level, label: researchLevelLabel(level),
				description: "Set thinking level to " + level, current: level == currentThinking,
			})
		}
	} else if thinkingConfig != nil {
		thinkingItems = configItems(*thinkingConfig, currentThinking, func(option feynman.ResearchConfigValue) string {
			return "Set thinking level to " + option.Value
		})
	}
	if len(thinkingItems) > 0 {
		pickers = append(pickers, researchPicker{
			key: "thinking", label: "Thinking level", current: currentThinking, icon: portrait.IconSlidersHorizontal,
			items: thinkingItems, disabled: disabled,
			onSelect: func(value string) {
				if len(p.state.thinking) > 0 {
					p.setResearchThinking(value)
					return
				}
				p.setResearchConfig("thinking_level", value)
			},
		})
	}

	for i := range s.configs {
		config := &s.configs[i]
		if isModelConfig(*config) || isThinkingConfig(*config) || len(config.Options) == 0 {
			continue
		}
		label := config.Name
		if label == "" {
			label = config.ID
		}
		id := config.ID
		pickers = append(pickers, researchPicker{
			key: "config-" + id, label: label, current: config.CurrentValue, icon: portrait.IconSlidersHorizontal,
			items: configItems(*config, config.CurrentValue, func(option feynman.ResearchConfigValue) string {
				return "Set " + label + " to " + option.Name
			}),
			disabled: disabled,
			onSelect: func(value string) { p.setResearchConfig(id, value) },
		})
	}
	return pickers
}

func (p *panel) setResearchModel(value string) {
	s := p.state
	for _, model := range s.models {
		if researchModelKey(model) != value {
			continue
		}
		p.runUpdate(func() (func(), error) {
			got, err := p.host.SetModel(p.window.Context(), s.root, model.Provider, model.ID)
			return func() { s.session.Model = &got }, err
		})
		return
	}
	if provider, modelID, ok := strings.Cut(value, "/"); ok && provider != "" && modelID != "" {
		p.runUpdate(func() (func(), error) {
			got, err := p.host.SetModel(p.window.Context(), s.root, provider, modelID)
			return func() { s.session.Model = &got }, err
		})
		return
	}
	p.setResearchConfig("model", value)
}

func (p *panel) setResearchThinking(level string) {
	s := p.state
	p.runUpdate(func() (func(), error) {
		err := p.host.SetThinkingLevel(p.window.Context(), s.root, level)
		return func() { s.thinkingLevel = level }, err
	})
}

func (p *panel) setResearchConfig(id, value string) {
	s := p.state
	p.runUpdate(func() (func(), error) {
		err := p.host.SetConfig(p.window.Context(), s.root, id, value)
		return func() {
			for i := range s.configs {
				if s.configs[i].ID == id {
					s.configs[i].CurrentValue = value
				}
			}
			if isThinkingConfig(feynman.ResearchConfig{ID: id}) {
				s.thinkingLevel = value
			}
		}, err
	})
}

func currentResearchPickerLabel(picker researchPicker) string {
	for _, item := range picker.items {
		if item.value == picker.current {
			return item.label
		}
	}
	if picker.current != "" {
		return picker.current
	}
	return picker.label
}

func matchingResearchPickerItems(items []researchPickerItem, query string) []researchPickerItem {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return items
	}
	matches := make([]researchPickerItem, 0, len(items))
	for _, item := range items {
		search := strings.ToLower(item.label + " " + item.value + " " + item.detail)
		if strings.Contains(search, query) {
			matches = append(matches, item)
		}
	}
	return matches
}

func (p *panel) closeResearchPickers() {
	p.pickerKey = ""
}

func (p *panel) pickerButton(c *ui.Context, picker researchPicker, available float32) ui.Element {
	open := p.pickerKey == picker.key
	label := currentResearchPickerLabel(picker)
	icon := picker.icon
	if available < researchComposerNarrow || picker.key == "thinking" && available < wideComposerTools {
		icon = portrait.IconNone
	}
	b := menuTrigger(c.Key("research-config-"+picker.key), picker.label, label, picker.label+": "+label, icon, open, picker.disabled)
	if menuActivated(b) {
		if open {
			p.closeResearchPickers()
		} else {
			if p.state != nil {
				p.dismissActions()
			}
			state := p.pickerState(picker.key)
			state.query, state.reset, state.focusCursor = "", true, false
			p.pickerKey = picker.key
		}
	}
	return b
}

func (p *panel) pickerMenu(c *ui.Context, bar, button ui.Element, picker researchPicker) {
	state := p.pickerState(picker.key)
	search := picker.key == "model" || len(picker.items) > 8
	width, chrome := portrait.Form.MenuMax, float32(0)
	if search {
		chrome += portrait.Form.FieldCompact + portrait.Form.PopoverGap
	} else if picker.key == "thinking" {
		width = portrait.Form.MenuMin
	} else {
		width = portrait.Form.PopupMenuMin
	}
	if picker.key == "model" {
		chrome += portrait.Sizes.Regular + portrait.Editor.Hairline + 2*portrait.Form.PopoverGap
	}
	menu := composerMenuLayout(c, bar, button, width, chrome)
	popup := composerMenu(c, button, menu, picker.label+" options", func(panel ui.Element) {
		var filter ui.Element
		var queryChanged bool
		if search {
			panel.ObserveInput(func(event ui.InputEvent) {
				if event.Kind == ui.InputKeyDown && event.Mods == 0 {
					state.moveCursor(event.Key, false)
				}
			})
			filter = portrait.SearchField(c, &state.query, portrait.SearchSpec{
				Label: "Find " + picker.label, Placeholder: "Find " + strings.ToLower(picker.label) + "…", Size: portrait.Form.FieldCompact,
			}).Input()
			queryChanged = filter.Changed()
			if queryChanged {
				state.cursor, state.scrollCursor = 0, true
			}
			if state.reset {
				filter.Focus()
			}
		}
		var selectedValue string
		keepSelection := !state.reset && !queryChanged && state.cursor < len(state.rows)
		if keepSelection {
			selectedValue = state.rows[state.cursor].item.value
		}
		rows := p.pickerRows(picker, state)
		selectionRemoved := false
		if state.reset {
			state.reset = false
			state.cursor = max(0, slices.IndexFunc(rows, func(r pickerRow) bool { return r.item.current }))
			state.scrollCursor = true
			state.focusCursor = !search
		} else if keepSelection && (state.cursor >= len(rows) || rows[state.cursor].item.value != selectedValue) {
			if position := slices.IndexFunc(rows, func(r pickerRow) bool { return r.item.value == selectedValue }); position >= 0 {
				state.cursor, state.scrollCursor = position, true
			} else {
				selectionRemoved = true
			}
		}
		if state.query == "" {
			state.viewport = pickerContentHeight(rows)
		}
		state.cursor = max(0, min(state.cursor, len(rows)-1))
		choose := func(row pickerRow) {
			p.closeResearchPickers()
			if picker.key == "model" {
				p.rememberModel(row.item.value)
			}
			picker.onSelect(row.item.value)
			button.Focus(ui.FocusOptions{PreventScroll: true})
		}
		if filter.Valid() && filter.Submitted() && len(rows) > 0 && !selectionRemoved {
			choose(rows[state.cursor])
			return
		}
		height := min(menu.listHeight, state.viewport)
		draw := func(i int) {
			row := rows[i]
			option := pickerRowView(c, picker, row, i == state.cursor)
			if i == state.cursor && state.scrollCursor && len(rows) <= pickerVirtualThreshold {
				option.ScrollIntoView()
			}
			if state.focusCursor && i == state.cursor {
				option.Focus()
				state.focusCursor = false
			}
			if option.Clicked() {
				choose(row)
			}
		}
		key := "research-picker-options-" + picker.key
		if len(rows) > pickerVirtualThreshold {
			if state.scrollCursor {
				state.list.ScrollIntoView(state.cursor)
			}
			ui.List(c.Key(key), &state.list, len(rows), draw).Height(height).FillWidth().Label(picker.label + " choices")
		} else {
			ui.Scroll(c.Key(key)).Height(height).FillWidth().Label(picker.label + " choices").Children(func() {
				if len(rows) == 0 {
					mutedText(c, "No matching "+strings.ToLower(picker.label))
				}
				for i := range rows {
					draw(i)
				}
			})
		}
		state.scrollCursor = false
		if picker.key == "model" {
			ui.Box(c).FillWidth().Height(portrait.Editor.Hairline).Background(portrait.Colors.Line).AccessHidden(true)
			manage := portrait.ButtonWith(c.Key("manage-models"), "Manage models & providers…", "Manage models and providers", portrait.ButtonSpec{
				Look: portrait.Quiet, Size: portrait.Sizes.Regular, Leading: portrait.IconGear,
			}).FillWidth().Justify(ui.Start)
			if manage.Clicked() {
				p.closeResearchPickers()
				p.openSettings("models", c.KeyboardInput())
			}
		}
	})
	if !search && popup.Valid() {
		switch {
		case popup.Shortcut(0, ui.KeyDown):
			state.moveCursor(ui.KeyDown, true)
		case popup.Shortcut(0, ui.KeyUp):
			state.moveCursor(ui.KeyUp, true)
		}
	}
	if popup.Dismissed() {
		p.closeResearchPickers()
		if !popup.PressedOutside() && !popup.PressedInside() {
			button.Focus(ui.FocusOptions{PreventScroll: true})
		}
	}
}

func pickerContentHeight(rows []pickerRow) float32 {
	var height float32
	for _, row := range rows {
		if row.section != "" {
			height += portrait.Sizes.Compact
		}
		height += optionHeight(row.item.detail)
		if height >= portrait.Form.ListMax {
			break
		}
	}
	return max(portrait.Sizes.Regular, height)
}

func (state *researchPickerState) moveCursor(key ui.Key, focusRow bool) {
	if key != ui.KeyDown && key != ui.KeyUp {
		return
	}
	rows := state.rows
	if len(rows) == 0 {
		return
	}
	delta := 1
	if key == ui.KeyUp {
		delta = -1
	}
	state.cursor = (state.cursor + len(rows) + delta) % len(rows)
	state.focusCursor = focusRow
	state.scrollCursor = true
}

func pickerRowView(c *ui.Context, picker researchPicker, row pickerRow, highlighted bool) ui.Element {
	if row.section != "" {
		ui.Row(c).FillWidth().Height(portrait.Sizes.Compact).AlignItems(ui.Center).Padding(0, portrait.Form.PadX).Children(func() {
			portrait.SectionLabel(c, row.section).SingleLine().Ellipsis("…").Role(ui.RoleHeading)
		})
	}
	provider := ""
	if row.showProvider {
		provider = providerLabel(row.item.provider)
	}
	key := "research-picker-option-" + picker.key + "-" + row.item.value
	option := menuOption(c.Key(key), row.label(), row.item.label, row.item.detail, provider, row.item.current, highlighted).
		Checked(row.item.current).AccessSelected(row.item.current)
	if provider != "" && !row.item.current {
		option.Padding(0, portrait.Form.PadX+portrait.IconSizes.S+portrait.Form.Gap, 0, portrait.Form.PadX)
	}
	return option
}
