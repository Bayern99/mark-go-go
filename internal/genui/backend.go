package genui

import (
	"os"
	"strings"
)

const (
	BackendCodex           = "codex"
	BackendAntigravity     = "antigravity"
	BackendCustom          = "custom"
	BackendPi              = "pi"
	DefaultACPThoughtLevel = "medium"
)

type Backend struct {
	ID           string
	Name         string
	Command      string
	Args         []string
	LoginCommand string
	LoginArgs    []string
	InstallHint  string
	LoginHint    string
	Ready        bool
}

var Backends = []Backend{
	{
		ID:           BackendCodex,
		Name:         "Codex",
		Command:      "codex-acp",
		LoginCommand: "codex-acp",
		LoginArgs:    []string{"login"},
		InstallHint:  "Install the Codex CLI and codex-acp, then try again.",
		LoginHint:    "Run `codex-acp login` in Terminal, then choose Test & Refresh.",
		Ready:        true,
	},
	{
		ID:           BackendAntigravity,
		Name:         "Antigravity",
		Command:      "agy",
		Args:         []string{"acp"},
		LoginCommand: "agy",
		LoginArgs:    []string{"acp", "--login"},
		InstallHint:  "Install the Antigravity CLI, which provides agy, or set the agent command to its full path.",
		LoginHint:    "Run `agy acp --login` in Terminal, then choose Test & Refresh.",
		Ready:        true,
	},
	{
		ID:          BackendCustom,
		Name:        "Custom ACP",
		InstallHint: "Set the command and arguments of an agent that speaks the Agent Client Protocol over stdio.",
		LoginHint:   "Sign in with the agent's own command in Terminal, then choose Test & Refresh.",
		Ready:       true,
	},
	{
		ID:           BackendPi,
		Name:         "Pi",
		Command:      "pi",
		LoginCommand: "pi",
		LoginArgs:    []string{"auth", "login"},
		InstallHint:  "Install the Pi CLI so `pi` runs in Terminal, or set its full path in Agent settings.",
		LoginHint:    "Choose a model so this app knows its provider, then run `pi auth login <provider>` in Terminal.",
		Ready:        true,
	},
}

var ProbeOrder = []string{BackendCodex, BackendPi, BackendAntigravity}

func OrderedBackends() []Backend {
	ordered := make([]Backend, 0, len(Backends))
	for _, id := range ProbeOrder {
		if backend, ok := BackendByID(id); ok && backend.Ready {
			ordered = append(ordered, backend)
		}
	}
	if backend, ok := BackendByID(BackendCustom); ok && backend.Ready {
		ordered = append(ordered, backend)
	}
	return ordered
}

func BackendByID(id string) (Backend, bool) {
	id = NormalizeBackendID(id)
	for _, b := range Backends {
		if b.ID == id {
			return b, true
		}
	}
	return Backend{}, false
}

func NormalizeBackendID(id string) string {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "":
		return ""
	case "agy", BackendAntigravity:
		return BackendAntigravity
	default:
		return strings.ToLower(strings.TrimSpace(id))
	}
}

func CodexCommand() string {
	if command := strings.TrimSpace(os.Getenv("CODEX_PATH")); command != "" {
		return command
	}
	return "codex"
}

func DetectBackend(resolve func(command string) bool) string {
	if resolve == nil {
		return ""
	}
	for _, id := range ProbeOrder {
		b, ok := BackendByID(id)
		if !ok || !b.Ready || b.Command == "" {
			continue
		}
		if !resolve(b.Command) {
			continue
		}
		if b.ID == BackendCodex && !resolve(CodexCommand()) {
			continue
		}
		return b.ID
	}
	return ""
}

func SplitCommand(line string) (string, []string) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "", nil
	}
	return fields[0], fields[1:]
}

func SplitModelID(id string) (model, effort string) {
	open := strings.LastIndex(id, "[")
	if open <= 0 || !strings.HasSuffix(id, "]") {
		return id, ""
	}
	effort = strings.TrimSpace(id[open+1 : len(id)-1])
	if effort == "" {
		return id, ""
	}
	return id[:open], effort
}
