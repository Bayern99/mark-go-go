package appsign

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	return opts
}

func SignApp(app string, opts Options) error {
	opts = Resolve(opts)
	identity := opts.Identity
	if identity == "" {
		identity = "-"
		fmt.Fprintln(opts.Stderr, AdHocWarn)
	} else {
		identity = resolveIdentity(identity, opts.Keychain)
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

func resolveIdentity(identity, keychain string) string {
	if isSHA1(identity) {
		return identity
	}
	args := []string{"find-identity", "-p", "codesigning"}
	if keychain != "" {
		args = append(args, keychain)
	}
	out, err := exec.Command("security", args...).Output()
	if err != nil {
		return identity
	}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, `"`+identity+`"`) && !strings.Contains(line, identity) {
			continue
		}
		fields := strings.Fields(line)
		for _, field := range fields {
			if isSHA1(field) {
				return field
			}
		}
	}
	return identity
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
	}
	var files []string
	for _, root := range roots {
		info, err := os.Stat(root)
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
			if d.IsDir() {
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
	return files, nil
}

func isMachO(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var magic [4]byte
	n, err := f.Read(magic[:])
	if err != nil && n < 4 {
		return false, nil
	}
	switch magic {
	case [4]byte{0xfe, 0xed, 0xfa, 0xce},
		[4]byte{0xce, 0xfa, 0xed, 0xfe},
		[4]byte{0xfe, 0xed, 0xfa, 0xcf},
		[4]byte{0xcf, 0xfa, 0xed, 0xfe},
		[4]byte{0xca, 0xfe, 0xba, 0xbe},
		[4]byte{0xbe, 0xba, 0xfe, 0xca}:
		return true, nil
	}
	return false, nil
}
