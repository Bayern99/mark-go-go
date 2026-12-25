package appsign

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveReadsIdentityAndKeychainFromTheEnvironment(t *testing.T) {
	t.Setenv(IdentityEnv, "Mark Go Go Local Signing")
	t.Setenv(KeychainEnv, "/Users/example/.cache/mgg-sign.keychain-db")
	got := Resolve(Options{})
	if got.Identity != "Mark Go Go Local Signing" {
		t.Fatalf("identity = %q", got.Identity)
	}
	if got.Keychain != "/Users/example/.cache/mgg-sign.keychain-db" {
		t.Fatalf("keychain = %q", got.Keychain)
	}
}

func TestSignAppPassesTheIdentityAndKeychainToCodesign(t *testing.T) {
	app := fakeApp(t)
	var calls [][]string
	err := SignApp(app, Options{
		Identity: "ABCDEF0123456789",
		Keychain: "/Users/example/.cache/mgg-sign.keychain-db",
		LookPath: func(string) (string, error) { return "/usr/bin/codesign", nil },
		Run: func(name string, args ...string) error {
			calls = append(calls, append([]string{name}, args...))
			return nil
		},
		Stderr: ioDiscard{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) == 0 {
		t.Fatal("codesign was not called")
	}
	last := calls[len(calls)-1]
	joined := strings.Join(last, " ")
	if !strings.Contains(joined, "--sign ABCDEF0123456789") {
		t.Fatalf("app sign args = %v", last)
	}
	if !strings.Contains(joined, "--keychain /Users/example/.cache/mgg-sign.keychain-db") {
		t.Fatalf("app sign args = %v", last)
	}
	if last[len(last)-1] != app {
		t.Fatalf("last codesign path = %q, want %q", last[len(last)-1], app)
	}
}

func TestSignAppWarnsWhenIdentityIsMissing(t *testing.T) {
	app := fakeApp(t)
	var stderr bytes.Buffer
	var signedWith string
	err := SignApp(app, Options{
		LookPath: func(string) (string, error) { return "/usr/bin/codesign", nil },
		Run: func(name string, args ...string) error {
			for i, arg := range args {
				if arg == "--sign" && i+1 < len(args) {
					signedWith = args[i+1]
				}
			}
			return nil
		},
		Stderr: &stderr,
		Stdout: ioDiscard{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if signedWith != "-" {
		t.Fatalf("signed with %q, want ad-hoc", signedWith)
	}
	if !strings.Contains(stderr.String(), AdHocWarn) {
		t.Fatalf("stderr = %q, want the ad-hoc warning", stderr.String())
	}
}

func fakeApp(t *testing.T) string {
	t.Helper()
	app := filepath.Join(t.TempDir(), "Mark Go Go.app")
	macos := filepath.Join(app, "Contents", "MacOS")
	res := filepath.Join(app, "Contents", "Resources", "darwin-arm64")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(res, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macos, "Mark Go Go"), machoBytes(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(res, "markgogo"), machoBytes(), 0o755); err != nil {
		t.Fatal(err)
	}
	return app
}

func machoBytes() []byte {
	return []byte{0xcf, 0xfa, 0xed, 0xfe, 0, 0, 0, 0}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }
