package feynman

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/readiness"
)

func TestFeynmanReadinessResolvesExecutableWithoutStartingIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses Unix executable permissions")
	}
	home := t.TempDir()
	bin := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	wantDirs := []string{
		bin,
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".local", "share", "fnm", "aliases", "default", "bin"),
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".bun", "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
		"/usr/bin",
		"/bin",
	}

	got := CheckReadiness()
	if got.State != readiness.NotInstalled || got.Executable != "" || got.Detail == "" || got.Action == nil {
		t.Fatalf("missing Feynman readiness = %+v, want not-installed with a remedy", got)
	}
	if !slices.Equal(got.SearchedDirs, wantDirs) || got.CheckedAt.IsZero() {
		t.Fatalf("missing Feynman search evidence = %+v, want directories %v and a check time", got, wantDirs)
	}

	executable := filepath.Join(bin, "feynman")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got = CheckReadiness()
	if got.State != readiness.Unverified || got.Executable != executable {
		t.Fatalf("found Feynman readiness = %+v, want unverified at %q", got, executable)
	}
	if !slices.Equal(got.SearchedDirs, wantDirs) || got.CheckedAt.IsZero() {
		t.Fatalf("found Feynman search evidence = %+v, want directories %v and a check time", got, wantDirs)
	}
}

func TestFeynmanIgnoresRelativePathEntries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses Unix executable permissions")
	}
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	if err := os.WriteFile("feynman", []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", ".")

	got := CheckReadiness()
	if got.State != readiness.NotInstalled || slices.Contains(got.SearchedDirs, ".") {
		t.Fatalf("readiness with PATH=. = %+v, want not-installed without searching the working directory", got)
	}
}

func TestAbsoluteSearchPathDropsRelativeEntriesForTheHostPlatform(t *testing.T) {
	bin := t.TempDir()
	other := t.TempDir()
	for _, tt := range []struct {
		name string
		goos string
		env  []string
		want []string
	}{
		{name: "macOS keeps a lowercase lookalike key", goos: "darwin", env: []string{"PATH=" + bin, "Path=.:" + other}, want: []string{"PATH=" + bin, "Path=.:" + other}},
		{name: "Windows matches the PATH key case-insensitively", goos: "windows", env: []string{"Path=." + string(os.PathListSeparator) + bin}, want: []string{"Path=" + bin}},
		{name: "Windows rewrites every PATH entry", goos: "windows", env: []string{"PATH=.:..", "Path=" + bin + string(os.PathListSeparator) + "."}, want: []string{"PATH=", "Path=" + bin}},
		{name: "Unix keeps a lookalike key", goos: "linux", env: []string{"PATHX=.:" + bin, "path=.:" + bin}, want: []string{"PATHX=.:" + bin, "path=.:" + bin}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := slices.Clone(tt.env)
			if got := absoluteSearchPathFor(tt.goos, env); !slices.Equal(got, tt.want) {
				t.Fatalf("absoluteSearchPathFor(%q) = %q, want %q", tt.goos, got, tt.want)
			}
		})
	}
}
