package portrait

// SettingsTokens describe the Settings Center navigation and content column.
type SettingsTokens struct {
	TopBar, Column                                    float32
	ColumnPadX, ColumnPadTop, ColumnPadBottom         float32
	GroupGap, HeadingGap, PageGroupGap, PagePadTop    float32
	NavRow, Collapse                                  float32
	Row, RowCompact, RowPadX, RowPadY, RowGap         float32
	DescriptionMax                                    float32
	SpaceAspect, SpaceBannerWidth, SpaceSelectionRing float32
	SpaceColumns, SpaceCardMin, SpaceGap              float32
}

var Settings = SettingsTokens{
	TopBar: 64, Column: 720,
	ColumnPadX: 32, ColumnPadTop: 28, ColumnPadBottom: 40,
	GroupGap: 28, HeadingGap: 10, PageGroupGap: 34, PagePadTop: 22,
	NavRow: Sizes.Large, Collapse: 720,
	Row: 56, RowCompact: 44, RowPadX: 16, RowPadY: 12, RowGap: 16,
	DescriptionMax: 440, SpaceAspect: 16.0 / 9, SpaceBannerWidth: 168, SpaceSelectionRing: 1.5,
	SpaceColumns: 5, SpaceCardMin: 114, SpaceGap: 10,
}

// SpaceGalleryNet is the gallery width inside the default Settings page.
func SpaceGalleryNet() float32 {
	return Settings.Column - 2*Settings.ColumnPadX - 2*Editor.Hairline - 2*Settings.RowPadX
}

// SpaceGalleryGroups are the Appearance matrix in row order: the harmony
// banner, then yang, yin and the generating cycle.
func SpaceGalleryGroups() [][]Space {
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
}

// SpaceGalleryColumns reports how many matrix cards fit in width, never
// more than SpaceColumns. A non-positive width uses the default page.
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

// SpaceGallerySpan is the column count of one semantic group. The harmony
// banner always occupies the whole row.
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

// IconScale is the only glyph sizing scale used by native surfaces.
type IconScale struct{ XS, S, M, L float32 }

var IconSizes = IconScale{XS: 12, S: 14, M: 16, L: 20}
