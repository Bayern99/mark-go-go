package genui

import (
	"slices"
	"testing"
	"time"
)

func TestAgentStatusMapsToReadiness(t *testing.T) {
	checkedAt := time.Date(2026, time.March, 10, 12, 30, 0, 0, time.UTC)
	for _, tt := range []struct {
		name   string
		status AgentStatus
		want   string
	}{
		{name: "ready", status: AgentReady, want: "ready"},
		{name: "unknown", status: AgentUnknown, want: "unverified"},
		{name: "login required", status: AgentLoginRequired, want: "needs-login"},
		{name: "outdated", status: AgentOutdated, want: "outdated"},
		{name: "missing", status: AgentMissing, want: "not-installed"},
		{name: "failed", status: AgentFailed, want: "broken"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			probe := ProbeResult{
				Status:     tt.status,
				Executable: "/opt/tools/codex-acp",
				Version:    "codex-acp 1.13.1",
				Detail:     "probe detail",
				Hint:       "Check again",
			}
			got := probe.Readiness("Codex", []string{"/opt/tools", "/usr/bin"}, checkedAt)
			if string(got.State) != tt.want {
				t.Errorf("state = %q, want %q", got.State, tt.want)
			}
			if got.Dependency != "Codex" || got.Executable != probe.Executable || got.Version != probe.Version || got.Detail != probe.Detail {
				t.Errorf("readiness lost probe evidence: %+v", got)
			}
			if !slices.Equal(got.SearchedDirs, []string{"/opt/tools", "/usr/bin"}) || !got.CheckedAt.Equal(checkedAt) {
				t.Errorf("readiness search metadata = %+v", got)
			}
			if got.Action == nil || got.Action.Label != "Check again" {
				t.Errorf("readiness action = %+v, want the probe hint", got.Action)
			}
		})
	}
}
