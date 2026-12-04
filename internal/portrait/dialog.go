package portrait

import "github.com/egoist/mygo/ui"

type ConfirmSpec struct {
	Title, Body               string
	ConfirmLabel, CancelLabel string
	Tone                      Tone
	Return                    *ui.Handle
	OnConfirm                 func()
	Keyboard                  bool
	Pointer                   bool
}

func Confirm(c *ui.Context, open *bool, spec ConfirmSpec) ui.Element {
	if spec.ConfirmLabel == "" {
		spec.ConfirmLabel = "Confirm"
	}
	if spec.CancelLabel == "" {
		spec.CancelLabel = "Cancel"
	}
	if spec.Tone == (Tone{}) {
		spec.Tone = Tones.Danger
	}
	owner := ui.Box(c.Key("confirm:"+spec.Title)).Absolute().Size(0, 0)
	wasOpen := ui.Local(owner, "was open", func() bool { return false })
	returned := ui.Local(owner, "returned", func() bool { return false })
	if *returned {
		if spec.Return != nil {
			spec.Return.CancelFocus(c)
		}
		*returned = false
	}
	var panel ui.Element
	owner.Children(func() {
		panel = DialogShell(c, "confirm dialog", open, DialogSpec{Label: spec.Title, Width: Form.DialogWidth, Role: ui.RoleAlertDialog, Glass: true, Keyboard: spec.Keyboard, Pointer: spec.Pointer}, func() {
			Type.Title.Apply(ui.Text(c, spec.Title)).FontWeight(600).TextColor(Colors.Ink).
				MinWidth(0).Wrap().AccessHidden(true)
			if spec.Body != "" {
				Type.Small.Apply(ui.Text(c, spec.Body)).TextColor(Colors.Ink2).
					MinWidth(0).Wrap().AccessHidden(true)
			}
			ui.Row(c).Justify(ui.End).AlignItems(ui.Center).Gap(Form.DialogGap).Wrap().Children(func() {
				cancel := SecondaryButton(c, spec.CancelLabel, spec.CancelLabel).AutoFocus()
				if cancel.Clicked() {
					*open = false
				}
				confirm := ButtonWith(c, spec.ConfirmLabel, spec.ConfirmLabel, ButtonSpec{Look: confirmLook(spec.Tone)})
				if confirm.Clicked() {
					*open = false
					if spec.OnConfirm != nil {
						spec.OnConfirm()
					}
				}
			})
		})
		if panel.Valid() {
			panel.Padding(Form.DialogPad).Gap(Form.DialogGap).Description(spec.Body)
			Materials.Sheet.Apply(panel)
		}
	})
	if *wasOpen && !*open && spec.Return != nil {
		if target := c.Resolve(*spec.Return); target.Valid() {
			spec.Return.Focus(c)
			*returned = true
		} else {
			spec.Return.CancelFocus(c)
		}
	}
	*wasOpen = *open
	return panel
}

func confirmLook(tone Tone) Look {
	if tone == Tones.Danger {
		return Danger
	}
	return ActionPrimary
}
