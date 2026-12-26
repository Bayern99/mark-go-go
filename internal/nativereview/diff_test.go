package nativereview

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func fixtureHunks() []review.DiffHunk {
	return []review.DiffHunk{{
		ID: "hunk-1", Header: "@@ -4,3 +4,3 @@",
		Lines: []review.DiffLine{
			{Kind: review.DiffLineContext, Text: "context line", OldLine: 4, NewLine: 4},
			{Kind: review.DiffLineDelete, Text: "removed line", OldLine: 5},
			{Kind: review.DiffLineInsert, Text: "inserted line", NewLine: 5},
			{Kind: review.DiffLineContext, Text: "写作 trailing", OldLine: 6, NewLine: 6},
		},
	}, {
		ID: "hunk-2", Header: "@@ -20 +20 @@", Conflict: true, ConflictReason: "edited concurrently",
		Lines: []review.DiffLine{{Kind: review.DiffLineDelete, Text: "stale", OldLine: 20}},
	}}
}

func diffTokens() *portrait.Tokens {
	return portrait.Resolve(portrait.DefaultSpace, false)
}

func diffTester(t *testing.T, scale float32, decisions map[string]review.HunkDecision) *ui.Tester {
	t.Helper()
	hunks := fixtureHunks()
	tt := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Paper }),
			style.Padding(8),
		).Children(func() {
			drawDiff(hunks, decisions)
		})
	}, 640, 600)
	tt.SetScale(scale)
	tt.Frame()
	return tt
}

func find(t *testing.T, tt *ui.Tester, s string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("%q is not drawn; texts %q", s, tt.Texts())
	}
	return r
}

func pixel(img *image.RGBA, scale, x, y float32) [3]int {
	c := img.RGBAAt(int(x*scale), int(y*scale))
	return [3]int{int(c.R), int(c.G), int(c.B)}
}

func over(c style.Color) [3]int {
	o := c.Over(diffTokens().Colors.Paper)
	return [3]int{int(o.R), int(o.G), int(o.B)}
}

func close3(a, b [3]int) bool {
	for i := range a {
		if d := a[i] - b[i]; d > 3 || d < -3 {
			return false
		}
	}
	return true
}

func TestDiffLinesAreTintedWithPortraitInsertAndDeleteColors(t *testing.T) {
	tok := diffTokens()
	tt := diffTester(t, 1, nil)
	img := tt.Image()
	for _, tc := range []struct {
		text string
		want style.Color
	}{
		{"removed line", tok.Diff.Delete},
		{"inserted line", tok.Diff.Insert},
	} {
		r := find(t, tt, tc.text)
		if got, want := pixel(img, 1, r.X+r.W-4, r.Y+r.H/2), over(tc.want); !close3(got, want) {
			t.Errorf("%q row is painted %v, want %v", tc.text, got, want)
		}
	}
	ctx := find(t, tt, "context line")
	if got := pixel(img, 1, ctx.X+ctx.W-4, ctx.Y+ctx.H/2); got != [3]int{255, 255, 255} {
		t.Errorf("context row is painted %v, want paper", got)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestDiffLinesAreSetInMonoMetaLeading(t *testing.T) {
	tok := diffTokens()
	tt := diffTester(t, 1, nil)
	a := find(t, tt, "removed line")
	b := find(t, tt, "inserted line")
	want := tok.Diff.Lines.Leading + 2
	if got := b.Y - a.Y; got < want-0.5 || got > want+0.5 {
		t.Fatalf("diff lines are %v apart, want %v", got, want)
	}
	if tok.Diff.Lines.Family != portrait.FontMono {
		t.Fatalf("diff lines use %q", tok.Diff.Lines.Family)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestDiffShowsLineNumbersAndSigilsInTheirColumns(t *testing.T) {
	tt := diffTester(t, 1, nil)
	removed := find(t, tt, "removed line")
	inserted := find(t, tt, "inserted line")
	if removed.X != inserted.X {
		t.Fatalf("line text starts at %v and %v; columns must align", removed.X, inserted.X)
	}
	for _, s := range []string{"−", "+", "20"} {
		find(t, tt, s)
	}
	minus := find(t, tt, "−")
	if minus.X >= removed.X || minus.Y > removed.Y+removed.H || minus.Y+minus.H < removed.Y {
		t.Fatalf("sigil %v is not left of its line %v", minus, removed)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestDiffLinesDescribeTheirChangeAndLineNumbers(t *testing.T) {
	tt := diffTester(t, 1, nil)
	for _, tc := range []struct{ text, desc string }{
		{"context line", "Unchanged, lines 4→4"},
		{"removed line", "Removed, line 5"},
		{"inserted line", "Added, line 5"},
		{"写作 trailing", "Unchanged, lines 6→6"},
		{"stale", "Removed, line 20"},
	} {
		info, ok := tt.AccessNamed(tc.text)
		if !ok {
			t.Fatalf("%q is not in the access tree", tc.text)
		}
		if info.Description != tc.desc {
			t.Errorf("%q has description %q, want %q", tc.text, info.Description, tc.desc)
		}
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestBlankDiffChangesHaveAccessibleNames(t *testing.T) {
	for _, tc := range []struct{ name, before, after, want string }{
		{"insert", "A\nB\n", "A\n\nB\n", "Added, line 2"},
		{"delete", "A\n\nB\n", "A\nB\n", "Removed, line 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hunks := review.ComputeDiff(tc.before, tc.after)
			tt := ui.NewTester(func() {
				portrait.SetTheme(portrait.DefaultSpace, false)
				drawDiff(hunks, nil)
			}, 640, 600)
			tt.Frame()
			info, ok := tt.AccessNamed(tc.want)
			if !ok || info.Offscreen || info.Bounds.H <= 0 {
				t.Fatalf("blank change %q is missing from the visible access tree: %+v", tc.want, info)
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestDiffLineContentShrinksAndWrapsInsideThePanel(t *testing.T) {
	tok := diffTokens()
	line := strings.Repeat("wrapped diff text ", 30)
	hunks := []review.DiffHunk{{ID: "long", Header: "@@ -1 +1 @@", Lines: []review.DiffLine{{
		Kind: review.DiffLineInsert, Text: line, NewLine: 1,
	}}}}
	tt := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		drawDiff(hunks, nil)
	}, 320, 240)
	tt.Frame()
	content := find(t, tt, line)
	if content.X < 0 || content.X+content.W > 320 {
		t.Fatalf("wrapped diff content overflows the window: %v", content)
	}
	if content.H <= tok.Diff.Lines.Leading+2 {
		t.Fatalf("long diff content did not wrap: %v", content)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestDiffHunkBorderMarksConflicts(t *testing.T) {
	tok := diffTokens()
	tt := diffTester(t, 1, nil)
	img := tt.Image()
	clean := find(t, tt, "@@ -4,3 +4,3 @@")
	conflict := find(t, tt, "@@ -20 +20 @@")
	edge := func(r ui.Rect) [3]int {
		for x := r.X - 1; x > r.X-12; x-- {
			if p := pixel(img, 1, x, r.Y+r.H/2); p != [3]int{255, 255, 255} {
				return p
			}
		}
		return [3]int{255, 255, 255}
	}
	if got, want := edge(clean), over(tok.Colors.Line); !close3(got, want) {
		t.Errorf("clean hunk border %v, want line %v", got, want)
	}
	if got, want := edge(conflict), over(tok.Colors.Danger); !close3(got, want) {
		t.Errorf("conflict hunk border %v, want danger %v", got, want)
	}
	if info, ok := tt.AccessByRole(ui.RoleStatus, "Conflict: edited concurrently"); !ok || info.Bounds.Y > conflict.Y+conflict.H {
		t.Errorf("conflict status %+v (found %v) is not in the hunk header", info, ok)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestDiffHunkActionsSitInTheHeader(t *testing.T) {
	decisions := map[string]review.HunkDecision{}
	tt := diffTester(t, 1, decisions)
	header := find(t, tt, "@@ -4,3 +4,3 @@")
	accept, ok := tt.AccessNamed("Accept hunk")
	if !ok {
		t.Fatal("no Accept hunk button")
	}
	if accept.Bounds.Y > header.Y+header.H || accept.Bounds.Y+accept.Bounds.H < header.Y {
		t.Fatalf("Accept hunk %v is not beside the range %v", accept.Bounds, header)
	}
	group, ok := tt.AccessByRole(ui.RoleGroup, "Hunk actions")
	if !ok || accept.Bounds.X < group.Bounds.X || accept.Bounds.X+accept.Bounds.W > group.Bounds.X+group.Bounds.W {
		t.Fatalf("Accept hunk %v is not in the connected action group %+v (found %v)", accept.Bounds, group, ok)
	}
	reject, _ := tt.AccessNamed("Reject hunk")
	if gap := reject.Bounds.X - (accept.Bounds.X + accept.Bounds.W); gap < -0.001 || gap > 0.001 {
		t.Fatalf("Accept/Reject gap = %v, want a connected group", gap)
	}
	if err := tt.Click("Accept hunk"); err != nil {
		t.Fatal(err)
	}
	if decisions["hunk-1"] != review.HunkAccepted {
		t.Fatalf("decisions %v", decisions)
	}
	accept, _ = tt.AccessNamed("Accept hunk")
	if !accept.Checked {
		t.Fatalf("accepted action is not exposed as selected: %+v", accept)
	}
	uitest.AssertReactiveClean(t, tt)
}

const glyphScale = 4

func inkBox(img *image.RGBA, r ui.Rect) (image.Rectangle, int) {
	box, ink := image.Rectangle{}, 0
	for y := int(r.Y * glyphScale); y < int((r.Y+r.H)*glyphScale); y++ {
		for x := int(r.X * glyphScale); x < int((r.X+r.W)*glyphScale); x++ {
			c := img.RGBAAt(x, y)
			if int(c.R)+int(c.G)+int(c.B) < 3*160 {
				ink += 255*3 - int(c.R) - int(c.G) - int(c.B)
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box.Sub(box.Min), ink
}

func referenceGlyph(t *testing.T, family, glyph string) (image.Rectangle, int) {
	t.Helper()
	tok := diffTokens()
	tt := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Paper }),
			style.Padding(20),
		).Children(func() {
			ui.Text(glyph).Style(
				style.Font(family),
				style.FontSize(tok.Diff.Lines.Size),
				portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink }),
			)
		})
	}, 200, 120)
	tt.SetScale(glyphScale)
	tt.Frame()
	r := find(t, tt, glyph)
	uitest.AssertReactiveClean(t, tt)
	return inkBox(tt.Image(), ui.Rect{X: r.X - 2, Y: r.Y - 2, W: r.W + 4, H: r.H + 4})
}

func TestDiffSetsHanInTheStackHanFamily(t *testing.T) {
	tok := diffTokens()
	tt := diffTester(t, glyphScale, nil)
	line := find(t, tt, "写作 trailing")
	size := tok.Diff.Lines.Size
	got, gotInk := inkBox(tt.Image(), ui.Rect{X: line.X - 1, Y: line.Y, W: size + 1, H: line.H})
	han := strings.Split(portrait.FontHan, ", ")[0]
	want, wantInk := referenceGlyph(t, han, "写")
	system, _ := referenceGlyph(t, "sans-serif", "写")
	if want == system {
		t.Skipf("system fallback draws 写 like the stack's Han family %s; the test cannot tell them apart", han)
	}
	if !similar(got, want) || (!similar(want, system) && similar(got, system)) || gotInk < wantInk*8/10 || gotInk > wantInk*12/10 {
		t.Fatalf("写 in the diff has ink box %v (%d), want the stack's Han family %q %v (%d); system %v", got, gotInk, han, want, wantInk, system)
	}
	uitest.AssertReactiveClean(t, tt)
}

func similar(a, b image.Rectangle) bool {
	dx, dy := a.Dx()-b.Dx(), a.Dy()-b.Dy()
	return dx*dx <= 4 && dy*dy <= 4
}

func describes(t *testing.T, tt *ui.Tester, want string) bool {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if strings.Contains(info.Description, want) {
			return true
		}
	}
	return false
}

func TestDiffMarksWhitespaceChangesItsLinesCannotShow(t *testing.T) {
	for _, tc := range []struct{ name, before, after, glyph, described string }{
		{"trailing space", "alpha\nbeta \ngamma\n", "alpha\nbeta\ngamma\n", "·", "1 trailing space"},
		{"trailing tab", "alpha\nbeta\t\n", "alpha\nbeta\n", "→", "1 trailing tab"},
		{"crlf to lf", "alpha\r\nbeta\r\n", "alpha\nbeta\n", "␍", "CRLF line ending, the other side uses LF"},
		{"missing last newline", "alpha\nbeta\n", "alpha\nbeta", "no newline at end", "no newline at end of file"},
		{"changed body without eof newline", "old body\n", "new body", "no newline at end", "no newline at end of file"},
		{"appended line without eof newline", "old\n", "old\nnew", "no newline at end", "no newline at end of file"},
		{"leading space", "alpha\nbeta\n", "alpha\n beta\n", "·", "1 leading space"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hunks := review.ComputeDiff(tc.before, tc.after)
			tt := ui.NewTester(func() {
				portrait.SetTheme(portrait.DefaultSpace, false)
				ui.Column().Style(
					style.Width(style.Fill),
					style.Height(style.Fill),
					portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Paper }),
					style.Padding(8),
				).Children(func() {
					drawDiffSides(hunks, nil, diffSides{before: tc.before, after: tc.after})
				})
			}, 640, 600)
			tt.Frame()
			if !tt.HasText(tc.glyph) {
				t.Fatalf("the %s change shows no %q marker: %q", tc.name, tc.glyph, tt.Texts())
			}
			if !describes(t, tt, tc.described) {
				t.Fatalf("the %s change does not describe %q", tc.name, tc.described)
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestDiffLeavesUnchangedTextUnmarked(t *testing.T) {
	hunks := fixtureHunks()
	tt := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		drawDiff(hunks, nil)
	}, 640, 600)
	tt.Frame()
	for _, glyph := range []string{"·", "→", "␍", "no newline at end"} {
		if tt.HasText(glyph) {
			t.Fatalf("a diff with no whitespace change marks %q: %q", glyph, tt.Texts())
		}
	}
	uitest.AssertReactiveClean(t, tt)
}

func luminance(c [3]int) float64 {
	channel := func(v int) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c[0]) + 0.7152*channel(c[1]) + 0.0722*channel(c[2])
}

func contrast(a, b [3]int) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestDiffLineNumbersMeetWCAGAAInTheLightDiff(t *testing.T) {
	const scale = 3
	tok := diffTokens()
	hunks := fixtureHunks()
	tt := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Paper }),
			style.Padding(8),
		).Children(func() {
			drawDiff(hunks, nil)
		})
	}, 640, 600)
	tt.SetScale(scale)
	tt.Frame()

	numbers := find(t, tt, "5")
	img := tt.Image()
	ink := [3]int{255, 255, 255}
	for y := int(numbers.Y * scale); y < int((numbers.Y+numbers.H)*scale); y++ {
		for x := int(numbers.X * scale); x < int((numbers.X+numbers.W)*scale); x++ {
			px := img.RGBAAt(x, y)
			got := [3]int{int(px.R), int(px.G), int(px.B)}
			if got[0]+got[1]+got[2] < ink[0]+ink[1]+ink[2] {
				ink = got
			}
		}
	}
	want := over(tok.Colors.Ink2)
	if !close3(ink, want) {
		t.Fatalf("a light diff line number is inked %v, want Ink2 %v", ink, want)
	}
	for _, ground := range [][3]int{over(tok.Colors.Paper), over(tok.Diff.Delete), over(tok.Diff.Insert)} {
		if ratio := contrast(want, ground); ratio < 4.5 {
			t.Errorf("line-number contrast on %v is %.2f, want >= 4.5", ground, ratio)
		}
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestDiffRendersInDarkModeAndNonDefaultSpace(t *testing.T) {
	jia, ok := portrait.SpaceNamed("JiaWood")
	if !ok {
		t.Fatal("missing JiaWood space")
	}
	spaceSig := ui.NewSignal(portrait.DefaultSpace)
	darkSig := ui.NewSignal(false)
	hunks := fixtureHunks()
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Effect(func() {
			c.SetTheme(portrait.Resolve(spaceSig.Get(), darkSig.Get()).Theme)
		})
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Paper }),
			style.Padding(8),
		).Children(func() {
			drawDiff(hunks, nil)
		})
	}, 640, 600)
	tt.Frame()
	lightInsert := find(t, tt, "inserted line")
	lightPx := pixel(tt.Image(), 1, lightInsert.X+lightInsert.W-4, lightInsert.Y+lightInsert.H/2)

	spaceSig.Set(jia)
	darkSig.Set(true)
	tt.Frame()
	tok := portrait.Resolve(jia, true)
	img := tt.Image()
	bg := pixel(img, 1, 2, 2)
	wantPaper := [3]int{int(tok.Colors.Paper.R), int(tok.Colors.Paper.G), int(tok.Colors.Paper.B)}
	if !close3(bg, wantPaper) {
		t.Fatalf("dark JiaWood background = %v, want %v", bg, wantPaper)
	}
	insertBox := find(t, tt, "inserted line")
	deleteBox := find(t, tt, "removed line")
	insertPx := pixel(img, 1, insertBox.X+insertBox.W-4, insertBox.Y+insertBox.H/2)
	deletePx := pixel(img, 1, deleteBox.X+deleteBox.W-4, deleteBox.Y+deleteBox.H/2)
	wantInsertC := tok.Diff.Insert.Over(tok.Colors.Paper)
	wantDeleteC := tok.Diff.Delete.Over(tok.Colors.Paper)
	wantInsert := [3]int{int(wantInsertC.R), int(wantInsertC.G), int(wantInsertC.B)}
	wantDelete := [3]int{int(wantDeleteC.R), int(wantDeleteC.G), int(wantDeleteC.B)}
	if !close3(insertPx, wantInsert) {
		t.Fatalf("dark JiaWood insert tint = %v, want %v (light was %v)", insertPx, wantInsert, lightPx)
	}
	if !close3(deletePx, wantDelete) {
		t.Fatalf("dark JiaWood delete tint = %v, want %v", deletePx, wantDelete)
	}
	if close3(insertPx, lightPx) {
		t.Fatalf("dark JiaWood insert tint %v matched light default %v", insertPx, lightPx)
	}
	uitest.AssertReactiveClean(t, tt)
}
