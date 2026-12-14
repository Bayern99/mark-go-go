package nativeui_test

import (
	"image"
	"math"
	"slices"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestRecentWorkspaceSwatchUsesTheSavedSpace(t *testing.T) {
	books := "/Users/ada/Books"
	atlas := "/Users/ada/Atlas"
	if portrait.SpaceFor(books).Name != "FiveElements" || portrait.ResolveSpace(books, "Water").Name != "RenWater" {
		t.Fatalf("Books fixture: hash %s, Water alias %s", portrait.SpaceFor(books).Name, portrait.ResolveSpace(books, "Water").Name)
	}
	if portrait.SpaceFor(atlas).Name != "JiaWood" {
		t.Fatalf("Atlas fixture hashes to %s, want JiaWood", portrait.SpaceFor(atlas).Name)
	}

	model := nativeui.Model{
		Recents: []workspace.RecentWorkspace{{Name: "Books", Root: books}, {Name: "Atlas", Root: atlas}},
		Spaces:  map[string]string{books: "Water", atlas: "DingFire"},
	}
	state := nativeui.NewShellState(model)
	shell := nativeui.NewShell()
	app := ui.NewTester(func() {
		shell.Mount(state, nativeui.Actions{}, nativeui.Slots{})
	}, 1280, 820)
	app.Frame()

	booksSaved := recentSwatchColor(t, app, "Books")
	atlasSaved := recentSwatchColor(t, app, "Atlas")
	assertSwatch(t, "Books saved Water", booksSaved, portrait.ResolveSpace(books, "Water"), portrait.SpaceFor(books))
	assertSwatch(t, "Atlas saved DingFire", atlasSaved, portrait.ResolveSpace(atlas, "DingFire"), portrait.SpaceFor(atlas))

	model.Spaces = map[string]string{}
	state.Apply(model)
	app.Frame()
	booksDefault := recentSwatchColor(t, app, "Books")
	atlasDefault := recentSwatchColor(t, app, "Atlas")
	assertSwatch(t, "Books hash default", booksDefault, portrait.SpaceFor(books), portrait.ResolveSpace(books, "Water"))
	assertSwatch(t, "Atlas hash default", atlasDefault, portrait.SpaceFor(atlas), portrait.ResolveSpace(atlas, "DingFire"))
	if colorDistance(booksSaved, booksDefault) < 12 || colorDistance(atlasSaved, atlasDefault) < 12 {
		t.Fatalf("clearing a saved space left the swatch unchanged: Books %v→%v Atlas %v→%v", booksSaved, booksDefault, atlasSaved, atlasDefault)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCommandBarSearchesSpacesByChinesePinyinAndPolarity(t *testing.T) {
	yang := spaceCommandTitles(portrait.PolarityYang)
	if len(yang) != 5 {
		t.Fatalf("yang command titles = %v, want 5", yang)
	}
	for _, tc := range []struct {
		query, submit string
		hits          []string
	}{
		{query: "清莹", submit: "XinMetal", hits: []string{spaceCommandTitle("XinMetal")}},
		{query: "zhaorong", submit: "DingFire", hits: []string{spaceCommandTitle("DingFire")}},
		{query: "淬清", submit: "MetalWater", hits: []string{spaceCommandTitle("MetalWater")}},
		{query: "香水玫瑰黄", submit: "FireEarth", hits: []string{spaceCommandTitle("FireEarth")}},
		{query: "阳", submit: "JiaWood", hits: yang},
	} {
		t.Run(tc.query, func(t *testing.T) {
			shell := nativeui.NewShell()
			var chosen []string
			app := ui.NewTester(func() {
				shell.MountModel(nativeui.Model{}, nativeui.Actions{SetSpace: func(name string) { chosen = append(chosen, name) }}, nativeui.Slots{})
			}, 1280, 820)
			app.Key(ui.Cmd, ui.KeyK)
			app.Type(tc.query)
			app.Frame()
			var options []string
			for _, info := range app.AccessAll() {
				if info.Role == ui.RoleListItem {
					options = append(options, info.Name)
				}
			}
			if !slices.Equal(options, tc.hits) {
				t.Fatalf("command results = %v, want %v", options, tc.hits)
			}
			if !mustAccess(t, app, ui.RoleListItem, tc.hits[0]).Selected {
				t.Fatalf("first match %q was not selected", tc.hits[0])
			}
			app.Key(0, ui.KeyEnter)
			app.Frame()
			if !slices.Equal(chosen, []string{tc.submit}) || commandBarOpen(app) {
				t.Fatalf("Enter stored %v, bar open = %v, want %s and closed", chosen, commandBarOpen(app), tc.submit)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestSettingsSearchReachesWuXingSpaceByChinesePinyinAndPolarity(t *testing.T) {
	yang := spaceCommandTitles(portrait.PolarityYang)
	allSpaces := make([]string, len(portrait.Spaces))
	for i, space := range portrait.Spaces {
		allSpaces[i] = "Space: " + space.Label
	}
	for _, tc := range []struct {
		query      string
		want       []string
		selectName string
		wantSpace  string
	}{
		{query: "清莹", want: []string{spaceCommandTitle("XinMetal")}, selectName: spaceCommandTitle("XinMetal"), wantSpace: "XinMetal"},
		{query: "zhaorong", want: []string{spaceCommandTitle("DingFire")}, selectName: spaceCommandTitle("DingFire"), wantSpace: "DingFire"},
		{query: "阳", want: yang, selectName: spaceCommandTitle("WuEarth"), wantSpace: "WuEarth"},
		{query: "莱阳梨黄", want: []string{spaceCommandTitle("JiEarth")}, selectName: spaceCommandTitle("JiEarth"), wantSpace: "JiEarth"},
		{query: "wu xing", want: allSpaces, selectName: spaceCommandTitle("JiaWood"), wantSpace: "JiaWood"},
		{query: "space", want: allSpaces, selectName: spaceCommandTitle("DingFire"), wantSpace: "DingFire"},
		{query: "spaces", want: allSpaces, selectName: spaceCommandTitle("RenWater"), wantSpace: "RenWater"},
		{query: "五行境", want: allSpaces, selectName: spaceCommandTitle("MetalWater"), wantSpace: "MetalWater"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			model := libraryModel()
			model.Spaces = map[string]string{}
			state := nativeui.NewShellState(model)
			shell := nativeui.NewShell()
			var chosen []string
			app := ui.NewTester(func() {
				shell.Mount(state, nativeui.Actions{
					SetSpace: func(name string) {
						chosen = append(chosen, name)
						model.Spaces[model.Workspace.Root] = name
						state.Apply(model)
					},
				}, nativeui.Slots{})
			}, 1280, 820)
			app.Frame()
			app.Key(ui.Cmd, ui.KeyComma)
			app.Frame()
			app.Key(0, ui.KeySlash)
			app.Frame()
			if !app.Focused("Search settings") {
				t.Fatal("/ did not focus Settings search")
			}
			app.Type(tc.query)
			app.Frame()
			if _, ok := app.AccessByRole(ui.RoleHeading, "Wu Xing Space"); !ok {
				t.Fatalf("settings search %q did not show Wu Xing Space: %v", tc.query, app.Texts())
			}
			if _, ok := app.AccessByRole(ui.RoleGroup, "Space for this workspace"); !ok {
				t.Fatalf("settings search %q did not show the Space row", tc.query)
			}
			if _, ok := app.AccessNamed("Open Appearance"); !ok {
				t.Fatal("settings search did not keep the Appearance page link")
			}
			if app.HasText("Reading text size in points.") || app.HasText("Keep the workspace navigation visible.") || app.HasText("Choose Light, Dark, or follow macOS automatically.") {
				t.Fatal("settings search left unrelated rows visible")
			}
			var cards []string
			for _, info := range app.AccessAll() {
				if info.Role == ui.RoleButton && len(info.Name) > 7 && info.Name[:7] == "Space: " {
					cards = append(cards, info.Name)
				}
			}
			if !slices.Equal(cards, tc.want) {
				t.Fatalf("settings search %q rendered cards %v, want %v", tc.query, cards, tc.want)
			}
			if err := app.Click(tc.selectName); err != nil {
				t.Fatalf("click filtered card %q: %v", tc.selectName, err)
			}
			app.Frame()
			if !slices.Equal(chosen, []string{tc.wantSpace}) {
				t.Fatalf("clicking filtered card %q stored %v, want [%s]", tc.selectName, chosen, tc.wantSpace)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func spaceCommandTitle(name string) string {
	space, ok := portrait.SpaceNamed(name)
	if !ok {
		return ""
	}
	return "Space: " + space.Label
}

func spaceCommandTitles(polarity portrait.SpacePolarity) []string {
	var titles []string
	for _, space := range portrait.Spaces {
		if space.Polarity == polarity {
			titles = append(titles, "Space: "+space.Label)
		}
	}
	return titles
}

func recentSwatchColor(t *testing.T, app *ui.Tester, name string) [3]int {
	t.Helper()
	b := mustAccess(t, app, ui.RoleButton, name).Bounds
	size := portrait.Shell.Swatch
	x0 := int(b.X + 10)
	y0 := int(b.Y + (b.H-size)/2)
	return meanColor(app.Image(), x0+3, y0+3, int(size)-6)
}

func meanColor(img *image.RGBA, x0, y0, size int) [3]int {
	var r, g, b, n int
	for y := y0; y < y0+size; y++ {
		for x := x0; x < x0+size; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			r += int(cr >> 8)
			g += int(cg >> 8)
			b += int(cb >> 8)
			n++
		}
	}
	if n == 0 {
		return [3]int{}
	}
	return [3]int{r / n, g / n, b / n}
}

func swatchMidpoint(space portrait.Space) [3]int {
	mid := space.Light.Mark.Mix(space.Light.Paper, 0.14)
	return [3]int{int(mid.R), int(mid.G), int(mid.B)}
}

func colorDistance(a, b [3]int) float64 {
	dr := float64(a[0] - b[0])
	dg := float64(a[1] - b[1])
	db := float64(a[2] - b[2])
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func assertSwatch(t *testing.T, label string, got [3]int, want, avoid portrait.Space) {
	t.Helper()
	wantMid, avoidMid := swatchMidpoint(want), swatchMidpoint(avoid)
	dw, da := colorDistance(got, wantMid), colorDistance(got, avoidMid)
	if dw >= da || dw > 40 {
		t.Fatalf("%s swatch %v is %.1f from %s %v and %.1f from %s %v", label, got, dw, want.Name, wantMid, da, avoid.Name, avoidMid)
	}
}
