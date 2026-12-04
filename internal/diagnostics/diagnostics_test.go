package diagnostics_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/diagnostics"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
)

func writeExecutable(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func findDependency(t *testing.T, report diagnostics.Report, name string) readiness.Readiness {
	t.Helper()
	for _, dependency := range report.Dependencies {
		if dependency.Dependency == name {
			return dependency
		}
	}
	t.Fatalf("report has no %q dependency: %+v", name, report.Dependencies)
	return readiness.Readiness{}
}

func TestRedactHomeReplacesEveryWholeHomePath(t *testing.T) {
	cases := []struct{ home, value, want string }{
		{"/Users/ada", "/Users/ada/.local/bin/pi", "~/.local/bin/pi"},
		{"/Users/ada", "/Users/ada", "~"},
		{"/Users/ada", "/Users/adam/report.md", "/Users/adam/report.md"},
		{"/Users/ada", "/opt/homebrew/bin/pandoc", "/opt/homebrew/bin/pandoc"},
		{"", "/Users/ada/report.md", "/Users/ada/report.md"},
		{"/Users/ada", "", ""},
		{"/Users/ada", "Searched: /Users/ada/.local/bin, /opt/homebrew/bin, /Users/ada/.bun/bin", "Searched: ~/.local/bin, /opt/homebrew/bin, ~/.bun/bin"},
		{"/Users/ada", "Feynman exited: open /Users/ada/.feynman/agent.json: denied", "Feynman exited: open ~/.feynman/agent.json: denied"},
		{"/Users/ada", "copied from /Users/adam/notes and /Users/ada", "copied from /Users/adam/notes and ~"},
		{"/Users/ada", "/srv/Users/ada/bin", "/srv/Users/ada/bin"},
	}
	for _, tt := range cases {
		if got := diagnostics.RedactHome(tt.home, tt.value); got != tt.want {
			t.Errorf("RedactHome(%q, %q) = %q, want %q", tt.home, tt.value, got, tt.want)
		}
	}
}

func TestAppReportMergesSessionEvidenceAndHidesTheHomeFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	agent := filepath.Join(home, ".local", "bin", "custom-acp")
	writeExecutable(t, agent)
	writeExecutable(t, filepath.Join(home, ".local", "bin", "feynman"))
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

	report := diagnostics.App(diagnostics.AppInput{
		AppVersion: "0.9.0",
		ExternalIPC: diagnostics.ExternalIPC{
			Enabled:   true,
			Listening: true,
			Socket:    filepath.Join(home, "Mark Go Go", "ipc.sock"),
		},
		GenUI: []diagnostics.GenUIBackend{{ID: genui.BackendCustom, Name: "Custom ACP", Command: agent}},
		FeynmanSession: readiness.Readiness{
			State:  readiness.NeedsLogin,
			Detail: "Feynman is connected, but it reports no available models.",
			Action: &readiness.Action{Label: "Run Setup in Terminal"},
		},
		Now: now,
	})

	if report.Source != diagnostics.SourceApp {
		t.Fatalf("source = %q, want %q", report.Source, diagnostics.SourceApp)
	}
	if report.AppVersion != "0.9.0" || report.OS != runtime.GOOS || report.Arch != runtime.GOARCH {
		t.Fatalf("report header = %+v", report)
	}
	if !report.GeneratedAt.Equal(now) {
		t.Fatalf("generatedAt = %v, want %v", report.GeneratedAt, now)
	}
	if got, want := report.ExternalIPC.Socket, "~/Mark Go Go/ipc.sock"; got != want {
		t.Fatalf("socket = %q, want %q", got, want)
	}
	if !report.ExternalIPC.Enabled || !report.ExternalIPC.Listening {
		t.Fatalf("external IPC = %+v", report.ExternalIPC)
	}

	feynman := report.Dependencies[0]
	if feynman.Dependency != "Feynman CLI" || feynman.State != readiness.NeedsLogin {
		t.Fatalf("Feynman dependency = %+v", feynman)
	}
	if feynman.Action == nil || feynman.Action.Label != "Run Setup in Terminal" {
		t.Fatalf("Feynman action = %+v", feynman.Action)
	}

	custom := findDependency(t, report, "GenUI Custom ACP")
	if custom.State != readiness.Unverified || custom.Executable != "~/.local/bin/custom-acp" {
		t.Fatalf("Custom ACP dependency = %+v", custom)
	}

	if last := report.Dependencies[len(report.Dependencies)-1]; last.Dependency != "Pandoc" {
		t.Fatalf("last dependency = %+v, want Pandoc", last)
	}
}

func TestOfflineReportReadsFeynmanAndGenUIFromTheSettingsFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "Mark Go Go")
	agent := filepath.Join(home, "bin", "acme-agent")
	writeExecutable(t, agent)
	settings := `{"externalIPC":true,"genui":{"backend":"custom","backends":{"custom":{"command":"` + agent + `","args":["--stdio"]}}}}`
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	report := diagnostics.Offline(diagnostics.OfflineInput{
		UserDataDir: dir,
		Socket:      filepath.Join(dir, "ipc.sock"),
		AppVersion:  "0.9.0",
	})

	if report.Source != diagnostics.SourceOffline {
		t.Fatalf("source = %q, want %q", report.Source, diagnostics.SourceOffline)
	}
	if got, want := report.ExternalIPC.Socket, "~/Mark Go Go/ipc.sock"; got != want {
		t.Fatalf("socket = %q, want %q", got, want)
	}
	if !report.ExternalIPC.Enabled {
		t.Fatalf("external IPC = %+v, want the stored channel enabled", report.ExternalIPC)
	}
	custom := findDependency(t, report, "GenUI Custom ACP")
	if custom.State != readiness.Unverified || custom.Executable != "~/bin/acme-agent" {
		t.Fatalf("Custom ACP dependency = %+v", custom)
	}
	if len(report.Dependencies) < 3 {
		t.Fatalf("dependencies = %+v, want Feynman, GenUI and Pandoc", report.Dependencies)
	}
}

func TestOfflineReportWithoutSettingsOrSocket(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "empty")
	report := diagnostics.Offline(diagnostics.OfflineInput{
		UserDataDir: dir,
		Socket:      filepath.Join(dir, "ipc.sock"),
		AppVersion:  "0.9.0",
	})

	if report.ExternalIPC.Enabled || report.ExternalIPC.Listening {
		t.Fatalf("external IPC = %+v, want a disabled channel", report.ExternalIPC)
	}
	feynman := report.Dependencies[0]
	if feynman.Dependency != "Feynman CLI" || feynman.State == "" {
		t.Fatalf("Feynman dependency = %+v", feynman)
	}
	for _, dependency := range report.Dependencies {
		if dependency.Dependency == "GenUI Custom ACP" {
			t.Fatal("an unconfigured Custom ACP backend is reported as a dependency")
		}
		if dependency.State == "" || dependency.CheckedAt.IsZero() {
			t.Fatalf("dependency %q has no state or check time: %+v", dependency.Dependency, dependency)
		}
	}
}

func TestGenUIDependenciesSkipBackendsWithoutACommand(t *testing.T) {
	dependencies := diagnostics.GenUIDependencies([]diagnostics.GenUIBackend{
		{ID: genui.BackendCustom, Name: "Custom ACP"},
		{ID: genui.BackendPi, Name: "Pi", Command: "pi"},
	})
	if len(dependencies) != 1 || dependencies[0].Dependency != "GenUI Pi" {
		t.Fatalf("dependencies = %+v", dependencies)
	}
}
