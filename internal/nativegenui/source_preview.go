package nativegenui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type sourcePreviewState struct {
	key, cardID      string
	open             bool
	choice           int
	hitStart, hitEnd int
	hitText          string
	secHash          string
}

type sourceExcerptKey struct {
	source     string
	start, end int
	kind       int
	hitStart   int
	hitEnd     int
	choice     int
}

type sourcePreviewTarget struct {
	anchor     *ui.Element
	key, label string
	cardID     string
	ref        Reference
	section    workspace.Section
	node       Node
	found      bool
}

const sourceExcerptLimit = 600

func (v *documentView) previewSourceSignal() *ui.Signal[sourcePreviewState] {
	if v.previewSourceSig == nil {
		v.previewSourceSig = ui.NewSignal(v.previewSource)
	}
	return v.previewSourceSig
}

func (v *documentView) setPreviewSource(next sourcePreviewState) {
	v.previewSource = next
	if v.previewSourceSig != nil {
		v.previewSourceSig.Set(next)
	}
}

func (v *documentView) toggleSourcePreview(key, cardID string) {
	if v.previewSource.open && v.previewSource.key == key {
		v.setPreviewSource(sourcePreviewState{})
		return
	}
	v.setPreviewSource(sourcePreviewState{key: key, cardID: cardID, open: true, choice: -1})
}

func (v *documentView) drawSourcePreview() {
	c := ui.Current()
	stateSig := v.previewSourceSignal()
	srcRev := v.sourceRevision()
	readRev := v.readerRevision()

	ui.Watch(func() uint64 {
		return readRev.Get()
	}, func(_, _ uint64) {
		if v.previewSource.open {
			target := sourcePreviewTargetForKey(v.previewTargets, v.previewSource.key)
			if target == nil || target.anchor == nil || !target.anchor.Valid() {
				v.setPreviewSource(sourcePreviewState{})
			}
		}
	})

	needlesMemo := ui.NewMemoFunc(func() []string {
		state := stateSig.Get()
		if !state.open {
			return nil
		}
		target := sourcePreviewTargetForKey(v.previewTargets, state.key)
		if target == nil {
			return nil
		}
		if r := v.reader(); r != nil && r.slots != nil && state.cardID != "" {
			if slot := r.slots[state.cardID]; slot != nil {
				_ = slot.val.Get()
			}
		}
		return v.sourceNeedles(target.node)
	}, slices.Equal)

	ui.Dynamic(func() {
		state := stateSig.Get()
		if !state.open {
			return
		}
		_ = srcRev.Get()
		_ = readRev.Get()
		needles := needlesMemo.Get()
		target := sourcePreviewTargetForKey(v.previewTargets, state.key)
		if target == nil || target.anchor == nil || !target.anchor.Valid() {
			return
		}
		anchor := *target.anchor
		ref, section, found := target.ref, target.section, target.found
		if r := v.reader(); r != nil && r.surface != nil {
			if idx := strings.LastIndex(target.key, "/"); idx >= 0 && idx+1 < len(target.key) {
				sourceID := target.key[idx+1:]
				ref, section, found = v.source(sourceID)
			}
		}
		loc := locatePreviewSource(target.node.ID, v.sourceText, ref, section, found, needles, v.notes)
		activeChoice := state.activeChoice(loc)
		if activeChoice < 0 && state.choice >= 0 {
			next := state
			next.choice = -1
			next.hitStart, next.hitEnd, next.hitText = 0, 0, ""
			next.secHash = ""
			v.setPreviewSource(next)
			state = next
		}
		pane := v.paneBoundsPeek()
		width := min(portrait.Form.PopoverWide, max(0, pane.W-2*portrait.Shell.PageInset))
		above, maxHeight := notePopoverRoom(pane, anchor)
		placement := popoverPlacement(above)
		openSig := ui.NewSignal(true)
		closedByButton := false
		ui.Watch(openSig.Get, func(open, prev bool) {
			if prev && !open && !closedByButton {
				if v.previewSource.open && v.previewSource.key == state.key {
					v.setPreviewSource(sourcePreviewState{})
				}
			}
		})
		portrait.PopoverWithSpec(anchor, openSig, portrait.PopoverSpec{
			Width: width, MaxHeight: maxHeight, Title: target.label, Opaque: true, Placement: placement,
			OnPanel: func(panel ui.Element) {
				panel.Label("Source preview: " + target.label)
				constrainPopoverInPane(panel, anchor, v, portrait.Form.PopoverWide, func(pane ui.Rect) float32 {
					_, h := notePopoverRoom(pane, anchor)
					return h
				})
			},
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(portrait.Form.Gap), s.Padding(0, portrait.Form.PadX, portrait.Form.PadX, portrait.Form.PadX)).Children(func() {
				switch {
				case !found:
					portrait.Alert(portrait.TokensOf(c).Tones.Danger, "Source missing", "This section is no longer in the document.")
				case ref.Hash != "" && !section.UnchangedSince(ref.Hash):
					portrait.Alert(portrait.TokensOf(c).Tones.Warning, "Source changed", "This section changed after the view was generated. Open in Markdown to read its current text.")
				default:
					if ref.Hash == "" {
						portrait.Type.Meta.Apply(ui.Text("Source version at generation time cannot be verified.")).Style(portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink3 }))
					}
					if loc.kind == sourceLocateSection {
						portrait.Type.Meta.Apply(ui.Text("Section only")).Style(portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink3 }))
					}
					if loc.kind == sourceLocateMultiple {
						portrait.Type.Meta.Apply(ui.Text(strconv.Itoa(len(loc.hits)) + " matches — choose one")).Style(portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink3 }))
						labels := make([]string, len(loc.hits))
						for i, hit := range loc.hits {
							labels[i] = candidateSnippet(v.sourceText, hitSection(loc, hit), hit)
						}
						labels = distinguishCandidateSnippets(v.sourceText, loc, labels)
						for i, hit := range loc.hits {
							choice := i
							hit := hit
							label := labels[i]
							name := "Match " + strconv.Itoa(i+1) + ": " + label
							btn := portrait.ButtonWith(label, name, portrait.ButtonSpec{
								Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, Selected: activeChoice == choice, NoTooltip: true,
							})
							btn.OnClick(func() {
								next := v.previewSource
								next.choice = choice
								sec := hitSection(loc, hit)
								next.hitStart, next.hitEnd, next.hitText = hit.start-sec.Start, hit.end-sec.Start, hit.text
								next.secHash = sec.Hash
								v.setPreviewSource(next)
							})
						}
					}
					if loc.kind != sourceLocateMultiple || activeChoice >= 0 {
						portrait.Type.Small.Apply(ui.Text(v.excerpt(target.key, loc, activeChoice))).Style(portrait.ColorStyle(func(tok *portrait.Tokens) s.Color { return tok.Colors.Ink2 })).Selectable()
					}
				}
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(portrait.Form.Gap), s.Align(s.Center)).Children(func() {
					jumpReady := found && (loc.kind != sourceLocateMultiple || activeChoice >= 0)
					openMarkdown := portrait.ButtonWith("Open in Markdown", "Open in Markdown", portrait.ButtonSpec{
						Look: portrait.ActionPrimary, Size: portrait.Sizes.Compact, Disabled: !jumpReady,
					})
					openMarkdown.OnClick(func() {
						if !jumpReady {
							return
						}
						highlightCard(v.reader(), target.node)
						start, end := loc.jump(activeChoice)
						jump := section
						jump.Start, jump.End = start, end
						v.openSourceInMarkdown(jump)
						closedByButton = true
						openSig.Set(false)
						v.setPreviewSource(sourcePreviewState{})
					})
					closeBtn := portrait.ButtonWith("", "Close", portrait.ButtonSpec{Look: portrait.Quiet, Size: portrait.Sizes.Compact, Leading: portrait.IconX})
					closeBtn.OnClick(func() {
						closedByButton = true
						openSig.Set(false)
						v.setPreviewSource(sourcePreviewState{})
						anchor.Focus()
					})
				})
			})
		})
	})
}

func (v *documentView) openSourceInMarkdown(section workspace.Section) {
	if v.openSource != nil {
		v.openSource(section)
	}
}

func (state sourcePreviewState) activeChoice(loc sourceLocate) int {
	if loc.kind != sourceLocateMultiple || state.choice < 0 || state.choice >= len(loc.hits) {
		return -1
	}
	hit := loc.hits[state.choice]
	sec := hitSection(loc, hit)
	if hit.start-sec.Start != state.hitStart || hit.end-sec.Start != state.hitEnd || hit.text != state.hitText || sec.Hash != state.secHash {
		return -1
	}
	return state.choice
}

func sourcePreviewTargetForKey(targets []sourcePreviewTarget, key string) *sourcePreviewTarget {
	for i := range targets {
		if targets[i].key == key {
			return &targets[i]
		}
	}
	return nil
}

func (v *documentView) excerpt(source string, loc sourceLocate, choice int) string {
	start, end := loc.jump(choice)
	key := sourceExcerptKey{source: source, start: loc.section.Start, end: loc.section.End, kind: loc.kind, hitStart: start, hitEnd: end, choice: choice}
	if excerpt, ok := v.excerpts[key]; ok {
		return excerpt
	}
	excerpt := ""
	if v.excerptSource != nil {
		excerpt = v.excerptSource(v.sourceText, loc, choice)
	} else {
		excerpt = loc.excerpt(v.sourceText, choice)
	}
	if v.excerpts == nil {
		v.excerpts = map[sourceExcerptKey]string{}
	}
	v.excerpts[key] = excerpt
	return excerpt
}

func sourceExcerpt(raw string, section workspace.Section) string {
	a, b := byteAt(raw, section.Start), byteAt(raw, section.End)
	if a >= b || a > len(raw) {
		return ""
	}
	if b > len(raw) {
		b = len(raw)
	}
	excerpt := strings.TrimSpace(raw[a:b])
	runes := 0
	for i := range excerpt {
		if runes == sourceExcerptLimit {
			return strings.TrimSpace(excerpt[:i]) + "…"
		}
		runes++
	}
	return excerpt
}
