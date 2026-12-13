package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) wantsWorkspaceCover(c *ui.Context, m Model, doc workspace.DocumentInfo) bool {
	return m.Workspace.Page == workspace.WindowPageWorkspace && m.Workspace.Kind == "folder" && m.Workspace.Root != "" &&
		doc.ID == "" && s.Plates != nil && !s.settingsVisible && artworkChoice(m) != artworkOff && !portrait.Opaque(c)
}

func (s *Shell) releaseWorkspaceCover(c *ui.Context) {
	s.releaseDisplayedPlate(c, s.plate.key, s.workspaceCover)
}
