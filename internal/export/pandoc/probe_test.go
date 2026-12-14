package pandoc

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseVersion(t *testing.T) {
	for _, tc := range []struct {
		line                string
		major, minor, patch int
		version             string
		ok                  bool
	}{
		{"pandoc 3.13", 3, 13, 0, "3.13", true},
		{"pandoc 2.15.0\r", 2, 15, 0, "2.15.0", true},
		{"pandoc 2.9.2", 2, 9, 2, "2.9.2", true},
		{"not pandoc", 0, 0, 0, "", false},
	} {
		major, minor, patch, version, ok := parseVersion(tc.line)
		if major != tc.major || minor != tc.minor || patch != tc.patch || version != tc.version || ok != tc.ok {
			t.Errorf("parseVersion(%q) = %d.%d.%d %q %v", tc.line, major, minor, patch, version, ok)
		}
	}
}

func TestInstallAdvice(t *testing.T) {
	advice := InstallAdvice()
	if !strings.Contains(advice, InstallGuideURL) {
		t.Fatalf("InstallAdvice() = %q, want %q", advice, InstallGuideURL)
	}
	if InstallCommand != "" {
		if !strings.Contains(advice, InstallCommand) {
			t.Fatalf("InstallAdvice() = %q, want %q", advice, InstallCommand)
		}
	} else if strings.Contains(advice, "Install with ") {
		t.Fatalf("InstallAdvice() = %q, want download-only guidance", advice)
	}
	wantHint := InstallCommand
	if wantHint == "" {
		wantHint = InstallGuideURL
	}
	if got := Probe(context.Background(), "relative-pandoc-path").InstallHint; got != wantHint {
		t.Fatalf("Probe InstallHint = %q, want %q", got, wantHint)
	}
}

func TestProbeRejectsOldVersion(t *testing.T) {
	installFakeCommand(t)
	status := Probe(context.Background(), os.Args[0])
	if status.Available || status.Version != "2.14.2" || !strings.Contains(status.Error, "2.15.0") {
		t.Fatalf("Probe old version = %+v", status)
	}
}

func TestProbeExplicitInvalidPathDoesNotFallBack(t *testing.T) {
	previousResolve := resolveExecutable
	previousCommand := commandContext
	t.Cleanup(func() {
		resolveExecutable = previousResolve
		commandContext = previousCommand
	})
	resolveCalled := false
	resolveExecutable = func(string, []string, []string) (string, bool) {
		resolveCalled = true
		return os.Args[0], true
	}
	commandContext = func(context.Context, string, ...string) *exec.Cmd {
		t.Fatal("an invalid explicit path reached the command")
		return nil
	}
	status := Probe(context.Background(), filepath.Join(t.TempDir(), "missing-pandoc"))
	if status.Available || resolveCalled || !strings.Contains(status.Error, "Configured Pandoc path") {
		t.Fatalf("Probe invalid explicit path = %+v, resolve called = %v", status, resolveCalled)
	}
	relative := Probe(context.Background(), "pandoc")
	if relative.Available || resolveCalled || !strings.Contains(relative.Error, "absolute path") {
		t.Fatalf("Probe relative explicit path = %+v", relative)
	}
}

func installFakeCommand(t *testing.T) {
	t.Helper()
	scriptPath := filepath.Join(t.TempDir(), "fake-pandoc.sh")
	script := `#!/bin/sh
if [ "$#" -eq 1 ] && [ "$1" = "--version" ]; then
  printf 'pandoc 2.14.2\n'
  exit 0
fi
if [ -n "${MGG_PANDOC_RECORD:-}" ]; then
  printf '%s\n' "$@" > "$MGG_PANDOC_RECORD"
fi
if [ "${MGG_PANDOC_FAIL:-}" = "1" ]; then
  printf '[WARNING] fake warning\nError producing PDF.\nfake exit 99\n' >&2
  exit 99
fi
last=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "-H" ] && [ -n "${MGG_PANDOC_HEADER:-}" ]; then
    cp "$arg" "$MGG_PANDOC_HEADER"
  fi
  if [ "$prev" = "-o" ]; then
    printf 'fake Pandoc output' > "$arg"
  fi
  prev="$arg"
  last="$arg"
done
if [ -n "${MGG_PANDOC_INPUT:-}" ] && [ -n "$last" ]; then
  cp "$last" "$MGG_PANDOC_INPUT"
fi
printf '[WARNING] collected warning\n' >&2
exit 0
`
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	previous := commandContext
	t.Cleanup(func() { commandContext = previous })
	commandContext = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, scriptPath, args...)
	}
}
