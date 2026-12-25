package folderaccess

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProbeListsDocumentsDownloadsAndDesktop(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"Documents", "Downloads", "Desktop"} {
		if err := os.Mkdir(filepath.Join(home, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, name, "marker"), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	Probe(func() (string, error) { return home, nil })
	for _, name := range []string{"Documents", "Downloads", "Desktop"} {
		if _, err := os.Stat(filepath.Join(home, name, "marker")); err != nil {
			t.Fatalf("%s was disturbed: %v", name, err)
		}
	}
}

func TestStartDoesNothingDuringTests(t *testing.T) {
	if !skip() {
		t.Fatal("folder access must stay idle while tests run")
	}
}

func TestFullDiskAccessURLOpensTheSystemPrivacyPane(t *testing.T) {
	if FullDiskAccessURL != "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles" {
		t.Fatalf("url = %q", FullDiskAccessURL)
	}
}
