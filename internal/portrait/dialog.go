package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type ConfirmSpec struct {
	Title, Body               string
	ConfirmLabel, CancelLabel string
	Tone                      Tone
	Return                    *ui.Element
	OnConfirm                 func()
	Keyboard                  bool
	Pointer                   bool
}

var (
	dialogSheetBase   = s.Of(s.Padding(Form.DialogPad), s.Gap(Form.DialogGap))
	dialogTitleStyle  = s.Of(Type.Title.Attr(), s.FontWeight(600), s.TextColor(s.Palette.Text), s.MinWidth(0), s.Wrap(true))
	dialogBodyBase    = s.Of(Type.Small.Attr(), s.MinWidth(0), s.Wrap(true))
	confirmActionsRow = s.Of(s.Justify(s.End), s.Align(s.Center), s.Gap(Form.DialogGap), s.Wrap(true))
)

func Confirm(open *ui.Signal[bool], spec ConfirmSpec) {
	if spec.ConfirmLabel == "" {
		spec.ConfirmLabel = "Confirm"
	}
	if spec.CancelLabel == "" {
		spec.CancelLabel = "Cancel"
	}
	if spec.Tone == (Tone{}) {
		spec.Tone = defaultLightTokens.Tones.Danger
	}
	ui.Watch(open.Get, func(now, was bool) {
		if was && !now && spec.Return != nil && spec.Return.Valid() {
			spec.Return.Focus()
		}
	})
	DialogShell("confirm dialog", open, DialogSpec{
		Label: spec.Title, Width: Form.DialogWidth, Role: ui.RoleAlertDialog, Glass: true,
		Keyboard: spec.Keyboard, Pointer: spec.Pointer,
		OnPanel: func(panel ui.Element) {
			panel.Style(dialogSheetBase, SurfaceStyle(func(t *Tokens) Surface { return t.Materials.Sheet })).Description(spec.Body)
		},
	}, func() {
		ui.Text(spec.Title).Style(dialogTitleStyle).AccessHidden(true)
		if spec.Body != "" {
			ui.Text(spec.Body).Style(dialogBodyBase, ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 })).AccessHidden(true)
		}
		ui.Row().Style(confirmActionsRow).Children(func() {
			cancel := SecondaryButton(spec.CancelLabel, spec.CancelLabel).AutoFocus()
			cancel.OnClick(func() {
				open.Set(false)
			})
			confirm := ButtonWith(spec.ConfirmLabel, spec.ConfirmLabel, ButtonSpec{Look: confirmLook(spec.Tone)})
			confirm.OnClick(func() {
				open.Set(false)
				if spec.OnConfirm != nil {
					spec.OnConfirm()
				}
			})
		})
	})
}

func confirmLook(tone Tone) Look {
	if tone.kind == toneDanger {
		return Danger
	}
	return ActionPrimary
}
