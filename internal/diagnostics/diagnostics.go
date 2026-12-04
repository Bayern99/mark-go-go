package diagnostics

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/readiness"
)

const (
	SourceApp     = "app"
	SourceOffline = "offline"
)

type ExternalIPC struct {
	Enabled   bool   `json:"enabled"`
	Listening bool   `json:"listening"`
	Socket    string `json:"socket,omitempty"`
}

type Report struct {
	Source       string                `json:"source"`
	GeneratedAt  time.Time             `json:"generatedAt"`
	AppVersion   string                `json:"appVersion"`
	OS           string                `json:"os"`
	Arch         string                `json:"arch"`
	ExternalIPC  ExternalIPC           `json:"externalIPC"`
	Dependencies []readiness.Readiness `json:"dependencies"`
}

func (r Report) JSONText() string {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return ""
	}
	return string(data) + "\n"
}

type AppInput struct {
	AppVersion     string
	ExternalIPC    ExternalIPC
	GenUI          []GenUIBackend
	FeynmanSession readiness.Readiness
	PandocPath     string
	Now            time.Time
}

func App(in AppInput) Report {
	return build(SourceApp, in.AppVersion, in.ExternalIPC, Dependencies(in.GenUI, in.FeynmanSession, in.PandocPath), in.Now)
}

type OfflineInput struct {
	UserDataDir string
	Socket      string
	AppVersion  string
	Now         time.Time
}

func Offline(in OfflineInput) Report {
	settings := ReadSettings(in.UserDataDir)
	ipc := ExternalIPC{
		Enabled:   settings.ExternalIPC,
		Listening: SocketListening(in.Socket, 0),
		Socket:    in.Socket,
	}
	return build(SourceOffline, in.AppVersion, ipc, Dependencies(settings.GenUI, readiness.Readiness{}, PandocPath(in.UserDataDir)), in.Now)
}

func build(source, appVersion string, ipc ExternalIPC, dependencies []readiness.Readiness, now time.Time) Report {
	if now.IsZero() {
		now = time.Now()
	}
	home, _ := os.UserHomeDir()
	report := Report{
		Source:       source,
		GeneratedAt:  now,
		AppVersion:   appVersion,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		ExternalIPC:  ipc,
		Dependencies: make([]readiness.Readiness, 0, len(dependencies)),
	}
	report.ExternalIPC.Socket = RedactHome(home, ipc.Socket)
	for _, dependency := range dependencies {
		report.Dependencies = append(report.Dependencies, redactReadiness(home, dependency))
	}
	return report
}

func redactReadiness(home string, dependency readiness.Readiness) readiness.Readiness {
	dependency.Detail = RedactHome(home, dependency.Detail)
	dependency.Executable = RedactHome(home, dependency.Executable)
	if dependency.SearchedDirs != nil {
		dirs := make([]string, 0, len(dependency.SearchedDirs))
		for _, dir := range dependency.SearchedDirs {
			dirs = append(dirs, RedactHome(home, dir))
		}
		dependency.SearchedDirs = dirs
	}
	if dependency.Action != nil {
		action := *dependency.Action
		action.Label = RedactHome(home, action.Label)
		action.Command = RedactHome(home, action.Command)
		action.URL = RedactHome(home, action.URL)
		dependency.Action = &action
	}
	return dependency
}

func RedactHome(home, value string) string {
	home = strings.TrimRight(home, `/\`)
	if value == "" || home == "" {
		return value
	}
	var out strings.Builder
	for rest := value; ; {
		at := strings.Index(rest, home)
		if at < 0 {
			out.WriteString(rest)
			return out.String()
		}
		after := rest[at+len(home):]
		out.WriteString(rest[:at])
		if wholePath(rest[:at], after) {
			out.WriteString("~")
		} else {
			out.WriteString(home)
		}
		rest = after
	}
}

func wholePath(before, after string) bool {
	if before != "" && !strings.ContainsRune(" \t\n\"'(=:,;", rune(before[len(before)-1])) {
		return false
	}
	return after == "" || strings.ContainsRune(`/\ "').,;:`+"\n\t", rune(after[0]))
}
