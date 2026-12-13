package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestCIRunsEveryTestThroughVerifyScript(t *testing.T) {
	ci := readCI(t)
	if strings.Contains(ci, "go test") {
		t.Error("ci.yml runs go test directly; add the run to scripts/verify.sh and call it from CI")
	}
	if names := regexp.MustCompile(`\bTest[A-Z]\w*`).FindAllString(ci, -1); len(names) > 0 {
		t.Errorf("ci.yml names tests %q; keep test selection in scripts/verify.sh", names)
	}
	for _, want := range []string{"scripts/verify.sh checks", `scripts/verify.sh race "$GROUP"`} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml does not run %s", want)
		}
	}
}

func TestCIRaceMatrixCoversEveryVerifyGroup(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bash, "scripts/verify.sh", "race-groups").Output()
	if err != nil {
		t.Fatal(err)
	}
	groups := strings.Fields(string(out))
	var matrix []string
	for _, m := range regexp.MustCompile(`\bgroup: ([\w-]+) }`).FindAllStringSubmatch(readCI(t), -1) {
		matrix = append(matrix, m[1])
	}
	slices.Sort(groups)
	slices.Sort(matrix)
	if len(groups) == 0 || !slices.Equal(groups, matrix) {
		t.Fatalf("CI race matrix groups = %q, scripts/verify.sh race-groups = %q", matrix, groups)
	}
}

func readCI(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(".github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestVerifyAndCISkipWindows(t *testing.T) {
	ci := readCI(t)
	verifyBytes, err := os.ReadFile("scripts/verify.sh")
	if err != nil {
		t.Fatal(err)
	}
	verify := string(verifyBytes)
	for _, forbidden := range []string{"windows-latest", "GOOS=windows"} {
		if strings.Contains(ci, forbidden) {
			t.Errorf(".github/workflows/ci.yml contains %q; Windows is not tested", forbidden)
		}
		if strings.Contains(verify, forbidden) {
			t.Errorf("scripts/verify.sh contains %q; Windows is not tested", forbidden)
		}
	}
	staleREADME := []struct {
		file  string
		terms []string
	}{
		{"README.md", []string{"Windows 只做交叉编译", "Windows 交叉编译", "Windows amd64 交叉编译"}},
		{"README.en.md", []string{"cross-compiles for Windows", "Windows cross-build", "Windows amd64 cross-build"}},
	}
	for _, check := range staleREADME {
		body, err := os.ReadFile(check.file)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		for _, term := range check.terms {
			if strings.Contains(text, term) {
				t.Errorf("%s still claims %q after Windows testing was removed", check.file, term)
			}
		}
	}
}

func TestVerifyFastRunsRootInvariantsAndTargetedPackages(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	runWithStubs := func(t *testing.T, failGofmt, failRoot bool, args ...string) ([]string, error) {
		t.Helper()
		binDir := t.TempDir()
		logPath := filepath.Join(binDir, "calls.log")
		gofmtStub := "#!/bin/sh\necho \"gofmt $1\" >> \"$STUB_LOG\"\nif [ \"$STUB_FAIL_GOFMT\" = \"1\" ]; then echo \"main.go\"; fi\n"
		if err := os.WriteFile(filepath.Join(binDir, "gofmt"), []byte(gofmtStub), 0o755); err != nil {
			t.Fatal(err)
		}
		goStub := "#!/bin/sh\necho \"go $*\" >> \"$STUB_LOG\"\nif [ \"$STUB_FAIL_ROOT\" = \"1\" ] && [ \"$1\" = \"test\" ] && [ \"$2\" = \".\" ]; then exit 1; fi\n"
		if err := os.WriteFile(filepath.Join(binDir, "go"), []byte(goStub), 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bash, append([]string{"scripts/verify.sh", "fast"}, args...)...)
		failGofmtVal, failRootVal := "0", "0"
		if failGofmt {
			failGofmtVal = "1"
		}
		if failRoot {
			failRootVal = "1"
		}
		cmd.Env = []string{
			"PATH=" + binDir + ":/usr/bin:/bin",
			"STUB_LOG=" + logPath,
			"STUB_FAIL_GOFMT=" + failGofmtVal,
			"STUB_FAIL_ROOT=" + failRootVal,
		}
		out, runErr := cmd.CombinedOutput()
		if runErr != nil && !failGofmt && !failRoot {
			t.Fatalf("scripts/verify.sh fast %v failed: %v\n%s", args, runErr, out)
		}
		data, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("read stub log: %v", err)
		}
		var lines []string
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
		return lines, runErr
	}

	t.Run("with_packages", func(t *testing.T) {
		got, err := runWithStubs(t, false, false, "./internal/readiness", "./internal/diagnostics")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) < 4 || got[0] != "gofmt -l" {
			t.Fatalf("unexpected calls: %v", got)
		}
		tail := got[len(got)-3:]
		wantTail := []string{
			"go test . -count=1",
			"go vet ./internal/readiness ./internal/diagnostics",
			"go test -count=1 ./internal/readiness ./internal/diagnostics",
		}
		if !slices.Equal(tail, wantTail) {
			t.Fatalf("tail calls = %v, want %v", tail, wantTail)
		}
	})

	t.Run("whole_repository", func(t *testing.T) {
		got, err := runWithStubs(t, false, false, "./...")
		if err != nil {
			t.Fatal(err)
		}
		var tests []string
		for _, call := range got {
			if strings.HasPrefix(call, "go test ") {
				tests = append(tests, call)
			}
		}
		if len(tests) != 1 || !strings.Contains(tests[0], "./...") || !slices.Contains(got, "go vet ./...") {
			t.Fatalf("expected vet and one test run covering the root and all packages, got %v", got)
		}
	})

	t.Run("without_packages", func(t *testing.T) {
		got, err := runWithStubs(t, false, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) < 2 || got[0] != "gofmt -l" || got[len(got)-1] != "go test . -count=1" {
			t.Fatalf("unexpected calls without packages: %v", got)
		}
		for _, call := range got {
			if strings.HasPrefix(call, "go vet") || strings.Contains(call, "./...") {
				t.Fatalf("zero-arg fast ran unexpected command %q (all: %v)", call, got)
			}
		}
	})

	t.Run("stops_when_gofmt_fails", func(t *testing.T) {
		got, err := runWithStubs(t, true, false, "./internal/readiness")
		if err == nil {
			t.Fatal("expected non-zero exit when gofmt reports unformatted files")
		}
		for _, call := range got {
			if strings.HasPrefix(call, "go ") {
				t.Fatalf("fast ran go after gofmt failure: %v", got)
			}
		}
	})

	t.Run("stops_when_root_invariants_fail", func(t *testing.T) {
		got, err := runWithStubs(t, false, true, "./internal/readiness")
		if err == nil {
			t.Fatal("expected non-zero exit when root invariants fail")
		}
		for _, call := range got {
			if strings.HasPrefix(call, "go vet") || strings.Contains(call, "./internal/readiness") {
				t.Fatalf("fast continued after root invariant failure: %v", got)
			}
		}
	})
}

func TestVerifyScenesPassesExpectedArgsAndEnvToGo(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	runScenes := func(t *testing.T, extraEnv []string, args ...string) (map[string]string, string, error) {
		t.Helper()
		binDir := t.TempDir()
		logPath := filepath.Join(binDir, "go.log")
		goStub := `#!/bin/sh
{
  printf 'ARGS=%s\n' "$*"
  printf 'MGG_SCENES_DIR=%s\n' "${MGG_SCENES_DIR-<unset>}"
  printf 'MGG_SCENES_PREFIX=%s\n' "${MGG_SCENES_PREFIX-<unset>}"
  printf 'MGG_SCENES_SET=%s\n' "${MGG_SCENES_SET-<unset>}"
  printf 'MGG_MATERIAL_SCENES_DIR=%s\n' "${MGG_MATERIAL_SCENES_DIR-<unset>}"
} > "$STUB_LOG"
`
		if err := os.WriteFile(filepath.Join(binDir, "go"), []byte(goStub), 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bash, append([]string{"scripts/verify.sh", "scenes"}, args...)...)
		cmd.Env = append([]string{
			"PATH=" + binDir + ":/usr/bin:/bin",
			"STUB_LOG=" + logPath,
		}, extraEnv...)
		out, runErr := cmd.CombinedOutput()
		if runErr != nil {
			return nil, string(out), runErr
		}
		data, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("read stub log: %v", err)
		}
		got := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if key, val, ok := strings.Cut(line, "="); ok {
				got[key] = val
			}
		}
		return got, string(out), nil
	}

	t.Run("default_wuxing", func(t *testing.T) {
		got, out, err := runScenes(t, []string{"MGG_MATERIAL_SCENES_DIR=/stale"})
		if err != nil {
			t.Fatalf("scenes default failed: %v\n%s", err, out)
		}
		want := map[string]string{
			"ARGS":                    "test ./internal/nativefeynman -run TestShellScenes -v",
			"MGG_SCENES_DIR":          "/tmp/mgg",
			"MGG_SCENES_PREFIX":       "v2_",
			"MGG_SCENES_SET":          "wuxing",
			"MGG_MATERIAL_SCENES_DIR": "<unset>",
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %q, want %q (all: %v)", k, got[k], v, got)
			}
		}
	})

	t.Run("wuxing_custom_dir_and_prefix", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "custom-wuxing")
		got, out, err := runScenes(t, nil, "wuxing", "--dir", outDir, "--prefix", "v3_")
		if err != nil {
			t.Fatalf("scenes wuxing custom failed: %v\n%s", err, out)
		}
		want := map[string]string{
			"ARGS":                    "test ./internal/nativefeynman -run TestShellScenes -v",
			"MGG_SCENES_DIR":          outDir,
			"MGG_SCENES_PREFIX":       "v3_",
			"MGG_SCENES_SET":          "wuxing",
			"MGG_MATERIAL_SCENES_DIR": "<unset>",
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %q, want %q (all: %v)", k, got[k], v, got)
			}
		}
	})

	t.Run("readme_defaults", func(t *testing.T) {
		got, out, err := runScenes(t, []string{"MGG_SCENES_PREFIX=stale_"}, "readme")
		if err != nil {
			t.Fatalf("scenes readme failed: %v\n%s", err, out)
		}
		want := map[string]string{
			"ARGS":                    "test ./internal/nativefeynman -run TestShellScenes -count=1",
			"MGG_SCENES_DIR":          filepath.Join(wd, "docs", "images", "readme"),
			"MGG_SCENES_PREFIX":       "<unset>",
			"MGG_SCENES_SET":          "readme",
			"MGG_MATERIAL_SCENES_DIR": "<unset>",
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %q, want %q (all: %v)", k, got[k], v, got)
			}
		}
	})

	t.Run("readme_custom_dir", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "readme-out")
		got, out, err := runScenes(t, nil, "readme", "--dir="+outDir)
		if err != nil {
			t.Fatalf("scenes readme custom dir failed: %v\n%s", err, out)
		}
		if got["MGG_SCENES_DIR"] != outDir || got["MGG_SCENES_SET"] != "readme" || got["ARGS"] != "test ./internal/nativefeynman -run TestShellScenes -count=1" {
			t.Fatalf("unexpected readme custom dir result: %v", got)
		}
	})

	t.Run("material_defaults_and_custom_dir", func(t *testing.T) {
		got, out, err := runScenes(t, []string{"MGG_SCENES_DIR=/stale", "MGG_SCENES_SET=wuxing"}, "material")
		if err != nil {
			t.Fatalf("scenes material failed: %v\n%s", err, out)
		}
		want := map[string]string{
			"ARGS":                    "test ./internal/nativefeynman -run ^TestMaterialRoleScenes$ -count=1",
			"MGG_SCENES_DIR":          "<unset>",
			"MGG_SCENES_PREFIX":       "<unset>",
			"MGG_SCENES_SET":          "<unset>",
			"MGG_MATERIAL_SCENES_DIR": "/tmp/mgg",
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %q, want %q (all: %v)", k, got[k], v, got)
			}
		}

		outDir := filepath.Join(t.TempDir(), "material-out")
		got, out, err = runScenes(t, nil, "material", "--dir", outDir)
		if err != nil {
			t.Fatalf("scenes material custom dir failed: %v\n%s", err, out)
		}
		if got["MGG_MATERIAL_SCENES_DIR"] != outDir || got["ARGS"] != "test ./internal/nativefeynman -run ^TestMaterialRoleScenes$ -count=1" {
			t.Fatalf("unexpected material custom dir result: %v", got)
		}
	})

	t.Run("named_scene_set", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "plugin-pages")
		got, out, err := runScenes(t, nil, "plugin-pages", "--dir", outDir)
		if err != nil {
			t.Fatalf("scenes plugin-pages failed: %v\n%s", err, out)
		}
		want := map[string]string{
			"ARGS":                    "test ./internal/nativefeynman -run TestShellScenes -v",
			"MGG_SCENES_DIR":          outDir,
			"MGG_SCENES_PREFIX":       "<unset>",
			"MGG_SCENES_SET":          "plugin-pages",
			"MGG_MATERIAL_SCENES_DIR": "<unset>",
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %q, want %q (all: %v)", k, got[k], v, got)
			}
		}
	})

	t.Run("rejects_unknown_flag_and_material_prefix", func(t *testing.T) {
		if _, out, err := runScenes(t, nil, "--unknown"); err == nil || !strings.Contains(out, "scenes") {
			t.Fatalf("expected usage error for unknown flag, err=%v out=%q", err, out)
		}
		if _, out, err := runScenes(t, nil, "material", "--prefix", "x_"); err == nil || !strings.Contains(out, "scenes") {
			t.Fatalf("expected usage error for material --prefix, err=%v out=%q", err, out)
		}
	})
}
