package genui

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestDetectBackendRequiresTheCodexCLI(t *testing.T) {
	customCodex := filepath.Join(t.TempDir(), "custom-codex")
	for _, tt := range []struct {
		name       string
		codexPath  string
		available  []string
		want       string
		wantLookup string
	}{
		{name: "adapter only", available: []string{"codex-acp"}, wantLookup: "codex"},
		{name: "adapter and CLI", available: []string{"codex-acp", "codex"}, want: BackendCodex, wantLookup: "codex"},
		{name: "CODEX_PATH", codexPath: customCodex, available: []string{"codex-acp", customCodex}, want: BackendCodex, wantLookup: customCodex},
		{name: "next installed backend", available: []string{"codex-acp", "pi"}, want: BackendPi, wantLookup: "codex"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CODEX_PATH", tt.codexPath)
			var lookedUp []string
			got := DetectBackend(func(command string) bool {
				lookedUp = append(lookedUp, command)
				return slices.Contains(tt.available, command)
			})
			if got != tt.want {
				t.Fatalf("DetectBackend = %q, want %q", got, tt.want)
			}
			if !slices.Contains(lookedUp, tt.wantLookup) {
				t.Fatalf("DetectBackend lookups = %v, want %q", lookedUp, tt.wantLookup)
			}
		})
	}
}
