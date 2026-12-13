package nativefeynman

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestComposerMenusStayWithinTheDockAfterNarrowing(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
	p.state.includeDoc = true
	p.state.thinkingLevel = "xhigh"
	p.activeDocument = func() workspace.DocumentInfo {
		return workspace.DocumentInfo{
			ID: "document", Path: "/workspace/notes/Research notes.md", Name: "Research notes.md", WorkspaceRoot: p.state.root,
		}
	}
	widthSig := ui.NewSignal(float32(364))
	const rightEdge = 1272
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Position(s.Absolute), s.Top(48), s.Height(720), s.Dynamic(func() s.Attr {
				w := widthSig.Get()
				return s.Of(s.Left(rightEdge-w), s.Width(w))
			})).Children(func() {
				p.header()
				p.tabs()
				p.chat()
			})
		})
	}, 1280, 820)
	app.Frame()
	widthSig.Set(298)
	width := float32(298)
	app.Frame()
	app.Frame()
	access := func(role ui.AccessRole, name string) ui.AccessInfo {
		t.Helper()
		info, ok := app.AccessByRole(role, name)
		if !ok || info.Offscreen {
			t.Fatalf("missing %s", name)
		}
		return info
	}
	const actions = "Browse workflows, skills and extensions"
	attach := access(ui.RoleButton, "Attach source files").Bounds
	for _, name := range []string{"Include doc", "Send research prompt"} {
		if button := access(ui.RoleButton, name).Bounds; button.Y != attach.Y {
			t.Fatalf("%s at %v wraps below the attachment button at %v", name, button, attach)
		}
	}
	model := access(ui.RoleButton, "Model").Bounds
	level := access(ui.RoleButton, "Thinking level")
	if level.Value != "Extra high" {
		t.Fatalf("xhigh is displayed as %q", level.Value)
	}
	thinking := level.Bounds
	if gap := thinking.X - model.X - model.W; gap < 4 || gap > 6 || model.Y != thinking.Y {
		t.Fatalf("Model at %v and Thinking level at %v should share a row with a small gap", model, thinking)
	}
	prompt := access(ui.RoleTextField, "Research prompt").Bounds

	for _, next := range []struct{ trigger, popup string }{
		{actions, "Research actions"}, {"Model", "Model options"}, {"Thinking level", "Thinking level options"},
	} {
		if err := app.Click(next.trigger); err != nil {
			t.Fatal(err)
		}
		popup := access(ui.RolePopup, next.popup).Bounds
		if popup.X < rightEdge-width || popup.X+popup.W > rightEdge || popup.Y+popup.H > prompt.Y {
			t.Fatalf("%s extends beyond the available space: %v", next.popup, popup)
		}
		button := access(ui.RoleButton, next.trigger).Bounds
		gap := button.Y - popup.Y - popup.H
		if button.Y != model.Y || gap < 0 || gap > 8 || popup.X > button.X+button.W/2 || popup.X+popup.W < button.X+button.W/2 {
			t.Fatalf("%s at %v is detached from its trigger at %v", next.popup, popup, button)
		}
		if err := app.Click(next.trigger); err != nil {
			t.Fatal(err)
		}
		if _, found := app.AccessByRole(ui.RolePopup, next.popup); found {
			t.Fatalf("%s did not close on its own trigger", next.popup)
		}
	}
}

func TestComposerMenusSwitchWithoutCoveringThePromptOrOtherTriggers(t *testing.T) {
	for _, mode := range []struct {
		name    string
		reduced bool
	}{{name: "pointer"}, {name: "reduced motion", reduced: true}} {
		t.Run(mode.name, func(t *testing.T) {
			p := fixtureReadyPanel()
			p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}, {Name: "sources"}, {Name: "brainstorm"}}
			app := ui.NewTesterWith(func() { drawFixturePane(p, 376, 272) }, 480, 360,
				ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: mode.reduced}})
			const actions = "Browse workflows, skills and extensions"
			for _, next := range []struct{ trigger, popup string }{
				{actions, "Research actions"}, {"Model", "Model options"}, {actions, "Research actions"},
				{"Thinking level", "Thinking level options"}, {"Model", "Model options"},
			} {
				if err := app.Click(next.trigger); err != nil {
					t.Fatalf("could not switch to %s: %v", next.trigger, err)
				}
				popup, ok := app.AccessByRole(ui.RolePopup, next.popup)
				if !ok {
					t.Fatalf("%s did not open", next.popup)
				}
				prompt, _ := app.AccessByRole(ui.RoleTextField, "Research prompt")
				if popup.Bounds.Y+popup.Bounds.H > prompt.Bounds.Y {
					t.Fatalf("%s at %v covers the prompt at %v", next.popup, popup.Bounds, prompt.Bounds)
				}
				for _, info := range app.AccessAll() {
					if info.Role == ui.RolePopup && info.Name != next.popup {
						t.Fatalf("%s remained open behind %s", info.Name, next.popup)
					}
				}
				app.Advance(20 * time.Millisecond)
				if mode.reduced {
					after, _ := app.AccessByRole(ui.RolePopup, next.popup)
					if after.Bounds != popup.Bounds {
						t.Fatalf("%s moved from %v to %v with reduced motion", next.popup, popup.Bounds, after.Bounds)
					}
				}
			}
			if err := app.Click("Research prompt"); err != nil {
				t.Fatal(err)
			}
			if _, open := app.AccessByRole(ui.RolePopup, "Model options"); open || !app.Focused("Research prompt") {
				t.Fatal("clicking the prompt did not close the chooser and leave focus at the clicked prompt")
			}
		})
	}
}

func TestComposerMenuSwitchRemovesThePreviousSurface(t *testing.T) {
	newApp := func() *ui.Tester {
		p := fixtureReadyPanel()
		p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
		return ui.NewTester(func() { drawFixturePane(p, 376, 272) }, 480, 360)
	}
	direct, switched := newApp(), newApp()
	if err := switched.Click("Browse workflows, skills and extensions"); err != nil {
		t.Fatal(err)
	}
	for _, app := range []*ui.Tester{direct, switched} {
		app.Advance(2 * portrait.Overlays.Popup.Duration)
		if err := app.Click("Model"); err != nil {
			t.Fatal(err)
		}
	}
	actual, want := switched.Image(), direct.Image()
	prompt, ok := direct.AccessByRole(ui.RoleTextField, "Research prompt")
	if !ok {
		t.Fatal("missing prompt")
	}
	for y := 0; y < int(prompt.Bounds.Y); y++ {
		for x := 0; x < actual.Bounds().Dx(); x++ {
			if actual.At(x, y) != want.At(x, y) {
				t.Fatalf("switching to Model changes the menu region at (%d, %d)", x, y)
			}
		}
	}
}

func TestShortComposerPickerKeepsFocusOnTheKeyboardSelection(t *testing.T) {
	chosen := ""
	p := &panel{}
	picker := researchPicker{
		key: "thinking", label: "Thinking level", current: "medium", icon: portrait.IconSlidersHorizontal,
		items: []researchPickerItem{
			{value: "low", label: "Low", description: "Set thinking level to low"},
			{value: "medium", label: "Medium", description: "Set thinking level to medium", current: true},
			{value: "high", label: "High", description: "Set thinking level to high"},
		},
		onSelect: func(value string) { chosen = value },
	}
	app := newResearchPickerTester(p, picker)
	app.Key(0, ui.KeyTab)
	app.Key(0, ui.KeySpace)
	if !app.Focused("Set thinking level to medium") {
		t.Fatal("opening the short chooser did not focus the current option")
	}
	app.Key(0, ui.KeyDown)
	if !app.Focused("Set thinking level to high") {
		t.Fatal("Down did not focus the next choice")
	}
	app.Key(0, ui.KeyEnter)
	if chosen != "high" || !app.Focused(picker.label) || app.Animating() {
		t.Fatalf("keyboard selection = %q, focus returned = %t, animating = %t", chosen, app.Focused(picker.label), app.Animating())
	}
}

func TestModelChooserKeepsItsFrameWhileFilteringAcrossProviders(t *testing.T) {
	selected := ""
	app := newResearchPickerTester(&panel{}, fixtureResearchPicker(&selected))
	if err := app.Click("Model"); err != nil {
		t.Fatal(err)
	}
	before, ok := app.AccessByRole(ui.RolePopup, "Model options")
	if !ok {
		t.Fatal("missing open model chooser")
	}
	for _, query := range []string{"openai", "no match"} {
		app.Type(query)
		after, ok := app.AccessByRole(ui.RolePopup, "Model options")
		if !ok || before.Bounds != after.Bounds {
			t.Fatalf("filtering moved the chooser: before %v, after %v", before.Bounds, after.Bounds)
		}
	}
}

func TestComposerMenuSwitchesOnPressWithoutDroppingDraftOrLeavingStaleFilters(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = "听第二遍，标出停顿"
	p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
	app := ui.NewTester(func() { drawFixturePane(p, 376, 552) }, 480, 620)
	openResearchActions(t, app, false)
	initial, _ := app.AccessByRole(ui.RolePopup, "Research actions")
	app.Type("summ")
	app.Type("zz")
	if empty, ok := app.AccessByRole(ui.RolePopup, "Research actions"); !ok || empty.Bounds != initial.Bounds {
		t.Fatalf("empty results shifted the menu from %v to %v", initial.Bounds, empty.Bounds)
	}
	app.Key(0, ui.KeyEscape)
	openResearchActions(t, app, false)
	if _, ok := app.AccessByRole(ui.RoleListItem, "Choose research action review"); !ok {
		t.Fatal("reopening retained a stale filter")
	}
	for _, step := range []struct{ button, popup string }{{"Model", "Model options"}, {"Thinking level", "Thinking level options"}, {actionsLabel, "Research actions"}} {
		b, ok := app.AccessByRole(ui.RoleButton, step.button)
		if !ok {
			t.Fatal(step.button)
		}
		x, y := b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2
		app.Press(ui.Point{X: x, Y: y}, 0)
		app.Advance(48 * time.Millisecond)
		before, ok := app.AccessByRole(ui.RolePopup, step.popup)
		if !ok {
			t.Fatalf("%s missing while the pointer is held", step.popup)
		}
		app.Release(ui.Point{X: x, Y: y})
		after, ok := app.AccessByRole(ui.RolePopup, step.popup)
		if !ok || before.Bounds != after.Bounds {
			t.Fatalf("%s was dismissed or moved on release", step.popup)
		}
	}
	app.Key(0, ui.KeyEnter)
	app.Type("。")
	if p.state.draft != "/review 听第二遍，标出停顿。" || !app.Focused("Research prompt") {
		t.Fatalf("action lost draft or caret: %q", p.state.draft)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestChoosingAnActionReplacesTheLeadingCommandAndKeepsItsBody(t *testing.T) {
	for _, tc := range []struct{ draft, want string }{
		{"/summarize", "/review "},
		{"/SUMMARIZE\t听第二遍", "/review 听第二遍"},
		{"/summarize\n听第二遍", "/review 听第二遍"},
		{"/summarize  keep one leading space", "/review  keep one leading space"},
		{"/tmp/report.md", "/review /tmp/report.md"},
	} {
		t.Run(tc.draft, func(t *testing.T) {
			p := fixtureReadyPanel()
			p.state.draft = tc.draft
			p.state.commands = []feynman.ResearchCommand{{Name: "summarize-all"}, {Name: "summarize"}, {Name: "review"}}
			app := ui.NewTester(func() { p.composer() }, 640, 600)
			openResearchActions(t, app, false)
			if err := app.Click("Choose research action review"); err != nil {
				t.Fatal(err)
			}
			if p.state.draft != tc.want || !app.Focused("Research prompt") {
				t.Fatalf("draft = %q, want %q with focus in the prompt", p.state.draft, tc.want)
			}
		})
	}
}

func TestLeavingTheComposerClosesItsChooserAndKeepsTheDraft(t *testing.T) {
	for _, tc := range []struct{ trigger, popup string }{
		{actionsLabel, "Research actions"}, {"Model", "Model options"},
	} {
		t.Run(tc.popup, func(t *testing.T) {
			p := fixtureReadyPanel()
			p.state.commands = []feynman.ResearchCommand{{Name: "review"}}
			draft := p.state.draft
			visible := ui.NewSignal(true)
			app := ui.NewTester(func() {
				ui.Show(visible, func() {
					p.composer()
				})
			}, 640, 600)
			if err := app.Click(tc.trigger); err != nil {
				t.Fatal(err)
			}
			if _, open := app.AccessByRole(ui.RolePopup, tc.popup); !open {
				t.Fatalf("chooser %q did not open", tc.popup)
			}
			visible.Set(false)
			app.Frame()
			visible.Set(true)
			app.Frame()
			if _, open := app.AccessByRole(ui.RolePopup, tc.popup); open || draft != p.state.draft {
				t.Fatalf("returning to the composer with draft %q reopened chooser %q: %t", p.state.draft, tc.popup, open)
			}
		})
	}
}

func TestModelSelectionFollowsTheHighlightedModelAfterAnOpenMenuReorders(t *testing.T) {
	selected := ""
	p := &panel{}
	app := newResearchPickerTester(p, fixtureResearchPicker(&selected))
	if err := app.Click("Model"); err != nil {
		t.Fatal(err)
	}
	app.Key(0, ui.KeyDown)
	app.Key(0, ui.KeyDown)
	p.toggleModelPinned("openai/gpt")
	app.Frame()
	app.Key(0, ui.KeyEnter)
	if selected != "openai/gpt" {
		t.Fatalf("reordering the menu changed the keyboard choice to %q", selected)
	}
}

func (p *panel) configPicker(picker researchPicker) {
	p.configPickerDynamic(func() researchPicker { return picker })
}

func (p *panel) configPickerDynamic(get func() researchPicker) {
	initial := get()
	var b ui.Element
	pickerKeySig := p.pickerKeySignal()
	labelFn := func() string { return currentResearchPickerLabel(get()) }
	b = ui.ButtonBase().Key("research-picker-"+initial.key).Label(initial.label).Value(labelFn).
		Expanded(func() bool { return pickerKeySig.Get() == initial.key }).
		Disabled(func() bool { return get().disabled }).
		Style(
			s.Height(portrait.Sizes.Regular),
			s.Radius(portrait.Radii.M),
			s.MinWidth(0),
			s.Padding(0, 6),
			s.Gap(4),
			s.Align(s.Center),
			portrait.DynamicStyle(func(tok *portrait.Tokens) s.Attr {
				if get().disabled {
					return s.TextColor(tok.Colors.Ink2)
				}
				if pickerKeySig.Get() == initial.key {
					return s.Of(s.Background(tok.Colors.AccentSoft), s.TextColor(tok.Colors.Accent))
				}
				return s.Of(
					s.TextColor(tok.Colors.Ink2),
					s.Hover(tok.Materials.Row.Attr(), s.TextColor(tok.Colors.Ink)),
					s.Pressed(s.Background(tok.Colors.AccentSoft), s.TextColor(tok.Colors.Accent)),
				)
			}),
		)
	b.Children(func() {
		if initial.icon != portrait.IconNone {
			portrait.Glyph(initial.icon, portrait.IconSizes.S, s.Color{}).Style(s.NoShrink(true))
		}
		ui.Text(labelFn).Style(portrait.Type.UI.Attr(), s.MaxLines(1), s.Ellipsis("…"), s.MinWidth(0))
		portrait.Glyph(portrait.IconCaretUp, portrait.IconSizes.XS, s.Color{}).Style(s.NoShrink(true))
	})
	bindMenuActivate(b, func() {
		picker := get()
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
	ui.Show(func() bool { return pickerKeySig.Get() == initial.key }, func() {
		p.pickerMenu(ui.Element{}, b, get())
	})
}
