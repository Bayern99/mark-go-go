package fsutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func WriteFileAtomic(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return WriteFileAtomicMode(path, data, mode)
}

func WriteFileAtomicMode(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if err := f.Chmod(mode); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func ResolveToolPath(dir, loc string) string {
	p := loc
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	p = filepath.Clean(p)
	rest := ""
	for {
		resolved, err := filepath.EvalSymlinks(p)
		if err == nil {
			p = resolved
			break
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = parent
	}
	p = filepath.Join(p, rest)
	if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			p = resolved
		}
	}
	return p
}

func CanonicalPath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	return ResolveToolPath(abs, abs)
}

func SameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if ca, cb := CanonicalPath(a), CanonicalPath(b); ca != "" && ca == cb {
		return true
	}
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}

func SameRoot(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return CanonicalPath(a) == CanonicalPath(b)
}

func FolderContains(root, file string) bool {
	if root == "" || file == "" {
		return false
	}
	root = CanonicalPath(root)
	file = CanonicalPath(file)
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func DeepestRoot(file string, roots []string) string {
	var best, bestCanon string
	for _, root := range roots {
		if !FolderContains(root, file) {
			continue
		}
		canon := CanonicalPath(root)
		if best == "" || len(canon) > len(bestCanon) {
			best = root
			bestCanon = canon
		}
	}
	return best
}

type hostLayout struct {
	goos string
	home string
	env  func(string) string
}

func currentHostLayout() hostLayout {
	home, _ := os.UserHomeDir()
	return hostLayout{goos: runtime.GOOS, home: home, env: os.Getenv}
}

const windowsDefaultPathExt = ".COM;.EXE;.BAT;.CMD"

func DefaultUserBinDirs() []string {
	return userBinDirsFor(currentHostLayout())
}

func userBinDirsFor(host hostLayout) []string {
	if host.goos == "windows" {
		return windowsUserBinDirsFor(host)
	}
	return StableUserBinDirsFor(host.home, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin")
}

func windowsUserBinDirsFor(host hostLayout) []string {
	profile := host.env("USERPROFILE")
	if profile == "" {
		profile = host.home
	}
	var dirs []string
	for _, dir := range []string{
		windowsDirUnder(host.env("APPDATA"), "npm"),
		windowsDirUnder(profile, ".local", "bin"),
		windowsDirUnder(host.env("LOCALAPPDATA"), "Programs"),
		windowsDirUnder(profile, ".volta", "bin"),
		windowsDirUnder(profile, ".bun", "bin"),
		windowsDirUnder(profile, "scoop", "shims"),
		windowsDirUnder(host.env("LOCALAPPDATA"), "fnm_multishells"),
		host.env("NVM_SYMLINK"),
	} {
		if dir != "" {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func windowsDirUnder(base string, parts ...string) string {
	if base == "" {
		return ""
	}
	return filepath.Join(append([]string{base}, parts...)...)
}

func IsPathEnvKey(goos, key string) bool {
	return key == "PATH" || goos == "windows" && strings.EqualFold(key, "PATH")
}

func StableUserBinDirsFor(home string, system ...string) []string {
	var dirs []string
	if home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".local", "share", "fnm", "aliases", "default", "bin"),
		)
		versions, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin"))
		sort.Sort(sort.Reverse(sort.StringSlice(versions)))
		dirs = append(dirs, versions...)
		dirs = append(dirs,
			filepath.Join(home, ".volta", "bin"),
			filepath.Join(home, ".bun", "bin"),
		)
	}
	return append(dirs, system...)
}

func WithUserBinPath(env []string) []string {
	host := currentHostLayout()
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if IsPathEnvKey(host.goos, key) {
			continue
		}
		out = append(out, entry)
	}
	dirs := executableSearchDirsFor(host, env, userBinDirsFor(host))
	return append(out, "PATH="+strings.Join(dirs, string(os.PathListSeparator)))
}

func ExecutableSearchDirs(env []string, extraDirs []string) []string {
	return executableSearchDirsFor(currentHostLayout(), env, extraDirs)
}

func executableSearchDirsFor(host hostLayout, env []string, extraDirs []string) []string {
	pathValue := host.env("PATH")
	if env != nil {
		pathValue = ""
		for _, entry := range env {
			key, value, _ := strings.Cut(entry, "=")
			if IsPathEnvKey(host.goos, key) {
				pathValue = value
				break
			}
		}
	}
	candidates := append(filepath.SplitList(pathValue), extraDirs...)
	dirs := make([]string, 0, len(candidates))
	seen := make(map[string]bool, len(candidates))
	for _, dir := range candidates {
		if dir == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		dirs = append(dirs, dir)
	}
	return dirs
}

type ExecutableResolution struct {
	Path         string
	SearchedDirs []string
}

func ResolveExecutable(command string, env []string, extraDirs []string) (string, bool) {
	resolved := ResolveExecutableDetails(command, env, extraDirs)
	return resolved.Path, resolved.Path != ""
}

func ResolveExecutableDetails(command string, env []string, extraDirs []string) ExecutableResolution {
	return resolveExecutableDetailsFor(currentHostLayout(), command, env, extraDirs)
}

func resolveExecutableDetailsFor(host hostLayout, command string, env []string, extraDirs []string) ExecutableResolution {
	if command == "" {
		return ExecutableResolution{}
	}
	pathExt := pathExtFor(host, env)
	if strings.ContainsRune(command, '/') || strings.ContainsRune(command, os.PathSeparator) {
		for _, candidate := range executableNames(host.goos, pathExt, command) {
			if isExecutableFile(host.goos, candidate) {
				return ExecutableResolution{Path: candidate}
			}
		}
		return ExecutableResolution{}
	}
	resolved := ExecutableResolution{SearchedDirs: executableSearchDirsFor(host, env, extraDirs)}
	if env == nil {
		if path, err := exec.LookPath(command); err == nil {
			resolved.Path = path
			return resolved
		}
	} else if found, ok := findExecutableInDirs(host.goos, pathExt, resolved.SearchedDirs, command); ok {
		resolved.Path = found
		return resolved
	}
	if env == nil {
		resolved.Path, _ = findExecutableInDirs(host.goos, pathExt, extraDirs, command)
	}
	return resolved
}

func pathExtFor(host hostLayout, env []string) string {
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(key, "PATHEXT") {
			return value
		}
	}
	return host.env("PATHEXT")
}

func windowsPathExtList(value string) []string {
	if value == "" {
		value = windowsDefaultPathExt
	}
	var exts []string
	for _, ext := range strings.Split(value, ";") {
		if ext == "" {
			continue
		}
		if ext[0] != '.' {
			ext = "." + ext
		}
		exts = append(exts, ext)
	}
	return exts
}

func executableNames(goos, pathExt, name string) []string {
	if goos != "windows" || filepath.Ext(name) != "" {
		return []string{name}
	}
	exts := windowsPathExtList(pathExt)
	names := make([]string, 0, len(exts))
	for _, ext := range exts {
		names = append(names, name+ext)
	}
	return names
}

func isExecutableFile(goos, path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return goos == "windows" || info.Mode().Perm()&0o111 != 0
}

func findExecutableInDirs(goos, pathExt string, dirs []string, name string) (string, bool) {
	candidates := executableNames(goos, pathExt, name)
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for _, candidateName := range candidates {
			candidate := filepath.Join(dir, candidateName)
			if isExecutableFile(goos, candidate) {
				return candidate, true
			}
		}
	}
	return "", false
}

func MarkdownName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown")
}

func SkipDirName(name string) bool {
	switch name {
	case ".git", "node_modules", ".hg", ".svn", "__pycache__", ".next", "dist", "build":
		return true
	default:
		return strings.HasPrefix(name, ".") && name != "."
	}
}
