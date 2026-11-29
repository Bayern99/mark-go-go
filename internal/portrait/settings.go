package portrait

// SettingsTokens describe the Settings Center sheet, rail and content column.
type SettingsTokens struct {
	Width, Height, Margin, Radius             float32
	Rail, Header, Column                      float32
	ColumnPadX, ColumnPadTop, ColumnPadBottom float32
	GroupGap, HeadingGap                      float32
	NavRow, NavSectionGap, Collapse           float32
	Row, RowCompact, RowPadX, RowPadY, RowGap float32
	DescriptionMax                            float32
	SpacePreview, SpacePlatePreview           float32
	SpaceBannerWidth, SpaceBannerHeight       float32
	// SpaceColumns is the yang / yin / cycle matrix. SpaceCardMin and
	// SpaceGap fit that matrix in the default sheet: the content column
	// loses both ColumnPadX, the group hairline and both RowPadX, leaving
	// about 622, and 5×114 + 4×10 = 610.
	SpaceColumns, SpaceCardMin, SpaceGap float32
}

var Settings = SettingsTokens{
	Width: 1040, Height: 720, Margin: 32, Radius: Radii.XL,
	Rail: 224, Header: 44, Column: 720,
	ColumnPadX: 32, ColumnPadTop: 28, ColumnPadBottom: 40,
	GroupGap: 28, HeadingGap: 10,
	NavRow: Sizes.Large, NavSectionGap: 14, Collapse: 720,
	Row: 56, RowCompact: 44, RowPadX: 16, RowPadY: 12, RowGap: 16,
	DescriptionMax: 440, SpacePreview: 32, SpacePlatePreview: 56,
	SpaceBannerWidth: 160, SpaceBannerHeight: 90,
	SpaceColumns: 5, SpaceCardMin: 114, SpaceGap: 10,
}

// SpaceGalleryNet is the gallery width inside the default Settings sheet.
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
// more than SpaceColumns. A non-positive width uses the default sheet.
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
