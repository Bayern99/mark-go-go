package appsign

import (
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	IdentityEnv = "MARKGOGO_SIGN_IDENTITY"
	KeychainEnv = "MARKGOGO_SIGN_KEYCHAIN"
	AdHocWarn   = "ad-hoc 签名会让 macOS 每次升级重新询问文件夹权限"
)

type Options struct {
	Identity string
	Keychain string
	Stdout   io.Writer
	Stderr   io.Writer
	LookPath func(string) (string, error)
	Run      func(name string, args ...string) error
	Output   func(name string, args ...string) ([]byte, error)
}

func IdentityFromEnv() string {
	return strings.TrimSpace(os.Getenv(IdentityEnv))
}

func KeychainFromEnv() string {
	return strings.TrimSpace(os.Getenv(KeychainEnv))
}

func Resolve(opts Options) Options {
	if opts.Identity == "" {
		opts.Identity = IdentityFromEnv()
	}
	if opts.Keychain == "" {
		opts.Keychain = KeychainFromEnv()
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.LookPath == nil {
		opts.LookPath = exec.LookPath
	}
	if opts.Run == nil {
		opts.Run = func(name string, args ...string) error {
			cmd := exec.Command(name, args...)
			cmd.Stdout = opts.Stdout
			cmd.Stderr = opts.Stderr
			return cmd.Run()
		}
	}
	if opts.Output == nil {
		opts.Output = func(name string, args ...string) ([]byte, error) {
			return exec.Command(name, args...).Output()
		}
	}
	return opts
}

func SignApp(app string, opts Options) error {
	opts = Resolve(opts)
	identity := opts.Identity
	if identity == "" {
		identity = "-"
		fmt.Fprintln(opts.Stderr, AdHocWarn)
	} else {
		resolved, err := resolveIdentity(identity, opts.Keychain, opts)
		if err != nil {
			return err
		}
		identity = resolved
	}
	if _, err := opts.LookPath("codesign"); err != nil {
		if identity != "-" {
			return fmt.Errorf("codesign is required to sign with %s", opts.Identity)
		}
		return nil
	}
	nested, err := nestedCode(app)
	if err != nil {
		return err
	}
	for _, path := range nested {
		if err := opts.Run("codesign", codesignArgs(path, identity, opts.Keychain)...); err != nil {
			return fmt.Errorf("codesign %s: %w", path, err)
		}
	}
	if err := opts.Run("codesign", codesignArgs(app, identity, opts.Keychain)...); err != nil {
		return fmt.Errorf("codesign %s: %w", app, err)
	}
	return nil
}

func resolveIdentity(identity, keychain string, opts Options) (string, error) {
	if isSHA1(identity) {
		return identity, nil
	}
	if _, err := opts.LookPath("security"); err != nil {
		return identity, nil
	}
	args := []string{"find-identity", "-p", "codesigning"}
	if keychain != "" {
		args = append(args, keychain)
	}
	out, err := opts.Output("security", args...)
	if err != nil {
		return identity, nil
	}
	needle := `"` + identity + `"`
	var hashes []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, needle) {
			continue
		}
		for _, field := range strings.Fields(line) {
			if !isSHA1(field) {
				continue
			}
			key := strings.ToUpper(field)
			if seen[key] {
				continue
			}
			seen[key] = true
			hashes = append(hashes, field)
		}
	}
	switch len(hashes) {
	case 0:
		return identity, nil
	case 1:
		return hashes[0], nil
	default:
		return "", fmt.Errorf("multiple code-signing identities named %s", identity)
	}
}

func isSHA1(value string) bool {
	if len(value) != 40 {
		return false
	}
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

func codesignArgs(path, identity, keychain string) []string {
	args := []string{"--force", "--sign", identity}
	if keychain != "" {
		args = append(args, "--keychain", keychain)
	}
	return append(args, path)
}

func nestedCode(app string) ([]string, error) {
	roots := []string{
		filepath.Join(app, "Contents", "Resources"),
		filepath.Join(app, "Contents", "Frameworks"),
		filepath.Join(app, "Contents", "PlugIns"),
	}
	var files, bundles []string
	for _, root := range roots {
		info, err := os.Lstat(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if !info.IsDir() {
			continue
		}
		err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type()&fs.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				if path != root && isBundle(path) {
					bundles = append(bundles, path)
				}
				return nil
			}
			ok, err := isMachO(path)
			if err != nil {
				return err
			}
			if ok {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	var nested []string
	nested = append(nested, files...)
	for _, bundle := range bundles {
		if bundleContainsCode(bundle, files) {
			nested = append(nested, bundle)
		}
	}
	sort.SliceStable(nested, func(i, j int) bool {
		di := strings.Count(nested[i], string(os.PathSeparator))
		dj := strings.Count(nested[j], string(os.PathSeparator))
		if di != dj {
			return di > dj
		}
		return nested[i] < nested[j]
	})
	return nested, nil
}

func bundleContainsCode(bundle string, files []string) bool {
	prefix := bundle + string(os.PathSeparator)
	for _, file := range files {
		if strings.HasPrefix(file, prefix) {
			return true
		}
	}
	return false
}

func isBundle(dir string) bool {
	switch strings.ToLower(filepath.Ext(dir)) {
	case ".app", ".appex", ".bundle", ".framework", ".plugin", ".xpc":
	default:
		return false
	}
	for _, plist := range []string{"Contents/Info.plist", "Resources/Info.plist", "Info.plist"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(plist))); err == nil {
			return true
		}
	}
	return false
}

func isMachO(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var head [8]byte
	n, err := io.ReadFull(f, head[:])
	if err != nil && n < 4 {
		return false, nil
	}
	magic := binary.BigEndian.Uint32(head[:4])
	switch magic {
	case 0xfeedface, 0xfeedfacf, 0xcefaedfe, 0xcffaedfe:
		return true, nil
	case 0xcafebabe, 0xcafebabf:
	default:
		return false, nil
	}
	if n < 8 {
		return false, nil
	}
	nfat := binary.BigEndian.Uint32(head[4:])
	if magic == 0xcafebabe && nfat >= 20 {
		return false, nil
	}
	return true, nil
}
