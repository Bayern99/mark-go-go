package portrait

import "github.com/egoist/mygo/ui"

func (s Space) WelcomeFocalX() float32 {
	return min(s.FocalX, 0.54)
}

func (s ShellTokens) WelcomeBottomInset(width, height float32) float32 {
	portraitLift := min(height*0.22, max(float32(0), height-width*0.71))
	return height*0.1 + s.WelcomeClusterLift + portraitLift
}

func (s ShellTokens) WelcomeType(width float32) (TypeStyle, TypeStyle) {
	const titleMeasure = 22
	title := s.WelcomeTitle
	if width < titleMeasure*s.WelcomeTitleCompact.Size {
		title = s.WelcomeTitleCompact
	}
	scale := min(float32(1), width/(titleMeasure*title.Size))
	title.Size *= scale
	title.Leading *= scale
	title.Tracking *= scale
	subtitle := s.WelcomeSubtitle
	t := max(float32(0), (title.Size-s.WelcomeTitleCompact.Size)/(s.WelcomeTitle.Size-s.WelcomeTitleCompact.Size))
	subtitle.Size = s.WelcomeSubtitleCompact.Size + t*(subtitle.Size-s.WelcomeSubtitleCompact.Size)
	subtitle.Leading = s.WelcomeSubtitleCompact.Leading + t*(subtitle.Leading-s.WelcomeSubtitleCompact.Leading)
	return title, subtitle
}

func WelcomeQuietScrim(e ui.Element, dark bool) ui.Element {
	veil := white
	if dark {
		veil = black
	}
	return e.LinearGradient(ui.LinearGradient{
		Angle: 90,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: veil(0.24), At: 0},
			{Color: veil(0.08), At: 0.42},
			{Color: veil(0), At: 0.68},
		},
	})
}

func WelcomeEdgeScrim(e ui.Element, dark bool) ui.Element {
	veil, strength := white, float32(0.66)
	if dark {
		veil, strength = black, 0.52
	}
	return e.LinearGradient(ui.LinearGradient{
		Angle: 180,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: veil(0.16), At: 0},
			{Color: veil(0), At: 0.16},
			{Color: veil(0), At: 0.62},
			{Color: veil(strength * 0.72), At: 0.86},
			{Color: veil(strength), At: 1},
		},
	})
}
