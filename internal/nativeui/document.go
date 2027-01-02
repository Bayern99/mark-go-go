package nativeui

import (
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) page(a Actions, slots Slots, pageWidth, sidebarEdge, sidebarShown func() float32) {
	c := ui.Current()
	docMemo := ui.NewMemo(func() workspace.DocumentInfo {
		return activeDocument(s.state.Workspace.Get())
	})
	isFolderLanding := func() bool {
		return docMemo.Get().ID == "" && s.state.Workspace.Get().Kind == "folder"
	}
	bodyKind := func() string {
		doc := docMemo.Get()
		if doc.ID == "" {
			if s.state.Workspace.Get().Kind == "folder" {
				return "folder"
			}
			return "welcome"
		}
		return "document"
	}

	paperPage().Role(ui.RoleMain).Label("Document").Children(func() {
		ui.Show(isFolderLanding, func() {
			s.workspaceBackdrop()
		})
		s.pageBar(docMemo, a, slots, sidebarEdge, sidebarShown)
		ui.DynamicOn(bodyKind, func(kind string) {
			switch kind {
			case "folder":
				s.workspaceLanding(a, pageWidth)
			case "welcome":
				s.welcome(a)
			default:
				ui.Column().Style(style.Width(style.Fill), style.Padding(0, 12), style.Gap(6)).Children(func() {
					ui.Show(func() bool { return docMemo.Get().ActionError != "" }, func() {
						ui.Dynamic(func() {
							if msg := docMemo.Get().ActionError; msg != "" {
								portrait.Alert(portrait.TokensOf(c).Tones.Danger, msg, "")
							}
						})
					})
					ui.Show(func() bool { return docMemo.Get().RestoreError != "" }, func() {
						ui.Dynamic(func() {
							if msg := docMemo.Get().RestoreError; msg != "" {
								portrait.Alert(portrait.TokensOf(c).Tones.Danger, msg, "")
							}
						})
					})
					ui.Show(func() bool { return docMemo.Get().Conflict }, func() {
						toneAlert(c, func(tok *portrait.Tokens) portrait.Tone { return tok.Tones.Warning }, "The file changed on disk.", "Choose which version to keep before saving.")
						ui.Row().Style(style.Gap(portrait.Form.Gap)).Children(func() {
							portrait.PrimaryButton("Save Anyway", "Save over the disk version").OnClick(func() {
								if a.SaveConflict != nil {
									a.SaveConflict(docMemo.Peek().ID)
								}
							})
							portrait.ButtonWith("Revert to Disk", "Revert to the disk version", portrait.ButtonSpec{
								Look: portrait.ActionSecondary, DangerText: true,
							}).OnClick(func() {
								if a.RevertConflict != nil {
									a.RevertConflict(docMemo.Peek().ID)
								}
							})
						})
					})
					ui.Show(func() bool { return docMemo.Get().Deleted }, func() {
						toneAlert(c, func(tok *portrait.Tokens) portrait.Tone { return tok.Tones.Warning }, "The file was deleted on disk. Edits are still available in this window.", "")
					})
					ui.Show(func() bool {
						return s.state.ReturnToGenUI.Get() && s.state.GenUI.Get() && slots.GenUI != nil
					}, func() {
						ui.Row().Children(func() {
							portrait.ButtonWith("Back to GenUI", "Back to GenUI", portrait.ButtonSpec{
								Look: portrait.ActionSecondary, Leading: portrait.IconArrowLeft,
							}).OnClick(func() {
								if a.SetMode != nil {
									if slots.PrepareGenUIReturn != nil && c.KeyboardInput() {
										if finish := slots.PrepareGenUIReturn(); finish != nil {
											defer finish()
										}
									}
									a.SetMode("genui")
								}
							})
						})
					})
				})
				if slots.Review != nil {
					slots.Review()
				}
				ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
					showGenUI := func() bool {
						return fallbackMode(docMemo.Get().ViewMode, s.state.GenUI.Get()) == "genui" && slots.GenUI != nil
					}
					ui.Show(showGenUI, func() {
						if slots.GenUI != nil {
							slots.GenUI()
						}
					}, func() {
						if slots.Document != nil {
							slots.Document()
						}
					})
				})
			}
		})
	})
}

var (
	viewModeTitles  = [4]string{"Read", "Edit", "Source", "GenUI"}
	viewModeOptions = [4]string{"read", "preview", "markdown", "genui"}
)

func (s *Shell) pageBar(docMemo *ui.Memo[workspace.DocumentInfo], a Actions, slots Slots, sidebarEdge, sidebarShown func() float32) {
	c := ui.Current()
	winSize := c.Size()
	barRow := ui.Row().DragWindow().Style(
		style.Height(portrait.Shell.PageBar),
		style.Gap(6),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr {
			lead := portrait.Shell.PageInset
			if s.state.Message.Get() == "" && s.state.Workspace.Get().RestoreError == "" {
				lead = max(lead, navigationContentStart(c)-sidebarEdge()-sidebarShown())
			}
			pad := style.Padding(0, 8, 0, lead)
			scrollY := s.state.DocumentScrollY.Get()
			doc := docMemo.Get()
			if scrollY > 0 && fallbackMode(doc.ViewMode, s.state.GenUI.Get()) != "genui" {
				tok := portrait.TokensOf(c)
				line := tok.Colors.Line.Alpha(min(1, scrollY/portrait.Type.UI.Leading))
				if c.Preferences().HighContrast {
					line = tok.Colors.LineStrong
				}
				return style.Of(pad, style.Shadow(style.BoxShadow{Y: -portrait.Hairline, Color: line, Inset: true}))
			}
			return style.Of(pad, style.Shadow(style.BoxShadow{}))
		}),
	)
	barRow.Children(func() {
		ui.Row().Style(
			style.Grow(1), style.MinWidth(0), style.Overflow(style.Clip), style.Align(style.Center), style.Gap(2), style.Padding(0, 0, 0, 4),
		).Children(func() {
			ui.Show(func() bool { return docMemo.Get().ID != "" }, func() {
				showAncestors := func() bool { return winSize.Get().Width >= sidebarDocksAt+portrait.Shell.SidebarMin }
				ui.Show(func() bool { return len(s.state.Crumbs.Get()) == 0 }, func() {
					ui.Text(func() string { return docMemo.Get().Name }).TruncateMiddle().Style(
						portrait.Type.UI.Attr(), style.FontWeight(500),
						portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
						style.SingleLine(true), style.MinWidth(0), style.Ellipsis("…"),
					)
				}, func() {
					visibleCrumbs := ui.NewMemoFunc(func() []workspace.Crumb {
						crumbs := s.state.Crumbs.Get()
						if showAncestors() {
							return crumbs
						}
						var out []workspace.Crumb
						for _, cr := range crumbs {
							if cr.IsFile {
								out = append(out, cr)
							}
						}
						return out
					}, slices.Equal)
					ui.For(visibleCrumbs, func(cr workspace.Crumb) string { return cr.Path + ":" + cr.Name }, func(crumb workspace.Crumb) {
						if crumb.IsFile {
							ui.Text(crumb.Name).TruncateMiddle().Style(
								portrait.Type.UI.Attr(), style.FontWeight(500),
								portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
								style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Shrink(1),
								style.MinWidth(func() style.Length {
									if showAncestors() {
										return style.Px(portrait.Form.SelectMin)
									}
									return style.Px(0)
								}),
							)
							return
						}
						b := ui.ButtonBase().Key(portrait.BoxKey(crumb.Path)).Group().Label(portrait.JoinKey("Reveal ", crumb.Name)).Style(
							style.Padding(2, 4), style.Radius(portrait.Radii.S), style.MinWidth(0), style.Shrink(1),
						)
						ink := portrait.Press(b, portrait.Link)
						b.Children(func() {
							ui.Text(crumb.Name).TruncateMiddle().Style(
								portrait.Type.UI.Attr(), style.SingleLine(true), style.MinWidth(0), style.Ellipsis("…"),
								portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
									return style.Of(style.TextColor(tok.Colors.Ink3), style.GroupHover(style.TextColor(ink)))
								}),
							)
						})
						b.OnClick(func() {
							if a.RevealPath != nil {
								a.RevealPath(crumb.Path)
							}
						})
						portrait.Glyph(portrait.IconCaretRight, portrait.IconSizes.XS, style.Palette.TextMuted).Style(
							style.NoShrink(true),
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink4 }),
						)
					})
				})
			})
		})

		ui.Show(func() bool { return docMemo.Get().ID != "" }, func() {
			stateText := func() string { return documentStateText(docMemo.Get()) }
			ui.Show(func() bool { return stateText() != "" }, func() {
				ui.Text(stateText).Role(ui.RoleStatus).Style(
					portrait.Type.Meta.Attr(),
					portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
					style.MaxLines(1), style.NoShrink(true),
				)
			})
			portrait.Track("view modes", func(t *portrait.Segments) {
				for i, title := range viewModeTitles {
					option := viewModeOptions[i]
					modeSelected := func() bool {
						mode := fallbackMode(docMemo.Get().ViewMode, s.state.GenUI.Get())
						return mode == option || (option == "preview" && mode != "read" && mode != "genui" && mode != "markdown")
					}
					if option == "genui" {
						ui.Show(func() bool { return s.state.GenUI.Get() && slots.GenUI != nil }, func() {
							t.Segment(title, title, modeSelected).OnClick(func() {
								if a.SetMode != nil {
									a.SetMode(option)
								}
							})
						})
						continue
					}
					t.Segment(title, title, modeSelected).OnClick(func() {
						if a.SetMode != nil {
							a.SetMode(option)
						}
					})
				}
			}).Label("Document views").Style(style.NoShrink(true))

			ui.Show(func() bool {
				mode := fallbackMode(docMemo.Get().ViewMode, s.state.GenUI.Get())
				return mode == "read" || mode == "preview"
			}, func() {
				portrait.ButtonWith("", "Toggle focus", portrait.ButtonSpec{
					Look: portrait.Quiet, Leading: portrait.IconEye, SelectedFunc: s.focusModeActive,
				}).KeyShortcuts(ui.Cmd|ui.Shift, ui.KeyF).OnClick(func() {
					s.toggleFocusMode(a)
				})
			})

			ui.Show(func() bool { return s.state.Git.Get() && slots.Checkpoints != nil }, func() {
				b := portrait.QuietIconButton(portrait.IconClockCounterClockwise, "Checkpoints").Expanded(s.checkpoints)
				b.OnClick(func() {
					s.setCheckpoints(!s.checkpoints.Peek())
				})
				portrait.PopoverWithSpec(b, s.checkpoints, portrait.PopoverSpec{
					Keyboard: s.checkpointsKeys.Live(),
				}, func() {
					if slots.Checkpoints != nil {
						slots.Checkpoints()
					}
				})
			})
		})

		ui.Show(s.state.Feynman, func() {
			visible := func() bool {
				return s.openDrawer.Get() == drawerResearch || s.researchDocked.Get()
			}
			toggle := portrait.ButtonWith("", "Toggle research", portrait.ButtonSpec{
				Look: portrait.Quiet, Leading: portrait.IconSidebar.Mirrored(), SelectedFunc: visible,
			}).Expanded(visible).KeyShortcuts(ui.Cmd|ui.Alt, ui.Key0).Ref(&s.rightToggle)
			toggle.ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputKeyDown && (ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace) {
					s.leftKeys.Flip()
					s.rightKeys.Flip()
				}
			})
			toggle.OnClick(func() {
				width := winSize.Peek().Width
				s.toggleResearch(width, a)
				if width >= researchDocksAt {
					s.researchMotion = portrait.Animates(c.KeyboardInput())
				}
			})
		})
	})
}

func documentStateText(doc workspace.DocumentInfo) string {
	var parts []string
	if doc.Edited {
		parts = append(parts, "Edited")
	}
	if doc.Conflict {
		parts = append(parts, "Conflict")
	}
	if doc.ReadOnly {
		parts = append(parts, "Read only")
	}
	if doc.Generating {
		parts = append(parts, "Generating…")
	}
	return strings.Join(parts, " · ")
}

func (s *Shell) welcomePlate(c *ui.Context, space portrait.Space, availW, availH float32) *ui.Bitmap {
	if s.Plates == nil || availW < portrait.Shell.WelcomeMinWidth || availH < portrait.Shell.WelcomeMinHeight || c.Preferences().HighContrast {
		s.releasePlates()
		return nil
	}
	bitmap := s.loadFullPlate(c, space)
	s.plateAwaiting.Set(bitmap == nil)
	return bitmap
}

func (s *Shell) loadFullPlate(c *ui.Context, space portrait.Space) *ui.Bitmap {
	store := s.Plates
	s.plateStore = store
	key := plates.Key{Base: space.PlateBase, Dark: s.dark}
	if s.plate.done != nil {
		select {
		case result := <-s.plate.done:
			s.plate.finish(result)
		default:
		}
	}
	if bitmap, ok := store.CachedFull(s.WindowID, space, s.dark); ok {
		s.plate.ready(key)
		return bitmap
	}
	s.plate.resetKey(key)
	if s.plate.phase == plateLoading || s.plate.phase == plateFailed {
		return nil
	}
	done := make(chan welcomePlateResult, 1)
	posted := make(chan struct{})
	store.SetWindowActive(s.WindowID)
	m := s.mount
	_, busy := store.TryPrefetch(s.WindowID, space, s.dark, func(_ *ui.Bitmap, ok bool) {
		done <- welcomePlateResult{key: key, ok: ok}
		m.post(func() {
			s.syncPlates(c)
		})
		close(posted)
	}, func() {
		m.post(func() {
			s.syncPlates(c)
		})
	})
	if busy {
		s.plate.slotsBusy(key)
		return nil
	}
	s.plate.start(key, done)
	s.plate.posted = posted
	return nil
}

func (s *Shell) welcomeStage(a Actions, sceneryAnim *ui.Animated) {
	c := ui.Current()
	winSize := c.Size()
	stage := ui.Column().Role(ui.RoleMain).Label("Document").Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip),
		style.Dynamic(func() style.Attr {
			if s.coverPlate.Get() == nil {
				return style.Background(portrait.TokensOf(c).Colors.Paper)
			}
			return style.Background(style.Transparent)
		}),
	)
	stage.Children(func() {
		ui.Show(func() bool { return s.coverPlate.Get() != nil }, func() {
			img := ui.Image(func() ui.ImageSource {
				p := s.coverPlate.Get()
				if p == nil {
					return nil
				}
				return p
			}).Fit(ui.Cover)
			img.Label(func() string { return s.currentSpace().Label + " welcome plate" })
			ui.Effect(func() {
				sp := s.currentSpace()
				img.ObjectPosition(sp.WelcomeFocalX(), sp.FocalY)
			})
			img.Style(style.Width(style.Fill), style.Height(style.Fill)).DrawOver(func(_ *ui.Painter, _ ui.Rect) {
				plate := s.coverPlate.Peek()
				if plate != nil && s.platePainted != plate {
					s.platePainted = plate
					sp := s.currentSpacePeek()
					s.releaseDisplayedPlate(plates.Key{Base: sp.PlateBase, Dark: s.dark}, plate)
				}
			})
			ui.Show(func() bool {
				fade := s.sceneryFade.Get()
				return fade.phase.active() && fade.fromPlate != nil && sceneryAnim.Get() > 0
			}, func() {
				fade := s.sceneryFade.Peek()
				if fade.fromPlate == nil {
					return
				}
				fImg := ui.Image(fade.fromPlate).Fit(ui.Cover).ObjectPosition(fade.from.WelcomeFocalX(), fade.from.FocalY)
				fImg.Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					ui.LiveOpacity(sceneryAnim),
				).IgnoreInput(true).AccessHidden(true)
			})
			ui.DynamicOn(func() bool { return portrait.TokensOf(c).Dark }, func(dark bool) {
				portrait.WelcomeQuietScrim(ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).IgnoreInput(true).AccessHidden(true), dark)
				portrait.WelcomeEdgeScrim(ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).IgnoreInput(true).AccessHidden(true), dark)
			})
		})
		ui.Column().Key("welcome contents").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		).Children(func() {
			s.welcomeChrome(a, true)
			s.welcomeCoverContent(a, winSize)
			s.welcomeFootnote(a, winSize)
		})
	})
}

func (s *Shell) welcomeChrome(a Actions, cover bool) {
	bar := ui.Row().DragWindow().Style(
		style.Width(style.Fill), style.NoShrink(true), style.Height(portrait.Shell.PageBar), style.Align(style.Center),
	)
	if cover {
		bar.Style(
			style.Position(style.Absolute), style.Top(portrait.Shell.PageInset), style.Left(0), style.ZIndex(1),
			style.Padding(0, portrait.Shell.PageInset*2-portrait.Form.HelpGap, 0, 0),
		)
	} else {
		bar.Style(style.Padding(0, portrait.Shell.PageInset, 0, 0))
	}
	bar.Children(func() {
		ui.Row().Style(style.Grow(1))
		portrait.WelcomeTools().Children(func() {
			welcomeIconButton(portrait.IconMagnifyingGlass, "Search or run a command").Ref(&s.command.trigger).OnClick(func() {
				s.toggleCommand(a)
			})
			settingsBtn := welcomeIconButton(portrait.IconGear, "Settings").KeepFocus().Ref(&s.welcomeSettings).OnClick(func() {
				s.OpenSettings("")
			})
			c := ui.Current()
			ui.Effect(func() {
				if s.welcomeSettingsFocus.Get() {
					settingsBtn.Focus()
					c.Post(func() {
						if s.welcomeSettingsFocus.Peek() {
							s.welcomeSettingsFocus.Set(false)
						}
					})
				}
			})
		})
	})
}

func (s *Shell) welcomeCoverContent(a Actions, winSize ui.Reader[ui.Size]) {
	c := ui.Current()
	ui.Column().Style(
		style.Position(style.Absolute), style.Top(0), style.Right(0), style.Justify(style.Center),
		style.Dynamic(func() style.Attr {
			sz := winSize.Get()
			return style.Of(
				style.Bottom(portrait.Shell.WelcomeBottomInset(sz.Width, sz.Height)),
				style.Left(sz.Width*portrait.Shell.WelcomeGutterRatio),
			)
		}),
	).Children(func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			portrait.WelcomeSignature()
			ui.Text("A Place for Your Markdown").Style(
				style.Dynamic(func() style.Attr {
					title, _ := portrait.Shell.WelcomeType(winSize.Get().Width)
					return title.Attr()
				}),
				style.FontWeight(400),
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
				style.SingleLine(true),
				style.Padding(0, 0, portrait.Shell.WelcomeSubtitleGap, 0),
			)
			ui.Text("Open a folder to read and write, or start a blank page.").Style(
				style.Dynamic(func() style.Attr {
					sz := winSize.Get()
					_, subtitle := portrait.Shell.WelcomeType(sz.Width)
					tok := portrait.TokensOf(c)
					return style.Of(
						subtitle.Attr(),
						style.TextColor(tok.Colors.Ink.Alpha(0.75)),
						style.MaxWidth(sz.Width*portrait.Shell.WelcomeSubtitleWidth),
					)
				}),
				style.FontWeight(400), style.Italic(true), style.Wrap(true), style.Pretty(true),
			)
			ui.Row().Style(
				style.Padding(portrait.Shell.WelcomeActionsGap, 0, 0, 0),
				style.Gap(portrait.Shell.WelcomeActionLinkGap),
				style.Align(style.Center),
			).Children(func() {
				s.homeActionButtons(a, true)
			})
		})
	})
}

func homeResume(w workspace.WorkspaceSnapshot) (workspace.DocumentInfo, bool) {
	if w.Page != workspace.WindowPageHome || w.Root == "" && w.ActiveID == "" {
		return workspace.DocumentInfo{}, false
	}
	return activeDocument(w), true
}

func homeResumeTarget(w workspace.WorkspaceSnapshot) string {
	doc, ok := homeResume(w)
	if !ok {
		return ""
	}
	target := w.Name
	if target == "" {
		target = "Untitled"
	}
	if doc.ID != "" && doc.Name != "" {
		target += " · " + doc.Name
	}
	return target
}

func (s *Shell) focusHomeAction(button ui.Element) {
	c := ui.Current()
	ui.Effect(func() {
		if s.homeFocus.Get() {
			button.Focus()
			c.Post(func() {
				s.homeFocus.Set(false)
			})
		}
	})
}

func (s *Shell) homeActionButtons(a Actions, cover bool) {
	button := func(title string, look portrait.Look, icon portrait.Icon) ui.Element {
		spec := portrait.ButtonSpec{Look: look, Size: portrait.Sizes.Large}
		if cover {
			spec.Leading = icon
		}
		return portrait.ButtonWith(title, title, spec)
	}
	hasResume := func() bool {
		w := s.state.Workspace.Get()
		w.Page = s.state.Page.Get()
		_, ok := homeResume(w)
		return ok
	}
	ui.DynamicOn(hasResume, func(resume bool) {
		if resume {
			resumeButton := button("Resume", portrait.ActionPrimary, portrait.IconArrowRight).Description(func() string {
				w := s.state.Workspace.Get()
				w.Page = s.state.Page.Get()
				return homeResumeTarget(w)
			})
			s.focusHomeAction(resumeButton)
			resumeButton.OnClick(func() {
				if a.Resume != nil {
					a.Resume()
				}
			})
		}
		look := portrait.ActionPrimary
		if resume {
			look = portrait.ActionSecondary
		}
		open := button("Open Folder", look, portrait.IconFolderOpen)
		if !resume {
			s.focusHomeAction(open)
		}
		open.OnClick(func() {
			if a.OpenFolder != nil {
				a.OpenFolder()
			}
		})
		button("New Document", portrait.ActionSecondary, portrait.IconPlus).OnClick(func() {
			if a.NewDocument != nil {
				a.NewDocument()
			}
		})
	})
}

type homeWorkspaceLink struct {
	name, root, workspaceID string
}

func homeWorkspaceLinks(w workspace.WorkspaceSnapshot, recents []workspace.RecentWorkspace) []homeWorkspaceLink {
	links := make([]homeWorkspaceLink, 0, len(w.Workspaces)+len(recents))
	for _, ws := range w.Workspaces {
		if w.Page == workspace.WindowPageHome && ws.Root != "" {
			links = append(links, homeWorkspaceLink{name: ws.Name, root: ws.Root, workspaceID: ws.ID})
		}
	}
	for _, r := range recents {
		open := slices.ContainsFunc(links, func(link homeWorkspaceLink) bool { return link.root == r.Root })
		if !open {
			links = append(links, homeWorkspaceLink{name: r.Name, root: r.Root})
		}
	}
	return links
}

func (link homeWorkspaceLink) open(a Actions) {
	if link.workspaceID != "" && a.ActivateWorkspace != nil {
		a.ActivateWorkspace(link.workspaceID)
	} else if a.OpenRecent != nil {
		a.OpenRecent(link.root)
	}
}

func (s *Shell) welcomeFootnote(a Actions, winSize ui.Reader[ui.Size]) {
	c := ui.Current()
	linksMemo := ui.NewMemoFunc(func() []homeWorkspaceLink {
		w := s.state.Workspace.Get()
		w.Page = s.state.Page.Get()
		links := homeWorkspaceLinks(w, s.state.Recents.Get())
		if len(links) > 4 {
			links = links[:4]
		}
		return links
	}, slices.Equal)
	ui.Show(func() bool { return len(linksMemo.Get()) > 0 }, func() {
		labelFn := func() string {
			links := linksMemo.Get()
			if len(links) > 0 && links[0].workspaceID != "" {
				return "Workspaces"
			}
			return "Recent"
		}
		st := portrait.Shell.WelcomeRecentName
		maxLinkWidth := func() float32 {
			links := linksMemo.Get()
			if len(links) == 0 {
				return 0
			}
			width := winSize.Get().Width
			inset := width * portrait.Shell.WelcomeGutterRatio
			labelWidth := c.ShapeText(labelFn(), style.Of(st.Attr(), style.FontWeight(500)), 0).Width
			room := width - 2*inset - labelWidth - 1 - float32(len(links)+3)*portrait.Form.Gap
			return max(0, room/float32(len(links)))
		}
		ui.Row().Style(
			style.Position(style.Absolute),
			style.Bottom(portrait.Shell.WelcomeFootnoteBottom),
			style.Height(portrait.Sizes.Large),
			style.Gap(portrait.Form.Gap),
			style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				inset := winSize.Get().Width * portrait.Shell.WelcomeGutterRatio
				return style.Of(style.Left(inset), style.Right(inset))
			}),
		).Children(func() {
			ui.Text(labelFn).Style(
				st.Attr(), style.FontWeight(500),
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink.Alpha(0.90) }),
				style.SingleLine(true), style.NoShrink(true),
			)
			ui.Box().Style(
				style.Width(1), style.Height(portrait.IconSizes.M),
				portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink.Alpha(0.22) }),
				style.Margin(0, portrait.Form.Gap),
			).AccessHidden(true)
			ui.For(linksMemo, func(l homeWorkspaceLink) string { return l.root }, func(link homeWorkspaceLink) {
				row := ui.ButtonBase().Key(link.root).Label(link.name+" — "+link.root).Style(
					style.Height(portrait.Sizes.Large), style.Align(style.Center),
					style.Padding(0, portrait.Shell.PageInset), style.Gap(portrait.Form.Gap),
					style.Radius(portrait.Radii.M), style.Shrink(1),
					style.MaxWidth(func() style.Length { return style.Px(maxLinkWidth()) }),
				)
				portrait.RowHover(row)
				row.Children(func() {
					ui.DynamicOn(func() string {
						return portrait.ResolveSpace(link.root, s.state.Spaces.Get()[link.root]).Name
					}, func(spaceName string) {
						sp, _ := portrait.SpaceNamed(spaceName)
						portrait.WorkspaceFolder(sp, row)
					})
					ui.Text(link.name).Style(
						st.Attr(), portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
						style.FontWeight(500), style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1),
					)
				})
				row.OnClick(func() { link.open(a) })
			})
		})
	})
}

func welcomeIconButton(icon portrait.Icon, label string) ui.Element {
	button := ui.ButtonBase().Key(label).Label(label).Style(
		style.Width(portrait.Sizes.Regular), style.Height(portrait.Sizes.Regular),
		style.Radius(portrait.Radii.Pill), style.Align(style.Center), style.Justify(style.Center),
	)
	ink := portrait.Press(button, portrait.Quiet)
	button.Children(func() {
		portrait.Glyph(icon, portrait.IconSizes.M, ink)
	})
	return button
}

func (s *Shell) releaseDisplayedPlate(key plates.Key, plate *ui.Bitmap) {
	if s.plateStore == nil || plate == nil || s.plateReleased == plate {
		return
	}
	if s.platePainted == plate {
		s.plateStore.ReleaseDisplayed(s.WindowID, key)
		s.plateReleased = plate
	}
}

func (s *Shell) syncWindowActivePlates(space portrait.Space, plate *ui.Bitmap) {
	if s.plateStore == nil {
		return
	}
	var active [2]plates.Key
	count := 0
	if plate != nil {
		active[count] = plates.Key{Base: space.PlateBase, Dark: s.dark}
		count++
	}
	fade := s.sceneryFade.Peek()
	if fade.opacity > 0 && fade.fromPlate != nil {
		active[count] = plates.Key{Base: fade.from.PlateBase, Dark: fade.fromDark}
		count++
	}
	if st := s.homeEntry.Peek(); st.opacity > 0 && st.plate != nil && count < len(active) {
		active[count] = plates.Key{Base: st.space.PlateBase, Dark: st.dark}
		count++
	}
	s.plateStore.SetWindowActive(s.WindowID, active[:count]...)
}

func (s *Shell) releasePlates() {
	s.shownPlate = nil
	s.clearSceneryFromPlate()
	s.platePainted = nil
	s.plateReleased = nil
	s.coverPlate.Set(nil)
	s.workspaceCover.Set(nil)
	s.plateAwaiting.Set(false)
	s.clearHomeWorkspaceEntry()
	if s.plateStore != nil {
		s.plateStore.ReleaseWelcome(s.WindowID)
		s.plateStore = nil
	}
	s.plate.reset()
}

func (s *Shell) welcome(a Actions) {
	c := ui.Current()
	winSize := c.Size()
	isHome := func() bool { return s.state.Page.Get() == workspace.WindowPageHome }
	ui.Show(isHome, func() {
		s.welcomeChrome(a, false)
	})
	compactFn := func() bool {
		sz := winSize.Get()
		return sz.Height < 560 || sz.Width < sidebarDocksAt
	}
	ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(collapsible)).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill), style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				top := float32(56)
				if compactFn() {
					top = 12
				}
				return style.Padding(top, 24, 24, 24)
			}),
		).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MaxWidth(portrait.Shell.CommandWidth-160)).Children(func() {
				s.welcomeContent(a, compactFn)
			})
		})
	})
}

func (s *Shell) welcomeContent(a Actions, compactFn func() bool) {
	c := ui.Current()
	isHome := func() bool { return s.state.Page.Get() == workspace.WindowPageHome }
	linksMemo := ui.NewMemoFunc(func() []homeWorkspaceLink {
		w := s.state.Workspace.Get()
		w.Page = s.state.Page.Get()
		return homeWorkspaceLinks(w, s.state.Recents.Get())
	}, slices.Equal)

	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		ui.Show(isHome, func() {
			portrait.WelcomeSignature()
		})
		ui.Text("Welcome").Style(
			style.Dynamic(func() style.Attr {
				title := portrait.Type.Display
				if compactFn() {
					title = portrait.Type.Title
				}
				return title.In(portrait.FontDisplay).Attr()
			}),
			style.FontWeight(600),
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
		)
		ui.Text("Open a folder to browse Markdown files, or start an untitled document.").Style(
			style.Dynamic(func() style.Attr {
				if compactFn() {
					return portrait.Type.UI.Attr()
				}
				return portrait.Type.Reading.Attr()
			}),
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
			style.Wrap(true), style.Pretty(true),
		)
		ui.Row().Style(
			style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				top := float32(56)
				if compactFn() {
					top = 12
				}
				return style.Padding(top/4, 0, 6, 0)
			}),
		).Children(func() {
			ui.Show(isHome, func() {
				s.homeActionButtons(a, false)
			}, func() {
				portrait.ButtonWith("Open Folder", "Open Folder", portrait.ButtonSpec{
					Look: portrait.ActionPrimary, Size: portrait.Sizes.Large,
				}).OnClick(func() {
					if a.OpenFolder != nil {
						a.OpenFolder()
					}
				})
				portrait.ButtonWith("New Document", "New Document", portrait.ButtonSpec{
					Look: portrait.ActionSecondary, Size: portrait.Sizes.Large,
				}).OnClick(func() {
					if a.NewDocument != nil {
						a.NewDocument()
					}
				})
				ui.Show(func() bool { return !compactFn() }, func() {
					ui.Row().Style(style.Grow(1))
					s.workspaceSearchButton(a)
				})
			})
		})
		ui.Show(func() bool { return len(linksMemo.Get()) == 0 }, func() {
			ui.Text("No recent workspaces yet.").Style(
				portrait.Type.UI.Attr(),
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
			)
		}, func() {
			type linkRow struct {
				link        homeWorkspaceLink
				showHeading bool
				openHeading bool
			}
			rowsMemo := ui.NewMemoFunc(func() []linkRow {
				links := linksMemo.Get()
				out := make([]linkRow, len(links))
				for i, link := range links {
					open := link.workspaceID != ""
					out[i] = linkRow{
						link:        link,
						showHeading: i == 0 || open != (links[i-1].workspaceID != ""),
						openHeading: open,
					}
				}
				return out
			}, slices.Equal)
			ui.For(rowsMemo, func(r linkRow) string { return r.link.root }, func(r linkRow) {
				link := r.link
				if r.showHeading {
					title, label := "Recent workspaces", "Recent Workspaces"
					if r.openHeading {
						title, label = "Open workspaces", "Open Workspaces"
					}
					ui.Text(title).Label(label).Role(ui.RoleHeading).Style(
						portrait.Shell.Section.Attr(), style.FontWeight(600),
						portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
						style.Dynamic(func() style.Attr {
							top := float32(56)
							if compactFn() {
								top = 12
							}
							return style.Padding(top/3, 0, 2, 0)
						}),
					)
				}
				row := ui.ButtonBase().Key(link.root).Label(link.name).Style(
					style.Width(style.Fill), style.Height(portrait.Shell.CommandRow),
					style.Padding(0, portrait.Form.PadX), style.Gap(portrait.Form.PadX),
					style.Radius(portrait.Radii.M), style.Align(style.Center),
				)
				portrait.Tooltip(row, link.root)
				portrait.RowHover(row)
				row.Children(func() {
					ui.Show(isHome, func() {
						ui.DynamicOn(func() string {
							return portrait.ResolveSpace(link.root, s.state.Spaces.Get()[link.root]).Name
						}, func(spaceName string) {
							sp, _ := portrait.SpaceNamed(spaceName)
							portrait.WorkspaceFolder(sp, row)
						})
					}, func() {
						ui.Box().Style(
							style.Width(portrait.Shell.Swatch), style.Height(portrait.Shell.Swatch), style.Radius(portrait.Radii.XS), style.NoShrink(true),
							style.Dynamic(func() style.Attr {
								sp := portrait.ResolveSpace(link.root, s.state.Spaces.Get()[link.root])
								sc := sp.In(portrait.TokensOf(c).Dark)
								return ui.GradientFill(ui.LinearGradient{From: sc.Mark.Mix(sc.Paper, 0.28), To: sc.Mark, Angle: 160})
							}),
						).AccessHidden(true)
					})
					ui.Text(link.name).Style(
						portrait.Type.UI.Attr(), style.FontWeight(500),
						portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
						style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1),
					)
					ui.Text(link.root).Style(
						portrait.Type.Meta.Attr(),
						portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
						style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0),
					).AccessHidden(true)
				})
				row.OnClick(func() { link.open(a) })
			})
		})
	})
}
