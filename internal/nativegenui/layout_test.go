package nativegenui_test

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativegenui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestPlainSourceTextJoinsTheReadingFlow(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Text("Figures stay in the reading flow")])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	base, ok := plain.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("plain text is missing")
	}
	view, text := shown(t, statementView(t, `root = Col([Source(["s"], [Text("Figures stay in the reading flow")])])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	if !strings.Contains(text, "Figures stay in the reading flow") {
		t.Fatalf("source text hidden:\n%s", text)
	}
	got, ok := view.Find("Figures stay in the reading flow")
	if !ok {
		t.Fatal("source text is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("plain source starts at %v, reading-flow text starts at %v", got.X, base.X)
	}
}

func TestQuoteSourceJoinsTheReadingFlow(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Quote("Quoted line", "Report")])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	base, ok := plain.Find("Quoted line")
	if !ok {
		t.Fatal("plain quote is missing")
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [Quote("Quoted line", "Report")])])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Quoted line")
	if !ok {
		t.Fatal("source quote is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("quote source starts at %v, plain quote starts at %v", got.X, base.X)
	}
}

func TestSingleTableSourceDoesNotAddASecondFrame(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Table(["Item", "Amount"], [["Cable", "6,000"], ["Install", "12,000"]])])`), 640, nil)
	base, ok := plain.Find("Cable")
	if !ok {
		t.Fatal("plain table is missing")
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [Table(["Item", "Amount"], [["Cable", "6,000"], ["Install", "12,000"]])])])`), 640, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Cable")
	if !ok {
		t.Fatal("source table is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("source table starts at %v, plain table starts at %v", got.X, base.X)
	}
}

func TestSingleSegmentedControlSourceDoesNotAddACard(t *testing.T) {
	stmt := `root = Col([Source(["s"], [SegmentedControl($unit, [{value:"pct",label:"Share"},{value:"sec",label:"Seconds"}])])])`
	plain, _ := shown(t, statementView(t, `$unit = "pct"`, `root = Col([SegmentedControl($unit, [{value:"pct",label:"Share"},{value:"sec",label:"Seconds"}])])`), 520, nil)
	base, ok := plain.Find("Share")
	if !ok {
		t.Fatal("plain segmented control is missing")
	}
	view, _ := shown(t, statementView(t, `$unit = "pct"`, stmt), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Share")
	if !ok {
		t.Fatal("source segmented control is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("segmented source starts at %v, plain control starts at %v", got.X, base.X)
	}
}

func TestGroupedComparisonSourceStaysFramed(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Grid([Card([Text("Left")]), Card([Text("Right")])], 2, 160, 2)])`), 520, nil)
	base, ok := plain.Find("Left")
	if !ok {
		t.Fatal("plain comparison is missing")
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [Grid([Card([Text("Left")]), Card([Text("Right")])], 2, 160, 2)])])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Left")
	if !ok {
		t.Fatal("grouped comparison is missing")
	}
	if got.X <= base.X+4 {
		t.Fatalf("grouped comparison starts at %v, plain grid starts at %v; comparison should keep the source card inset", got.X, base.X)
	}
}

func TestListItemsCanKeepATableInTheSource(t *testing.T) {
	stmt := `List([ListItem("Fees", null, null, [Table(["Item", "Amount"], [["Cable", "6,000"]])])])`
	plain, _ := shown(t, statementView(t, `root = Col([`+stmt+`])`), 640, nil)
	base, ok := plain.Find("Cable")
	if !ok {
		t.Fatal("plain list table is missing")
	}
	view, text := shown(t, statementView(t, `root = Col([Source(["s"], [`+stmt+`])])`), 640, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	if !strings.Contains(text, "Cable") {
		t.Fatalf("list table hidden:\n%s", text)
	}
	got, ok := view.Find("Cable")
	if !ok {
		t.Fatal("list table is missing")
	}
	if abs(int(got.X)-int(base.X)) > 1 {
		t.Fatalf("list table starts at %v, plain list table starts at %v; a single nested table should not add a source card", got.X, base.X)
	}
}

func TestListItemsReadItemsWhenGroupingComparisons(t *testing.T) {
	stmt := `List([ListItem("Compare", null, null, [Card([Text("Left card")]), Card([Text("Right card")])])])`
	plain, text := shown(t, statementView(t, `root = Col([`+stmt+`])`), 640, nil)
	base, ok := plain.Find("Left card")
	if !ok {
		t.Fatalf("plain list comparison is missing: %s", text)
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [`+stmt+`])])`), 640, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Left card")
	if !ok {
		t.Fatal("sourced list comparison is missing")
	}
	if got.X <= base.X+4 {
		t.Fatalf("list comparison starts at %v, plain list starts at %v; reading items should keep the comparison framed", got.X, base.X)
	}
}

func TestSingleFigureSourceDoesNotAddACard(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Svg([Rect(8, 8, 40, 20, "surface", "border", 1, 1, 4)], "0 0 80 40", "Beat grid")])`), 520, nil)
	base, ok := plain.Find("Beat grid")
	if !ok {
		if img, found := plain.AccessByRole(ui.RoleImage, "Beat grid"); found {
			base = ui.Rect{X: img.Bounds.X, Y: img.Bounds.Y, W: img.Bounds.W, H: img.Bounds.H}
			ok = true
		}
	}
	if !ok {
		t.Fatalf("plain svg is missing: %v", plain.Texts())
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [Svg([Rect(8, 8, 40, 20, "surface", "border", 1, 1, 4)], "0 0 80 40", "Beat grid")])])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, found := view.Find("Beat grid")
	if !found {
		if img, ok := view.AccessByRole(ui.RoleImage, "Beat grid"); ok {
			got = ui.Rect{X: img.Bounds.X, Y: img.Bounds.Y, W: img.Bounds.W, H: img.Bounds.H}
			found = true
		}
	}
	if !found {
		t.Fatalf("source svg is missing: %v", view.Texts())
	}
	if abs(int(got.X)-int(base.X)) > 2 {
		t.Fatalf("svg source starts at %v, plain svg starts at %v", got.X, base.X)
	}
}

func TestAmountColumnsStayRightAlignedWithoutRenamingHeaders(t *testing.T) {
	tt, text := shown(t, statementView(t, `root = Col([Table(["Item", "Amount"], [["Cable", "6,000 元"], ["Install", "12,000 元"]])])`), 640, nil)
	if strings.Contains(text, "Amount（") {
		t.Fatalf("header was rewritten:\n%s", text)
	}
	short, ok := tt.Find("6,000 元")
	if !ok {
		t.Fatal("missing short amount")
	}
	long, ok := tt.Find("12,000 元")
	if !ok {
		t.Fatal("missing long amount")
	}
	if abs(int(short.X+short.W)-int(long.X+long.W)) > 1 {
		t.Errorf("amount cells end at %v and %v", short.X+short.W, long.X+long.W)
	}
}

func TestPopoverTextAmountsStayRightAligned(t *testing.T) {
	tt, text := shown(t, statementView(t, `root = Col([Table(["Item", "Saved"], [["Cable", Popover(Text("1.89"), [Text("formula")])], ["Install", Popover(Text("13.70"), [Text("formula")])]])])`), 640, nil)
	if !strings.Contains(text, "Saved") || strings.Contains(text, "Saved（") {
		t.Fatalf("header changed or missing:\n%s", text)
	}
	short, ok := tt.Find("1.89")
	if !ok {
		t.Fatal("missing short popover amount")
	}
	long, ok := tt.Find("13.70")
	if !ok {
		t.Fatal("missing long popover amount")
	}
	if abs(int(short.X+short.W)-int(long.X+long.W)) > 2 {
		t.Errorf("popover amount cells end at %v and %v", short.X+short.W, long.X+long.W)
	}
	for _, el := range tt.AccessAll() {
		if strings.Contains(el.Description, "Sort by Saved") {
			t.Fatal("popover text column became sortable")
		}
	}
}

func TestMissingPlaceholdersKeepANumericColumnAligned(t *testing.T) {
	tt, _ := shown(t, statementView(t, `root = Col([Table(["Plan", "Total"], [["Jia", "9,000"], ["Yi", "待核"], ["Bing", "16,000"]])])`), 640, nil)
	short, ok := tt.Find("9,000")
	if !ok {
		t.Fatal("missing 9,000")
	}
	long, ok := tt.Find("16,000")
	if !ok {
		t.Fatal("missing 16,000")
	}
	if abs(int(short.X+short.W)-int(long.X+long.W)) > 1 {
		t.Errorf("numeric cells around 待核 end at %v and %v", short.X+short.W, long.X+long.W)
	}
	if short.X <= long.X {
		t.Errorf("待核 column is not right-aligned: 9,000 starts at %v, 16,000 starts at %v", short.X, long.X)
	}
}

func tableClipRight(t *testing.T, tt *ui.Tester, width float32, needle string) (ui.Rect, bool) {
	t.Helper()
	anchor, ok := tt.Find(needle)
	if !ok {
		t.Fatalf("missing %q: %v", needle, tt.Texts())
	}
	var table, scroll ui.Rect
	foundTable, foundScroll := false, false
	for _, el := range tt.AccessAll() {
		if el.Role == ui.RoleTable && el.Bounds.W > 0 && anchor.Y >= el.Bounds.Y-1 && anchor.Y <= el.Bounds.Y+el.Bounds.H+1 {
			table = el.Bounds
			foundTable = true
		}
		if el.Role == ui.RoleScroll && el.Bounds.W > 0 && el.Bounds.W < width-1 && anchor.Y >= el.Bounds.Y-1 && anchor.Y <= el.Bounds.Y+el.Bounds.H+1 {
			scroll = el.Bounds
			foundScroll = true
		}
	}
	clip := ui.Rect{X: 0, Y: anchor.Y, W: width, H: anchor.H}
	if foundTable {
		clip = table
	}
	if foundScroll {
		clip = scroll
	}
	if clip.X+clip.W > width {
		clip.W = max(0, width-clip.X)
	}
	return clip, foundScroll
}

func assertTextsInsideClip(t *testing.T, tt *ui.Tester, clip ui.Rect, needles ...string) {
	t.Helper()
	right := clip.X + clip.W
	for _, needle := range needles {
		box, ok := tt.Find(needle)
		if !ok {
			t.Fatalf("missing %q: %v", needle, tt.Texts())
		}
		if box.W <= 0 || box.X+box.W > right+1 {
			t.Fatalf("%q %+v exceeds clip right %v", needle, box, right)
		}
	}
}

func scrollbarTrackDelta(tt *ui.Tester, clip ui.Rect) int {
	bar := ui.ScrollbarStyle{}.Resolve(ui.LightTheme()).TrackWidth
	if bar <= 0 {
		bar = 14
	}
	track := ui.Rect{X: clip.X, Y: clip.Y + clip.H - bar, W: clip.W, H: bar}
	rest := tt.Image()
	tt.MoveTo(ui.Point{X: clip.X + clip.W/2, Y: clip.Y + clip.H/2})
	tt.Frame()
	hover := tt.Image()
	n := 0
	for y := max(0, int(track.Y)); y < min(rest.Rect.Dy(), int(track.Y+track.H)); y++ {
		for x := max(0, int(track.X)); x < min(rest.Rect.Dx(), int(track.X+track.W)); x++ {
			if rest.RGBAAt(x, y) != hover.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

func paperDist(c, paper color.RGBA) int {
	return abs(int(c.R)-int(paper.R)) + abs(int(c.G)-int(paper.G)) + abs(int(c.B)-int(paper.B))
}

func edgeFadeWash(img *image.RGBA, clip ui.Rect, left bool) int {
	paperRGBA := portrait.Resolve(portrait.DefaultSpace, false).Colors.Paper
	paper := color.RGBA{R: paperRGBA.R, G: paperRGBA.G, B: paperRGBA.B, A: 255}
	y0 := int(clip.Y + 4)
	y1 := int(clip.Y + clip.H - 18)
	edge0, edge1, innerX := int(clip.X+clip.W-24), int(clip.X+clip.W-2), int(clip.X+clip.W-36)
	if left {
		edge0, edge1, innerX = int(clip.X+2), int(clip.X+24), int(clip.X+36)
	}
	n := 0
	for y := max(0, y0); y < min(img.Rect.Dy(), y1); y++ {
		inner := img.RGBAAt(max(0, min(img.Rect.Dx()-1, innerX)), y)
		innerDist := paperDist(inner, paper)
		if innerDist < 24 {
			continue
		}
		for x := max(0, edge0); x < min(img.Rect.Dx(), edge1); x++ {
			if paperDist(img.RGBAAt(x, y), paper)+10 < innerDist {
				n++
			}
		}
	}
	return n
}

func assertScrollEdgeFades(t *testing.T, tt *ui.Tester, clip ui.Rect) {
	t.Helper()
	rest := tt.Image()
	rightRest, leftRest := edgeFadeWash(rest, clip, false), edgeFadeWash(rest, clip, true)
	if rightRest < 8 {
		t.Fatalf("overflow table showed no right-edge fade at rest: right=%d left=%d", rightRest, leftRest)
	}
	tt.Scroll(ui.Point{X: clip.X + clip.W/2, Y: clip.Y + clip.H/2}, 4000, 0)
	tt.Frame()
	tt.Frame()
	end := tt.Image()
	rightEnd, leftEnd := edgeFadeWash(end, clip, false), edgeFadeWash(end, clip, true)
	if rightEnd >= rightRest {
		t.Fatalf("right-edge fade did not clear after scrolling to the end: rest=%d end=%d", rightRest, rightEnd)
	}
	if leftEnd < 8 || leftEnd <= rightEnd {
		t.Fatalf("left-edge fade did not appear after scrolling to the end: left=%d right=%d", leftEnd, rightEnd)
	}
}

func TestNarrowTableKeepsLastColumnReachable(t *testing.T) {
	if err := portrait.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	tt, text := shown(t, statementView(t, `root = Col([Table(["对比项目", "甲方案施工合计不含设备", "乙方案施工合计不含设备", "丙方案施工合计不含设备"], [["调试", "已含相位校准", "待核", "另计"], ["安装", "5,000 元", "5,000 元", "4,000 元"]])])`), 360, nil)
	tt.Frame()
	if !strings.Contains(text, "已含相位校准") || !strings.Contains(text, "丙方案施工合计不含设备") {
		t.Fatalf("shown:\n%s", text)
	}
	header, ok := tt.Find("丙方案施工合计不含设备")
	if !ok {
		t.Fatal("missing last header")
	}
	if header.H < 28 {
		t.Fatalf("long last header stayed on one line: %+v", header)
	}
	clip, scrolled := tableClipRight(t, tt, 360, "已含相位校准")
	if scrolled {
		if delta := scrollbarTrackDelta(tt, clip); delta > 80 {
			t.Fatalf("overflow table hid its scrollbar at rest: track delta %d", delta)
		}
		assertScrollEdgeFades(t, tt, clip)
		return
	}
	assertTextsInsideClip(t, tt, clip, "丙方案施工合计不含设备", "已含相位校准", "4,000 元")
}

func TestReferenceNarrowTablesKeepLastColumnVisible(t *testing.T) {
	if err := portrait.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "reference", "A2-r2.genui.json"))
	if err != nil {
		t.Fatal(err)
	}
	view, err := nativegenui.Open(string(data))
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := shown(t, view, 560, nil)
	tt.Frame()
	clip, scrolled := tableClipRight(t, tt, 560, "9.6%")
	if scrolled {
		t.Fatalf("A2-r2 still overflows at 560: clip=%+v", clip)
	}
	assertTextsInsideClip(t, tt, clip, "9.6%", "40.1%", "27.6%")
}

func TestTableAllMissingColumnKeepsProseLayout(t *testing.T) {
	view := statementView(t, `root = Col([Table(["金额", "占位", "备注"], [["111", "—", "甲"], ["888", "待核", "乙"]])])`)
	tt, _ := shown(t, view, 720, nil)
	numA, okA := tt.Find("111")
	numB, okB := tt.Find("888")
	missing, okMissing := tt.Find("—")
	if !okA || !okB || !okMissing {
		t.Fatalf("table texts missing: 111=%v 888=%v —=%v", okA, okB, okMissing)
	}
	if numA.W-numB.W > 0.01 || numB.W-numA.W > 0.01 {
		t.Errorf("numeric column 111 width %v and 888 width %v differ, want tabular figures", numA.W, numB.W)
	}
	if missing.W < 4*numA.W {
		t.Errorf("all-missing column text rect width = %v, want a stretched prose cell (numeric text is %v wide)", missing.W, numA.W)
	}
}

func TestReferenceR2LeadAndQuoteStayUnframed(t *testing.T) {
	for _, name := range []string{"A1-r2", "A2-r2", "B1-r2", "B2-r2", "C1-r2", "C2-r2"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "reference", name+".genui.json"))
			if err != nil {
				t.Fatal(err)
			}
			view, err := nativegenui.Open(string(data))
			if err != nil {
				t.Fatal(err)
			}
			plain, _ := shown(t, view, 720, nil)
			framed, text := shown(t, view, 720, func(r *nativegenui.Reading) {
				r.Sources = func(n nativegenui.Node) { _ = n }
			})
			if text == "" {
				t.Fatal("reference view rendered nothing")
			}
			lead := r2Lead[name]
			a, ok := plain.Find(lead)
			if !ok {
				t.Fatalf("plain lead %q missing: %v", lead, plain.Texts())
			}
			b, ok := framed.Find(lead)
			if !ok {
				t.Fatalf("sourced lead %q missing: %v", lead, framed.Texts())
			}
			if abs(int(a.X)-int(b.X)) > 1 {
				t.Fatalf("%s lead starts at %v with sources and %v without; R2 lead should stay in the reading flow", name, b.X, a.X)
			}
		})
	}
}

var r2Lead = map[string]string{
	"A1-r2": "不可以。28.4% 只描述生成耗时，不能改写成用户阅读速度。",
	"A2-r2": "按降幅比较：文件路由与别名改善最大。整体下降 28.4%。点表中的改善数字可看公式和原值；改看节省秒数时最大项不变。",
	"B1-r2": "15,000 元内可确认符合的是甲。乙缺调试价，丙超出 1,000 元。把预算改到 17,000 元，丙转为符合，乙仍待核。",
	"B2-r2": "当前按 15,000 元：甲符合，丙超出 1,000 元，乙待核。切换到 17,000 元只改变丙。",
	"C1-r2": "基本型里双手只在第 1 格重合；左手间距是 3 格，跨循环回到第 1 格也是 3 格。把第二击提前到第 3 格，会新增第 3 格重合，间距变成 2+4。",
	"C2-r2": "按基本型，双手会同时落下的是第 1 格。",
}

func TestScratchNarrowTablesKeepLastColumnReachable(t *testing.T) {
	if err := portrait.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(os.Getenv("HOME"), ".cache", "readbench-381", "scratch")
	t.Run("A2-r1-381-02", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(root, "A2-r1-381-02", ".source.md.genui.json"))
		if err != nil {
			t.Skip(err)
		}
		view, err := nativegenui.Open(string(data))
		if err != nil {
			t.Fatal(err)
		}
		var reader nativegenui.Reading
		reader.Load(view)
		tt := ui.NewTester(reader.View, 560, 1400)
		t.Cleanup(func() { uitest.AssertReactiveClean(t, tt) })
		tt.Frame()
		tt.Frame()
		clip, _ := tableClipRight(t, tt, 560, "1.89 秒")
		assertTextsInsideClip(t, tt, clip, "减少耗时", "1.89 秒", "13.7 秒", "10.56 秒")
	})
	t.Run("C1-r1-381-05", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(root, "C1-r1-381-05", ".source.md.genui.json"))
		if err != nil {
			t.Skip(err)
		}
		view, err := nativegenui.Open(string(data))
		if err != nil {
			t.Fatal(err)
		}
		var reader nativegenui.Reading
		reader.Load(view)
		tt := ui.NewTester(reader.View, 560, 2400)
		t.Cleanup(func() { uitest.AssertReactiveClean(t, tt) })
		for range 4 {
			tt.Frame()
		}
		if tt.Image().Rect.Dy() < 2000 {
			t.Fatalf("C1-r1-381-05 needs a tall viewport, got %d", tt.Image().Rect.Dy())
		}
		clip, scrolled := tableClipRight(t, tt, 560, "跨循环间距")
		if !scrolled {
			t.Fatalf("C1-r1-381-05 should overflow at 560: clip=%+v", clip)
		}
		if delta := scrollbarTrackDelta(tt, clip); delta > 80 {
			t.Fatalf("overflow table hid its scrollbar at rest: track delta %d", delta)
		}
		assertScrollEdgeFades(t, tt, clip)
		assertTextsInsideClip(t, tt, clip, "跨循环间距", "4 格")
	})
}

func TestWideTableShowsHorizontalScrollHints(t *testing.T) {
	if err := portrait.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	tt, _ := shown(t, statementView(t, `root = Col([`+comparisonTable+`])`), 560, nil)
	tt.Frame()
	clip, scrolled := tableClipRight(t, tt, 560, "Memory at rest")
	if !scrolled {
		t.Fatalf("wide comparison table should overflow at 560: clip=%+v", clip)
	}
	if delta := scrollbarTrackDelta(tt, clip); delta > 80 {
		t.Fatalf("overflow table hid its scrollbar at rest: track delta %d", delta)
	}
	assertScrollEdgeFades(t, tt, clip)
}

func TestSingleFormSourceStaysFramed(t *testing.T) {
	plain, _ := shown(t, statementView(t, `root = Col([Form([Input("form", "Form field"), Button("Save")])])`), 520, nil)
	base, ok := plain.Find("Form field")
	if !ok {
		t.Fatal("plain form is missing")
	}
	view, _ := shown(t, statementView(t, `root = Col([Source(["s"], [Form([Input("form", "Form field"), Button("Save")])])])`), 520, func(r *nativegenui.Reading) {
		r.Sources = func(n nativegenui.Node) { _ = n }
	})
	got, ok := view.Find("Form field")
	if !ok {
		t.Fatal("source form is missing")
	}
	if got.X <= base.X+4 {
		t.Fatalf("form source starts at %v, plain form starts at %v; a form should keep the source card inset", got.X, base.X)
	}
}

func TestGeneratedScratchViewsKeepSourceRules(t *testing.T) {
	root := filepath.Join(os.Getenv("HOME"), ".cache", "readbench-381", "scratch")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Skip(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(root, entry.Name(), ".source.md.genui.json")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		t.Run(entry.Name(), func(t *testing.T) {
			view, err := nativegenui.Open(string(data))
			if err != nil {
				t.Fatal(err)
			}
			tt, text := shown(t, view, 720, func(r *nativegenui.Reading) {
				r.Sources = func(n nativegenui.Node) { _ = n }
			})
			if strings.TrimSpace(text) == "" {
				t.Fatal("generated view rendered nothing")
			}
			if strings.Contains(entry.Name(), "B1-r1") {
				if body, ok := tt.Find("结论：按现行 15,000 元施工预算上限，仅甲方案能确认符合预算；丙方案超支 1,000 元不符合；乙方案因调试费用另计且未列金额，无法确认。"); ok {
					plain, _ := shown(t, view, 720, nil)
					base, _ := plain.Find("结论：按现行 15,000 元施工预算上限，仅甲方案能确认符合预算；丙方案超支 1,000 元不符合；乙方案因调试费用另计且未列金额，无法确认。")
					if abs(int(body.X)-int(base.X)) > 1 {
						t.Fatalf("B1-r1 verdict starts at %v with sources and %v without", body.X, base.X)
					}
				}
			}
		})
	}
}
