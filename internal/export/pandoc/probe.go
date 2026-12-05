package pandoc

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
)

const InstallGuideURL = "https://pandoc.org/installing.html"

var versionPattern = regexp.MustCompile(`^pandoc\s+(\d+)\.(\d+)(?:\.(\d+))?`)
var commandContext = exec.CommandContext
var resolveExecutable = fsutil.ResolveExecutable
var userHomeDir = os.UserHomeDir

type Failure string

const (
	FailureNotAbsolute Failure = "not-absolute"
	FailureUnavailable Failure = "unavailable"
	FailureNotRegular  Failure = "not-regular"
	FailureNotFound    Failure = "not-found"
	FailureNotRunning  Failure = "not-running"
	FailureUnparsable  Failure = "unparsable"
	FailureOutdated    Failure = "outdated"
)

type Status struct {
	Available   bool
	Path        string
	Version     string
	Error       string
	Failure     Failure
	Detail      string
	InstallHint string
}

func InstallAdvice() string {
	if InstallCommand != "" {
		return "Install with " + InstallCommand + ", or download it from " + InstallGuideURL + "."
	}
	return "Download it from " + InstallGuideURL + "."
}

func Probe(ctx context.Context, configuredPath string, extraDirs ...[]string) Status {
	installHint := InstallCommand
	if installHint == "" {
		installHint = InstallGuideURL
	}
	status := Status{Path: strings.TrimSpace(configuredPath), InstallHint: installHint}
	if status.Path != "" {
		if !filepath.IsAbs(status.Path) {
			status.Error = "Configured Pandoc path must be an absolute path."
			status.Failure = FailureNotAbsolute
			return status
		}
		info, err := os.Stat(status.Path)
		if err != nil {
			status.Error = fmt.Sprintf("Configured Pandoc path is unavailable: %v", err)
			status.Failure = FailureUnavailable
			status.Detail = err.Error()
			return status
		}
		if !info.Mode().IsRegular() {
			status.Error = "Configured Pandoc path is not a regular file."
			status.Failure = FailureNotRegular
			return status
		}
	} else {
		dirs := defaultSearchDirs()
		for _, extra := range extraDirs {
			dirs = append(dirs, extra...)
		}
		if home, err := userHomeDir(); err == nil && home != "" {
			dirs = append(dirs, filepath.Join(home, ".nix-profile", "bin"))
		}
		path, ok := resolveExecutable("pandoc", nil, dirs)
		if !ok {
			status.Error = "Pandoc 2.15.0 or later was not found."
			status.Failure = FailureNotFound
			return status
		}
		status.Path = path
	}
	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := commandContext(probeCtx, status.Path, "--version").Output()
	if err != nil {
		status.Error = fmt.Sprintf("Could not run pandoc --version: %v", err)
		status.Failure = FailureNotRunning
		status.Detail = err.Error()
		return status
	}
	firstLine, _, _ := strings.Cut(strings.ReplaceAll(string(output), "\r\n", "\n"), "\n")
	major, minor, _, version, ok := parseVersion(firstLine)
	if !ok {
		status.Error = "Could not parse the Pandoc version."
		status.Failure = FailureUnparsable
		return status
	}
	status.Version = version
	if major < 2 || major == 2 && minor < 15 {
		status.Error = fmt.Sprintf("Pandoc %s is too old; version 2.15.0 or later is required.", version)
		status.Failure = FailureOutdated
		return status
	}
	status.Available = true
	return status
}

func parseVersion(line string) (major, minor, patch int, version string, ok bool) {
	match := versionPattern.FindStringSubmatch(strings.TrimSpace(line))
	if match == nil {
		return 0, 0, 0, "", false
	}
	major, err1 := strconv.Atoi(match[1])
	minor, err2 := strconv.Atoi(match[2])
	if match[3] != "" {
		patch, _ = strconv.Atoi(match[3])
	}
	if err1 != nil || err2 != nil {
		return 0, 0, 0, "", false
	}
	version = fmt.Sprintf("%d.%d", major, minor)
	if match[3] != "" {
		version = fmt.Sprintf("%s.%d", version, patch)
	}
	return major, minor, patch, version, true
}
