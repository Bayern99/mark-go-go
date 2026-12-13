package portrait

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type DecisionDocument struct {
	ID, Name string
	Untitled bool
}

type DecisionSpec struct {
	Title, Body                          string
	Documents                            []DecisionDocument
	Selected                             *[]bool
	SaveLabel, DiscardLabel, CancelLabel string
	Return                               *ui.Element
	OnSave, OnDiscard, OnCancel          func()
	HideDiscard, Keyboard, Pointer       bool
}

var (
	decisionListScroll   = s.Of(s.MaxHeight(Form.ListMax), s.Width(s.Fill))
	decisionDividerStyle = s.Of(s.Width(s.Fill), s.Height(Hairline))
	decisionCheckboxPad  = s.Padding(Form.HelpGap, Form.PadX)
	decisionWarnStyle    = s.Of(Type.Meta.Attr(), s.Wrap(true))
	decisionRowStyle     = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(Form.DialogGap))
	promptErrorStyle     = s.Of(Type.Meta.Attr(), s.TextColor(s.Palette.Danger), s.Wrap(true))
	promptActionsStyle   = s.Of(s.Justify(s.End), s.Gap(Form.DialogGap))
)

func Decision(open *ui.Signal[bool], spec DecisionSpec) {
	if spec.SaveLabel == "" {
		spec.SaveLabel = "Save"
	}
	if spec.DiscardLabel == "" {
		spec.DiscardLabel = "Don't Save"
	}
	if spec.CancelLabel == "" {
		spec.CancelLabel = "Cancel"
	}
	ui.Watch(open.Get, func(now, was bool) {
		if was && !now && spec.Return != nil && spec.Return.Valid() {
			spec.Return.Focus()
		}
	})
	DialogShell("decision dialog", open, DialogSpec{
		Label: spec.Title, Width: Form.DialogWidth, Role: ui.RoleAlertDialog, Glass: true,
		Keyboard: spec.Keyboard, Pointer: spec.Pointer,
		OnPanel: func(panel ui.Element) {
			panel.Style(dialogSheetBase, SurfaceStyle(func(t *Tokens) Surface { return t.Materials.Sheet })).Description(spec.Body)
		},
	}, func() {
		hasSelection := len(spec.Documents) > 0 && spec.Selected != nil
		var checks []*ui.Signal[bool]
		if hasSelection {
			if len(*spec.Selected) != len(spec.Documents) {
				*spec.Selected = make([]bool, len(spec.Documents))
				for i := range *spec.Selected {
					(*spec.Selected)[i] = true
				}
			}
			checks = make([]*ui.Signal[bool], len(spec.Documents))
			for i := range spec.Documents {
				idx := i
				sig := ui.NewSignal((*spec.Selected)[idx])
				ui.Watch(sig.Get, func(v, _ bool) {
					(*spec.Selected)[idx] = v
				})
				checks[idx] = sig
			}
		}
		counts := func() (checked, unchecked int) {
			for _, sig := range checks {
				if sig.Get() {
					checked++
				} else {
					unchecked++
				}
			}
			return checked, unchecked
		}
		saveDisabled := func() bool {
			if !hasSelection {
				return false
			}
			c, _ := counts()
			return c == 0
		}
		saveLabel := func() string {
			if hasSelection {
				c, u := counts()
				if c > 0 && u > 0 {
					return fmt.Sprintf("Save %d, Discard %d", c, u)
				}
			}
			return spec.SaveLabel
		}
		showWarn := func() bool {
			if !hasSelection {
				return false
			}
			c, u := counts()
			return c > 0 && u > 0
		}
		ui.Text(spec.Title).Style(dialogTitleStyle).AccessHidden(true)
		if spec.Body != "" {
			ui.Text(spec.Body).Style(dialogBodyBase, ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 })).AccessHidden(true)
		}
		if len(spec.Documents) > 1 && spec.Selected != nil {
			RaisedCard().Style(s.Width(s.Fill)).Children(func() {
				ui.ScrollView().Style(decisionListScroll).Role(ui.RoleGroup).Label("Documents to save").Children(func() {
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						for i, document := range spec.Documents {
							if i > 0 {
								ui.Box().Style(decisionDividerStyle, BackgroundStyle(func(t *Tokens) s.Color { return t.Colors.Line })).AccessHidden(true)
							}
							Checkbox(checks[i], document.Name).Key(document.ID).Style(decisionCheckboxPad)
						}
					})
				})
			})
		}
		ui.Show(showWarn, func() {
			ui.Text("Unchecked documents will be discarded.").Style(decisionWarnStyle, ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 }))
		})
		row := ui.Row().Style(decisionRowStyle).FocusGroup(ui.Horizontal)
		row.Children(func() {
			if !spec.HideDiscard {
				discard := ButtonWith(spec.DiscardLabel, spec.DiscardLabel, ButtonSpec{Look: ActionSecondary, DangerText: true})
				runDiscard := func() {
					open.Set(false)
					if spec.OnDiscard != nil {
						spec.OnDiscard()
					}
				}
				ui.Shortcut(ui.Cmd, ui.KeyD, runDiscard)
				discard.OnClick(runDiscard)
			}
			ui.Spacer()
			cancel := SecondaryButton(spec.CancelLabel, spec.CancelLabel)
			runCancel := func() {
				open.Set(false)
				if spec.OnCancel != nil {
					spec.OnCancel()
				}
			}
			ui.Shortcut(ui.Cmd, ui.KeyPeriod, runCancel)
			cancel.OnClick(runCancel)
			commitSave := func() {
				if hasSelection {
					c := 0
					for _, sig := range checks {
						if sig.Peek() {
							c++
						}
					}
					if c == 0 {
						return
					}
				}
				open.Set(false)
				if spec.OnSave != nil {
					spec.OnSave()
				}
			}
			save := ui.ButtonBase().Key("decision-save").Label(saveLabel).Disabled(saveDisabled).AutoFocus().Style(buttonRegularTextPad)
			pressLook(save, ActionPrimary, false, false)
			save.Children(func() {
				ui.Text(saveLabel).Style(buttonTitleUIStyle)
			})
			ui.Shortcut(ui.Cmd, ui.KeyS, commitSave)
			save.OnClick(commitSave)
		})
	})
}

type PromptSpec struct {
	Title, Label, Placeholder string
	Value                     *ui.Signal[string]
	SelectTo                  int
	SubmitLabel, CancelLabel  string
	Validate                  func(string) string
	Return                    *ui.Element
	OnSubmit                  func()
	Keyboard                  bool
	Pointer                   bool
}

func Prompt(open *ui.Signal[bool], spec PromptSpec) {
	if spec.SubmitLabel == "" {
		spec.SubmitLabel = "OK"
	}
	if spec.CancelLabel == "" {
		spec.CancelLabel = "Cancel"
	}
	ui.Watch(open.Get, func(now, was bool) {
		if was && !now && spec.Return != nil && spec.Return.Valid() {
			spec.Return.Focus()
		}
	})
	DialogShell("prompt dialog", open, DialogSpec{
		Label: spec.Title, Width: Form.DialogWidth, Role: ui.RoleDialog, Glass: true,
		Keyboard: spec.Keyboard, Pointer: spec.Pointer,
		OnPanel: func(panel ui.Element) {
			panel.Style(dialogSheetBase, SurfaceStyle(func(t *Tokens) Surface { return t.Materials.Sheet }))
		},
	}, func() {
		touched := ui.NewSignal(false)
		submitAttempted := ui.NewSignal(false)
		userEdit := false
		problem := func() string {
			if spec.Validate == nil {
				return ""
			}
			return spec.Validate(spec.Value.Get())
		}
		problemPeek := func() string {
			if spec.Validate == nil {
				return ""
			}
			return spec.Validate(spec.Value.Peek())
		}
		showProblem := func() bool {
			return problem() != "" && (touched.Get() || submitAttempted.Get())
		}
		ui.Watch(spec.Value.Get, func(now, prev string) {
			if userEdit {
				userEdit = false
				return
			}
			if now != prev {
				touched.Set(true)
			}
		})
		ui.Text(spec.Title).Style(dialogTitleStyle).AccessHidden(true)
		field := TextField(spec.Value, FieldSpec{
			Label:       spec.Label,
			Placeholder: spec.Placeholder,
			InvalidFunc: showProblem,
		})
		field.Frame().Style(s.Width(s.Fill))
		input := field.Input()
		input.Style(s.TextColor(s.Palette.Text))
		input.OnChange(func() {
			userEdit = true
			touched.Set(false)
			submitAttempted.Set(false)
		})
		input.OnFocus(func(in bool) {
			if !in {
				touched.Set(true)
			}
		})
		commitSubmit := func() {
			submitAttempted.Set(true)
			if problemPeek() != "" {
				return
			}
			open.Set(false)
			if spec.OnSubmit != nil {
				spec.OnSubmit()
			}
		}
		input.OnSubmit(commitSubmit)
		input.AutoFocus()
		input.SetTextSelection(0, max(0, min(spec.SelectTo, len([]rune(spec.Value.Peek())))))
		ui.Show(showProblem, func() {
			message := ui.Text(problem).Style(promptErrorStyle).Role(ui.RoleAlert)
			input.ErrorMessage(message)
		})
		ui.Row().Style(promptActionsStyle).Children(func() {
			cancel := SecondaryButton(spec.CancelLabel, spec.CancelLabel)
			cancelFn := func() { open.Set(false) }
			cancel.OnClick(cancelFn)
			ui.Shortcut(ui.Cmd, ui.KeyPeriod, cancelFn)
			submit := PrimaryButton(spec.SubmitLabel, spec.SubmitLabel).Disabled(func() bool { return problem() != "" })
			submit.OnClick(commitSubmit)
		})
	})
}
