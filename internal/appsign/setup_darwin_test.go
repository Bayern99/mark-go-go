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
	restoreUserKeychains(t)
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
	if !userKeychainListContains(t, keychain) {
		t.Fatalf("temporary keychain %s is not on the user search list: %s", keychain, userKeychainList(t))
	}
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

	shaLine := ""
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "MARKGOGO_SIGN_IDENTITY_SHA1=") {
			shaLine = strings.TrimPrefix(line, "MARKGOGO_SIGN_IDENTITY_SHA1=")
		}
	}
	if shaLine == "" {
		t.Fatalf("setup output missing SHA-1: %s", text)
	}
	fp, err := exec.Command("openssl", "x509", "-in", filepath.Join(work, "setup", "signing.crt"), "-noout", "-fingerprint", "-sha1").CombinedOutput()
	if err != nil {
		t.Fatalf("fingerprint: %v\n%s", err, fp)
	}
	wantSHA := strings.ReplaceAll(strings.TrimSpace(strings.SplitN(string(fp), "=", 2)[1]), ":", "")
	if shaLine != wantSHA {
		t.Fatalf("printed SHA-1 = %s, cert SHA-1 = %s", shaLine, wantSHA)
	}

	if err := exec.Command("security", "unlock-keychain", "-p", password, keychain).Run(); err != nil {
		t.Fatal(err)
	}
	stolen := filepath.Join(work, "stolen.p12")
	export := exec.Command("security", "export", "-k", keychain, "-t", "identities", "-f", "pkcs12", "-P", "attacker123", "-o", stolen)
	exportOut, exportErr := export.CombinedOutput()
	if exportErr == nil {
		t.Fatalf("security export succeeded for a non-extractable key:\n%s", exportOut)
	}
	if _, err := os.Stat(stolen); err == nil {
		t.Fatal("security export wrote a PKCS#12 file")
	}
}

func TestSetupSigningRefusesASecondIdentityWithTheSameName(t *testing.T) {
	root, work, keychain, password, exportDir := setupSigningEnv(t)
	runSetupSigning(t, root, work, keychain, password, exportDir)
	cmd := setupSigningCmd(root, work, keychain, password, exportDir)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("second setup succeeded:\n%s", out)
	}
	text := string(out)
	if !strings.Contains(text, "already exists") || !strings.Contains(text, "--import") || !strings.Contains(text, "folder permission again") {
		t.Fatalf("refusal = %s", text)
	}
	identOut, err := exec.Command("security", "find-identity", "-p", "codesigning", keychain).CombinedOutput()
	if err != nil {
		t.Fatalf("find-identity: %v\n%s", err, identOut)
	}
	if strings.Count(string(identOut), "Mark Go Go Local Signing") != 1 {
		t.Fatalf("identities = %s", identOut)
	}
}

func TestSetupSigningImportsAnExistingPKCS12(t *testing.T) {
	root, work, keychain, password, exportDir := setupSigningEnv(t)
	runSetupSigning(t, root, work, keychain, password, exportDir)
	p12 := filepath.Join(work, "setup", "signing.p12")
	if _, err := os.Stat(p12); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(work, "backup.p12")
	data, err := os.ReadFile(p12)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backup, data, 0o600); err != nil {
		t.Fatal(err)
	}

	work2 := t.TempDir()
	keychain2 := filepath.Join(work2, "mgg-sign.keychain-db")
	exportDir2 := filepath.Join(work2, "export")
	restoreUserKeychains(t)
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"), "--yes", "--import", backup)
	cmd.Dir = root
	cmd.Env = setupSigningEnviron(work2, keychain2, password, exportDir2)
	out, err := cmd.CombinedOutput()
	t.Cleanup(func() {
		_ = exec.Command("security", "delete-keychain", keychain2).Run()
	})
	if err != nil {
		t.Fatalf("import: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "Imported the existing code-signing identity") {
		t.Fatalf("import output = %s", out)
	}
	identOut, err := exec.Command("security", "find-identity", "-p", "codesigning", keychain2).CombinedOutput()
	if err != nil {
		t.Fatalf("find-identity: %v\n%s", err, identOut)
	}
	if !strings.Contains(string(identOut), "Mark Go Go Local Signing") {
		t.Fatalf("imported identities = %s", identOut)
	}
}

func TestSetupSigningRequiresAPasswordForANewCustomKeychain(t *testing.T) {
	root := repoRoot(t)
	work := t.TempDir()
	exportDir := filepath.Join(work, "export")
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"), "--yes")
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
		"MARKGOGO_SIGN_WORKDIR="+filepath.Join(work, "setup"),
		"MARKGOGO_SIGN_KEEP_WORKDIR=1",
		"MARKGOGO_SIGN_KEYCHAIN="+filepath.Join(work, "mgg-sign.keychain-db"),
		"MARKGOGO_SIGN_P12_PASSWORD=temp-p12-password",
		"MARKGOGO_SIGN_EXPORT_DIR="+exportDir,
		"TMPDIR="+work,
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("setup created a custom keychain without a password:\n%s", out)
	}
	if !strings.Contains(string(out), "MARKGOGO_SIGN_KEYCHAIN_PASSWORD") {
		t.Fatalf("output = %s", out)
	}
}

func TestSetupSigningDoesNotCreateTheExportDirBeforeConfirmation(t *testing.T) {
	root := repoRoot(t)
	work := t.TempDir()
	exportDir := filepath.Join(work, "export")
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"))
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
		"MARKGOGO_SIGN_WORKDIR="+filepath.Join(work, "setup"),
		"MARKGOGO_SIGN_EXPORT_DIR="+exportDir,
		"TMPDIR="+work,
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("setup continued without confirmation:\n%s", out)
	}
	if _, err := os.Stat(exportDir); err == nil {
		t.Fatal("export directory was created before confirmation")
	}
}

func TestSetupSigningRejectsAMissingImportBeforeCreatingAKeychain(t *testing.T) {
	root := repoRoot(t)
	work := t.TempDir()
	keychain := filepath.Join(work, "mgg-sign.keychain-db")
	exportDir := filepath.Join(work, "export")
	missing := filepath.Join(work, "missing.p12")
	restoreUserKeychains(t)
	t.Cleanup(func() {
		_ = exec.Command("security", "delete-keychain", keychain).Run()
	})
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"), "--yes", "--import", missing)
	cmd.Dir = root
	cmd.Env = setupSigningEnviron(work, keychain, "temp-keychain-password", exportDir)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("import of a missing file succeeded:\n%s", out)
	}
	if !strings.Contains(string(out), "PKCS#12 file not found") {
		t.Fatalf("output = %s", out)
	}
	if _, err := os.Stat(exportDir); err == nil {
		t.Fatal("export directory was created for a missing PKCS#12 file")
	}
	if _, err := os.Stat(keychain); err == nil {
		t.Fatal("keychain was created for a missing PKCS#12 file")
	}
}

func TestSetupSigningImportsABase64Backup(t *testing.T) {
	root, work, keychain, password, exportDir := setupSigningEnv(t)
	runSetupSigning(t, root, work, keychain, password, exportDir)
	backup := filepath.Join(exportDir, "markgogo-sign.p12.b64")
	work2 := t.TempDir()
	keychain2 := filepath.Join(work2, "mgg-sign.keychain-db")
	exportDir2 := filepath.Join(work2, "export")
	restoreUserKeychains(t)
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"), "--yes", "--import", backup)
	cmd.Dir = root
	cmd.Env = setupSigningEnviron(work2, keychain2, password, exportDir2)
	out, err := cmd.CombinedOutput()
	t.Cleanup(func() {
		_ = exec.Command("security", "delete-keychain", keychain2).Run()
	})
	if err != nil {
		t.Fatalf("base64 import: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "Imported the existing code-signing identity") {
		t.Fatalf("import output = %s", out)
	}
}

func TestSetupSigningImportUsesTheCertificateCommonName(t *testing.T) {
	root := repoRoot(t)
	work := t.TempDir()
	restoreUserKeychains(t)
	customCN := "Custom Org Signing"
	keychain := filepath.Join(work, "custom.keychain-db")
	password := "temp-keychain-password"
	exportDir := filepath.Join(work, "export")
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"), "--yes")
	cmd.Dir = root
	cmd.Env = setupSigningEnviron(work, keychain, password, exportDir)
	for i, env := range cmd.Env {
		if strings.HasPrefix(env, "MARKGOGO_SIGN_CN=") {
			cmd.Env[i] = "MARKGOGO_SIGN_CN=" + customCN
		}
	}
	out, err := cmd.CombinedOutput()
	t.Cleanup(func() {
		_ = exec.Command("security", "delete-keychain", keychain).Run()
	})
	if err != nil {
		t.Fatalf("custom CN setup: %v\n%s", err, out)
	}
	p12 := filepath.Join(work, "setup", "signing.p12")
	work2 := t.TempDir()
	keychain2 := filepath.Join(work2, "mgg-sign.keychain-db")
	exportDir2 := filepath.Join(work2, "export")
	importCmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"), "--yes", "--import", p12)
	importCmd.Dir = root
	importCmd.Env = setupSigningEnviron(work2, keychain2, password, exportDir2)
	importOut, err := importCmd.CombinedOutput()
	t.Cleanup(func() {
		_ = exec.Command("security", "delete-keychain", keychain2).Run()
	})
	if err != nil {
		t.Fatalf("custom CN import: %v\n%s", err, importOut)
	}
	text := string(importOut)
	if !strings.Contains(text, "MARKGOGO_SIGN_IDENTITY="+customCN) {
		t.Fatalf("import output used the wrong identity: %s", text)
	}
	if strings.Contains(text, "MARKGOGO_SIGN_IDENTITY=Mark Go Go Local Signing") {
		t.Fatalf("import output kept the default identity: %s", text)
	}
}

func setupSigningEnv(t *testing.T) (root, work, keychain, password, exportDir string) {
	t.Helper()
	root = repoRoot(t)
	work = t.TempDir()
	keychain = filepath.Join(work, "mgg-sign.keychain-db")
	password = "temp-keychain-password"
	exportDir = filepath.Join(work, "export")
	restoreUserKeychains(t)
	t.Cleanup(func() {
		_ = exec.Command("security", "delete-keychain", keychain).Run()
	})
	return root, work, keychain, password, exportDir
}

func restoreUserKeychains(t *testing.T) {
	t.Helper()
	orig := userKeychainList(t)
	t.Cleanup(func() {
		args := append([]string{"list-keychains", "-d", "user", "-s"}, orig...)
		if err := exec.Command("security", args...).Run(); err != nil {
			t.Errorf("restore user keychain search list: %v", err)
		}
	})
}

func userKeychainList(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("security", "list-keychains", "-d", "user").Output()
	if err != nil {
		t.Fatalf("list-keychains: %v", err)
	}
	var list []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(strings.ReplaceAll(line, `"`, ""))
		if line != "" {
			list = append(list, line)
		}
	}
	return list
}

func userKeychainListContains(t *testing.T, keychain string) bool {
	t.Helper()
	want, err := filepath.EvalSymlinks(keychain)
	if err != nil {
		want = keychain
	}
	for _, item := range userKeychainList(t) {
		got, err := filepath.EvalSymlinks(item)
		if err != nil {
			got = item
		}
		if got == want || item == keychain {
			return true
		}
	}
	return false
}

func setupSigningCmd(root, work, keychain, password, exportDir string) *exec.Cmd {
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "setup-signing.sh"), "--yes")
	cmd.Dir = root
	cmd.Env = setupSigningEnviron(work, keychain, password, exportDir)
	return cmd
}

func setupSigningEnviron(work, keychain, password, exportDir string) []string {
	return append(os.Environ(),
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
}

func runSetupSigning(t *testing.T, root, work, keychain, password, exportDir string) {
	t.Helper()
	out, err := setupSigningCmd(root, work, keychain, password, exportDir).CombinedOutput()
	if err != nil {
		t.Fatalf("setup-signing.sh: %v\n%s", err, out)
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
