package portrait_test

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestPendingStaysHiddenUntilShowAfterThenHoldsMinVisible(t *testing.T) {
	var pending portrait.Pending
	waiting := ui.NewSignal(true)
	var visible ui.Reader[bool]
	app := ui.NewTester(func() {
		visible = pending.Track(waiting.Get)
		ui.Text("probe")
	}, 40, 40)
	if visible.Peek() {
		t.Fatal("pending was visible before ShowAfter")
	}

	app.Advance(260 * time.Millisecond)
	if visible.Peek() {
		t.Fatal("pending was visible before 300ms")
	}

	app.Advance(10 * time.Millisecond)
	if !visible.Peek() {
		t.Fatal("pending stayed hidden at 300ms")
	}

	waiting.Set(false)
	app.Frame()
	if !visible.Peek() {
		t.Fatal("pending hid as soon as waiting ended")
	}

	app.Advance(440 * time.Millisecond)
	if !visible.Peek() {
		t.Fatal("pending hid before 500ms on screen")
	}

	app.Advance(50 * time.Millisecond)
	if visible.Peek() {
		t.Fatal("pending stayed visible after 500ms on screen")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPendingNeverShowsIfWaitingEndsBeforeShowAfter(t *testing.T) {
	var pending portrait.Pending
	waiting := ui.NewSignal(true)
	var visible ui.Reader[bool]
	app := ui.NewTester(func() {
		visible = pending.Track(waiting.Get)
		ui.Text("probe")
	}, 40, 40)
	app.Frame()
	waiting.Set(false)
	app.Advance(299 * time.Millisecond)
	app.Frame()
	if visible.Peek() {
		t.Fatal("pending showed a wait that finished in 299ms")
	}
	app.Advance(time.Millisecond)
	app.Frame()
	if visible.Peek() {
		t.Fatal("a leftover timer showed a wait that never reached 300ms")
	}
	uitest.AssertReactiveClean(t, app)
}
