package portrait

type FormTokens struct {
	Field, FieldCompact                   float32
	Radius, PadX, Gap                     float32
	AreaMin, AreaCompact, AreaPadY        float32
	LabelGap, HelpGap                     float32
	SelectMin, SelectMax                  float32
	MenuRow, MenuRadius, MenuPad          float32
	MenuMin, MenuMax, PopupMenuMin        float32
	PopoverPad, PopoverGap, PopoverHeader float32
	PopoverWide                           float32
	DialogWidth, DialogPad, DialogGap     float32
	ListMax                               float32
	BubbleRatio, BubbleMax                float32
}

var Form = FormTokens{
	Field: Sizes.Large, FieldCompact: Sizes.Regular,
	Radius: Radii.M, PadX: 10, Gap: 6,
	AreaMin: 72, AreaCompact: 42, AreaPadY: 8,
	LabelGap: 6, HelpGap: 4,
	SelectMin: 128, SelectMax: 260,
	MenuRow: Sizes.Large, MenuRadius: Radii.S, MenuPad: 6, MenuMin: 180, MenuMax: 320, PopupMenuMin: 220,
	PopoverPad: 6, PopoverGap: 2, PopoverHeader: Sizes.Large, PopoverWide: 520,
	DialogWidth: 420, DialogPad: 20, DialogGap: 12,
	ListMax:     280,
	BubbleRatio: 0.82, BubbleMax: 360,
}
