package portrait_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func BenchmarkPortraitUseAndPressRest(b *testing.B) {
	portrait.Use(portrait.DefaultSpace, false)
	portrait.UseEditor(16, 13, 624)
	tt := ui.NewTester(func(c *ui.Context) {
		portrait.Use(portrait.DefaultSpace, false)
		portrait.UseEditor(16, 13, 624)
		ui.Column(c).Fill().Background(portrait.Colors.Chrome).Padding(16).Gap(4).Children(func() {
			for i := range 12 {
				btn := ui.ButtonBase(c).Size(96, portrait.Sizes.Regular).Radius(portrait.Radii.M)
				portrait.Press(btn, portrait.Look(i%int(portrait.ActionSecondary+1)))
			}
			for i := range 12 {
				row := ui.Row(c).Size(180, portrait.Sizes.Large).Radius(portrait.Radii.M)
				portrait.RowHover(row, i == 0)
			}
			for range 4 {
				card := portrait.RaisedCard(c).Size(180, 44)
				portrait.ClickableCardFeedback(c, card, card)
			}
		})
	}, 480, 720)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		tt.Frame()
	}
}

func BenchmarkPopoverOpenFrame(b *testing.B) {
	portrait.Use(portrait.DefaultSpace, false)
	optKeys := make([]string, 12)
	optLabels := make([]string, 12)
	for i := range optKeys {
		optKeys[i] = "opt:" + strconv.Itoa(i)
		optLabels[i] = "model-option-" + strconv.Itoa(i)
	}
	open := false
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(portrait.Colors.Chrome).Padding(24).Children(func() {
			anchor := portrait.SecondaryButton(c, "Models", "Models")
			portrait.PopoverWithSpec(c, anchor, &open, portrait.PopoverSpec{Width: 260, MaxHeight: 240, Title: "Model"}, func() {
				for i, key := range optKeys {
					row := ui.Row(c.Key(key)).FillWidth().Height(portrait.Sizes.Regular).Padding(0, portrait.Form.PadX).AlignItems(ui.Center)
					portrait.RowHover(row, false)
					row.Children(func() {
						portrait.Type.UI.Apply(ui.Text(c, optLabels[i])).TextColor(portrait.Colors.Ink)
					})
				}
			})
		})
	}, 420, 400)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		open = true
		tt.Frame()
		tt.Advance(8 * time.Millisecond)
		tt.Advance(16 * time.Millisecond)
		open = false
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
}
