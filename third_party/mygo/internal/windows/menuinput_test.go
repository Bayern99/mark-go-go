//go:build windows && (amd64 || arm64)

package windows

import "testing"

const (
	menuSelectKeyboardMenu = 0x00900000
	menuSelectMouseMenu    = 0x80900000
	menuSelectKeyboard     = 0x0080002b
	menuSelectMouse        = 0x8080002b
	menuSelectClosed       = 0xFFFF0000
	menuSelectHandle       = 0x360251
)

func TestMenuInputKeyboardMenuKeepsKeyboardSourcePastClose(t *testing.T) {
	var m menuInput
	m.keyMenu()
	m.enter()
	m.menuSelect(menuSelectKeyboard, menuSelectHandle)
	if !m.byKeyboard() {
		t.Fatal("an item selected by the keyboard in an open menu reads as pointer")
	}
	m.leave()
	if !m.byKeyboard() {
		t.Fatal("the command of an item chosen by the keyboard, activated after the menu closed, reads as pointer")
	}
}

func TestMenuInputMouseMenuKeepsPointerSourcePastClose(t *testing.T) {
	var m menuInput
	m.enter()
	m.menuSelect(menuSelectMouse, menuSelectHandle)
	if m.byKeyboard() {
		t.Fatal("an item selected by the mouse reads as keyboard")
	}
	m.leave()
	if m.byKeyboard() {
		t.Fatal("the command of an item clicked in the menu reads as keyboard")
	}
}

func TestMenuInputLastSelectionWinsWithinASession(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
		in   []uintptr
	}{
		{name: "keyboard then mouse", want: false, in: []uintptr{menuSelectKeyboard, menuSelectMouse}},
		{name: "mouse then keyboard", want: true, in: []uintptr{menuSelectMouse, menuSelectKeyboard}},
	} {
		var m menuInput
		m.enter()
		for _, wp := range tc.in {
			m.menuSelect(wp, menuSelectHandle)
		}
		if got := m.byKeyboard(); got != tc.want {
			t.Errorf("%s reads keyboard=%v, want %v", tc.name, got, tc.want)
		}
		m.leave()
		if got := m.byKeyboard(); got != tc.want {
			t.Errorf("%s reads keyboard=%v after the menu closed, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMenuInputNextSessionStartsWithoutTheLastSource(t *testing.T) {
	var m menuInput
	m.keyMenu()
	m.enter()
	m.menuSelect(menuSelectKeyboard, menuSelectHandle)
	m.leave()

	m.enter()
	if m.byKeyboard() {
		t.Fatal("a menu opened after a keyboard one starts as keyboard before anything is selected")
	}
	m.leave()
	if m.byKeyboard() {
		t.Fatal("a menu session without a selection reads as the keyboard session before it")
	}
}

func TestMenuInputAltOpenedMenuKeepsKeyboardWithoutASelection(t *testing.T) {
	var m menuInput
	m.keyMenu()
	m.enter()
	m.leave()
	if !m.byKeyboard() {
		t.Fatal("the item Alt and Enter chose without a selection reads as pointer")
	}
}

func TestMenuInputAltDoesNotOpenALaterMenuAsKeyboard(t *testing.T) {
	var m menuInput
	m.keyMenu()
	m.enter()
	m.leave()

	m.enter()
	m.menuSelect(menuSelectMouse, menuSelectHandle)
	m.leave()
	if m.byKeyboard() {
		t.Fatal("Alt kept a later menu opened and clicked with the mouse as keyboard")
	}
}

func TestMenuInputNestedMenusKeepTheSelectionOfTheOuterMenu(t *testing.T) {
	var m menuInput
	m.enter()
	m.menuSelect(menuSelectMouse, menuSelectHandle)
	m.enter()
	if m.byKeyboard() {
		t.Fatal("a submenu opened over a mouse selection reads as keyboard")
	}
	m.leave()
	if m.byKeyboard() {
		t.Fatal("the outer menu reads as keyboard once its submenu closed")
	}
	m.leave()
	if m.byKeyboard() {
		t.Fatal("the command chosen in a menu with a submenu reads as keyboard")
	}
}

func TestMenuInputClosingNotificationKeepsTheSelection(t *testing.T) {
	var m menuInput
	m.enter()
	m.menuSelect(menuSelectKeyboard, menuSelectHandle)
	m.menuSelect(menuSelectClosed, 0)
	if !m.byKeyboard() {
		t.Fatal("the menus closing wiped the keyboard selection they ended with")
	}
}

func TestMenuInputLeaveWithoutASession(t *testing.T) {
	var m menuInput
	m.leave()
	if m.byKeyboard() {
		t.Fatal("no menu session reads as keyboard")
	}
	m.enter()
	m.leave()
	m.leave()
	if m.byKeyboard() {
		t.Fatal("an extra close left the menu session open")
	}
}

func TestMenuInputKeyMenuAfterTheSessionClosed(t *testing.T) {
	var m menuInput
	m.enter()
	m.menuSelect(menuSelectMouse, menuSelectHandle)
	m.leave()
	m.keyMenu()
	m.enter()
	if !m.byKeyboard() {
		t.Fatal("Alt and F10 after a mouse menu do not read as keyboard")
	}
}

func TestMenuInputKeyboardSessionSurvivesTheRealCloseNotification(t *testing.T) {
	var m menuInput
	m.keyMenu()
	m.enter()
	m.menuSelect(menuSelectKeyboardMenu, menuSelectHandle)
	m.menuSelect(menuSelectKeyboard, menuSelectHandle)
	m.menuSelect(menuSelectClosed, 0)
	m.leave()
	if !m.byKeyboard() {
		t.Fatal("the real menu close notification replaced the keyboard selection with pointer input")
	}
}

func TestMenuInputMouseSessionSurvivesTheRealCloseNotification(t *testing.T) {
	var m menuInput
	m.enter()
	m.menuSelect(menuSelectMouseMenu, menuSelectHandle)
	m.menuSelect(menuSelectMouse, menuSelectHandle)
	m.menuSelect(menuSelectClosed, 0)
	m.leave()
	if m.byKeyboard() {
		t.Fatal("the real menu close notification replaced the pointer selection with keyboard input")
	}
}
