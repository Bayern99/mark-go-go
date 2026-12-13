package nativeui

import (
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type tabDocKey struct {
	id, name, path string
}

func (s *Shell) cachedTabLabels(docs []workspace.DocumentInfo) map[string]string {
	if len(s.tabCacheDocs) == len(docs) && s.tabCacheLabels != nil {
		match := true
		for i, d := range docs {
			k := s.tabCacheDocs[i]
			if k.id != d.ID || k.name != d.Name || k.path != d.Path {
				match = false
				break
			}
		}
		if match {
			return s.tabCacheLabels
		}
	}
	s.tabCacheDocs = s.tabCacheDocs[:0]
	for _, d := range docs {
		s.tabCacheDocs = append(s.tabCacheDocs, tabDocKey{id: d.ID, name: d.Name, path: d.Path})
	}
	s.tabCacheLabels = tabLabels(docs)
	return s.tabCacheLabels
}

func tabLabels(docs []workspace.DocumentInfo) map[string]string {
	groups := make(map[string][]workspace.DocumentInfo)
	for _, d := range docs {
		groups[d.Name] = append(groups[d.Name], d)
	}
	out := make(map[string]string, len(docs))
	dirs := func(path string) []string {
		parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
		if len(parts) == 0 {
			return nil
		}
		return parts[:len(parts)-1]
	}
	for _, group := range groups {
		for _, doc := range group {
			out[doc.ID] = doc.Name
			if len(group) == 1 {
				continue
			}
			if doc.Path != "" {
				out[doc.ID] = doc.Path
			}
			parts := dirs(doc.Path)
			for n := 1; n <= len(parts); n++ {
				suffix := strings.Join(parts[len(parts)-n:], "/")
				if slices.ContainsFunc(group, func(other workspace.DocumentInfo) bool {
					if other.ID == doc.ID {
						return false
					}
					p := dirs(other.Path)
					return strings.Join(p[max(0, len(p)-n):], "/") == suffix
				}) {
					continue
				}
				out[doc.ID] = doc.Name + " — " + suffix
				break
			}
		}
	}
	return out
}

const tabStatusDotSize = 6

type documentState struct {
	label string
	tone  portrait.Tone
}

func documentStates(edited, conflict, deleted, readOnly, generating bool) []documentState {
	if !edited && !conflict && !deleted && !readOnly && !generating {
		return nil
	}
	var states []documentState
	if edited {
		states = append(states, documentState{"Unsaved", portrait.Tones.Warning})
	}
	if conflict {
		states = append(states, documentState{"Conflict", portrait.Tones.Danger})
	}
	if deleted {
		states = append(states, documentState{"Deleted", portrait.Tones.Danger})
	}
	if readOnly {
		states = append(states, documentState{"Read only", portrait.Tones.Neutral})
	}
	if generating {
		states = append(states, documentState{"Generating", portrait.Tones.Accent})
	}
	return states
}

func stateLabel(edited, conflict, deleted, readOnly, generating bool) string {
	if !edited && !conflict && !deleted && !readOnly && !generating {
		return ""
	}
	states := documentStates(edited, conflict, deleted, readOnly, generating)
	tags := make([]string, len(states))
	for i, state := range states {
		tags[i] = state.label
	}
	return strings.Join(tags, " · ")
}

func (s *Shell) documents(c *ui.Context, m Model, a Actions, viewport float32) {
	docs := m.Workspace.Documents
	if len(docs) == 0 {
		return
	}
	labels := s.cachedTabLabels(docs)
	scroll := s.scrollState("documents")
	applyScrollEdgeMask(ui.Scroll(c.Key("documents")).FillWidth().Height(viewport).Shrink(0).Role(ui.RoleTabList).Label("Documents").TrackScroll(scroll), 180, scroll).Children(func() {
		for i, d := range docs {
			selected := d.ID == s.activeID
			states := documentStates(d.Edited, d.Conflict, d.Deleted, d.ReadOnly, d.Generating)
			status := stateLabel(d.Edited, d.Conflict, d.Deleted, d.ReadOnly, d.Generating)
			row := ui.Row(c.Key(portrait.BoxKey(d.ID))).FillWidth().Height(portrait.Shell.Row).Radius(portrait.Radii.M).AlignItems(ui.Center).Padding(0, 5, 0, 0).Gap(4)
			hovered := row.Hovered()
			if selected {
				portrait.ClearHover(row)
			} else {
				row.ZIndex(1)
			}
			if selected && s.tabScroll == d.ID {
				row.ScrollIntoView()
				s.tabScroll = ""
			}
			row.Children(func() {
				portrait.RowCapsule(c, row, selected, s.documentCapsuleGroup)
				tab := ui.ButtonBase(c.Key("tab")).Label(labels[d.ID]).Height(portrait.Shell.Row).Padding(0, 2, 0, 8).Gap(8).AlignItems(ui.Center).Justify(ui.Start).MinWidth(0).Grow(1).Shrink(1).ZIndex(1).Role(ui.RoleTab).TabStop(selected).AccessSelected(selected)
				pressed := tab.Pressed()
				if selected {
					wash := ui.Box(c.Key("press")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(portrait.Radii.M).AccessHidden(true).IgnoreInput(true)
					portrait.RowFeedback(wash, false, pressed)
				} else {
					portrait.RowFeedback(row, hovered, pressed)
				}
				if status != "" {
					tab.Description(status)
				}
				ink := portrait.Colors.Ink2
				if selected || hovered {
					ink = portrait.Colors.Ink
				}
				tab.Children(func() {
					iconColor := portrait.Colors.Ink2
					if selected {
						ui.Box(c.Key("active-bar")).Size(3, portrait.Type.Small.Size).Absolute().Left(0).Top((portrait.Shell.Row - portrait.Type.Small.Size) / 2).Radius(portrait.Radii.Pill).Background(portrait.Colors.Accent).AccessHidden(true)
						iconColor = portrait.Colors.Accent
					}
					portrait.Glyph(c, portrait.IconFileText, portrait.Type.Small.Size, iconColor)
					title := portrait.Type.UI.Apply(ui.Text(c, labels[d.ID]))
					if selected {
						title.FontWeight(500)
					}
					title.TextColor(ink).SingleLine().TruncateMiddle().Ellipsis("…").MinWidth(0)
				})
				if s.tabFocus == d.ID && selected {
					tab.Focus()
					s.tabFocus = ""
					s.focusedTab = true
				}
				if pressed && !selected && s.documentCapsuleGroup == "" {
					s.documentCapsuleGroup = "documents"
					c.Invalidate()
				}
				if tab.Clicked() && a.Activate != nil {
					s.closeDrawer(drawerNavigation)
					s.recordActivation(fromDocuments, d.ID, d.Path)
					a.Activate(d.ID)
				}
				if tab.Focused() && len(docs) > 1 && a.Activate != nil {
					switch {
					case tab.Shortcut(0, ui.KeyDown), tab.Shortcut(0, ui.KeyRight):
						next := docs[(i+1)%len(docs)]
						s.tabFocus = next.ID
						s.recordActivation(fromDocuments, next.ID, next.Path)
						a.Activate(s.tabFocus)
					case tab.Shortcut(0, ui.KeyUp), tab.Shortcut(0, ui.KeyLeft):
						next := docs[(i+len(docs)-1)%len(docs)]
						s.tabFocus = next.ID
						s.recordActivation(fromDocuments, next.ID, next.Path)
						a.Activate(s.tabFocus)
					case tab.Shortcut(0, ui.KeyHome):
						s.tabFocus = docs[0].ID
						s.recordActivation(fromDocuments, docs[0].ID, docs[0].Path)
						a.Activate(s.tabFocus)
					case tab.Shortcut(0, ui.KeyEnd):
						last := docs[len(docs)-1]
						s.tabFocus = last.ID
						s.recordActivation(fromDocuments, last.ID, last.Path)
						a.Activate(s.tabFocus)
					}
				}
				for _, state := range states {
					dot := ui.Box(c.Key("status-"+state.label)).Size(tabStatusDotSize, tabStatusDotSize).
						Radius(portrait.Radii.Pill).Role(ui.RoleText).Label(state.label).Shrink(0).ZIndex(1)
					if state.label == "Generating" {
						dot.Border(1.5, state.tone.Solid)
					} else {
						dot.Background(state.tone.Solid)
					}
					portrait.Tooltip(c, dot, state.label)
				}
				closeTab := portrait.QuietIconButton(c, portrait.IconX, portrait.JoinKey("Close ", labels[d.ID])).Size(portrait.Sizes.Compact, portrait.Sizes.Compact).Radius(portrait.Radii.S).ZIndex(1)
				portrait.RevealFor(c, closeTab, hovered || selected || closeTab.Hovered() || closeTab.Focused())
				if closeTab.Clicked() && a.CloseDocument != nil {
					s.pendingActivation = nil
					s.documentCapsuleGroup = ""
					a.CloseDocument(d.ID)
				}
			})
			contextOpen := ui.Local(row, "Portrait tab menu", func() bool { return false })
			if menu, ok := portrait.OpenContextMenu(c, row, contextOpen); ok {
				menu.Popup(func(menu *portrait.MenuBuilder) {
					if menu.Item(portrait.MenuItemSpec{Label: "Activate", Icon: portrait.IconFileText}).Clicked() && a.Activate != nil {
						s.recordActivation(fromDocuments, d.ID, d.Path)
						a.Activate(d.ID)
					}
					if menu.Item(portrait.MenuItemSpec{Label: "Close Document", Icon: portrait.IconX}).Clicked() && a.CloseDocument != nil {
						s.pendingActivation = nil
						s.documentCapsuleGroup = ""
						a.CloseDocument(d.ID)
					}
				})
			}
		}
	})
}
