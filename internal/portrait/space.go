package portrait

import (
	"hash/fnv"

	"github.com/egoist/mygo/ui"
)

type Scheme struct {
	From, To, Paper, Code ui.Color
	Accent, Mark          ui.Color
	Success, Warn, Danger ui.Color
}

// Space is the scenery and accent of one workspace, in the light and the
// dark appearance. It stays a comparable value so theme caches can key on it.
type Space struct {
	Name, Label, Element string
	Polarity             SpacePolarity
	PlateBase            string
	FocalX, FocalY       float32
	Light, Dark          Scheme
}

type SpacePolarity string

const (
	PolarityHarmony SpacePolarity = "harmony"
	PolarityYang    SpacePolarity = "yang"
	PolarityYin     SpacePolarity = "yin"
	PolarityCycle   SpacePolarity = "cycle"
)

const (
	sceneryAngle       = 160
	sceneryTranslucent = 0.92
)

var (
	lightSuccess, lightWarn, lightDanger = ui.Hex("#1A6840"), ui.Hex("#815F25"), ui.Hex("#AB372F")
	darkSuccess, darkWarn, darkDanger    = ui.Hex("#A4C2A8"), ui.Hex("#D8C37C"), ui.Hex("#F6AD8F")
)

func light(from, to, paper, code, accent, mark string) Scheme {
	return Scheme{ui.Hex(from), ui.Hex(to), ui.Hex(paper), ui.Hex(code), ui.Hex(accent), ui.Hex(mark), lightSuccess, lightWarn, lightDanger}
}

func dark(from, to, paper, code, accent, mark string) Scheme {
	return Scheme{ui.Hex(from), ui.Hex(to), ui.Hex(paper), ui.Hex(code), ui.Hex(accent), ui.Hex(mark), darkSuccess, darkWarn, darkDanger}
}

func (s Scheme) elements(success, warn, danger ui.Color) Scheme {
	s.Success, s.Warn, s.Danger = success, warn, danger
	return s
}

// Spaces is the closed semantic matrix of sixteen Wu Xing Spaces
// (wuxing@adr-0014 and wuxing@adr-0021).
var Spaces = [...]Space{
	{Name: "FiveElements", Label: "Five Elements", Element: "太和 · 五行全备", Polarity: PolarityHarmony, PlateBase: "five_elements", FocalX: 0.58, FocalY: 0.62,
		Light: light("#F2E6CE", "#C6E3E1", "#FFFFFF", "#FBF7EE", "#2E5D8C", "#AB372F"),
		Dark:  dark("#0E100F", "#1A3A5F", "#1A1A1A", "#25211C", "#B0D8E8", "#F6AD8F")},
	{Name: "JiaWood", Label: "Jia Wood", Element: "甲木 · 植立", Polarity: PolarityYang, PlateBase: "jia_wood", FocalX: 0.75, FocalY: 0.45,
		Light: light("#E8F4F0", "#C6E3E1", "#FFFFFF", "#F3F7F5", "#223E36", "#223E36"),
		Dark:  dark("#15231B", "#223E36", "#151B18", "#1D2622", "#83CBAC", "#83CBAC")},
	{Name: "BingFire", Label: "Bing Fire", Element: "丙火 · 朗照", Polarity: PolarityYang, PlateBase: "bing_fire", FocalX: 0.65, FocalY: 0.55,
		Light: light("#F2E6CE", "#F7CFBA", "#FFFFFF", "#FBF6F1", "#9E2F2F", "#9E2F2F"),
		Dark:  dark("#1D1B1C", "#4B2E2B", "#1B1717", "#251F1E", "#F0ADA0", "#F0ADA0")},
	{Name: "WuEarth", Label: "Wu Earth", Element: "戊土 · 固重", Polarity: PolarityYang, PlateBase: "wu_earth", FocalX: 0.58, FocalY: 0.68,
		Light: light("#F9E9CD", "#E2C17C", "#FFFFFF", "#FAF6EE", "#66462A", "#66462A"),
		Dark:  dark("#1A1A1A", "#503E2A", "#1A1816", "#24201C", "#E2C17C", "#E2C17C")},
	{Name: "GengMetal", Label: "Geng Metal", Element: "庚金 · 刚断", Polarity: PolarityYang, PlateBase: "geng_metal", FocalX: 0.75, FocalY: 0.50,
		Light: light("#F2F3F4", "#D0E7F9", "#FFFFFF", "#F4F6F8", "#3B4F5C", "#3B4F5C"),
		Dark:  dark("#0E100F", "#2B333E", "#16181A", "#1F2226", "#D0E7F9", "#D0E7F9")},
	{Name: "RenWater", Label: "Ren Water", Element: "壬水 · 通流", Polarity: PolarityYang, PlateBase: "ren_water", FocalX: 0.55, FocalY: 0.72,
		Light: light("#E0E7EF", "#C7D2D4", "#FFFFFF", "#F3F6F9", "#1D3F5A", "#1D3F5A"),
		Dark:  dark("#0F1423", "#1C2938", "#14181E", "#1C222B", "#8ABCD1", "#8ABCD1")},
	{Name: "YiWood", Label: "Yi Wood", Element: "乙木 · 舒蔓", Polarity: PolarityYin, PlateBase: "yi_wood", FocalX: 0.72, FocalY: 0.40,
		Light: light("#EEF7F2", "#DFECD5", "#FFFFFF", "#F4F8F4", "#2E5D4A", "#2E5D4A"),
		Dark:  dark("#141E1B", "#134857", "#151B1A", "#1D2625", "#B9DEC9", "#B9DEC9")},
	{Name: "DingFire", Label: "Ding Fire", Element: "丁火 · 昭融", Polarity: PolarityYin, PlateBase: "ding_fire", FocalX: 0.68, FocalY: 0.55,
		Light: light("#F1F0ED", "#D9C6B3", "#FFFFFF", "#F9F6F2", "#873D24", "#873D24"),
		Dark:  dark("#0E100F", "#481E1C", "#1A1615", "#241E1C", "#E8B49A", "#E8B49A")},
	{Name: "JiEarth", Label: "Ji Earth", Element: "己土 · 润蓄", Polarity: PolarityYin, PlateBase: "ji_earth", FocalX: 0.58, FocalY: 0.70,
		Light: light("#F1F0ED", "#F2E6CE", "#FFFFFF", "#F8F6F1", "#815F25", "#815F25"),
		Dark:  dark("#1F2623", "#424B50", "#181A1A", "#212525", "#D6C9B8", "#D6C9B8")},
	{Name: "XinMetal", Label: "Xin Metal", Element: "辛金 · 清莹", Polarity: PolarityYin, PlateBase: "xin_metal", FocalX: 0.72, FocalY: 0.45,
		Light: light("#F8F4ED", "#E4DFD7", "#FFFFFF", "#F7F6F4", "#685E48", "#685E48"),
		Dark:  dark("#1A1A1A", "#2F2F35", "#18181A", "#222225", "#E4DFD7", "#E4DFD7")},
	{Name: "GuiWater", Label: "Gui Water", Element: "癸水 · 润微", Polarity: PolarityYin, PlateBase: "gui_water", FocalX: 0.62, FocalY: 0.68,
		Light: light("#E8F4F8", "#D0DFE6", "#FFFFFF", "#F4F7F9", "#475164", "#475164"),
		Dark:  dark("#142334", "#3B4F5C", "#15191E", "#1E242C", "#93B5CF", "#93B5CF")},
	{Name: "WaterWood", Label: "Water–Wood", Element: "水生木 · 滋生", Polarity: PolarityCycle, PlateBase: "water_wood", FocalX: 0.75, FocalY: 0.45,
		Light: light("#E8F4F8", "#C6E3E1", "#FFFFFF", "#F2F7F7", "#126E82", "#126E82"),
		Dark:  dark("#0F1A20", "#223E36", "#141A1A", "#1C2524", "#A0D6B4", "#A0D6B4")},
	{Name: "WoodFire", Label: "Wood–Fire", Element: "木生火 · 敷荣", Polarity: PolarityCycle, PlateBase: "wood_fire", FocalX: 0.64, FocalY: 0.65,
		Light: light("#EEF7F2", "#F7CFBA", "#FFFFFF", "#FBF6EE", "#AB372F", "#AB372F").elements(lightSuccess, ui.Hex("#964D22"), lightDanger),
		Dark:  dark("#141E1B", "#481E1C", "#1B1817", "#25201E", "#F6AD8F", "#F6AD8F").elements(ui.Hex("#A0D6B4"), ui.Hex("#E2C17C"), darkDanger)},
	{Name: "FireEarth", Label: "Fire–Earth", Element: "火生土 · 温煦", Polarity: PolarityCycle, PlateBase: "fire_earth", FocalX: 0.52, FocalY: 0.68,
		Light: light("#E0E7EF", "#F2E6CE", "#FFFFFF", "#F9F5F0", "#964D22", "#964D22"),
		Dark:  dark("#131824", "#2E2014", "#1A1715", "#24201C", "#F7DA94", "#F7DA94")},
	{Name: "EarthMetal", Label: "Earth–Metal", Element: "土生金 · 润莹", Polarity: PolarityCycle, PlateBase: "earth_metal", FocalX: 0.70, FocalY: 0.72,
		Light: light("#F2F0E6", "#D9CBB8", "#FFFFFF", "#F7F6F3", "#503E2A", "#503E2A"),
		Dark:  dark("#0E100F", "#1F2623", "#171817", "#202221", "#F1F0ED", "#F1F0ED")},
	{Name: "MetalWater", Label: "Metal–Water", Element: "金生水 · 淬清", Polarity: PolarityCycle, PlateBase: "metal_water", FocalX: 0.68, FocalY: 0.62,
		Light: light("#E0E7EF", "#D0DFE6", "#FFFFFF", "#F3F5F7", "#15559A", "#15559A").elements(lightSuccess, ui.Hex("#685E48"), lightDanger),
		Dark:  dark("#0F1A20", "#142334", "#15181C", "#1D2229", "#A8C9E4", "#A8C9E4").elements(ui.Hex("#A4C2A8"), ui.Hex("#B5AA90"), darkDanger)},
}

// DefaultSpace is the Space of a window without a workspace folder.
var DefaultSpace = Spaces[0]

var legacySpaceAliases = map[string]string{
	"Wood": "JiaWood", "Fire": "BingFire", "Earth": "WuEarth", "Metal": "GengMetal", "Water": "RenWater",
}

// legacySpaceSlots permanently freezes the original automatic assignment
// order; adding Spaces must not change existing workspaces' identities.
var legacySpaceSlots = [8]string{"FiveElements", "MetalWater", "WoodFire", "Earth", "Metal", "Wood", "Water", "Fire"}

// SpaceNamed finds a canonical Space or resolves a read-only legacy alias.
func SpaceNamed(name string) (Space, bool) {
	for _, s := range Spaces {
		if s.Name == name {
			return s, true
		}
	}
	if canonical, ok := legacySpaceAliases[name]; ok {
		return SpaceNamed(canonical)
	}
	return Space{}, false
}

// SpaceFor gives a workspace root a stable Space, so each folder keeps its
// identity until the reader picks another.
func SpaceFor(root string) Space {
	if root == "" {
		return DefaultSpace
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(root))
	space, ok := SpaceNamed(legacySpaceSlots[int(h.Sum32()%uint32(len(legacySpaceSlots)))])
	if !ok {
		return DefaultSpace
	}
	return space
}

// ResolveSpace prefers a saved canonical name or alias over automatic root
// assignment, including for windows without a workspace folder.
func ResolveSpace(root, savedName string) Space {
	if space, ok := SpaceNamed(savedName); ok {
		return space
	}
	if root != "" {
		return SpaceFor(root)
	}
	return DefaultSpace
}

func (s Space) In(dark bool) Scheme {
	if dark {
		return s.Dark
	}
	return s.Light
}

func (s Space) Scheme() Scheme { return s.In(active.dark) }

// Paint fills e with the scenery. Over a window material the scenery is
// translucent so the desktop shows through it.
func (s Space) Paint(e ui.Element, translucent bool) ui.Element {
	sc := s.Scheme()
	top := sc.From.Mix(sc.To, 0.22)
	mid := sc.From.Mix(sc.To, 0.64)
	bot := sc.To
	if translucent {
		top, mid, bot = top.Alpha(sceneryTranslucent), mid.Alpha(sceneryTranslucent), bot.Alpha(sceneryTranslucent)
	}
	return e.LinearGradient(ui.LinearGradient{
		Angle: sceneryAngle,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: top, At: 0},
			{Color: mid, At: 0.56},
			{Color: bot, At: 1},
		},
	})
}

// Preview paints the compact scenery preview used by Space cards.
func (s Space) Preview(e ui.Element, dark bool) ui.Element {
	sc := s.In(dark)
	return e.LinearGradient(ui.LinearGradient{
		Angle: sceneryAngle,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: sc.From.Mix(sc.To, 0.22), At: 0},
			{Color: sc.From.Mix(sc.To, 0.64), At: 0.56},
			{Color: sc.To, At: 1},
		},
	})
}

// Swatch fills a small mark with the Space's colour at full strength.
func (s Space) Swatch(e ui.Element) ui.Element {
	sc := s.Scheme()
	return e.Gradient(sc.Mark.Mix(sc.Paper, 0.28), sc.Mark, sceneryAngle)
}

// Dot fills a palette dot with both the Space's scenery and its mark so all
// sixteen Wu Xing Spaces read distinctly side by side.
func (s Space) Dot(e ui.Element) ui.Element {
	sc := s.Scheme()
	return e.LinearGradient(ui.LinearGradient{
		Angle: 135,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: sc.To, At: 0},
			{Color: sc.Mark, At: 1},
		},
	})
}
