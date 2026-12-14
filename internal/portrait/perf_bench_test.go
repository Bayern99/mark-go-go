package portrait_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func BenchmarkPortraitUseAndPressRest(b *testing.B) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	_ = portrait.EditorFor(16, 13, 624)
	tt := ui.NewTester(func() {
		portrait.SetTheme(tok.Space, tok.Dark)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Chrome), s.Padding(16), s.Gap(4)).Children(func() {
			for i := range 12 {
				btn := ui.ButtonBase().Style(s.Width(96), s.Height(portrait.Sizes.Regular), s.Radius(portrait.Radii.M))
				portrait.Press(btn, portrait.Look(i%int(portrait.ActionSecondary+1)))
			}
			for i := range 12 {
				row := ui.Row().Style(s.Width(180), s.Height(portrait.Sizes.Large), s.Radius(portrait.Radii.M))
				if i == 0 {
					portrait.RowFeedback(row, func() bool { return true }, nil)
				} else {
					portrait.RowHover(row)
				}
			}
			for range 4 {
				card := portrait.RaisedCard().Style(s.Width(180), s.Height(44))
				portrait.ClickableCardFeedback(card, card)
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
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	optKeys := make([]string, 12)
	optLabels := make([]string, 12)
	for i := range optKeys {
		optKeys[i] = "opt:" + strconv.Itoa(i)
		optLabels[i] = "model-option-" + strconv.Itoa(i)
	}
	rowBaseStyle := s.Of(s.Width(s.Fill), s.Height(portrait.Sizes.Regular), s.Padding(0, portrait.Form.PadX), s.Align(s.Center))
	textStyle := s.Of(portrait.Type.UI.Attr(), s.TextColor(s.Palette.Text))
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		portrait.SetTheme(tok.Space, tok.Dark)
		rowStyle := s.Of(rowBaseStyle, portrait.RowHoverAttr())
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Chrome), s.Padding(24)).Children(func() {
			anchor := portrait.SecondaryButton("Models", "Models")
			portrait.PopoverWithSpec(anchor, open, portrait.PopoverSpec{Width: 260, MaxHeight: 240, Title: "Model"}, func() {
				for i, key := range optKeys {
					ui.Row().Key(key).Style(rowStyle).Children(func() {
						ui.Text(optLabels[i]).Style(textStyle)
					})
				}
			})
		})
	}, 420, 400)
	tt.Frame()
	open.Set(true)
	tt.Frame()
	if !tt.HasText("model-option-11") {
		b.Fatal("popover did not open")
	}
	open.Set(false)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		open.Set(true)
		tt.Frame()
		tt.Advance(8 * time.Millisecond)
		tt.Advance(16 * time.Millisecond)
		open.Set(false)
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
}
