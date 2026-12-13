package ui

import "testing"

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
