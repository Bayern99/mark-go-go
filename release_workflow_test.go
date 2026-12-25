package main

import (
	"os"
	"strings"
	"testing"
)

func TestReleaseWorkflowUsesTheMygoDMGDirectory(t *testing.T) {
	build, err := os.ReadFile("third_party/mygo/cmd/mygo/build.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(build)
	if !strings.Contains(src, `target := goos + "-" + goarch`) || !strings.Contains(src, "final := filepath.Join(out, target)") {
		t.Fatal("mygo build no longer writes artifacts to <out>/<goos>-<goarch>")
	}

	workflow, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(workflow)
	if !strings.Contains(text, "shopt -s nullglob") {
		t.Fatal("release workflow must enable nullglob before globbing DMGs")
	}
	if !strings.Contains(text, "build/darwin-arm64/*.dmg") {
		t.Fatal("release workflow must look for DMGs in build/darwin-arm64")
	}
	if strings.Contains(text, "build/*.dmg") {
		t.Fatal("release workflow still looks for DMGs in build/")
	}
	if !strings.Contains(text, `-ne 1`) {
		t.Fatal("release workflow must require exactly one DMG")
	}
	if !strings.Contains(text, "path: build/darwin-arm64/*.dmg") {
		t.Fatal("release artifact upload path drifted from the mygo output directory")
	}
	if !strings.Contains(text, `-x -T /usr/bin/codesign`) {
		t.Fatal("release workflow must import the signing key as non-extractable")
	}
	if strings.Contains(text, `/usr/bin/security`) {
		t.Fatal("release workflow still grants /usr/bin/security access to the signing key")
	}
}

func TestSetupSigningKeepsThePrivateKeyNonExtractable(t *testing.T) {
	script, err := os.ReadFile("scripts/setup-signing.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(script)
	if !strings.Contains(text, `-x -T /usr/bin/codesign`) {
		t.Fatal("setup-signing.sh must import the signing key as non-extractable")
	}
	if strings.Contains(text, `/usr/bin/security`) {
		t.Fatal("setup-signing.sh still grants /usr/bin/security access to the signing key")
	}
	if strings.Contains(text, `--force`) {
		t.Fatal("setup-signing.sh still accepts --force")
	}
	if !strings.Contains(text, `--import`) {
		t.Fatal("setup-signing.sh must import an existing PKCS#12")
	}
	if !strings.Contains(text, `HASH=$(openssl x509 -in "$CERT" -noout -fingerprint -sha1`) {
		t.Fatal("setup-signing.sh must print the SHA-1 of the certificate it just imported")
	}
	if strings.Contains(text, `HASH=$(security find-identity`) {
		t.Fatal("setup-signing.sh still takes the SHA-1 from the first matching identity")
	}
}
