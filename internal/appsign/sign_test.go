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
	nested := filepath.Join(app, "Contents", "Resources", "darwin-arm64", "markgogo")
	var calls [][]string
	err := SignApp(app, Options{
		Identity: "ABCDEF0123456789ABCDEF0123456789ABCDEF01",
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
	if len(calls) != 2 {
		t.Fatalf("codesign calls = %d, want nested binary then app", len(calls))
	}
	if calls[0][len(calls[0])-1] != nested {
		t.Fatalf("first codesign path = %q, want %q", calls[0][len(calls[0])-1], nested)
	}
	if calls[1][len(calls[1])-1] != app {
		t.Fatalf("last codesign path = %q, want %q", calls[1][len(calls[1])-1], app)
	}
	for _, call := range calls {
		joined := strings.Join(call, " ")
		if !strings.Contains(joined, "--sign ABCDEF0123456789ABCDEF0123456789ABCDEF01") {
			t.Fatalf("sign args = %v", call)
		}
		if !strings.Contains(joined, "--keychain /Users/example/.cache/mgg-sign.keychain-db") {
			t.Fatalf("sign args = %v", call)
		}
	}
}

func TestSignAppWarnsWhenIdentityIsMissing(t *testing.T) {
	t.Setenv(IdentityEnv, "")
	t.Setenv(KeychainEnv, "")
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

func TestResolveIdentityRequiresAnExactQuotedName(t *testing.T) {
	got, err := resolveIdentity("Mark Go Go", "", Options{
		LookPath: func(string) (string, error) { return "/usr/bin/security", nil },
		Output: func(string, ...string) ([]byte, error) {
			return []byte(`  1) ABCDEF0123456789ABCDEF0123456789ABCDEF01 "Mark Go Go Old"` + "\n"), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "Mark Go Go" {
		t.Fatalf("identity = %q, want the unmatched name left unchanged", got)
	}
}

func TestResolveIdentityRejectsAmbiguousNames(t *testing.T) {
	_, err := resolveIdentity("Mark Go Go Local Signing", "", Options{
		LookPath: func(string) (string, error) { return "/usr/bin/security", nil },
		Output: func(string, ...string) ([]byte, error) {
			return []byte(`  1) ABCDEF0123456789ABCDEF0123456789ABCDEF01 "Mark Go Go Local Signing"
  2) 0123456789ABCDEF0123456789ABCDEF01234567 "Mark Go Go Local Signing"
`), nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "multiple code-signing identities") {
		t.Fatalf("error = %v, want an ambiguity error", err)
	}
}

func TestNestedCodeSignsBundlesAfterTheirBinaries(t *testing.T) {
	app := fakeApp(t)
	bundle := filepath.Join(app, "Contents", "Frameworks", "Helper.framework")
	if err := os.MkdirAll(filepath.Join(bundle, "Versions", "A"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(bundle, "Resources"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "Resources", "Info.plist"), []byte("plist"), 0o644); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(bundle, "Versions", "A", "Helper")
	if err := os.WriteFile(binary, machoBytes(), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := nestedCode(app)
	if err != nil {
		t.Fatal(err)
	}
	if indexOf(got, binary) < 0 || indexOf(got, bundle) < 0 {
		t.Fatalf("nested = %v, missing framework contents", got)
	}
	if indexOf(got, binary) > indexOf(got, bundle) {
		t.Fatalf("nested order = %v, want the framework binary before the bundle", got)
	}
}

func TestIsMachORecognizesFatBinariesAndRejectsJavaClass(t *testing.T) {
	dir := t.TempDir()
	fat := filepath.Join(dir, "fat")
	fat64 := filepath.Join(dir, "fat64")
	class := filepath.Join(dir, "Main.class")
	if err := os.WriteFile(fat, []byte{0xca, 0xfe, 0xba, 0xbe, 0, 0, 0, 2}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fat64, []byte{0xca, 0xfe, 0xba, 0xbf, 0, 0, 0, 1}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(class, []byte{0xca, 0xfe, 0xba, 0xbe, 0, 0, 0, 52}, 0o644); err != nil {
		t.Fatal(err)
	}
	ok, err := isMachO(fat)
	if err != nil || !ok {
		t.Fatalf("fat binary = %v, %v", ok, err)
	}
	ok, err = isMachO(fat64)
	if err != nil || !ok {
		t.Fatalf("fat64 binary = %v, %v", ok, err)
	}
	ok, err = isMachO(class)
	if err != nil || ok {
		t.Fatalf("java class = %v, %v, want rejected", ok, err)
	}
}

func TestNestedCodeSkipsSymlinks(t *testing.T) {
	app := fakeApp(t)
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, machoBytes(), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(app, "Contents", "Resources", "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	got, err := nestedCode(app)
	if err != nil {
		t.Fatal(err)
	}
	if indexOf(got, link) >= 0 {
		t.Fatalf("nested = %v, want the symlink skipped", got)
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

func indexOf(paths []string, want string) int {
	for i, path := range paths {
		if path == want {
			return i
		}
	}
	return -1
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }
