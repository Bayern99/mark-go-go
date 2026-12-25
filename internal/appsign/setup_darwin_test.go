//go:build darwin

package appsign

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupSigningCreatesAUsableIdentityInATemporaryKeychain(t *testing.T) {
	root := repoRoot(t)
	work := t.TempDir()
	keychain := filepath.Join(work, "mgg-sign.keychain-db")
	password := "temp-keychain-password"
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"))
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"MARKGOGO_SIGN_WORKDIR="+filepath.Join(work, "setup"),
		"MARKGOGO_SIGN_KEEP_WORKDIR=1",
		"MARKGOGO_SIGN_KEYCHAIN="+keychain,
		"MARKGOGO_SIGN_KEYCHAIN_PASSWORD="+password,
		"MARKGOGO_SIGN_P12_PASSWORD=temp-p12-password",
		"TMPDIR="+work,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("setup-signing.sh: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		_ = exec.Command("security", "delete-keychain", keychain).Run()
	})
	text := string(out)
	if !strings.Contains(text, "MARKGOGO_SIGN_IDENTITY=Mark Go Go Local Signing") {
		t.Fatalf("setup output = %s", text)
	}
	if !strings.Contains(text, "MARKGOGO_SIGN_P12<<EOF") {
		t.Fatalf("setup output missing p12 export: %s", text)
	}
	ident := exec.Command("security", "find-identity", "-p", "codesigning", keychain)
	identOut, err := ident.CombinedOutput()
	if err != nil {
		t.Fatalf("find-identity: %v\n%s", err, identOut)
	}
	if !strings.Contains(string(identOut), "Mark Go Go Local Signing") {
		t.Fatalf("temporary keychain identities = %s", identOut)
	}

	app := filepath.Join(work, "Probe.app")
	macos := filepath.Join(app, "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>dev.markgogo.signtest</string>
<key>CFBundleExecutable</key><string>Probe</string>
<key>CFBundleName</key><string>Probe</string>
</dict></plist>
`), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("/bin/echo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macos, "Probe"), src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := SignApp(app, Options{Identity: "Mark Go Go Local Signing", Keychain: keychain}); err != nil {
		t.Fatal(err)
	}
	dr1, err := exec.Command("codesign", "-dr", "-", app).CombinedOutput()
	if err != nil {
		t.Fatalf("codesign -dr: %v\n%s", err, dr1)
	}
	src, err = os.ReadFile("/bin/ls")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macos, "Probe"), src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := SignApp(app, Options{Identity: "Mark Go Go Local Signing", Keychain: keychain}); err != nil {
		t.Fatal(err)
	}
	dr2, err := exec.Command("codesign", "-dr", "-", app).CombinedOutput()
	if err != nil {
		t.Fatalf("codesign -dr: %v\n%s", err, dr2)
	}
	if string(dr1) != string(dr2) {
		t.Fatalf("designated requirement changed across rebuilds:\n%s\n%s", dr1, dr2)
	}
	if !strings.Contains(string(dr1), "certificate leaf") {
		t.Fatalf("designated requirement = %s", dr1)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "scripts", "setup-signing.sh")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("repository root not found")
		}
		dir = parent
	}
}
