//go:build premerge

package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type releaseCheck struct {
	root   string
	binDir string
	log    string
	tmp    string
	app    string
	dmgApp string
	dmg    string
}

func newReleaseCheck(t *testing.T) *releaseCheck {
	t.Helper()
	root := t.TempDir()
	tools := &releaseCheck{
		root:   root,
		binDir: filepath.Join(root, "bin"),
		log:    filepath.Join(root, "calls.log"),
		tmp:    filepath.Join(root, "tmp"),
		app:    filepath.Join(root, "bundle"),
		dmgApp: filepath.Join(root, "dmg-root"),
		dmg:    filepath.Join(root, "Mark Go Go-0.7.0-rc.1.dmg"),
	}
	for _, dir := range []string{tools.binDir, tools.tmp} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeReleaseApp(t, tools.app, "Mark Go Go.app", nil)
	writeReleaseApp(t, tools.dmgApp, "Mark Go Go.app", nil)
	if err := os.WriteFile(tools.dmg, []byte("dmg fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	stubs := map[string]string{
		"uname": `#!/bin/sh
echo "uname $*" >> "$STUB_LOG"
echo Darwin
`,
		"codesign": `#!/bin/sh
echo "codesign $*" >> "$STUB_LOG"
case " $* " in
*" -dv "*|*" --verbose"*)
  printf '%s\n' "${STUB_CODESIGN_DV:-Authority=Mark Go Go Local Signing}" >&2
  exit 0
  ;;
esac
exit "${STUB_CODESIGN_EXIT:-0}"
`,
		"file": `#!/bin/sh
echo "file $*" >> "$STUB_LOG"
printf '%s\n' "${STUB_FILE_OUTPUT:-Mach-O 64-bit executable arm64}"
`,
		"lipo": `#!/bin/sh
echo "lipo $*" >> "$STUB_LOG"
printf '%s\n' "${STUB_LIPO_ARCHS:-arm64}"
`,
		"stat": `#!/bin/sh
echo "stat $*" >> "$STUB_LOG"
printf '%s\n' "${STUB_DMG_SIZE:-4096}"
`,
		"shasum": `#!/bin/sh
echo "shasum $*" >> "$STUB_LOG"
printf '%s  %s\n' "${STUB_DMG_SHA256:-feedface}" "$3"
`,
		"hdiutil": `#!/bin/sh
echo "hdiutil $*" >> "$STUB_LOG"
command=$1
shift
case "$command" in
verify)
  exit "${STUB_HDIUTIL_VERIFY_EXIT:-0}"
  ;;
attach)
  mount=""
  while [ "$#" -gt 0 ]; do
    if [ "$1" = "-mountpoint" ]; then mount=$2; shift 2; else shift; fi
  done
  [ -n "$mount" ] || exit 1
  cp -R "$STUB_DMG_ROOT/." "$mount/"
  if [ "${STUB_HDIUTIL_NO_APPLICATIONS_LINK:-0}" != "1" ]; then
    ln -s /Applications "$mount/Applications"
  fi
  ;;
esac
exit 0
`,
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(tools.binDir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return tools
}

func writeReleaseApp(t *testing.T, root, name string, extra map[string]string) string {
	t.Helper()
	app := filepath.Join(root, name)
	files := map[string]string{
		"Contents/Info.plist":       "<plist version=\"1.0\"><dict/></plist>\n",
		"Contents/MacOS/mark-go-go": "",
	}
	for path, body := range extra {
		files[path] = body
	}
	for path, body := range files {
		full := filepath.Join(app, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if strings.HasPrefix(path, "Contents/MacOS/") {
			mode = 0o755
		}
		if err := os.WriteFile(full, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

func (r *releaseCheck) run(t *testing.T, target string, env ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "scripts/release-check.sh", target)
	cmd.Env = append([]string{
		"PATH=" + r.binDir + ":/usr/bin:/bin",
		"STUB_LOG=" + r.log,
		"STUB_DMG_ROOT=" + r.dmgApp,
		"TMPDIR=" + r.tmp,
	}, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (r *releaseCheck) calls(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(r.log)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func (r *releaseCheck) requireNoMountsLeft(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(r.tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("mount points left behind: %v", names)
	}
}

func TestReleaseCheckPassesCleanCandidate(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	out, err := tools.run(t, tools.dmg)
	if err != nil {
		t.Fatalf("release check failed: %v\n%s", err, out)
	}
	for _, want := range []string{"PASS ", "4096 bytes", "feedface", "Strict code signature", "Release signature", "Info.plist", "Mach-O arm64", "No web assets", "Applications shortcut"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not mention %q:\n%s", want, out)
		}
	}
	calls := tools.calls(t)
	var joined string
	for _, call := range calls {
		joined += call + "\n"
	}
	for _, want := range []string{
		"codesign --verify --strict --deep ",
		"codesign -dv --verbose=2 ",
		"/Mark Go Go.app",
		"hdiutil verify " + tools.dmg,
		"hdiutil attach -readonly -nobrowse -mountpoint ",
		"file -b ",
		"lipo -archs ",
		"hdiutil detach -force ",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("calls do not include %q:\n%s", want, joined)
		}
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckRejectsWebAssets(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	writeReleaseApp(t, tools.dmgApp, "Mark Go Go.app", map[string]string{
		"Contents/Resources/app.js":   "console.log(1)\n",
		"Contents/Resources/app.wasm": "wasm\n",
	})
	out, err := tools.run(t, tools.dmg)
	if err == nil {
		t.Fatalf("release check passed with web assets:\n%s", out)
	}
	for _, want := range []string{"FAIL", "web assets", "app.js", "app.wasm"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not mention %q:\n%s", want, out)
		}
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckRejectsAdHocSignature(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	out, err := tools.run(t, tools.dmg, "STUB_CODESIGN_DV=Signature=adhoc")
	if err == nil {
		t.Fatalf("release check passed an ad-hoc signature:\n%s", out)
	}
	if !strings.Contains(out, "FAIL") || !strings.Contains(out, "ad-hoc signed") {
		t.Errorf("output does not report the ad-hoc signature:\n%s", out)
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckAllowsAdHocWhenAsked(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	out, err := tools.run(t, tools.dmg, "STUB_CODESIGN_DV=Signature=adhoc", "MARKGOGO_ALLOW_ADHOC=1")
	if err != nil {
		t.Fatalf("release check rejected an allowed ad-hoc signature: %v\n%s", err, out)
	}
	if !strings.Contains(out, "PASS ") || !strings.Contains(out, "Ad-hoc signature allowed") {
		t.Errorf("output does not report the allowed ad-hoc skip:\n%s", out)
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckRejectsBrokenSignature(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	out, err := tools.run(t, tools.dmg, "STUB_CODESIGN_EXIT=1")
	if err == nil {
		t.Fatalf("release check passed with a broken signature:\n%s", out)
	}
	if !strings.Contains(out, "FAIL") || !strings.Contains(out, "codesign --verify --strict --deep failed") {
		t.Errorf("output does not report the signature failure:\n%s", out)
	}
	for _, call := range tools.calls(t) {
		if strings.HasPrefix(call, "file ") || strings.HasPrefix(call, "lipo ") {
			t.Errorf("release check inspected the binary after the signature failure: %v", tools.calls(t))
		}
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckRejectsNonArm64Binary(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	out, err := tools.run(t, tools.dmg, "STUB_LIPO_ARCHS=x86_64", "STUB_FILE_OUTPUT=Mach-O 64-bit executable x86_64")
	if err == nil {
		t.Fatalf("release check passed with a non-arm64 binary:\n%s", out)
	}
	for _, want := range []string{"FAIL", "architectures are 'x86_64'", "want arm64"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not mention %q:\n%s", want, out)
		}
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckChecksAppBundleWithoutMounting(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	out, err := tools.run(t, filepath.Join(tools.app, "Mark Go Go.app"))
	if err != nil {
		t.Fatalf("app bundle check failed: %v\n%s", err, out)
	}
	for _, call := range tools.calls(t) {
		if strings.HasPrefix(call, "hdiutil ") {
			t.Errorf("app bundle check mounted an image: %v", tools.calls(t))
		}
	}
	if !strings.Contains(out, "PASS ") {
		t.Errorf("output does not report a pass:\n%s", out)
	}
}

func TestReleaseCheckRejectsDMGWithoutApplicationsShortcut(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	out, err := tools.run(t, tools.dmg, "STUB_HDIUTIL_NO_APPLICATIONS_LINK=1")
	if err == nil {
		t.Fatalf("release check passed without an Applications shortcut:\n%s", out)
	}
	if !strings.Contains(out, "Applications shortcut") {
		t.Errorf("output does not report the missing shortcut:\n%s", out)
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckRejectsCorruptDMG(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	out, err := tools.run(t, tools.dmg, "STUB_HDIUTIL_VERIFY_EXIT=1")
	if err == nil {
		t.Fatalf("release check passed a corrupt image:\n%s", out)
	}
	if !strings.Contains(out, "hdiutil verify failed") {
		t.Errorf("output does not report the image failure:\n%s", out)
	}
	for _, call := range tools.calls(t) {
		if strings.HasPrefix(call, "hdiutil attach") {
			t.Errorf("release check mounted an unverified image: %v", tools.calls(t))
		}
	}
}

type updateTarEntry struct {
	name     string
	body     string
	mode     int64
	linkname string
}

func writeUpdateTarGz(t *testing.T, archive string, entries []updateTarEntry) {
	t.Helper()
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		mode := entry.mode
		if mode == 0 {
			mode = 0o644
		}
		typ := byte(tar.TypeReg)
		if entry.linkname != "" {
			typ = tar.TypeSymlink
		} else if strings.HasSuffix(entry.name, "/") {
			typ = tar.TypeDir
			mode = 0o755
		}
		hdr := &tar.Header{
			Name:     entry.name,
			Typeflag: typ,
			Mode:     mode,
			Size:     int64(len(entry.body)),
			Linkname: entry.linkname,
		}
		if typ == tar.TypeDir || typ == tar.TypeSymlink {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if typ == tar.TypeReg {
			if _, err := tw.Write([]byte(entry.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}

func updateArchiveEntries(appName string, extra map[string]string) []updateTarEntry {
	files := map[string]string{
		"Contents/Info.plist":       "<plist version=\"1.0\"><dict/></plist>\n",
		"Contents/MacOS/mark-go-go": "",
	}
	for path, body := range extra {
		files[path] = body
	}
	entries := []updateTarEntry{
		{name: appName + "/"},
		{name: appName + "/Contents/"},
		{name: appName + "/Contents/MacOS/"},
	}
	for path, body := range files {
		mode := int64(0o644)
		if strings.HasPrefix(path, "Contents/MacOS/") {
			mode = 0o755
		}
		entries = append(entries, updateTarEntry{name: appName + "/" + path, body: body, mode: mode})
	}
	return entries
}

func writeUpdateManifest(t *testing.T, tools *releaseCheck, body string) string {
	t.Helper()
	manifest := filepath.Join(tools.root, "update-darwin-arm64.json")
	if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func testEd25519Sig(fill byte) string {
	raw := make([]byte, 64)
	for i := range raw {
		raw[i] = fill
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func validUpdateManifestBody(version, url, size, signature2 string) string {
	signature2Field := ""
	if signature2 != "__OMIT__" {
		signature2Field = fmt.Sprintf(",\"signature2\":%q", signature2)
	}
	return fmt.Sprintf(`{"version":%q,"url":%q,"size":%s,"signature":%q%s}`, version, url, size, testEd25519Sig(1), signature2Field)
}

func TestReleaseCheckPassesCleanUpdateArchive(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	archive := filepath.Join(tools.root, "mark-go-go-darwin-arm64.tar.gz")
	writeUpdateTarGz(t, archive, updateArchiveEntries("Mark Go Go.app", nil))
	out, err := tools.run(t, archive, "STUB_DMG_SIZE=20480", "STUB_DMG_SHA256=cafebabe0123")
	if err != nil {
		t.Fatalf("release check failed on update archive: %v\n%s", err, out)
	}
	for _, want := range []string{"PASS ", "Inspect archive entries", "Extract ", "20480 bytes", "cafebabe0123", "Strict code signature", "Release signature", "No web assets"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not mention %q:\n%s", want, out)
		}
	}
	joined := strings.Join(tools.calls(t), "\n")
	for _, want := range []string{"codesign --verify --strict --deep ", "codesign -dv --verbose=2 ", "/Mark Go Go.app"} {
		if !strings.Contains(joined, want) {
			t.Errorf("calls do not include %q:\n%s", want, joined)
		}
	}
	for _, call := range tools.calls(t) {
		if strings.HasPrefix(call, "hdiutil ") {
			t.Errorf("archive check mounted an image: %v", tools.calls(t))
		}
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckRejectsAdHocUpdateArchive(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	archive := filepath.Join(tools.root, "mark-go-go-darwin-arm64.tar.gz")
	writeUpdateTarGz(t, archive, updateArchiveEntries("Mark Go Go.app", nil))
	out, err := tools.run(t, archive, "STUB_CODESIGN_DV=Signature=adhoc")
	if err == nil {
		t.Fatalf("release check passed an ad-hoc update archive:\n%s", out)
	}
	if !strings.Contains(out, "FAIL") || !strings.Contains(out, "ad-hoc signed") {
		t.Errorf("output does not report the ad-hoc signature:\n%s", out)
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckRejectsWebAssetsInUpdateArchive(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	archive := filepath.Join(tools.root, "mark-go-go-darwin-arm64.tar.gz")
	writeUpdateTarGz(t, archive, updateArchiveEntries("Mark Go Go.app", map[string]string{
		"Contents/Resources/app.js": "console.log(1)\n",
	}))
	out, err := tools.run(t, archive)
	if err == nil {
		t.Fatalf("release check passed an update archive with web assets:\n%s", out)
	}
	for _, want := range []string{"FAIL", "web assets", "app.js"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not mention %q:\n%s", want, out)
		}
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckRejectsTraversalUpdateArchive(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"../escape", "/tmp/escape", "nested/../../escape"} {
		t.Run(bad, func(t *testing.T) {
			t.Parallel()
			tools := newReleaseCheck(t)
			archive := filepath.Join(tools.root, "mark-go-go-darwin-arm64.tar.gz")
			entries := append(updateArchiveEntries("Mark Go Go.app", nil), updateTarEntry{name: bad, body: "escape"})
			writeUpdateTarGz(t, archive, entries)
			out, err := tools.run(t, archive)
			if err == nil {
				t.Fatalf("release check passed an archive with unsafe entry %q:\n%s", bad, out)
			}
			if !strings.Contains(out, "FAIL") || !strings.Contains(out, "unsafe archive entry") {
				t.Errorf("output does not report the unsafe entry:\n%s", out)
			}
			tools.requireNoMountsLeft(t)
		})
	}
}

func TestReleaseCheckRejectsSymlinkEscapeUpdateArchive(t *testing.T) {
	t.Parallel()
	for _, link := range []struct {
		name   string
		target string
	}{
		{name: "absolute", target: "/etc/passwd"},
		{name: "relative", target: "../../../etc/passwd"},
	} {
		t.Run(link.name, func(t *testing.T) {
			t.Parallel()
			tools := newReleaseCheck(t)
			archive := filepath.Join(tools.root, "mark-go-go-darwin-arm64.tar.gz")
			entries := append(updateArchiveEntries("Mark Go Go.app", nil), updateTarEntry{
				name:     "Mark Go Go.app/Contents/escape",
				linkname: link.target,
			})
			writeUpdateTarGz(t, archive, entries)
			out, err := tools.run(t, archive)
			if err == nil {
				t.Fatalf("release check passed an archive with symlink %q:\n%s", link.target, out)
			}
			if !strings.Contains(out, "FAIL") || !strings.Contains(out, "unsafe symlink") {
				t.Errorf("output does not report the unsafe symlink:\n%s", out)
			}
			tools.requireNoMountsLeft(t)
		})
	}
}

func TestReleaseCheckPassesValidUpdateManifest(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	archive := filepath.Join(tools.root, "mark-go-go-darwin-arm64.tar.gz")
	if err := os.WriteFile(archive, []byte("archive-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := validUpdateManifestBody("27.0101.1", "https://github.com/Bayern99/mark-go-go/releases/download/v27.0101.1/mark-go-go-darwin-arm64.tar.gz", fmt.Sprintf("%d", len("archive-bytes")), testEd25519Sig(2))
	manifest := writeUpdateManifest(t, tools, body)
	for _, env := range [][]string{nil, {"MARKGOGO_EXPECTED_VERSION=27.0101.1", "MARKGOGO_EXPECTED_ARCHIVE=" + archive}} {
		out, err := tools.run(t, manifest, env...)
		if err != nil {
			t.Fatalf("release check failed on valid manifest (env=%v): %v\n%s", env, err, out)
		}
		for _, want := range []string{"PASS ", "Manifest size and SHA-256", "4096 bytes", "feedface"} {
			if !strings.Contains(out, want) {
				t.Errorf("output does not mention %q:\n%s", want, out)
			}
		}
	}
	out, err := tools.run(t, manifest, "MARKGOGO_EXPECTED_VERSION=27.0102.1")
	if err == nil {
		t.Fatalf("release check passed a manifest with mismatched MARKGOGO_EXPECTED_VERSION:\n%s", out)
	}
	if !strings.Contains(out, "FAIL") || !strings.Contains(out, "invalid update manifest") {
		t.Errorf("output does not report the version mismatch:\n%s", out)
	}
	wrongName := filepath.Join(tools.root, "other.tar.gz")
	if err := os.WriteFile(wrongName, []byte("archive-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = tools.run(t, manifest, "MARKGOGO_EXPECTED_ARCHIVE="+wrongName)
	if err == nil {
		t.Fatalf("release check passed a manifest with mismatched archive filename:\n%s", out)
	}
	wrongSize := filepath.Join(tools.root, "mark-go-go-darwin-arm64.tar.gz")
	if err := os.WriteFile(wrongSize, []byte("different"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = tools.run(t, manifest, "MARKGOGO_EXPECTED_ARCHIVE="+wrongSize)
	if err == nil {
		t.Fatalf("release check passed a manifest with mismatched archive size:\n%s", out)
	}
	tools.requireNoMountsLeft(t)
}

func TestReleaseCheckRejectsInvalidUpdateManifest(t *testing.T) {
	t.Parallel()
	sig := testEd25519Sig(2)
	cases := []struct {
		name string
		body string
	}{
		{name: "bad json", body: "{not-json"},
		{name: "openstep plist", body: fmt.Sprintf(`{version = "27.0101.1"; url = "https://example.com/a.tar.gz"; size = 123; signature = "%s"; signature2 = "%s";}`, sig, sig)},
		{name: "trailing garbage", body: validUpdateManifestBody("27.0101.1", "https://example.com/a.tar.gz", "123", sig) + " trailing"},
		{name: "top level array", body: "[]"},
		{name: "missing signature2", body: validUpdateManifestBody("27.0101.1", "https://example.com/a.tar.gz", "123", "__OMIT__")},
		{name: "short signature2", body: validUpdateManifestBody("27.0101.1", "https://example.com/a.tar.gz", "123", "c2hvcnQ=")},
		{name: "invalid signature2 base64", body: validUpdateManifestBody("27.0101.1", "https://example.com/a.tar.gz", "123", "!!!bad!!!")},
		{name: "http url", body: validUpdateManifestBody("27.0101.1", "http://example.com/a.tar.gz", "123", sig)},
		{name: "non tar.gz url", body: validUpdateManifestBody("27.0101.1", "https://example.com/a.zip", "123", sig)},
		{name: "zero size", body: validUpdateManifestBody("27.0101.1", "https://example.com/a.tar.gz", "0", sig)},
		{name: "bool size", body: validUpdateManifestBody("27.0101.1", "https://example.com/a.tar.gz", "true", sig)},
		{name: "non-numeric size", body: validUpdateManifestBody("27.0101.1", "https://example.com/a.tar.gz", "\"abc\"", sig)},
		{name: "month 13 calver", body: validUpdateManifestBody("27.1301.1", "https://example.com/a.tar.gz", "123", sig)},
		{name: "feb 31 calver", body: validUpdateManifestBody("27.0231.1", "https://example.com/a.tar.gz", "123", sig)},
		{name: "semver 0.8.0", body: validUpdateManifestBody("0.8.0", "https://example.com/a.tar.gz", "123", sig)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tools := newReleaseCheck(t)
			manifest := writeUpdateManifest(t, tools, tc.body)
			out, err := tools.run(t, manifest)
			if err == nil {
				t.Fatalf("release check passed invalid manifest %s:\n%s", tc.name, out)
			}
			if !strings.Contains(out, "FAIL") {
				t.Errorf("output does not report failure for %s:\n%s", tc.name, out)
			}
			tools.requireNoMountsLeft(t)
		})
	}
}

func TestReleaseCheckUsageNamesReleaseBuild(t *testing.T) {
	t.Parallel()
	tools := newReleaseCheck(t)
	cmd := exec.Command("bash", "scripts/release-check.sh")
	cmd.Env = []string{"PATH=" + tools.binDir + ":/usr/bin:/bin", "STUB_LOG=" + tools.log}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("expected usage output without a target")
	}
	for _, want := range []string{
		"usage: scripts/release-check.sh",
		"mygo_nodownload,mygo_noinspector",
		"go tool mygo build -skip-notarize",
		"no Node or npm",
		"MARKGOGO_ALLOW_ADHOC=1",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("usage does not mention %q:\n%s", want, out)
		}
	}
}
