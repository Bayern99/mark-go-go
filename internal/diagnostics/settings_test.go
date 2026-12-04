package diagnostics_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/diagnostics"
	"github.com/Bayern99/mark-go-go/internal/genui"
)

func backend(t *testing.T, settings diagnostics.Settings, id string) diagnostics.GenUIBackend {
	t.Helper()
	for _, backend := range settings.GenUI {
		if backend.ID == id {
			return backend
		}
	}
	t.Fatalf("settings have no %q backend", id)
	return diagnostics.GenUIBackend{}
}

func TestReadSettingsDefaultsWithoutAFile(t *testing.T) {
	settings := diagnostics.ReadSettings(t.TempDir())
	if settings.ExternalIPC {
		t.Fatal("external IPC is on without a settings file")
	}
	if got := backend(t, settings, genui.BackendCodex); got.Command != "codex-acp" {
		t.Fatalf("Codex command = %q", got.Command)
	}
	if got := backend(t, settings, genui.BackendAntigravity); got.Command != "agy" || len(got.Args) != 1 || got.Args[0] != "acp" {
		t.Fatalf("Antigravity = %+v", got)
	}
	if got := backend(t, settings, genui.BackendCustom); got.Command != "" {
		t.Fatalf("Custom ACP command = %q, want none", got.Command)
	}
}

func TestReadSettingsKeepsStoredCommandsAndArguments(t *testing.T) {
	dir := t.TempDir()
	settings := `{"externalIPC":true,"agentCommand":"ignored","genui":{"backend":"pi","backends":{"pi":{"command":"/opt/pi","args":["--mode","rpc"]},"custom":{"command":"acme","args":[]}}}}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}

	read := diagnostics.ReadSettings(dir)
	if !read.ExternalIPC {
		t.Fatal("external IPC is off after it was stored as on")
	}
	pi := backend(t, read, genui.BackendPi)
	if pi.Command != "/opt/pi" || len(pi.Args) != 2 || pi.Args[1] != "rpc" {
		t.Fatalf("Pi = %+v", pi)
	}
	custom := backend(t, read, genui.BackendCustom)
	if custom.Command != "acme" || len(custom.Args) != 0 {
		t.Fatalf("Custom ACP = %+v", custom)
	}
	codex := backend(t, read, genui.BackendCodex)
	if codex.Command != "codex-acp" {
		t.Fatalf("Codex command = %q, want the default", codex.Command)
	}
}

func TestReadSettingsMigratesTheLegacyAgentCommand(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"agentCommand":"acme acp --stdio","model":"m"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	agy := backend(t, diagnostics.ReadSettings(dir), genui.BackendAntigravity)
	if agy.Command != "acme" || len(agy.Args) != 2 || agy.Args[1] != "--stdio" {
		t.Fatalf("Antigravity = %+v", agy)
	}
}

func TestReadSettingsMigratesAnAbsoluteLegacyCommand(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"agentCommand":"/opt/bin/agy"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	agy := backend(t, diagnostics.ReadSettings(dir), genui.BackendAntigravity)
	if agy.Command != "/opt/bin/agy" || len(agy.Args) != 1 || agy.Args[0] != "acp" {
		t.Fatalf("Antigravity = %+v", agy)
	}
}

func TestReadSettingsIgnoresBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := diagnostics.ReadSettings(dir)
	if settings.ExternalIPC {
		t.Fatal("a broken settings file turned external IPC on")
	}
	if got := backend(t, settings, genui.BackendPi); got.Command != "pi" {
		t.Fatalf("Pi command = %q", got.Command)
	}
}

func TestPandocPathReadsThePreferenceFile(t *testing.T) {
	dir := t.TempDir()
	if got := diagnostics.PandocPath(dir); got != "" {
		t.Fatalf("PandocPath without a file = %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "portrait.json"), []byte(`{"mgo.export.pandocPath":" /opt/pandoc "}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := diagnostics.PandocPath(dir); got != "/opt/pandoc" {
		t.Fatalf("PandocPath = %q", got)
	}
}
