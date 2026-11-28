package portrait

import "strings"

// spacePinyin is the toneless reading of each Space's stem (or cycle) and
// its two-character mood, so search can match zhaorong as well as 昭融.
var spacePinyin = map[string]string{
	"FiveElements": "taihe wuxingquanbei",
	"JiaWood":      "jiamu zhili",
	"BingFire":     "binghuo langzhao",
	"WuEarth":      "wutu guzhong",
	"GengMetal":    "gengjin gangduan",
	"RenWater":     "renshui tongliu",
	"YiWood":       "yimu shuman",
	"DingFire":     "dinghuo zhaorong",
	"JiEarth":      "jitu runxu",
	"XinMetal":     "xinjin qingying",
	"GuiWater":     "guishui runwei",
	"WaterWood":    "shuishengmu zisheng",
	"WoodFire":     "mushenghuo furong",
	"FireEarth":    "huoshengtu wenxu",
	"EarthMetal":   "tushengjin runying",
	"MetalWater":   "jinshengshui cuiqing",
}

// SearchKeywords is the needle for one Space: English label, canonical name,
// Chinese element, toneless pinyin, and polarity. It is derived data, not a
// field, so Space stays a comparable value.
func (s Space) SearchKeywords() string {
	parts := []string{s.Label, s.Name, s.Element, spacePinyin[s.Name], s.polarityKeywords()}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			out = append(out, part)
		}
	}
	return strings.Join(out, " ")
}

func (s Space) polarityKeywords() string {
	switch s.Polarity {
	case PolarityHarmony:
		return "太和 harmony"
	case PolarityYang:
		return "阳 yang"
	case PolarityYin:
		return "阴 yin"
	case PolarityCycle:
		return "相生 cycle"
	default:
		return ""
	}
}
