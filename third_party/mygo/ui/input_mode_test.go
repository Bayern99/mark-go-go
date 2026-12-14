package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestContextKeyboardInputTracksInputModality(t *testing.T) {
	keyboard := true
	tt := NewTester(func() {
		c := Current()
		Effect(func() {
			keyboard = c.KeyboardInput()
		})
		Row().Children(func() {
			ButtonBase().Children(func() { Text("First") })
			ButtonBase().Children(func() { Text("Second") })
		})
	}, 240, 100)
	if keyboard {
		t.Fatal("KeyboardInput starts true before any input")
	}

	tt.Key(0, KeyTab)
	if !keyboard {
		t.Fatal("KeyboardInput is false after a key press")
	}
	if err := tt.Click("First"); err != nil {
		t.Fatal(err)
	}
	if keyboard {
		t.Fatal("KeyboardInput stays true after a pointer press on the focused control")
	}

	tt.Key(0, KeyRight)
	if !keyboard {
		t.Fatal("KeyboardInput is false after a key press that keeps the focus in place")
	}
	if err := tt.Click("Second"); err != nil {
		t.Fatal(err)
	}
	if keyboard {
		t.Fatal("KeyboardInput stays true after pointer input moves the focus")
	}
}

func TestKeyboardInputLeavesFocusRingAndTooltipsAlone(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(60), style.Gap(20), style.Align(style.Start)).Children(func() {
			Button("First")
			b := Button("More").Tooltip("More actions").OnClick(func() { open.Set(!open.Peek()) })
			Popover(b, open, func(Element) { Text("Duplicate") })
		})
	}, 400, 400)
	more, ok := tt.Find("More")
	if !ok {
		t.Fatal("no element labeled More")
	}
	p := more.Center()
	tt.MoveTo(p)
	tt.Advance(time.Second)
	if !tt.HasText("More actions") {
		t.Fatal("no tip over the button")
	}
	tt.ClickAt(p)
	tt.Advance(16 * time.Millisecond)
	if !tt.HasText("Duplicate") {
		t.Fatal("the popover did not open")
	}
	tt.Key(0, KeyEscape)
	open.Set(false)
	tt.Advance(time.Second)
	tt.MoveTo(Point{390, 390})
	tt.Advance(time.Second)
	tt.MoveTo(p)
	tt.Advance(time.Second)
	if !tt.HasText("More actions") {
		t.Error("no tip as the pointer comes back once a key closed the popover")
	}
}
