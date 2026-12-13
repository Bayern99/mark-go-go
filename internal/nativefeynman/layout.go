package nativefeynman

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func compactResearchLayout() bool {
	c := ui.Current()
	return c.Size().Get().Height < 6*portrait.Form.AreaMin
}

const (
	researchComposerPadX   = 7
	researchComposerGap    = 5
	researchComposerNarrow = 320
	wideComposerTools      = 398
)

func composerContentWidth(composer ui.Element) float32 {
	c := ui.Current()
	if composer.Valid() {
		if width := composer.Size().Get().Width; width > 0 {
			return max(1, width-2*(researchComposerPadX+1))
		}
		if width := composer.Bounds().W; width > 0 {
			return max(1, width-2*(researchComposerPadX+1))
		}
	}
	width := c.Size().Get().Width
	return max(1, width-2*portrait.Shell.PageInset)
}

type composerMenuGeometry struct {
	width, listHeight, gap, offsetX float32
	below                           bool
}

func composerMenuLayout(container, trigger ui.Element, width, chrome float32) composerMenuGeometry {
	c := ui.Current()
	size := c.Size().Peek()
	windowWidth, height := size.Width, size.Height
	margin := portrait.Shell.PageInset
	anchor, bounds := trigger.Bounds(), container.Bounds()
	if bounds.W <= 0 {
		bounds = ui.Rect{X: margin, Y: anchor.Y, W: windowWidth - 2*margin, H: anchor.H}
	}
	width = min(width, bounds.W)
	x := anchor.X
	if ui.Untrack(c.Direction) == ui.RightToLeft {
		x += anchor.W - width
	}
	offset := max(bounds.X, min(x, bounds.X+bounds.W-width)) - x
	gap := portrait.Form.HelpGap + max(0, anchor.Y-bounds.Y)
	padding := margin + chrome + 2*portrait.Form.PopoverPad
	available := anchor.Y - gap - padding
	below := height - bounds.Y - bounds.H - portrait.Form.HelpGap - padding
	down := available < portrait.Sizes.Regular && below > available
	if down {
		available = below
		gap = portrait.Form.HelpGap + max(0, bounds.Y+bounds.H-anchor.Y-anchor.H)
	}
	return composerMenuGeometry{
		width: width, gap: gap, offsetX: offset, below: down,
		listHeight: max(portrait.Sizes.Regular, min(portrait.Form.ListMax, available)),
	}
}
