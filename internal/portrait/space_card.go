package portrait

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func SpaceCard(c *ui.Context, space Space, selected, dark bool) ui.Element {
	return SpaceCardWithPlate(c, space, selected, dark, nil)
}

type spaceCardCacheKey struct {
	name    string
	label   string
	element string
	dark    bool
	mark    ui.Color
	accent  ui.Color
}

type spaceCardMeta struct {
	key         any
	label       string
	description string
}

var (
	spaceCardMetaCache    = map[spaceCardCacheKey]spaceCardMeta{}
	spaceCardPressShadows = Shadows{out(0, 1, 2, -1, black(0.18))}
	spaceCardHoverShadows = Shadows{out(0, 3, 7, -1, black(0.28))}
)

func cachedSpaceCardMeta(space Space, dark bool, scheme Scheme) spaceCardMeta {
	k := spaceCardCacheKey{
		name:    space.Name,
		label:   space.Label,
		element: space.Element,
		dark:    dark,
		mark:    scheme.Mark,
		accent:  scheme.Accent,
	}
	if m, ok := spaceCardMetaCache[k]; ok {
		return m
	}
	if len(spaceCardMetaCache) >= 256 {
		clear(spaceCardMetaCache)
	}
	m := spaceCardMeta{
		key:   BoxKey(JoinKey("settings-space-", space.Name)),
		label: JoinKey("Space: ", space.Label),
		description: fmt.Sprintf("%s. Mark #%02X%02X%02X. Accent #%02X%02X%02X.", space.Element,
			scheme.Mark.R, scheme.Mark.G, scheme.Mark.B, scheme.Accent.R, scheme.Accent.G, scheme.Accent.B),
	}
	spaceCardMetaCache[k] = m
	return m
}

func SpaceCardWithPlate(c *ui.Context, space Space, selected, dark bool, plate *ui.Bitmap) ui.Element {
	scheme := space.In(dark)
	meta := cachedSpaceCardMeta(space, dark, scheme)
	card := ui.ButtonBase(c.Key(meta.key)).Label(meta.label).
		Description(meta.description).
		AccessSelected(selected).Grow(1).MinWidth(0).Radius(Radii.M)
	hovered, pressed := card.Hovered(), card.Pressed()
	card.Children(func() {
		harmony := space.Polarity == PolarityHarmony
		tile := ui.Column(c).FillWidth().MinWidth(0).Gap(Form.HelpGap)
		if harmony {
			tile.Width(Settings.SpaceBannerWidth).Shrink(1)
		}
		tile.Children(func() {
			photo := ui.Box(c).FillWidth().MinWidth(0).AspectRatio(Settings.SpaceAspect).Radius(Radii.M).Clip()
			switch {
			case pressed:
				spaceCardPressShadows.Apply(photo)
			case hovered:
				spaceCardHoverShadows.Apply(photo)
			}
			if plate == nil {
				space.Preview(photo, dark)
			}
			photo.Children(func() {
				if plate != nil {
					ui.Image(c, plate).Fill().Fit(ui.Cover).ObjectPosition(space.FocalX, space.FocalY).IgnoreInput(true).AccessHidden(true)
				}
				if selected {
					ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(Radii.M).
						Border(Settings.SpaceSelectionRing, Colors.Accent).IgnoreInput(true).AccessHidden(true)
					ui.Box(c).Absolute().Top(Form.HelpGap).Right(Form.HelpGap).Radius(Radii.Pill).
						Size(IconSizes.L, IconSizes.L).Background(Colors.Accent).AlignItems(ui.Center).Justify(ui.Center).
						IgnoreInput(true).AccessHidden(true).Children(func() { Glyph(c, IconCheck, IconSizes.XS, Colors.OnAccent) })
				}
			})
			name := Label(c, space.Label).FontWeight(500).FillWidth().MaxLines(1).Ellipsis("…")
			element := Caption(c, space.Element).FillWidth().MaxLines(1).Ellipsis("…")
			if harmony {
				name.TextAlign(ui.Center)
				element.TextAlign(ui.Center)
			}
		})
	})
	if hovered && !c.KeyboardInput() {
		spaceCardTooltip(c, card, scheme)
	}
	return card
}

func spaceCardTooltip(c *ui.Context, card ui.Element, scheme Scheme) {
	ui.TooltipBase(c, card, func(tip ui.Element) {
		Materials.Sheet.Apply(tip.Radius(Radii.S).Padding(Form.HelpGap, Form.Gap).Gap(Form.Gap).AlignItems(ui.Center))
		tip.Children(func() {
			for _, item := range []struct {
				name  string
				color ui.Color
			}{{"Mark", scheme.Mark}, {"Accent", scheme.Accent}} {
				ui.Box(c).Size(Form.Gap, Form.Gap).Radius(Radii.Pill).Background(item.color)
				Caption(c, item.name)
			}
		})
		tip.AttachedOrigin().Transition(Overlays.Tooltip.Transition(c, card.FocusVisible()))
	})
}
