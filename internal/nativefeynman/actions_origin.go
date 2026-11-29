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
	p.actionsOrigin = origin
	p.state.actionsOpen = true
}

func (p *panel) closeActions() {
	p.actionsOrigin = actionsIdle
	p.state.actionsOpen = false
}

func (p *panel) suppressActions() {
	p.actionsOrigin = actionsSuppressed
	p.state.actionsOpen = false
}

func (p *panel) filterActions() {
	if p.actionsOrigin == actionsFromSlash {
		p.actionsOrigin = actionsFiltered
	}
}
