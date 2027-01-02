package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runSetupUpdater(t *testing.T, exportDir string, args ...string) (string, string, int) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join("scripts", "setup-updater.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, args...)
	cmd.Env = append(os.Environ(), "MARKGOGO_UPDATER_EXPORT_DIR="+exportDir)
	cmd.Stdin = strings.NewReader("")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	code := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("failed to run setup-updater.sh: %v", runErr)
		}
	}
	return stdout.String(), stderr.String(), code
}

func readUpdaterKeys(t *testing.T, dir string) (string, string, []byte, []byte) {
	t.Helper()
	keyPath := filepath.Join(dir, "mygo-update.key")
	pubPath := filepath.Join(dir, "mygo-update.pub")
	keyInfo, err := os.Stat(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := keyInfo.Mode().Perm(); got != 0o600 {
		t.Fatalf("key mode = %o, want 600", got)
	}
	pubInfo, err := os.Stat(pubPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := pubInfo.Mode().Perm(); got != 0o644 {
		t.Fatalf("pub mode = %o, want 644", got)
	}
	keyTextBytes, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	pubTextBytes, err := os.ReadFile(pubPath)
	if err != nil {
		t.Fatal(err)
	}
	keyText := strings.TrimSpace(string(keyTextBytes))
	pubText := strings.TrimSpace(string(pubTextBytes))
	privRaw, err := base64.StdEncoding.Strict().DecodeString(keyText)
	if err != nil {
		t.Fatalf("private key is not strict base64: %v", err)
	}
	if len(privRaw) != 64 {
		t.Fatalf("decoded private key length = %d, want 64", len(privRaw))
	}
	pubRaw, err := base64.StdEncoding.Strict().DecodeString(pubText)
	if err != nil {
		t.Fatalf("public key is not strict base64: %v", err)
	}
	if len(pubRaw) != 32 {
		t.Fatalf("decoded public key length = %d, want 32", len(pubRaw))
	}
	if !bytes.Equal(pubRaw, privRaw[32:]) {
		t.Fatal("public key does not match private key public half")
	}
	return keyText, pubText, keyTextBytes, pubTextBytes
}

func TestSetupUpdaterGeneratesKeys(t *testing.T) {
	exportDir := filepath.Join(t.TempDir(), "export")
	stdout, stderr, code := runSetupUpdater(t, exportDir, "--yes")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\nstderr: %s", code, stderr)
	}
	info, err := os.Stat(exportDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("export dir mode = %o, want 700", got)
	}
	keyText, pubText, _, _ := readUpdaterKeys(t, exportDir)
	if strings.Contains(stdout, keyText) || strings.Contains(stderr, keyText) {
		t.Fatal("private key leaked into script output")
	}
	for _, want := range []string{
		"MARKGOGO_UPDATER_PUBLIC_KEY=" + pubText,
		"MARKGOGO_UPDATER_PRIVATE_KEY_FILE=" + filepath.Join(exportDir, "mygo-update.key"),
		"MARKGOGO_UPDATER_PUBLIC_KEY_FILE=" + filepath.Join(exportDir, "mygo-update.pub"),
		`"updates": { "publicKey": "` + pubText + `", "github": "Bayern99/mark-go-go" }`,
		"gh secret set MYGO_UPDATER_PRIVATE_KEY -R Bayern99/mark-go-go < " + filepath.Join(exportDir, "mygo-update.key"),
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q\nstdout: %s", want, stdout)
		}
	}
}

func TestSetupUpdaterImportRoundTrip(t *testing.T) {
	base := t.TempDir()
	srcDir := filepath.Join(base, "src")
	dstDir := filepath.Join(base, "dst")
	stdout, stderr, code := runSetupUpdater(t, srcDir, "--yes")
	if code != 0 {
		t.Fatalf("generate exit code = %d, stderr: %s", code, stderr)
	}
	srcKeyText, _, srcKeyRaw, srcPubRaw := readUpdaterKeys(t, srcDir)

	stdout, stderr, code = runSetupUpdater(t, dstDir, "--yes", "--import", filepath.Join(srcDir, "mygo-update.key"))
	if code != 0 {
		t.Fatalf("import exit code = %d, stderr: %s", code, stderr)
	}
	dstKeyText, _, dstKeyRaw, dstPubRaw := readUpdaterKeys(t, dstDir)
	if !bytes.Equal(srcKeyRaw, dstKeyRaw) || !bytes.Equal(srcPubRaw, dstPubRaw) {
		t.Fatal("imported keys differ from generated keys")
	}
	if dstKeyText != srcKeyText {
		t.Fatal("imported private key text differs")
	}
	if strings.Contains(stdout, dstKeyText) || strings.Contains(stderr, dstKeyText) {
		t.Fatal("imported private key leaked into script output")
	}
	info, err := os.Stat(dstDir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("imported export dir mode check failed: %v", err)
	}
}

func TestSetupUpdaterRefusesOverwrite(t *testing.T) {
	exportDir := filepath.Join(t.TempDir(), "export")
	_, stderr, code := runSetupUpdater(t, exportDir, "--yes")
	if code != 0 {
		t.Fatalf("initial run failed: %d %s", code, stderr)
	}
	_, _, beforeKey, beforePub := readUpdaterKeys(t, exportDir)
	_, stderr, code = runSetupUpdater(t, exportDir, "--yes")
	if code == 0 {
		t.Fatal("expected non-zero exit when keys already exist")
	}
	if !strings.Contains(stderr, "strands") {
		t.Errorf("expected warning about stranding installed copies, got: %s", stderr)
	}
	_, _, afterKey, afterPub := readUpdaterKeys(t, exportDir)
	if !bytes.Equal(beforeKey, afterKey) || !bytes.Equal(beforePub, afterPub) {
		t.Fatal("existing keys were modified")
	}
}

func TestSetupUpdaterRejectsUnknownFlags(t *testing.T) {
	for _, args := range [][]string{{"--force"}, {"--unknown"}, {"--import"}} {
		_, stderr, code := runSetupUpdater(t, t.TempDir(), args...)
		if code != 2 {
			t.Fatalf("args %v: exit code = %d, want 2", args, code)
		}
		if !strings.Contains(stderr, "usage: scripts/setup-updater.sh [--yes] [--import <mygo-update.key>]") {
			t.Errorf("args %v: stderr missing usage: %s", args, stderr)
		}
	}
}

func TestSetupUpdaterRefusesNonTTYWithoutYes(t *testing.T) {
	exportDir := filepath.Join(t.TempDir(), "export")
	_, stderr, code := runSetupUpdater(t, exportDir)
	if code == 0 {
		t.Fatal("expected refusal without --yes on non-TTY stdin")
	}
	if !strings.Contains(stderr, "Refusing to write updater keys without confirmation") {
		t.Errorf("unexpected stderr: %s", stderr)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "mygo-update.key")); !os.IsNotExist(err) {
		t.Fatalf("key file should not exist, stat err = %v", err)
	}
}

func TestSetupUpdaterRejectsInvalidImport(t *testing.T) {
	shortKey := base64.StdEncoding.EncodeToString(make([]byte, 32))
	corrupted := make([]byte, 64)
	for i := range corrupted {
		corrupted[i] = byte(i + 1)
	}
	cases := map[string]string{
		"bad-base64":            "!!!not-valid-base64!!!\n",
		"wrong-length":          shortKey + "\n",
		"corrupted-public-half": base64.StdEncoding.EncodeToString(corrupted) + "\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			badFile := filepath.Join(base, "bad.key")
			if err := os.WriteFile(badFile, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			exportDir := filepath.Join(base, "export")
			_, stderr, code := runSetupUpdater(t, exportDir, "--yes", "--import", badFile)
			if code == 0 {
				t.Fatal("expected failure for invalid import key")
			}
			if strings.TrimSpace(stderr) == "" {
				t.Error("expected error message on stderr")
			}
			for _, name := range []string{"mygo-update.key", "mygo-update.pub"} {
				if _, err := os.Stat(filepath.Join(exportDir, name)); !os.IsNotExist(err) {
					t.Errorf("%s should not exist after failed import, stat err = %v", name, err)
				}
			}
		})
	}
}
