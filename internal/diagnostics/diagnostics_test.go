package diagnostics_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

func setHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return home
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
	home := setHome(t)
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

	if report.CrashLog.Exists || report.CrashLog.Bytes != 0 {
		t.Fatalf("crash log = %+v, want no crash log", report.CrashLog)
	}
	if !strings.HasPrefix(report.CrashLog.Path, "~/") || strings.Contains(report.CrashLog.Path, home) {
		t.Fatalf("crash log path = %q, want a redacted home folder", report.CrashLog.Path)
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
	home := setHome(t)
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
	home := setHome(t)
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

func offlineReport(t *testing.T, home string) diagnostics.Report {
	t.Helper()
	dir := filepath.Join(home, "Mark Go Go")
	return diagnostics.Offline(diagnostics.OfflineInput{
		UserDataDir: dir,
		Socket:      filepath.Join(dir, "ipc.sock"),
		AppVersion:  "0.9.0",
	})
}

func crashLogPath(t *testing.T, home string) string {
	t.Helper()
	reported := offlineReport(t, home).CrashLog.Path
	if !strings.HasPrefix(reported, "~") {
		t.Fatalf("crash log path = %q, want the home folder written as ~", reported)
	}
	rel := strings.TrimLeft(strings.TrimPrefix(reported, "~"), `/\`)
	return filepath.Join(home, filepath.FromSlash(rel))
}

func TestOfflineReportDescribesTheCrashLogWithoutItsText(t *testing.T) {
	const text = "panic: report frame 4242\n"
	cases := []struct {
		name     string
		write    bool
		text     string
		modified time.Time
	}{
		{name: "absent"},
		{name: "empty", write: true, modified: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)},
		{name: "written", write: true, text: text, modified: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			home := setHome(t)
			path := crashLogPath(t, home)
			if tt.write {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tt.text), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, tt.modified, tt.modified); err != nil {
					t.Fatal(err)
				}
			}

			report := offlineReport(t, home)
			if got := report.CrashLog.Exists; got != tt.write {
				t.Fatalf("crash log exists = %v, want %v", got, tt.write)
			}
			if got := report.CrashLog.Bytes; got != int64(len(tt.text)) {
				t.Fatalf("crash log bytes = %d, want %d", got, len(tt.text))
			}
			if got := report.CrashLog.ModifiedAt; tt.write == got.IsZero() || !got.Equal(tt.modified) {
				t.Fatalf("crash log modified at = %v, want %v", got, tt.modified)
			}

			encoded := report.JSONText()
			if strings.Contains(encoded, home) || !strings.Contains(encoded, `"crashLog"`) {
				t.Fatalf("report = %s, want the crash log path under a redacted home folder", encoded)
			}
			if tt.text != "" && strings.Contains(encoded, strings.TrimSpace(tt.text)) {
				t.Fatalf("report = %s, want no crash log text", encoded)
			}
		})
	}
}
