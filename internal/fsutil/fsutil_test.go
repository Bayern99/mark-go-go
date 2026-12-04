package fsutil

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestWriteFileAtomicPreservesModeAndCreatesAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	if err := WriteFileAtomicMode(path, []byte("first"), 0o600); err != nil {
		t.Fatalf("WriteFileAtomicMode: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}

	if err := WriteFileAtomic(path, []byte("second")); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "second" {
		t.Fatalf("contents = %q, %v; want second", got, err)
	}
	info2, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat after overwrite: %v", err)
	}
	if runtime.GOOS != "windows" && info2.Mode().Perm() != 0o600 {
		t.Fatalf("preserved mode = %v, want 0600", info2.Mode().Perm())
	}

	missing := filepath.Join(dir, "missing", "file.txt")
	if err := WriteFileAtomic(missing, []byte("nope")); err == nil {
		t.Fatal("expected error writing into non-existent directory")
	}
}

func TestPathCanonicalizationAndContainment(t *testing.T) {
	realDir := t.TempDir()
	realFile := filepath.Join(realDir, "note.md")
	if err := os.WriteFile(realFile, []byte("# Hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	aliasParent := t.TempDir()
	aliasDir := filepath.Join(aliasParent, "alias")
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Skip(err)
	}

	aliasFile := filepath.Join(aliasDir, "note.md")
	if !SameRoot(realDir, aliasDir) {
		t.Fatalf("SameRoot(%q, %q) = false, want true", realDir, aliasDir)
	}
	if !SameFile(realFile, aliasFile) {
		t.Fatalf("SameFile(%q, %q) = false, want true", realFile, aliasFile)
	}
	if !FolderContains(realDir, filepath.Join(aliasDir, "nested", "future.md")) {
		t.Fatal("FolderContains failed across symlinked root for future file")
	}
	if FolderContains(realDir, filepath.Join(aliasParent, "outside.md")) {
		t.Fatal("FolderContains accepted file outside root")
	}

	subDir := filepath.Join(realDir, "sub")
	if err := os.Mkdir(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	subFile := filepath.Join(subDir, "deep.md")
	if got := DeepestRoot(subFile, []string{realDir, subDir}); got != subDir {
		t.Fatalf("DeepestRoot = %q, want %q", got, subDir)
	}
}

func TestResolveExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executable bit test is POSIX-specific")
	}
	binDir := t.TempDir()
	extraDir := t.TempDir()
	pathHit := writeTestExecutable(t, binDir, "path-tool")
	extraHit := writeTestExecutable(t, extraDir, "extra-tool")
	explicit := writeTestExecutable(t, binDir, "explicit-tool")
	nonExec := filepath.Join(binDir, "non-executable")
	if err := os.WriteFile(nonExec, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name      string
		command   string
		env       []string
		extraDirs []string
		wantPath  string
		wantDirs  []string
	}{
		{name: "PATH hit", command: "path-tool", env: []string{"PATH=" + binDir}, wantPath: pathHit, wantDirs: []string{binDir}},
		{name: "extra directory hit", command: "extra-tool", env: []string{"PATH=" + binDir}, extraDirs: []string{extraDir}, wantPath: extraHit, wantDirs: []string{binDir, extraDir}},
		{name: "not found", command: "missing-tool", env: []string{"PATH=" + binDir}, extraDirs: []string{extraDir}, wantDirs: []string{binDir, extraDir}},
		{name: "executable explicit path", command: explicit, wantPath: explicit},
		{name: "missing explicit path", command: filepath.Join(binDir, "missing-explicit")},
		{name: "non-executable explicit path", command: nonExec},
		{name: "non-executable PATH entry", command: "non-executable", env: []string{"PATH=" + binDir}, wantDirs: []string{binDir}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := ResolveExecutableDetails(tt.command, tt.env, tt.extraDirs)
			if got.Path != tt.wantPath || !slices.Equal(got.SearchedDirs, tt.wantDirs) {
				t.Fatalf("ResolveExecutableDetails = %+v, want path %q and directories %v", got, tt.wantPath, tt.wantDirs)
			}
			path, ok := ResolveExecutable(tt.command, tt.env, tt.extraDirs)
			if path != tt.wantPath || ok != (tt.wantPath != "") {
				t.Fatalf("ResolveExecutable = (%q, %v), want (%q, %v)", path, ok, tt.wantPath, tt.wantPath != "")
			}
		})
	}
}

func TestMarkdownAndSkipDirHelpers(t *testing.T) {
	for _, name := range []string{"note.md", "README.MARKDOWN", "a/b.Md"} {
		if !MarkdownName(name) {
			t.Errorf("MarkdownName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"image.png", "file.txt", "md"} {
		if MarkdownName(name) {
			t.Errorf("MarkdownName(%q) = true, want false", name)
		}
	}
	for _, dir := range []string{".git", "node_modules", ".hidden", "build", "dist"} {
		if !SkipDirName(dir) {
			t.Errorf("SkipDirName(%q) = false, want true", dir)
		}
	}
	for _, dir := range []string{".", "notes", "Research"} {
		if SkipDirName(dir) {
			t.Errorf("SkipDirName(%q) = true, want false", dir)
		}
	}
}

func TestLimitBufferRetainsTailAndIsConcurrencySafe(t *testing.T) {
	buf := NewLimitBuffer(5)
	_, _ = buf.Write([]byte("abcdef"))
	_, _ = buf.Write([]byte("gh\n\n"))
	if got := buf.Tail(); got != "fgh" {
		t.Fatalf("Tail() = %q, want %q", got, "fgh")
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				_, _ = buf.Write([]byte("123456"))
				_ = buf.Tail()
			}
		}()
	}
	wg.Wait()
}

func writeTestExecutable(t *testing.T, dir, name string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", dir, err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
	return path
}

func TestStableUserBinDirsFindToolsWithoutShellInitialization(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses the Unix search directories and bare executable names")
	}
	home := t.TempDir()
	fnmBin := filepath.Join(home, ".local", "share", "fnm", "aliases", "default", "bin")
	writeTestExecutable(t, fnmBin, "codex-acp")
	writeTestExecutable(t, fnmBin, "node")

	nodeV24 := filepath.Join(home, ".nvm", "versions", "node", "v24.20.0", "bin")
	writeTestExecutable(t, nodeV24, "codex")
	nodeV22 := filepath.Join(home, ".nvm", "versions", "node", "v22.11.0", "bin")
	writeTestExecutable(t, nodeV22, "codex")

	transient := filepath.Join(home, ".local", "state", "fnm_multishells", "4242_1", "bin")
	writeTestExecutable(t, transient, "agy")

	barePath := []string{"PATH=/usr/bin:/bin"}
	dirs := StableUserBinDirsFor(home, "/opt/homebrew/bin", "/usr/local/bin")
	for _, want := range []string{
		filepath.Join(home, ".local", "bin"),
		fnmBin,
		nodeV24,
		nodeV22,
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".bun", "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
	} {
		if !slices.Contains(dirs, want) {
			t.Errorf("StableUserBinDirsFor is missing %q; got %v", want, dirs)
		}
	}
	for _, dir := range dirs {
		if strings.Contains(dir, "fnm_multishells") {
			t.Fatalf("StableUserBinDirsFor keeps the transient fnm directory %q", dir)
		}
	}

	if found, ok := ResolveExecutable("codex-acp", barePath, dirs); !ok || found != filepath.Join(fnmBin, "codex-acp") {
		t.Fatalf("codex-acp resolved to %q, %t; want %q", found, ok, filepath.Join(fnmBin, "codex-acp"))
	}
	if found, ok := ResolveExecutable("node", barePath, dirs); !ok || found != filepath.Join(fnmBin, "node") {
		t.Fatalf("node resolved to %q, %t; want the fnm default alias %q", found, ok, filepath.Join(fnmBin, "node"))
	}
	if found, ok := ResolveExecutable("codex", barePath, dirs); !ok || !strings.HasPrefix(found, filepath.Join(home, ".nvm", "versions", "node")) {
		t.Fatalf("codex resolved to %q, %t; want an nvm node directory", found, ok)
	}
	if _, ok := ResolveExecutable("agy", barePath, dirs); ok {
		t.Fatal("a transient fnm_multishells directory served agy")
	}
}

func TestWindowsUserBinDirsUseOnlyWindowsLocations(t *testing.T) {
	home := t.TempDir()
	appData := filepath.Join(home, "AppData", "Roaming")
	localAppData := filepath.Join(home, "AppData", "Local")
	nvmSymlink := filepath.Join(home, "nvm4w", "nodejs")
	env := map[string]string{
		"APPDATA":      appData,
		"LOCALAPPDATA": localAppData,
		"USERPROFILE":  home,
		"NVM_SYMLINK":  nvmSymlink,
	}
	host := hostLayout{goos: "windows", home: home, env: func(key string) string { return env[key] }}
	want := []string{
		filepath.Join(appData, "npm"),
		filepath.Join(home, ".local", "bin"),
		filepath.Join(localAppData, "Programs"),
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".bun", "bin"),
		filepath.Join(home, "scoop", "shims"),
		filepath.Join(localAppData, "fnm_multishells"),
		nvmSymlink,
	}
	if got := userBinDirsFor(host); !slices.Equal(got, want) {
		t.Fatalf("userBinDirsFor(windows) = %v, want %v", got, want)
	}
	for _, dir := range userBinDirsFor(host) {
		for _, unix := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"} {
			if dir == unix {
				t.Fatalf("Windows search directories include the Unix path %q", unix)
			}
		}
	}
}

func TestWindowsUserBinDirsDropLocationsTheEnvironmentDoesNotName(t *testing.T) {
	home := t.TempDir()
	host := hostLayout{goos: "windows", home: home, env: func(string) string { return "" }}
	want := []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".bun", "bin"),
		filepath.Join(home, "scoop", "shims"),
	}
	if got := userBinDirsFor(host); !slices.Equal(got, want) {
		t.Fatalf("userBinDirsFor(windows) = %v, want %v", got, want)
	}
}

func TestWindowsResolutionFollowsPathextAndSkipsBareFiles(t *testing.T) {
	bin := t.TempDir()
	for name, mode := range map[string]os.FileMode{
		"tool":        0o755,
		"tool.EXE":    0o644,
		"bare-only":   0o755,
		"report.bat":  0o644,
		"command.CMD": 0o644,
		"dot.cmd":     0o644,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("fixture\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	windows := hostLayout{goos: "windows", env: func(string) string { return "" }}
	darwin := hostLayout{goos: "darwin", env: func(string) string { return "" }}

	for _, tt := range []struct {
		name    string
		host    hostLayout
		env     []string
		command string
		want    string
	}{
		{name: "Windows appends the default PATHEXT", host: windows, env: []string{"PATH=" + bin}, command: "tool", want: filepath.Join(bin, "tool.EXE")},
		{name: "Windows skips a bare file without an extension", host: windows, env: []string{"PATH=" + bin}, command: "bare-only"},
		{name: "Windows reads PATHEXT from the environment", host: windows, env: []string{"PATH=" + bin, "PATHEXT=.CMD"}, command: "command", want: filepath.Join(bin, "command.CMD")},
		{name: "Windows adds a missing extension dot", host: windows, env: []string{"PATH=" + bin, "PATHEXT=cmd"}, command: "dot", want: filepath.Join(bin, "dot.cmd")},
		{name: "Windows looks up a name that already has an extension", host: windows, env: []string{"PATH=" + bin}, command: "report.bat", want: filepath.Join(bin, "report.bat")},
		{name: "Windows finds PATH under any key case", host: windows, env: []string{"Path=" + bin}, command: "tool", want: filepath.Join(bin, "tool.EXE")},
		{name: "macOS keeps the bare executable", host: darwin, env: []string{"PATH=" + bin}, command: "tool", want: filepath.Join(bin, "tool")},
		{name: "macOS ignores PATHEXT", host: darwin, env: []string{"PATH=" + bin, "PATHEXT=.CMD"}, command: "dot"},
		{name: "macOS keeps a bare file without an extension", host: darwin, env: []string{"PATH=" + bin}, command: "bare-only", want: filepath.Join(bin, "bare-only")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && tt.host.goos != "windows" {
				t.Skip("a Windows file system does not carry the Unix executable bit")
			}
			got := resolveExecutableDetailsFor(tt.host, tt.command, tt.env, nil)
			if got.Path != tt.want {
				t.Fatalf("resolveExecutableDetailsFor(%q) = %q, want %q", tt.command, got.Path, tt.want)
			}
		})
	}
}

func TestWindowsResolutionSearchesExtraDirectoriesWithPathext(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "feynman.CMD"), []byte("fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "feynman"), []byte("fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	host := hostLayout{goos: "windows", env: func(string) string { return "" }}
	got := resolveExecutableDetailsFor(host, "feynman", []string{"PATH=" + t.TempDir()}, []string{bin})
	if want := filepath.Join(bin, "feynman.CMD"); got.Path != want {
		t.Fatalf("resolveExecutableDetailsFor with an extra directory = %q, want %q", got.Path, want)
	}
}

func TestDefaultUserBinDirsFollowTheHostPlatform(t *testing.T) {
	dirs := DefaultUserBinDirs()
	if runtime.GOOS == "windows" {
		if len(dirs) == 0 {
			t.Fatal("DefaultUserBinDirs is empty on Windows")
		}
		for _, dir := range dirs {
			if !filepath.IsAbs(dir) {
				t.Errorf("DefaultUserBinDirs holds the relative path %q", dir)
			}
			for _, unix := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"} {
				if dir == unix {
					t.Errorf("DefaultUserBinDirs holds the Unix path %q", unix)
				}
			}
		}
		return
	}
	for _, want := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"} {
		if !slices.Contains(dirs, want) {
			t.Errorf("DefaultUserBinDirs is missing %q; got %v", want, dirs)
		}
	}
}

func TestHostResolutionFollowsTheNativeExecutableRules(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	var want string
	if runtime.GOOS == "windows" {
		for _, name := range []string{"tool.CMD", "tool.EXE"} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte("fixture\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want = filepath.Join(bin, "tool.EXE")
	} else {
		want = writeTestExecutable(t, bin, "tool")
	}
	got, ok := ResolveExecutable("tool", nil, nil)
	if !ok || !sameTestPath(got, want) {
		t.Fatalf("ResolveExecutable(tool) = %q, %t; want %q", got, ok, want)
	}
}

func sameTestPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return a == b
}
