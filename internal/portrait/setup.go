package portrait

import "github.com/egoist/mygo/ui"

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

type Setup struct {
	context func() *ui.Context
}

func SetupCard(c *ui.Context, key string, spec SetupCardSpec) ui.Element {
	card := RaisedCard(c.Key(key)).Role(ui.RoleGroup).Label(spec.Label).FillWidth().
		Gap(Form.AreaPadY).Padding(Form.PadX).Radius(Radii.L)
	setup := &Setup{context: func() *ui.Context { return c }}
	card.Children(func() {
		if spec.Title != "" || spec.Trailing != nil {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Form.Gap).Children(func() {
				if spec.Title != "" {
					PanelTitle(c, spec.Title).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…")
				} else {
					ui.Row(c).Grow(1)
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

func (s *Setup) Step(spec SetupStep) ui.Element {
	c := s.context()
	step := ui.Column(c).FillWidth().Gap(Form.HelpGap).Role(ui.RoleGroup).Label(spec.Title)
	step.Children(func() {
		ui.Row(c).FillWidth().Gap(Form.Gap).AlignItems(ui.Center).Children(func() {
			if spec.Status != "" {
				SettingsStatus(c, spec.Status, spec.Tone).Shrink(0)
			}
			title := stepTitle(spec)
			switch {
			case title != "":
				Label(c, title).FontWeight(600).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…")
			case spec.Detail != "":
				Caption(c, spec.Detail).Grow(1).MinWidth(0).MaxLines(2).Ellipsis("…")
			default:
				ui.Row(c).Grow(1)
			}
			if len(spec.Actions) > 0 || spec.Slot != nil || spec.Result.Shown() {
				ui.Row(c).Shrink(0).Gap(Form.Gap).AlignItems(ui.Center).Children(func() {
					for _, action := range spec.Actions {
						AsyncButton(c, action.Key, action.Title, action.Label, AsyncButtonSpec{
							Button: action.Spec, PendingTitle: action.PendingTitle, State: action.State, OnPress: action.OnPress,
						})
					}
					if spec.Slot != nil {
						spec.Slot()
					}
					asyncResultInline(c, "setup-result-"+spec.Title, spec.Result)
				})
			}
		})
		if spec.Detail != "" && stepTitle(spec) != "" {
			Caption(c, spec.Detail).MaxWidth(Settings.DescriptionMax).MaxLines(2).Ellipsis("…")
		}
		if spec.Diagnosis != "" && spec.Details != nil {
			open := ui.Local(step, "setup-diagnosis", func() bool { return false })
			Disclosure(c, spec.Diagnosis, open, DisclosureSpec{Flush: true}, spec.Details)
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
