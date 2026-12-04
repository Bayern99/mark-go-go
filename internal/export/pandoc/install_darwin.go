//go:build darwin

package pandoc

const InstallCommand = "brew install pandoc"

func defaultSearchDirs() []string {
	return []string{"/opt/homebrew/bin", "/usr/local/bin"}
}
