package nativereview

import (
	"context"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/egoist/mygo/ui"
)

type SceneState struct {
	Proposals       review.ReviewUpdateEvent
	Compared        review.ChangeProposal
	Comparison      *review.Comparison
	Checkpoints     []review.Checkpoint
	CheckpointDiffs map[string]review.CheckpointDiff
	Reused          *review.Checkpoint
}

type Scene struct{ p *panel }

func NewScene(win *nativeui.Window, state SceneState) *Scene {
	p := &panel{
		win:            win,
		ctx:            context.Background(),
		root:           win.Workspace().Root,
		latest:         state.Proposals,
		compared:       state.Compared,
		decisions:      map[string]review.HunkDecision{},
		checkpointDocs: map[string]*checkpointState{},
	}
	if len(state.Proposals.Proposals) > 0 {
		p.selected = state.Proposals.Proposals[0].ID
	}
	if source := win.Source(); source != nil && state.Compared.ID != "" {
		doc := win.Active()
		p.base = reading{document: source, id: doc.ID, path: doc.Path, text: source.Source(), revision: source.Version()}
	}
	if doc := win.Active(); doc.ID != "" {
		checkpoints := &checkpointState{id: doc.ID, path: doc.Path, loaded: true, items: state.Checkpoints, diffs: state.CheckpointDiffs}
		if current := win.Source(); current != nil {
			checkpoints.diffsHash = review.ContentHash(current.Source())
		}
		if len(checkpoints.items) > 0 {
			checkpoints.selected, checkpoints.shown = checkpoints.items[0].ID, checkpoints.items[0]
		}
		if len(state.Checkpoints) > 0 && state.Comparison != nil {
			checkpoints.comparing, checkpoints.comparison, checkpoints.base = true, *state.Comparison, p.base
			checkpoints.original = p.base.text
		}
		if state.Reused != nil {
			checkpoints.selected = state.Reused.ID
			checkpoints.createOp.Finish(checkpointSaved(review.CheckpointCreation{Checkpoint: *state.Reused, Checkpoints: state.Checkpoints}), nil, time.UnixMilli(state.Reused.CreatedAt).Add(time.Minute))
		}
		p.checkpointDocs[doc.ID] = checkpoints
	}
	return &Scene{p: p}
}

func (s *Scene) OpenProposals() { s.p.open = true }

func (s *Scene) Proposals(c *ui.Context) { s.p.drawProposals(c) }

func (s *Scene) Checkpoints(c *ui.Context) { s.p.drawCheckpoints(c) }

func (s *Scene) ShowCheckpointList() {
	for _, state := range s.p.checkpointDocs {
		state.comparing = false
	}
}

func Hunks(c *ui.Context, hunks []review.DiffHunk) { drawDiff(c, hunks, nil) }
