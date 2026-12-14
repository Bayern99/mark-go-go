package portrait

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type ToastSpec struct {
	ID       string
	Tone     Tone
	Title    string
	Action   string
	OnAction func(bool)
	Timeout  time.Duration
}

var (
	toastViewportStyle = s.Of(s.Position(s.Absolute), s.Bottom(16), s.Right(16), s.Align(s.End), s.Gap(8))
	toastRootBase      = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Padding(10, 12), s.Radius(Radii.L), s.MaxWidth(380), s.Align(s.Center), s.BorderWidth(0.5))
	toastColStyle      = s.Of(s.Grow(1), s.MinWidth(0))
	toastTitleStyle    = s.Of(Type.UI.Attr(), s.FontWeight(600), s.MaxLines(2), s.Ellipsis("…"))
	toastDescStyle     = s.Of(Type.Meta.Attr(), s.MaxLines(2), s.Ellipsis("…"))
	toastActionStyle   = s.Of(s.Height(Sizes.Regular), s.Padding(0, 8), s.Radius(Radii.M), s.Align(s.Center), s.NoShrink(true))
	toastActionLabel   = s.Of(Type.UI.Attr(), s.FontWeight(600), s.MaxLines(1))
	toastCloseStyle    = s.Of(s.Width(Sizes.Regular), s.Height(Sizes.Regular), s.Radius(Radii.M), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	toastEnterAttr     = s.Of(
		s.Enter(s.Y(8), s.Opacity(0)),
		s.Exit(s.Y(8), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation: ui.Animation{Duration: Motion.Enter, Ease: Motion.EaseOut.Easing()},
			Opacity:   true,
			Pose:      true,
		}),
	)
)

func Notify(spec ToastSpec) {
	c := ui.Current()
	var onAction func()
	if spec.OnAction != nil {
		fn := spec.OnAction
		onAction = func() { fn(c.KeyboardInput()) }
	}
	c.AddToast(ui.Toast{
		ID:       spec.ID,
		Type:     toneType(spec.Tone),
		Title:    spec.Title,
		Action:   spec.Action,
		OnAction: onAction,
		Timeout:  spec.Timeout,
	})
}

func Toast(spec ToastSpec) ui.Element {
	c := ui.Current()
	root := ui.Row().Role(ui.RoleStatus)
	kind := toneType(spec.Tone)
	styleToastRoot(root, spec.Title, kind)
	root.Children(func() {
		toastBody(kind, spec.Title, "", spec.Action,
			func() ui.Element {
				b := ui.ButtonBase().Label(spec.Action)
				if spec.OnAction != nil {
					fn := spec.OnAction
					b.OnClick(func() { fn(c.KeyboardInput()) })
				}
				return b
			},
			func() ui.Element {
				return ui.ButtonBase().Label("Close")
			},
		)
	})
	return root
}

func Toasts() {
	ui.ToastViewportBase(
		func(viewport ui.Element) {
			viewport.Style(toastViewportStyle)
		},
		func(parts ui.ToastParts) {
			styleToastRoot(parts.Root, parts.Title, parts.Type)
			parts.Root.Children(func() {
				toastBody(parts.Type, parts.Title, parts.Description, parts.Action, parts.ActionButton, parts.CloseButton)
			})
		},
	)
}

func styleToastRoot(root ui.Element, title, kind string) {
	c := ui.Current()
	root.Label(title).Style(toastRootBase, s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		tone := toneFromType(tok, kind)
		pop := tok.Materials.Pop
		pop.Shadows = pop.Shadows[1:]
		base := s.Of(
			pop.Shadows.Attr(),
			s.BorderColor(tone.Border),
			s.Background(tok.Colors.Paper.Mix(tone.Solid, toneWashAlpha)),
		)
		if animatesFor(c, c.KeyboardInput()) {
			return s.Of(base, toastEnterAttr)
		}
		return base
	}))
}

func toastBody(kind, title, desc, action string, makeAction, makeClose func() ui.Element) {
	c := ui.Current()
	icon := toneIcon(Tone{kind: toneKindFromType(kind)})
	toneInk := s.TextColor(func() s.Color {
		return toneFromType(TokensOf(c), kind).Ink
	})
	GlyphDynamic(icon, IconSizes.M, func(tok *Tokens) s.Color {
		return toneFromType(tok, kind).Ink
	}).Style(s.NoShrink(true))
	ui.Column().Style(toastColStyle).Children(func() {
		ui.Text(title).Style(toastTitleStyle, toneInk)
		if desc != "" {
			ui.Text(desc).Style(toastDescStyle, toneInk)
		}
	})
	if action != "" {
		b := makeAction().Label(action).Style(toastActionStyle)
		ink := Press(b, ActionSecondary)
		b.Children(func() {
			ui.Text(action).Style(toastActionLabel, s.TextColor(ink))
		})
	}
	closeBtn := makeClose().Label("Close").Style(toastCloseStyle)
	ink := Press(closeBtn, Quiet)
	closeBtn.Children(func() { Glyph(IconX, IconSizes.S, ink) })
}

func toneType(tone Tone) string {
	switch tone.kind {
	case toneSuccess:
		return "success"
	case toneAccent:
		return "info"
	case toneWarning:
		return "warning"
	case toneDanger:
		return "danger"
	default:
		return "neutral"
	}
}

func toneKindFromType(kind string) toneKind {
	switch kind {
	case "success":
		return toneSuccess
	case "accent", "info":
		return toneAccent
	case "warning":
		return toneWarning
	case "danger", "error":
		return toneDanger
	default:
		return toneNeutral
	}
}

func toneFromType(tok *Tokens, kind string) Tone {
	switch kind {
	case "success":
		return tok.Tones.Success
	case "accent", "info":
		return tok.Tones.Accent
	case "warning":
		return tok.Tones.Warning
	case "danger", "error":
		return tok.Tones.Danger
	default:
		return tok.Tones.Neutral
	}
}
