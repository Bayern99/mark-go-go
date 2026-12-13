package portrait

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func pigmentName(c s.Color) string {
	if c.A != 255 {
		return ""
	}
	switch uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) {
	case 0xF7DA94:
		return "香水玫瑰黄"
	case 0x685E48:
		return "燕羽灰"
	case 0xF2E6CE:
		return "荔肉白"
	case 0xF9E9CD:
		return "米色"
	case 0xE2C17C:
		return "浅驼色"
	case 0x815F25:
		return "莱阳梨黄"
	case 0x503E2A:
		return "橄榄灰"
	case 0x66462A:
		return "驼色"
	case 0xF0ADA0:
		return "桃红"
	case 0x964D22:
		return "岩石棕"
	case 0xE8B49A:
		return "玉粉红"
	case 0x873D24:
		return "淡豆沙"
	case 0x4B2E2B:
		return "玫瑰灰"
	case 0x481E1C:
		return "豆沙"
	case 0xF7CFBA:
		return "介壳淡粉红"
	case 0xF6AD8F:
		return "淡藏花红"
	case 0xAB372F:
		return "鹅血石红"
	case 0xF1F0ED:
		return "银白"
	case 0xD0DFE6:
		return "远天蓝"
	case 0x93B5CF:
		return "星蓝"
	case 0x8ABCD1:
		return "秋波蓝"
	case 0x475164:
		return "鲸鱼灰"
	case 0x0F1423:
		return "钢蓝"
	case 0x15559A:
		return "海涛蓝"
	case 0x2F2F35:
		return "水牛灰"
	case 0xC7D2D4:
		return "鸥蓝"
	case 0x2B333E:
		return "青灰"
	case 0x1C2938:
		return "鸽蓝"
	case 0x142334:
		return "钢青"
	case 0xEEF7F2:
		return "月白"
	case 0xB9DEC9:
		return "竹篁绿"
	case 0x83CBAC:
		return "粉绿"
	case 0x126E82:
		return "玉鈫蓝"
	case 0x134857:
		return "苍蓝"
	case 0x223E36:
		return "苍绿"
	case 0x1F2623:
		return "苷蓝绿"
	case 0x141E1B:
		return "莽丛绿"
	case 0x15231B:
		return "云杉绿"
	case 0xDFECD5:
		return "艾背绿"
	case 0xF8F4ED:
		return "汉白玉"
	case 0xE4DFD7:
		return "珍珠灰"
	case 0x1D3F5A:
		return "夜筵青"
	case 0xF2F3F4:
		return "霜白"
	case 0x424B50:
		return "鸦青"
	case 0x0E100F:
		return "玄黑"
	case 0xB0D8E8:
		return "雪青"
	case 0xA8C9E4:
		return "缥色"
	case 0xE0E7EF:
		return "月魄"
	case 0xD0E7F9:
		return "霜华"
	case 0xE8F4F8:
		return "霜色"
	case 0x1A1A1A:
		return "玄色"
	case 0xF2F0E6:
		return "素衣"
	case 0xD6C9B8:
		return "素鞸"
	case 0x1D1B1C:
		return "墨色"
	case 0xE8F4F0:
		return "白雪藤"
	case 0xC6E3E1:
		return "凝脂莲青"
	case 0xD9CBB8:
		return "杏子灰"
	case 0x3B4F5C:
		return "黛色"
	case 0xA0D6B4:
		return "松花绿"
	case 0x2E5D4A:
		return "苍筤"
	case 0x9E2F2F:
		return "汉绣红"
	case 0xD9C6B3:
		return "藕丝秋"
	case 0x2E5D8C:
		return "石青"
	case 0x0F1A20:
		return "墨黑"
	case 0x1A3A5F:
		return "青黛"
	}
	return ""
}

func (sc Scheme) pigments() []s.Color {
	colors := []s.Color{sc.From, sc.To, sc.Accent, sc.Mark}
	if sc.Mark == sc.Accent {
		return colors[:3]
	}
	return colors
}

func (sc Scheme) PigmentNames() string {
	var names [4]string
	count := 0
	for _, color := range sc.pigments() {
		if name := pigmentName(color); name != "" {
			names[count] = name
			count++
		}
	}
	return strings.Join(names[:count], " ")
}

var (
	pigmentStripFull    = s.Of(s.Justify(s.SpaceBetween), s.Gap(0))
	pigmentStripCompact = s.Of(s.Justify(s.Start), s.Gap(Form.Gap))
	pigmentSwatchBase   = s.Of(s.Width(18), s.Height(12), s.Radius(3))
	pigmentItemStyle    = s.Of(s.Gap(Form.Gap), s.Align(s.Center), s.NoShrink(true))
)

func SpacePigments(scheme Scheme) {
	const fullWidth = 296
	strip := ui.Row().Style(s.Width(fullWidth), s.MaxWidth(s.Percent(100)), s.Align(s.Center))
	size := strip.Size()
	compact := func() bool {
		w := size.Get().Width
		return w > 0 && w < fullWidth-1
	}
	strip.Style(s.Dynamic(func() s.Attr {
		if compact() {
			return pigmentStripCompact
		}
		return pigmentStripFull
	}))
	c := ui.Current()
	ink2 := ColorStyle(func(t *Tokens) s.Color { return t.Colors.Ink2 })
	swatchRim := s.Shadow(func() s.BoxShadow {
		return s.BoxShadow{Spread: 0.65, Color: TokensOf(c).Colors.Ink.Alpha(0.21), Inset: true}
	})
	strip.Children(func() {
		for _, color := range scheme.pigments() {
			name := pigmentName(color)
			if name == "" {
				continue
			}
			ui.Row().Style(pigmentItemStyle).Children(func() {
				ui.Box().Style(pigmentSwatchBase, s.Background(color), swatchRim).AccessHidden(true)
				ui.Show(func() bool { return !compact() }, func() {
					Caption(name).Style(ink2, s.SingleLine(true))
				})
			})
		}
		ui.Show(compact, func() {
			Caption(pigmentName(scheme.Accent)).Style(ink2, s.SingleLine(true))
		})
	})
}
