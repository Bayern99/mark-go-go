//go:build windows && (amd64 || arm64)

package windows

// menuSource is the input that chose an item of a menu: the mouse, or the
// keyboard.
type menuSource uint8

const (
	menuSourcePointer menuSource = iota
	menuSourceKeyboard
)

// mfMouseSelect is WM_MENUSELECT's flag for the item the mouse chose.
const mfMouseSelect = 0x8000

// menuInput follows the input of a window's menu sessions: the loops of its
// bar's dropdowns and of the popup popupMenuBar shows. Windows names the
// mouse on the items it chooses (WM_MENUSELECT's MF_MOUSESELECT) and tells
// nothing of the keyboard, which opens the menus itself (Alt, F10 and Alt
// and a letter, WM_SYSCOMMAND's SC_KEYMENU) and selects the items it moves
// to without that flag. The command of the item chosen comes after the loop
// (WM_COMMAND, or TrackPopupMenuEx's return), so the input of the session
// that just closed stays for the command it chose, and the next session
// starts without it.
type menuInput struct {
	depth   int        // the menu loops open, a bar's dropdowns and their submenus sharing one
	source  menuSource // the input of the open session
	closed  menuSource // the input of the session that closed last
	opening menuSource // the input opening the next session, from the keys that opened the menus
}

func (m *menuInput) enter() {
	m.depth++
	if m.depth == 1 {
		m.source, m.opening = m.opening, menuSourcePointer
	}
}

func (m *menuInput) leave() {
	if m.depth == 0 {
		return
	}
	m.depth--
	if m.depth == 0 {
		m.closed, m.source = m.source, menuSourcePointer
	}
}

// keyMenu records the keys that open the menus, Alt, F10 and Alt and a
// letter, as the input of the session they open.
func (m *menuInput) keyMenu() { m.chose(menuSourceKeyboard) }

func (m *menuInput) chose(s menuSource) {
	if m.depth > 0 {
		m.source = s
		return
	}
	m.opening = s
}

// menuSelect records a menu's selection, WM_MENUSELECT, which names the
// mouse on the item the mouse chose and nothing of the keyboard, and closes
// the menus with 0xFFFFFFFF, which leaves the selection as it was.
func (m *menuInput) menuSelect(wp uintptr) {
	if loword(wp) == 0xFFFF && hiword(wp) == 0xFFFF {
		return
	}
	if hiword(wp)&mfMouseSelect != 0 {
		m.chose(menuSourcePointer)
		return
	}
	m.chose(menuSourceKeyboard)
}

// byKeyboard reports whether the keyboard chose the item being activated.
func (m *menuInput) byKeyboard() bool {
	s := m.closed
	if m.depth > 0 {
		s = m.source
	}
	return s == menuSourceKeyboard
}
