package feynman

import "errors"

type researchActivity uint8

const (
	activityIdle researchActivity = iota
	activityPrompting
	activityConfiguring
	activitySwitching
)

func (a researchActivity) String() string {
	switch a {
	case activityPrompting:
		return "research reply"
	case activityConfiguring:
		return "session update"
	case activitySwitching:
		return "conversation switch"
	default:
		return "idle"
	}
}

func (a researchActivity) refusal() error {
	switch a {
	case activityPrompting:
		return errors.New("Wait for the research reply to finish.")
	case activityConfiguring:
		return errors.New("Wait for Feynman to finish updating the session.")
	case activitySwitching:
		return errors.New("Wait for the conversation switch to finish.")
	default:
		return errors.New("Wait for the current research operation to finish.")
	}
}

func (s *researchSession) startActivity(activity researchActivity) bool {
	if s.activity != activityIdle {
		return false
	}
	s.activity = activity
	return true
}

func (s *researchSession) finishActivity(activity researchActivity) {
	if s.activity == activity {
		s.activity = activityIdle
	}
}
