package workspace

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/acp"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/hostterm"
	"github.com/Bayern99/mark-go-go/internal/pigenui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/usererror"
)

const genuiProbeTimeout = 30 * time.Second

func (b GenUIBackend) UsableModel() string {
	model := strings.TrimSpace(b.Model)
	if len(b.ModelOptions) > 0 {
		for _, offered := range b.ModelOptions {
			if offered.ID == model && offered.Provider == b.Provider {
				return model
			}
		}
		return ""
	}
	if model == "" || b.Models == nil {
		return model
	}
	for _, offered := range b.Models {
		if offered == model {
			return model
		}
	}
	return ""
}

func (s *Service) genUISettings() Settings {
	if s == nil || s.settings == nil {
		return DefaultSettings()
	}
	return s.settings.get()
}

func (s *Service) genUIProbeConfig(backendID string) (acp.ProbeConfig, error) {
	b, ok := genui.BackendByID(backendID)
	if !ok {
		return acp.ProbeConfig{}, usererror.New("Unknown GenUI backend.")
	}
	settings := s.genUISettings().GenUI.For(b.ID)
	command := strings.TrimSpace(settings.Command)
	if command == "" {
		return acp.ProbeConfig{}, errors.New(b.InstallHint)
	}
	return acp.ProbeConfig{
		Backend: b.ID,
		Command: command,
		Args:    settings.Args,
	}, nil
}

func (s *Service) CheckGenUIReadiness(backendID string) (readiness.Readiness, bool) {
	b, ok := genui.BackendByID(backendID)
	if !ok {
		return readiness.Readiness{}, false
	}
	settings := s.genUISettings().GenUI.For(b.ID)
	if strings.TrimSpace(settings.Command) == "" {
		return readiness.Readiness{}, false
	}
	cfg, err := s.genUIProbeConfig(b.ID)
	if err != nil {
		return readiness.Readiness{}, false
	}
	return acp.CheckReadiness(cfg), true
}

func (s *Service) ProbeGenUI(backendID string) (genui.ProbeResult, error) {
	b, ok := genui.BackendByID(backendID)
	if !ok {
		return genui.ProbeResult{Status: genui.AgentMissing, Detail: "Unknown GenUI backend."}, nil
	}
	if b.ID == genui.BackendPi {
		return s.probePi(s.genUISettings().GenUI.For(b.ID))
	}
	cfg, err := s.genUIProbeConfig(b.ID)
	if err != nil {
		return genui.ProbeResult{Status: genui.AgentMissing, Detail: err.Error(), Hint: b.InstallHint}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), genuiProbeTimeout)
	defer cancel()
	return acp.Probe(ctx, cfg)
}

func (s *Service) RefreshGenUIModels(backendID string) (genui.ModelCatalog, error) {
	if b, ok := genui.BackendByID(backendID); ok && b.ID == genui.BackendPi {
		return s.refreshPi(b.ID, s.genUISettings().GenUI.For(b.ID))
	}
	cfg, err := s.genUIProbeConfig(backendID)
	if err != nil {
		return genui.ModelCatalog{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), genuiProbeTimeout)
	defer cancel()
	settings := s.genUISettings().GenUI.For(backendID)
	catalog, err := acp.ListModels(ctx, acp.SessionConfig{ProbeConfig: cfg, Model: settings.UsableModel(), ThoughtLevel: settings.ThoughtLevel})
	if err != nil {
		return genui.ModelCatalog{}, err
	}
	if s.settings != nil && catalog.Models != nil {
		ids := make([]string, 0, len(catalog.Models))
		for _, model := range catalog.Models {
			ids = append(ids, model.ID)
		}
		if err := s.settings.setModels(backendID, ids); err != nil {
			return catalog, err
		}
	}
	return catalog, nil
}

func (s *Service) ConfirmGenUISelection(id string, choice GenUIBackendPatch) (genui.ModelCatalog, Settings, error) {
	before := s.genUISettings().GenUI.For(id)
	model, provider, effort := before.UsableModel(), before.Provider, before.ThoughtLevel
	if choice.Model != nil {
		model = *choice.Model
		effort = ""
	}
	if choice.Provider != nil {
		provider = *choice.Provider
	}
	if choice.ThoughtLevel != nil {
		effort = *choice.ThoughtLevel
	}

	ctx, cancel := context.WithTimeout(context.Background(), genuiProbeTimeout)
	defer cancel()
	var catalog genui.ModelCatalog
	var err error
	if id == genui.BackendPi {
		cfg := s.piConfig(before)
		cfg.Model, cfg.Provider, cfg.ThoughtLevel = model, provider, effort
		catalog, err = pigenui.ListModels(ctx, cfg)
	} else {
		cfg, configErr := s.genUIProbeConfig(id)
		if configErr != nil {
			return catalog, Settings{}, configErr
		}
		catalog, err = acp.ListModels(ctx, acp.SessionConfig{ProbeConfig: cfg, Model: model, ThoughtLevel: effort})
	}
	if err != nil {
		return catalog, Settings{}, err
	}
	if model != "" && (catalog.CurrentModel != model || id == genui.BackendPi && catalog.CurrentProvider != provider) {
		return catalog, Settings{}, usererror.Errorf("The backend did not confirm the selected model %q.", model)
	}
	if effort != "" && catalog.ThoughtLevel != effort {
		return catalog, Settings{}, usererror.Errorf("The backend did not confirm the selected reasoning effort %q.", effort)
	}
	if choice.Model != nil {
		choice.Model = &catalog.CurrentModel
		choice.Provider = &catalog.CurrentProvider
		choice.ThoughtLevel = &catalog.ThoughtLevel
	}
	if choice.ThoughtLevel != nil {
		choice.ThoughtLevel = &catalog.ThoughtLevel
	}
	if catalog.Models != nil {
		ids := make([]string, 0, len(catalog.Models))
		for _, option := range catalog.Models {
			ids = append(ids, option.ID)
		}
		choice.Models = &ids
		if id == genui.BackendPi {
			choice.ModelOptions = &catalog.Models
		}
	}
	current := s.genUISettings().GenUI.For(id)
	if before.Command != current.Command || !slices.Equal(before.Args, current.Args) ||
		before.Model != current.Model || before.Provider != current.Provider || before.ThoughtLevel != current.ThoughtLevel {
		return catalog, Settings{}, usererror.New("These backend settings changed while the selection was being checked. Try it again.")
	}
	updated, err := s.SetSettings(SettingsPatch{GenUI: &GenUIPatch{Backends: map[string]GenUIBackendPatch{id: choice}}})
	return catalog, updated, err
}

func (s *Service) OpenGenUILogin(backendID string) error {
	b, ok := genui.BackendByID(backendID)
	if !ok {
		return usererror.New("Unknown GenUI backend.")
	}
	if b.LoginCommand == "" {
		return errors.New(b.LoginHint)
	}
	settings := s.genUISettings().GenUI.For(b.ID)
	command := strings.TrimSpace(settings.Command)
	if command == "" {
		command = b.LoginCommand
	}
	args := slices.Clone(b.LoginArgs)
	if b.ID == genui.BackendPi {
		provider := strings.TrimSpace(settings.Provider)
		if provider == "" {
			return errors.New(b.LoginHint)
		}
		args = append(args, provider)
	}
	ctx, cancel := context.WithTimeout(context.Background(), genuiProbeTimeout)
	defer cancel()
	launch := hostterm.CommandLine(command, args...)
	if s.terminal != nil {
		return s.terminal(ctx, launch)
	}
	return hostterm.Open(ctx, launch, nil)
}
