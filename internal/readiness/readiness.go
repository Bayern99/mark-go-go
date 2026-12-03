package readiness

import "time"

type State string

const (
	Checking     State = "checking"
	Ready        State = "ready"
	Unverified   State = "unverified"
	NotInstalled State = "not-installed"
	NeedsLogin   State = "needs-login"
	Outdated     State = "outdated"
	Broken       State = "broken"
)

type Action struct {
	Label        string `json:"label"`
	Command      string `json:"command,omitempty"`
	URL          string `json:"url,omitempty"`
	SettingsPage string `json:"settingsPage,omitempty"`
}

type Readiness struct {
	Dependency   string    `json:"dependency"`
	State        State     `json:"state"`
	Detail       string    `json:"detail,omitempty"`
	SearchedDirs []string  `json:"searchedDirs,omitempty"`
	Executable   string    `json:"executable,omitempty"`
	Version      string    `json:"version,omitempty"`
	CheckedAt    time.Time `json:"checkedAt"`
	Action       *Action   `json:"action,omitempty"`
}
