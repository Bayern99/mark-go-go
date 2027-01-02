package pigenui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/genui"
)

const (
	GuardVersion = "1"

	guardStatusKey = "mgo-guard"

	defaultGuardGrace = 15 * time.Second
	defaultAbortGrace = 3 * time.Second

	toolAllowlist = "read,write,edit"
)

type Config struct {
	Command      string
	Provider     string
	Model        string
	ThoughtLevel string

	Env []string

	Timeout     time.Duration
	Now         func() time.Time
	Validate    func(context.Context, []byte) error
	BeforeWrite func([]byte) error
	Observe     func(event string, payload any)
	GuardGrace  time.Duration
	AbortGrace  time.Duration
}

func (c Config) guardGrace() time.Duration {
	if c.GuardGrace > 0 {
		return c.GuardGrace
	}
	return defaultGuardGrace
}

func (c Config) abortGrace() time.Duration {
	if c.AbortGrace > 0 {
		return c.AbortGrace
	}
	return defaultAbortGrace
}

func RunGeneration(ctx context.Context, cfg Config, req genui.GenerateRequest, viewPath string, progress func(genui.GenerateProgress) error) error {
	runner := &Runner{cfg: cfg}
	orchestrator := &genui.Orchestrator{
		Runner:            runner,
		Req:               req,
		ViewPath:          viewPath,
		Model:             cfg.Model,
		ThoughtLevel:      cfg.ThoughtLevel,
		Now:               cfg.Now,
		Timeout:           cfg.Timeout,
		Validate:          cfg.Validate,
		BeforeWrite:       cfg.BeforeWrite,
		Observe:           cfg.Observe,
		MaxRepairAttempts: 1,
	}
	err := orchestrator.Run(ctx, progress)
	if closeErr := runner.Close(); closeErr != nil && err == nil {
		err = closeErr
	}
	return err
}

func launchArgs(guardPath string) []string {
	return []string{
		"--mode", "rpc",
		"--no-session",
		"--no-extensions",
		"-e", guardPath,
		"--no-approve",
		"--no-mcp",
		"--no-context-files",
		"--tools", toolAllowlist,
	}
}

func guardEnv(root, token string) []string {
	return []string{
		"MGO_GUARD_ROOT=" + root,
		"MGO_GUARD_OUT=" + filepath.Join(root, "out.json"),
		"MGO_GUARD_TOKEN=" + token,
		"MGO_GUARD_VERSION=" + GuardVersion,
	}
}

func resolvePi(command string, env []string) (string, error) {
	if resolved, ok := fsutil.ResolveExecutable(command, fsutil.WithUserBinPath(env), nil); ok {
		return resolved, nil
	}
	return "", newStartFailure(command, errors.New("the command was not found"))
}

func newStartFailure(command string, err error) *genui.GenError {
	failure := genui.NewFailure(genui.FailAgentNotFound,
		fmt.Sprintf("Could not start Pi with the command %q: %v.", command, err),
		"Install the Pi CLI so `pi` runs in Terminal, or set its full path in Agent settings.")
	return failure
}

func newToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("token-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func piCommand(cfg Config, dir, guardPath, token string) (*exec.Cmd, error) {
	resolved, err := resolvePi(cfg.Command, cfg.Env)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(resolved, launchArgs(guardPath)...)
	cmd.Dir = dir
	cmd.Env = append(fsutil.WithUserBinPath(cfg.Env), guardEnv(dir, token)...)
	return cmd, nil
}

var _ genui.Runner = (*Runner)(nil)
