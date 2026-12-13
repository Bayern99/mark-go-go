package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type SetupAction struct {
	Key, Title, Label string
	Spec              ButtonSpec
	PendingTitle      string
	State             *AsyncOperation
	OnPress           func()
}

type SetupStep struct {
	Status    string
	Tone      Tone
	Title     string
	Detail    string
	Actions   []SetupAction
	Slot      func()
	Result    *AsyncOperation
	Diagnosis string
	Details   func()
}

type SetupCardSpec struct {
	Title    string
	Label    string
	Trailing func()
	Build    func(*Setup)
}

type Setup struct{}

var (
	setupCardStyle    = s.Of(s.Width(s.Fill), s.Gap(Form.AreaPadY), s.Padding(Form.PadX), s.Radius(Radii.L))
	setupHeaderStyle  = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(Form.Gap))
	setupStepStyle    = s.Of(s.Width(s.Fill), s.Gap(Form.HelpGap))
	setupStepRowStyle = s.Of(s.Width(s.Fill), s.Gap(Form.Gap), s.Align(s.Center))
	setupActionsRow   = s.Of(s.NoShrink(true), s.Gap(Form.Gap), s.Align(s.Center))
)

func SetupCard(key string, spec SetupCardSpec) ui.Element {
	card := RaisedCard().Key(key).Role(ui.RoleGroup).Label(spec.Label).Style(setupCardStyle)
	setup := &Setup{}
	card.Children(func() {
		if spec.Title != "" || spec.Trailing != nil {
			ui.Row().Style(setupHeaderStyle).Children(func() {
				if spec.Title != "" {
					PanelTitle(spec.Title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
				} else {
					ui.Row().Style(s.Grow(1))
				}
				if spec.Trailing != nil {
					spec.Trailing()
				}
			})
		}
		if spec.Build != nil {
			spec.Build(setup)
		}
	})
	return card
}

func (st *Setup) Step(spec SetupStep) ui.Element {
	step := ui.Column().Style(setupStepStyle).Role(ui.RoleGroup).Label(spec.Title)
	step.Children(func() {
		ui.Row().Style(setupStepRowStyle).Children(func() {
			if spec.Status != "" {
				SettingsStatus(spec.Status, spec.Tone).Style(s.NoShrink(true))
			}
			title := stepTitle(spec)
			switch {
			case title != "":
				Label(title).Style(s.FontWeight(600), s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
			case spec.Detail != "":
				Caption(spec.Detail).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(2), s.Ellipsis("…"))
			default:
				ui.Row().Style(s.Grow(1))
			}
			if len(spec.Actions) > 0 || spec.Slot != nil || spec.Result != nil {
				ui.Row().Style(setupActionsRow).Children(func() {
					for _, action := range spec.Actions {
						AsyncButton(action.Key, action.Title, action.Label, AsyncButtonSpec{
							Button: action.Spec, PendingTitle: action.PendingTitle, State: action.State, OnPress: action.OnPress,
						})
					}
					if spec.Slot != nil {
						spec.Slot()
					}
					if spec.Result != nil {
						asyncResultInline("setup-result-"+spec.Title, spec.Result)
					}
				})
			}
		})
		if spec.Detail != "" && stepTitle(spec) != "" {
			Caption(spec.Detail).Style(s.MaxWidth(Settings.DescriptionMax), s.MaxLines(2), s.Ellipsis("…"))
		}
		if spec.Diagnosis != "" && spec.Details != nil {
			open := ui.NewSignal(false)
			Disclosure(spec.Diagnosis, open, DisclosureSpec{Flush: true}, spec.Details)
		}
	})
	return step
}

func stepTitle(spec SetupStep) string {
	for _, action := range spec.Actions {
		if action.Title == spec.Title || action.Label == spec.Title {
			return ""
		}
	}
	return spec.Title
}
