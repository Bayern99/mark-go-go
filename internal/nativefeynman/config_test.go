package nativefeynman

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestResearchConfigPickersUseAgentFallbackAndKeepExtraOrder(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.models = nil
	p.state.thinking = nil
	p.state.session.Model = nil
	p.state.thinkingLevel = ""
	p.state.session.ThinkingLevel = ""
	p.state.configs = []feynman.ResearchConfig{
		{ID: "steering_mode", Name: "Steering", CurrentValue: "queue", Options: []feynman.ResearchConfigValue{{Value: "queue", Name: "Queue"}, {Value: "interrupt", Name: "Interrupt"}}},
		{ID: "model", Category: "model", CurrentValue: "local/terra", Options: []feynman.ResearchConfigValue{{Value: "local/terra", Name: "Terra", Description: "Local model"}}},
		{ID: "thinking_level", Category: "thinking", CurrentValue: "high", Options: []feynman.ResearchConfigValue{{Value: "high", Name: "High"}}},
		{ID: "follow_up_mode", Name: "Follow up", CurrentValue: "queue", Options: []feynman.ResearchConfigValue{{Value: "queue", Name: "Queue"}}},
	}

	pickers := p.researchConfigPickers()
	if len(pickers) != 4 {
		t.Fatalf("picker count = %d, want model, thinking and two agent settings", len(pickers))
	}
	if pickers[0].key != "model" || pickers[0].icon != portrait.IconCube || currentResearchPickerLabel(pickers[0]) != "Terra" {
		t.Errorf("model picker = %+v, current label %q", pickers[0], currentResearchPickerLabel(pickers[0]))
	}
	if pickers[1].key != "thinking" || pickers[1].icon != portrait.IconSlidersHorizontal || currentResearchPickerLabel(pickers[1]) != "High" {
		t.Errorf("thinking picker = %+v, current label %q", pickers[1], currentResearchPickerLabel(pickers[1]))
	}
	if pickers[2].key != "config-steering_mode" || pickers[3].key != "config-follow_up_mode" {
		t.Errorf("extra agent settings changed order: %q, %q", pickers[2].key, pickers[3].key)
	}
}

func TestResearchPickerReflectsAReplacedCatalogAndSessionSelection(t *testing.T) {
	p := fixtureReadyPanel()
	first := p.researchConfigPickers()[0]
	if currentResearchPickerLabel(first) != "Claude Sonnet 4.5" {
		t.Fatal("fixture's initial model is missing")
	}
	updated := slices.Clone(p.state.models)
	updated[0].Name = "Updated label"
	p.state.receive(feynman.ResearchUpdate{Kind: "config", Root: p.state.root, Models: updated})
	second := p.researchConfigPickers()[0]
	if currentResearchPickerLabel(second) != "Updated label" {
		t.Fatal("replacing the catalog with one of equal length left stale models")
	}
	p.state.session.Model = &updated[1]
	third := p.researchConfigPickers()[0]
	if currentResearchPickerLabel(third) != "GPT-5.4" || third.items[0].current || !third.items[1].current {
		t.Fatal("the menu did not follow a change of the current model")
	}
}

func fixtureResearchPicker(selected *string) researchPicker {
	return researchPicker{
		key: "model", label: "Model", current: "anthropic/claude", icon: portrait.IconCube,
		items: []researchPickerItem{
			{value: "anthropic/claude", label: "Claude Sonnet", provider: "anthropic", description: "Use anthropic model claude", current: true},
			{value: "openai/gpt", label: "GPT Terra", provider: "openai", description: "Use openai model gpt"},
			{value: "local/hold", label: "Slow Model", provider: "local", description: "Use local model hold"},
		},
		onSelect: func(value string) { *selected = value },
	}
}

func newResearchPickerTester(p *panel, picker researchPicker) *ui.Tester {
	return ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End), s.Padding(20)).Children(func() {
			p.configPicker(picker)
		})
	}, 420, 500)
}

func TestResearchPickerOpensAboveAndFiltersThenSelects(t *testing.T) {
	selected := ""
	p := &panel{collapsed: make(map[string]*ui.Signal[bool])}
	app := newResearchPickerTester(p, fixtureResearchPicker(&selected))
	app.Frame()
	trigger, ok := app.AccessByRole(ui.RoleButton, "Model")
	if !ok {
		t.Fatal("missing compact Model trigger")
	}
	if trigger.Value != "Claude Sonnet" {
		t.Fatalf("Model trigger value = %q, want the current model label", trigger.Value)
	}
	if err := app.Click("Model"); err != nil {
		t.Fatalf("open Model picker: %v", err)
	}
	app.Frame()
	if !app.Focused("Find Model") {
		t.Fatal("opening the picker did not focus its filter")
	}
	popup, ok := app.AccessByRole(ui.RolePopup, "Model options")
	if !ok {
		t.Fatal("Model picker has no named popup")
	}
	trigger, _ = app.AccessByRole(ui.RoleButton, "Model")
	if popup.Bounds.Y+popup.Bounds.H > trigger.Bounds.Y {
		t.Fatalf("popup bounds %+v are not above trigger %+v", popup.Bounds, trigger.Bounds)
	}

	app.Type("gpt")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Use openai model gpt"); !ok {
		t.Fatal("filter did not retain the matching GPT model")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Use anthropic model claude"); ok {
		t.Fatal("filter left a non-matching Claude option")
	}
	app.Key(0, ui.KeyDown)
	app.Frame()
	if !app.Focused("Find Model") {
		t.Fatal("ArrowDown moved focus out of the model filter")
	}
	app.Type(" terra")
	app.Frame()
	if !app.Focused("Find Model") || p.pickerState("model").query != "gpt terra" {
		t.Fatal("continued typing after ArrowDown did not update the model filter")
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if selected != "openai/gpt" {
		t.Fatalf("selected model = %q, want openai/gpt", selected)
	}
	if _, ok := app.AccessByRole(ui.RolePopup, "Model options"); ok {
		t.Fatal("selecting a model did not close the popup")
	}
	if !app.Focused("Model") {
		t.Fatal("selecting a model did not restore focus to its trigger")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestResearchPickerPaintsModelRowsAtDoubleScale(t *testing.T) {
	selected := ""
	p := &panel{collapsed: make(map[string]*ui.Signal[bool])}
	app := newResearchPickerTester(p, fixtureResearchPicker(&selected))
	app.SetScale(2)
	app.Frame()
	if err := app.Click("Model"); err != nil {
		t.Fatal(err)
	}
	app.Advance(time.Second)
	app.Frame()
	row, ok := app.AccessByRole(ui.RoleButton, "Use anthropic model claude")
	if !ok {
		t.Fatal("current model row is missing")
	}
	ink := 0
	img := app.Image()
	for y := int(row.Bounds.Y * 2); y < int((row.Bounds.Y+row.Bounds.H)*2); y++ {
		for x := int(row.Bounds.X * 2); x < int((row.Bounds.X+row.Bounds.W)*2); x++ {
			px := img.RGBAAt(x, y)
			if int(px.R)+int(px.G)+int(px.B) < 450 {
				ink++
			}
		}
	}
	if ink < 10 {
		t.Fatalf("current model row has only %d dark pixels; bounds=%+v", ink, row.Bounds)
	}
}

func TestResearchPickerArrowKeysWrapThroughOptions(t *testing.T) {
	for _, tt := range []struct {
		name string
		keys []ui.Key
		want string
	}{
		{"next model", []ui.Key{ui.KeyDown}, "local/hold"},
		{"wrap up", []ui.Key{ui.KeyUp}, "openai/gpt"},
		{"wrap down", []ui.Key{ui.KeyUp, ui.KeyDown}, "anthropic/claude"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			selected := ""
			app := newResearchPickerTester(&panel{}, fixtureResearchPicker(&selected))
			if err := app.Click("Model"); err != nil {
				t.Fatal(err)
			}
			for _, key := range tt.keys {
				app.Key(0, key)
				if !app.Focused("Find Model") {
					t.Fatalf("after %v, focus left the model filter", key)
				}
			}
			app.Key(0, ui.KeyEnter)
			if selected != tt.want {
				t.Fatalf("selected model = %q, want %q", selected, tt.want)
			}
		})
	}
}

func TestResearchPickerEscapeRestoresTriggerAndResetsFilter(t *testing.T) {
	selected := ""
	p := &panel{collapsed: make(map[string]*ui.Signal[bool])}
	app := newResearchPickerTester(p, fixtureResearchPicker(&selected))
	app.Frame()
	if err := app.Click("Model"); err != nil {
		t.Fatalf("open Model picker: %v", err)
	}
	app.Frame()
	app.Type("gpt")
	app.Frame()
	app.Key(0, ui.KeyEscape)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RolePopup, "Model options"); ok {
		t.Fatal("Escape did not close the picker")
	}
	if !app.Focused("Model") {
		t.Fatal("Escape did not restore focus to the Model trigger")
	}
	if selected != "" {
		t.Fatalf("Escape unexpectedly selected %q", selected)
	}
	if err := app.Click("Model"); err != nil {
		t.Fatalf("reopen Model picker: %v", err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Use anthropic model claude"); !ok {
		t.Fatal("reopening the picker retained the previous filter")
	}
	if filter, ok := app.AccessByRole(ui.RoleTextField, "Find Model"); !ok || filter.Value != "" {
		t.Fatalf("reopened filter = %+v, present=%t; want an empty query", filter, ok)
	}
}

func TestModelPickerGroupsByProviderWithPinnedAndRecent(t *testing.T) {
	selected := ""
	p := &panel{collapsed: make(map[string]*ui.Signal[bool])}
	p.toggleModelPinned("local/hold")
	p.rememberModel("openai/gpt")
	app := newResearchPickerTester(p, fixtureResearchPicker(&selected))
	app.Frame()
	if err := app.Click("Model"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	for _, want := range []string{"Pinned", "Recent", "Anthropic"} {
		if _, ok := app.AccessByRole(ui.RoleHeading, want); !ok {
			t.Errorf("empty query has no %q section", want)
		}
	}
	for _, name := range []string{"Use local model hold", "Use openai model gpt", "Use anthropic model claude"} {
		if _, ok := app.AccessByRole(ui.RoleButton, name); !ok {
			t.Errorf("missing %q", name)
		}
	}
	for _, noise := range []string{"◇", "◉", "$", "200000", "tokens"} {
		for _, text := range app.Texts() {
			if strings.Contains(text, noise) {
				t.Errorf("picker shows %q in %q", noise, text)
			}
		}
	}
	if claude, ok := app.AccessByRole(ui.RoleButton, "Use anthropic model claude"); !ok || !claude.Checked {
		t.Fatalf("grouped list lost the current model or its check: %+v", claude)
	}
	app.Type("o")
	app.Frame()
	if !app.HasText("OpenAI") || !app.HasText("Local") {
		t.Errorf("cross-provider search does not name each match's provider: %v", app.Texts())
	}
	if err := app.Click("Use openai model gpt"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if recent := p.modelList(recentModelsPreference); selected != "openai/gpt" || len(recent) == 0 || recent[0] != selected {
		t.Fatalf("selected %q, recent %v; want openai/gpt selected and remembered first", selected, recent)
	}
}

func TestHiddenModelsLeaveThePickerButNotTheCurrentOne(t *testing.T) {
	selected := ""
	p := &panel{collapsed: make(map[string]*ui.Signal[bool])}
	p.setModelShown("openai/gpt", false)
	p.setModelShown("anthropic/claude", false)
	app := newResearchPickerTester(p, fixtureResearchPicker(&selected))
	app.Frame()
	_ = app.Click("Model")
	app.Frame()
	app.Type("a")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Use local model hold"); !ok {
		t.Error("search lost a shown model")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Use openai model gpt"); ok {
		t.Error("a model hidden from the picker is still listed")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Use anthropic model claude"); !ok {
		t.Error("the current model disappeared because it was hidden")
	}
}

func TestVirtualizedModelPickerKeyboardNavigationAndSelection(t *testing.T) {
	for _, tt := range []struct {
		name         string
		current, end int
		key          ui.Key
	}{
		{"first to last", 0, 199, ui.KeyUp},
		{"last to first", 199, 0, ui.KeyDown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			selected := ""
			picker := benchModelPicker200()
			picker.items[0].current = false
			picker.items[tt.current].current = true
			picker.current = picker.items[tt.current].value
			picker.onSelect = func(value string) { selected = value }
			app := newResearchPickerTester(&panel{}, picker)
			if err := app.Click("Model"); err != nil {
				t.Fatal(err)
			}
			app.Frame()
			current, ok := app.AccessByRole(ui.RoleButton, picker.items[tt.current].description)
			if !ok || !current.Checked || current.Offscreen {
				t.Fatalf("current model %s is not visibly checked: %+v", picker.current, current)
			}
			if _, ok := app.AccessByRole(ui.RoleButton, picker.items[tt.end].description); ok {
				t.Fatalf("offscreen model %s was eagerly built", picker.items[tt.end].value)
			}
			app.Key(0, tt.key)
			app.Frame()
			app.Frame()
			if end, ok := app.AccessByRole(ui.RoleButton, picker.items[tt.end].description); !ok || end.Offscreen {
				t.Fatalf("wrapping did not reveal %s", picker.items[tt.end].value)
			}
			app.Key(0, ui.KeyEnter)
			if want := picker.items[tt.end].value; selected != want {
				t.Fatalf("selected %q, want %q", selected, want)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestResearchPickerRowsStayCrispWithoutWholeListGrayVeil(t *testing.T) {
	selected := ""
	p := &panel{collapsed: make(map[string]*ui.Signal[bool])}
	app := newResearchPickerTester(p, fixtureResearchPicker(&selected))
	app.Frame()
	if err := app.Click("Model"); err != nil {
		t.Fatalf("open Model picker: %v", err)
	}
	app.Advance(300 * time.Millisecond)

	row, ok := app.AccessByRole(ui.RoleButton, "Use openai model gpt")
	if !ok {
		t.Fatal("missing unselected OpenAI model")
	}
	img := app.Image()
	wantBg := portrait.Resolve(portrait.DefaultSpace, false).Materials.Pop.From
	bgPx := img.RGBAAt(int(row.Bounds.X+row.Bounds.W-24), int(row.Bounds.Y+row.Bounds.H/2))
	closeEnough := func(a, b uint8) bool {
		d := int(a) - int(b)
		return d >= -2 && d <= 2
	}
	if !closeEnough(bgPx.R, wantBg.R) || !closeEnough(bgPx.G, wantBg.G) || !closeEnough(bgPx.B, wantBg.B) {
		t.Fatalf("unselected picker row background rgb(%d,%d,%d) veiled, want crisp Pop rgb(%d,%d,%d)", bgPx.R, bgPx.G, bgPx.B, wantBg.R, wantBg.G, wantBg.B)
	}
	minLuma := uint32(255 * 3)
	for y := int(row.Bounds.Y + 4); y < int(row.Bounds.Y+row.Bounds.H/2+4); y++ {
		for x := int(row.Bounds.X + 8); x < int(row.Bounds.X+70); x++ {
			px := img.RGBAAt(x, y)
			if l := uint32(px.R) + uint32(px.G) + uint32(px.B); l < minLuma {
				minLuma = l
			}
		}
	}
	if minLuma > 180 {
		t.Fatalf("unselected picker row text darkest RGB sum = %d (washed out gray), want crisp dark ink <= 180", minLuma)
	}
}
