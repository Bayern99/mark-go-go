package portrait_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestTextAreaRowsFunc(t *testing.T) {
	text := ui.NewSignal("line1\nline2")
	rows := ui.NewSignal(3)
	tt := ui.NewTester(func() {
		portrait.TextArea(text, portrait.AreaSpec{
			Label:    "Notes",
			RowsFunc: rows.Get,
		})
	}, 480, 400)
	t.Cleanup(tt.Close)

	areaInfo := func() ui.AccessInfo {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleTextField, "Notes")
		if !ok {
			t.Fatal("missing Notes text area")
		}
		return info
	}

	h3 := areaInfo().Bounds.H
	rows.Set(8)
	tt.Frame()
	h8 := areaInfo().Bounds.H
	if h8 <= h3+40 {
		t.Fatalf("height did not grow from 3 rows (%v) to 8 rows (%v)", h3, h8)
	}

	rows.Set(0)
	tt.Frame()
	hDefault := areaInfo().Bounds.H
	if hDefault != h3 {
		t.Fatalf("rows <= 0 height = %v, want default 3-row height %v", hDefault, h3)
	}

	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Fatalf("unexpected owned writes: %v", got)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("unexpected untracked reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("unexpected static effects: %v", got)
	}
}
