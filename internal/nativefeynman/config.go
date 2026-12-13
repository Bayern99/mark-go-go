package nativefeynman

import (
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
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
	querySig     *ui.Signal[string]
	cursor       int
	cursorSig    *ui.Signal[int]
	reset        bool
	scrollCursor bool
	focusCursor  bool
	rows         []pickerRow
	modelCache   modelPickerCache
	viewport     float32
}

func (state *researchPickerState) querySignal() *ui.Signal[string] {
	if state.querySig == nil {
		state.querySig = ui.NewSignal(state.query)
	}
	return state.querySig
}

func (state *researchPickerState) setQuery(q string) {
	state.query = q
	if state.querySig != nil {
		state.querySig.Set(q)
	}
}

func (state *researchPickerState) setCursor(i int) {
	state.cursor = i
	if state.cursorSig != nil {
		state.cursorSig.Set(i)
	}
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
			return func() {
				s.session.Model = &got
				s.bumpConfig()
			}, err
		})
		return
	}
	if provider, modelID, ok := strings.Cut(value, "/"); ok && provider != "" && modelID != "" {
		p.runUpdate(func() (func(), error) {
			got, err := p.host.SetModel(p.window.Context(), s.root, provider, modelID)
			return func() {
				s.session.Model = &got
				s.bumpConfig()
			}, err
		})
		return
	}
	p.setResearchConfig("model", value)
}

func (p *panel) setResearchThinking(level string) {
	s := p.state
	p.runUpdate(func() (func(), error) {
		err := p.host.SetThinkingLevel(p.window.Context(), s.root, level)
		return func() {
			s.thinkingLevel = level
			s.bumpConfig()
		}, err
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
			s.bumpConfig()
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
	p.setPickerKey("")
}

func (p *panel) pickerButton(picker researchPicker, available func() float32) ui.Element {
	pickerKeySig := p.pickerKeySignal()
	label := currentResearchPickerLabel(picker)
	iconFn := func() portrait.Icon {
		w := available()
		if w < researchComposerNarrow || picker.key == "thinking" && w < wideComposerTools {
			return portrait.IconNone
		}
		return picker.icon
	}
	b := menuTrigger(
		"research-picker-"+picker.key,
		picker.label,
		func() string { return label },
		func() string { return picker.label + ": " + label },
		iconFn,
		func() bool { return pickerKeySig.Get() == picker.key },
		func() bool { return picker.disabled },
	)
	bindMenuActivate(b, func() {
		if picker.disabled {
			return
		}
		if p.pickerKey == picker.key {
			p.closeResearchPickers()
		} else {
			if p.state != nil {
				p.dismissActions()
			}
			state := p.pickerState(picker.key)
			state.setQuery("")
			state.reset = true
			state.focusCursor = false
			p.setPickerKey(picker.key)
		}
	})
	return b
}

func (p *panel) pickerMenu(bar, button ui.Element, picker researchPicker) {
	c := ui.Current()
	state := p.pickerState(picker.key)
	querySig := state.querySignal()
	prefsRev := p.prefsRevSignal()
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
		chrome += portrait.Sizes.Regular + portrait.Hairline + 2*portrait.Form.PopoverGap
	}
	geometry, place := composerMenuPlacement(bar, button, width, chrome)

	initialRows := p.pickerRows(picker, state)
	if state.reset {
		state.reset = false
		state.cursor = max(0, slices.IndexFunc(initialRows, func(r pickerRow) bool { return r.item.current }))
		state.scrollCursor = true
		state.focusCursor = !search
	}
	if state.query == "" {
		state.viewport = pickerContentHeight(initialRows)
	}
	state.cursor = max(0, min(state.cursor, len(initialRows)-1))
	cursorSig := ui.NewSignal(state.cursor)
	state.cursorSig = cursorSig

	rowsSig := ui.NewSignalFunc(slices.Clone(initialRows), nil)
	height := min(geometry.listHeight, state.viewport)
	openSig := ui.NewSignal(true)
	selectionRemoved := false
	var pressedOut bool
	var listEl *ui.ListElement[pickerRow, string]
	rowEls := make(map[int]ui.Element)

	choose := func(row pickerRow) {
		p.closeResearchPickers()
		if picker.key == "model" {
			p.rememberModel(row.item.value)
		}
		if picker.onSelect != nil {
			picker.onSelect(row.item.value)
		}
		if button.Valid() {
			button.Focus(ui.FocusOptions{PreventScroll: true})
		}
	}

	recomputeRows := func(queryChanged bool) {
		prevRows := state.rows
		curIdx := state.cursor
		var selectedValue string
		keepSelection := !queryChanged && curIdx >= 0 && curIdx < len(prevRows)
		if keepSelection {
			selectedValue = prevRows[curIdx].item.value
		}
		rows := p.pickerRows(picker, state)
		selectionRemoved = false
		nextCursor := curIdx
		if queryChanged {
			nextCursor = 0
		} else if keepSelection && (nextCursor >= len(rows) || rows[nextCursor].item.value != selectedValue) {
			if position := slices.IndexFunc(rows, func(r pickerRow) bool { return r.item.value == selectedValue }); position >= 0 {
				nextCursor = position
			} else {
				selectionRemoved = true
			}
		}
		nextCursor = max(0, min(nextCursor, len(rows)-1))
		state.setCursor(nextCursor)
		rowsSig.Set(slices.Clone(rows))
		if listEl != nil && listEl.Valid() && len(rows) > 0 {
			listEl.ScrollTo(nextCursor, 0)
		}
	}

	lastQuery := state.query
	ui.Watch(querySig.Get, func(q, _ string) {
		if q == lastQuery {
			return
		}
		lastQuery = q
		state.query = q
		recomputeRows(true)
	})
	lastPrefs := prefsRev.Peek()
	ui.Watch(prefsRev.Get, func(rev, _ uint64) {
		if rev == lastPrefs {
			return
		}
		lastPrefs = rev
		recomputeRows(false)
	})

	composerMenu(button, openSig, geometry, place, picker.label+" options", func(panel ui.Element) {
		panel.OnPressOutside(func() {
			pressedOut = true
		})
		moveCursor := func(key ui.Key, focusRow bool) {
			rows := state.rows
			if len(rows) == 0 {
				return
			}
			delta := 1
			if key == ui.KeyUp {
				delta = -1
			}
			next := (state.cursor + len(rows) + delta) % len(rows)
			state.setCursor(next)
			if listEl != nil && listEl.Valid() {
				listEl.ScrollTo(next, 0)
			} else if el, ok := rowEls[next]; ok && el.Valid() {
				el.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
			if focusRow {
				if el, ok := rowEls[next]; ok && el.Valid() {
					el.Focus()
				}
			}
		}
		if search {
			panel.ObserveInput(func(event ui.InputEvent) {
				if event.Kind == ui.InputKeyDown && event.Mods == 0 && (event.Key == ui.KeyDown || event.Key == ui.KeyUp) {
					moveCursor(event.Key, false)
				}
			})
			filter := portrait.SearchField(querySig, portrait.SearchSpec{
				Label: "Find " + picker.label, Placeholder: "Find " + strings.ToLower(picker.label) + "…", Size: portrait.Form.FieldCompact,
			}).Input()
			filter.AutoFocus()
			filter.OnSubmit(func() {
				rows := state.rows
				if len(rows) > 0 && !selectionRemoved {
					idx := max(0, min(state.cursor, len(rows)-1))
					choose(rows[idx])
				}
			})
		} else {
			panel.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Mods != 0 {
					return false
				}
				if ev.Key == ui.KeyDown || ev.Key == ui.KeyUp {
					moveCursor(ev.Key, true)
					return true
				}
				return false
			})
		}

		key := "research-picker-options-" + picker.key
		ui.Show(func() bool { return len(rowsSig.Get()) > pickerVirtualThreshold }, func() {
			listEl = ui.List(rowsSig, func(r pickerRow) string {
				return r.section + "\x00" + r.item.value
			}, func(row pickerRow, r ui.ListRow) {
				option := pickerRowView(picker, row, func() bool { return r.Index() == cursorSig.Get() })
				option.OnClick(func() {
					choose(row)
				})
			}).RowStyle(style.Padding(0)).EstimatedRowHeight(portrait.Sizes.Regular)
			listEl.Key(key).Style(style.Height(height), style.Width(style.Fill)).Label(picker.label + " choices")
			if state.scrollCursor && len(state.rows) > 0 {
				target := state.cursor
				state.scrollCursor = false
				listEl.ScrollTo(target, style.Center)
			}
		}, func() {
			listEl = nil
			ui.ScrollView().Key(key).Style(style.Height(height), style.Width(style.Fill)).Label(picker.label + " choices").Children(func() {
				ui.Show(func() bool { return len(rowsSig.Get()) == 0 }, func() {
					mutedText("No matching " + strings.ToLower(picker.label))
				})
				ui.Dynamic(func() {
					rows := rowsSig.Get()
					clear(rowEls)
					for i, row := range rows {
						i, row := i, row
						option := pickerRowView(picker, row, func() bool { return i == cursorSig.Get() })
						rowEls[i] = option
						if state.focusCursor && i == state.cursor {
							option.AutoFocus()
							option.Focus(ui.FocusOptions{PreventScroll: true})
							state.focusCursor = false
						}
						option.OnClick(func() {
							choose(row)
						})
					}
				})
			})
		})
		if picker.key == "model" {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Height(portrait.Hairline),
				portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Line }),
			).AccessHidden(true)
			portrait.ButtonWith("Manage models & providers…", "Manage models and providers", portrait.ButtonSpec{
				Look: portrait.Quiet, Size: portrait.Sizes.Regular, Leading: portrait.IconGear,
			}).Key("manage-models").Style(style.Width(style.Fill), style.Justify(style.Start)).OnClick(func() {
				p.closeResearchPickers()
				p.openSettings("models", c.KeyboardInput())
			})
		}
	})

	ui.Watch(openSig.Get, func(now, was bool) {
		if was && !now {
			if p.pickerKey == picker.key {
				p.closeResearchPickers()
			}
			if !pressedOut && button.Valid() {
				button.Focus(ui.FocusOptions{PreventScroll: true})
			}
			pressedOut = false
		}
	})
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

func pickerRowView(picker researchPicker, row pickerRow, highlighted func() bool) ui.Element {
	if row.section != "" {
		ui.Row().Style(style.Width(style.Fill), style.Height(portrait.Sizes.Compact), style.Align(style.Center), style.Padding(0, portrait.Form.PadX)).Children(func() {
			portrait.SectionLabel(row.section).Style(style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleHeading)
		})
	}
	provider := ""
	if row.showProvider {
		provider = providerLabel(row.item.provider)
	}
	key := "research-picker-option-" + picker.key + "-" + row.item.value
	option := menuOption(key, row.label(), row.item.label, row.item.detail, provider, row.item.current, highlighted).
		Checked(row.item.current).AccessSelected(row.item.current)
	if provider != "" && !row.item.current {
		option.Style(style.Padding(0, portrait.Form.PadX+portrait.IconSizes.S+portrait.Form.Gap, 0, portrait.Form.PadX))
	}
	return option
}
