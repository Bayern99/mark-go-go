package nativeui

import (
	"maps"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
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

func documentStates(tok *portrait.Tokens, edited, conflict, deleted, readOnly, generating bool) []documentState {
	if !edited && !conflict && !deleted && !readOnly && !generating {
		return nil
	}
	var states []documentState
	if edited {
		states = append(states, documentState{"Unsaved", tok.Tones.Warning})
	}
	if conflict {
		states = append(states, documentState{"Conflict", tok.Tones.Danger})
	}
	if deleted {
		states = append(states, documentState{"Deleted", tok.Tones.Danger})
	}
	if readOnly {
		states = append(states, documentState{"Read only", tok.Tones.Neutral})
	}
	if generating {
		states = append(states, documentState{"Generating", tok.Tones.Accent})
	}
	return states
}

func stateLabel(edited, conflict, deleted, readOnly, generating bool) string {
	if !edited && !conflict && !deleted && !readOnly && !generating {
		return ""
	}
	var tags []string
	if edited {
		tags = append(tags, "Unsaved")
	}
	if conflict {
		tags = append(tags, "Conflict")
	}
	if deleted {
		tags = append(tags, "Deleted")
	}
	if readOnly {
		tags = append(tags, "Read only")
	}
	if generating {
		tags = append(tags, "Generating")
	}
	return strings.Join(tags, " · ")
}

var (
	tabRowBaseStyle = style.Of(
		style.Width(style.Fill),
		style.Height(portrait.Shell.Row),
		style.Radius(portrait.Radii.M),
		style.Align(style.Center),
		style.Padding(0, 5, 0, 0),
		style.Gap(4),
	)
	tabBtnBaseStyle = style.Of(
		style.Height(portrait.Shell.Row),
		style.Padding(0, 2, 0, 8),
		style.Gap(8),
		style.Align(style.Center),
		style.Justify(style.Start),
		style.MinWidth(0),
		style.Grow(1),
		style.Shrink(1),
		style.ZIndex(1),
	)
	tabActiveBarStyle = style.Of(
		style.Width(3),
		style.Height(portrait.Type.Small.Size),
		style.Position(style.Absolute),
		style.Left(0),
		style.Top((portrait.Shell.Row-portrait.Type.Small.Size)/2),
		style.Radius(portrait.Radii.Pill),
	)
	tabTitleBaseStyle = style.Of(
		portrait.Type.UI.Attr(),
		style.SingleLine(true),
		style.Ellipsis("…"),
		style.MinWidth(0),
	)
	tabWashStyle = style.Of(
		style.Position(style.Absolute),
		style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Radius(portrait.Radii.M),
	)
	tabDotBaseStyle = style.Of(
		style.Width(tabStatusDotSize),
		style.Height(tabStatusDotSize),
		style.Radius(portrait.Radii.Pill),
		style.NoShrink(true),
		style.ZIndex(1),
	)
	tabCloseBtnStyle = style.Of(
		style.Width(portrait.Sizes.Compact),
		style.Height(portrait.Sizes.Compact),
		style.Radius(portrait.Radii.S),
		style.ZIndex(1),
	)
)

func (s *Shell) documents(a Actions, viewport func() float32) {
	c := ui.Current()
	docIDs := ui.NewMemoFunc(func() []string {
		docs := s.state.Workspace.Get().Documents
		ids := make([]string, len(docs))
		for i, d := range docs {
			ids[i] = d.ID
		}
		return ids
	}, slices.Equal)
	hasDocs := func() bool { return len(docIDs.Get()) > 0 }
	labelsMemo := ui.NewMemoFunc(func() map[string]string {
		return s.cachedTabLabels(s.state.Workspace.Get().Documents)
	}, maps.Equal)
	scroll := s.scrollState("documents")

	ui.Show(hasDocs, func() {
		sv := ui.ScrollView().Key("documents").Role(ui.RoleTabList).Label("Documents").TrackScroll(scroll).
			Style(
				style.Width(style.Fill),
				style.Height(func() style.Length { return style.Px(viewport()) }),
				style.NoShrink(true),
			)
		applyScrollEdgeMask(sv, 180, scroll)
		sv.Children(func() {
			ui.For(docIDs, func(id string) string { return id }, func(id string) {
				docInfo := func() workspace.DocumentInfo {
					for _, d := range s.state.Workspace.Get().Documents {
						if d.ID == id {
							return d
						}
					}
					return workspace.DocumentInfo{ID: id}
				}
				selected := func() bool { return s.activeIDSig.Get() == id }
				label := func() string {
					if l := labelsMemo.Get()[id]; l != "" {
						return l
					}
					return docInfo().Name
				}
				status := func() string {
					d := docInfo()
					return stateLabel(d.Edited, d.Conflict, d.Deleted, d.ReadOnly, d.Generating)
				}

				pressedSig := ui.NewSignal(false)
				row := ui.Row().Key(portrait.BoxKey(id)).Group().Style(
					tabRowBaseStyle,
					style.Dynamic(func() style.Attr {
						if selected() {
							return style.ZIndex(0)
						}
						return style.ZIndex(1)
					}),
				)
				portrait.RowHoverWhen(row, func() bool { return !selected() })

				ui.Effect(func() {
					if selected() && s.tabScrollSig.Get() == id {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
						c.Post(func() {
							if s.tabScroll == id {
								s.tabScroll = ""
								s.tabScrollSig.Set("")
							}
						})
					}
				})

				capsuleTrans := portrait.CapsuleTransition("capsule:documents")
				row.Children(func() {
					ui.Show(selected, func() {
						ui.Row().Key("capsule").Style(
							style.Position(style.Absolute),
							style.Top(0),
							style.Left(0),
							style.Right(0),
							style.Bottom(0),
							style.Radius(portrait.Radii.M),
							portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr { return tok.Materials.PaperCapsule.Attr() }),
							style.Dynamic(func() style.Attr {
								if s.documentCapsuleGroupSig.Get() == "documents" {
									return capsuleTrans
								}
								return style.Attr{}
							}),
						).AccessHidden(true).IgnoreInput(true)
					})
					tab := ui.ButtonBase().Key("tab").
						Label(label).
						Description(status).
						Role(ui.RoleTab).
						AccessSelected(selected).
						Style(tabBtnBaseStyle)

					ui.Effect(func() {
						tab.TabStop(selected())
					})
					ui.Effect(func() {
						if s.tabFocusSig.Get() == id && selected() {
							tab.Focus()
							c.Post(func() {
								if s.tabFocus == id {
									s.tabFocus = ""
									s.tabFocusSig.Set("")
									s.focusedTab = true
								}
							})
						}
					})

					pressAnim := ui.NewAnimated(0, ui.Animation{
						Duration: portrait.Motion.Press,
						Ease:     func(t float32) float32 { return t * (2 - t) },
					})
					ui.Watch(pressedSig.Get, func(down, _ bool) {
						if !down {
							pressAnim.Jump(0)
							return
						}
						if c.Preferences().ReduceMotion || portrait.Motion.Press == 0 {
							pressAnim.Jump(1)
							return
						}
						pressAnim.Jump(0.3)
						pressAnim.Set(1)
					})
					ui.Box().Key("press").Style(
						tabWashStyle,
						portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color {
							if tok.Dark {
								return tok.Colors.Ink.Alpha(0.13)
							}
							return tok.Colors.Ink.Alpha(0.11)
						}),
						ui.LiveOpacity(pressAnim),
					).AccessHidden(true).IgnoreInput(true)

					tab.OnPress(func(down bool) {
						pressedSig.Set(down)
						if down && !selected() && s.documentCapsuleGroup == "" {
							s.setDocumentCapsuleGroup("documents")
						}
					})
					tab.OnClick(func() {
						if a.Activate != nil {
							d := docInfo()
							s.closeDrawer(drawerNavigation)
							s.recordActivation(fromDocuments, d.ID, d.Path)
							a.Activate(d.ID)
						}
					})
					tab.OnKey(func(ev ui.KeyEvent) bool {
						if ev.Mods != 0 || a.Activate == nil {
							return false
						}
						docs := s.state.Workspace.Peek().Documents
						if len(docs) <= 1 {
							return false
						}
						idx := slices.IndexFunc(docs, func(d workspace.DocumentInfo) bool { return d.ID == id })
						if idx < 0 {
							return false
						}
						var target workspace.DocumentInfo
						switch ev.Key {
						case ui.KeyDown, ui.KeyRight:
							target = docs[(idx+1)%len(docs)]
						case ui.KeyUp, ui.KeyLeft:
							target = docs[(idx+len(docs)-1)%len(docs)]
						case ui.KeyHome:
							target = docs[0]
						case ui.KeyEnd:
							target = docs[len(docs)-1]
						default:
							return false
						}
						s.tabFocus = target.ID
						s.tabFocusSig.Set(target.ID)
						s.recordActivation(fromDocuments, target.ID, target.Path)
						a.Activate(target.ID)
						return true
					})

					tab.Children(func() {
						ui.Show(selected, func() {
							ui.Box().Key("active-bar").Style(
								tabActiveBarStyle,
								portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Accent }),
							).AccessHidden(true)
						})
						portrait.Glyph(portrait.IconFileText, portrait.Type.Small.Size, style.Palette.TextMuted).Style(
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color {
								if selected() {
									return tok.Colors.Accent
								}
								return tok.Colors.Ink2
							}),
						)
						ui.Text(label).TruncateMiddle().Style(
							tabTitleBaseStyle,
							style.Dynamic(func() style.Attr {
								tok := portrait.TokensOf(c)
								if selected() {
									return style.Of(style.FontWeight(500), style.TextColor(tok.Colors.Ink))
								}
								return style.Of(
									style.FontWeight(400),
									style.TextColor(tok.Colors.Ink2),
									style.GroupHover(style.TextColor(tok.Colors.Ink)),
								)
							}),
						)
					})

					stateKey := func() uint8 {
						d := docInfo()
						var bits uint8
						if d.Edited {
							bits |= 1
						}
						if d.Conflict {
							bits |= 2
						}
						if d.Deleted {
							bits |= 4
						}
						if d.ReadOnly {
							bits |= 8
						}
						if d.Generating {
							bits |= 16
						}
						return bits
					}
					ui.DynamicOn(stateKey, func(bits uint8) {
						if bits == 0 {
							return
						}
						tok := tokensPeek(c)
						states := documentStates(tok, bits&1 != 0, bits&2 != 0, bits&4 != 0, bits&8 != 0, bits&16 != 0)
						for _, st := range states {
							st := st
							dot := ui.Box().Key("status-"+st.label).Role(ui.RoleText).Label(st.label).Style(
								tabDotBaseStyle,
								portrait.DynamicStyle(func(t *portrait.Tokens) style.Attr {
									var tone portrait.Tone
									switch st.label {
									case "Unsaved":
										tone = t.Tones.Warning
									case "Conflict", "Deleted":
										tone = t.Tones.Danger
									case "Read only":
										tone = t.Tones.Neutral
									default:
										tone = t.Tones.Accent
									}
									if st.label == "Generating" {
										return style.Of(style.BorderWidth(1.5), style.BorderColor(tone.Solid))
									}
									return style.Background(tone.Solid)
								}),
							)
							label := st.label
							dynamicTooltip(dot, func() string { return label })
						}
					})

					closeLabel := func() string { return portrait.JoinKey("Close ", label()) }
					closeTab := portrait.QuietIconButton(portrait.IconX, "").
						Key(portrait.BoxKey(ui.Untrack(closeLabel))).
						Label(closeLabel).
						Style(
							tabCloseBtnStyle,
							style.Dynamic(func() style.Attr {
								if selected() || !c.Preferences().Hover() {
									return style.Opacity(1)
								}
								return style.Of(
									style.Opacity(0),
									style.GroupHover(style.Opacity(1)),
									style.Hover(style.Opacity(1)),
									style.Focused(style.Opacity(1)),
								)
							}),
						)
					dynamicTooltip(closeTab, closeLabel)
					closeTab.OnClick(func() {
						if a.CloseDocument != nil {
							s.pendingActivation = nil
							s.setDocumentCapsuleGroup("")
							a.CloseDocument(id)
						}
					})
				})

				contextOpen := ui.NewSignal(false)
				portrait.OpenContextMenu(row, contextOpen).Popup(func(menu *portrait.MenuBuilder) {
					menu.Item(portrait.MenuItemSpec{Label: "Activate", Icon: portrait.IconFileText}).OnClick(func() {
						if a.Activate != nil {
							d := docInfo()
							s.recordActivation(fromDocuments, d.ID, d.Path)
							a.Activate(d.ID)
						}
					})
					menu.Item(portrait.MenuItemSpec{Label: "Close Document", Icon: portrait.IconX}).OnClick(func() {
						if a.CloseDocument != nil {
							s.pendingActivation = nil
							s.setDocumentCapsuleGroup("")
							a.CloseDocument(id)
						}
					})
				})
			})
		})
	})
}
