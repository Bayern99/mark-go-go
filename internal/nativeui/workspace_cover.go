package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

func (s *Shell) wantsWorkspaceCover(w workspace.WorkspaceSnapshot, prefs map[string]string, doc workspace.DocumentInfo) bool {
	return w.Page == workspace.WindowPageWorkspace && w.Kind == "folder" && w.Root != "" &&
		doc.ID == "" && s.Plates != nil && !s.settingsVisible && artworkChoiceFromPrefs(prefs) != artworkOff && !portrait.Opaque()
}

func (s *Shell) releaseWorkspaceCover() {
	s.releaseDisplayedPlate(s.plate.key, s.workspaceCover.Peek())
}
