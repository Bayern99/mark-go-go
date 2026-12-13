package nativereview

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type reading struct {
	document *nativeeditor.Document
	path, id string
	text     string
	revision uint64
}

func read(win *nativeui.Window) reading {
	doc := win.Source()
	if doc == nil {
		return reading{}
	}
	info := win.Active()
	return reading{document: doc, path: info.Path, id: info.ID, text: doc.Source(), revision: doc.Version()}
}

func (r reading) current(win *nativeui.Window) bool {
	return r.document != nil && win.Source() == r.document && win.Active().ID == r.id &&
		win.Active().Path == r.path && r.document.Version() == r.revision
}

func (r reading) apply(win *nativeui.Window, replacement string) error {
	if !r.current(win) || win.Active().ReadOnly {
		return review.ErrStaleComparison
	}
	return r.document.Apply(r.revision, 0, len(r.text), r.text, replacement)
}

type panel struct {
	win            *nativeui.Window
	workspace      *workspace.Service
	proposals      *review.Service
	checkpoints    checkpointSource
	ctx            context.Context
	root           string
	update         func(func())
	now            func() time.Time
	latest         review.ReviewUpdateEvent
	selected       string
	compared       review.ChangeProposal
	base           reading
	decisions      map[string]review.HunkDecision
	open           bool
	proposalError  string
	restoreNotice  string
	dismissed      map[string]*dismissedProposal
	checkpointDocs map[string]*checkpointState

	latestVer        *ui.Signal[uint64]
	selectedSig      *ui.Signal[string]
	openSig          *ui.Signal[bool]
	comparedVer      *ui.Signal[uint64]
	decisionsVer     *ui.Signal[uint64]
	proposalErrorSig *ui.Signal[string]
	restoreNoticeSig *ui.Signal[string]
	changedVer       *ui.Signal[uint64]
}

type dismissedProposal struct {
	proposal  review.ChangeProposal
	decisions map[string]review.HunkDecision
	at        time.Time
}

const undoDismissTimeout = 8 * time.Second

var (
	proposalTriggerStyle = s.Of(
		s.Gap(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Height(portrait.Sizes.Regular),
		s.Radius(portrait.Radii.M),
		s.Padding(0, 11),
	)
	proposalTriggerTextStyle = s.Of(
		portrait.Type.UI.Attr(),
		s.FontWeight(500),
		s.MaxLines(1),
		s.Ellipsis("…"),
	)
	dynamicTooltipShadows = portrait.Shadows{{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}}
	dynamicTooltipStyle   = s.Of(
		s.MaxWidth(portrait.Form.MenuMax),
		s.Padding(portrait.Form.LabelGap, portrait.Form.PadX),
		s.Radius(portrait.Radii.S),
		portrait.Type.Meta.Attr(),
		dynamicTooltipShadows.Attr(),
	)
)

func (p *panel) ensureSignals() {
	if p.decisions == nil {
		p.decisions = map[string]review.HunkDecision{}
	}
	if p.checkpointDocs == nil {
		p.checkpointDocs = map[string]*checkpointState{}
	}
	if p.selected == "" && len(p.latest.Proposals) > 0 {
		p.selected = proposalTabs(p.latest.Proposals)[0].key
	}
	if p.latestVer == nil {
		p.latestVer = ui.NewSignal(uint64(0))
	}
	if p.selectedSig == nil {
		p.selectedSig = ui.NewSignal(p.selected)
	}
	if p.openSig == nil {
		p.openSig = ui.NewSignal(p.open)
	}
	if p.comparedVer == nil {
		p.comparedVer = ui.NewSignal(uint64(0))
	}
	if p.decisionsVer == nil {
		p.decisionsVer = ui.NewSignal(uint64(0))
	}
	if p.proposalErrorSig == nil {
		p.proposalErrorSig = ui.NewSignal(p.proposalError)
	}
	if p.restoreNoticeSig == nil {
		p.restoreNoticeSig = ui.NewSignal(p.restoreNotice)
	}
	if p.changedVer == nil {
		p.changedVer = ui.NewSignal(uint64(0))
	}
}

func (p *panel) setLatest(ev review.ReviewUpdateEvent) {
	p.latest = ev
	if len(ev.Proposals) == 0 {
		p.setOpen(false)
	} else {
		tabs := proposalTabs(ev.Proposals)
		found := false
		for _, tab := range tabs {
			if tab.key == p.selected {
				found = true
				break
			}
		}
		if !found {
			p.setSelected(tabs[0].key)
			p.clearComparison()
		}
	}
	if p.latestVer != nil {
		p.latestVer.Set(p.latestVer.Peek() + 1)
	}
}

func (p *panel) setSelected(id string) {
	p.selected = id
	if p.selectedSig != nil {
		p.selectedSig.Set(id)
	}
}

func (p *panel) setOpen(v bool) {
	p.open = v
	if p.openSig != nil {
		p.openSig.Set(v)
	}
}

func (p *panel) setCompared(base reading, compared review.ChangeProposal) {
	p.base = base
	p.compared = compared
	if p.comparedVer != nil {
		p.comparedVer.Set(p.comparedVer.Peek() + 1)
	}
}

func (p *panel) bumpDecisions() {
	if p.decisionsVer != nil {
		p.decisionsVer.Set(p.decisionsVer.Peek() + 1)
	}
}

func (p *panel) setProposalError(msg string) {
	p.proposalError = msg
	if p.proposalErrorSig != nil {
		p.proposalErrorSig.Set(msg)
	}
}

func (p *panel) setRestoreNotice(msg string) {
	p.restoreNotice = msg
	if p.restoreNoticeSig != nil {
		p.restoreNoticeSig.Set(msg)
	}
}

func (p *panel) bumpChanged() {
	if p.changedVer != nil {
		p.changedVer.Set(p.changedVer.Peek() + 1)
	}
}

func Install(work *workspace.Service, proposals *review.Service, checkpoints *review.CheckpointHost) func(*nativeui.Window) nativeui.Panels {
	return func(win *nativeui.Window) nativeui.Panels {
		ctx, cancel := context.WithCancel(win.Context())
		p := &panel{win: win, workspace: work, proposals: proposals, checkpoints: checkpoints, ctx: ctx, checkpointDocs: map[string]*checkpointState{}}
		p.ensureSignals()
		review.ReviewUpdated.Listen(win.Native(), func(event review.ReviewUpdateEvent) {
			if event.WorkspaceRoot == p.root && event.Revision >= p.latest.Revision {
				p.setLatest(event)
			}
		})
		return nativeui.Panels{Review: p.drawProposals, Checkpoints: p.drawCheckpoints, Changed: p.changed, Closed: cancel}
	}
}

func (p *panel) changed() {
	next := p.win.Workspace().Root
	if next != p.root {
		p.root = next
		p.setSelected("")
		p.setOpen(false)
		p.clearComparison()
		p.setLatest(p.proposals.Snapshot(next))
	}
	open := make(map[string]bool)
	for _, document := range p.win.Workspace().Documents {
		open[document.ID] = true
	}
	for id := range p.checkpointDocs {
		if !open[id] {
			delete(p.checkpointDocs, id)
		}
	}
	p.bumpChanged()
}

func (p *panel) clearComparison() {
	p.compared = review.ChangeProposal{}
	p.base = reading{}
	p.decisions = map[string]review.HunkDecision{}
	p.setProposalError("")
	if p.comparedVer != nil {
		p.comparedVer.Set(p.comparedVer.Peek() + 1)
	}
	p.bumpDecisions()
}

func (p *panel) drawProposals() {
	p.ensureSignals()
	c := ui.Current()
	sizeReader := c.Size()
	ui.Watch(p.restoreNoticeSig.Get, func(notice, _ string) {
		if notice == "" {
			return
		}
		c.Post(func() {
			title := p.restoreNoticeSig.Peek()
			if title == "" {
				return
			}
			p.restoreNotice = ""
			p.restoreNoticeSig.Set("")
			portrait.Notify(portrait.ToastSpec{
				ID:      "review:restore-conflict",
				Tone:    portrait.TokensOf(c).Tones.Danger,
				Title:   title,
				Timeout: undoDismissTimeout,
			})
		})
	})
	ui.Watch(p.openSig.Get, func(v, _ bool) {
		p.open = v
	})
	ui.Show(func() bool {
		_ = p.latestVer.Get()
		return len(p.latest.Proposals) > 0
	}, func() {
		ui.Row().Style(s.Padding(3, 12)).Children(func() {
			button := ui.ButtonBase().Key("Change proposals").Label("Change proposals").Style(proposalTriggerStyle).Checked(p.openSig).Expanded(p.openSig)
			ink := portrait.Press(button, portrait.ActionSecondary)
			button.Style(s.Dynamic(func() s.Attr {
				if p.openSig.Get() {
					return portrait.TokensOf(c).Materials.RaisedPress.Attr()
				}
				return s.Attr{}
			}))
			portrait.Tooltip(button, "Change proposals")
			button.Children(func() {
				portrait.GlyphWith(portrait.IconSparkle, portrait.IconSizes.S, portrait.GlyphSpec{Color: ink}).Style(s.NoShrink(true))
				ui.Text(func() string {
					_ = p.latestVer.Get()
					return fmt.Sprintf("Change proposals · %d", len(p.latest.Proposals))
				}).Style(proposalTriggerTextStyle)
			})
			button.OnClick(func() {
				p.setOpen(!p.openSig.Peek())
			})
			maxHeight := func() float32 {
				h := sizeReader.Get().Height
				return max(portrait.Form.MenuMin, h-2*portrait.Form.DialogPad)
			}
			portrait.PopoverWithSpec(button, p.openSig, portrait.PopoverSpec{
				Width:     portrait.Form.PopoverWide,
				Placement: ui.Placement{Side: ui.SideBottom, Align: s.Start},
				Opaque:    true,
				OnPanel: func(panel ui.Element) {
					panel.Style(s.Width(func() float32 {
						w := sizeReader.Get().Width
						return min(portrait.Form.PopoverWide, max(portrait.Form.MenuMin, w-2*portrait.Form.DialogPad))
					}))
				},
			}, func() {
				ui.ScrollView().Style(s.MaxHeight(maxHeight)).Children(func() {
					p.proposalPopover()
				})
			})
		})
	})
}

func (p *panel) proposalPopover() {
	c := ui.Current()
	ui.Column().Style(s.Gap(portrait.Form.Gap), s.Padding(0, portrait.Form.PadX)).Children(func() {
		ui.Dynamic(func() {
			_ = p.latestVer.Get()
			if len(p.latest.Proposals) == 0 {
				return
			}
			tabs := proposalTabs(p.latest.Proposals)
			p.proposalPicker(tabs)
			ui.Dynamic(func() {
				_ = p.changedVer.Get()
				_ = p.comparedVer.Get()
				sel := p.selectedSig.Get()
				active := p.latest.Proposals[0]
				for i, tab := range tabs {
					if tab.key == sel && i < len(p.latest.Proposals) {
						active = p.latest.Proposals[i]
						break
					}
				}
				if active.Summary != "" {
					ui.Text(active.Summary).Style(portrait.Type.UI.Attr(), s.TextColor(s.Palette.Text), s.Wrap(true))
				}
				if active.Source != "" {
					ui.Text(active.Source).Style(portrait.Type.Meta.Attr(), portrait.ColorStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Ink3 }))
				}
				if !proposalTargets(p.win.Active(), active) {
					portrait.PrimaryButton("Open "+proposalLabel(active), "Open "+proposalLabel(active)).Style(s.AlignSelf(s.Start)).OnClick(func() {
						p.openTarget(active)
					})
				} else {
					p.drawComparison(active)
				}
			})
			ui.Show(func() bool { return p.proposalErrorSig.Get() != "" }, func() {
				ui.Dynamic(func() {
					portrait.Alert(portrait.TokensOf(c).Tones.Danger, "Change proposal", p.proposalErrorSig.Get())
				})
			})
		})
	})
}

func proposalLabel(p review.ChangeProposal) string {
	if p.Path == "" {
		return "Untitled document"
	}
	return filepath.Base(p.Path)
}

type proposalTab struct {
	key, title, tip string
}

const maxProposalTabs = 4

func proposalTabs(proposals []review.ChangeProposal) []proposalTab {
	bases := make([]string, len(proposals))
	shared := map[string]int{}
	for i, item := range proposals {
		bases[i] = proposalLabel(item)
		shared[bases[i]]++
	}
	tabs := make([]proposalTab, len(proposals))
	for i, item := range proposals {
		title := bases[i]
		if shared[title] > 1 {
			title = proposalDisambiguation(item, i)
		}
		tip := item.Path
		if tip == "" {
			tip = item.RelPath
		}
		tabs[i] = proposalTab{key: item.ID, title: title, tip: tip}
	}
	keys := map[string]int{}
	for i := range tabs {
		if tabs[i].key == "" {
			tabs[i].key = fmt.Sprintf("proposal:%d", i)
		}
		keys[tabs[i].key]++
		if keys[tabs[i].key] > 1 {
			tabs[i].key = fmt.Sprintf("%s:%d", tabs[i].key, keys[tabs[i].key])
		}
	}
	titles := map[string]int{}
	for _, tab := range tabs {
		titles[tab.title]++
	}
	seen := map[string]int{}
	for i := range tabs {
		if titles[tabs[i].title] > 1 {
			seen[tabs[i].title]++
			tabs[i].title = fmt.Sprintf("%s (%d)", tabs[i].title, seen[tabs[i].title])
		}
	}
	return tabs
}

func proposalDisambiguation(p review.ChangeProposal, index int) string {
	rel := ""
	if p.Path != "" {
		rel = p.Path
		if p.WorkspaceRoot != "" {
			if trimmed, err := filepath.Rel(p.WorkspaceRoot, p.Path); err == nil && filepath.IsLocal(trimmed) {
				rel = trimmed
			}
		}
	}
	if trimmed := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(p.RelPath)), "./"); trimmed != "" {
		rel = trimmed
	}
	if rel == "" {
		return fmt.Sprintf("Untitled document %d", index+1)
	}
	rel = filepath.ToSlash(rel)
	if folder := filepath.ToSlash(filepath.Dir(rel)); folder != "" && folder != "." && folder != "/" {
		return folder + "/" + filepath.Base(rel)
	}
	return filepath.Base(rel)
}

func (p *panel) proposalPicker(tabs []proposalTab) {
	if len(tabs) > maxProposalTabs {
		options := make([]portrait.Option, 0, len(tabs))
		for _, tab := range tabs {
			options = append(options, portrait.Option{Value: tab.key, Label: tab.title})
		}
		sel := ui.NewSignal(p.selectedSig.Peek())
		ui.Watch(p.selectedSig.Get, func(v, _ string) {
			if sel.Peek() != v {
				sel.Set(v)
			}
		})
		ui.Watch(sel.Get, func(v, prev string) {
			if v != prev && v != p.selectedSig.Peek() {
				p.setSelected(v)
				p.clearComparison()
			}
		})
		trigger := portrait.Select(sel, options, portrait.SelectSpec{Label: "Change proposal documents", Width: portrait.Form.SelectMax})
		dynamicTooltip(trigger, func() string {
			cur := p.selectedSig.Get()
			for _, tab := range tabs {
				if tab.key == cur {
					return tab.tip
				}
			}
			return ""
		})
		return
	}
	portrait.Track("change proposals", func(track *portrait.Segments) {
		for _, tab := range tabs {
			tab := tab
			segment := track.SegmentKey(tab.key, tab.title, tab.title, func() bool {
				return p.selectedSig.Get() == tab.key
			})
			segment.Style(s.Grow(1), s.MinWidth(0))
			portrait.Tooltip(segment, tab.tip)
			segment.OnClick(func() {
				p.setSelected(tab.key)
				p.clearComparison()
			})
		}
	}).Label("Change proposal documents")
}

func dynamicTooltip(anchor ui.Element, text func() string) ui.Element {
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		tip.Label(text).Style(dynamicTooltipStyle, portrait.DynamicStyle(func(tok *portrait.Tokens) s.Attr {
			fill, ink := tok.Theme.Inverse, tok.Theme.InverseText
			if !fill.IsSet() || fill == s.Transparent {
				fill = tok.Colors.Ink
			}
			if !ink.IsSet() || ink == s.Transparent {
				ink = tok.Colors.Paper
			}
			return s.Of(s.Background(fill), s.TextColor(ink))
		}), portrait.Overlays.Tooltip.AttrFunc(anchor.FocusVisible))
		tip.Children(func() {
			ui.Text(text)
		})
	})
	return anchor
}

func proposalTargets(d workspace.DocumentInfo, p review.ChangeProposal) bool {
	if d.ID == "" || d.WorkspaceRoot != p.WorkspaceRoot {
		return false
	}
	if p.DocumentID != "" && d.ID == p.DocumentID {
		return true
	}
	return d.Path != "" && d.Path == p.Path
}

func (p *panel) openTarget(proposal review.ChangeProposal) {
	go func() {
		id := proposal.DocumentID
		if id == "" {
			id = proposal.Path
		}
		_, err := p.workspace.MCPOpenDocument(p.ctx, proposal.WorkspaceRoot, id, 0, false)
		if err != nil && id != proposal.Path && proposal.Path != "" {
			_, err = p.workspace.MCPOpenDocument(p.ctx, proposal.WorkspaceRoot, proposal.Path, 0, false)
		}
		if err != nil {
			p.win.Native().Update(func() {
				if p.ctx.Err() == nil && p.selected == proposal.ID && p.root == proposal.WorkspaceRoot {
					p.setProposalError(err.Error())
				}
			})
		}
	}()
}

func (p *panel) drawComparison(active review.ChangeProposal) {
	c := ui.Current()
	available := p.compared.ID == active.ID && p.compared.Revision == active.Revision && p.base.current(p.win)
	if !available {
		if p.compared.ID != "" {
			portrait.Alert(portrait.TokensOf(c).Tones.Warning, "Stale comparison", review.ErrStaleComparison.Error())
		}
		portrait.PrimaryButton("Compare current text", "Compare current text").Style(s.AlignSelf(s.Start)).OnClick(func() {
			base := read(p.win)
			compared, err := p.proposals.SyncProposal(p.root, active.ID, base.text)
			p.clearComparison()
			if err == nil {
				p.setCompared(base, compared)
			} else {
				p.setProposalError(err.Error())
			}
		})
	} else {
		drawDiffSidesWithVer(p.compared.Hunks, p.decisions, p.decisionsVer, diffSides{before: p.base.text, after: p.compared.ProposedText})
		if p.compared.HasConflict {
			portrait.Alert(portrait.TokensOf(c).Tones.Warning, "Conflicting hunks", "Some hunks conflict with concurrent edits.")
		}
	}
	ui.Row().Style(s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
		portrait.ButtonWith("Dismiss proposal", "Dismiss proposal", portrait.ButtonSpec{Look: portrait.ActionSecondary, DangerText: true}).OnClick(func() {
			p.dismissProposal(active)
		})
		ui.Spacer()
		if available {
			portrait.SecondaryButton("Accept all clean hunks", "Accept all clean hunks").OnClick(func() {
				for _, h := range p.compared.Hunks {
					if !h.Conflict && p.decisions[h.ID] != review.HunkRejected {
						p.decisions[h.ID] = review.HunkAccepted
					}
				}
				p.bumpDecisions()
			})
			portrait.PrimaryButton("Apply decisions", "Apply decisions").Disabled(func() bool {
				_ = p.decisionsVer.Get()
				_ = p.changedVer.Get()
				return len(p.decisions) == 0 || p.win.Active().ReadOnly
			}).OnClick(func() {
				err := p.proposals.ApplyReviewed(p.root, p.compared.ID, p.compared.Revision, p.base.text, p.decisions, func(next string) error {
					return p.base.apply(p.win, next)
				})
				if err == nil {
					p.clearComparison()
					err = p.win.Publish()
				}
				if err != nil {
					p.setProposalError(err.Error())
				}
			})
		}
	})
}

func (p *panel) dismissProposal(active review.ChangeProposal) {
	if _, err := p.proposals.DismissProposal(p.root, active.ID); err != nil {
		p.setProposalError(err.Error())
		return
	}
	decisions := make(map[string]review.HunkDecision, len(p.decisions))
	for id, decision := range p.decisions {
		decisions[id] = decision
	}
	if p.dismissed == nil {
		p.dismissed = map[string]*dismissedProposal{}
	}
	for id, kept := range p.dismissed {
		if time.Since(kept.at) > undoDismissTimeout {
			delete(p.dismissed, id)
		}
	}
	p.dismissed[active.ID] = &dismissedProposal{proposal: active, decisions: decisions, at: time.Now()}
	p.setSelected("")
	p.clearComparison()
	portrait.Notify(portrait.ToastSpec{
		ID:       "review:dismiss:" + active.ID,
		Tone:     portrait.CurrentTokens().Tones.Neutral,
		Title:    "Proposal dismissed",
		Action:   "Undo",
		Timeout:  undoDismissTimeout,
		OnAction: func(bool) { p.restoreDismissed(active.ID) },
	})
}

func (p *panel) restoreDismissed(id string) {
	dismissed := p.dismissed[id]
	if dismissed == nil {
		return
	}
	delete(p.dismissed, id)
	proposal := dismissed.proposal
	restored, err := p.proposals.RestoreProposal(review.ProposeInput{
		ID:            proposal.ID,
		WorkspaceRoot: proposal.WorkspaceRoot,
		DocumentID:    proposal.DocumentID,
		Path:          proposal.Path,
		Source:        proposal.Source,
		Summary:       proposal.Summary,
		BaseVersion:   proposal.BaseVersion,
		BaseText:      proposal.BaseText,
		ProposedText:  proposal.ProposedText,
	})
	if err != nil {
		p.setProposalError(err.Error())
		p.setRestoreNotice(err.Error())
		p.setLatest(p.proposals.Snapshot(p.root))
		return
	}
	for id, decision := range dismissed.decisions {
		if decision == "" || decision == review.HunkPending {
			continue
		}
		if next, err := p.proposals.DecideHunk(p.root, restored.ID, id, decision, proposal.LiveText); err == nil {
			restored = next
		}
	}
	p.setSelected(restored.ID)
	p.setLatest(p.proposals.Snapshot(p.root))
	p.clearComparison()
}
