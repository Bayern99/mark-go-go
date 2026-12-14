//go:build linux && !android && (amd64 || arm64)

package linux

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

type menuActivation struct {
	id       int
	keyboard bool
}

type mockLinuxAppHandler struct {
	platform.AppHandler
	activations []menuActivation
}

func (h *mockLinuxAppHandler) MenuItemClicked(id int) {
	h.activations = append(h.activations, menuActivation{id: id, keyboard: false})
}

func (h *mockLinuxAppHandler) MenuItemKeyActivated(id int) {
	h.activations = append(h.activations, menuActivation{id: id, keyboard: true})
}

type mockLinuxWindowHandler struct {
	platform.WindowHandler
	handlesHistory bool
	activations    []menuActivation
}

func (h *mockLinuxWindowHandler) HandlesDocumentHistory() bool { return h.handlesHistory }

func (h *mockLinuxWindowHandler) MenuItemClicked(id int) {
	h.activations = append(h.activations, menuActivation{id: id, keyboard: false})
}

func (h *mockLinuxWindowHandler) MenuItemKeyActivated(id int) {
	h.activations = append(h.activations, menuActivation{id: id, keyboard: true})
}

func TestActivateItemRoutesKeyboardSourceAndDocumentHistory(t *testing.T) {
	prevBackend := theBackend
	prevRoles := itemRoles
	t.Cleanup(func() {
		theBackend = prevBackend
		itemRoles = prevRoles
	})

	const winID = 101
	appH := &mockLinuxAppHandler{}
	winH := &mockLinuxWindowHandler{handlesHistory: true}
	win := &window{win: ptr(winID), h: winH}
	theBackend = &Backend{
		h:       appH,
		windows: map[int]*window{winID: win},
	}
	itemRoles = map[int]string{
		1: "undo",
		2: "redo",
		3: "save",
		4: "",
	}

	activateItem(1, winID, true)
	activateItem(2, winID, false)
	activateItem(3, winID, true)
	activateItem(4, 0, true)
	activateItem(4, 0, false)

	wantWin := []menuActivation{
		{id: 1, keyboard: true},
		{id: 2, keyboard: false},
		{id: 3, keyboard: true},
	}
	if !slices.Equal(winH.activations, wantWin) {
		t.Fatalf("window activations = %+v, want %+v", winH.activations, wantWin)
	}
	wantApp := []menuActivation{
		{id: 4, keyboard: true},
		{id: 4, keyboard: false},
	}
	if !slices.Equal(appH.activations, wantApp) {
		t.Fatalf("app activations = %+v, want %+v", appH.activations, wantApp)
	}
}
