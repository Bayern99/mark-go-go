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
