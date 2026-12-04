package hanfonts

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/egoist/mygo/ui"
)

//go:embed *.ttf *.txt
var Files embed.FS

const Family = "IBM Plex Sans SC"

func Register() error {
	files, err := fs.Glob(Files, "*.[ot]tf")
	if err != nil {
		return err
	}
	for _, path := range files {
		contents, err := Files.ReadFile(path)
		if err != nil {
			return err
		}
		if err := ui.RegisterFont(contents, Family); err != nil {
			return fmt.Errorf("load %s: %w", path, err)
		}
	}
	return nil
}
