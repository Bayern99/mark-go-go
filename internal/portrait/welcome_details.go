package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type welcomePaths struct{ letter, fold, arrow *ui.Path }

var cachedWelcomePaths = welcomePaths{
	letter: vpath("M0 17V1Q0 0 1 0H4L10 7.6L15.9 0H20V18H16V6.6L10.8 13Q10 14 9.2 13L4 6.6V18H1Q0 18 0 17Z"),
	fold:   vpath("M15.9 0H20L27 8.1Q27.8 9 27 9.9L20 18H16L23.2 9Z"),
	arrow:  vpath("M23.5 0H27.7L34.5 8.1Q35.3 9 34.5 9.9L27.7 18H23.5L30.8 9Z"),
}

var (
	welcomeSigRowStyle  = s.Of(s.Align(s.Center), s.Gap(10), s.Padding(0, 0, Shell.WelcomeKickerGap, 0))
	welcomeSigMarkStyle = s.Of(s.Width(35), s.Height(18))
	welcomeKickerStyle  = s.Of(Shell.WelcomeKicker.Attr(), s.FontWeight(600), s.TextColor(s.Palette.Text.Alpha(0.76)), s.SingleLine(true))
	welcomeToolsBase    = s.Of(s.Align(s.Center), s.Gap(Form.Gap), s.Padding(3, 4), s.Radius(Radii.Pill))
	folderBoxStyle      = s.Of(s.Width(22), s.Height(20), s.NoShrink(true))
)

func WelcomeSignature() {
	ui.Row().Style(welcomeSigRowStyle).Children(func() {
		mark := ui.Box().Style(welcomeSigMarkStyle).AccessHidden(true)
		mark.Draw(func(p *ui.Painter, r ui.Rect) {
			tok := TokensIn(p)
			ink, accent, paper := tok.Colors.Ink, tok.Colors.Accent, tok.Colors.Paper
			p.Transform(ui.Translation(r.X, r.Y).Around(0, 0), func() {
				p.FillPathGradient(cachedWelcomePaths.letter, ui.LinearGradient{From: accent, To: accent.Mix(ink, 0.46), Angle: 165})
				p.FillPathGradient(cachedWelcomePaths.fold, ui.LinearGradient{From: accent.Mix(paper, 0.32), To: accent, Angle: 170})
				p.FillPath(cachedWelcomePaths.arrow, accent.Alpha(0.68))
			})
		})
		ui.Text("MARK GO GO").Style(welcomeKickerStyle)
	})
}

func WelcomeTools() ui.Element {
	c := ui.Current()
	return ui.Row().Style(welcomeToolsBase, s.Dynamic(func() s.Attr {
		tok := TokensOf(c)
		tint := tok.Colors.Paper
		strength, light, edge := float32(0.64), float32(0.82), black(0.12)
		if tok.Dark {
			strength, light, edge = 0.72, 0.20, white(0.12)
		}
		if opaqueFor(c) {
			strength = 1
		}
		return s.Of(
			s.Background(tint.Alpha(strength)),
			s.Shadow(
				s.BoxShadow{Y: 1, Blur: 3, Color: black(0.09)},
				s.BoxShadow{Spread: 0.5, Color: edge, Inset: true},
				s.BoxShadow{Y: 1, Color: white(light), Inset: true},
			),
		)
	}))
}

func WorkspaceFolder(space Space, owner ui.Element) {
	c := ui.Current()
	hovered := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	owner.OnHover(hovered.Set)
	owner.OnPress(pressed.Set)
	lift := ui.NewAnimated(0, ui.Animation{Duration: Motion.Morph, Ease: Motion.EaseOut.Easing()})
	ui.Watch(func() bool { return hovered.Get() && !pressed.Get() }, func(up, _ bool) {
		if animatesFor(c, c.KeyboardInput()) {
			lift.Set(flag(up))
		} else {
			lift.Jump(0)
		}
	})
	ui.Show(func() bool { return opaqueFor(c) }, func() {
		Glyph(IconFolder, IconSizes.L, s.Color{}).Style(s.NoShrink(true), ColorStyle(func(t *Tokens) s.Color {
			return space.In(t.Dark).Mark
		}))
	}, func() {
		box := ui.Box().Style(folderBoxStyle).AccessHidden(true).IgnoreInput(true)
		var curPressed bool
		var curLift float32
		ui.Effect(func() {
			curPressed = pressed.Get()
			curLift = lift.Get()
			box.Repaint()
		})
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			tok := TokensIn(p)
			sc := space.In(tok.Dark)
			mark := sc.Mark
			x, y := r.X, r.Y
			if curPressed && !p.Preferences().ReduceMotion {
				y++
			}
			tray := ui.Rect{X: x, Y: y + 3.5, W: 22, H: 15}
			p.Shadow(tray, 3, 0, 1, 1.5, 0, black(0.16))
			back := mark.Mix(black(1), 0.18)
			p.Fill(ui.Rect{X: x, Y: y + 1, W: 10, H: 7}, back, 2.4)
			p.Fill(tray, back, 2.5)
			p.Fill(ui.Rect{X: x + 1.5, Y: y + 5 - curLift*2, W: 19, H: 11}, sc.Paper.Mix(white(1), 0.9), 1.5)
			face := ui.Rect{X: x, Y: y + 6.5, W: 22, H: 12}
			p.FillGradient(face, ui.LinearGradient{From: mark.Mix(white(1), 0.35), To: mark, Angle: 180}, 2.5)
			p.Border(face, black(0.13), 0.5, 2.5)
			p.Fill(ui.Rect{X: x + 2, Y: y + 7, W: 18, H: 0.5}, white(0.46), 0.25)
		})
	})
}
