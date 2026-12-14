package nativeui

type sourceFocusState uint8

const (
	sourceFocusIdle sourceFocusState = iota
	sourceFocusPending
	sourceFocusSuppressedByTab
)

func (s sourceFocusState) String() string {
	switch s {
	case sourceFocusIdle:
		return "idle"
	case sourceFocusPending:
		return "pending"
	case sourceFocusSuppressedByTab:
		return "suppressedByTab"
	default:
		return "unknown"
	}
}

type sourceFocusEvent uint8

const (
	sourceFocusEventRequest sourceFocusEvent = iota
	sourceFocusEventTabFocused
	sourceFocusEventApply
	sourceFocusEventClear
)

type sourceFocusTransition struct {
	next        sourceFocusState
	focusEditor bool
}

func transitionSourceFocus(cur sourceFocusState, ev sourceFocusEvent) sourceFocusTransition {
	switch ev {
	case sourceFocusEventRequest:
		if cur == sourceFocusSuppressedByTab {
			return sourceFocusTransition{next: sourceFocusIdle}
		}
		return sourceFocusTransition{next: sourceFocusPending}
	case sourceFocusEventTabFocused:
		return sourceFocusTransition{next: sourceFocusSuppressedByTab}
	case sourceFocusEventApply:
		if cur == sourceFocusPending {
			return sourceFocusTransition{next: sourceFocusIdle, focusEditor: true}
		}
		return sourceFocusTransition{next: sourceFocusIdle}
	case sourceFocusEventClear:
		return sourceFocusTransition{next: sourceFocusIdle}
	default:
		return sourceFocusTransition{next: cur}
	}
}

func (s *Shell) applySourceFocus(ev sourceFocusEvent) bool {
	tr := transitionSourceFocus(s.sourceFocus.Peek(), ev)
	s.sourceFocus.Set(tr.next)
	return tr.focusEditor
}
