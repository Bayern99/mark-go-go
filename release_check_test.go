//go:build premerge

package main

import (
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
