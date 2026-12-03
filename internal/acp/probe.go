package acp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/pirpc"
	"github.com/Bayern99/mark-go-go/internal/readiness"
)

const probeTimeout = 20 * time.Second

const versionTimeout = 10 * time.Second

type ProbeConfig struct {
	Backend      string
	Command      string
	Args         []string
	CodexCommand string
	Env          []string
	Timeout      time.Duration
}

type SessionConfig struct {
	ProbeConfig
	Dir          string
	Model        string
	ThoughtLevel string
}

func (c ProbeConfig) backend() (genui.Backend, bool) {
	if c.Backend == "" {
		return genui.Backend{}, false
	}
	return genui.BackendByID(c.Backend)
}

func (c ProbeConfig) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return probeTimeout
}

func CheckReadiness(cfg ProbeConfig) readiness.Readiness {
	backend, _ := cfg.backend()
	resolved := fsutil.ResolveExecutableDetails(cfg.Command, fsutil.WithUserBinPath(cfg.Env), nil)
	searchedDirs := resolved.SearchedDirs
	result := genui.ProbeResult{Status: genui.AgentUnknown, Executable: resolved.Path, Hint: "Check again"}
	if resolved.Path == "" {
		result.Status = genui.AgentMissing
		result.Detail = "Could not find the agent command \"" + cfg.Command + "\"."
		result.Hint = backend.InstallHint
		return result.Readiness(backend.Name, searchedDirs, time.Now())
	}
	if cfg.Backend == genui.BackendCodex {
		codex := fsutil.ResolveExecutableDetails(codexCommand(cfg), fsutil.WithUserBinPath(cfg.Env), nil)
		searchedDirs = appendSearchDirs(searchedDirs, codex.SearchedDirs)
		if codex.Path == "" {
			result.Status = genui.AgentMissing
			result.Detail = "The codex CLI behind codex-acp was not found."
			result.Hint = "Install the Codex CLI, or set CODEX_PATH to its executable, then try again."
			return result.Readiness(backend.Name, searchedDirs, time.Now())
		}
		result.Detail = "The codex-acp and codex executables were found; their runtimes have not been checked."
	} else {
		result.Detail = "The agent executable was found; its runtime has not been checked."
	}
	return result.Readiness(backend.Name, searchedDirs, time.Now())
}

func codexCommand(cfg ProbeConfig) string {
	command := cfg.CodexCommand
	if command == "" {
		command = strings.TrimSpace(os.Getenv("CODEX_PATH"))
	}
	if command == "" {
		return "codex"
	}
	return command
}

func appendSearchDirs(groups ...[]string) []string {
	var dirs []string
	seen := map[string]bool{}
	for _, group := range groups {
		for _, dir := range group {
			if dir == "" || seen[dir] {
				continue
			}
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func Probe(ctx context.Context, cfg ProbeConfig) (genui.ProbeResult, error) {
	backend, _ := cfg.backend()
	result := genui.ProbeResult{Hint: backend.InstallHint}
	ctx, cancel := context.WithTimeout(ctx, cfg.timeout())
	defer cancel()
	if err := ctx.Err(); err != nil {
		return result, err
	}
	resolved, err := resolveAgentCommand(cfg.Command, cfg.Env)
	if err != nil {
		result.Status = genui.AgentMissing
		result.Detail = err.Error()
		return result, nil
	}
	result.Executable = resolved
	env := cfg.Env
	if cfg.Backend == genui.BackendCodex {
		codex := codexCommand(cfg)
		path, err := resolveAgentCommand(codex, cfg.Env)
		if err != nil {
			result.Status = genui.AgentMissing
			result.Detail = "The codex CLI behind codex-acp was not found."
			result.Hint = "Install the Codex CLI, or set CODEX_PATH to its executable, then try again."
			return result, nil
		}
		version, err := runVersion(ctx, path, env)
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if err != nil {
			result.Status = genui.AgentFailed
			result.Detail = "The codex CLI at " + path + " did not answer --version: " + err.Error()
			result.Hint = "Update the Codex CLI, then try again."
			return result, nil
		}
		result.Detail = "codex " + version + " at " + path
	}

	version, versionErr := runVersion(ctx, resolved, env)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	parts := make([]string, 0, 2)
	if versionErr != nil {
		parts = append(parts, "version unknown: "+versionErr.Error())
	} else {
		result.Version = version
		parts = append(parts, version)
	}
	if result.Detail != "" {
		parts = append(parts, result.Detail)
	}
	result.Detail = strings.Join(parts, " · ")

	initialized, err := initialize(ctx, cfg, resolved, env)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil {
		classifyProbeFailure(&result, backend, err)
		return result, nil
	}
	result.AuthMethods = initialized.authMethods()
	if initialized.ProtocolVersion != ProtocolVersion {
		result.Status = genui.AgentOutdated
		result.Detail = strings.TrimSpace(result.Detail + " · speaks ACP protocol version " + strconv.Itoa(initialized.ProtocolVersion) + ", not " + strconv.Itoa(ProtocolVersion))
		result.Hint = outdatedHint(backend)
		return result, nil
	}
	result.Status = genui.AgentUnknown
	result.Hint = ""
	return result, nil
}

func outdatedHint(backend genui.Backend) string {
	if backend.Name != "" {
		return "Update " + backend.Name + ", then choose Test & Refresh."
	}
	return "Update the agent, then choose Test & Refresh."
}

func classifyProbeFailure(result *genui.ProbeResult, backend genui.Backend, err error) {
	message := strings.ToLower(err.Error())
	switch {
	case genui.IsAuthError(0, message):
		result.Status = genui.AgentLoginRequired
		result.Hint = backend.LoginHint
	case mentionsOutdated(message):
		result.Status = genui.AgentOutdated
		result.Hint = outdatedHint(backend)
	default:
		result.Status = genui.AgentFailed
		result.Detail = strings.TrimSpace(result.Detail + " · " + err.Error())
		if backend.LoginHint != "" {
			result.Hint = genui.HintAgentError
		}
	}
}

func mentionsOutdated(message string) bool {
	for _, hint := range []string{
		"app-server", "app server", "incompatible", "unsupported protocol", "protocol version",
		"upgrade", "too old", "requires codex",
	} {
		if strings.Contains(message, hint) {
			return true
		}
	}
	return false
}

type initializedHandshake struct {
	ProtocolVersion   int
	AgentCapabilities []byte
	auth              []byte
}

func (h initializedHandshake) authMethods() []string {
	var methods []struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
	}
	if len(h.auth) == 0 {
		return nil
	}
	if json.Unmarshal(h.auth, &methods) != nil {
		return nil
	}
	ids := make([]string, 0, len(methods))
	for _, m := range methods {
		if id := firstNonEmpty(m.ID, m.Kind); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func initialize(ctx context.Context, cfg ProbeConfig, resolved string, env []string) (initializedHandshake, error) {
	var handshake initializedHandshake
	dir, err := os.MkdirTemp("", "markgogo-probe-")
	if err != nil {
		return handshake, err
	}
	defer os.RemoveAll(dir)
	cmd := pirpc.CommandContext(ctx, resolved, cfg.Args...)
	cmd.Dir = dir
	cmd.Env = fsutil.WithUserBinPath(env)
	agent, err := NewAgent(cmd, fsutil.NewLimitBuffer(4<<10))
	if err != nil {
		return handshake, err
	}
	agent.Start()
	defer agent.Kill()
	var answer struct {
		ProtocolVersion   int             `json:"protocolVersion"`
		AgentCapabilities json.RawMessage `json:"agentCapabilities"`
		AuthMethods       json.RawMessage `json:"authMethods"`
	}
	if err := agent.Call("initialize", acpInitializeParams, &answer); err != nil {
		return handshake, err
	}
	handshake.ProtocolVersion = answer.ProtocolVersion
	handshake.AgentCapabilities = answer.AgentCapabilities
	handshake.auth = answer.AuthMethods
	return handshake, nil
}

func ListModels(ctx context.Context, cfg SessionConfig) (genui.ModelCatalog, error) {
	var catalog genui.ModelCatalog
	ctx, cancel := context.WithTimeout(ctx, cfg.timeout())
	defer cancel()
	if err := ctx.Err(); err != nil {
		return catalog, err
	}
	resolved, err := resolveAgentCommand(cfg.Command, cfg.Env)
	if err != nil {
		return catalog, err
	}
	dir := cfg.Dir
	if dir == "" {
		dir, err = os.MkdirTemp("", "markgogo-models-")
		if err != nil {
			return catalog, err
		}
		defer os.RemoveAll(dir)
	}
	env := cfg.Env
	cmd := pirpc.CommandContext(ctx, resolved, cfg.Args...)
	cmd.Dir = dir
	cmd.Env = fsutil.WithUserBinPath(env)
	agent, err := NewAgent(cmd, fsutil.NewLimitBuffer(4<<10))
	if err != nil {
		return catalog, genui.AgentErrorf("Could not start the agent command %q: %v.", cfg.Command, err)
	}
	updates := newCatalogUpdates()
	agent.SetHandlers(nil, updates.notify, nil)
	agent.Start()
	defer agent.Kill()

	handshake, err := callBounded(ctx, func() (initializedHandshake, error) {
		var answer struct {
			ProtocolVersion   int             `json:"protocolVersion"`
			AgentCapabilities json.RawMessage `json:"agentCapabilities"`
			AuthMethods       json.RawMessage `json:"authMethods"`
		}
		if err := agent.Call("initialize", acpInitializeParams, &answer); err != nil {
			return initializedHandshake{}, err
		}
		return initializedHandshake{
			ProtocolVersion:   answer.ProtocolVersion,
			AgentCapabilities: answer.AgentCapabilities,
			auth:              answer.AuthMethods,
		}, nil
	})
	if err != nil {
		return catalog, modelError(err)
	}
	if handshake.ProtocolVersion != ProtocolVersion {
		return catalog, genui.AgentErrorf("The agent speaks ACP protocol version %d, but this app speaks version %d.", handshake.ProtocolVersion, ProtocolVersion)
	}
	var opened struct {
		SessionID     string          `json:"sessionId"`
		ConfigOptions json.RawMessage `json:"configOptions"`
		Models        json.RawMessage `json:"models"`
	}
	if _, err := callBounded(ctx, func() (struct{}, error) {
		return struct{}{}, agent.Call("session/new", map[string]any{
			"cwd":        dir,
			"mcpServers": []any{},
		}, &opened)
	}); err != nil {
		return catalog, modelError(err)
	}
	options := opened.ConfigOptions
	latest := updates.after(ctx, opened.SessionID, 0, !hasOptions(options) && len(legacyModelValues(opened.Models)) == 0)
	if latest.sequence != 0 {
		options = latest.options
	}
	sequence := latest.sequence
	legacyModel, _ := legacyCurrent(opened.Models)
	if model, _, ok := splitRequestedModel(cfg.Model); ok {
		option, declared := findConfigOptionIn(options, []string{traceModelOption}, []string{traceModelOption})
		switch {
		case declared && slices.Contains(option.values(), model):
			options, sequence, err = setCatalogOption(ctx, agent, updates, opened.SessionID, option.ID, model, options, sequence)
		case !declared:
			legacy := legacyModelValues(opened.Models)
			if !slices.Contains(legacy, model) && slices.Contains(legacy, cfg.Model) {
				model = cfg.Model
			}
			if slices.Contains(legacy, model) && model != legacyModel {
				err = agent.Call("session/set_model", map[string]any{"sessionId": opened.SessionID, "modelId": model}, nil)
				if err == nil {
					legacyModel = model
				}
			}
		}
		if err != nil {
			return catalog, modelError(err)
		}
	}
	if option, ok := findThoughtOption(options); ok && slices.Contains(option.values(), cfg.ThoughtLevel) && cfg.ThoughtLevel != "" {
		options, sequence, err = setCatalogOption(ctx, agent, updates, opened.SessionID, option.ID, cfg.ThoughtLevel, options, sequence)
		if err != nil {
			return catalog, modelError(err)
		}
	}
	if opened.SessionID != "" && agentSupportsSessionClose(handshake.AgentCapabilities) {
		_ = closeSession(ctx, agent, opened.SessionID)
	}
	if err := ctx.Err(); err != nil {
		return catalog, err
	}
	if latest := updates.latest(opened.SessionID); latest.sequence > sequence {
		options = latest.options
	}
	catalog.Models, catalog.CurrentModel, catalog.ThoughtLevels, catalog.ThoughtLevel = readCatalog(options, opened.Models)
	if _, declared := findConfigOptionIn(options, []string{traceModelOption}, []string{traceModelOption}); !declared {
		catalog.CurrentModel = legacyModel
	}
	return catalog, nil
}

func splitRequestedModel(model string) (base, effort string, ok bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		return "", "", false
	}
	base, effort = genui.SplitModelID(model)
	return base, effort, true
}

func setCatalogOption(ctx context.Context, agent *Agent, updates *catalogUpdates, session, id, value string, fallback json.RawMessage, sequence uint64) (json.RawMessage, uint64, error) {
	var answer struct {
		ConfigOptions json.RawMessage `json:"configOptions"`
	}
	if err := agent.Call("session/set_config_option", map[string]any{
		"sessionId": session, "configId": id, "value": value,
	}, &answer); err != nil {
		return nil, sequence, err
	}
	latest := updates.after(ctx, session, sequence, !hasOptions(answer.ConfigOptions))
	if latest.sequence > sequence {
		return latest.options, latest.sequence, nil
	}
	if hasOptions(answer.ConfigOptions) {
		return answer.ConfigOptions, sequence, nil
	}
	return fallback, sequence, ctx.Err()
}

func readCatalog(options, legacy json.RawMessage) (models []genui.ModelOption, current string, thoughtLevels []genui.Choice, thoughtLevel string) {
	if opt, ok := findConfigOptionIn(options, []string{traceModelOption}, []string{traceModelOption}); ok {
		models = make([]genui.ModelOption, 0, len(opt.Options))
		for _, value := range opt.Options {
			id, _ := configString(value.Value)
			if id == "" {
				continue
			}
			models = append(models, genui.ModelOption{ID: id, Name: value.Name})
		}
		if value, ok := opt.current(); ok {
			current, _ = configString(value)
		}
	} else if list := legacyModelValues(legacy); len(list) > 0 {
		for _, id := range list {
			models = append(models, genui.ModelOption{ID: id, Name: id})
		}
		if value, ok := legacyCurrent(legacy); ok {
			current = value
		}
	}
	if opt, ok := findThoughtOption(options); ok {
		for _, value := range opt.Options {
			id, _ := configString(value.Value)
			if id == "" {
				continue
			}
			thoughtLevels = append(thoughtLevels, genui.Choice{Value: id, Name: value.Name})
		}
		if value, ok := opt.current(); ok {
			thoughtLevel, _ = configString(value)
		}
	}
	return models, current, thoughtLevels, thoughtLevel
}

func legacyCurrent(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	var listed struct {
		CurrentModelID string `json:"currentModelId"`
	}
	if json.Unmarshal(raw, &listed) != nil || listed.CurrentModelID == "" {
		return "", false
	}
	return listed.CurrentModelID, true
}

func closeSession(ctx context.Context, agent *Agent, sessionID string) error {
	_, err := callBounded(ctx, func() (struct{}, error) {
		return struct{}{}, agent.Call("session/close", map[string]any{"sessionId": sessionID}, nil)
	})
	return err
}

func callBounded[T any](ctx context.Context, call func() (T, error)) (T, error) {
	type outcome struct {
		value T
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		value, err := call()
		done <- outcome{value, err}
	}()
	select {
	case out := <-done:
		return out.value, out.err
	case <-ctx.Done():
		var zero T
		return zero, genui.ErrCancelled
	}
}

func modelError(err error) error {
	if errors.Is(err, genui.ErrCancelled) {
		return err
	}
	var rpc *RPCError
	if errors.As(err, &rpc) {
		if genui.IsAuthError(rpc.Code, rpc.Message) {
			e := genui.NewFailure(genui.FailAuthRequired, "The agent is not signed in.", "Sign in with the agent's own command in Terminal, then choose Test & Refresh.")
			e.Detail = genui.CutRunes(rpc.Message, genui.MaxDetailRunes)
			return e
		}
		return genui.AgentErrorf("The agent answered with an error: %s", rpc.Message)
	}
	return genui.AgentError(err.Error())
}

func runVersion(ctx context.Context, resolved string, env []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	cmd := pirpc.CommandContext(ctx, resolved, "--version")
	cmd.Env = fsutil.WithUserBinPath(env)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text != "" {
			return "", errors.New(text)
		}
		return "", err
	}
	if text == "" {
		return "", errors.New("it printed no version")
	}
	if line, _, ok := strings.Cut(text, "\n"); ok {
		text = strings.TrimSpace(line)
	}
	return text, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
