package diagnostics

import (
	"context"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/acp"
	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/export/pandoc"
	"github.com/Bayern99/mark-go-go/internal/readiness"
)

type GenUIBackend struct {
	ID      string
	Name    string
	Command string
	Args    []string
}

func Dependencies(backends []GenUIBackend, feynmanSession readiness.Readiness, pandocPath string) []readiness.Readiness {
	out := make([]readiness.Readiness, 0, len(backends)+2)
	out = append(out, FeynmanDependency(feynmanSession))
	out = append(out, GenUIDependencies(backends)...)
	out = append(out, PandocDependency(context.Background(), pandocPath))
	return out
}

func FeynmanDependency(session readiness.Readiness) readiness.Readiness {
	result := feynman.CheckReadiness()
	if result.State != readiness.NotInstalled && session.State != "" {
		result.State = session.State
		result.Detail = session.Detail
		result.Action = session.Action
	}
	return result
}

func GenUIDependencies(backends []GenUIBackend) []readiness.Readiness {
	out := make([]readiness.Readiness, 0, len(backends))
	for _, backend := range backends {
		if strings.TrimSpace(backend.Command) == "" {
			continue
		}
		result := acp.CheckReadiness(acp.ProbeConfig{Backend: backend.ID, Command: backend.Command, Args: backend.Args})
		name := strings.TrimSpace(backend.Name)
		if name == "" {
			name = backend.ID
		}
		result.Dependency = "GenUI " + name
		out = append(out, result)
	}
	return out
}

func PandocDependency(ctx context.Context, configuredPath string) readiness.Readiness {
	status := pandoc.Probe(ctx, configuredPath)
	result := readiness.Readiness{
		Dependency: "Pandoc",
		Executable: status.Path,
		Version:    status.Version,
		CheckedAt:  time.Now(),
	}
	switch {
	case status.Available:
		result.State = readiness.Ready
		result.Detail = "Pandoc " + status.Version + " runs."
	case status.Path == "":
		result.State = readiness.NotInstalled
		result.Detail = status.Error
		if pandoc.InstallCommand != "" {
			result.Action = &readiness.Action{
				Label:   pandoc.InstallCommand,
				Command: pandoc.InstallCommand,
				URL:     pandoc.InstallGuideURL,
			}
		} else {
			result.Action = &readiness.Action{Label: "Download Pandoc", URL: pandoc.InstallGuideURL}
		}
	case strings.Contains(status.Error, "too old"):
		result.State = readiness.Outdated
		result.Detail = status.Error
	default:
		result.State = readiness.Broken
		result.Detail = status.Error
	}
	return result
}
