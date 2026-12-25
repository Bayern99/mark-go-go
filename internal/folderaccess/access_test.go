package folderaccess

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestProbeListsDocumentsAndDownloads(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"Documents", "Downloads", "Desktop"} {
		if err := os.Mkdir(filepath.Join(home, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, name, "marker"), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var visited []string
	orig := listDir
	listDir = func(path string) error {
		visited = append(visited, path)
		return orig(path)
	}
	t.Cleanup(func() { listDir = orig })
	Probe(func() (string, error) { return home, nil })
	want := []string{filepath.Join(home, "Documents"), filepath.Join(home, "Downloads")}
	if len(visited) != len(want) {
		t.Fatalf("visited = %v, want %v", visited, want)
	}
	for i, path := range want {
		if visited[i] != path {
			t.Fatalf("visited = %v, want %v", visited, want)
		}
	}
	for _, name := range []string{"Documents", "Downloads", "Desktop"} {
		if _, err := os.Stat(filepath.Join(home, name, "marker")); err != nil {
			t.Fatalf("%s was disturbed: %v", name, err)
		}
	}
}

func TestProbeContinuesAfterPermissionError(t *testing.T) {
	home := t.TempDir()
	var visited []string
	orig := listDir
	listDir = func(path string) error {
		visited = append(visited, path)
		if filepath.Base(path) == "Documents" {
			return os.ErrPermission
		}
		return nil
	}
	t.Cleanup(func() { listDir = orig })
	Probe(func() (string, error) { return home, nil })
	if len(visited) != 2 {
		t.Fatalf("visited = %v, want Documents then Downloads", visited)
	}
}

func TestStartDoesNothingDuringTests(t *testing.T) {
	if !skip() {
		t.Fatal("folder access must stay idle while tests run")
	}
}

func TestStartDoesNotProbeDuringTests(t *testing.T) {
	called := false
	orig := startProbe
	startProbe = func() { called = true }
	t.Cleanup(func() { startProbe = orig })
	Start()
	if called {
		t.Fatal("Start probed folders during tests")
	}
}

func TestStartProbesAtMostOnce(t *testing.T) {
	started = sync.Once{}
	origSkip := skip
	skip = func() bool { return false }
	t.Cleanup(func() {
		skip = origSkip
		started = sync.Once{}
	})
	calls := 0
	orig := startProbe
	startProbe = func() { calls++ }
	t.Cleanup(func() { startProbe = orig })
	Start()
	Start()
	Start()
	if calls != 1 {
		t.Fatalf("Start probed %d times, want once", calls)
	}
}

func TestFullDiskAccessURLOpensTheSystemPrivacyPane(t *testing.T) {
	if FullDiskAccessURL != "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles" {
		t.Fatalf("url = %q", FullDiskAccessURL)
	}
}
