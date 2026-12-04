//go:build windows

package pandoc

import (
	"os"
	"path/filepath"
)

const InstallCommand = "winget install --id JohnMacFarlane.Pandoc -e"

func defaultSearchDirs() []string {
	dirs := make([]string, 0, 2)
	for _, env := range []string{os.Getenv("LOCALAPPDATA"), os.Getenv("ProgramFiles")} {
		if env != "" {
			dirs = append(dirs, filepath.Join(env, "Pandoc"))
		}
	}
	return dirs
}
