package nativeui

type sceneryPhase uint8

const (
	sceneryUnset sceneryPhase = iota
	sceneryStill
	sceneryFadeStart
	sceneryFading
)

func (p sceneryPhase) String() string {
	switch p {
	case sceneryStill:
		return "still"
	case sceneryFadeStart:
		return "fade start"
	case sceneryFading:
		return "fading"
	default:
		return "unset"
	}
}

func (p sceneryPhase) active() bool {
	return p == sceneryFadeStart || p == sceneryFading
}

func (p sceneryPhase) beginFade() sceneryPhase {
	if p == sceneryUnset || p.active() {
		return p
	}
	return sceneryFadeStart
}

func (p sceneryPhase) step() sceneryPhase {
	if p == sceneryFadeStart {
		return sceneryFading
	}
	return p
}

func (p sceneryPhase) clear() sceneryPhase {
	if p == sceneryUnset {
		return p
	}
	return sceneryStill
}
