package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"testing"
)

func TestAccessibilityInputMode(t *testing.T) {
	var c *Context
	var pressed bool
	app := NewTester(func() {
		c = Current()
		Button("Open").OnClick(func() { pressed = c.KeyboardInput() })
	}, 240, 100)
	defer app.Close()
	app.Frame()
	if !app.AccessPress("Open", false) || !pressed {
		t.Fatal("direct press did not use keyboard modality")
	}
	if err := app.Click("Open"); err != nil || pressed {
		t.Fatal("pointer failed to reset modality")
	}
	for _, n := range app.Access().Nodes {
		if n.Label != "Open" || n.Actions&platform.ActionFocus == 0 {
			continue
		}
		app.e.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessScrollIntoView})
		if c.KeyboardInput() {
			t.Fatal("scroll changed input mode")
		}
		app.e.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessFocus})
		if !c.KeyboardInput() || !app.Focused("Open") {
			t.Fatal("access focus did not set keyboard modality")
		}
		return
	}
	t.Fatal("missing focusable button")
}
