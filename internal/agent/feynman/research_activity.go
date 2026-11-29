package feynman

import "errors"

type researchActivity uint8

const (
	activityIdle researchActivity = iota
	activityPrompting
	activityConfiguring
	activitySwitching
)

var researchActivityText = map[researchActivity]struct {
	name    string
	refusal string
}{
	activityIdle:        {"idle", "Wait for the current research operation to finish."},
	activityPrompting:   {"research reply", "Wait for the research reply to finish."},
	activityConfiguring: {"session update", "Wait for Feynman to finish updating the session."},
	activitySwitching:   {"conversation switch", "Wait for the conversation switch to finish."},
}

func (a researchActivity) String() string {
	if text, ok := researchActivityText[a]; ok {
		return text.name
	}
	return researchActivityText[activityIdle].name
}

func (a researchActivity) refusal() error {
	if text, ok := researchActivityText[a]; ok {
		return errors.New(text.refusal)
	}
	return errors.New(researchActivityText[activityIdle].refusal)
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
