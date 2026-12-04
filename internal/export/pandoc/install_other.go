//go:build !darwin && !windows

package pandoc

const InstallCommand = ""

func defaultSearchDirs() []string {
	return []string{"/opt/homebrew/bin", "/usr/local/bin"}
}
