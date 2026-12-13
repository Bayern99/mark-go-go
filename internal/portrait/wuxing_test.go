package portrait_test

import (
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func appearanceName(dark bool) string {
	if dark {
		return "Dark"
	}
	return "Light"
}

func eachLook(t *testing.T, check func(t *testing.T, space portrait.Space, dark bool)) {
	t.Helper()
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			portrait.Use(space, dark)
			t.Run(space.Name+"/"+appearanceName(dark), func(t *testing.T) { check(t, space, dark) })
		}
	}
}

type lockedScheme struct {
	from, to, paper, code, accent, mark, success, warn, danger string
}

func TestSpacesMatchTheirLockedValues(t *testing.T) {
	lightSuccess, lightWarn, lightDanger := "#1A6840", "#815F25", "#AB372F"
	darkSuccess, darkWarn, darkDanger := "#A4C2A8", "#D8C37C", "#F6AD8F"
	want := []struct {
		name, label, element, plate string
		polarity                    portrait.SpacePolarity
		focalX, focalY              float32
		light, dark                 lockedScheme
	}{
		{name: "FiveElements", label: "Five Elements", element: "太和 · 五行全备", polarity: portrait.PolarityHarmony, plate: "five_elements", focalX: 0.58, focalY: 0.62,
			light: lockedScheme{"#F2E6CE", "#C6E3E1", "#FFFFFF", "#FBF7EE", "#2E5D8C", "#AB372F", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#0E100F", "#1A3A5F", "#1A1A1A", "#25211C", "#B0D8E8", "#F6AD8F", darkSuccess, darkWarn, darkDanger}},
		{name: "JiaWood", label: "Jia Wood", element: "甲木 · 植立", polarity: portrait.PolarityYang, plate: "jia_wood", focalX: 0.75, focalY: 0.45,
			light: lockedScheme{"#E8F4F0", "#C6E3E1", "#FFFFFF", "#F3F7F5", "#223E36", "#223E36", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#15231B", "#223E36", "#151B18", "#1D2622", "#83CBAC", "#83CBAC", darkSuccess, darkWarn, darkDanger}},
		{name: "BingFire", label: "Bing Fire", element: "丙火 · 朗照", polarity: portrait.PolarityYang, plate: "bing_fire", focalX: 0.65, focalY: 0.55,
			light: lockedScheme{"#F2E6CE", "#F7CFBA", "#FFFFFF", "#FBF6F1", "#9E2F2F", "#9E2F2F", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#1D1B1C", "#4B2E2B", "#1B1717", "#251F1E", "#F0ADA0", "#F0ADA0", darkSuccess, darkWarn, darkDanger}},
		{name: "WuEarth", label: "Wu Earth", element: "戊土 · 固重", polarity: portrait.PolarityYang, plate: "wu_earth", focalX: 0.58, focalY: 0.68,
			light: lockedScheme{"#F9E9CD", "#E2C17C", "#FFFFFF", "#FAF6EE", "#66462A", "#66462A", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#1A1A1A", "#503E2A", "#1A1816", "#24201C", "#E2C17C", "#E2C17C", darkSuccess, darkWarn, darkDanger}},
		{name: "GengMetal", label: "Geng Metal", element: "庚金 · 刚断", polarity: portrait.PolarityYang, plate: "geng_metal", focalX: 0.75, focalY: 0.50,
			light: lockedScheme{"#F2F3F4", "#D0E7F9", "#FFFFFF", "#F4F6F8", "#3B4F5C", "#3B4F5C", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#0E100F", "#2B333E", "#16181A", "#1F2226", "#D0E7F9", "#D0E7F9", darkSuccess, darkWarn, darkDanger}},
		{name: "RenWater", label: "Ren Water", element: "壬水 · 通流", polarity: portrait.PolarityYang, plate: "ren_water", focalX: 0.55, focalY: 0.72,
			light: lockedScheme{"#E0E7EF", "#C7D2D4", "#FFFFFF", "#F3F6F9", "#1D3F5A", "#1D3F5A", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#0F1423", "#1C2938", "#14181E", "#1C222B", "#8ABCD1", "#8ABCD1", darkSuccess, darkWarn, darkDanger}},
		{name: "YiWood", label: "Yi Wood", element: "乙木 · 舒蔓", polarity: portrait.PolarityYin, plate: "yi_wood", focalX: 0.72, focalY: 0.40,
			light: lockedScheme{"#EEF7F2", "#DFECD5", "#FFFFFF", "#F4F8F4", "#2E5D4A", "#2E5D4A", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#141E1B", "#134857", "#151B1A", "#1D2625", "#B9DEC9", "#B9DEC9", darkSuccess, darkWarn, darkDanger}},
		{name: "DingFire", label: "Ding Fire", element: "丁火 · 昭融", polarity: portrait.PolarityYin, plate: "ding_fire", focalX: 0.68, focalY: 0.55,
			light: lockedScheme{"#F1F0ED", "#D9C6B3", "#FFFFFF", "#F9F6F2", "#873D24", "#873D24", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#0E100F", "#481E1C", "#1A1615", "#241E1C", "#E8B49A", "#E8B49A", darkSuccess, darkWarn, darkDanger}},
		{name: "JiEarth", label: "Ji Earth", element: "己土 · 润蓄", polarity: portrait.PolarityYin, plate: "ji_earth", focalX: 0.58, focalY: 0.70,
			light: lockedScheme{"#F1F0ED", "#F2E6CE", "#FFFFFF", "#F8F6F1", "#815F25", "#815F25", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#1F2623", "#424B50", "#181A1A", "#212525", "#D6C9B8", "#D6C9B8", darkSuccess, darkWarn, darkDanger}},
		{name: "XinMetal", label: "Xin Metal", element: "辛金 · 清莹", polarity: portrait.PolarityYin, plate: "xin_metal", focalX: 0.72, focalY: 0.45,
			light: lockedScheme{"#F8F4ED", "#E4DFD7", "#FFFFFF", "#F7F6F4", "#685E48", "#685E48", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#1A1A1A", "#2F2F35", "#18181A", "#222225", "#E4DFD7", "#E4DFD7", darkSuccess, darkWarn, darkDanger}},
		{name: "GuiWater", label: "Gui Water", element: "癸水 · 润微", polarity: portrait.PolarityYin, plate: "gui_water", focalX: 0.62, focalY: 0.68,
			light: lockedScheme{"#E8F4F8", "#D0DFE6", "#FFFFFF", "#F4F7F9", "#475164", "#475164", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#142334", "#3B4F5C", "#15191E", "#1E242C", "#93B5CF", "#93B5CF", darkSuccess, darkWarn, darkDanger}},
		{name: "WaterWood", label: "Water–Wood", element: "水生木 · 滋生", polarity: portrait.PolarityCycle, plate: "water_wood", focalX: 0.75, focalY: 0.45,
			light: lockedScheme{"#E8F4F8", "#C6E3E1", "#FFFFFF", "#F2F7F7", "#126E82", "#126E82", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#0F1A20", "#223E36", "#141A1A", "#1C2524", "#A0D6B4", "#A0D6B4", darkSuccess, darkWarn, darkDanger}},
		{name: "WoodFire", label: "Wood–Fire", element: "木生火 · 敷荣", polarity: portrait.PolarityCycle, plate: "wood_fire", focalX: 0.64, focalY: 0.65,
			light: lockedScheme{"#EEF7F2", "#F7CFBA", "#FFFFFF", "#FBF6EE", "#AB372F", "#AB372F", lightSuccess, "#964D22", lightDanger},
			dark:  lockedScheme{"#141E1B", "#481E1C", "#1B1817", "#25201E", "#F6AD8F", "#F6AD8F", "#A0D6B4", "#E2C17C", darkDanger}},
		{name: "FireEarth", label: "Fire–Earth", element: "火生土 · 温煦", polarity: portrait.PolarityCycle, plate: "fire_earth", focalX: 0.52, focalY: 0.68,
			light: lockedScheme{"#E0E7EF", "#F2E6CE", "#FFFFFF", "#F9F5F0", "#964D22", "#964D22", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#2B333E", "#503E2A", "#211D19", "#2C2620", "#F7DA94", "#F7DA94", darkSuccess, darkWarn, darkDanger}},
		{name: "EarthMetal", label: "Earth–Metal", element: "土生金 · 润莹", polarity: portrait.PolarityCycle, plate: "earth_metal", focalX: 0.70, focalY: 0.72,
			light: lockedScheme{"#F2F0E6", "#D9CBB8", "#FFFFFF", "#F7F6F3", "#503E2A", "#503E2A", lightSuccess, lightWarn, lightDanger},
			dark:  lockedScheme{"#0E100F", "#1F2623", "#171817", "#202221", "#F1F0ED", "#F1F0ED", darkSuccess, darkWarn, darkDanger}},
		{name: "MetalWater", label: "Metal–Water", element: "金生水 · 淬清", polarity: portrait.PolarityCycle, plate: "metal_water", focalX: 0.68, focalY: 0.62,
			light: lockedScheme{"#E0E7EF", "#D0DFE6", "#FFFFFF", "#F3F5F7", "#15559A", "#15559A", lightSuccess, "#685E48", lightDanger},
			dark:  lockedScheme{"#0F1A20", "#142334", "#15181C", "#1D2229", "#A8C9E4", "#A8C9E4", darkSuccess, "#B5AA90", darkDanger}},
	}
	if len(portrait.Spaces) != len(want) {
		t.Fatalf("%d Spaces, want the closed set of %d", len(portrait.Spaces), len(want))
	}
	scheme := func(l lockedScheme) portrait.Scheme {
		return portrait.Scheme{
			From: ui.Hex(l.from), To: ui.Hex(l.to), Paper: ui.Hex(l.paper), Code: ui.Hex(l.code),
			Accent: ui.Hex(l.accent), Mark: ui.Hex(l.mark),
			Success: ui.Hex(l.success), Warn: ui.Hex(l.warn), Danger: ui.Hex(l.danger),
		}
	}
	for i, w := range want {
		got := portrait.Spaces[i]
		if got.Name != w.name || got.Label != w.label || got.Element != w.element {
			t.Errorf("Spaces[%d] = %q (%q / %q), want %q (%q / %q)", i, got.Name, got.Label, got.Element, w.name, w.label, w.element)
		}
		if got.Polarity != w.polarity || got.PlateBase != w.plate || got.FocalX != w.focalX || got.FocalY != w.focalY {
			t.Errorf("%s metadata = %q, %q, (%v, %v), want %q, %q, (%v, %v)", w.name, got.Polarity, got.PlateBase, got.FocalX, got.FocalY, w.polarity, w.plate, w.focalX, w.focalY)
		}
		if l := scheme(w.light); got.Light != l {
			t.Errorf("%s light = %+v, want %+v", w.name, got.Light, l)
		}
		if d := scheme(w.dark); got.Dark != d {
			t.Errorf("%s dark = %+v, want %+v", w.name, got.Dark, d)
		}
	}
	if portrait.DefaultSpace.Name != "FiveElements" {
		t.Errorf("DefaultSpace = %s, want FiveElements", portrait.DefaultSpace.Name)
	}
}

func TestSpaceColoursExcludeRetiredCounterElementHues(t *testing.T) {
	ownColours := func(scheme portrait.Scheme) []struct {
		name  string
		color ui.Color
	} {
		return []struct {
			name  string
			color ui.Color
		}{
			{"From", scheme.From}, {"To", scheme.To}, {"Accent", scheme.Accent},
			{"Mark", scheme.Mark}, {"Paper", scheme.Paper}, {"Code", scheme.Code},
		}
	}
	for _, name := range []string{"RenWater", "GuiWater", "WaterWood", "MetalWater"} {
		space, ok := portrait.SpaceNamed(name)
		if !ok {
			t.Fatalf("missing water Space %q", name)
		}
		for _, dark := range []bool{false, true} {
			for _, field := range ownColours(space.In(dark)) {
				r, g, b := float64(field.color.R)/255, float64(field.color.G)/255, float64(field.color.B)/255
				maximum, minimum := max(r, max(g, b)), min(r, min(g, b))
				saturation := 0.0
				if maximum != 0 {
					saturation = (maximum - minimum) / maximum
				}
				hue := tokenHue(field.color)
				if saturation > 0.12 && hue >= 250 && hue <= 330 {
					t.Errorf("%s %s %s = %v has forbidden water purple hue %.1f at saturation %.3f", name, appearanceName(dark), field.name, field.color, hue, saturation)
				}
				for _, retired := range []string{"#EDE3E7", "#D8BFD8", "#2E317C", "#302F4B", "#B8A5D2", "#22202E", "#CCCCD6", "#F2E7E5"} {
					if field.color == ui.Hex(retired) {
						t.Errorf("%s %s %s retains retired purple %s", name, appearanceName(dark), field.name, retired)
					}
				}
			}
		}
	}
	for _, rule := range []struct {
		names     []string
		lightOnly bool
		retired   string
	}{
		{names: []string{"WuEarth", "EarthMetal"}, retired: "#482522"},
		{names: []string{"BingFire", "DingFire"}, lightOnly: true, retired: "#F6DCCE"},
		{names: []string{"JiEarth"}, retired: "#C9E079"},
	} {
		for _, name := range rule.names {
			space, _ := portrait.SpaceNamed(name)
			for _, dark := range []bool{false, true} {
				if dark && rule.lightOnly {
					continue
				}
				for _, field := range ownColours(space.In(dark)) {
					if field.color == ui.Hex(rule.retired) {
						t.Errorf("%s %s %s retains retired colour %s", name, appearanceName(dark), field.name, rule.retired)
					}
				}
			}
		}
	}
}

func TestSharedInksFollowTheAppearance(t *testing.T) {
	eachLook(t, func(t *testing.T, space portrait.Space, dark bool) {
		c := portrait.Colors
		ink, ink2, ink3, on := "#1D1B1C", "#48484D", "#6E6E73", "#FFFFFF"
		if dark {
			ink, ink2, ink3, on = "#F2F3F4", "#CDD1D3", "#959DA2", "#0E100F"
		}
		for _, tc := range []struct {
			name      string
			got, want ui.Color
		}{
			{"Ink", c.Ink, ui.Hex(ink)}, {"Ink2", c.Ink2, ui.Hex(ink2)}, {"Ink3", c.Ink3, ui.Hex(ink3)}, {"OnAccent", c.OnAccent, ui.Hex(on)},
			{"Paper", c.Paper, space.In(dark).Paper}, {"Code", c.Code, space.In(dark).Code},
			{"Accent", c.Accent, space.In(dark).Accent}, {"Note", c.Note, space.In(dark).Accent},
			{"Success", c.Success, space.In(dark).Success}, {"Warn", c.Warn, space.In(dark).Warn}, {"Danger", c.Danger, space.In(dark).Danger},
			{"Tones.Accent", portrait.Tones.Accent.Solid, space.In(dark).Accent},
			{"Focus", c.Focus, space.In(dark).Accent.Alpha(float32(c.Focus.A) / 255)},
		} {
			if !sameColor(tc.got, tc.want) {
				t.Errorf("%s = %+v, want %+v", tc.name, tc.got, tc.want)
			}
		}
		if th := portrait.Theme(); th.Dark != dark || th.Background != c.Paper || th.Accent != c.Accent {
			t.Errorf("Theme dark %v background %+v accent %+v, want the Space's", th.Dark, th.Background, th.Accent)
		}
		if got, d := portrait.ActiveSpace(); got.Name != space.Name || d != dark || portrait.IsDark() != dark {
			t.Errorf("ActiveSpace = %s/%v, want %s/%v", got.Name, d, space.Name, dark)
		}
	})
}

func TestEverySpaceMeetsWCAGAA(t *testing.T) {
	eachLook(t, func(t *testing.T, space portrait.Space, dark bool) {
		c := portrait.Colors
		paper, code := wcagColor(c.Paper), wcagColor(c.Code)
		for _, tc := range []struct {
			name   string
			fg, bg [4]float64
			want   float64
		}{
			{"Ink on Paper", wcagColor(c.Ink), paper, 7},
			{"Ink2 on Paper", wcagColor(c.Ink2), paper, 4.5},
			{"Ink3 on Paper", wcagColor(c.Ink3), paper, 4.5},
			{"Ink3 on Code", wcagColor(c.Ink3), code, 4.5},
			{"Accent on Paper", wcagColor(c.Accent), paper, 4.5},
			{"Accent on Code", wcagColor(c.Accent), code, 4.5},
			{"Accent on Fill", wcagColor(c.Accent), wcagOver(wcagColor(c.Fill), paper), 4.5},
			{"Ink on Table header", wcagColor(c.Ink), wcagOver(wcagColor(c.AccentSoft), paper), 4.5},
			{"Accent on Scenery", wcagColor(c.Accent), wcagColor(space.In(dark).From.Mix(space.In(dark).To, 0.64)), 4.5},
			{"Accent on Settings selected row", wcagColor(c.Accent), wcagOver(wcagColor(portrait.Materials.Raised.From), paper), 4.5},
			{"Accent on AccentSoft", wcagColor(c.Accent), wcagOver(wcagColor(c.AccentSoft), paper), 4.5},
			{"Ink on Selection", wcagColor(c.Ink), wcagOver(wcagColor(portrait.Theme().Selection), paper), 4.5},
			{"Ink on Diff insert", wcagColor(c.Ink), wcagOver(wcagColor(portrait.Diff.Insert), paper), 4.5},
			{"Ink on Diff delete", wcagColor(c.Ink), wcagOver(wcagColor(portrait.Diff.Delete), paper), 4.5},
			{"Ink on Raised", wcagColor(c.Ink), wcagOver(wcagColor(portrait.Materials.Raised.From), paper), 4.5},
			{"Ink on Pop", wcagColor(c.Ink), wcagOver(wcagColor(portrait.Materials.Pop.From), paper), 4.5},
			{"Ink2 on Glass overlay", wcagColor(c.Ink2), wcagOver(wcagColor(portrait.Materials.GlassOverlay.Tint), wcagColor(space.In(dark).To)), 4.5},
			{"LineStrong on Paper", wcagColor(c.LineStrong), paper, 1.2},
			{"Reader purple on Paper", wcagColor(portrait.Reader.Purple), paper, 4.5},
			{"Reader pink on Paper", wcagColor(portrait.Reader.Pink), paper, 4.5},
			{"Reader success on Paper", wcagColor(portrait.Reader.Success), paper, 4.5},
		} {
			assertWCAGContrast(t, tc.name, wcagContrast(tc.fg, tc.bg), tc.want)
		}
		accentHover, accentPress := portrait.Materials.AccentRaisedHover.From, portrait.Materials.AccentRaisedPress.From
		for name, solid := range map[string]ui.Color{"rest": c.Accent, "hover": accentHover, "press": accentPress} {
			assertWCAGContrast(t, "OnAccent on Accent "+name, wcagContrast(wcagColor(c.OnAccent), wcagColor(solid)), 4.5)
		}
	})
}

func TestElementColoursStayApartInEverySpace(t *testing.T) {
	eachLook(t, func(t *testing.T, _ portrait.Space, _ bool) {
		c := portrait.Colors
		for _, pair := range []struct {
			name string
			a, b ui.Color
		}{
			{"Success/Danger", c.Success, c.Danger},
			{"Success/Warn", c.Success, c.Warn},
		} {
			if d := tokenHueDistance(pair.a, pair.b); d < 30 {
				t.Errorf("%s hue distance %.1f, want at least 30", pair.name, d)
			}
		}
	})
}

func TestAppearanceResolvesAgainstTheSystem(t *testing.T) {
	for _, tc := range []struct {
		name         string
		systemDark   bool
		want         bool
		storedOrZero string
	}{
		{"system light", false, false, "System"},
		{"system dark", true, true, ""},
		{"forced light", true, false, "Light"},
		{"forced dark", false, true, "Dark"},
		{"unknown falls back to system", true, true, "Sepia"},
	} {
		if got := portrait.AppearanceNamed(tc.storedOrZero).IsDark(tc.systemDark); got != tc.want {
			t.Errorf("%s: dark = %v, want %v", tc.name, got, tc.want)
		}
	}
	if len(portrait.Appearances) != 3 {
		t.Errorf("Appearances = %v, want System, Light and Dark", portrait.Appearances)
	}
}

func TestUseSwapsTokensAndReturns(t *testing.T) {
	t.Cleanup(func() { portrait.Use(portrait.DefaultSpace, false) })
	light := portrait.Colors
	canonical, ok := portrait.SpaceNamed("BingFire")
	if !ok {
		t.Fatal("canonical BingFire is missing")
	}
	fire, ok := portrait.SpaceNamed("Fire")
	if !ok || fire != canonical {
		t.Fatalf("Fire alias = %+v, %v, want canonical BingFire", fire, ok)
	}
	portrait.Use(fire, true)
	if portrait.Colors.Accent != fire.Dark.Accent || portrait.Materials.Page.From != fire.Dark.Paper {
		t.Fatalf("Use(Fire, dark) left accent %+v and page %+v", portrait.Colors.Accent, portrait.Materials.Page.From)
	}
	portrait.Use(portrait.DefaultSpace, false)
	if portrait.Colors != light {
		t.Error("returning to Five Elements light did not restore its palette")
	}
}

func TestCalloutTonesStayDistinct(t *testing.T) {
	distance := func(a, b ui.Color) int {
		diff := func(x, y uint8) int {
			if x < y {
				return int(y - x)
			}
			return int(x - y)
		}
		return diff(a.R, b.R) + diff(a.G, b.G) + diff(a.B, b.B)
	}
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			portrait.Use(space, dark)
			note, important := portrait.Colors.Note, portrait.Colors.Important
			if d := distance(note, important); d < 48 {
				t.Errorf("%s %v: Note %v and Important %v differ by %d, too close to read apart", space.Name, dark, note, important, d)
			}
		}
	}
	portrait.Use(portrait.DefaultSpace, false)
}

func TestSpaceCardDescribesAndPaintsSameNameWithNewPigments(t *testing.T) {
	space, ok := portrait.SpaceNamed("JiaWood")
	if !ok {
		t.Fatal("missing Jia Wood fixture")
	}
	label := "Space: " + space.Label
	app := ui.NewTester(func(c *ui.Context) {
		portrait.SpaceCard(c, space, false, false)
	}, 230, 190)
	previous := app.Image().RGBAAt(86, 65)
	for _, change := range []struct {
		name    string
		recolor func(*portrait.Scheme)
		want    string
	}{
		{"from", func(s *portrait.Scheme) { s.From = ui.Hex("#F0ADA0") }, "桃红"},
		{"to", func(s *portrait.Scheme) { s.To = ui.Hex("#B0D8E8") }, "雪青"},
	} {
		t.Run(change.name, func(t *testing.T) {
			change.recolor(&space.Light)
			app.Frame()
			info, found := app.AccessByRole(ui.RoleButton, label)
			if !found || !strings.Contains(info.Description, space.Light.PigmentNames()) || !strings.Contains(info.Description, change.want) {
				t.Fatalf("card description = %q, want refreshed pigment %s", info.Description, change.want)
			}
			current := app.Image().RGBAAt(86, 65)
			if current == previous {
				t.Fatalf("card preview stayed at %v after changing its %s color", previous, change.name)
			}
			previous = current
		})
	}
}
