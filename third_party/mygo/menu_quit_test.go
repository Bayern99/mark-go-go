package mygo

import "testing"

func TestQuitMenuCarriesKeyboardSourcePastDispatch(t *testing.T) {
	menu := NewMenu([]*MenuItem{{Role: RoleQuit}})
	var inputs []bool
	off := App.OnBeforeQuit(func(e *QuitEvent) {
		inputs = append(inputs, e.Keyboard)
		e.PreventDefault()
	})
	defer off()
	for _, keyboard := range []bool{true, false} {
		menuItemClicked(menu.Items()[0].uid, nil, keyboard)
		if MenuActivationByKeyboard() {
			t.Fatal("keyboard input escaped the menu callback")
		}
		loop.drain()
		if len(inputs) != 1 || inputs[0] != keyboard {
			t.Fatalf("quit menu keyboard=%v dispatched %v", keyboard, inputs)
		}
		inputs = nil
	}
}
