package portrait

import "github.com/egoist/mygo/ui"

type welcomePaths struct{ letter, fold, arrow *ui.Path }

func newWelcomePaths() welcomePaths {
	return welcomePaths{letter: vpath("M0 17V1Q0 0 1 0H4L10 7.6L15.9 0H20V18H16V6.6L10.8 13Q10 14 9.2 13L4 6.6V18H1Q0 18 0 17Z"), fold: vpath("M15.9 0H20L27 8.1Q27.8 9 27 9.9L20 18H16L23.2 9Z"), arrow: vpath("M23.5 0H27.7L34.5 8.1Q35.3 9 34.5 9.9L27.7 18H23.5L30.8 9Z")}
}

func WelcomeSignature(c *ui.Context) {
	ink, accent, paper := Colors.Ink, Colors.Accent, Colors.Paper
	ui.Row(c).AlignItems(ui.Center).Gap(10).Padding(0, 0, Shell.WelcomeKickerGap, 0).Children(func() {
		mark := ui.Box(c).Size(35, 18).AccessHidden(true)
		paths := ui.Local(mark, "welcome mark", newWelcomePaths)
		mark.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Transform(ui.Translation(r.X, r.Y), 0, 0, func() {
				p.FillPathGradient(paths.letter, ui.LinearGradient{From: accent, To: accent.Mix(ink, 0.46), Angle: 165})
				p.FillPathGradient(paths.fold, ui.LinearGradient{From: accent.Mix(paper, 0.32), To: accent, Angle: 170})
				p.FillPath(paths.arrow, accent.Alpha(0.68))
			})
		})
		Shell.WelcomeKicker.Apply(ui.Text(c, "MARK GO GO")).FontWeight(600).TextColor(ink.Alpha(0.76)).SingleLine()
	})
}

func WelcomeTools(c *ui.Context) ui.Element {
	tint := Colors.Paper
	strength, light, edge := float32(0.64), float32(0.82), black(0.12)
	if IsDark() {
		strength, light, edge = 0.72, 0.20, white(0.12)
	}
	if Opaque(c) {
		strength = 1
	}
	return ui.Row(c).AlignItems(ui.Center).Gap(Form.Gap).Padding(3, 4).Radius(Radii.Pill).
		Background(tint.Alpha(strength)).InsetShadow(0, 1, 0, 0, white(light)).
		InsetShadow(0, 0, 0, 0.5, edge).Shadow(0, 1, 3, 0, black(0.09))
}

type folderPaperKey struct{}

func WorkspaceFolder(c *ui.Context, space Space, owner ui.Element) {
	sc := space.Scheme()
	mark := sc.Mark
	if Opaque(c) {
		Glyph(c, IconFolder, IconSizes.L, mark).Shrink(0)
		return
	}
	pressed := owner.Pressed()
	lift := float32(0)
	if Animates(c, c.KeyboardInput()) {
		lift = owner.AnimateTo(folderPaperKey{}, flag(owner.Hovered() && !pressed), ui.Animation{Duration: Motion.Morph, Ease: Motion.EaseOut.Easing()})
	}
	ui.Box(c).Size(22, 20).Shrink(0).AccessHidden(true).IgnoreInput(true).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X, r.Y
		if pressed && !p.Preferences().ReduceMotion {
			y++
		}
		tray := ui.Rect{X: x, Y: y + 3.5, W: 22, H: 15}
		p.Shadow(tray, 3, 0, 1, 1.5, 0, black(0.16))
		back := mark.Mix(black(1), 0.18)
		p.Fill(ui.Rect{X: x, Y: y + 1, W: 10, H: 7}, back, 2.4)
		p.Fill(tray, back, 2.5)
		p.Fill(ui.Rect{X: x + 1.5, Y: y + 5 - lift*2, W: 19, H: 11}, sc.Paper.Mix(white(1), 0.9), 1.5)
		face := ui.Rect{X: x, Y: y + 6.5, W: 22, H: 12}
		p.FillGradient(face, ui.LinearGradient{From: mark.Mix(white(1), 0.35), To: mark, Angle: 180}, 2.5)
		p.Stroke(face, black(0.13), 2.5, 0.5)
		p.Fill(ui.Rect{X: x + 2, Y: y + 7, W: 18, H: 0.5}, white(0.46), 0.25)
	})
}
