package nativeui

import "github.com/egoist/mygo/ui"

type settingsPhase uint8

const (
	settingsClosed settingsPhase = iota
	settingsEntering
	settingsOpen
	settingsReturning
)

func (p settingsPhase) open() bool {
	return p == settingsEntering || p == settingsOpen
}

func (p settingsPhase) transitioning() bool {
	return p == settingsEntering || p == settingsReturning
}

func (p settingsPhase) String() string {
	switch p {
	case settingsClosed:
		return "closed"
	case settingsEntering:
		return "entering"
	case settingsOpen:
		return "open"
	case settingsReturning:
		return "returning"
	default:
		return "unknown"
	}
}

type settingsReturnKind uint8

const (
	settingsReturnNone settingsReturnKind = iota
	settingsReturnHomeSettings
	settingsReturnEditor
	settingsReturnElement
)

type settingsReturnTarget struct {
	kind       settingsReturnKind
	documentID string
	element    ui.Element
}

func returnHomeSettings() settingsReturnTarget {
	return settingsReturnTarget{kind: settingsReturnHomeSettings}
}

func returnEditor(documentID string) settingsReturnTarget {
	return settingsReturnTarget{kind: settingsReturnEditor, documentID: documentID}
}

func returnElement(documentID string, el ui.Element) settingsReturnTarget {
	if !el.Valid() {
		return settingsReturnTarget{}
	}
	return settingsReturnTarget{kind: settingsReturnElement, documentID: documentID, element: el}
}

type settingsState struct {
	phase        settingsPhase
	returnTarget settingsReturnTarget
}

type settingsEvent uint8

const (
	settingsEventOpen settingsEvent = iota
	settingsEventEntered
	settingsEventClose
	settingsEventCloseDiscardFocus
	settingsEventReturned
)

type settingsTransition struct {
	next          settingsState
	changed       bool
	enter         bool
	restore       bool
	restoreTarget settingsReturnTarget
	visibilitySet bool
	visible       bool
}

func transitionSettings(cur settingsState, ev settingsEvent, captured settingsReturnTarget) settingsTransition {
	switch ev {
	case settingsEventOpen:
		if cur.phase.open() {
			return settingsTransition{next: cur}
		}
		return settingsTransition{
			next:          settingsState{phase: settingsEntering, returnTarget: captured},
			changed:       true,
			enter:         true,
			visibilitySet: true,
			visible:       true,
		}
	case settingsEventEntered:
		if cur.phase != settingsEntering {
			return settingsTransition{next: cur}
		}
		return settingsTransition{
			next:    settingsState{phase: settingsOpen, returnTarget: cur.returnTarget},
			changed: true,
		}
	case settingsEventClose:
		if !cur.phase.open() {
			return settingsTransition{next: cur}
		}
		return settingsTransition{
			next:          settingsState{phase: settingsReturning},
			changed:       true,
			restore:       true,
			restoreTarget: cur.returnTarget,
			visibilitySet: true,
			visible:       false,
		}
	case settingsEventCloseDiscardFocus:
		if !cur.phase.open() {
			return settingsTransition{next: cur}
		}
		return settingsTransition{
			next:          settingsState{phase: settingsReturning},
			changed:       true,
			restore:       true,
			visibilitySet: true,
			visible:       false,
		}
	case settingsEventReturned:
		if cur.phase != settingsReturning {
			return settingsTransition{next: cur}
		}
		return settingsTransition{
			next:    settingsState{phase: settingsClosed},
			changed: true,
		}
	default:
		return settingsTransition{next: cur}
	}
}
