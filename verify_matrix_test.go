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
		t.Skip("bash is not installed")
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
		t.Skip("bash is not installed")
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
