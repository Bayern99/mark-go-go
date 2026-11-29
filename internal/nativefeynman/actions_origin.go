package nativefeynman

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

func (p *panel) openActions(origin actionsOrigin) {
	p.state.actionsOrigin = origin
	p.state.actionsOpen = true
}

func (p *panel) closeActions() {
	p.state.actionsOrigin = actionsIdle
	p.state.actionsOpen = false
}

func (p *panel) suppressActions() {
	p.state.actionsOrigin = actionsSuppressed
	p.state.actionsOpen = false
}

func (p *panel) filterActions() {
	if p.state.actionsOrigin == actionsFromSlash {
		p.state.actionsOrigin = actionsFiltered
	}
}
