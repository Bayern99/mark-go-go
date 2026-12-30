package nativegenui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type Reading struct {
	fonts                        portrait.ReaderTypography
	remaining                    int
	surface                      *Surface
	scroll                       *ui.ScrollState
	Replacing                    []string
	states                       map[string]*componentState
	Sources                      func(Node)
	SelectItem                   func(Node, string)
	CanSelect                    func(Node) bool
	LoadImage                    func(src string) (ui.ImageSource, error)
	images                       sync.Map
	problems                     map[string]string
	problemMeta                  map[string]problemEntry
	problemSeq                   uint64
	resetSeq                     map[string]uint64
	scopeValidateSeq             map[string]uint64
	drawingProblems              map[string]string
	presses                      []press
	changed                      bool
	touched                      map[string]bool
	invalidations                map[string]string
	OnAction                     func()
	fits                         map[measuredText]textFit
	session                      *openuilang.Session
	created                      []string
	loads, cards                 uint64
	inCard                       bool
	owners                       cardOwners
	halo, haloShown              uint64
	jumpID                       string
	jumpRun, jumpDrawn, jumpDone uint64
	jumpAt                       time.Time
	jumpElement                  *openuilang.Element

	rev        *ui.Signal[uint64]
	structRev  *ui.Signal[uint64]
	problemRev *ui.Signal[uint64]
	noticeRev  *ui.Signal[uint64]
	haloSig    *ui.Signal[uint64]
	jumpSig    *ui.Signal[uint64]
	slots      map[string]*slotState
	rootKeys   *ui.Signal[[]slotKey]
}

func (r *Reading) scrollState() *ui.ScrollState {
	if r.scroll == nil {
		r.scroll = ui.NewScrollState()
	}
	return r.scroll
}

func (r *Reading) revision() *ui.Signal[uint64] {
	if r.rev == nil {
		r.rev = ui.NewSignal(uint64(0))
	}
	return r.rev
}

func (r *Reading) bumpRev() {
	if r.rev != nil {
		r.rev.Set(r.rev.Peek() + 1)
	}
}

func (r *Reading) structRevision() *ui.Signal[uint64] {
	if r.structRev == nil {
		r.structRev = ui.NewSignal(uint64(0))
	}
	return r.structRev
}

func (r *Reading) bumpStruct() {
	if r.structRev != nil {
		r.structRev.Set(r.structRev.Peek() + 1)
	}
	r.bumpRev()
}

func (r *Reading) problemRevision() *ui.Signal[uint64] {
	if r.problemRev == nil {
		r.problemRev = ui.NewSignal(uint64(0))
	}
	return r.problemRev
}

func (r *Reading) bumpProblems() {
	if r.problemRev != nil {
		r.problemRev.Set(r.problemRev.Peek() + 1)
	}
}

func (r *Reading) noticeRevision() *ui.Signal[uint64] {
	if r.noticeRev == nil {
		r.noticeRev = ui.NewSignal(uint64(0))
	}
	return r.noticeRev
}

func (r *Reading) bumpNotices() {
	if r.noticeRev != nil {
		r.noticeRev.Set(r.noticeRev.Peek() + 1)
	}
}

func (r *Reading) haloSignal() *ui.Signal[uint64] {
	if r.haloSig == nil {
		r.haloSig = ui.NewSignal(r.halo)
	}
	return r.haloSig
}

func (r *Reading) jumpSignal() *ui.Signal[uint64] {
	if r.jumpSig == nil {
		r.jumpSig = ui.NewSignal(r.jumpRun)
	}
	return r.jumpSig
}

func (r *Reading) setSurface(s *Surface) {
	prev := r.surface
	r.surface = s
	if s == nil || prev == nil || prev.Session != s.Session {
		r.slots = nil
		r.rootKeys = nil
		r.bumpStruct()
		return
	}
	if r.slots != nil {
		reconciled := r.reconcileProblems()
		r.syncSlots()
		if reconciled {
			r.bumpProblems()
		}
		r.bumpNotices()
	}
	r.bumpRev()
}

func (r *Reading) SetReplacing(ids []string) {
	r.setReplacing(ids)
}

func (r *Reading) setReplacing(ids []string) {
	r.Replacing = ids
	if r.surface != nil && r.surface.Session != nil && r.slots != nil {
		r.syncSlots()
		r.bumpRev()
		return
	}
	r.bumpStruct()
}

type cardOwners struct {
	elements []ui.Element
}

func (o *cardOwners) reset() {
	o.elements = o.elements[:0]
}

func (o *cardOwners) enter(card ui.Element) {
	o.elements = append(o.elements, card)
}

func (o *cardOwners) leave() {
	if len(o.elements) > 0 {
		o.elements = o.elements[:len(o.elements)-1]
	}
}

func (o *cardOwners) owner() ui.Element {
	if len(o.elements) == 0 {
		return ui.Element{}
	}
	return o.elements[len(o.elements)-1]
}

type jumpFill struct {
	r      *Reading
	run    uint64
	framed bool
}

func (f jumpFill) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	tok := portrait.TokensIn(p)
	if f.framed && tok.GenUI.Card.From.A > 0 {
		p.FillRadii(box, radii, tok.GenUI.Card.From)
	}
	if f.r.jumpDone == f.run || p.ReduceMotion() {
		f.r.jumpDone = f.run
		return
	}
	if f.r.jumpAt.IsZero() {
		f.r.jumpAt = p.Now()
	}
	h := tok.Highlights.Jump
	elapsed := p.Now().Sub(f.r.jumpAt)
	if elapsed >= h.Duration {
		f.r.jumpDone, f.r.jumpAt = f.run, time.Time{}
		return
	}
	p.RepaintNext()
	if tint := h.At(elapsed); tint.A > 0 {
		p.FillRadii(box, radii, tint)
	}
}

type componentState struct {
	frame              ui.Element
	height             float32
	tab, column, order int
	expanded, open     bool
	scroll             *ui.ScrollState
	text, shown, note  string
	number             float64
	date               time.Time
	now                func() time.Time
	editing, started   bool
	running, flipped   bool
	resetSeq           uint64
	validateSeq        uint64
	timer              timerState
	textMount          *textFieldMount

	tabSig      *ui.Signal[int]
	expandedSig *ui.Signal[bool]
	openSig     *ui.Signal[bool]
	columnSig   *ui.Signal[int]
	orderSig    *ui.Signal[int]
	textSig     *ui.Signal[string]
	noteSig     *ui.Signal[string]
	numSig      *ui.Signal[float64]
	boolSig     *ui.Signal[bool]
	flippedSig  *ui.Signal[bool]
	runningSig  *ui.Signal[bool]
}

func (st *componentState) scrollState() *ui.ScrollState {
	if st.scroll == nil {
		st.scroll = ui.NewScrollState()
	}
	return st.scroll
}

type componentSnapshot struct {
	tab, column, order int
	expanded, open     bool
	scrollX, scrollY   float32
	text, shown, note  string
	number             float64
	date               time.Time
	flipped            bool
}

type readingSnapshot struct {
	surface       *Surface
	session       *openuilang.Session
	created       []string
	touched       map[string]bool
	invalidations map[string]string
	problems      map[string]string
	problemMeta   map[string]problemEntry
	problemSeq    uint64
	scrollX       float32
	scrollY       float32
	states        map[string]componentSnapshot
}

func (r *Reading) snapshotCommitted() *readingSnapshot {
	snap := &readingSnapshot{
		surface:       r.surface,
		session:       r.session.Clone(),
		created:       slices.Clone(r.created),
		touched:       maps.Clone(r.touched),
		invalidations: maps.Clone(r.invalidations),
		problems:      maps.Clone(r.problems),
		problemMeta:   maps.Clone(r.problemMeta),
		problemSeq:    r.problemSeq,
	}
	if r.scroll != nil {
		snap.scrollX, snap.scrollY = r.scroll.X(), r.scroll.Y()
	}
	if len(r.states) > 0 {
		snap.states = make(map[string]componentSnapshot, len(r.states))
		for id, st := range r.states {
			if st == nil {
				continue
			}
			cs := componentSnapshot{
				tab: st.tab, column: st.column, order: st.order,
				expanded: st.expanded, open: st.open,
				text: st.text, shown: st.shown, note: st.note,
				number: st.number, date: st.date, flipped: st.flipped,
			}
			if st.scroll != nil {
				cs.scrollX, cs.scrollY = st.scroll.X(), st.scroll.Y()
			}
			snap.states[id] = cs
		}
	}
	return snap
}

func (r *Reading) restoreCommitted(snap *readingSnapshot) {
	r.images.Clear()
	r.presses, r.changed = nil, false
	if snap == nil || snap.surface == nil {
		r.surface = nil
		r.session = nil
		r.created = nil
		r.touched = map[string]bool{}
		r.invalidations = map[string]string{}
		r.problems = map[string]string{}
		r.problemMeta = nil
		r.problemSeq = 0
		r.resetSeq = nil
		r.scopeValidateSeq = nil
		r.states = map[string]*componentState{}
		r.slots = nil
		r.rootKeys = nil
		if r.scroll != nil {
			r.scroll.ScrollTo(0, 0)
		}
		r.bumpStruct()
		return
	}
	restoredSession := snap.session.Clone()
	r.surface = snap.surface
	r.session = restoredSession
	r.created = slices.Clone(snap.created)
	r.touched = maps.Clone(snap.touched)
	if r.touched == nil {
		r.touched = map[string]bool{}
	}
	r.invalidations = maps.Clone(snap.invalidations)
	if r.invalidations == nil {
		r.invalidations = map[string]string{}
	}
	r.problems = maps.Clone(snap.problems)
	if r.problems == nil {
		r.problems = map[string]string{}
	}
	r.problemMeta = maps.Clone(snap.problemMeta)
	r.problemSeq = snap.problemSeq
	r.resetSeq = nil
	r.scopeValidateSeq = nil
	if r.surface.Session != nil && restoredSession != nil {
		r.surface.Session = restoredSession
		r.surface.refresh()
	}
	r.states = make(map[string]*componentState, len(snap.states))
	for id, cs := range snap.states {
		st := &componentState{
			tab: cs.tab, column: cs.column, order: cs.order,
			expanded: cs.expanded, open: cs.open,
			text: cs.text, shown: cs.shown, note: cs.note,
			number: cs.number, date: cs.date, flipped: cs.flipped,
		}
		if cs.scrollX != 0 || cs.scrollY != 0 {
			st.scrollState().ScrollTo(cs.scrollX, cs.scrollY)
		}
		r.states[id] = st
	}
	r.slots = nil
	r.rootKeys = nil
	r.bumpStruct()
	if r.scroll != nil {
		r.scroll.ScrollTo(snap.scrollX, snap.scrollY)
	}
}

func (r *Reading) resetToDefaults() {
	if r.surface == nil {
		if r.scroll != nil {
			r.scroll.ScrollTo(0, 0)
		}
		return
	}
	s := r.surface
	if s.Session != nil && s.program != nil {
		s.resume(openuilang.NewSession())
	}
	r.session = nil
	r.touched = nil
	r.invalidations = nil
	r.Load(s)
	if r.scroll != nil {
		r.scroll.ScrollTo(0, 0)
	}
}

func (r *Reading) loadPreview(s *Surface) {
	r.session = nil
	r.touched = nil
	r.invalidations = nil
	r.Load(s)
	if r.scroll != nil {
		r.scroll.ScrollTo(0, 0)
	}
}

func (r *Reading) advancePreview(s *Surface) {
	if s == nil || s.Session == nil || r.session == nil {
		r.loadPreview(s)
		return
	}
	if r.touched == nil {
		r.touched = map[string]bool{}
	}
	if r.invalidations == nil {
		r.invalidations = map[string]string{}
	}
	s.adoptSession(r.session, r.touched, r.invalidations, true)
	r.session, r.created = s.Session, s.created
	r.setSurface(s)
}

func (r *Reading) handoff(s *Surface) (hadEdits, retained, invalidated bool) {
	if s == nil || s.Session == nil || r.session == nil {
		r.Load(s)
		return false, false, false
	}
	if r.touched == nil {
		r.touched = map[string]bool{}
	}
	if r.invalidations == nil {
		r.invalidations = map[string]string{}
	}
	hadEdits, retained, invalidated = s.adoptSession(r.session, r.touched, r.invalidations, true)
	r.session, r.created = s.Session, s.created
	r.problems, r.problemMeta, r.problemSeq, r.presses, r.changed = map[string]string{}, nil, 0, nil, false
	r.setSurface(s)
	return hadEdits, retained, invalidated
}

func (r *Reading) Load(s *Surface) {
	r.surface = s
	if s != nil && s.Session != nil {
		if r.session != nil && slices.Equal(r.created, s.created) {
			if r.touched == nil {
				r.touched = map[string]bool{}
			}
			if r.invalidations == nil {
				r.invalidations = map[string]string{}
			}
			s.adoptSession(r.session, r.touched, r.invalidations, false)
		} else {
			r.touched = nil
			r.invalidations = nil
			r.loads++
		}
		r.session, r.created = s.Session, s.created
	} else if s != nil {
		r.loads++
	}
	r.images.Clear()
	r.problems, r.problemMeta, r.problemSeq, r.presses, r.changed = map[string]string{}, nil, 0, nil, false
	r.resetSeq = nil
	r.scopeValidateSeq = nil
	if r.touched == nil {
		r.touched = map[string]bool{}
	}
	if r.invalidations == nil {
		r.invalidations = map[string]string{}
	}
	for _, state := range r.states {
		state.text, state.shown, state.note, state.number, state.date = "", "", "", 0, time.Time{}
		state.editing, state.started, state.running, state.flipped = false, false, false, false
		state.resetSeq, state.validateSeq = 0, 0
		state.textSig, state.noteSig, state.numSig, state.boolSig = nil, nil, nil, nil
		state.flippedSig, state.runningSig = nil, nil
		state.timer = timerState{}
		state.textMount = nil
	}
	if r.states == nil {
		r.states = map[string]*componentState{}
	}
	r.slots = nil
	r.rootKeys = nil
	r.bumpStruct()
}

func (r *Reading) View() { r.view(0) }

func (r *Reading) view(size float32) {
	structRev := r.structRevision()
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
		ui.ScrollView().TrackScroll(r.scrollState()).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(
				style.Padding(readingPadding, readingPadding, portrait.GenUI.ReadingBottom, readingPadding),
				style.Gap(portrait.GenUI.CardGap),
			).Children(func() {
				ui.Dynamic(func() {
					_ = structRev.Get()
					r.fonts = portrait.ReaderFor(size)
					if r.surface == nil {
						return
					}
					r.remaining = max(4096, len(r.surface.Nodes)*2)
					r.cards = 0
					r.owners.reset()
					r.jumpDrawn = 0
					if r.surface.Session != nil {
						r.jumpElement = r.surface.jumpTarget(r.jumpID)
						r.statements()
						return
					}
					r.node("root", map[string]bool{})
				})
			})
		})
		r.drawHalo()
	})
}

func (r *Reading) Halo() {
	r.halo++
	if r.haloSig != nil {
		r.haloSig.Set(r.halo)
	}
}

func (r *Reading) Highlight(id string) {
	r.jumpRun++
	r.jumpID = id
	r.jumpAt = time.Time{}
	r.jumpElement = nil
	if r.surface != nil && r.surface.Session != nil {
		r.jumpElement = r.surface.jumpTarget(id)
	}
	if r.jumpSig != nil {
		r.jumpSig.Set(r.jumpRun)
	}
}

func (r *Reading) jump(e ui.Element, framed bool, isTarget func() bool) ui.Element {
	jumpSig := r.jumpSignal()
	e.MaterialFunc(func() ui.Material {
		run := jumpSig.Get()
		if run == 0 || r.jumpID == "" || r.jumpDone == run || !isTarget() {
			return nil
		}
		return jumpFill{r: r, run: run, framed: framed}
	})
	return e
}

func (r *Reading) jumpNode(e ui.Element, n Node, framed bool) ui.Element {
	return r.jump(e, framed, func() bool {
		return n.ComponentID == r.jumpID || n.ID == r.jumpID
	})
}

func (r *Reading) drawHalo() {
	c := ui.Current()
	haloSig := r.haloSignal()
	ui.Dynamic(func() {
		run := haloSig.Get()
		if run == 0 || run == r.haloShown {
			return
		}
		tok := portrait.TokensOf(c)
		h := tok.GenUI.Halo
		if !portrait.Animates(false) {
			r.haloShown = run
			return
		}
		scale := ui.Keyframes([]ui.Keyframe{{At: 0, Value: h.From}, {At: h.Duration, Value: h.To, Ease: h.Ease.Easing()}})
		fade := ui.Keyframes(h.Opacity())
		ui.Box().Key("halo").Style(
			style.Position(style.Absolute),
			style.Top(-h.Inset), style.Left(-h.Inset), style.Right(-h.Inset), style.Bottom(-h.Inset),
			style.Radius(12), style.ZIndex(2),
			style.Origin(h.Center.X, h.Center.Y),
			style.Scale(scale.Get),
			ui.LiveOpacity(fade),
			ui.GradientFill(h.Fill),
		).IgnoreInput(true).AccessHidden(true)
		cancel := c.After(h.Duration, func() {
			if r.halo == run {
				r.haloShown = run
				haloSig.Set(run)
			}
		})
		ui.OnCleanup(cancel)
	})
}

func (r *Reading) card(e ui.Element, framed bool) ui.Element {
	g := portrait.GenUI
	if framed {
		e.Style(
			style.Radius(g.CardRadius), style.Padding(g.CardPadding),
			portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.GenUI.Card }),
		)
	}
	i := r.cards
	r.cards++
	if !portrait.Animates(false) {
		return e
	}
	m := g.Enter
	p := ui.Keyframes([]ui.Keyframe{{At: 0, Value: 0}, {At: m.Duration, Value: 1, Ease: m.Ease.Easing()}}, ui.KeyframeOptions{Delay: m.Delay(int(i))})
	e.Style(
		ui.LiveOpacity(p),
		style.Y(func() float32 { return (1 - p.Get()) * m.Rise }),
	).Blur(func() float64 {
		if b := float64((1 - p.Get()) * m.Blur); b > 0.01 {
			return b
		}
		return 0
	})
	return e
}

const (
	rowCardBasis   = 260
	metricMinWidth = 140
	metricGap      = 12
)

func (r *Reading) cardTitle(title string) {
	r.fonts.Style(portrait.Type.Meta).Apply(ui.Text(strings.ToUpper(title))).Style(
		style.FontWeight(600),
		style.LetterSpacing(0.07*r.fonts.Style(portrait.Type.Meta).Size),
		portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
	).Role(ui.RoleHeading).Label(title)
}

func (r *Reading) node(id string, parents map[string]bool) {
	if r.remaining <= 0 {
		if r.remaining == 0 {
			ui.Text("This layout repeats too many components to display.").Role(ui.RoleAlert)
			r.remaining--
		}
		return
	}
	r.remaining--
	n, ok := r.surface.Nodes[id]
	if !ok || parents[id] || len(parents) > 64 {
		ui.Text("Invalid component reference: " + id).Role(ui.RoleAlert)
		return
	}
	parents[id] = true
	defer delete(parents, id)
	state := r.states[id]
	if state == nil {
		state = &componentState{}
		r.states[id] = state
	}
	children := func() {
		for _, child := range n.Children.IDs {
			r.node(child, parents)
		}
	}
	switch n.Component {
	case "Column":
		layout(ui.Column().Key(id).Style(style.Gap(12)), n).Children(children)
	case "Row":
		layout(ui.Row().Key(id).Style(style.Wrap(true), style.Gap(12)), n).Children(children)
	case "Tabs":
		if len(n.Tabs) == 0 {
			return
		}
		names := make([]string, len(n.Tabs))
		for i, t := range n.Tabs {
			names[i] = t.Title.String()
		}
		state.tab = min(state.tab, len(names)-1)
		if state.tabSig == nil {
			state.tabSig = ui.NewSignal(state.tab)
		}
		tabSig := state.tabSig
		ui.Watch(tabSig.Get, func(v, _ int) { state.tab = v })
		layout(ui.Column().Key(id).Style(style.Gap(8)), n).Children(func() {
			r.fonts.Segmented(tabSig, names, "Reading sections")
			ui.Dynamic(func() {
				tab := min(max(tabSig.Get(), 0), len(n.Tabs)-1)
				r.node(n.Tabs[tab].Child, map[string]bool{id: true})
			})
		})
	case "Card":
		g := portrait.GenUI
		card := layout(ui.Column().Key(id).Style(
			style.Gap(8), style.Padding(g.CardPadding), style.Radius(g.CardRadius),
			portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.GenUI.Card }),
		), n)
		if n.Weight > 0 {
			card.Style(style.Basis(rowCardBasis))
		}
		r.jumpNode(card, n, true).Children(func() {
			outer := r.inCard
			r.inCard = true
			r.owners.enter(card)
			r.node(n.Child, parents)
			r.owners.leave()
			r.inCard = outer
		})
	case "Text":
		layout(ui.Column().Key(id), n).Children(func() {
			opts := &readOnlyMarkdown
			if n.Variant == "caption" {
				opts = &captionMarkdown
			}
			r.markdown(n.Text.String(), opts)
		})
	default:
		busy := slices.Contains(r.Replacing, id) || (n.ComponentID != "" && slices.Contains(r.Replacing, n.ComponentID))
		if !busy && state.frame.Valid() {
			if h := state.frame.Bounds().H; h > 0 {
				state.height = h
			}
		}
		frame := r.card(layout(ui.Column().Key(id).Style(style.Gap(8)), n).Ref(&state.frame).Busy(busy), !r.inCard)
		frame = r.jumpNode(frame, n, !r.inCard)
		if !r.inCard && !r.owners.owner().Valid() {
			r.owners.enter(frame)
			defer r.owners.leave()
		}
		if busy {
			frame.Style(
				portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.GenUI.Replacing }),
				style.MinHeight(max(64, state.height)),
			).Children(func() {
				if n.Title != "" {
					r.cardTitle(n.Title)
				}
				updatingStatus()
				cardSkeleton()
			})
			return
		}
		frame.Children(func() {
			if n.Title != "" {
				r.cardTitle(n.Title)
			}
			switch n.Component {
			case "KeyPoints":
				if state.expandedSig == nil {
					state.expandedSig = ui.NewSignal(state.expanded)
				}
				expSig := state.expandedSig
				ui.Dynamic(func() {
					expanded := expSig.Get()
					count := len(n.Items)
					if !expanded {
						count = min(count, 4)
					}
					for i, raw := range n.Items[:count] {
						var text string
						if json.Unmarshal(raw, &text) == nil {
							ui.Row().Key(i).Style(style.Gap(8), style.Align(style.Start)).Children(func() {
								r.fonts.Style(portrait.Type.Meta).Apply(ui.Textf("%02d", i+1)).Style(
									style.FontWeight(600), style.FontFeatures("tnum"),
									portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
									style.Width(24), style.NoShrink(true), style.Padding(4, 0, 0, 0),
								).AccessHidden(true)
								r.fonts.Style(portrait.Type.Reading).Apply(ui.Text(text)).Style(style.Grow(1), style.MinWidth(0)).Selectable()
							})
						}
					}
					if len(n.Items) > 4 {
						label := fmt.Sprintf("Show all %d", len(n.Items))
						if expanded {
							label = "Show fewer"
						}
						toggle := r.fonts.ButtonWith(label, label, portrait.ButtonSpec{Look: portrait.ActionSecondary}).Style(style.AlignSelf(style.Start))
						toggle.OnClick(func() {
							state.expanded = !expanded
							expSig.Set(state.expanded)
						})
					}
				})
			case "MetricGrid":
				grid := ui.Box().Style(style.Gap(metricGap), style.Align(style.Stretch))
				gridSize := grid.Size()
				grid.Style(style.Dynamic(func() style.Attr {
					columns := len(n.Metrics)
					if width := gridSize.Get().Width; width > 0 {
						columns = max(1, min(columns, int((width+metricGap)/(metricMinWidth+metricGap))))
					}
					return style.Columns(style.Repeat(max(1, columns), style.Fr(1)))
				}))
				grid.Children(func() {
					for i, m := range n.Metrics {
						metric := m
						ui.Column().Key(i).Style(style.Gap(2), style.MinWidth(0)).Children(func() {
							r.fonts.Style(portrait.Type.Meta).Apply(ui.Text(metric.Label)).Style(portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }))
							ui.Row().Style(style.Gap(3), style.Align(style.Baseline)).Children(func() {
								r.fonts.Style(portrait.Type.Title).In(portrait.FontDisplay).Apply(ui.Text(metric.Value)).Style(style.FontWeight(600), style.FontFeatures("lnum, tnum"))
								if metric.Unit != "" {
									r.fonts.Style(portrait.Type.UI).Apply(ui.Text(metric.Unit)).Style(portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }))
								}
							})
							if metric.Change != "" {
								mark := map[string]string{"up": "▲ ", "down": "▼ ", "flat": "■ "}[metric.Trend]
								r.fonts.Style(portrait.Type.Meta).Apply(ui.Text(mark + metric.Change)).Label(strings.TrimSpace(metric.Trend + " " + metric.Change)).Style(
									portrait.ColorStyle(func(tok *portrait.Tokens) style.Color {
										switch metric.Trend {
										case "up":
											return tok.Colors.Success
										case "down":
											return tok.Colors.Danger
										default:
											return tok.Colors.Ink3
										}
									}),
								)
							}
						})
					}
				})
			case "ComparisonTable":
				r.comparison(n, state)
			case "Timeline":
				ui.Column().Children(func() {
					for i, e := range n.Events {
						ui.Row().Key(i).Style(style.Gap(12), style.Align(style.Stretch)).Children(func() {
							r.fonts.Style(portrait.Type.Meta).Apply(ui.Text(e.When)).Style(
								style.FontWeight(600),
								portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Accent }),
								style.MinWidth(54), style.NoShrink(true), style.Padding(6, 0, 0, 0),
							)
							ui.Column().Style(
								style.Grow(1), style.MinWidth(0), style.Padding(0, 0, 12, 12),
								portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
									return style.Shadow(style.BoxShadow{X: 2, Color: tok.Colors.LineStrong, Inset: true})
								}),
							).Children(func() {
								r.fonts.Style(portrait.Type.Reading).Apply(ui.Text(e.Title)).Style(style.FontWeight(600))
								if e.Detail != "" {
									r.fonts.Style(portrait.Type.Reading).Apply(ui.Text(e.Detail)).Style(portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 })).Selectable()
								}
							})
						})
					}
				})
			case "Checklist":
				for i, raw := range n.Items {
					var item struct {
						Text  string
						Quote *string
						Done  bool
					}
					if json.Unmarshal(raw, &item) != nil {
						continue
					}
					status := "Incomplete. Show in source."
					if item.Done {
						status = "Completed. Show in source."
					}
					disabledFn := func() bool {
						_ = r.revision().Get()
						return r.SelectItem == nil || (r.CanSelect != nil && !r.CanSelect(n))
					}
					b := ui.ButtonBase().Key(i).Label(item.Text).Description(status).Disabled(disabledFn).DimDisabled(false).Style(style.Gap(8), style.Radius(6), style.Padding(4, 6), style.Align(style.Start))
					portrait.Press(b, portrait.ActionSecondary)
					done := item.Done
					itemText := item.Text
					itemQuote := item.Quote
					b.Children(func() {
						box := ui.Row().Style(
							style.Width(portrait.IconSizes.M), style.Height(portrait.IconSizes.M), style.NoShrink(true),
							style.Margin(6, 0, 0, 0), style.Radius(4), style.BorderWidth(1),
							style.Align(style.Center), style.Justify(style.Center),
							portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
								if done {
									return style.Of(style.Background(tok.Colors.Accent), style.BorderColor(tok.Colors.Accent))
								}
								return style.BorderColor(tok.Colors.Ink3)
							}),
						)
						if done {
							box.Children(func() {
								portrait.GlyphDynamic(portrait.IconCheck, portrait.IconSizes.XS, func(tok *portrait.Tokens) style.Color { return tok.Colors.OnAccent })
							})
						}
						r.fonts.Style(portrait.Type.Reading).Apply(ui.Text(itemText)).Style(
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color {
								if done {
									return tok.Colors.Ink3
								}
								return tok.Colors.Ink
							}),
							style.Grow(1), style.MinWidth(0),
						)
					})
					b.OnClick(func() {
						if r.SelectItem == nil || (r.CanSelect != nil && !r.CanSelect(n)) {
							return
						}
						quote := itemText
						if itemQuote != nil {
							quote = *itemQuote
						}
						r.SelectItem(n, quote)
					})
				}
			default:
				ui.Textf("“%s” is not a component this app can show.", n.Component).Role(ui.RoleAlert)
			}
			if r.Sources != nil && len(n.Sources) > 0 {
				r.Sources(n)
			}
		})
	}
}

func updatingStatus() ui.Element {
	return portrait.Type.Meta.Apply(ui.Text("Updating card…")).Style(portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 })).Role(ui.RoleStatus)
}

func skeleton(bars int) {
	for i, width := range []float32{82, 64, 38}[:bars] {
		shimmering(ui.Box().Key(i).Style(style.Width(style.Percent(width)), style.Height(7)))
	}
}

func shimmering(e ui.Element) ui.Element {
	c := ui.Current()
	e.Style(style.Radius(portrait.GenUI.SkeletonRadius)).AccessHidden(true)
	phase := ui.Loop(portrait.SkeletonPeriod, ui.Linear)
	e.Style(style.Dynamic(func() style.Attr {
		tok := portrait.TokensOf(c)
		if !portrait.LoopsFor(c) {
			return style.Background(tok.GenUI.Shimmer.Base)
		}
		return ui.GradientFill(tok.GenUI.Shimmer.Gradient(phase.Get()))
	}))
	return e
}

func viewSkeleton() {
	ui.Column().Key("skeleton").Style(style.Gap(12)).AccessHidden(true).Children(func() {
		shimmering(ui.Box().Style(style.Width(style.Percent(60)), style.Height(14)))
		ui.Row().Style(style.Wrap(true), style.Gap(12)).Children(func() {
			for i := range 2 {
				shimmering(ui.Box().Key(i).Style(style.Grow(1), style.Basis(220), style.Height(96)))
			}
		})
		shimmering(ui.Box().Style(style.Width(style.Fill), style.Height(96)))
	})
}

func cardSkeleton() {
	ui.Column().Key("skeleton").Style(style.Gap(8), style.Grow(1)).AccessHidden(true).Children(func() {
		shimmering(ui.Box().Style(style.Width(style.Percent(60)), style.Height(14)))
		shimmering(ui.Box().Style(style.Grow(1), style.MinHeight(54)))
	})
}

func (r *Reading) markdown(text string, opts *markdown.Options) {
	theme := *opts.Theme
	theme.FontSize *= r.fonts.Scale
	markdown.View(text, &markdown.Options{OnLink: opts.OnLink, Theme: &theme})
}

var readOnlyMarkdown = markdown.Options{OnLink: func(string) {}, Theme: &markdown.Theme{FontSize: portrait.Type.Small.Size, CodeFont: portrait.FontMono, CodeSize: portrait.Type.Meta.Size / portrait.Type.Small.Size}}
var captionMarkdown = markdown.Options{OnLink: func(string) {}, Theme: &markdown.Theme{FontSize: portrait.Type.Meta.Size, CodeFont: portrait.FontMono, CodeSize: portrait.Type.Meta.Size / portrait.Type.Meta.Size}}

func layout(box ui.Element, n Node) ui.Element {
	align := map[string]style.Alignment{"center": style.Center, "end": style.End, "start": style.Start, "stretch": style.Stretch, "spaceBetween": style.SpaceBetween, "spaceAround": style.SpaceAround, "spaceEvenly": style.SpaceEvenly}
	box.Style(style.MinWidth(0))
	a := n.Accessibility
	if a.Label.String() != "" {
		box.Role(ui.RoleGroup).Label(a.Label.String())
	}
	if a.Description.String() != "" {
		box.Description(a.Description.String())
	}
	if string(a.Hidden) == "true" {
		box.AccessHidden(true)
	}
	switch a.Live {
	case "polite":
		box.Role(ui.RoleStatus)
	case "assertive":
		box.Role(ui.RoleAlert)
	}
	if n.Weight > 0 {
		box.Style(style.Grow(float32(n.Weight)), style.Basis(0))
	}
	if a, ok := align[n.Align]; ok {
		box.Style(style.Align(a))
	}
	if a, ok := align[n.Justify]; ok {
		box.Style(style.Justify(a))
	}
	return box
}

var decimal = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)$`)

func number(cell string) (float64, bool) {
	clean := strings.Map(func(r rune) rune {
		if strings.ContainsRune(",%$€£¥", r) || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, cell)
	if !decimal.MatchString(clean) {
		return 0, false
	}
	v, err := strconv.ParseFloat(clean, 64)
	return v, err == nil
}

func (r *Reading) comparison(n Node, st *componentState) {
	columnWidth := 128 * r.fonts.Scale
	if st.columnSig == nil {
		st.columnSig = ui.NewSignal(st.column)
	}
	if st.orderSig == nil {
		st.orderSig = ui.NewSignal(st.order)
	}
	colSig, ordSig := st.columnSig, st.orderSig
	name := strings.TrimSpace(n.Title + " table")
	if n.Title == "" {
		name = "Comparison table"
	}
	ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.MinWidth(0)).TrackScroll(st.scrollState()).Role(ui.RoleGroup).Label(name + ", scrollable").Focusable().Children(func() {
		ui.Dynamic(func() {
			col, ord := colSig.Get(), ordSig.Get()
			ui.Column().Style(style.NoShrink(true)).Role(ui.RoleTable).Label(name).RowCount(len(n.Rows) + 1).ColumnCount(len(n.Columns)).Children(func() {
				ui.Row().Role(ui.RoleRow).Children(func() {
					for i, label := range n.Columns {
						colIdx := i
						if strings.TrimSpace(label) == "" {
							label = fmt.Sprintf("Column %d", i+1)
						}
						order := ui.SortNone
						mark := " ↕"
						if col == i && ord != 0 {
							if ord == 1 {
								order, mark = ui.SortAscending, " ↑"
							} else {
								order, mark = ui.SortDescending, " ↓"
							}
						}
						ui.Column().Key(i).Style(style.Width(columnWidth), style.NoShrink(true)).Role(ui.RoleColumnHeader).Label(label).Sort(order).Children(func() {
							r.fonts.SortButton(label+mark, "Sort by "+label).OnClick(func() {
								if st.column != colIdx {
									st.order = 0
								}
								st.column = colIdx
								st.order = (st.order + 1) % 3
								colSig.Set(st.column)
								ordSig.Set(st.order)
							})
						})
					}
				})
				rows := slices.Clone(n.Rows)
				if ord != 0 && col < len(n.Columns) {
					collator := collate.New(language.English, collate.Numeric, collate.IgnoreCase)
					slices.SortStableFunc(rows, func(a, b []string) int {
						x, y := a[col], b[col]
						left, lok := number(x)
						right, rok := number(y)
						var result int
						if lok && rok {
							result = cmp.Compare(left, right)
						} else {
							result = collator.CompareString(x, y)
						}
						if ord == 2 {
							return -result
						}
						return result
					})
				}
				for _, row := range rows {
					ui.Row().Role(ui.RoleRow).Children(func() {
						for i, value := range row {
							role := ui.RoleCell
							if i == 0 {
								role = ui.RoleRowHeader
							}
							ui.Text(value).Style(style.FontSize(r.fonts.Field), style.Width(columnWidth), style.NoShrink(true), style.Padding(5)).Role(role).Label(value).Selectable()
						}
					})
				}
			})
		})
	})
}
