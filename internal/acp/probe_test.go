package acp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"

	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/readiness"
)

func probeConfig(t *testing.T, spec fakeSpec, mutate func(*ProbeConfig)) ProbeConfig {
	t.Helper()
	dir := t.TempDir()
	data, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	cfg := ProbeConfig{
		Backend: genui.BackendAntigravity,
		Command: os.Args[0],
		Args:    []string{"acp"},
		Env: append(os.Environ(),
			fakeAgentEnv+"=1",
			fakeSpecEnv+"="+string(data),
			fakeLogEnv+"="+filepath.Join(dir, "fake.log"),
		),
	}
	if mutate != nil {
		mutate(&cfg)
	}
	return cfg
}

func TestCodexReadinessChecksBothExecutablesWithoutStartingThem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses Unix executable permissions")
	}
	home := t.TempDir()
	bin := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	t.Setenv("CODEX_PATH", "")
	marker := filepath.Join(t.TempDir(), "started")
	script := "#!/bin/sh\nprintf started > " + strconv.Quote(marker) + "\n"
	if err := os.WriteFile(filepath.Join(bin, "codex-acp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	wantDirs := []string{
		bin,
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".local", "share", "fnm", "aliases", "default", "bin"),
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".bun", "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
		"/usr/bin",
		"/bin",
	}
	cfg := ProbeConfig{Backend: genui.BackendCodex, Command: "codex-acp"}
	got := CheckReadiness(cfg)
	if got.State != readiness.NotInstalled || !strings.Contains(got.Detail, "codex CLI") || got.Action == nil {
		t.Fatalf("Codex without codex = %+v, want not-installed and the missing codex CLI", got)
	}
	if !slices.Equal(got.SearchedDirs, wantDirs) || got.CheckedAt.IsZero() {
		t.Fatalf("Codex search evidence = %+v, want directories %v and a check time", got, wantDirs)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("path-only readiness started codex-acp: %v", err)
	}

	customDir := t.TempDir()
	customCodex := filepath.Join(customDir, "custom-codex")
	if err := os.WriteFile(customCodex, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_PATH", customCodex)
	got = CheckReadiness(cfg)
	if got.State != readiness.Unverified || got.Executable != filepath.Join(bin, "codex-acp") {
		t.Fatalf("Codex with CODEX_PATH = %+v, want unverified", got)
	}
	if !slices.Equal(got.SearchedDirs, wantDirs) || got.CheckedAt.IsZero() {
		t.Fatalf("CODEX_PATH search evidence = %+v, want directories %v and a check time", got, wantDirs)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("path-only readiness started a Codex executable: %v", err)
	}

	t.Setenv("CODEX_PATH", filepath.Join(customDir, "missing-codex"))
	got = CheckReadiness(cfg)
	if got.State != readiness.NotInstalled || !strings.Contains(got.Detail, "codex CLI") {
		t.Fatalf("Codex with a missing CODEX_PATH = %+v, want not-installed", got)
	}
}

func TestProbeReportsAMissingExecutable(t *testing.T) {
	result, err := Probe(context.Background(), ProbeConfig{Backend: genui.BackendAntigravity, Command: "definitely-not-an-agent-cmd"})
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentMissing || !strings.Contains(result.Hint, "Install the Antigravity CLI") {
		t.Fatalf("probe = %+v, want a missing agent with the install hint", result)
	}
}

func TestProbeRecordsTheVersionAndLeavesLoginUnknown(t *testing.T) {
	cfg := probeConfig(t, fakeSpec{}, nil)
	result, err := Probe(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentUnknown {
		t.Fatalf("status = %q, want unknown: authMethods lists ways to sign in, not that someone did", result.Status)
	}
	if !strings.Contains(result.Version, "fake-agent 1.2.3") || result.Executable == "" {
		t.Fatalf("probe = %+v, want the version and executable", result)
	}
	if result.Hint != "" {
		t.Fatalf("probe hint = %q, want no install advice for an agent that works", result.Hint)
	}
}

func TestProbeSeesADeclaredLoginAndOutdatedAgent(t *testing.T) {
	result, err := Probe(context.Background(), probeConfig(t, fakeSpec{
		Errors: map[string]fakeRPCError{"initialize": {Code: -32000, Message: "Authentication required"}},
	}, nil))
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentLoginRequired {
		t.Fatalf("status = %q, want login-required", result.Status)
	}

	result, err = Probe(context.Background(), probeConfig(t, fakeSpec{
		Errors: map[string]fakeRPCError{"initialize": {Code: -32603, Message: "this adapter needs a newer codex app-server"}},
	}, nil))
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentOutdated || !strings.Contains(strings.ToLower(result.Hint), "update") {
		t.Fatalf("probe = %+v, want agent-outdated with an upgrade hint", result)
	}

	result, err = Probe(context.Background(), probeConfig(t, fakeSpec{
		ProtocolVersion: 2,
	}, nil))
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentOutdated {
		t.Fatalf("status = %q, want agent-outdated for another ACP protocol version", result.Status)
	}
}

func TestProbeDoesNotCallAnInvalidParameterOutdated(t *testing.T) {
	result, err := Probe(context.Background(), probeConfig(t, fakeSpec{
		Errors: map[string]fakeRPCError{"initialize": {Code: -32602, Message: "Invalid params: cwd"}},
	}, nil))
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentFailed {
		t.Fatalf("status = %q, want failed: a plain -32602 says nothing about the version", result.Status)
	}
}

func TestProbeRecordsTheCodexCLIBehindTheAdapter(t *testing.T) {
	cfg := probeConfig(t, fakeSpec{}, func(cfg *ProbeConfig) {
		cfg.Backend = genui.BackendCodex
		cfg.CodexCommand = os.Args[0]
	})
	result, err := Probe(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentUnknown {
		t.Fatalf("probe = %+v, want unknown", result)
	}
	if !strings.Contains(result.Detail, "codex fake-agent 1.2.3") {
		t.Fatalf("detail = %q, want the codex CLI version it actually calls", result.Detail)
	}

	cfg.CodexCommand = "definitely-not-codex"
	result, err = Probe(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentMissing || !strings.Contains(strings.ToUpper(result.Hint), "CODEX_PATH") {
		t.Fatalf("probe = %+v, want the missing codex CLI and its hint", result)
	}
}

func TestListModelsReadsTheStandardOptions(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "fake.log")
	cfg := probeConfig(t, fakeSpec{
		Models:         []string{"gpt-6-sol", "gpt-6-luna"},
		ThoughtValues:  []string{"low", "high"},
		ThoughtCurrent: "high",
		InitialModel:   "gpt-6-sol",
		SessionClose:   true,
	}, func(cfg *ProbeConfig) { cfg.Env = append(cfg.Env, fakeLogEnv+"="+logPath) })
	catalog, err := ListModels(context.Background(), SessionConfig{ProbeConfig: cfg})
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(catalog.Models) != 2 || catalog.Models[0].ID != "gpt-6-sol" || catalog.CurrentModel != "gpt-6-sol" {
		t.Fatalf("catalog = %+v, want the declared models and current one", catalog)
	}
	if len(catalog.ThoughtLevels) != 2 || catalog.ThoughtLevel != "high" {
		t.Fatalf("catalog = %+v, want the current model's effort levels", catalog)
	}
	log := readFakeLog(t, logPath)
	if prompts := logRecv(log, "session/prompt"); len(prompts) != 0 {
		t.Fatalf("session/prompt = %v; refreshing models must not run a turn", prompts)
	}
	if closed := logEntries(log, "session-closed"); len(closed) != 1 {
		t.Fatalf("session/close = %v, want the short-lived session closed", closed)
	}
}

func TestListModelsFallsBackToTheLegacyList(t *testing.T) {
	cfg := probeConfig(t, fakeSpec{
		LegacyModels: true,
		Models:       []string{"gpt-6-sol", "gpt-6-luna"},
		InitialModel: "gpt-6-luna",
	}, nil)
	catalog, err := ListModels(context.Background(), SessionConfig{ProbeConfig: cfg})
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(catalog.Models) != 2 || catalog.Models[1].ID != "gpt-6-luna" || catalog.CurrentModel != "gpt-6-luna" {
		t.Fatalf("catalog = %+v, want the legacy availableModels list", catalog)
	}
}

func TestListModelsDescribesTheSavedModelsEffort(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "fake.log")
	cfg := probeConfig(t, fakeSpec{
		Models:         []string{"gpt-6-sol", "gpt-6-luna"},
		InitialModel:   "gpt-6-astra",
		ThoughtValues:  []string{"low", "high"},
		ThoughtID:      "reasoning_effort",
		ThoughtModels:  []string{"gpt-6-sol"},
		ThoughtCurrent: "low",
		SessionClose:   true,
	}, func(cfg *ProbeConfig) { cfg.Env = append(cfg.Env, fakeLogEnv+"="+logPath) })
	catalog, err := ListModels(context.Background(), SessionConfig{ProbeConfig: cfg, Model: "gpt-6-sol"})
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if catalog.CurrentModel != "gpt-6-sol" {
		t.Fatalf("current model = %q, want the saved one it applied", catalog.CurrentModel)
	}
	if len(catalog.ThoughtLevels) != 2 || catalog.ThoughtLevel != "low" {
		t.Fatalf("catalog = %+v, want the effort levels of the applied model", catalog)
	}
	log := readFakeLog(t, logPath)
	if prompts := logRecv(log, "session/prompt"); len(prompts) != 0 {
		t.Fatalf("session/prompt = %v; refreshing models must not run a turn", prompts)
	}
	sets := logRecv(log, "session/set_config_option")
	if len(sets) != 1 || sets[0]["configId"] != "model" || sets[0]["value"] != "gpt-6-sol" {
		t.Fatalf("set_config_option = %v, want the saved model", sets)
	}
}

func TestListModelsLeavesAnUndeclaredSavedModelAlone(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "fake.log")
	cfg := probeConfig(t, fakeSpec{
		Models:       []string{"gpt-6-sol"},
		InitialModel: "gpt-6-astra",
	}, func(cfg *ProbeConfig) { cfg.Env = append(cfg.Env, fakeLogEnv+"="+logPath) })
	catalog, err := ListModels(context.Background(), SessionConfig{ProbeConfig: cfg, Model: "gpt-6-astra"})
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if catalog.CurrentModel != "gpt-6-astra" {
		t.Fatalf("current model = %q, want the agent's own current model", catalog.CurrentModel)
	}
	if sets := logRecv(readFakeLog(t, logPath), "session/set_config_option"); len(sets) != 0 {
		t.Fatalf("set_config_option = %v; an undeclared value is never written", sets)
	}
}

func TestProbeTreatsAMissingVersionAnswerAsEvidenceOnly(t *testing.T) {
	cfg := probeConfig(t, fakeSpec{}, func(cfg *ProbeConfig) {
		cfg.Env = append(cfg.Env, "MARKGOGO_FAKE_NO_VERSION=1")
	})
	result, err := Probe(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentUnknown {
		t.Fatalf("status = %q, want the working handshake to decide, not the version", result.Status)
	}
	if result.Version != "" || !strings.Contains(result.Detail, "version unknown") {
		t.Fatalf("probe = %+v, want an unknown version in its detail", result)
	}
}

func TestProbeFailsWhenTheCodexCLICannotSayItsVersion(t *testing.T) {
	cfg := probeConfig(t, fakeSpec{}, func(cfg *ProbeConfig) {
		cfg.Backend = genui.BackendCodex
		cfg.CodexCommand = os.Args[0]
		cfg.Env = append(cfg.Env, "MARKGOGO_FAKE_NO_VERSION=1")
	})
	result, err := Probe(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if result.Status != genui.AgentFailed || !strings.Contains(strings.ToLower(result.Hint), "update the codex cli") {
		t.Fatalf("probe = %+v, want a failed codex CLI and its upgrade hint", result)
	}
}

func TestProbeFindsTheInterpreterOfAnExecutableOutsideFinderPATH(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses an env shebang")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin")
	bin := filepath.Join(home, ".local", "share", "fnm", "aliases", "default", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/bin/sh", filepath.Join(bin, "mgg-test-interpreter")); err != nil {
		t.Fatal(err)
	}
	script := `#!/usr/bin/env mgg-test-interpreter
if [ "$1" = --version ]; then
  echo 'fixture 1.0'
else
  read -r request
  printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}'
fi
`
	if err := os.WriteFile(filepath.Join(bin, "mgg-test-acp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Probe(t.Context(), ProbeConfig{Command: "mgg-test-acp"})
	if err != nil || got.Status != genui.AgentUnknown || got.Version != "fixture 1.0" {
		t.Fatalf("probe = %+v, %v", got, err)
	}
}

func TestProbeHonorsAnExpiredContextBeforeInitializing(t *testing.T) {
	cfg := probeConfig(t, fakeSpec{}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Probe(ctx, cfg); !errors.Is(err, context.Canceled) {
		t.Fatalf("probe with cancelled context = %v", err)
	}
}

func TestModelRefreshReadsTheAsynchronousEffectiveOptions(t *testing.T) {
	cfg := probeConfig(t, fakeSpec{
		Models: []string{"model-a", "model-b"}, InitialModel: "model-a",
		ThoughtValues: []string{"low", "high"}, ThoughtID: "reasoning_effort",
		ThoughtCurrent: "low", ThoughtModels: []string{"model-b"},
		BareConfigResponse: true, ConfigUpdate: true,
	}, nil)
	catalog, err := ListModels(t.Context(), SessionConfig{ProbeConfig: cfg, Model: "model-b"})
	if err != nil || catalog.CurrentModel != "model-b" || len(catalog.ThoughtLevels) != 2 {
		t.Fatalf("catalog = %+v, %v", catalog, err)
	}
}

func TestAnEmptyStandardModelOptionDoesNotUseLegacyModels(t *testing.T) {
	options := json.RawMessage(`[{"id":"model","name":"Model","category":"model","type":"select","options":[]}]`)
	legacy := json.RawMessage(`{"currentModelId":"obsolete","availableModels":[{"modelId":"obsolete"}]}`)
	models, current, _, _ := readCatalog(options, legacy)
	if models == nil || len(models) != 0 || current != "" {
		t.Errorf("empty standard option resolved to %v, %q", models, current)
	}
}

func TestModelRefreshReturnsTheAgentsSelectionError(t *testing.T) {
	cfg := probeConfig(t, fakeSpec{
		Models: []string{"model-a", "model-b"}, InitialModel: "model-a",
		Errors: map[string]fakeRPCError{"session/set_config_option": {Code: -32602, Message: "model rejected"}},
	}, nil)
	if _, err := ListModels(t.Context(), SessionConfig{ProbeConfig: cfg, Model: "model-b"}); err == nil || !strings.Contains(err.Error(), "model rejected") {
		t.Fatalf("error = %v, want the agent's rejection", err)
	}
}

func TestCancellingProbeInterruptsAnUnansweredInitialize(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a Unix FIFO")
	}
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	if out, err := exec.Command("mkfifo", ready).CombinedOutput(); err != nil {
		t.Fatalf("make ready signal: %v %s", err, out)
	}
	path := filepath.Join(dir, "agent")
	script := `#!/bin/sh
if [ "$1" = --version ]; then
  echo fixture
  exit
fi
read -r request || exit 1
echo ready > "$READY_FIFO"
read -r more
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := Probe(ctx, ProbeConfig{Command: path, Env: append(os.Environ(), "READY_FIFO="+ready)})
		done <- err
	}()
	signal, err := os.ReadFile(ready)
	if err != nil || string(signal) != "ready\n" {
		t.Fatalf("agent did not receive initialize: %q, %v", signal, err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled initialize returned %v", err)
	}
}
