package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type SettingsTokens struct {
	TopBar, Column, FormColumn, FormMin               float32
	ColumnPadX, ColumnPadTop, ColumnPadBottom         float32
	RailPadX, RailSearchPad, RailNavGap, RailGroupGap float32
	SubRailWidth, SubRailPadX, SubRailPadY            float32
	SubRailGap, SubRailBar                            float32
	GroupGap, HeadingGap                              float32
	NavRow, NavIconGap, Collapse                      float32
	Row, RowCompact, RowPadX, RowPadY, RowGap         float32
	DescriptionMax, StatusDot                         float32
	SpaceAspect, SpaceBannerWidth, SpaceSelectionRing float32
	SpaceColumns, SpaceCardMin, SpaceGap              float32
}

var Settings = SettingsTokens{
	TopBar: 64, Column: 720, FormColumn: 880, FormMin: 560,
	ColumnPadX: 32, ColumnPadTop: 34, ColumnPadBottom: 40,
	RailPadX: 16, RailSearchPad: 14, RailNavGap: 6, RailGroupGap: 14,
	SubRailWidth: 216, SubRailPadX: 20, SubRailPadY: 20, SubRailGap: 6, SubRailBar: 2.5,
	GroupGap: 34, HeadingGap: 10,
	NavRow: Sizes.Large, NavIconGap: 8, Collapse: 720,
	Row: 56, RowCompact: 44, RowPadX: 16, RowPadY: 12, RowGap: 16,
	DescriptionMax: 440, StatusDot: 6, SpaceAspect: 16.0 / 9, SpaceBannerWidth: 168, SpaceSelectionRing: 1.5,
	SpaceColumns: 5, SpaceCardMin: 114, SpaceGap: 10,
}

func SettingsContentMax(gallery bool) float32 {
	if gallery {
		return Settings.Column
	}
	return Settings.FormColumn
}

func SettingsShowPluginSections(paperWidth float32) bool {
	return paperWidth-Settings.SubRailWidth >= Settings.FormMin
}

var (
	settingsLabelMeasureStyle = s.Of(s.Font(FontSans), s.FontSize(Type.UI.Size))
	settingsTitleMeasureStyle = s.Of(s.Font(FontSans), s.FontSize(Type.UI.Size), s.FontWeight(600))
	settingsRowMeasureStyle   = s.Of(s.Font(FontSans), s.FontSize(Type.UI.Size), s.FontWeight(500))
)

func SettingsCategoryWidth(labels []string, extra float32) float32 {
	widest := float32(0)
	for _, label := range labels {
		w := ui.ShapeText(label, settingsLabelMeasureStyle, 0).Width
		widest = max(widest, w)
	}
	item := 2*Form.PadX + IconSizes.L + Settings.NavIconGap + widest
	title := ui.ShapeText("Settings", settingsTitleMeasureStyle, 0).Width
	heading := Sizes.Regular + Form.Gap + title
	return Settings.RailPadX + max(item, heading, Form.MenuMin) + Settings.RailPadX + extra
}

func SettingsTitleInset() float32 {
	return max(Settings.RailPadX, ui.Current().TitleBar().Get().Left+Settings.RailPadX)
}

func SettingsRowNeedsStack(title string, controlWidth, innerWidth float32) bool {
	if innerWidth <= 0 || controlWidth <= 0 {
		return false
	}
	label := ui.ShapeText(title, settingsRowMeasureStyle, 0).Width
	return label+Settings.RowGap+controlWidth > innerWidth
}

func SpaceGalleryNet() float32 {
	return Settings.Column - 2*Settings.ColumnPadX - 2*Hairline - 2*Settings.RowPadX
}

var cachedSpaceGalleryGroups = func() [][]Space {
	groups := [][]Space{{}, {}, {}, {}}
	for _, space := range Spaces {
		switch space.Polarity {
		case PolarityHarmony:
			groups[0] = append(groups[0], space)
		case PolarityYang:
			groups[1] = append(groups[1], space)
		case PolarityYin:
			groups[2] = append(groups[2], space)
		default:
			groups[3] = append(groups[3], space)
		}
	}
	return groups
}()

func SpaceGalleryGroups() [][]Space {
	return cachedSpaceGalleryGroups
}

func SpaceGalleryColumns(width float32) int {
	columns := galleryColumns(width)
	cap := int(Settings.SpaceColumns)
	if cap < 1 {
		cap = 1
	}
	if columns > cap {
		return cap
	}
	return columns
}

func SpaceGallerySpan(group []Space, width float32) int {
	if len(group) > 0 && group[0].Polarity == PolarityHarmony {
		return 1
	}
	return SpaceGalleryColumns(width)
}

func galleryColumns(width float32) int {
	if width <= 0 {
		width = SpaceGalleryNet()
	}
	gap := Settings.SpaceGap
	slot := Settings.SpaceCardMin + gap
	if slot <= 0 {
		return 1
	}
	columns := int((width + gap) / slot)
	if columns < 1 {
		return 1
	}
	return columns
}

type IconScale struct{ XS, S, M, L float32 }

var IconSizes = IconScale{XS: 12, S: 14, M: 16, L: 20}
