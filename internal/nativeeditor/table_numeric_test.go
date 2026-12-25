package nativeeditor

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const numericTableSource = "| 项目 | 金额 | 精度 | 状态 | 编号 |\n" +
	"| --- | ---: | --- | ---: | --- |\n" +
	"| 甲 | 111.00 | 1.2 | 第 111 号 | 1111 |\n" +
	"| 乙 | 888.00 | 1.23 | 第 888 号 | 8888 |\n" +
	"| 丙 | 待核 | — | 待核 | — |\n"

func numericTable(t *testing.T) (*Document, *ui.Tester, *readingTable) {
	t.Helper()
	d := New(numericTableSource)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 900, 400)
	tt.Frame()
	tt.Frame()
	return d, tt, firstTable(t, d)
}

func digitAdvances(t *testing.T, cell *Document) map[byte][]float32 {
	t.Helper()
	src := cell.Source()
	out := map[byte][]float32{}
	for i := 0; i < len(src); i++ {
		if src[i] < '0' || src[i] > '9' {
			continue
		}
		a, ok := cell.state.Rect(i)
		b, okNext := cell.state.Rect(i + 1)
		if !ok || !okNext {
			t.Fatalf("cell %q has no caret around byte %d", src, i)
		}
		out[src[i]] = append(out[src[i]], b.X-a.X)
	}
	return out
}

func uiFont(f editor.Font, features string) ui.Font {
	return ui.Font{Family: f.Family, Size: f.Size, Weight: f.Weight, Italic: f.Italic, Features: features}
}

func shapedDigitAdvance(t *testing.T, f editor.Font, features string, digit byte) float32 {
	t.Helper()
	glyphs := ui.Shape(string(digit), uiFont(f, features))
	if len(glyphs) != 1 {
		t.Fatalf("shaping %q with features %q gave %d glyphs, want 1", string(digit), features, len(glyphs))
	}
	return glyphs[0].Advance
}

func assertProportionalDigitsDiffer(t *testing.T, font editor.Font) {
	t.Helper()
	pairs := [][2]byte{{'1', '8'}, {'1', '9'}, {'1', '4'}, {'2', '9'}, {'0', '1'}}
	for _, scale := range []float32{1, 2, 4} {
		f := font
		f.Size = font.Size * scale
		for _, pair := range pairs {
			a := shapedDigitAdvance(t, f, "", pair[0])
			b := shapedDigitAdvance(t, f, "", pair[1])
			if math.Abs(float64(a-b)) > 0.01 {
				return
			}
		}
	}
	t.Errorf("digits keep the same advance without %s even at larger sizes", tabularFigures)
}

func assertAdvance(t *testing.T, where string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.01 {
		t.Errorf("%s advance = %v, want %v", where, got, want)
	}
}

func TestTableNumericColumnsUseTabularFigures(t *testing.T) {
	d, tt, table := numericTable(t)
	wantTabular := []bool{false, true, true, false, true}
	wantAlign := []editor.TextAlign{editor.AlignLeft, editor.AlignRight, editor.AlignLeft, editor.AlignRight, editor.AlignLeft}
	for r := range table.cells {
		for k, cell := range table.cells[r] {
			want := ""
			if r > 0 && wantTabular[k] {
				want = tabularFigures
			}
			if got := cell.state.Font.Features; got != want {
				t.Errorf("cell %d,%d %q features = %q, want %q", r, k, cell.Source(), got, want)
			}
			if got := cell.state.TextAlign(); got != wantAlign[k] {
				t.Errorf("cell %d,%d alignment = %v, want the author's %v", r, k, got, wantAlign[k])
			}
		}
	}
	assertProportionalDigitsDiffer(t, table.cells[1][3].state.Font)
	var cellDigits []float32
	for _, pos := range []cellPosition{{1, 1}, {2, 1}, {1, 2}, {2, 2}, {1, 4}, {2, 4}} {
		cell := table.cells[pos.row][pos.col]
		for digit, advances := range digitAdvances(t, cell) {
			want := shapedDigitAdvance(t, cell.state.Font, tabularFigures, digit)
			for _, got := range advances {
				cellDigits = append(cellDigits, got)
				assertAdvance(t, cell.Source()+" digit "+string(digit), got, want)
			}
		}
	}
	for i := range cellDigits {
		for j := 0; j < i; j++ {
			assertAdvance(t, "numeric digits across cells", cellDigits[i], cellDigits[j])
		}
	}
	var tabularDigits []float32
	for digit := byte('0'); digit <= '9'; digit++ {
		tabularDigits = append(tabularDigits, shapedDigitAdvance(t, table.cells[1][1].state.Font, tabularFigures, digit))
	}
	for i := range tabularDigits {
		for j := 0; j < i; j++ {
			assertAdvance(t, "tnum reference digits", tabularDigits[i], tabularDigits[j])
		}
	}
	width := func(cell *Document) float32 {
		a, _ := cell.state.Rect(0)
		b, _ := cell.state.Rect(len(cell.Source()))
		return b.X - a.X
	}
	if a, b := width(table.cells[1][1]), width(table.cells[2][1]); math.Abs(float64(a-b)) > 0.01 {
		t.Errorf("111.00 is %v wide and 888.00 %v, want equal", a, b)
	}
	for _, pos := range []cellPosition{{1, 3}, {2, 3}} {
		cell := table.cells[pos.row][pos.col]
		for digit, advances := range digitAdvances(t, cell) {
			want := shapedDigitAdvance(t, cell.state.Font, "", digit)
			for _, got := range advances {
				assertAdvance(t, cell.Source()+" digit "+string(digit), got, want)
			}
		}
	}
	if d.Source() != numericTableSource {
		t.Errorf("rendering changed the source to %q", d.Source())
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestTableTabularFiguresKeepCopyAndSource(t *testing.T) {
	d, tt, table := numericTable(t)
	fit := append([]float32(nil), table.widths...)
	if err := tt.Click("Table row 2 column 2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Command("selectAll")
	tt.Command("copy")
	if got := tt.Clipboard(); got != "111.00" {
		t.Errorf("a numeric cell copies %q, want 111.00", got)
	}
	table.selectColumns(1, 1)
	tt.Frame()
	tt.Command("copy")
	if got, want := tt.Clipboard(), "金额\n111.00\n888.00\n待核"; got != want {
		t.Errorf("a numeric column copies %q, want %q", got, want)
	}
	for k, w := range table.widths {
		if w != fit[k] {
			t.Errorf("column %d width = %v after selecting, want %v", k, w, fit[k])
		}
	}
	if d.Source() != numericTableSource {
		t.Errorf("copying changed the source to %q", d.Source())
	}
}

func inkExtent(img *image.RGBA, r ui.Rect) int {
	right := -1
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if c := img.RGBAAt(x, y); int(c.R)+int(c.G)+int(c.B) < 3*128 {
				right = max(right, x)
			}
		}
	}
	return right
}

func TestTableEditThatLeavesANumberColumnDropsTabularFigures(t *testing.T) {
	d, tt, table := numericTable(t)
	kept := table.cells[1][4]
	before := inkExtent(tt.Image(), table.cellEls[cellPosition{1, 4}].Bounds())
	if err := tt.Click("Table row 3 column 5"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Type("八八")
	tt.Frame()
	tt.Frame()
	want := strings.Replace(numericTableSource, "| 8888 |", "| 八八 |", 1)
	if d.Source() != want {
		t.Fatalf("editing a cell made %q, want %q", d.Source(), want)
	}
	if got := kept.state.Font.Features; got != "" {
		t.Errorf("1111 keeps features %q once its column holds text", got)
	}
	plainOne := shapedDigitAdvance(t, kept.state.Font, "", '1')
	for _, got := range digitAdvances(t, kept)['1'] {
		assertAdvance(t, "1111 digit 1", got, plainOne)
	}
	after := inkExtent(tt.Image(), table.cellEls[cellPosition{1, 4}].Bounds())
	shrink := 3 * (shapedDigitAdvance(t, kept.state.Font, tabularFigures, '1') - plainOne)
	if before < 0 || after < 0 {
		t.Fatalf("1111 painted no ink: before %d, after %d", before, after)
	}
	if got := float32(before - after); got < shrink-1.5 {
		t.Errorf("1111 painted %v DIPs narrower after leaving tabular figures, want at least %v", got, shrink)
	}
}
