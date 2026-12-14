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

func artworkChoiceFromPrefs(prefs map[string]string) workspaceArtwork {
	switch prefs[artPreference] {
	case "off":
		return artworkOff
	case "title":
		return artworkTitle
	default:
		return artworkTitleAndSidebar
	}
}

func (s *Shell) syncWorkspaceArt(c *ui.Context, page workspace.WindowPage, space portrait.Space, doc workspace.DocumentInfo, genui bool, prefs map[string]string) {
	var want workspaceArtRequest
	mode := fallbackMode(doc.ViewMode, genui)
	choice := artworkChoiceFromPrefs(prefs)
	visible := choice != artworkOff && s.Plates != nil && !s.settingsVisible && page != workspace.WindowPageHome && !portrait.Opaque()
	openingEnabled := visible && doc.ID != "" && mode != "markdown" && mode != "genui"
	sidebarArtwork := visible && s.sidebarDocked.Peek() && choice == artworkTitleAndSidebar
	images := plates.WorkspaceImages{Title: openingEnabled || s.workspaceCoverEnabled.Peek(), Relief: sidebarArtwork}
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
			s.artLoad = want.store.PrefetchWorkspace(s.WindowID, space, s.dark, images, func() {
				c.Post(func() {
					openingPlate, sidebarRelief := s.artLoad.Images()
					s.openingPlate.Set(openingPlate)
					s.sidebarRelief.Set(sidebarRelief)
					s.artTick.Update(func(v uint64) uint64 { return v + 1 })
				})
			})
		}
	}
	openingPlate, sidebarRelief := s.artLoad.Images()
	s.openingEnabled.Set(openingEnabled)
	s.openingPlate.Set(openingPlate)
	s.sidebarArtwork.Set(sidebarArtwork)
	s.sidebarRelief.Set(sidebarRelief)
}

func (s *Shell) artworkSetting(rows *portrait.Rows, a Actions) {
	rows.Row(portrait.RowSpec{Title: "Page artwork"}, func() {
		selected := ui.NewSignal(int(artworkChoiceFromPrefs(s.state.Preferences.Peek())))
		ui.Watch(func() int {
			return int(artworkChoiceFromPrefs(s.state.Preferences.Get()))
		}, func(v, _ int) {
			selected.Set(v)
		})
		ui.Watch(selected.Get, func(v, prev int) {
			if v != prev && v >= 0 && v < 3 {
				want := [...]string{"off", "title", ""}[v]
				if s.state.Preferences.Peek()[artPreference] != want {
					setPreference(a, artPreference, want)
				}
			}
		})
		portrait.Segmented(selected, []string{"Off", "Title", "Title & sidebar"}, "Page artwork placement")
	})
}
