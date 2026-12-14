package portrait_test

import (
	"slices"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type toastHarness struct {
	seq     *ui.Signal[int]
	pending []portrait.ToastSpec
}

func newToastTester() (*ui.Tester, *toastHarness) {
	h := &toastHarness{seq: ui.NewSignal(0)}
	tt := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Watch(h.seq.Get, func(_, _ int) {
			for _, spec := range h.pending {
				portrait.Notify(spec)
			}
			h.pending = nil
		})
		portrait.Toasts()
	}, 480, 320)
	return tt, h
}

func (h *toastHarness) notify(specs ...portrait.ToastSpec) {
	h.pending = append(h.pending, specs...)
	h.seq.Set(h.seq.Peek() + 1)
}

func TestToastHasOpaqueWashAndSingleCrispBorderAtOneX(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	tone := tok.Tones.Success
	tt := ui.NewTester(func() {
		portrait.SetTheme(tok.Space, tok.Dark)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Colors.Chrome), s.Padding(40), s.Align(s.Start)).Children(func() {
			portrait.Toast(portrait.ToastSpec{ID: "saved", Tone: tone, Title: "Saved", Timeout: -1})
		})
	}, 480, 240)
	tt.SetScale(1)
	tt.Frame()
	tt.Advance(portrait.Motion.Enter + 20*time.Millisecond)
	info, ok := tt.AccessByRole(ui.RoleStatus, "Saved")
	if !ok {
		t.Fatal("toast status is missing")
	}
	x, y := int(info.Bounds.X), int(info.Bounds.Y+info.Bounds.H/2)
	edge := tt.Image().RGBAAt(x, y)
	inside := tt.Image().RGBAAt(x+1, y)
	want := tok.Colors.Paper.Mix(tone.Solid, 0.08)
	if inside.R != want.R || inside.G != want.G || inside.B != want.B || inside.A != 255 {
		t.Fatalf("toast wash = %v, want opaque Paper/Solid mix %v", inside, want)
	}
	if edge == inside || edge == tt.Image().RGBAAt(x-1, y) {
		t.Fatalf("toast edge %v is not a distinct single border beside %v", edge, inside)
	}
	if next := tt.Image().RGBAAt(x+2, y); next != inside {
		t.Fatalf("toast has a second inner edge: border=%v next=%v inside=%v", edge, next, inside)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestToastWithSameIDUpdatesInPlace(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	tt, h := newToastTester()
	h.notify(portrait.ToastSpec{ID: "generation:a", Tone: tok.Tones.Info, Title: "Generating…", Timeout: -1})
	tt.Frame()
	tt.Advance(portrait.Motion.Enter)
	if !tt.HasText("Generating…") {
		t.Fatal("initial toast is not visible")
	}
	h.notify(portrait.ToastSpec{ID: "generation:a", Tone: tok.Tones.Success, Title: "Generated"})
	tt.Frame()
	tt.Advance(portrait.Motion.Enter)
	if tt.HasText("Generating…") || !tt.HasText("Generated") {
		t.Fatalf("toast did not update in place: %q", tt.Texts())
	}
	statuses := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleStatus {
			statuses++
		}
	}
	if statuses != 1 {
		t.Fatalf("found %d toast statuses after update, want one", statuses)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestToastViewportShowsOnlyNewestThree(t *testing.T) {
	tt, h := newToastTester()
	h.notify(
		portrait.ToastSpec{ID: "One", Title: "One", Timeout: -1},
		portrait.ToastSpec{ID: "Two", Title: "Two", Timeout: -1},
		portrait.ToastSpec{ID: "Three", Title: "Three", Timeout: -1},
		portrait.ToastSpec{ID: "Four", Title: "Four", Timeout: -1},
	)
	tt.Frame()
	tt.Advance(portrait.Motion.Enter)
	if tt.HasText("One") {
		t.Fatal("oldest toast is visible beyond the three-toast limit")
	}
	for _, title := range []string{"Two", "Three", "Four"} {
		if !tt.HasText(title) {
			t.Errorf("%s is not visible: %q", title, tt.Texts())
		}
	}
	statuses := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleStatus {
			statuses++
		}
	}
	if statuses != 3 {
		t.Fatalf("found %d visible toasts, want three", statuses)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestToastEscapeClosesFocusedToastWithoutRunningAction(t *testing.T) {
	tt, h := newToastTester()
	called := false
	h.notify(portrait.ToastSpec{
		ID: "deleted", Title: "Note deleted", Action: "Undo", Timeout: -1,
		OnAction: func(bool) { called = true },
	})
	tt.Frame()
	tt.Advance(portrait.Motion.Enter)
	for range 4 {
		if tt.Focused("Undo") {
			break
		}
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused("Undo") {
		t.Fatal("Tab did not reach the toast action")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(portrait.Motion.Enter + 20*time.Millisecond)
	if tt.HasText("Note deleted") {
		t.Fatal("Escape did not close the focused toast")
	}
	if called {
		t.Fatal("Escape ran the toast action")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestToastActionRunsOnceAndCloses(t *testing.T) {
	tt, h := newToastTester()
	var calls []string
	h.notify(portrait.ToastSpec{
		ID: "deleted", Title: "Note deleted", Action: "Undo", Timeout: -1,
		OnAction: func(bool) { calls = append(calls, "deleted") },
	})
	tt.Frame()
	tt.Advance(portrait.Motion.Enter)
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(portrait.Motion.Enter + 20*time.Millisecond)
	if !slices.Equal(calls, []string{"deleted"}) {
		t.Fatalf("action calls = %v", calls)
	}
	if tt.HasText("Note deleted") {
		t.Fatal("action did not close its toast")
	}
	uitest.AssertReactiveClean(t, tt)
}
