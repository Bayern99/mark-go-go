package folderaccess

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/egoist/mygo"
)

const FullDiskAccessURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"

var skipBuild = func() bool { return false }

var listDir = probeDir

var probe = Probe

var startProbe = func() {
	go func() {
		defer close(probeDone)
		probe(os.UserHomeDir)
	}()
}

var skip = func() bool {
	if skipBuild() || testing.Testing() {
		return true
	}
	if runtime.GOOS != "darwin" {
		return true
	}
	if mygo.IsDev() || !mygo.App.IsPackaged() {
		return true
	}
	return false
}

var started sync.Once

var probeDone = make(chan struct{})

func NeedsWait() bool {
	return !skip()
}

func Start() {
	if skip() {
		return
	}
	started.Do(startProbe)
}

func Wait() {
	if skip() {
		return
	}
	Start()
	<-probeDone
}

func Probe(homeDir func() (string, error)) {
	home, err := homeDir()
	if err != nil || home == "" {
		return
	}
	for _, name := range []string{"Documents", "Downloads"} {
		_ = listDir(filepath.Join(home, name))
	}
}

func probeDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	if err == io.EOF {
		return nil
	}
	return err
}
