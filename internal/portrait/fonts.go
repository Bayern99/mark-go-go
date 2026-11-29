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
	files, err := fs.Glob(typefaces, "fonts/*.[ot]tf")
	if err != nil {
		return err
	}
	for _, path := range files {
		contents, err := typefaces.ReadFile(path)
		if err != nil {
			return err
		}
		var name string
		switch {
		case strings.Contains(path, "IBMPlexSansSC"):
			name = "IBM Plex Sans SC"
		case strings.Contains(path, "inter-display"):
			name = "Inter Display"
		case strings.Contains(path, "inter-"):
			name = "Inter"
		case strings.Contains(path, "ibm-plex-mono"):
			name = "IBM Plex Mono"
		case strings.Contains(path, "Phosphor"):
			name = "Phosphor"
		case strings.HasPrefix(path, "fonts/libertinus-sans-"):
			name = FontWelcome
		}
		if err := ui.RegisterFont(contents, name); err != nil {
			return fmt.Errorf("load %s: %w", path, err)
		}
	}
	return nil
})
