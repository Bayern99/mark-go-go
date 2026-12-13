package nativefeynman

import "strings"

type actionsOrigin uint8

const (
	actionsIdle actionsOrigin = iota
	actionsFromButton
	actionsFromSlash
	actionsFiltered
	actionsSuppressed
)

func (o actionsOrigin) String() string {
	switch o {
	case actionsFromButton:
		return "button"
	case actionsFromSlash:
		return "slash"
	case actionsFiltered:
		return "filtered"
	case actionsSuppressed:
		return "suppressed"
	default:
		return "idle"
	}
}

func (s *paneState) actionsOpen() bool {
	switch s.actionsOrigin {
	case actionsFromButton, actionsFromSlash, actionsFiltered:
		return true
	default:
		return false
	}
}

func (p *panel) openActions(origin actionsOrigin, query string) {
	if origin != actionsFromButton && origin != actionsFromSlash {
		return
	}
	p.closeResearchPickers()
	p.state.actionsOrigin = origin
	p.commandQuery = query
	p.commandSelection.Reset()
	p.actionsFocusFilter = origin == actionsFromButton
}

func (p *panel) dismissActions() {
	switch p.state.actionsOrigin {
	case actionsFromButton:
		p.closeActions()
	case actionsFromSlash, actionsFiltered:
		p.closeActions()
		p.state.actionsOrigin = actionsSuppressed
	}
}

func (p *panel) closeActions() {
	p.commandSelection.Reset()
	p.commandQuery = ""
	p.actionsFocusFilter = false
	p.state.actionsOrigin = actionsIdle
}

func (p *panel) dismissComposerMenus() {
	p.dismissActions()
	p.closeResearchPickers()
	p.commandCaret = 0
	p.actionsFocusDraft = false
}

func (p *panel) filterActions() {
	if p.state.actionsOrigin == actionsFromSlash {
		p.state.actionsOrigin = actionsFiltered
	}
}

func (p *panel) updateSlashActions(draft string) {
	name, body, slash := draftCommand(draft)
	if !slash {
		p.closeActions()
		return
	}
	switch p.state.actionsOrigin {
	case actionsSuppressed, actionsFromButton, actionsFiltered:
		return
	}
	if strings.Contains(name, "/") || strings.TrimSpace(body) != "" {
		p.closeActions()
		return
	}
	if p.state.actionsOrigin == actionsFromSlash || p.matchingCommand(name) != nil {
		p.openActions(actionsFromSlash, name)
	}
}
