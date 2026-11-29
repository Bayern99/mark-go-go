package portrait

import (
	"strings"
	"testing"
)

func TestSpaceSearchKeywordsCoverEverySpace(t *testing.T) {
	wantPinyin := map[string]string{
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
	if len(wantPinyin) != len(Spaces) || len(spacePinyin) != len(Spaces) {
		t.Fatalf("pinyin table has %d entries and Spaces has %d", len(spacePinyin), len(Spaces))
	}
	var yang, yin, cycle int
	for _, space := range Spaces {
		pinyin, ok := wantPinyin[space.Name]
		if !ok {
			t.Errorf("no pinyin locked for %s", space.Name)
			continue
		}
		got := space.SearchKeywords()
		for _, part := range []string{space.Label, space.Name, space.Element, pinyin} {
			if !strings.Contains(got, part) {
				t.Errorf("%s keywords %q missing %q", space.Name, got, part)
			}
		}
		switch space.Polarity {
		case PolarityHarmony:
			if !strings.Contains(got, "太和 harmony") {
				t.Errorf("%s keywords %q missing harmony", space.Name, got)
			}
			if strings.Contains(got, "阳") || strings.Contains(got, "阴") || strings.Contains(got, "相生") {
				t.Errorf("%s harmony keywords include another polarity: %q", space.Name, got)
			}
		case PolarityYang:
			yang++
			if !strings.Contains(got, "阳 yang") {
				t.Errorf("%s keywords %q missing yang", space.Name, got)
			}
			if strings.Contains(got, "阴") || strings.Contains(got, "相生") || strings.Contains(got, "harmony") {
				t.Errorf("%s yang keywords include another polarity: %q", space.Name, got)
			}
		case PolarityYin:
			yin++
			if !strings.Contains(got, "阴 yin") {
				t.Errorf("%s keywords %q missing yin", space.Name, got)
			}
			if strings.Contains(got, "阳") || strings.Contains(got, "相生") || strings.Contains(got, "harmony") {
				t.Errorf("%s yin keywords include another polarity: %q", space.Name, got)
			}
		case PolarityCycle:
			cycle++
			if !strings.Contains(got, "相生 cycle") {
				t.Errorf("%s keywords %q missing cycle", space.Name, got)
			}
			if strings.Contains(got, "阳") || strings.Contains(got, "阴") || strings.Contains(got, "harmony") {
				t.Errorf("%s cycle keywords include another polarity: %q", space.Name, got)
			}
		default:
			t.Errorf("%s has unknown polarity %q", space.Name, space.Polarity)
		}
	}
	if yang != 5 || yin != 5 || cycle != 5 {
		t.Fatalf("polarity counts yang=%d yin=%d cycle=%d, want 5 each", yang, yin, cycle)
	}
}
