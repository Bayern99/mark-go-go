package pandoc

import (
	"context"
	"path/filepath"
	"testing"
)

func TestProbeSearchesWindowsPandocDirectories(t *testing.T) {
	localAppData := filepath.Join(t.TempDir(), "LocalAppData")
	programFiles := filepath.Join(t.TempDir(), "ProgramFiles")
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("ProgramFiles", programFiles)

	previousResolve := resolveExecutable
	t.Cleanup(func() { resolveExecutable = previousResolve })
	var searchedDirs []string
	resolveExecutable = func(name string, paths, dirs []string) (string, bool) {
		if name != "pandoc" {
			t.Errorf("resolveExecutable name = %q, want pandoc", name)
		}
		searchedDirs = append([]string(nil), dirs...)
		return "", false
	}

	status := Probe(context.Background(), "")
	if status.Available {
		t.Fatalf("Probe unexpectedly found Pandoc: %+v", status)
	}
	seen := make(map[string]bool, len(searchedDirs))
	for _, dir := range searchedDirs {
		seen[dir] = true
	}
	for _, want := range []string{
		filepath.Join(localAppData, "Pandoc"),
		filepath.Join(programFiles, "Pandoc"),
	} {
		if !seen[want] {
			t.Errorf("searched directories = %v, missing %q", searchedDirs, want)
		}
	}
}
