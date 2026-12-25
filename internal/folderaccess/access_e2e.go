//go:build e2e || readbench

package folderaccess

func init() {
	skipBuild = func() bool { return true }
}
