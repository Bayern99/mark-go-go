package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) workspaceBackdrop() {
	c := ui.Current()
	ui.Show(s.workspaceCoverEnabledSig, func() {
		bg := ui.Box().Key("workspace-backdrop").Style(
			style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Right(0),
			style.ZIndex(-1),
			style.Dynamic(func() style.Attr {
				_ = s.artTick.Get()
				full := s.workspaceCoverSig.Get()
				opening := s.openingPlateSig.Get()
				if full != nil || opening != nil {
					return ui.GradientFill(nil)
				}
				sp := s.currentSpace()
				sc := sp.In(portrait.TokensOf(c).Dark)
				return ui.GradientFill(ui.LinearGradient{
					From:  sc.Paper.Mix(sc.From, .4),
					To:    sc.To.Mix(sc.Paper, .24),
					Angle: 155,
				})
			}),
		).IgnoreInput(true).AccessHidden(true)
		ui.Effect(func() {
			_ = s.artTick.Get()
			_ = s.workspaceCoverSig.Get()
			_ = s.openingPlateSig.Get()
			_ = s.currentSpace()
			_ = portrait.TokensOf(c).Dark
			bg.Repaint()
		})
		bg.Draw(func(p *ui.Painter, r ui.Rect) {
			if !s.workspaceCoverEnabled {
				return
			}
			full := s.workspaceCover
			opening := s.openingPlate
			if full == nil && opening == nil {
				return
			}
			tok := portrait.TokensIn(p)
			art := portrait.NewWorkspacePlate(tok.Space, tok.Dark, full, opening)
			load, store, key := s.artLoad, s.plateStore, s.plate.key
			if s.artLoad != load || s.workspaceCover != full ||
				full != nil && (store == nil || s.plateStore != store || s.plate.key != key) {
				return
			}
			painted := art.Paint(p, r)
			switch {
			case full != nil && painted == full && s.platePainted != full:
				s.platePainted = full
				c.Post(func() {
					s.releaseWorkspaceCover()
					s.bumpPlateTick()
				})
			case full != nil && painted != nil && painted != full && s.homeEntryPhase == entryIdle:
				w, h := full.Size()
				limit := ui.Point{X: float32(w) / 2, Y: float32(h) / 2}
				c.Post(func() {
					s.workspaceThumbLimit = limit
					s.workspaceCover = nil
					if s.workspaceCoverSig != nil {
						s.workspaceCoverSig.Set(nil)
					}
					if store != nil {
						store.SetWindowActive(s.WindowID)
					}
					s.bumpPlateTick()
				})
			case full == nil && s.workspaceThumbLimit.X > 0 && (r.W*p.Scale() > s.workspaceThumbLimit.X || r.H*p.Scale() > s.workspaceThumbLimit.Y):
				c.Post(func() {
					s.workspaceThumbLimit = ui.Point{}
					s.bumpPlateTick()
				})
			}
		})
	})
}

func (s *Shell) workspaceLanding(a Actions, pageWidth func() float32) {
	c := ui.Current()
	winSize := c.Size()
	ui.ScrollView().Key("workspace-landing").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(collapsible)).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Dynamic(func() style.Attr {
				w := pageWidth()
				h := winSize.Get().Height - 2*portrait.Shell.PageInset
				inset := max(20, min(130, w*.083))
				top := max(8, min(h*.31-84, (h-296)*.47))
				return style.Padding(top, inset, 24, inset)
			}),
		).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MaxWidth(portrait.Shell.CommandWidth+portrait.Shell.PageBar)).Children(func() {
				ui.Row().Style(
					style.Gap(portrait.Shell.PageInset),
					style.Align(style.Center),
					style.Padding(0, 0, portrait.Shell.WelcomeKickerGap, 0),
				).Children(func() {
					ink := portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink.Alpha(.74) })
					portrait.Glyph(portrait.IconFolderOpen, portrait.IconSizes.M, style.Palette.Text).Style(ink).AccessHidden(true)
					ui.Text("WORKSPACE").Style(portrait.Shell.WelcomeKicker.Attr(), style.FontWeight(600), ink, style.SingleLine(true))
				})
				name := func() string { return s.state.Workspace.Get().Name }
				ui.Text(name).Label(name).Role(ui.RoleHeading).Style(
					style.Dynamic(func() style.Attr {
						w := pageWidth()
						h := winSize.Get().Height - 2*portrait.Shell.PageInset
						title, _ := portrait.WorkspaceType(w, h)
						return title.Attr()
					}),
					style.FontWeight(400),
					portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
					style.Width(style.Fill), style.Wrap(true), style.MaxLines(2), style.Ellipsis("…"),
					style.Padding(0, 0, portrait.Shell.PageInset, 0),
				)
				ui.Text("Open a Markdown file from this folder.").Style(
					style.Dynamic(func() style.Attr {
						w := pageWidth()
						h := winSize.Get().Height - 2*portrait.Shell.PageInset
						_, lede := portrait.WorkspaceType(w, h)
						return lede.Attr()
					}),
					style.Italic(true),
					portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink.Alpha(.82) }),
					style.Wrap(true), style.Pretty(true),
				)
				ui.Row().Style(
					style.Width(style.Fill), style.Wrap(true),
					style.Gap(portrait.Shell.WelcomeActionLinkGap),
					style.Align(style.Center),
					style.Dynamic(func() style.Attr {
						h := winSize.Get().Height - 2*portrait.Shell.PageInset
						gap := portrait.Shell.WelcomeActionsGap
						if h < 520 {
							gap = portrait.Shell.WelcomeSubtitleGap
						}
						return style.Padding(gap, 0, portrait.Form.HelpGap, 0)
					}),
				).Children(func() {
					portrait.ButtonWith("New Document", "New Document", portrait.ButtonSpec{
						Look: portrait.ActionPrimary, Size: portrait.Sizes.Large, Leading: portrait.IconPlus,
					}).OnClick(func() {
						if a.NewDocument != nil {
							a.NewDocument()
						}
					})
					s.workspaceSearchButton(a)
				})
			})
		})
	})
}

func (s *Shell) workspaceSearchButton(a Actions) {
	hint := ui.ButtonBase().Key("command hint").Label("Open the Command Bar").Ref(&s.workspaceSearch).KeyShortcuts(ui.Cmd, ui.KeyK).
		Style(
			style.Height(portrait.Sizes.Large),
			style.Padding(0, portrait.Form.PadX),
			style.Gap(portrait.Form.Gap),
			style.Radius(portrait.Radii.M),
			style.Align(style.Center),
		)
	ink := portrait.Press(hint, portrait.ActionSecondary)
	hint.Children(func() {
		ui.Text("Search and commands").Style(portrait.Type.UI.Attr(), style.TextColor(ink), style.SingleLine(true))
		shortcutKbd(ui.Cmd, "K")
	})
	hint.OnClick(func() {
		s.toggleCommand(a)
	})
}
