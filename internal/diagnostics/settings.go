package diagnostics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genui"
)

const (
	settingsFileName    = "settings.json"
	preferencesFileName = "portrait.json"
	pandocPathKey       = "mgo.export.pandocPath"
)

type Settings struct {
	ExternalIPC bool
	GenUI       []GenUIBackend
}

func ReadSettings(dir string) Settings {
	settings := Settings{GenUI: DefaultGenUIBackends()}
	if dir == "" {
		return settings
	}
	data, err := os.ReadFile(filepath.Join(dir, settingsFileName))
	if err != nil {
		return settings
	}
	var stored struct {
		ExternalIPC bool `json:"externalIPC"`
		GenUI       *struct {
			Backends map[string]struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"backends"`
		} `json:"genui"`
		AgentCommand string `json:"agentCommand"`
	}
	if json.Unmarshal(data, &stored) != nil {
		return settings
	}
	settings.ExternalIPC = stored.ExternalIPC
	if stored.GenUI == nil {
		applyLegacyCommand(settings.GenUI, stored.AgentCommand)
		return settings
	}
	for id, backend := range stored.GenUI.Backends {
		id = genui.NormalizeBackendID(id)
		for i := range settings.GenUI {
			if settings.GenUI[i].ID != id {
				continue
			}
			if command := strings.TrimSpace(backend.Command); command != "" {
				settings.GenUI[i].Command = command
			}
			if backend.Args != nil {
				settings.GenUI[i].Args = slices.Clone(backend.Args)
			}
		}
	}
	return settings
}

func DefaultGenUIBackends() []GenUIBackend {
	out := make([]GenUIBackend, 0, len(genui.Backends))
	for _, backend := range genui.Backends {
		out = append(out, GenUIBackend{ID: backend.ID, Name: backend.Name, Command: backend.Command, Args: slices.Clone(backend.Args)})
	}
	return out
}

func applyLegacyCommand(backends []GenUIBackend, line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	for i := range backends {
		if backends[i].ID != genui.BackendAntigravity {
			continue
		}
		if filepath.IsAbs(line) {
			backends[i].Command = line
			return
		}
		command, args := genui.SplitCommand(line)
		backends[i].Command = command
		if len(args) == 0 {
			return
		}
		backends[i].Args = args
		return
	}
}

func PandocPath(dir string) string {
	if dir == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, preferencesFileName))
	if err != nil {
		return ""
	}
	var values map[string]string
	if json.Unmarshal(data, &values) != nil {
		return ""
	}
	return strings.TrimSpace(values[pandocPathKey])
}
