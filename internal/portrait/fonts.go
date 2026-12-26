package portrait

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed fonts
var typefaces embed.FS

var RegisterFonts = sync.OnceValue(func() error {
	if err := registerTypefaces(typefaces, ui.RegisterFont); err != nil {
		return err
	}
	return registerHanFonts()
})

func registerTypefaces(filesystem fs.FS, register func([]byte, string) error) error {
	files, err := fs.Glob(filesystem, "fonts/*.[ot]tf")
	if err != nil {
		return err
	}
	hasDisplay := false
	for _, path := range files {
		if strings.HasPrefix(path, "fonts/inter-display-") {
			hasDisplay = true
			break
		}
	}
	for _, path := range files {
		contents, err := fs.ReadFile(filesystem, path)
		if err != nil {
			return err
		}
		variable := path == "fonts/InterVariable.ttf" || path == "fonts/InterVariable-Italic.ttf" ||
			path == "fonts/inter-variable.ttf" || path == "fonts/inter-variable-italic.ttf"
		var name string
		switch {
		case strings.Contains(path, "inter-display"):
			name = "Inter Display"
		case variable || strings.Contains(path, "inter-"):
			name = "Inter"
		case strings.Contains(path, "ibm-plex-mono"):
			name = "IBM Plex Mono"
		case strings.Contains(path, "Phosphor"):
			name = "Phosphor"
		case strings.HasPrefix(path, "fonts/libertinus-sans-"):
			name = FontWelcome
		}
		if err := register(contents, name); err != nil {
			return fmt.Errorf("load %s: %w", path, err)
		}
		if variable && !hasDisplay {
			if err := register(contents, "Inter Display"); err != nil {
				return fmt.Errorf("alias %s as Inter Display: %w", path, err)
			}
		}
	}
	return nil
}
