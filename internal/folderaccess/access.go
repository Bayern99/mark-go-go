package folderaccess

import (
	"os"
	"path/filepath"
	"testing"
)

var skip = func() bool {
	return testing.Testing()
}

func Start() {
	if skip() {
		return
	}
	go Probe(os.UserHomeDir)
}

func Probe(homeDir func() (string, error)) {
	home, err := homeDir()
	if err != nil || home == "" {
		return
	}
	for _, name := range []string{"Documents", "Downloads", "Desktop"} {
		_, _ = os.ReadDir(filepath.Join(home, name))
	}
}

const FullDiskAccessURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"
