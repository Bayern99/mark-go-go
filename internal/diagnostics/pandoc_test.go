package diagnostics_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/diagnostics"
	"github.com/Bayern99/mark-go-go/internal/readiness"
)

func pandocScript(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pandoc")
	script := "#!/bin/sh\necho 'pandoc " + version + "'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPandocDependencyReportsAReadyVersion(t *testing.T) {
	path := pandocScript(t, "3.1.11")
	dependency := diagnostics.PandocDependency(context.Background(), path)
	if dependency.Dependency != "Pandoc" || dependency.State != readiness.Ready || dependency.Version != "3.1.11" {
		t.Fatalf("dependency = %+v", dependency)
	}
	if dependency.Executable != path {
		t.Fatalf("executable = %q, want %q", dependency.Executable, path)
	}
}

func TestPandocDependencyReportsAnOutdatedVersion(t *testing.T) {
	dependency := diagnostics.PandocDependency(context.Background(), pandocScript(t, "2.9.2"))
	if dependency.State != readiness.Outdated {
		t.Fatalf("dependency = %+v", dependency)
	}
}

func TestPandocDependencyReportsAMissingExecutable(t *testing.T) {
	dependency := diagnostics.PandocDependency(context.Background(), filepath.Join(t.TempDir(), "missing-pandoc"))
	if dependency.State != readiness.Broken || dependency.Detail == "" {
		t.Fatalf("dependency = %+v", dependency)
	}
}
