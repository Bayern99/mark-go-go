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
	t.Setenv("MARKGOGO_SIGN_CN", "")
	t.Setenv("MARKGOGO_SIGN_DAYS", "")
	root := repoRoot(t)
	work := t.TempDir()
	keychain := filepath.Join(work, "mgg-sign.keychain-db")
	password := "temp-keychain-password"
	exportDir := filepath.Join(work, "export")
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"), "--yes")
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
		"MARKGOGO_SIGN_CN=",
		"MARKGOGO_SIGN_DAYS=",
		"MARKGOGO_SIGN_WORKDIR="+filepath.Join(work, "setup"),
		"MARKGOGO_SIGN_KEEP_WORKDIR=1",
		"MARKGOGO_SIGN_KEYCHAIN="+keychain,
		"MARKGOGO_SIGN_KEYCHAIN_PASSWORD="+password,
		"MARKGOGO_SIGN_P12_PASSWORD=temp-p12-password",
		"MARKGOGO_SIGN_EXPORT_DIR="+exportDir,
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
	if strings.Contains(text, "temp-p12-password") || strings.Contains(text, "MARKGOGO_SIGN_P12<<EOF") {
		t.Fatalf("setup output leaked the p12 or password: %s", text)
	}
	p12Path := filepath.Join(exportDir, "markgogo-sign.p12.b64")
	passPath := filepath.Join(exportDir, "markgogo-sign.p12.password")
	if !strings.Contains(text, p12Path) || !strings.Contains(text, passPath) {
		t.Fatalf("setup output missing export paths: %s", text)
	}
	if !strings.Contains(text, "gh secret set MARKGOGO_SIGN_P12 <") || !strings.Contains(text, "gh secret set MARKGOGO_SIGN_P12_PASSWORD <") {
		t.Fatalf("setup output missing secret instructions: %s", text)
	}
	info, err := os.Stat(p12Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("p12 export mode = %o, want 0600", info.Mode().Perm())
	}
	info, err = os.Stat(passPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("password export mode = %o, want 0600", info.Mode().Perm())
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
