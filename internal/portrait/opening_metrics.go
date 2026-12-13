package portrait

const (
	OpeningImageHeight float32 = 150
	OpeningTitleTop    float32 = 45
	OpeningTitleAfter  float32 = 52
)

func OpeningTitle() TypeStyle {
	return TypeStyle{
		Family:  "Georgia, Songti SC, Noto Serif CJK SC, SimSun, serif",
		Size:    32,
		Leading: 43,
	}
}
