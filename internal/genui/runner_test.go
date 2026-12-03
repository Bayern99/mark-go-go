package genui

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestModelProbeResultClassifiesReadiness(t *testing.T) {
	nonempty := ModelCatalog{Models: []ModelOption{{ID: "model-a"}}}
	empty := ModelCatalog{Models: []ModelOption{}}
	for _, tt := range []struct {
		name    string
		backend string
		probe   ProbeResult
		catalog ModelCatalog
		err     error
		want    AgentStatus
	}{
		{name: "ACP models", backend: BackendCodex, probe: ProbeResult{Status: AgentUnknown}, catalog: nonempty, want: AgentReady},
		{name: "ACP empty", backend: BackendCodex, probe: ProbeResult{Status: AgentUnknown}, catalog: empty, want: AgentUnknown},
		{name: "Pi empty", backend: BackendPi, probe: ProbeResult{Status: AgentReady}, catalog: empty, want: AgentLoginRequired},
		{name: "models do not override login", backend: BackendCodex, probe: ProbeResult{Status: AgentLoginRequired}, catalog: nonempty, want: AgentLoginRequired},
		{name: "authentication error", backend: BackendCustom, probe: ProbeResult{Status: AgentUnknown}, err: NewFailure(FailAuthRequired, "Sign in.", ""), want: AgentLoginRequired},
		{name: "canceled list leaves Pi unverified", backend: BackendPi, probe: ProbeResult{Status: AgentReady}, err: context.Canceled, want: AgentUnknown},
		{name: "timed out list leaves Pi unverified", backend: BackendPi, probe: ProbeResult{Status: AgentReady}, err: context.DeadlineExceeded, want: AgentUnknown},
		{name: "failed list leaves Pi unverified", backend: BackendPi, probe: ProbeResult{Status: AgentReady}, err: errors.New("network unreachable"), want: AgentUnknown},
		{name: "unread list leaves Pi unverified", backend: BackendPi, probe: ProbeResult{Status: AgentReady}, catalog: ModelCatalog{}, want: AgentUnknown},
		{name: "canceled list keeps a known login need", backend: BackendCodex, probe: ProbeResult{Status: AgentLoginRequired}, err: context.Canceled, want: AgentLoginRequired},
		{name: "unread list stays unverified", backend: BackendCustom, probe: ProbeResult{Status: AgentUnknown}, catalog: ModelCatalog{}, want: AgentUnknown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := ModelProbeResult(tt.backend, tt.probe, tt.catalog, tt.err)
			if got.Status != tt.want {
				t.Fatalf("status = %q, want %q", got.Status, tt.want)
			}
		})
	}
}

func TestGenerationProbeResultOnlyChangesDependencyFailures(t *testing.T) {
	ready := ProbeResult{Status: AgentReady}
	for _, tt := range []struct {
		name string
		err  error
		want AgentStatus
	}{
		{name: "missing command", err: NewFailure(FailAgentNotFound, "Missing.", ""), want: AgentMissing},
		{name: "login", err: NewFailure(FailAuthRequired, "Sign in.", ""), want: AgentLoginRequired},
		{name: "cancel", err: NewFailure(FailCancelled, "Canceled.", ""), want: AgentReady},
		{name: "timeout", err: NewFailure(FailTimeout, "Timed out.", ""), want: AgentReady},
		{name: "invalid output", err: NewFailure(FailInvalidOutput, "Invalid.", ""), want: AgentReady},
		{name: "ordinary failure", err: errors.New("boom"), want: AgentReady},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := GenerationProbeResult(ready, tt.err); got.Status != tt.want {
				t.Fatalf("status = %q, want %q", got.Status, tt.want)
			}
		})
	}
}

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
