package nativegenui

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/egoist/mygo/ui"
)

func BenchmarkTimerToggleFrame(b *testing.B) {
	preview := genui.StatementPreview{Statements: []string{
		`$left = 120`,
		`root = Col([Timer($left, "Rest"), Timer($left, "Focus")])`,
	}}
	var v documentView
	v.progressed(genui.GenerateProgress{Preview: &preview})
	app := ui.NewTesterWith(func() {
		v.preview.View()
	}, 896, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	app.Frame()
	if err := app.Click("Start"); err != nil {
		b.Fatal(err)
	}
	app.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		b.StopTimer()
		var err error
		if i%2 == 0 {
			err = app.Click("Pause")
		} else {
			err = app.Click("Start")
		}
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		app.Frame()
	}
}
