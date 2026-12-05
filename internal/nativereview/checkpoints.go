package nativereview

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/egoist/mygo/ui"
)

type checkpointSource interface {
	List(ctx context.Context, documentID, path string) ([]review.Checkpoint, error)
	Create(ctx context.Context, documentID, path, expectedText, label, source string) (review.CheckpointCreation, error)
	Read(ctx context.Context, documentID, path, checkpointID string) (string, error)
	DiffStats(ctx context.Context, documentID, path, against string) (map[string]review.CheckpointDiff, error)
}

type checkpointState struct {
	id, path, label, selected, errorText string
	items                                []review.Checkpoint
	loaded, busy, comparing              bool
	base                                 reading
	original                             string
	shown                                review.Checkpoint
	comparison                           review.Comparison
	compareOp                            portrait.AsyncOperation
	createOp                             portrait.AsyncOperation
	confirmOpen                          bool
	confirmKeys                          portrait.KeyTrigger
	restoreReturn                        ui.Handle
	diffs                                map[string]review.CheckpointDiff
	diffsHash                            string
	diffsTried                           map[string]bool
	diffsRunning                         atomic.Bool
}

func checkpointEmpty(c *ui.Context, title, description string) ui.Element {
	return portrait.Empty(c, portrait.EmptySpec{Icon: portrait.IconFileText, Title: title, Description: description})
}

func checkpointName(item review.Checkpoint) string {
	if name := strings.TrimSpace(item.Label); name != "" {
		return name
	}
	return "Snapshot"
}

func checkpointWhen(item review.Checkpoint) string {
	return time.UnixMilli(item.CreatedAt).Local().Format("2006-01-02 15:04")
}

func checkpointDiffText(diff review.CheckpointDiff) string {
	if diff.Identical {
		return "Same as current"
	}
	return fmt.Sprintf("+%d −%d", diff.Added, diff.Removed)
}

func compareResult(comparison review.Comparison) string {
	if comparison.Identical {
		return "No differences"
	}
	return "Differences found"
}

func checkpointSaved(creation review.CheckpointCreation) string {
	if !creation.Created {
		return "Already saved as “" + checkpointName(creation.Checkpoint) + "”"
	}
	return "Saved as “" + checkpointName(creation.Checkpoint) + "”"
}

func (s *checkpointState) item(id string) review.Checkpoint {
	for _, item := range s.items {
		if item.ID == id {
			return item
		}
	}
	return review.Checkpoint{ID: id}
}

func (s *checkpointState) diff(item review.Checkpoint, hash string) (review.CheckpointDiff, bool) {
	if hash == "" {
		return review.CheckpointDiff{}, false
	}
	if item.ContentHash != "" && item.ContentHash == hash {
		return review.CheckpointDiff{Identical: true}, true
	}
	if s.diffsHash != hash {
		return review.CheckpointDiff{}, false
	}
	diff, ok := s.diffs[item.ID]
	return diff, ok
}

func (p *panel) drawCheckpoints(c *ui.Context) {
	width, _ := c.Size()
	active := p.win.Active()
	if active.Path == "" {
		checkpointEmpty(c, "Save this document to use Checkpoints.", "Save the document before creating a version snapshot.")
		return
	}
	s := p.checkpointDocs[active.ID]
	if s == nil || s.path != active.Path {
		s = &checkpointState{id: active.ID, path: active.Path}
		p.checkpointDocs[active.ID] = s
		p.loadCheckpoints(s)
	}
	current := read(p.win)
	diffHash := ""
	if current.document != nil {
		diffHash = review.ContentHash(current.text)
	}
	ui.Column(c).Width(min(portrait.Form.PopoverWide, max(portrait.Form.MenuMin, width-40))).Padding(portrait.Form.AreaPadY).Gap(portrait.Form.Gap).Children(func() {
		portrait.Type.UI.Apply(ui.Text(c, "Checkpoints")).FontWeight(600).TextColor(portrait.Colors.Ink)
		ui.Row(c).Gap(portrait.Form.Gap).Children(func() {
			field := portrait.TextField(c, &s.label, portrait.FieldSpec{Label: "Checkpoint label", Placeholder: "Optional label", Size: portrait.Form.FieldCompact})
			field.Frame().Grow(1)
			input := field.Input()
			canCreate := !s.busy && !active.Edited && !active.Conflict && !active.Deleted
			save := func() {
				if err := p.win.Publish(); err != nil {
					s.createOp.Finish("", err, p.clock())
					return
				}
				p.createCheckpoint(s)
			}
			portrait.AsyncButton(c, "checkpoints-Create", "Create checkpoint", "Create checkpoint", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Form.FieldCompact, Disabled: !canCreate},
				PendingTitle: "Saving…",
				State:        &s.createOp,
				OnPress:      save,
			})
			if input.Submitted() && canCreate && s.createOp.Start() {
				save()
			}
		})
		portrait.AsyncResult(c, "checkpoints-save-result", &s.createOp)
		if active.Edited || active.Conflict || active.Deleted {
			portrait.Caption(c, "Save the current document and resolve any conflicts to create a checkpoint.").Wrap()
		}
		if !s.loaded && s.busy {
			portrait.Caption(c, "Loading checkpoints…")
		}
		if s.loaded && len(s.items) == 0 {
			checkpointEmpty(c, "No checkpoints for this document.", "Create a checkpoint to save a version for comparison or restoration.")
		}
		if len(s.items) > 0 {
			p.refreshCheckpointDiffs(s, current.text, diffHash)
			p.drawCheckpointList(c, s, diffHash)
		}
		if s.comparing {
			valid := s.base.current(p.win)
			if s.comparison.Identical && valid {
				portrait.Empty(c, portrait.EmptySpec{Icon: portrait.IconCheckCircle, Title: "No differences from the current text", Description: checkpointName(s.shown) + " · " + checkpointWhen(s.shown)})
			} else if !s.comparison.Identical {
				drawDiffSides(c, s.comparison.Hunks, nil, diffSides{before: s.base.text, after: s.original})
			}
			if !valid {
				portrait.Alert(c, portrait.Tones.Warning, "Document changed", "The document changed. Compare again before restoring.")
			}
			restore := portrait.ButtonWith(c, "Restore shown version", "Restore shown version", portrait.ButtonSpec{Look: portrait.ActionSecondary, DangerText: true}).AlignSelf(ui.Start).
				Disabled(s.busy || !valid || active.ReadOnly || s.comparison.Identical).Bind(&s.restoreReturn)
			if s.comparison.Identical && valid {
				restore = portrait.Tooltip(c, restore, "This checkpoint matches the current text. Nothing to restore.")
			}
			if restore.Clicked() {
				s.confirmOpen = true
				if c.KeyboardInput() {
					s.confirmKeys.Flip()
				}
			}
		}
		if s.errorText != "" {
			portrait.Alert(c, portrait.Tones.Danger, "Checkpoints", s.errorText)
			if portrait.SecondaryButton(c, "Refresh checkpoints", "Refresh checkpoints").AlignSelf(ui.Start).Disabled(s.busy).Clicked() {
				p.loadCheckpoints(s)
			}
		}
	})
	portrait.Confirm(c, &s.confirmOpen, portrait.ConfirmSpec{
		Title: "Restore checkpoint?", Keyboard: s.confirmKeys.Live(c), Body: "Replace the current document text with the shown version?", ConfirmLabel: "Restore shown version", Return: &s.restoreReturn,
		OnConfirm: func() {
			err := s.base.apply(p.win, s.original)
			if err == nil {
				s.comparing = false
				err = p.win.Publish()
			}
			if err != nil {
				s.errorText = err.Error()
			}
		},
	})
}

func (p *panel) drawCheckpointList(c *ui.Context, s *checkpointState, hash string) {
	portrait.RaisedCard(c).FillWidth().Children(func() {
		ui.Scroll(c).MaxHeight(portrait.Form.ListMax).Label("Saved checkpoints").Children(func() {
			ui.Column(c).Gap(4).Padding(3).Children(func() {
				for _, item := range s.items {
					when := checkpointWhen(item)
					backend := "Git ref"
					if item.Backend == "local" {
						backend = "Local snapshot"
					}
					detail := when
					if chip, ok := s.diff(item, hash); ok {
						detail = checkpointDiffText(chip) + " · " + when
					}
					name := checkpointName(item)
					selected := s.selected == item.ID
					row := ui.ButtonBase(c.Key(item.ID)).Label(name+" · "+backend+" · "+detail).FillWidth().Height(portrait.Sizes.Regular).Padding(0, 8).Gap(6).Radius(portrait.Radii.M).AlignItems(ui.Center).Selected(selected).Disabled(s.busy)
					portrait.Tooltip(c, row, item.Source)
					if selected {
						portrait.ClearHover(row)
					} else {
						portrait.RowHover(row, row.Hovered())
						row.ZIndex(1)
					}
					row.Children(func() {
						portrait.RowCapsule(c, row, selected, "checkpoints:"+s.id)
						portrait.Type.UI.Apply(ui.Text(c, name)).FontWeight(500).TextColor(portrait.Colors.Ink).ZIndex(1).MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0)
						portrait.Type.Meta.Apply(ui.Text(c, detail)).FontFeatures("tnum").TextColor(portrait.Colors.Ink3).ZIndex(1).MaxLines(1).Shrink(0)
					})
					if row.Clicked() {
						s.selected = item.ID
						s.comparing = false
					}
				}
			})
		})
	})
	portrait.AsyncButton(c, "checkpoints-Compare", "Compare", "Compare the selected checkpoint", portrait.AsyncButtonSpec{
		Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: s.busy || s.selected == ""},
		PendingTitle: "Comparing…",
		State:        &s.compareOp,
		OnPress:      func() { p.compareCheckpoint(s) },
	}).AlignSelf(ui.Start)
	portrait.AsyncResult(c, "checkpoints-compare-result", &s.compareOp)
}

func (p *panel) refreshCheckpointDiffs(s *checkpointState, text, hash string) {
	if p.checkpoints == nil || hash == "" {
		return
	}
	if s.diffsHash != hash {
		s.diffsHash, s.diffs, s.diffsTried = hash, map[string]review.CheckpointDiff{}, map[string]bool{}
	}
	if s.diffsRunning.Load() {
		return
	}
	var pending []string
	for _, item := range s.items {
		if item.ContentHash == hash || s.diffsTried[item.ID] {
			continue
		}
		pending = append(pending, item.ID)
	}
	if len(pending) == 0 {
		return
	}
	for _, id := range pending {
		s.diffsTried[id] = true
	}
	s.diffsRunning.Store(true)
	go func() {
		diffs, err := p.checkpoints.DiffStats(p.ctx, s.id, s.path, text)
		s.diffsRunning.Store(false)
		if err != nil || len(diffs) == 0 {
			return
		}
		p.onMain(func() {
			if p.ctx.Err() != nil || p.checkpointDocs[s.id] != s || s.diffsHash != hash {
				return
			}
			for id, diff := range diffs {
				s.diffs[id] = diff
			}
		})
	}()
}

func (p *panel) loadCheckpoints(s *checkpointState) {
	p.checkpointTask(s, func() func() {
		list, err := p.checkpoints.List(p.ctx, s.id, s.path)
		return func() { s.updateList(list, err) }
	})
}

func (p *panel) createCheckpoint(s *checkpointState) {
	base := read(p.win)
	label := strings.TrimSpace(s.label)
	p.checkpointTask(s, func() func() {
		creation, err := p.checkpoints.Create(p.ctx, s.id, s.path, base.text, label, "user")
		return func() {
			if err == nil {
				s.label = ""
				s.comparing = false
				s.selected = creation.Checkpoint.ID
			}
			s.updateList(creation.Checkpoints, err)
			if err != nil {
				s.createOp.Finish("", err, p.clock())
				return
			}
			s.createOp.Finish(checkpointSaved(creation), nil, p.clock())
		}
	})
}

func (s *checkpointState) updateList(list []review.Checkpoint, err error) {
	if err != nil {
		s.errorText = err.Error()
		return
	}
	s.loaded, s.items = true, list
	s.diffs, s.diffsHash, s.diffsTried = nil, "", nil
	if s.selected == "" && len(list) > 0 {
		s.selected = list[0].ID
	}
}

func (p *panel) compareCheckpoint(s *checkpointState) {
	base, id := read(p.win), s.selected
	p.checkpointTask(s, func() func() {
		text, err := p.checkpoints.Read(p.ctx, s.id, s.path, id)
		if err != nil {
			return func() { s.compareOp.Finish("", err, p.clock()) }
		}
		comparison := review.Compare(base.text, text)
		return func() {
			s.comparing, s.base, s.original, s.shown, s.comparison = true, base, text, s.item(id), comparison
			s.compareOp.Finish(compareResult(comparison), nil, p.clock())
		}
	})
}

func (p *panel) checkpointTask(s *checkpointState, run func() func()) {
	s.busy, s.errorText = true, ""
	go func() {
		result := run()
		p.onMain(func() {
			if p.ctx.Err() != nil || p.checkpointDocs[s.id] != s {
				return
			}
			s.busy = false
			result()
		})
	}()
}

func (p *panel) onMain(change func()) {
	if p.update != nil {
		p.update(change)
		return
	}
	p.win.Native().Update(change)
}

func (p *panel) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}
