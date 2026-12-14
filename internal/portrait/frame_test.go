package portrait_test

import (
	"bytes"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCardPaintsExactlyAsSheetWithMediumRadius(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	card := ui.NewTester(onChrome(func() {
		portrait.Card().Style(s.Width(96), s.Height(48))
	}), 180, 120)
	reference := ui.NewTester(onChrome(func() {
		e := ui.Column().Style(s.Width(96), s.Height(48), s.Radius(portrait.Radii.M))
		tok.Materials.Sheet.Apply(e)
	}), 180, 120)
	card.Frame()
	reference.Frame()
	if !bytes.Equal(card.Image().Pix, reference.Image().Pix) {
		t.Fatal("Card does not paint as Materials.Sheet with Radii.M")
	}
	uitest.AssertReactiveClean(t, card)
	uitest.AssertReactiveClean(t, reference)
}
