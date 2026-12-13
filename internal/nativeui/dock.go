package nativeui

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func snapProgress(v float32, open bool) float32 {
	if open && v >= 0.999 {
		return 1
	}
	if !open && v <= 0.001 {
		return 0
	}
	return clamp(v, 0, 1)
}

func navigationToggleX(c *ui.Context) float32 {
	return max(2*portrait.Shell.PageInset, c.TitleBar().Get().Left+portrait.Shell.PageInset)
}

func navigationContentStart(c *ui.Context) float32 {
	return navigationToggleX(c) + portrait.Sizes.Regular + portrait.Form.Gap
}

func (s *Shell) navigationToggle(a Actions) {
	c := ui.Current()
	winSize := c.Size()
	top := portrait.Shell.PageInset + (portrait.Shell.PageBar-portrait.Sizes.Regular)/2
	visible := func() bool {
		return s.sidebarDockedSig.Get() || s.openDrawerSig.Get() == drawerNavigation
	}
	label := func() string {
		if s.sidebarDockedSig.Get() {
			return "Hide sidebar"
		}
		return "Show navigation"
	}
	hint := func() string {
		if s.sidebarDockedSig.Get() {
			return portrait.JoinKey("Hide sidebar · ", shortcutText(ui.Cmd, "0"))
		}
		return "Show navigation"
	}
	toggle := portrait.ButtonWith("", "", portrait.ButtonSpec{
		Look: portrait.Quiet, Leading: portrait.IconSidebar, NoTooltip: true,
	}).Key(portrait.BoxKey("Toggle sidebar")).Label(label).Expanded(visible).KeyShortcuts(ui.Cmd, ui.Key0).Ref(&s.leftToggle).
		Style(
			style.Position(style.Absolute),
			style.Left(func() style.Length { return style.Px(navigationToggleX(c)) }),
			style.Top(top),
			style.ZIndex(2),
			style.Dynamic(func() style.Attr {
				if visible() {
					return portrait.TokensOf(c).Materials.GlassCapsule.Attr()
				}
				return style.Attr{}
			}),
		)
	dynamicTooltip(toggle, hint)
	toggle.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputKeyDown && (ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace) {
			s.leftKeys.Flip()
			s.rightKeys.Flip()
		}
	})
	toggle.OnClick(func() {
		width := winSize.Peek().Width
		s.toggleSidebar(width)
		if width >= sidebarDocksAt {
			s.sidebarInstant = c.KeyboardInput()
			s.persistSidebar(a)
		}
	})
}

type dockMetrics struct {
	maxLeft      float32
	maxRight     float32
	leftWidth    float32
	leftShown    float32
	sidebarShown float32
	sidebarEdge  float32
	rightWidth   float32
	rightShown   float32
	pageWidth    float32
}

func (s *Shell) computeDockMetrics(width float32, leftAnim, rightAnim *ui.Animated) dockMetrics {
	leftOpen := s.sidebarDockedSig.Get()
	rightOpen := s.researchDockedSig.Get()
	left := snapProgress(leftAnim.Get(), leftOpen)
	right := snapProgress(rightAnim.Get(), rightOpen)
	inset := portrait.Shell.PageInset
	room := width - 2*inset - portrait.Shell.PageMin
	maxLeft := min(portrait.Shell.SidebarMax, room)
	maxRight := min(portrait.Shell.ResearchMax, width*0.56)
	prefLeft := s.leftWidthSig.Get()
	prefRight := s.rightWidthSig.Get()
	if right > 0 && left > 0 {
		available := room - 2*inset
		sharedLeft := min(maxLeft, max(portrait.Shell.SidebarMin, available-clamp(prefRight, portrait.Shell.ResearchMin, maxRight)))
		sharedRight := min(maxRight, max(portrait.Shell.ResearchMin, available-clamp(prefLeft, portrait.Shell.SidebarMin, sharedLeft)))
		maxLeft += (sharedLeft - maxLeft) * right
		maxRight += (sharedRight - maxRight) * left
	}
	leftWidth := clamp(prefLeft, portrait.Shell.SidebarMin, maxLeft)
	rightWidth := clamp(prefRight, portrait.Shell.ResearchMin, maxRight)
	leftShown := leftWidth * left
	var sidebarShown float32
	if leftOpen || left > 0 {
		sidebarShown = leftShown + left
	}
	rightShown := (rightWidth + 1) * right
	sidebarEdge := inset * (1 - left/2)
	pageWidth := width - sidebarShown - sidebarEdge - rightShown - inset*(1-right/2)
	s.sidebarShown = sidebarShown
	s.sidebarEdge = sidebarEdge
	return dockMetrics{
		maxLeft:      maxLeft,
		maxRight:     maxRight,
		leftWidth:    leftWidth,
		leftShown:    leftShown,
		sidebarShown: sidebarShown,
		sidebarEdge:  sidebarEdge,
		rightWidth:   rightWidth,
		rightShown:   rightShown,
		pageWidth:    pageWidth,
	}
}

func (s *Shell) workspacePanes(a Actions, slots Slots, leftAnim, rightAnim *ui.Animated) {
	c := ui.Current()
	winSize := c.Size()
	inset := portrait.Shell.PageInset
	metrics := ui.NewMemo(func() dockMetrics {
		return s.computeDockMetrics(winSize.Get().Width, leftAnim, rightAnim)
	})
	ui.Row().Key("library-shell").Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		s.dockPane(dockSpec{
			open:      s.sidebarDockedSig,
			anim:      leftAnim,
			preferred: s.leftWidthSig,
			min:       portrait.Shell.SidebarMin,
			max:       func() float32 { return metrics.Get().maxLeft },
			reset:     portrait.Shell.SidebarWidth,
			setPref: func(v float32) {
				s.leftWidth = v
				s.leftWidthSig.Set(v)
			},
		}, func() { s.sidebar(a, true) })
		themed(func() *ui.Theme { return portrait.TokensOf(c).Theme }).Key("stage-slot").Style(
			style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Overflow(style.Clip),
		).Children(func() {
			ui.Show(func() bool {
				return s.state.Message.Get() != "" || s.state.Workspace.Get().RestoreError != ""
			}, func() {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Gap(inset),
					style.Dynamic(func() style.Attr {
						m := metrics.Get()
						lead := max(m.sidebarEdge, navigationContentStart(c)-m.sidebarShown)
						return style.Padding(inset, inset, 0, lead)
					}),
				).Children(func() {
					ui.Show(func() bool { return s.state.Message.Get() != "" }, func() {
						ui.Dynamic(func() {
							msg := s.state.Message.Get()
							if msg != "" {
								portrait.Alert(portrait.TokensOf(c).Tones.Danger, msg, "")
							}
						})
					})
					ui.Show(func() bool { return s.state.Workspace.Get().RestoreError != "" }, func() {
						ui.Dynamic(func() {
							msg := s.state.Workspace.Get().RestoreError
							if msg != "" {
								portrait.Alert(portrait.TokensOf(c).Tones.Danger, msg, "")
							}
						})
					})
				})
			})
			ui.Row().Key("document-stage").Style(
				style.Grow(1), style.MinHeight(collapsible), style.Width(style.Fill), style.Align(style.Stretch),
			).Children(func() {
				ui.Column().Key("document-pane").Style(
					style.Grow(1), style.MinWidth(0), style.Height(style.Fill),
					style.Dynamic(func() style.Attr {
						m := metrics.Get()
						right := snapProgress(rightAnim.Get(), s.researchDockedSig.Get())
						return style.Padding(inset, inset*(1-right/2), inset, m.sidebarEdge)
					}),
				).Children(func() {
					s.page(a, slots, func() float32 { return metrics.Get().pageWidth }, func() float32 { return metrics.Get().sidebarEdge }, func() float32 { return metrics.Get().sidebarShown })
				})
				s.dockPane(dockSpec{
					trailing:  true,
					open:      s.researchDockedSig,
					anim:      rightAnim,
					preferred: s.rightWidthSig,
					min:       portrait.Shell.ResearchMin,
					max:       func() float32 { return metrics.Get().maxRight },
					reset:     portrait.Shell.ResearchWidth,
					setPref: func(v float32) {
						s.rightWidth = v
						s.rightWidthSig.Set(v)
					},
					sidebarShown: func() float32 { return metrics.Get().sidebarShown },
				}, func() {
					themed(func() *ui.Theme { return portrait.TokensOf(c).Theme }).Style(
						style.Width(style.Fill), style.Height(style.Fill), style.Padding(inset, inset, inset, inset/2),
					).Children(func() { s.research(slots, true) })
				})
			})
		})
		s.navigationToggle(a)
	})
}

type dockSpec struct {
	trailing     bool
	open         *ui.Signal[bool]
	anim         *ui.Animated
	preferred    *ui.Signal[float32]
	min          float32
	max          func() float32
	reset        float32
	setPref      func(float32)
	sidebarShown func() float32
}

func (s *Shell) dockPane(d dockSpec, content func()) {
	c := ui.Current()
	winSize := c.Size()
	visible := func() bool {
		return d.open.Get() || snapProgress(d.anim.Get(), d.open.Get()) > 0
	}
	ui.Show(visible, func() {
		progress := func() float32 { return snapProgress(d.anim.Get(), d.open.Get()) }
		widthFn := func() float32 { return clamp(d.preferred.Get(), d.min, d.max()) }
		shownFn := func() float32 { return widthFn() * progress() }
		fullFn := func() bool { return d.open.Get() && progress() == 1 }

		var divider ui.Element
		makeDivider := func() {
			divider = ui.Box().Key("dock-divider").Style(
				style.Width(func() style.Length { return style.Px(progress()) }),
				style.Height(style.Fill),
				style.NoShrink(true),
			).Focusable().Role(ui.RoleSplitter).Label("Divider").Step(splitterStep).
				AccessHidden(func() bool { return !fullFn() }).
				IgnoreInput(func() bool { return !fullFn() })
			ui.Effect(func() {
				if !fullFn() {
					return
				}
				w := widthFn()
				lo, hi, pos := d.min, d.max(), w
				if d.trailing {
					stage := winSize.Get().Width
					sb := float32(0)
					if d.sidebarShown != nil {
						sb = d.sidebarShown()
					}
					room := stage - sb - 1
					lo, hi, pos = room-d.max(), room-d.min, room-w
				}
				divider.Range(float64(lo), float64(hi), float64(pos))
			})
		}
		if d.trailing {
			makeDivider()
		}
		slot := ui.Box().Key("dock-viewport").Style(
			style.Width(func() style.Length { return style.Px(shownFn()) }),
			style.Height(style.Fill),
			style.NoShrink(true),
			style.Overflow(style.Clip),
		).IgnoreInput(func() bool {
			return !d.open.Get() || shownFn() == 0
		}).AccessHidden(func() bool {
			return !d.open.Get()
		})
		if !d.trailing {
			makeDivider()
		}
		ui.Show(fullFn, func() {
			handle := ui.Box().Key("dock-handle").Style(
				style.Position(style.Absolute), style.Top(0), style.Bottom(0),
				style.Width(splitterGrip), style.Cursor(style.CursorResizeEW), style.ZIndex(1),
				style.Dynamic(func() style.Attr {
					x := widthFn() - (splitterGrip-1)/2.0
					if d.trailing {
						return style.InsetEnd(x)
					}
					return style.InsetStart(x)
				}),
			)
			s.bindSplitter(divider, handle, splitterSpec{
				preferred: d.preferred.Peek,
				shown:     widthFn,
				min:       func() float32 { return d.min },
				max:       d.max,
				reset:     d.reset,
				direction: func() float32 {
					sign := float32(1)
					if d.trailing {
						sign = -1
					}
					if c.Direction() == ui.RightToLeft {
						sign = -sign
					}
					return sign
				},
				onChange: d.setPref,
				onCommit: func(v float32) {
					d.setPref(v)
					if s.onSplitCommit != nil {
						s.onSplitCommit()
					}
				},
				onCancel: d.setPref,
			})
		})
		slot.Children(func() {
			pane := themed(func() *ui.Theme { return portrait.TokensOf(c).Theme }).Style(
				style.Width(func() style.Length { return style.Px(widthFn()) }),
				style.Height(style.Fill),
				style.Position(style.Absolute),
				style.Top(0),
			)
			if d.trailing {
				pane.Style(style.InsetStart(0))
			} else {
				pane.Style(style.InsetEnd(0))
			}
			pane.Children(content)
		})
	})
}
