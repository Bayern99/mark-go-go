package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

const (
	artPreference = "mgo.workspace.artwork"
	artKeywords   = "page artwork title appearance sidebar photo scenery title heading reading 题图 插图 篇首 左栏 侧栏"
)

type workspaceArtwork uint8

const (
	artworkOff workspaceArtwork = iota
	artworkTitle
	artworkTitleAndSidebar
)

type workspaceArtRequest struct {
	store  *plates.Store
	space  string
	dark   bool
	images plates.WorkspaceImages
}

func artworkChoice(m Model) workspaceArtwork {
	switch m.Preferences[artPreference] {
	case "off":
		return artworkOff
	case "title":
		return artworkTitle
	default:
		return artworkTitleAndSidebar
	}
}

func (s *Shell) syncWorkspaceArt(c *ui.Context, m Model, doc workspace.DocumentInfo) {
	var want workspaceArtRequest
	space := spaceOf(m)
	mode := fallbackMode(doc.ViewMode, m.GenUI)
	choice := artworkChoice(m)
	visible := choice != artworkOff && s.Plates != nil && !s.settingsVisible && m.Workspace.Page != workspace.WindowPageHome && !portrait.Opaque(c)
	s.openingEnabled = visible && doc.ID != "" && mode != "markdown" && mode != "genui"
	s.sidebarArtwork = visible && s.sidebarDocked && choice == artworkTitleAndSidebar
	images := plates.WorkspaceImages{Title: s.openingEnabled || s.workspaceCoverEnabled, Relief: s.sidebarArtwork}
	if images.Title || images.Relief {
		want = workspaceArtRequest{store: s.Plates, space: space.Name, dark: s.dark, images: images}
	}
	if want != s.artRequest {
		if prev := s.artRequest.store; prev != nil && prev != want.store {
			prev.CancelWorkspace(s.WindowID)
		}
		s.artRequest = want
		s.artLoad = nil
		if want.store != nil {
			s.artLoad = want.store.PrefetchWorkspace(s.WindowID, space, s.dark, images, c.Services().Invalidate)
		}
	}
	s.openingPlate, s.sidebarRelief = s.artLoad.Images()
}

func artworkSetting(c *ui.Context, rows *portrait.Rows, m Model, a Actions) {
	rows.Row(portrait.RowSpec{Title: "Page artwork"}, func() {
		before := int(artworkChoice(m))
		selected := before
		portrait.Segmented(c, &selected, []string{"Off", "Title", "Title & sidebar"}, "Page artwork placement")
		if selected != before {
			setPreference(a, artPreference, [...]string{"off", "title", ""}[selected])
		}
	})
}
