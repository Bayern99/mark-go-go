package nativeeditor

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const centeredReadingX = (1024-624)/2 + 8

func TestReadingOffsetTracksDockLimit(t *testing.T) {
	d := New("Reading")
	limit := ui.NewSignal(float32(30))
	d.OpticalLimit = limit.Get
	app := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 1024, 400)
	defer app.Close()
	for _, shift := range []float32{30, 12, 0, 30} {
		limit.Set(shift)
		app.Frame()
		if r, ok := d.RectUTF16(0); !ok || r.X != centeredReadingX-shift {
			t.Fatalf("limit %v: rect %v, want x %v", shift, r, centeredReadingX-shift)
		}
	}
}

func TestReadingOffsetIgnoresMarkdownAndTableCells(t *testing.T) {
	for _, tc := range []struct {
		name string
		doc  *Document
	}{
		{"Markdown", New("Reading")}, {"table cell", newTableCell("Reading")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.doc
			limit := ui.NewSignal(float32(30))
			calls := 0
			d.OpticalLimit = func() float32 { calls++; return limit.Get() }
			app := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 1024, 400)
			defer app.Close()
			app.Frame()
			if !d.inlineOnly {
				if calls == 0 {
					t.Fatal("Preview did not read the limit")
				}
				calls = 0
				d.SetMode(Markdown)
				app.Frame()
			}
			app.Frame()
			if col := d.state.ReadingColumn; calls != 0 || col.OpticalLimit != 0 || col.OpticalFraction != 0 {
				t.Fatalf("before dock change: limit calls %d, column %+v", calls, col)
			}
			before, ok := d.RectUTF16(0)
			if !ok {
				t.Fatal("missing initial caret")
			}
			limit.Set(12)
			if app.FrameRequested() {
				t.Fatal("dock change requested a frame")
			}
			app.Frame()
			col := d.state.ReadingColumn
			if after, ok := d.RectUTF16(0); !ok || after.X != before.X || calls != 0 || col.OpticalLimit != 0 || col.OpticalFraction != 0 {
				t.Fatalf("limit calls %d, column %+v, caret %v -> %v", calls, col, before, after)
			}
			if !d.inlineOnly {
				d.SetMode(Preview)
				app.Frame()
				if r, ok := d.RectUTF16(0); !ok || r.X != centeredReadingX-12 || calls == 0 {
					t.Fatalf("restored Preview: rect %v, calls %d", r, calls)
				}
			}
		})
	}
}
