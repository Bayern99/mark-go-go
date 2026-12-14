//go:build !darwin

package pandoc

const InstallCommand = ""

func defaultSearchDirs() []string {
	return []string{"/opt/homebrew/bin", "/usr/local/bin"}
}
