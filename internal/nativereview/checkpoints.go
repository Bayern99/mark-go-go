package nativereview

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/egoist/mygo/style"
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
	restoreReturn                        ui.Element
	diffs                                map[string]review.CheckpointDiff
	diffsHash                            string
	diffsTried                           map[string]bool
	diffsRunning                         atomic.Bool

	labelSig       *ui.Signal[string]
	selectedSig    *ui.Signal[string]
	comparingSig   *ui.Signal[bool]
	busySig        *ui.Signal[bool]
	confirmOpenSig *ui.Signal[bool]
	verSig         *ui.Signal[uint64]
}

func (s *checkpointState) ensureSignals() {
	if s.labelSig == nil {
		s.labelSig = ui.NewSignal(s.label)
	}
	if s.selectedSig == nil {
		s.selectedSig = ui.NewSignal(s.selected)
	}
	if s.comparingSig == nil {
		s.comparingSig = ui.NewSignal(s.comparing)
	}
	if s.busySig == nil {
		s.busySig = ui.NewSignal(s.busy)
	}
	if s.confirmOpenSig == nil {
		s.confirmOpenSig = ui.NewSignal(s.confirmOpen)
	}
	if s.verSig == nil {
		s.verSig = ui.NewSignal(uint64(0))
	}
}

func (s *checkpointState) bump() {
	if s.verSig != nil {
		s.verSig.Set(s.verSig.Peek() + 1)
	}
}

func (s *checkpointState) setSelected(id string) {
	s.selected = id
	if s.selectedSig != nil {
		s.selectedSig.Set(id)
	}
}

func (s *checkpointState) setComparing(v bool) {
	s.comparing = v
	if s.comparingSig != nil {
		s.comparingSig.Set(v)
	}
}

func (s *checkpointState) setBusy(v bool) {
	s.busy = v
	if s.busySig != nil {
		s.busySig.Set(v)
	}
}

func (s *checkpointState) setLabel(v string) {
	s.label = v
	if s.labelSig != nil {
		s.labelSig.Set(v)
	}
}

func (s *checkpointState) setError(msg string) {
	s.errorText = msg
	s.bump()
}

func checkpointEmpty(title, description string) ui.Element {
	return portrait.Empty(portrait.EmptySpec{Icon: portrait.IconFileText, Title: title, Description: description})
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

func (p *panel) drawCheckpoints() {
	p.ensureSignals()
	c := ui.Current()
	sizeReader := c.Size()
	ui.Dynamic(func() {
		_ = p.changedVer.Get()
		active := p.win.Active()
		if active.Path == "" {
			checkpointEmpty("Save this document to use Checkpoints.", "Save the document before creating a version snapshot.")
			return
		}
		s := p.checkpointDocs[active.ID]
		if s == nil || s.path != active.Path {
			s = &checkpointState{id: active.ID, path: active.Path}
			p.checkpointDocs[active.ID] = s
			p.loadCheckpoints(s)
		}
		s.ensureSignals()
		current := read(p.win)
		diffHash := ""
		if current.document != nil {
			diffHash = review.ContentHash(current.text)
		}
		ui.Watch(s.labelSig.Get, func(v, _ string) {
			s.label = v
		})
		ui.Watch(s.confirmOpenSig.Get, func(v, _ bool) {
			s.confirmOpen = v
		})
		ui.Effect(func() {
			_ = s.verSig.Get()
			if len(s.items) > 0 {
				p.refreshCheckpointDiffs(s, current.text, diffHash)
			}
		})
		blocked := active.Edited || active.Conflict || active.Deleted
		ui.Column().Style(
			style.Width(func() float32 {
				return min(portrait.Form.PopoverWide, max(portrait.Form.MenuMin, sizeReader.Get().Width-40))
			}),
			style.Padding(portrait.Form.AreaPadY),
			style.Gap(portrait.Form.Gap),
		).Children(func() {
			ui.Text("Checkpoints").Style(portrait.Type.UI.Attr(), style.FontWeight(600), style.TextColor(style.Palette.Text))
			ui.Row().Style(style.Gap(portrait.Form.Gap)).Children(func() {
				field := portrait.TextField(s.labelSig, portrait.FieldSpec{Label: "Checkpoint label", Placeholder: "Optional label", Size: portrait.Form.FieldCompact})
				field.Frame().Style(style.Grow(1))
				save := func() {
					if err := p.win.Publish(); err != nil {
						s.createOp.Finish("", err, p.clock())
						return
					}
					p.createCheckpoint(s)
				}
				createBtn := portrait.AsyncButton("checkpoints-Create", "Create checkpoint", "Create checkpoint", portrait.AsyncButtonSpec{
					Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Form.FieldCompact, Disabled: blocked},
					PendingTitle: "Saving…",
					State:        &s.createOp,
					OnPress:      save,
				})
				if !blocked {
					createBtn.Disabled(func() bool {
						return s.busySig.Get() && !s.createOp.Running()
					})
				}
				field.Input().OnSubmit(func() {
					if !s.busy && !blocked && s.createOp.Start() {
						save()
					}
				})
			})
			portrait.AsyncResult("checkpoints-save-result", &s.createOp)
			if blocked {
				portrait.Caption("Save the current document and resolve any conflicts to create a checkpoint.").Style(style.Wrap(true))
			}
			ui.Show(func() bool {
				_ = s.verSig.Get()
				return !s.loaded && s.busySig.Get()
			}, func() {
				portrait.Caption("Loading checkpoints…")
			})
			ui.Show(func() bool {
				_ = s.verSig.Get()
				return s.loaded && len(s.items) == 0
			}, func() {
				checkpointEmpty("No checkpoints for this document.", "Create a checkpoint to save a version for comparison or restoration.")
			})
			ui.Show(func() bool {
				_ = s.verSig.Get()
				return len(s.items) > 0
			}, func() {
				p.drawCheckpointList(s, diffHash)
			})
			ui.Show(s.comparingSig, func() {
				ui.Dynamic(func() {
					_ = s.verSig.Get()
					_ = p.changedVer.Get()
					valid := s.base.current(p.win)
					if s.comparison.Identical && valid {
						portrait.Empty(portrait.EmptySpec{
							Icon:        portrait.IconCheckCircle,
							Title:       "No differences from the current text",
							Description: checkpointName(s.shown) + " · " + checkpointWhen(s.shown),
						})
					} else if !s.comparison.Identical {
						drawDiffSides(s.comparison.Hunks, nil, diffSides{before: s.base.text, after: s.original})
					}
					if !valid {
						portrait.Alert(portrait.TokensOf(c).Tones.Warning, "Document changed", "The document changed. Compare again before restoring.")
					}
					restore := portrait.ButtonWith("Restore shown version", "Restore shown version", portrait.ButtonSpec{
						Look:       portrait.ActionSecondary,
						DangerText: true,
						Disabled:   s.busySig.Get() || !valid || p.win.Active().ReadOnly || s.comparison.Identical,
					}).Style(style.AlignSelf(style.Start)).Ref(&s.restoreReturn)
					if s.comparison.Identical && valid {
						restore = portrait.Tooltip(restore, "This checkpoint matches the current text. Nothing to restore.")
					}
					restore.OnClick(func() {
						s.confirmOpenSig.Set(true)
						if c.KeyboardInput() {
							s.confirmKeys.Flip()
						}
					})
				})
			})
			ui.Show(func() bool {
				_ = s.verSig.Get()
				return s.errorText != ""
			}, func() {
				ui.Dynamic(func() {
					_ = s.verSig.Get()
					portrait.Alert(portrait.TokensOf(c).Tones.Danger, "Checkpoints", s.errorText)
					portrait.SecondaryButton("Refresh checkpoints", "Refresh checkpoints").Style(style.AlignSelf(style.Start)).Disabled(s.busySig).OnClick(func() {
						p.loadCheckpoints(s)
					})
				})
			})
		})
		portrait.Confirm(s.confirmOpenSig, portrait.ConfirmSpec{
			Title: "Restore checkpoint?", Keyboard: s.confirmKeys.Live(), Body: "Replace the current document text with the shown version?", ConfirmLabel: "Restore shown version", Return: &s.restoreReturn,
			OnConfirm: func() {
				err := s.base.apply(p.win, s.original)
				if err == nil {
					s.setComparing(false)
					err = p.win.Publish()
				}
				if err != nil {
					s.setError(err.Error())
				}
			},
		})
	})
}

func (p *panel) drawCheckpointList(s *checkpointState, hash string) {
	portrait.RaisedCard().Style(style.Width(style.Fill)).Children(func() {
		ui.ScrollView().Style(style.MaxHeight(portrait.Form.ListMax)).Label("Saved checkpoints").Children(func() {
			ui.Column().Style(style.Gap(4), style.Padding(3)).Children(func() {
				ui.Dynamic(func() {
					_ = s.verSig.Get()
					for _, item := range s.items {
						item := item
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
						selectedFn := func() bool { return s.selectedSig.Get() == item.ID }
						row := ui.ButtonBase().Key(item.ID).Label(name+" · "+backend+" · "+detail).Style(
							style.Width(style.Fill),
							style.Height(portrait.Sizes.Regular),
							style.Padding(0, 8),
							style.Gap(6),
							style.Radius(portrait.Radii.M),
							style.Align(style.Center),
							style.Dynamic(func() style.Attr {
								if selectedFn() {
									return style.ZIndex(0)
								}
								return style.ZIndex(1)
							}),
						).Checked(selectedFn).Disabled(s.busySig)
						portrait.Tooltip(row, item.Source)
						portrait.RowHoverWhen(row, func() bool { return !selectedFn() })
						row.Children(func() {
							portrait.RowCapsule(row, selectedFn, "checkpoints:"+s.id)
							ui.Text(name).Style(
								portrait.Type.UI.Attr(),
								style.FontWeight(500),
								style.TextColor(style.Palette.Text),
								style.ZIndex(1),
								style.MaxLines(1),
								style.Ellipsis("…"),
								style.Grow(1),
								style.MinWidth(0),
							)
							ui.Text(detail).Style(
								portrait.Type.Meta.Attr(),
								style.FontFeatures("tnum"),
								portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink3 }),
								style.ZIndex(1),
								style.MaxLines(1),
								style.NoShrink(true),
							)
						})
						row.OnClick(func() {
							s.setSelected(item.ID)
							s.setComparing(false)
						})
					}
				})
			})
		})
	})
	compareBtn := portrait.AsyncButton("checkpoints-Compare", "Compare", "Compare the selected checkpoint", portrait.AsyncButtonSpec{
		Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary},
		PendingTitle: "Comparing…",
		State:        &s.compareOp,
		OnPress:      func() { p.compareCheckpoint(s) },
	}).Style(style.AlignSelf(style.Start))
	compareBtn.Disabled(func() bool {
		return (s.busySig.Get() && !s.compareOp.Running()) || s.selectedSig.Get() == ""
	})
	portrait.AsyncResult("checkpoints-compare-result", &s.compareOp)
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
			s.bump()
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
				s.setLabel("")
				s.setComparing(false)
				s.setSelected(creation.Checkpoint.ID)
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
		s.setError(err.Error())
		return
	}
	s.loaded, s.items = true, list
	s.diffs, s.diffsHash, s.diffsTried = nil, "", nil
	if s.selected == "" && len(list) > 0 {
		s.setSelected(list[0].ID)
	}
	s.bump()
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
			s.base, s.original, s.shown, s.comparison = base, text, s.item(id), comparison
			s.setComparing(true)
			s.bump()
			s.compareOp.Finish(compareResult(comparison), nil, p.clock())
		}
	})
}

func (p *panel) checkpointTask(s *checkpointState, run func() func()) {
	s.setBusy(true)
	if s.errorText != "" {
		s.setError("")
	}
	go func() {
		result := run()
		p.onMain(func() {
			if p.ctx.Err() != nil || p.checkpointDocs[s.id] != s {
				return
			}
			s.setBusy(false)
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
