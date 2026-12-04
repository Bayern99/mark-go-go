package mcp

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/appversion"
	"github.com/Bayern99/mark-go-go/internal/diagnostics"
	"github.com/Bayern99/mark-go-go/internal/ipc"
	"github.com/Bayern99/mark-go-go/internal/readiness"
)

type fakeDiagnostics struct {
	root   string
	report diagnostics.Report
}

func (f *fakeDiagnostics) DiagnosticsReport(root string) diagnostics.Report {
	f.root = root
	return f.report
}

func startExternalWithDiagnostics(t *testing.T, h *socketHarness, bridge DiagnosticsBridge) *ExternalServer {
	t.Helper()
	srv := NewExternalServer(Dependencies{Workspace: h, Diagnostics: bridge})
	t.Cleanup(func() { _ = srv.Close() })
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return srv
}

func TestExternalChannelServesTheAppDiagnosticsReport(t *testing.T) {
	h, root := newSocketHarness(t)
	bridge := &fakeDiagnostics{report: diagnostics.Report{
		Source:      diagnostics.SourceApp,
		GeneratedAt: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC),
		AppVersion:  "0.9.0",
		OS:          "darwin",
		Arch:        "arm64",
		ExternalIPC: diagnostics.ExternalIPC{Enabled: true, Listening: true, Socket: "~/Mark Go Go/ipc.sock"},
		Dependencies: []readiness.Readiness{
			{Dependency: "Feynman CLI", State: readiness.Ready, CheckedAt: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)},
		},
	}}
	srv := startExternalWithDiagnostics(t, h, bridge)
	client, reply := connectExternal(t, srv, root)
	if !reply.OK || reply.Root != root {
		t.Fatalf("hello reply = %+v", reply)
	}

	resp := client.call("server/doctor", nil)
	if resp.Error != nil {
		t.Fatalf("server/doctor protocol error: %+v", resp.Error)
	}
	raw, err := json.Marshal(resp.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report diagnostics.Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report %s: %v", raw, err)
	}
	if report.Source != diagnostics.SourceApp || report.AppVersion != "0.9.0" {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Dependencies) != 1 || report.Dependencies[0].Dependency != "Feynman CLI" {
		t.Fatalf("dependencies = %+v", report.Dependencies)
	}
	if bridge.root != root {
		t.Fatalf("bridge root = %q, want %q", bridge.root, root)
	}
}

func TestExternalChannelRefusesDoctorWithoutADiagnosticsBridge(t *testing.T) {
	h, root := newSocketHarness(t)
	srv := startExternal(t, h)
	client, _ := connectExternal(t, srv, root)

	resp := client.call("server/doctor", nil)
	if resp.Error == nil || resp.Error.Code != errCodeMethodNotFound {
		t.Fatalf("server/doctor without a bridge = %+v", resp)
	}
}

func TestLoopbackClientReadsTheDiagnosticsReport(t *testing.T) {
	h, root := newSocketHarness(t)
	bridge := &fakeDiagnostics{report: diagnostics.Report{
		Source:       diagnostics.SourceApp,
		GeneratedAt:  time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC),
		AppVersion:   "0.9.0",
		OS:           "darwin",
		Arch:         "arm64",
		ExternalIPC:  diagnostics.ExternalIPC{Enabled: true, Listening: true, Socket: "~/Mark Go Go/ipc.sock"},
		Dependencies: []readiness.Readiness{{Dependency: "Feynman CLI", State: readiness.Unverified}},
	}}
	srv := startExternalWithDiagnostics(t, h, bridge)

	client := ipc.Client{SocketPath: srv.SocketPath(), CWD: root, Name: "markgogo-doctor", Version: appversion.Version, Timeout: ipc.DialTimeout}
	result, hello, err := client.CallWithHello("server/doctor", nil)
	if err != nil {
		t.Fatalf("server/doctor: %v", err)
	}
	if hello == nil || hello.AppVersion != appversion.Version {
		t.Fatalf("hello = %+v", hello)
	}
	var report diagnostics.Report
	if err := json.Unmarshal(result, &report); err != nil {
		t.Fatalf("decode report %s: %v", result, err)
	}
	if report.Source != diagnostics.SourceApp || report.ExternalIPC.Socket != "~/Mark Go Go/ipc.sock" {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Dependencies) != 1 || report.Dependencies[0].Dependency != "Feynman CLI" {
		t.Fatalf("dependencies = %+v", report.Dependencies)
	}
}
