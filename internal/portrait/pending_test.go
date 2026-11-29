package portrait_test

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestPendingStaysHiddenUntilShowAfterThenHoldsMinVisible(t *testing.T) {
	var pending portrait.Pending
	waiting := true
	var visible bool
	app := ui.NewTester(func(c *ui.Context) {
		visible = pending.Visible(c, waiting)
		ui.Text(c, "probe")
	}, 40, 40)
	app.Frame()
	if visible {
		t.Fatal("pending was visible before ShowAfter")
	}

	app.Advance(299 * time.Millisecond)
	app.Frame()
	if visible {
		t.Fatal("pending was visible at 299ms")
	}

	app.Advance(time.Millisecond)
	if !visible {
		t.Fatal("pending stayed hidden at 300ms")
	}

	waiting = false
	app.Frame()
	if !visible {
		t.Fatal("pending hid as soon as waiting ended")
	}

	app.Advance(499 * time.Millisecond)
	app.Frame()
	if !visible {
		t.Fatal("pending hid before 500ms on screen")
	}

	app.Advance(time.Millisecond)
	if visible {
		t.Fatal("pending stayed visible after 500ms on screen")
	}
}

func TestPendingNeverShowsIfWaitingEndsBeforeShowAfter(t *testing.T) {
	var pending portrait.Pending
	waiting := true
	var visible bool
	app := ui.NewTester(func(c *ui.Context) {
		visible = pending.Visible(c, waiting)
		ui.Text(c, "probe")
	}, 40, 40)
	app.Frame()
	waiting = false
	app.Advance(299 * time.Millisecond)
	app.Frame()
	if visible {
		t.Fatal("pending showed a wait that finished in 299ms")
	}
	app.Advance(time.Millisecond)
	app.Frame()
	if visible {
		t.Fatal("a leftover timer showed a wait that never reached 300ms")
	}
}
