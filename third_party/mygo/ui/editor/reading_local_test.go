package editor

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestOpticalPlacementKeepsMeasureAndWideBlock(t *testing.T) {
	st := &State{Buffer: NewBuffer("line 0\nline 1"), SoftWrap: true, LineNumbers: LineNumbersOff, NoFolding: true, NoScrollbars: true, ReadingColumn: ReadingColumn{OpticalFraction: .2, Width: 160, Left: 20, Right: 20}, Font: Font{Size: 16}}
	st.SetBlocks([]Block{{Line: 0, Above: true, Height: 24, Width: 340, Content: func(e ui.Element, _ Block) { e.Style(style.Height(24)) }}})
	tt := ui.NewTester(func() { View(st).Style(style.Size(style.Fill, style.Fill)) }, 400, 240)
	tt.Frame()
	for _, tc := range []struct{ limit, width, x, block float32 }{{0, 400, 120, 30}, {30, 400, 90, 20}, {60, 400, 80, 20}, {60, 220, 26, 20}, {0, 220, 30, 20}} {
		st.ReadingColumn.OpticalLimit = tc.limit
		st.Refresh()
		tt.Resize(tc.width, 240)
		tt.Frame()
		placed := st.ed.placeBlocks(0, 240, nil)
		if st.TextX() != tc.x || st.ed.textWidth() != 160 || len(placed) != 1 || st.TextX()+placed[0].rect.X != tc.block || placed[0].rect.W != min(340, tc.width-40) {
			t.Fatalf("case %+v: x=%v measure=%v blocks=%+v", tc, st.TextX(), st.ed.textWidth(), placed)
		}
	}
}
