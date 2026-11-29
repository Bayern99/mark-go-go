package portrait_test

import (
	"bytes"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestCardPaintsExactlyAsSheetWithMediumRadius(t *testing.T) {
	card := ui.NewTester(onChrome(func(c *ui.Context) {
		portrait.Card(c).Size(96, 48)
	}), 180, 120)
	reference := ui.NewTester(onChrome(func(c *ui.Context) {
		e := ui.Column(c).Size(96, 48).Radius(portrait.Radii.M)
		portrait.Materials.Sheet.Apply(e)
	}), 180, 120)
	card.Frame()
	reference.Frame()
	if !bytes.Equal(card.Image().Pix, reference.Image().Pix) {
		t.Fatal("Card does not paint as Materials.Sheet with Radii.M")
	}
}
