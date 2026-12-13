package feynman

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/pirpc"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/usererror"
)

func (h *ResearchManager) profileHome() string {
	return filepath.Join(fsutil.CanonicalPath(h.dataDir), "feynman")
}

func (h *ResearchManager) profileSessionsDir() string {
	return filepath.Join(h.profileHome(), ".feynman", "sessions")
}

func (h *ResearchManager) checkPrivateWorkspace(root, work string) error {
	if h.dataDir == "" {
		return usererror.New("The research data folder is unavailable.")
	}
	dataDir := fsutil.CanonicalPath(h.dataDir)
	if fsutil.FolderContains(root, dataDir) || fsutil.FolderContains(dataDir, root) {
		return usererror.New("Choose a project folder separate from the application data folder.")
	}
	expectedWork := review.WorkDir(dataDir, root)
	for _, dir := range []string{expectedWork, filepath.Join(filepath.Dir(expectedWork), "tmp"), filepath.Join(h.profileHome(), ".feynman", "agent")} {
		if fsutil.CanonicalPath(dir) != dir {
			return usererror.New("The research data folder contains a redirected path.")
		}
	}
	if fsutil.CanonicalPath(work) != expectedWork {
		return usererror.New("Research must run in the application's managed project directory.")
	}
	return nil
}

func (h *ResearchManager) feynmanEnv(cmd *exec.Cmd) []string {
	return feynmanProfileEnv(cmd.Environ(), h.profileHome())
}

func feynmanProfileEnv(env []string, profile string) []string {
	return append(env, "FEYNMAN_HOME="+profile, "PI_CODING_AGENT_DIR="+filepath.Join(profile, ".feynman", "agent"),
		"PI_CODING_AGENT_SESSION_DIR="+filepath.Join(profile, ".feynman", "sessions"))
}

const (
	installFeynmanHint     = "Install Feynman CLI using the installation guide."
	feynmanInstallGuideURL = "https://feynman.is/docs/getting-started/setup"
)

func absoluteSearchPath(env []string) []string {
	return absoluteSearchPathFor(runtime.GOOS, env)
}

func absoluteSearchPathFor(goos string, env []string) []string {
	for i, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok || !fsutil.IsPathEnvKey(goos, key) {
			continue
		}
		var dirs []string
		for _, dir := range filepath.SplitList(value) {
			if filepath.IsAbs(dir) {
				dirs = append(dirs, dir)
			}
		}
		env[i] = key + "=" + strings.Join(dirs, string(os.PathListSeparator))
	}
	return env
}

func CheckReadiness() readiness.Readiness {
	resolved := fsutil.ResolveExecutableDetails("feynman", absoluteSearchPath(fsutil.WithUserBinPath(nil)), nil)
	result := readiness.Readiness{
		Dependency:   "Feynman CLI",
		SearchedDirs: resolved.SearchedDirs,
		Executable:   resolved.Path,
		CheckedAt:    time.Now(),
	}
	if resolved.Path == "" {
		result.State = readiness.NotInstalled
		result.Detail = "The Feynman CLI executable feynman was not found."
		result.Action = &readiness.Action{Label: installFeynmanHint, URL: feynmanInstallGuideURL}
		return result
	}
	result.State = readiness.Unverified
	result.Detail = "The Feynman CLI executable was found; its runtime has not been checked."
	result.Action = &readiness.Action{Label: "Check again"}
	return result
}

func feynmanReadinessError(result readiness.Readiness) error {
	if result.State != readiness.NotInstalled {
		return nil
	}
	return errors.New(result.Detail + " " + installFeynmanHint)
}

func resolveFeynmanExecutable() (string, string, error) {
	if _, err := os.UserHomeDir(); err != nil {
		return "", "", err
	}
	resolved := CheckReadiness()
	if err := feynmanReadinessError(resolved); err != nil {
		return "", "", err
	}
	return resolved.Executable, "PATH=" + strings.Join(resolved.SearchedDirs, string(os.PathListSeparator)), nil
}

func (h *ResearchManager) researchCommand(root, work string) (*exec.Cmd, error) {
	if err := h.checkPrivateWorkspace(root, work); err != nil {
		return nil, err
	}
	feynmanBin, pathEnv, err := resolveFeynmanExecutable()
	if err != nil {
		return nil, err
	}
	canonWork := fsutil.CanonicalPath(work)
	temp := filepath.Join(filepath.Dir(canonWork), "tmp")
	sessions := h.profileSessionsDir()
	if err := h.prepareProfile(canonWork); err != nil {
		return nil, err
	}
	for _, dir := range []string{canonWork, temp, sessions} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	cmd := exec.Command(feynmanBin, "--mode", "rpc", "--session-dir", sessions, "--cwd", canonWork)
	cmd.Dir = canonWork
	cmd.Env = append(h.feynmanEnv(cmd),
		"TMPDIR="+temp,
		pathEnv,
	)
	pirpc.Configure(cmd)
	return cmd, nil
}
