package diagnostics

import (
	"net"
	"strings"
	"time"
)

const socketProbeTimeout = 250 * time.Millisecond

func SocketListening(path string, timeout time.Duration) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	if timeout <= 0 {
		timeout = socketProbeTimeout
	}
	conn, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
