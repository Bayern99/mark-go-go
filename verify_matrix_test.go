package main

import (
	"os"
	"os/exec"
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
	for _, want := range []string{"scripts/verify.sh checks", "scripts/verify.sh premerge", `scripts/verify.sh race "$GROUP"`} {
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

func TestCIPremergeCoversLinuxAndMacOS(t *testing.T) {
	ci := readCI(t)
	_, after, ok := strings.Cut(ci, "\n  premerge:\n")
	if !ok {
		t.Fatal("ci.yml has no premerge job")
	}
	block := after
	if idx := regexp.MustCompile(`\n  [a-zA-Z0-9_-]+:\n`).FindStringIndex(after); idx != nil {
		block = after[:idx[0]]
	}
	for _, want := range []string{"ubuntu-24.04", "macos-15", "timeout-minutes:", "scripts/verify.sh premerge"} {
		if !strings.Contains(block, want) {
			t.Errorf("ci.yml premerge job missing %q", want)
		}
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
