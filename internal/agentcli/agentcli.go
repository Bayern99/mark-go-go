package agentcli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/fsutil"
	"github.com/Bayern99/mark-go-go/internal/usererror"
	"github.com/egoist/mygo"
)

const Name = "markgogo"

type State int

const (
	StateAbsent State = iota
	StateInstalled
	StateForeign
)

type Installer struct {
	Source string
	Dir    string
}

func Default() Installer {
	return Installer{Source: shippedSource(), Dir: userBinDir()}
}

func (i Installer) Path() string {
	if strings.TrimSpace(i.Dir) == "" {
		return ""
	}
	return filepath.Join(i.Dir, Name)
}

func (i Installer) Shipped() bool {
	return strings.TrimSpace(i.Source) != "" && isExecutable(i.Source)
}

func (i Installer) State() State {
	path := i.Path()
	if path == "" {
		return StateAbsent
	}
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return StateAbsent
	}
	if err != nil {
		return StateForeign
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		return StateForeign
	}
	target, err := os.Readlink(path)
	if err != nil {
		return StateForeign
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return linkState(target, i.Source)
}

func linkState(target, source string) State {
	if source == "" {
		return StateForeign
	}
	source, err := filepath.Abs(source)
	if err != nil {
		return StateForeign
	}
	target = filepath.Clean(target)
	if target == source {
		return StateInstalled
	}
	contents := filepath.Dir(filepath.Dir(source))
	if filepath.Base(contents) == "Contents" && strings.HasSuffix(filepath.Base(filepath.Dir(contents)), ".app") {
		for _, folder := range []string{"MacOS", "Resources"} {
			if target == filepath.Join(contents, folder, Name) {
				return StateInstalled
			}
		}
	}
	return StateForeign
}

func (i Installer) current() bool {
	target, err := os.Readlink(i.Path())
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(i.Dir, target)
	}
	return fsutil.SameFile(target, i.Source)
}

func (i Installer) Install() error {
	if i.Path() == "" {
		return usererror.New("There is no folder to install the markgogo command in.")
	}
	if !i.Shipped() {
		return usererror.New("This build of Mark Go Go does not carry the markgogo command.")
	}
	state := i.State()
	switch state {
	case StateInstalled:
		if i.current() {
			return nil
		}
	case StateForeign:
		return usererror.Errorf("%s already holds another program. Remove it, then install again.", i.Path())
	}
	if err := os.MkdirAll(i.Dir, 0o755); err != nil {
		return err
	}
	source, err := filepath.Abs(i.Source)
	if err != nil {
		return err
	}
	if state == StateAbsent {
		return os.Symlink(source, i.Path())
	}
	tempDir, err := os.MkdirTemp(i.Dir, ".markgogo-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)
	temp := filepath.Join(tempDir, Name)
	if err := os.Symlink(source, temp); err != nil {
		return err
	}
	if i.State() != StateInstalled {
		return usererror.Errorf("%s changed during installation.", i.Path())
	}
	return os.Rename(temp, i.Path())
}

func (i Installer) Uninstall() error {
	path := i.Path()
	if path == "" {
		return nil
	}
	switch i.State() {
	case StateAbsent:
		return nil
	case StateInstalled:
		return os.Remove(path)
	default:
		return usererror.Errorf("%s is not a link Mark Go Go made, so it is left alone.", path)
	}
}

func userBinDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".local", "bin")
}

func shippedSource() string {
	var candidates []string
	if dir, err := mygo.App.Path(mygo.PathResources); err == nil && dir != "" {
		candidates = append(candidates, filepath.Join(dir, Name))
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), Name))
	}
	for _, candidate := range candidates {
		if isExecutable(candidate) {
			return candidate
		}
	}
	return ""
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
