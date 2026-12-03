package feynman

import (
	"context"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/readiness"
)

func TestResearchSessionReadinessFollowsAvailableModels(t *testing.T) {
	tests := []struct {
		name   string
		models string
		state  readiness.State
		action string
	}{
		{name: "non-empty model list", state: readiness.Ready},
		{name: "empty model list", models: "empty", state: readiness.NeedsLogin, action: "Run Setup in Terminal"},
		{name: "model list error", models: "error", state: readiness.Unverified},
		{name: "missing models field", models: "missing", state: readiness.Unverified},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home, root, data := t.TempDir(), t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("FEYNMAN_HOME", home)
			h := NewResearchManager(fakeWorkspaceLookup{dataDir: data})
			defer h.Close()
			h.command = fixtureCommandWithModels(home, tc.models)
			if err := h.connect(WorkspaceRef{Root: root}, func(ResearchUpdate) {}); err != nil {
				t.Fatalf("connect failed: %v", err)
			}
			got := h.SessionReadiness(root)
			if got.Dependency != "Feynman CLI" || got.State != tc.state || got.Detail == "" {
				t.Fatalf("session readiness = %+v, want %q with a detail", got, tc.state)
			}
			switch {
			case tc.action == "" && got.Action != nil:
				t.Fatalf("session readiness action = %+v, want none", got.Action)
			case tc.action != "" && (got.Action == nil || got.Action.Label != tc.action):
				t.Fatalf("session readiness action = %+v, want %q", got.Action, tc.action)
			}
		})
	}
}

func TestResearchSessionReadinessWithoutASessionIsNotReported(t *testing.T) {
	h := NewResearchManager(fakeWorkspaceLookup{dataDir: t.TempDir()})
	defer h.Close()
	if got := h.SessionReadiness(t.TempDir()); got.State != "" {
		t.Fatalf("readiness without a session = %+v, want no session evidence", got)
	}
}

func TestRefreshingModelsKeepsAMissingModelsFieldUnverified(t *testing.T) {
	home, root, data := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("FEYNMAN_HOME", home)
	h := NewResearchManager(fakeWorkspaceLookup{dataDir: data})
	defer h.Close()
	h.command = fixtureCommandWithModels(home, "missing")
	if err := h.connect(WorkspaceRef{Root: root}, func(ResearchUpdate) {}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	_, _ = h.RefreshModels(context.Background(), root)
	if got := h.SessionReadiness(root); got.State != readiness.Unverified {
		t.Fatalf("readiness after refreshing a reply without a models field = %q, want unverified", got.State)
	}
}
