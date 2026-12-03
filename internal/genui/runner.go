package genui

import (
	"context"
	"slices"
	"time"

	"github.com/Bayern99/mark-go-go/internal/readiness"
)

type AgentStatus string

const (
	AgentReady         AgentStatus = "ready"
	AgentLoginRequired AgentStatus = "login-required"
	AgentUnknown       AgentStatus = "unknown"
	AgentOutdated      AgentStatus = "agent-outdated"
	AgentMissing       AgentStatus = "not-installed"
	AgentFailed        AgentStatus = "failed"
)

type ProbeResult struct {
	Status      AgentStatus `json:"status"`
	Executable  string      `json:"executable,omitempty"`
	Version     string      `json:"version,omitempty"`
	AuthMethods []string    `json:"authMethods,omitempty"`
	Detail      string      `json:"detail,omitempty"`
	Hint        string      `json:"hint,omitempty"`
}

func (r ProbeResult) Readiness(dependency string, searchedDirs []string, checkedAt time.Time) readiness.Readiness {
	var state readiness.State
	switch r.Status {
	case AgentReady:
		state = readiness.Ready
	case AgentLoginRequired:
		state = readiness.NeedsLogin
	case AgentOutdated:
		state = readiness.Outdated
	case AgentMissing:
		state = readiness.NotInstalled
	case AgentFailed:
		state = readiness.Broken
	default:
		state = readiness.Unverified
	}
	result := readiness.Readiness{
		Dependency:   dependency,
		State:        state,
		Detail:       r.Detail,
		SearchedDirs: slices.Clone(searchedDirs),
		Executable:   r.Executable,
		Version:      r.Version,
		CheckedAt:    checkedAt,
	}
	if r.Hint != "" {
		result.Action = &readiness.Action{Label: r.Hint}
	}
	return result
}

func ModelProbeResult(backendID string, probe ProbeResult, catalog ModelCatalog, err error) ProbeResult {
	if err != nil {
		return withoutReadyClaim(GenerationProbeResult(probe, err))
	}
	if catalog.Models == nil {
		return withoutReadyClaim(probe)
	}
	if len(catalog.Models) == 0 {
		if backendID == BackendPi {
			probe.Status = AgentLoginRequired
			probe.Detail = "Pi returned no models. Sign in to a provider, then choose Test & Refresh."
			if backend, ok := BackendByID(BackendPi); ok {
				probe.Hint = backend.LoginHint
			}
		} else {
			probe.Status = AgentUnknown
		}
		return probe
	}
	switch probe.Status {
	case AgentLoginRequired, AgentOutdated, AgentMissing, AgentFailed:
		return probe
	default:
		probe.Status = AgentReady
		return probe
	}
}

func withoutReadyClaim(probe ProbeResult) ProbeResult {
	if probe.Status == AgentReady {
		probe.Status = AgentUnknown
	}
	return probe
}

func GenerationProbeResult(probe ProbeResult, err error) ProbeResult {
	if err == nil {
		return probe
	}
	failure := FailureOf(err)
	switch {
	case failure.Kind == FailAgentNotFound:
		probe.Status = AgentMissing
	case failure.Kind == FailAuthRequired || IsAuthError(0, err.Error()):
		probe.Status = AgentLoginRequired
	}
	return probe
}

type ModelOption struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	Provider string `json:"provider,omitempty"`
}

func (m ModelOption) Key() string {
	if m.Provider == "" {
		return m.ID
	}
	return m.Provider + "\x1f" + m.ID
}

type Choice struct {
	Value string `json:"value"`
	Name  string `json:"name,omitempty"`
}

type ModelCatalog struct {
	Models          []ModelOption `json:"models"`
	CurrentProvider string        `json:"currentProvider,omitempty"`
	CurrentModel    string        `json:"currentModel,omitempty"`
	ThoughtLevels   []Choice      `json:"thoughtLevels,omitempty"`
	ThoughtLevel    string        `json:"thoughtLevel,omitempty"`
}

func (c ModelCatalog) CurrentModelKey() string {
	return ModelOption{ID: c.CurrentModel, Provider: c.CurrentProvider}.Key()
}

type Turn struct {
	Dir          string
	Prompt       string
	Model        string
	ThoughtLevel string
	Progress     func(GenerateProgress) error
}

type TurnResult struct {
	Model string
	Reply string
}

type Runner interface {
	Probe(ctx context.Context) (ProbeResult, error)
	ListModels(ctx context.Context) (ModelCatalog, error)
	ExecuteTurn(ctx context.Context, turn Turn) (TurnResult, error)
	Close() error
}
