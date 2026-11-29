package genui

import "context"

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
