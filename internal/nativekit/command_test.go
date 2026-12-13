package nativekit_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativekit"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCommandSelectionMoveClampReset(t *testing.T) {
	var sel nativekit.CommandSelection
	if sel.Move(ui.KeyDown, 0) {
		t.Fatal("Move on empty list should return false")
	}
	if !sel.Move(ui.KeyDown, 3) || sel.Index != 1 || !sel.Moved {
		t.Fatalf("after first Down: %+v", sel)
	}
	if !sel.Move(ui.KeyUp, 3) || sel.Index != 0 {
		t.Fatalf("after Up: %+v", sel)
	}
	if !sel.Move(ui.KeyUp, 3) || sel.Index != 2 {
		t.Fatalf("after wrap Up: %+v", sel)
	}
	if sel.Move(ui.KeyLeft, 3) {
		t.Fatal("unrelated key should return false")
	}
	sel.Clamp(2)
	if sel.Index != 1 {
		t.Fatalf("after Clamp(2): %d, want 1", sel.Index)
	}
	sel.Reset()
	if sel.Index != 0 || sel.Moved {
		t.Fatalf("after Reset: %+v", sel)
	}
}

func TestCommandSelectionBindNavigatesAndSubmits(t *testing.T) {
	query := ui.NewSignal("")
	selected := ui.NewSignal(0)
	var sel nativekit.CommandSelection
	itemCount := 3
	var moved []int
	var submitted []int

	app := ui.NewTester(func() {
		ui.Column().Style(s.Size(s.Fill), s.Padding(12)).Children(func() {
			input := ui.TextInput(query)
			input.Label("Filter").AutoFocus().Style(s.Height(28))
			sel.Bind(input, func() int { return itemCount }, func(index int) {
				moved = append(moved, index)
				selected.Set(index)
			}, func(index int) {
				submitted = append(submitted, index)
			})
			ui.Textf("selected:%d", selected)
		})
	}, 400, 200)
	defer app.Close()
	app.Frame()

	app.Key(0, ui.KeyDown)
	app.Key(0, ui.KeyDown)
	app.Key(0, ui.KeyUp)
	app.Key(0, ui.KeyEnter)

	if len(moved) != 3 || moved[0] != 1 || moved[1] != 2 || moved[2] != 1 {
		t.Fatalf("moved = %v, want [1 2 1]", moved)
	}
	if len(submitted) != 1 || submitted[0] != 1 {
		t.Fatalf("submitted = %v, want [1]", submitted)
	}
	if !app.HasText("selected:1") {
		t.Fatalf("expected reactive selected:1 text, got %v", app.Texts())
	}

	app.Compose("ni", 2)
	app.Key(0, ui.KeyDown)
	if len(moved) != 3 {
		t.Fatalf("IME composition should not advance selection, moved = %v", moved)
	}

	itemCount = 0
	app.Compose("", 0)
	app.Key(0, ui.KeyDown)
	app.Key(0, ui.KeyEnter)
	if len(moved) != 3 || len(submitted) != 1 {
		t.Fatalf("empty count should not move or submit: moved=%v submitted=%v", moved, submitted)
	}

	uitest.AssertReactiveClean(t, app)
}
