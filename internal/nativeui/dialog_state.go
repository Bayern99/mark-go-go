package nativeui

type dialogKind uint8

const (
	dialogNone dialogKind = iota
	dialogAlert
	dialogCloseDocument
	dialogCloseWorkspace
	dialogCloseRoot
	dialogConflict
	dialogReadOnly
	dialogRename
	dialogRevert
	dialogMove
	dialogMoveReplace
	dialogPandoc
)

func (k dialogKind) isClose() bool {
	return k == dialogCloseDocument || k == dialogCloseWorkspace || k == dialogCloseRoot
}

func (k dialogKind) hostCloseScope() string {
	switch k {
	case dialogCloseDocument:
		return "closeDocument"
	case dialogCloseWorkspace:
		return "closeWorkspace"
	case dialogCloseRoot:
		return "closeRoot"
	default:
		return ""
	}
}

func (k dialogKind) String() string {
	switch k {
	case dialogNone:
		return "none"
	case dialogAlert:
		return "alert"
	case dialogCloseDocument:
		return "closeDocument"
	case dialogCloseWorkspace:
		return "closeWorkspace"
	case dialogCloseRoot:
		return "closeRoot"
	case dialogConflict:
		return "conflict"
	case dialogReadOnly:
		return "readonly"
	case dialogRename:
		return "rename"
	case dialogRevert:
		return "revert"
	case dialogMove:
		return "move"
	case dialogMoveReplace:
		return "moveReplace"
	case dialogPandoc:
		return "pandoc"
	default:
		return "unknown"
	}
}

type dialogAction uint8

const (
	dialogActionShow dialogAction = iota
	dialogActionSetBusy
	dialogActionDismiss
	dialogActionFinishClose
	dialogActionPromoteNext
)

type dialogOutcome uint8

const (
	dialogNoop dialogOutcome = iota
	dialogShown
	dialogQueued
	dialogRefused
	dialogBusy
	dialogClosed
)

type dialogResult struct {
	outcome dialogOutcome
	active  *windowDialog
	busy    bool
}

type dialogMachine struct {
	active  *windowDialog
	busy    bool
	alerts  []*windowDialog
	closing map[string]bool
}

func (m *dialogMachine) isClosing(id string) bool {
	return m.closing[id]
}

func (m *dialogMachine) setClosing(ids []string, closing bool) {
	if len(ids) == 0 {
		return
	}
	if closing && m.closing == nil {
		m.closing = map[string]bool{}
	}
	for _, id := range ids {
		if closing {
			m.closing[id] = true
		} else {
			delete(m.closing, id)
		}
	}
}

func (m *dialogMachine) view() dialogView {
	if m.active == nil {
		return dialogView{}
	}
	return dialogView{dialog: m.active, kind: m.active.kind, busy: m.busy}
}

func (m *dialogMachine) transition(action dialogAction, d *windowDialog) dialogResult {
	switch action {
	case dialogActionShow:
		if d == nil || d.kind == dialogNone {
			return dialogResult{outcome: dialogNoop, active: m.active, busy: m.busy}
		}
		if m.active != nil && m.active.kind.isClose() {
			if d.kind == dialogAlert {
				m.alerts = append(m.alerts, d)
				return dialogResult{outcome: dialogQueued, active: m.active, busy: m.busy}
			}
			return dialogResult{outcome: dialogRefused, active: m.active, busy: m.busy}
		}
		if d.kind.isClose() {
			m.setClosing(closeDialogIDs(d), true)
		}
		m.active = d
		m.busy = d.busy
		return dialogResult{outcome: dialogShown, active: m.active, busy: m.busy}

	case dialogActionSetBusy:
		if d == nil || m.active != d || !d.kind.isClose() || m.busy {
			return dialogResult{outcome: dialogNoop, active: m.active, busy: m.busy}
		}
		d.busy = true
		m.busy = true
		return dialogResult{outcome: dialogBusy, active: m.active, busy: m.busy}

	case dialogActionDismiss:
		if m.active == nil {
			return dialogResult{outcome: dialogNoop}
		}
		cur := m.active
		if cur.kind.isClose() {
			m.setClosing(closeDialogIDs(cur), false)
		}
		m.active = nil
		m.busy = false
		if len(m.alerts) > 0 {
			next := m.alerts[0]
			m.alerts = m.alerts[1:]
			m.active = next
			m.busy = next.busy
			return dialogResult{outcome: dialogShown, active: m.active, busy: m.busy}
		}
		return dialogResult{outcome: dialogClosed}

	case dialogActionFinishClose:
		if d == nil {
			return dialogResult{outcome: dialogNoop, active: m.active, busy: m.busy}
		}
		m.setClosing(closeDialogIDs(d), false)
		d.busy = false
		if m.active != d {
			return dialogResult{outcome: dialogNoop, active: m.active, busy: m.busy}
		}
		m.active = nil
		m.busy = false
		return dialogResult{outcome: dialogClosed}

	case dialogActionPromoteNext:
		if m.active != nil || len(m.alerts) == 0 {
			return dialogResult{outcome: dialogNoop, active: m.active, busy: m.busy}
		}
		next := m.alerts[0]
		m.alerts = m.alerts[1:]
		m.active = next
		m.busy = next.busy
		return dialogResult{outcome: dialogShown, active: m.active, busy: m.busy}

	default:
		return dialogResult{outcome: dialogNoop, active: m.active, busy: m.busy}
	}
}
