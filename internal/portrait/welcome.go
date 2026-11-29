package portrait

import "github.com/egoist/mygo/ui"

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
	veil := white
	if dark {
		veil = black
	}
	return e.LinearGradient(ui.LinearGradient{
		Angle: 180,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: veil(0.16), At: 0},
			{Color: veil(0), At: 0.16},
			{Color: veil(0), At: 0.62},
			{Color: veil(0.48), At: 1},
		},
	})
}

func WelcomeActionScrim(e ui.Element, dark bool) ui.Element {
	if !dark {
		return e
	}
	return e.RadialGradient(ui.RadialGradient{
		Center: ui.Point{X: 0.18, Y: 0.54},
		Radius: 200,
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: white(0.09), At: 0},
			{Color: white(0.035), At: 0.42},
			{Color: white(0), At: 1},
		},
	})
}
