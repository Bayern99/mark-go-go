//go:build windows

package pirpc

import "os/exec"

func Configure(_ *exec.Cmd) {}

func Stop(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
