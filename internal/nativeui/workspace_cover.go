package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) wantsWorkspaceCover(w workspace.WorkspaceSnapshot, prefs map[string]string, doc workspace.DocumentInfo, settingsOpen bool, sys ui.Preferences) bool {
	return w.Page == workspace.WindowPageWorkspace && w.Kind == "folder" && w.Root != "" &&
		doc.ID == "" && s.Plates != nil && !settingsOpen && artworkChoiceFromPrefs(prefs) != artworkOff &&
		!sys.ReduceTransparency && !sys.HighContrast
}

func (s *Shell) releaseWorkspaceCover() {
	s.releaseDisplayedPlate(s.plate.key, s.workspaceCover.Peek())
}
