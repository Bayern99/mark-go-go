package diagnostics_test

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/diagnostics"
)

func shortSocketPath(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(os.TempDir(), fmt.Sprintf("mgdiag-%d-%s.sock", os.Getpid(), name))
	t.Cleanup(func() { _ = os.Remove(path) })
	return path
}

func TestSocketListeningFollowsTheSocketFile(t *testing.T) {
	path := shortSocketPath(t, "listening")
	if diagnostics.SocketListening(path, 0) {
		t.Fatal("a path with no socket reports a listening channel")
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	if !diagnostics.SocketListening(path, 0) {
		t.Fatal("a bound socket reports no listening channel")
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if diagnostics.SocketListening(path, 0) {
		t.Fatal("a closed socket still reports a listening channel")
	}
	if diagnostics.SocketListening("", 0) {
		t.Fatal("an empty path reports a listening channel")
	}
}

func TestOfflineReportSeesTheListeningChannel(t *testing.T) {
	path := shortSocketPath(t, "offline")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	report := diagnostics.Offline(diagnostics.OfflineInput{
		UserDataDir: t.TempDir(),
		Socket:      path,
		AppVersion:  "0.9.0",
	})
	if !report.ExternalIPC.Listening {
		t.Fatalf("external IPC = %+v, want a listening channel", report.ExternalIPC)
	}
	if report.ExternalIPC.Enabled {
		t.Fatalf("external IPC = %+v, want the stored channel off", report.ExternalIPC)
	}
}
