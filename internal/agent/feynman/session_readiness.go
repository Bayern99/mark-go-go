package feynman

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/usererror"
)

func readAvailableModels(s *researchSession) ([]ResearchModel, error) {
	var raw json.RawMessage
	if err := s.rpc.Call("get_available_models", nil, &raw); err != nil {
		return nil, err
	}
	var resp struct {
		Models []ResearchModel `json:"models"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &resp) != nil || resp.Models == nil {
		return nil, usererror.New("Feynman returned no model list.")
	}
	return resp.Models, nil
}

func (h *ResearchManager) SessionReadiness(root string) readiness.Readiness {
	root = fsutil.CanonicalPath(root)
	h.mu.Lock()
	s := h.sessions[root]
	var models []ResearchModel
	var modelsErr error
	checked := false
	if s != nil {
		models = slices.Clone(s.models)
		modelsErr = s.modelsErr
		checked = s.modelsChecked
	}
	h.mu.Unlock()
	if !checked {
		return readiness.Readiness{}
	}
	result := readiness.Readiness{
		Dependency: "Feynman CLI",
		CheckedAt:  time.Now(),
	}
	switch {
	case modelsErr != nil:
		result.State = readiness.Unverified
		result.Detail = "Feynman is connected, but its model list could not be read."
	case len(models) == 0:
		result.State = readiness.NeedsLogin
		result.Detail = "Feynman is connected, but it reports no available models."
		result.Action = &readiness.Action{Label: "Run Setup in Terminal"}
	default:
		result.State = readiness.Ready
		result.Detail = fmt.Sprintf("Feynman is connected and reports %d models.", len(models))
	}
	return result
}
