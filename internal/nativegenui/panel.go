package nativegenui

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/usererror"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed catalog.txt
var catalog string

type sourceReturnFocus struct {
	key   string
	armed bool
}

type documentView struct {
	editor                                                         ui.Reader[portrait.EditorTokens]
	reading                                                        Reading
	preview                                                        *Reading
	committed                                                      *readingSnapshot
	stream                                                         *statementStream
	snapshot                                                       genui.ViewEvent
	awaitingCommit, committedInRun, panelClosed, answerRecorded    bool
	observe                                                        func(genui.UIEvent)
	loaded, requestEdited                                          bool
	options, failureOpen                                           bool
	focusCancel, focusRequest                                      bool
	request, message, note, noteTarget, noteError, focusNoteTarget string
	pane, requestInput                                             ui.Element
	sourceText, imagesFor                                          string
	excerptSource                                                  func(string, sourceLocate, int) string
	openSource                                                     func(workspace.Section)
	excerpts                                                       map[sourceExcerptKey]string
	sections                                                       map[headingKey]workspace.Section
	notes                                                          []workspace.Note
	lastIDs                                                        []string
	lastReason, refineTarget, refineLabel, refineDraft             string
	refineDraftEdited, refineRun, refineRestore, refineDetached    bool
	run                                                            generationRun
	previewSource                                                  sourcePreviewState
	previewTargets                                                 []sourcePreviewTarget
	sourceReturn                                                   sourceReturnFocus
	previewAnchors                                                 map[string]*ui.Element
	loadWait                                                       portrait.Pending

	rev              *ui.Signal[uint64]
	sourceRev        *ui.Signal[uint64]
	requestSig       *ui.Signal[string]
	optionsSig       *ui.Signal[bool]
	failureOpenSig   *ui.Signal[bool]
	noteTargetSig    *ui.Signal[string]
	refineTargetSig  *ui.Signal[string]
	noteSig          *ui.Signal[string]
	noteErrorSig     *ui.Signal[string]
	previewSourceSig *ui.Signal[sourcePreviewState]
	focusRequestSig  *ui.Signal[uint64]
}

func (v *documentView) revision() *ui.Signal[uint64] {
	if v.rev == nil {
		v.rev = ui.NewSignal(uint64(0))
	}
	return v.rev
}

func (v *documentView) bump() {
	if v.rev != nil {
		v.rev.Set(v.rev.Peek() + 1)
	}
}

func (v *documentView) sourceRevision() *ui.Signal[uint64] {
	if v.sourceRev == nil {
		v.sourceRev = ui.NewSignal(uint64(0))
	}
	return v.sourceRev
}

func (v *documentView) bumpSource() {
	if v.sourceRev != nil {
		v.sourceRev.Set(v.sourceRev.Peek() + 1)
	}
}

func (v *documentView) readerRevision() *ui.Signal[uint64] {
	return v.reader().revision()
}

func (v *documentView) requestSignal() *ui.Signal[string] {
	if v.requestSig == nil {
		v.requestSig = ui.NewSignal(v.request)
	}
	return v.requestSig
}

func (v *documentView) setRequest(text string) {
	v.request = text
	if v.requestSig != nil {
		v.requestSig.Set(text)
	}
}

func (v *documentView) optionsSignal() *ui.Signal[bool] {
	if v.optionsSig == nil {
		v.optionsSig = ui.NewSignal(v.options)
	}
	return v.optionsSig
}

func (v *documentView) setOptions(open bool) {
	v.options = open
	if v.optionsSig != nil {
		v.optionsSig.Set(open)
	}
}

func (v *documentView) failureOpenSignal() *ui.Signal[bool] {
	if v.failureOpenSig == nil {
		v.failureOpenSig = ui.NewSignal(v.failureOpen)
	}
	return v.failureOpenSig
}

func (v *documentView) setFailureOpen(open bool) {
	v.failureOpen = open
	if v.failureOpenSig != nil {
		v.failureOpenSig.Set(open)
	}
}

func (v *documentView) noteTargetSignal() *ui.Signal[string] {
	if v.noteTargetSig == nil {
		v.noteTargetSig = ui.NewSignal(v.noteTarget)
	}
	return v.noteTargetSig
}

func (v *documentView) refineTargetSignal() *ui.Signal[string] {
	if v.refineTargetSig == nil {
		v.refineTargetSig = ui.NewSignal(v.refineTarget)
	}
	return v.refineTargetSig
}

func (v *documentView) setRefineTarget(target string) {
	v.refineTarget = target
	if v.refineTargetSig != nil {
		v.refineTargetSig.Set(target)
	}
}

func (v *documentView) setNoteTarget(target string) {
	v.noteTarget = target
	if v.noteTargetSig != nil {
		v.noteTargetSig.Set(target)
	}
}

func (v *documentView) noteSignal() *ui.Signal[string] {
	if v.noteSig == nil {
		v.noteSig = ui.NewSignal(v.note)
	}
	return v.noteSig
}

func (v *documentView) setNote(text string) {
	v.note = text
	if v.noteSig != nil {
		v.noteSig.Set(text)
	}
}

func (v *documentView) noteErrorSignal() *ui.Signal[string] {
	if v.noteErrorSig == nil {
		v.noteErrorSig = ui.NewSignal(v.noteError)
	}
	return v.noteErrorSig
}

func (v *documentView) setNoteError(text string) {
	v.noteError = text
	if v.noteErrorSig != nil {
		v.noteErrorSig.Set(text)
	}
}

func (v *documentView) focusRequestSignal() *ui.Signal[uint64] {
	if v.focusRequestSig == nil {
		v.focusRequestSig = ui.NewSignal(uint64(0))
	}
	return v.focusRequestSig
}

func (v *documentView) requestFocus() {
	v.focusRequest = true
	if v.focusRequestSig != nil {
		v.focusRequestSig.Set(v.focusRequestSig.Peek() + 1)
	}
}

type headingKey struct {
	name       string
	occurrence int
}

type panel struct {
	win             *nativeui.Window
	host            *workspace.Service
	watch, unwatch  func(context.Context, string) error
	views           map[string]*documentView
	closed          bool
	settings        workspace.Settings
	settingsMessage string
	settingsDetail  string

	save             func(workspace.SettingsPatch) (workspace.Settings, error)
	reloadSettings   func() workspace.Settings
	checkReadiness   func(string) (readiness.Readiness, bool)
	probe            func(string) (genui.ProbeResult, error)
	refresh          func(string) (genui.ModelCatalog, error)
	confirmSelection func(string, workspace.GenUIBackendPatch) (genui.ModelCatalog, workspace.Settings, error)
	signIn           func(string) error
	runOnUI          func(func())
	openSettings     func(string, bool)
	startGeneration  func(*documentView, []string)
	launchGeneration func(context.Context, string, genui.GenerateRequest, func(genui.GenerateProgress) error) <-chan error
	undoView         func(context.Context, string) error
	currentDocument  func() (*documentView, workspace.DocumentInfo, bool)
	isGenUIOpen      func(string) bool
	observeGenUI     func(string, genui.UIEvent)
	now              func() time.Time

	edits            map[string]*backendEdit
	backends         map[string]*backendStatus
	pending          pendingUpdates
	setupDismissed   bool
	setupStarted     bool
	setupProvider    string
	setupProviderSig *ui.Signal[string]
	setupChecks      backendOperations
	setupLoads       backendOperations
	rev              *ui.Signal[uint64]

	changedInitialized   bool
	changedDocument      workspace.DocumentInfo
	changedOpen          map[string]bool
	changedGenUIOpen     bool
	changedPluginEnabled bool
	changedPreferences   uint64
}

func Install(host *workspace.Service) func(*nativeui.Window) nativeui.Panels {
	return func(win *nativeui.Window) nativeui.Panels {
		p := &panel{win: win, host: host, views: make(map[string]*documentView), watch: host.WatchView, unwatch: host.UnwatchView}
		p.settings, _ = host.GetSettings()
		p.save = host.SetSettings
		p.reloadSettings = func() workspace.Settings {
			settings, _ := host.GetSettings()
			return settings
		}
		p.checkReadiness = host.CheckGenUIReadiness
		p.probe = host.ProbeGenUI
		p.refresh = host.RefreshGenUIModels
		p.confirmSelection = host.ConfirmGenUISelection
		p.signIn = host.OpenGenUILogin
		p.runOnUI = win.Native().Update
		p.openSettings = win.OpenSettings
		p.startGeneration = func(v *documentView, ids []string) {
			reason := v.lastReason
			if len(ids) == 0 {
				reason = ""
			} else if reason == "" {
				reason = genui.UpdateRefresh
			}
			p.generate(v, ids, reason)
		}
		p.launchGeneration = host.StartGeneration
		p.undoView = host.UndoView
		p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
			d := win.Active()
			if d.ID == "" {
				return nil, d, false
			}
			return p.viewFor(d), d, true
		}
		p.refreshLightReadiness()
		workspace.SettingsChanged.Listen(win.Native(), func(next workspace.Settings) {
			p.settings = next
			p.bump()
		})
		win.Native().OnFocus(p.probeOnFocus)
		genui.ViewChanged.Listen(win.Native(), p.updated)
		return nativeui.Panels{
			GenUI:              p.draw,
			PrepareGenUIReturn: p.prepareGenUIReturn,
			Settings:           []nativeui.SettingsPage{p.settingsPage()},
			PluginReadiness:    map[string]func() (readiness.Readiness, bool){"genui": p.pluginReadiness},
			Changed:            p.changed,
			Closed:             p.close,
		}
	}
}

func (p *panel) close() {
	p.closed = true
	for _, v := range p.views {
		if v.run.active() {
			v.run.cancelActive()
		}
	}
}

func (p *panel) genUIOpen(docID string) bool {
	if p.isGenUIOpen != nil {
		return p.isGenUIOpen(docID)
	}
	if p.win != nil {
		return p.win.GenUIOpen(docID)
	}
	return true
}

func (p *panel) observeUI(docID string, ev genui.UIEvent) {
	if docID == "" {
		return
	}
	if p.observeGenUI != nil {
		p.observeGenUI(docID, ev)
		return
	}
	if p.host != nil {
		p.host.ObserveGenUI(docID, ev)
	}
}

func (v *documentView) bindPanel(p *panel, docID string) {
	if p == nil || docID == "" {
		return
	}
	if p.win != nil {
		v.editor = p.win.EditorTokens()
	}
	v.observe = func(ev genui.UIEvent) {
		p.observeUI(docID, ev)
	}
	v.reading.OnAction = func() {
		verdict := "committed"
		if v.preview != nil {
			verdict = "preview"
		}
		p.observeUI(docID, genui.UIEvent{Event: "action", Verdict: verdict})
	}
}

func (v *documentView) closePanel() {
	v.panelClosed = true
	v.focusCancel, v.focusRequest, v.focusNoteTarget = false, false, ""
	v.setOptions(false)
	v.setFailureOpen(false)
	v.setNoteTarget("")
	v.setNote("")
	v.setNoteError("")
	v.clearPreviewSources()
	if v.preview != nil || v.committed != nil {
		v.rollbackPreview()
	}
	v.reading.resetToDefaults()
	v.clearRefine()
	v.bump()
}

func (p *panel) changed() {
	snapshot := p.win.Workspace()
	active := p.win.Active()
	pluginEnabled := p.win.PluginEnabled("genui")
	genUIOpen := p.genUIOpen(active.ID)
	preferences := p.win.PreferenceRevision()
	open := make(map[string]bool, len(snapshot.Documents))
	for _, d := range snapshot.Documents {
		open[d.ID] = true
	}
	openChanged := len(open) != len(p.changedOpen)
	if !openChanged {
		for id := range open {
			if !p.changedOpen[id] {
				openChanged = true
				break
			}
		}
	}
	rebuild := !p.changedInitialized || p.changedDocument != active || p.changedGenUIOpen != genUIOpen ||
		p.changedPluginEnabled != pluginEnabled || p.changedPreferences != preferences || openChanged
	p.changedInitialized = true
	p.changedDocument = active
	p.changedOpen = open
	p.changedGenUIOpen = genUIOpen
	p.changedPluginEnabled = pluginEnabled
	p.changedPreferences = preferences
	if !pluginEnabled {
		p.suspend()
		if rebuild {
			p.bump()
		}
		return
	}
	for id, v := range p.views {
		if !open[id] {
			if v.run.active() {
				v.run.cancelActive()
			}
			delete(p.views, id)
			continue
		}
		if id != active.ID || (active.ViewMode != "markdown" && !v.sourceReturn.armed) {
			v.sourceReturn = sourceReturnFocus{}
		}
		isOpen := p.genUIOpen(id)
		if !isOpen && !v.panelClosed {
			active := v.run.active() || v.awaitingCommit
			v.closePanel()
			if active {
				p.observeUI(id, genui.UIEvent{Event: "abandon", Verdict: "closed"})
			}
		} else if isOpen && v.panelClosed {
			v.panelClosed = false
			v.bump()
		}
	}
	if rebuild {
		p.bump()
	}
}

func (p *panel) suspend() {
	for id, v := range p.views {
		if v.run.active() {
			v.run.cancelActive()
		}
		if p.unwatch != nil {
			_ = p.unwatch(p.win.Context(), id)
		}
		delete(p.views, id)
	}
}

func (p *panel) viewFor(d workspace.DocumentInfo) *documentView {
	if !p.win.PluginEnabled("genui") {
		return nil
	}
	v := p.views[d.ID]
	if v != nil {
		return v
	}
	v = &documentView{panelClosed: !p.genUIOpen(d.ID)}
	v.bindPanel(p, d.ID)
	p.views[d.ID] = v
	if err := p.watch(p.win.Context(), d.ID); err != nil {
		v.loaded = true
		v.snapshot.Error = err.Error()
	}
	return v
}

func (p *panel) updated(ev genui.ViewEvent) {
	v := p.views[ev.ID]
	if v == nil {
		return
	}
	v.bindPanel(p, ev.ID)
	v.loaded = true
	v.snapshot = ev
	handingOff := !v.panelClosed && v.preview != nil
	wasActiveRun := v.run.active() || v.awaitingCommit
	v.preview = nil
	v.stream = nil
	v.committed = nil
	v.awaitingCommit = false
	if v.run.active() {
		v.committedInRun = true
	}
	if !ev.Exists {
		if !v.requestEdited {
			v.setRequest("")
		}
		v.clearRefine()
	}
	if ev.Exists && ev.Error == "" {
		s, err := Open(ev.Text)
		if err != nil {
			v.clearPreviewSources()
			v.reading.Load(nil)
			v.snapshot.Error = err.Error()
			v.clearRefine()
		} else {
			if v.panelClosed {
				v.clearPreviewSources()
				v.reading.session = nil
				v.reading.Load(s)
				if v.reading.scroll != nil {
					v.reading.scroll.ScrollTo(0, 0)
				}
				if wasActiveRun {
					p.observeUI(ev.ID, genui.UIEvent{Event: "commit", Verdict: "closed"})
				}
			} else if handingOff && s.Session != nil {
				v.sourceReturn = sourceReturnFocus{}
				hadEdits, retained, invalidated := v.reading.handoff(s)
				p.observeUI(ev.ID, genui.UIEvent{Event: "commit", Verdict: "ok"})
				if hadEdits {
					verdict := "retained"
					if invalidated && retained {
						verdict = "partial"
					} else if invalidated {
						verdict = "reset"
					}
					p.observeUI(ev.ID, genui.UIEvent{Event: "retained", Verdict: verdict})
				}
			} else {
				v.clearPreviewSources()
				if wasActiveRun && len(v.lastIDs) == 0 {
					v.reading.session = nil
					if v.reading.scroll != nil {
						v.reading.scroll.ScrollTo(0, 0)
					}
				}
				v.reading.Load(s)
				if wasActiveRun {
					p.observeUI(ev.ID, genui.UIEvent{Event: "commit", Verdict: "ok"})
				}
			}
			if v.refineRestore && v.refineRun {
				v.applyRefineRestore()
				if !v.run.active() {
					v.finishRefineRestore()
				}
			} else if !v.requestEdited {
				v.setRequest(s.Request)
			}
			v.dropMissingRefine()
		}
	} else {
		v.clearPreviewSources()
		v.reading.Load(nil)
		v.clearRefine()
	}
	if v.refineDetached && !v.run.active() {
		v.clearRefineRetry()
	}
	v.bump()
	if p.win == nil || p.win.Active().ID == ev.ID {
		p.bump()
	}
}

func (p *panel) prepareGenUIReturn() func() {
	d := p.win.Active()
	if v := p.views[d.ID]; v != nil && d.ViewMode == "markdown" && v.sourceReturn.key != "" && p.genUIOpen(d.ID) {
		v.sourceReturn.armed = true
		return func() {
			if active := p.win.Active(); active.ID != d.ID || active.ViewMode != "genui" {
				v.sourceReturn = sourceReturnFocus{}
			}
		}
	}
	return nil
}

func (p *panel) draw() {
	rev := p.revision()
	ui.Dynamic(func() {
		_ = rev.Get()
		d := p.win.Active()
		v := p.viewFor(d)
		if v == nil {
			return
		}
		if p.win.Source() == nil {
			portrait.Empty(portrait.EmptySpec{Title: "Loading document…"})
			return
		}
		raw := p.win.Source().Source()
		v.index(raw)
		busy := v.busy(d)
		p.drawReader(v, d, raw, busy)
	})
}

func (p *panel) drawReader(v *documentView, d workspace.DocumentInfo, raw string, busy bool) {
	v.bindPanel(p, d.ID)
	c := ui.Current()
	p.bindPending(c)
	pane := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).Ref(&v.pane)
	if d.ID != "" {
		pane.Key(d.ID)
	}
	pane.Children(func() {
		p.drawView(v, d, raw, busy)
		p.drawCommandDock(v, d, busy)
	})
	if d.ViewMode == "genui" && v.sourceReturn.armed {
		size := pane.Size()
		ui.Watch(func() bool { return size.Get().Width > 0 }, func(measured, _ bool) {
			if measured {
				c.Post(func() {
					if pane.Valid() && v.sourceReturn.armed {
						v.restoreSourceFocus(c, p.win.Active(), d.ID)
					}
				})
			}
		})
	}
}

func (v *documentView) restoreSourceFocus(c *ui.Context, active workspace.DocumentInfo, id string) {
	key := v.sourceReturn.key
	v.sourceReturn = sourceReturnFocus{}
	if active.ID != id || active.ViewMode != "genui" || !c.KeyboardInput() {
		return
	}
	target := sourcePreviewTargetForKey(v.previewTargets, key)
	if target != nil && target.anchor != nil && target.anchor.Valid() {
		target.anchor.Focus(ui.FocusOptions{PreventScroll: true, FocusVisible: true})
	}
}

func (p *panel) drawCommandDock(v *documentView, d workspace.DocumentInfo, busy bool) {
	c := ui.Current()
	pRev := p.revision()
	vRev := v.revision()
	ui.Row().Style(style.Position(style.Absolute), style.Left(portrait.Shell.PageInset), style.Right(portrait.Shell.PageInset), style.Bottom(portrait.Shell.PageInset), style.Justify(style.Center), style.MinWidth(0)).Children(func() {
		pill := ui.Row().Style(
			style.Width(style.Fill), style.MaxWidth(portrait.GenUI.CommandWidth), style.MinWidth(0),
			style.Gap(portrait.Form.Gap), style.Padding(portrait.Form.PopoverPad, portrait.Form.PadX),
			style.Radius(portrait.Radii.Pill), style.Align(style.End),
			portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.Materials.Pop }),
		)
		pill.Children(func() {
			ui.Dynamic(func() {
				_ = pRev.Get()
				_ = vRev.Get()
				tok := portrait.TokensOf(c)
				if busy || v.run.active() || v.awaitingCommit {
					p.drawBusyPill(tok, v, busy || v.awaitingCommit)
					return
				}
				if v.run.failed() {
					p.drawFailurePill(tok, v, d, pill)
				} else {
					p.drawComposePill(v, d)
					p.drawCommandOptions(v, d, pill, false)
				}
			})
		})
	})
}

func (p *panel) drawComposePill(v *documentView, d workspace.DocumentInfo) {
	c := ui.Current()
	reqSig := v.requestSignal()
	focusSig := v.focusRequestSignal()
	noteTargetSig := v.noteTargetSignal()
	canGenerate := func() bool {
		return d.Path != "" && (v.refineTarget == "" || strings.TrimSpace(reqSig.Get()) != "")
	}

	var inputSize ui.Reader[ui.Size]
	rowHeight := func() style.Length {
		w := float32(0)
		if inputSize != nil {
			w = inputSize.Get().Width
		}
		lines := generationRequestLines(reqSig.Get(), w)
		height := float32(lines) * portrait.Type.UI.Leading
		return style.Px(max(portrait.Sizes.Compact, height))
	}
	inputHeight := func() style.Length {
		w := float32(0)
		if inputSize != nil {
			w = inputSize.Get().Width
		}
		lines := generationRequestLines(reqSig.Get(), w)
		return style.Px(float32(lines) * portrait.Type.UI.Leading)
	}

	if v.refineTarget != "" {
		chip := portrait.ButtonWith(v.refineLabel, "Remove adjustment target", portrait.ButtonSpec{
			Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact,
		})
		chip.OnClick(func() {
			v.cancelRefine()
		})
	}

	row := ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Align(style.Center))
	row.Children(func() {
		placeholder := "Ask or reshape this view…"
		if v.refineTarget != "" {
			placeholder = "Describe the change…"
		}
		request := ui.TextAreaBase(reqSig).Placeholder(placeholder)
		inputSize = request.Size()
		request.Key("request").FocusRing(false).Label("Generation request").
			Style(
				portrait.Type.UI.Attr(), style.Grow(1), style.Basis(0), style.MinWidth(0),
				style.Height(inputHeight),
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
			).Ref(&v.requestInput)
		request.OnChange(func() {
			v.request = reqSig.Peek()
			v.requestEdited = true
		})
		request.OnKey(func(ev ui.KeyEvent) bool {
			if request.Composing() {
				return ev.Key == ui.KeyEscape
			}
			if ev.Key == ui.KeyEscape && ev.Mods == 0 && v.refineTarget != "" {
				v.cancelRefine()
				return true
			}
			return false
		})
		request.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
			if !request.Composing() && canGenerate() {
				v.focusCancel = true
				p.generateCompose(v)
			}
		})
		if v.focusRequest {
			request.AutoFocus()
			v.focusRequest = false
		}
		mounted := false
		ui.Watch(focusSig.Get, func(_, _ uint64) {
			if !mounted {
				mounted = true
				return
			}
			request.Focus()
			v.focusRequest = false
		})
	})
	row.Style(style.Height(rowHeight))

	activeID, _ := p.settings.GenUI.Active()
	if p.backendBlocked(activeID) {
		setup := portrait.ButtonWith("Set up GenUI…", "Set up GenUI…", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Compact})
		setup.OnClick(func() {
			p.openGenUISettings(c.KeyboardInput())
		})
		return
	}

	ui.Show(func() bool { return noteTargetSig.Get() != "" }, func() {
		generate := portrait.ButtonWith("Generate", "Generate", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, DisabledFunc: func() bool { return !canGenerate() }})
		portrait.Tooltip(generate, "Generate", "⌘↩")
		generate.OnClick(func() {
			if canGenerate() {
				v.focusCancel = true
				p.generateCompose(v)
			}
		})
	}, func() {
		generate := portrait.ButtonWith("Generate", "Generate", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Compact, DisabledFunc: func() bool { return !canGenerate() }})
		portrait.Tooltip(generate, "Generate", "⌘↩")
		generate.OnClick(func() {
			if canGenerate() {
				v.focusCancel = true
				p.generateCompose(v)
			}
		})
	})
}

func generationRequestLines(request string, width float32) int {
	lines := strings.Count(request, "\n") + 1
	if width > 0 {
		layout := ui.ShapeText(request, style.Of(style.Font(portrait.Type.UI.Family), style.FontSize(portrait.Type.UI.RenderedSize())), width)
		lines = max(lines, int(math.Round(float64(layout.Height/portrait.Type.UI.Leading))))
	}
	return min(3, max(1, lines))
}

func (p *panel) drawBusyPill(tok *portrait.Tokens, v *documentView, busy bool) {
	message := v.message
	if message == "" {
		message = "Generating…"
	}
	ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(portrait.Form.Gap), style.Align(style.Center)).Role(ui.RoleStatus).Label(message).Busy(true).Children(func() {
		portrait.Spinner(message).Style(style.NoShrink(true))
		portrait.Type.Small.Apply(ui.Text(message)).Style(style.TextColor(tok.Colors.Ink2), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
	})
	cancel := portrait.ButtonWith("Cancel", "Cancel generation", portrait.ButtonSpec{
		Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, Disabled: busy && !v.run.active(),
	})
	cancel.OnClick(func() {
		if v.run.active() {
			v.run.cancelActive()
		}
	})
	if v.focusCancel {
		cancel.AutoFocus()
		v.focusCancel = false
	}
}

func (p *panel) drawFailurePill(tok *portrait.Tokens, v *documentView, d workspace.DocumentInfo, pill ui.Element) {
	status := "Generation failed"
	if message := strings.TrimSpace(v.run.failure.Message); message != "" {
		status += " · " + message
	}
	ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(portrait.Form.Gap), style.Align(style.Center)).Role(ui.RoleStatus).Label(status).Children(func() {
		dot := ui.Box().Style(style.Width(tok.GenUI.StatusDot), style.Height(tok.GenUI.StatusDot), style.Radius(portrait.Radii.Pill), style.Background(tok.Tones.Danger.Solid)).AccessHidden(true)
		portrait.Tooltip(dot, status)
		portrait.Type.Small.Apply(ui.Text("Generation failed")).Style(style.TextColor(tok.Tones.Danger.Ink), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
	})
	if v.reader().surface != nil {
		p.drawFailureDetails(tok, v, &pill, true)
		p.drawFailureRecovery(v, d, false)
	}
	if v.refineTarget != "" {
		edit := portrait.ButtonWith("Edit", "Edit adjustment", portrait.ButtonSpec{
			Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact,
		})
		edit.OnClick(func() {
			v.run.finish()
			v.requestFocus()
			v.bump()
		})
		remove := portrait.ButtonWith("Remove target", "Remove adjustment target", portrait.ButtonSpec{
			Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact,
		})
		remove.OnClick(func() {
			v.run.finish()
			v.cancelRefine()
		})
	}
	p.drawCommandOptions(v, d, pill, false)
}

func (p *panel) drawFailureDetails(tok *portrait.Tokens, v *documentView, roomAnchor *ui.Element, above bool) {
	openSig := v.failureOpenSignal()
	details := portrait.ButtonWith("Details", "Generation failure details", portrait.ButtonSpec{
		Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, Ink: tok.Tones.Danger.Ink,
	}).Expanded(openSig.Get)
	details.OnClick(func() {
		next := !openSig.Peek()
		v.setFailureOpen(next)
		if next {
			v.setOptions(false)
		}
	})
	ui.Watch(openSig.Get, func(open, _ bool) {
		v.failureOpen = open
	})
	ui.Show(openSig.Get, func() {
		pane := v.paneBoundsPeek()
		width := min(portrait.Form.PopoverWide, max(0, pane.W-2*portrait.Shell.PageInset))
		maxHeightFn := func(pane ui.Rect) float32 {
			if above && roomAnchor != nil {
				_, h := upwardPopoverRoom(pane, *roomAnchor)
				return h
			}
			if bounds := details.Bounds(); bounds.H > 0 {
				return max(0, pane.Y+pane.H-(bounds.Y+bounds.H)-portrait.Shell.PageInset-portrait.Form.PopoverPad)
			}
			return max(0, pane.H-2*portrait.Shell.PageInset)
		}
		maxHeight := maxHeightFn(pane)
		portrait.PopoverWithSpec(details, openSig, portrait.PopoverSpec{
			Width: width, MaxHeight: maxHeight, Title: "Generation failure details", Opaque: true, Placement: popoverPlacement(above),
			OnPanel: func(panel ui.Element) {
				constrainPopoverInPane(panel, details, v, portrait.Form.PopoverWide, maxHeightFn)
			},
		}, func() {
			p.drawGenerationStatus(tok, v)
		})
	})
}

func (p *panel) drawFailureRecovery(v *documentView, d workspace.DocumentInfo, busy bool) {
	c := ui.Current()
	label, action := p.failureRecovery(v, d, busy, false)
	if action == nil {
		return
	}
	portrait.ButtonWith(label, label, portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Compact}).OnClick(func() {
		if _, run := p.failureRecovery(v, d, busy, c.KeyboardInput()); run != nil {
			run()
		}
	})
}

func (p *panel) failureRecovery(v *documentView, d workspace.DocumentInfo, busy, keyboard bool) (string, func()) {
	if !v.run.failed() {
		return "", nil
	}
	switch v.run.failure.Kind {
	case genui.FailAgentNotFound:
		return "Configure agent", func() { p.openGenUISettings(keyboard) }
	case genui.FailModelInvalid:
		return "Choose model", func() { p.openGenUISettings(keyboard) }
	case genui.FailAuthRequired:
		return "Sign in in Terminal", func() {
			id := v.run.backend
			if id == "" {
				id, _ = p.settings.GenUI.Active()
			}
			p.signInInTerminal(id)
		}
	default:
		if busy || d.Path == "" {
			return "", nil
		}
		return "Retry", func() { p.retryGeneration(v) }
	}
}

func (p *panel) openGenUISettings(keyboard bool) {
	p.setupDismissed = false
	p.bump()
	if p.openSettings != nil {
		p.openSettings("genui", keyboard)
		return
	}
	p.win.OpenSettings("genui", keyboard)
}

func (p *panel) retryGeneration(v *documentView) {
	if p.startGeneration != nil {
		p.startGeneration(v, v.lastIDs)
		return
	}
	p.generate(v, v.lastIDs, v.lastReason)
}

func (p *panel) drawCommandOptions(v *documentView, d workspace.DocumentInfo, pill ui.Element, busy bool) {
	openSig := v.optionsSignal()
	options := portrait.ButtonWith("", "GenUI options", portrait.ButtonSpec{
		Look: portrait.Quiet, Size: portrait.Sizes.Compact, Leading: portrait.IconDotsThree,
	}).Expanded(openSig.Get)
	options.OnClick(func() {
		next := !openSig.Peek()
		v.setOptions(next)
		if next {
			v.setFailureOpen(false)
		}
	})
	ui.Watch(openSig.Get, func(open, _ bool) {
		v.options = open
	})
	ui.Show(openSig.Get, func() {
		pane := v.paneBoundsPeek()
		maxHeightFn := func(pane ui.Rect) float32 {
			_, h := upwardPopoverRoom(pane, pill)
			return h
		}
		maxHeight := maxHeightFn(pane)
		width := min(portrait.GenUI.CommandMenuWidth, max(0, pane.W-2*portrait.Shell.PageInset))
		placement := ui.Placement{
			Side:       ui.SideTop,
			Align:      style.End,
			Offset:     portrait.Form.Gap,
			EdgeMargin: portrait.Shell.PageInset,
		}
		portrait.PopoverWithSpec(pill, openSig, portrait.PopoverSpec{
			Width: width, MaxHeight: maxHeight, Placement: placement,
			OnPanel: func(panel ui.Element) {
				portrait.ApplyGlass(panel, func(tok *portrait.Tokens) portrait.Glass { return tok.Materials.GlassOverlay })
				panel.Style(style.Radius(portrait.Radii.L))
				constrainPopoverInPane(panel, pill, v, portrait.GenUI.CommandMenuWidth, maxHeightFn)
			},
		}, func() {
			p.drawOptions(v, d, busy)
		})
	})
}

func (v *documentView) paneBoundsPeek() ui.Rect {
	c := ui.Current()
	if v.pane.Valid() {
		if bounds := v.pane.Bounds(); bounds.W > 0 && bounds.H > 0 {
			return bounds
		}
	}
	sz := c.Size().Peek()
	return ui.Rect{W: sz.Width, H: sz.Height}
}

func (v *documentView) paneBounds(c *ui.Context) ui.Rect {
	if v.pane.Valid() {
		_ = v.pane.Size().Get()
		if bounds := v.pane.Bounds(); bounds.W > 0 && bounds.H > 0 {
			return bounds
		}
	}
	sz := c.Size().Get()
	return ui.Rect{W: sz.Width, H: sz.Height}
}

func upwardPopoverRoom(pane ui.Rect, anchor ui.Element) (width, maxHeight float32) {
	available := max(0, pane.W-2*portrait.Shell.PageInset)
	if bounds := anchor.Bounds(); bounds.W > 0 {
		available = min(available, bounds.W)
	}
	width = min(portrait.Form.PopoverWide, available)
	if bounds := anchor.Bounds(); bounds.H > 0 {
		maxHeight = max(0, bounds.Y-pane.Y-portrait.Shell.PageInset-portrait.Form.PopoverPad)
	}
	return width, maxHeight
}

func popoverPlacement(above bool) ui.Placement {
	side := ui.SideBottom
	if above {
		side = ui.SideTop
	}
	return ui.Placement{
		Side:       side,
		Align:      style.End,
		Offset:     portrait.Form.PopoverPad,
		EdgeMargin: portrait.Shell.PageInset,
	}
}

func constrainPopoverInPane(panel, anchor ui.Element, v *documentView, maxWidth float32, maxHeightFn func(ui.Rect) float32) {
	c := ui.Current()
	panel.Style(style.Dynamic(func() style.Attr {
		pane := v.paneBounds(c)
		if anchor.Valid() {
			_ = anchor.Size().Get()
		}
		winW := c.Size().Get().Width
		w := min(maxWidth, max(0, pane.W-2*portrait.Shell.PageInset))
		attrs := []style.Attr{style.Width(w)}
		if maxHeightFn != nil {
			if maxH := maxHeightFn(pane); maxH > 0 {
				attrs = append(attrs, style.MaxHeight(maxH))
			}
		}
		bounds := anchor.Bounds()
		if bounds.W > 0 {
			placedX := max(min(bounds.X+bounds.W-w, winW-portrait.Shell.PageInset-w), portrait.Shell.PageInset)
			minX := pane.X + portrait.Shell.PageInset
			maxX := max(minX, pane.X+pane.W-portrait.Shell.PageInset-w)
			wantX := max(minX, min(placedX, maxX))
			if offset := wantX - placedX; offset != 0 {
				attrs = append(attrs, style.X(offset))
			}
		}
		return style.Of(attrs...)
	}))
}

func notePopoverRoom(pane ui.Rect, anchor ui.Element) (above bool, maxHeight float32) {
	bounds := anchor.Bounds()
	if bounds.H <= 0 {
		return false, max(0, pane.H-2*portrait.Shell.PageInset)
	}
	roomAbove := max(0, bounds.Y-pane.Y-portrait.Shell.PageInset-portrait.Form.PopoverPad)
	roomBelow := max(0, pane.Y+pane.H-(bounds.Y+bounds.H)-portrait.Shell.PageInset-portrait.Form.PopoverPad)
	if roomAbove >= 180 || roomAbove >= roomBelow {
		return true, roomAbove
	}
	return false, roomBelow
}

func (p *panel) backendSummary() string {
	id, backend := p.settings.GenUI.Active()
	if !p.backendSetUp(id) {
		return "Not set up · —"
	}
	name := id
	if b, ok := genui.BackendByID(id); ok {
		name = b.Name
	}
	model := backend.UsableModel()
	if model == "" {
		model = "Agent default"
	}
	return name + " · " + model
}

func (p *panel) drawGenerationStatus(tok *portrait.Tokens, v *documentView) {
	if !v.run.failed() {
		return
	}
	portrait.Alert(tok.Tones.Danger, "Generation failed", strings.TrimSpace(v.run.failure.Message+" "+v.run.failure.Hint))
	if v.run.failure.Detail != "" {
		portrait.OutputBlock("Generation details", v.run.failure.Detail)
	}
}

func (p *panel) drawView(v *documentView, d workspace.DocumentInfo, raw string, busy bool) {
	c := ui.Current()
	pRev := p.revision()
	vRev := v.revision()
	v.openSource = func(section workspace.Section) {
		if p.win == nil {
			return
		}
		key, keyboard := v.previewSource.key, c.KeyboardInput()
		v.sourceReturn = sourceReturnFocus{}
		p.win.RevealMarkdown(section.Start)
		if active := p.win.Active(); active.ID == d.ID && active.ViewMode == "markdown" && p.genUIOpen(d.ID) && keyboard {
			v.sourceReturn = sourceReturnFocus{key: key}
		}
		if source := p.win.Source(); source != nil {
			_ = source.SelectUTF16(section.Start, section.End)
		}
	}
	loadVisible := v.loadWait.Track(func() bool {
		_ = vRev.Get()
		return !v.loaded
	})
	type viewState struct {
		kind    int
		reader  *Reading
		errText string
		blocked bool
		failKey string
	}
	readRev := v.reading.revision()
	mode := ui.NewMemo(func() viewState {
		_ = pRev.Get()
		_ = vRev.Get()
		_ = readRev.Get()
		if loadVisible.Get() {
			return viewState{kind: 1}
		}
		if !v.loaded {
			return viewState{kind: 2}
		}
		if v.snapshot.Error != "" {
			return viewState{kind: 3, errText: v.snapshot.Error}
		}
		reader := v.reader()
		if reader.surface == nil {
			if v.run.active() || v.awaitingCommit {
				return viewState{kind: 4}
			}
			if v.run.failed() {
				f := v.run.failure
				return viewState{kind: 5, failKey: fmt.Sprintf("%s|%s|%s|%s", f.Kind, f.Message, f.Hint, f.Detail)}
			}
			active, _ := p.settings.GenUI.Active()
			return viewState{kind: 6, blocked: p.backendBlocked(active)}
		}
		return viewState{kind: 7, reader: reader}
	})
	ui.Dynamic(func() {
		st := mode.Get()
		tok := portrait.TokensOf(c)
		switch st.kind {
		case 1:
			loading("Loading the GenUI view", "Reading the view file for this document.")
		case 2:
			return
		case 3:
			portrait.Alert(tok.Tones.Danger, "GenUI view", st.errText)
		case 4:
			loading("Generating view…", "Your agent is laying out this document.")
		case 5:
			ui.Column().Style(style.Width(style.Fill), style.Gap(portrait.Form.Gap)).Children(func() {
				p.drawGenerationStatus(tok, v)
				ui.Row().Style(style.Width(style.Fill), style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
					p.drawFailureRecovery(v, d, busy)
					p.drawFailureDetails(tok, v, nil, false)
				})
			})
		case 6:
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				spec := portrait.EmptySpec{
					Icon:        portrait.IconSparkle,
					Title:       "No view yet",
					Description: "Generate a reading view from this document. The Markdown stays the source.",
				}
				if !st.blocked {
					spec.Action = func() ui.Element {
						b := portrait.SecondaryButton("Write a request", "Write a request").Style(style.Margin(6, 0, 0, 0))
						b.OnClick(func() {
							v.requestFocus()
						})
						return b
					}
				}
				portrait.Empty(spec).Style(style.MaxWidth(portrait.Shell.SidebarWidth + portrait.Shell.Documents/4))
			})
		case 7:
			reader := st.reader
			reader.CanSelect = func(n Node) bool { return len(v.matches(n)) > 0 }
			if v.imagesFor != d.Path || reader.LoadImage == nil {
				directory := ""
				if d.Path != "" {
					directory = filepath.Dir(d.Path)
				}
				v.imagesFor, reader.LoadImage = d.Path, DocumentImages(raw, directory)
				reader.images.Clear()
			}
			reader.SelectItem = func(n Node, text string) {
				ss := v.matches(n)
				if len(ss) == 0 {
					return
				}
				loc := v.locateNode(n, text)
				start, end := loc.jump(-1)
				highlightCard(reader, n)
				v.sourceReturn = sourceReturnFocus{}
				p.win.Reveal(start)
				_ = p.win.Source().SelectUTF16(start, end)
			}
			reader.Sources = func(n Node) { p.drawSources(v, d, n, busy) }
			v.drawReading()
		}
	})
}

func (v *documentView) index(raw string) {
	if v.sections != nil && raw == v.sourceText {
		return
	}
	v.sourceText = raw
	v.excerpts = nil
	v.sections = map[headingKey]workspace.Section{}
	for _, s := range workspace.ExtractSections(raw) {
		v.sections[headingKey{workspace.NormalizeHeadingText(s.Heading), s.Occurrence}] = s
	}
	v.notes = workspace.ExtractNotes(raw)
	v.imagesFor = ""
	v.bumpSource()
}

func (v *documentView) reader() *Reading {
	if v.preview != nil && v.preview.surface != nil {
		return v.preview
	}
	return &v.reading
}

func (v *documentView) rollbackPreview() {
	if v.preview != nil || v.committed != nil {
		v.clearPreviewSources()
		v.reading.restoreCommitted(v.committed)
	}
	v.preview = nil
	v.committed = nil
	v.stream = nil
}

func (v *documentView) clearPreviewSources() {
	v.setPreviewSource(sourcePreviewState{})
	v.sourceReturn = sourceReturnFocus{}
	v.previewAnchors = nil
	v.previewTargets = nil
}

func (v *documentView) progressed(step genui.GenerateProgress) {
	v.message = step.Text
	if step.Preview == nil || len(v.lastIDs) != 0 || v.panelClosed {
		v.bump()
		return
	}
	if v.stream == nil {
		stream, err := newStatementStream()
		if err != nil {
			v.bump()
			return
		}
		v.stream = stream
	}
	surface, appendOnly := v.stream.Push(*step.Preview)
	if surface.tree == nil {
		if v.preview != nil {
			v.clearPreviewSources()
			v.reading.restoreCommitted(v.committed)
			v.preview = nil
		}
		v.bump()
		return
	}
	if v.committed == nil {
		v.committed = v.reading.snapshotCommitted()
	}
	if v.preview == nil || !appendOnly {
		v.clearPreviewSources()
		v.reading.loadPreview(surface)
		v.preview = &v.reading
	} else {
		v.reading.advancePreview(surface)
	}
	if !v.answerRecorded {
		v.answerRecorded = true
		if v.observe != nil {
			v.observe(genui.UIEvent{Event: "answer", Verdict: "preview"})
		}
	}
	v.bump()
}

func statementSource(surface *Surface, sections map[headingKey]workspace.Section, id string) (Reference, workspace.Section, bool) {
	ref := surface.Sources[id]
	s, ok := sections[headingKey{workspace.NormalizeHeadingText(ref.Heading), max(1, ref.Occurrence)}]
	return ref, s, ok
}

func (v *documentView) source(id string) (Reference, workspace.Section, bool) {
	return statementSource(v.reader().surface, v.sections, id)
}

func (v *documentView) storedSource(id string) (Reference, workspace.Section, bool) {
	return statementSource(v.reading.surface, v.sections, id)
}

func (v *documentView) matches(n Node) []workspace.Section {
	var matches []workspace.Section
	for _, id := range n.Sources {
		if _, s, ok := v.source(id); ok {
			matches = append(matches, s)
		}
	}
	return matches
}

func (v *documentView) changedIDs() []string {
	var ids []string
	if v.reading.surface != nil {
		seen := map[string]bool{}
		add := func(id string, sources []string) {
			if id == "" || seen[id] {
				return
			}
			for _, source := range sources {
				r, s, ok := v.storedSource(source)
				if !ok || (r.Hash != "" && !s.UnchangedSince(r.Hash)) {
					ids = append(ids, id)
					seen[id] = true
					break
				}
			}
		}
		for runtimeID, n := range v.reading.surface.Nodes {
			id := n.ComponentID
			if id == "" {
				id = n.ID
			}
			if id == "" {
				id = runtimeID
			}
			add(id, n.Sources)
		}
		for _, use := range v.reading.surface.sourceUses {
			add(use.Statement, use.Strings)
		}
	}
	sort.Strings(ids)
	return ids
}

func (p *panel) drawOptions(v *documentView, d workspace.DocumentInfo, busy bool) {
	c := ui.Current()
	pRev := p.revision()
	vRev := v.revision()
	srcRev := v.sourceRevision()
	inset := portrait.Form.PadX - 2
	ui.Column().Style(style.Width(style.Fill), style.Padding(portrait.GenUI.MenuPad), style.Gap(portrait.Form.PopoverGap)).Children(func() {
		ui.Dynamic(func() {
			_ = pRev.Get()
			_ = vRev.Get()
			_ = srcRev.Get()
			ui.Row().Style(style.Width(style.Fill), style.Padding(portrait.GenUI.MenuPad, inset), style.Align(style.Center)).Children(func() {
				portrait.Type.Meta.Apply(ui.Text(p.backendSummary())).Style(
					portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
					style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"),
				)
			})
			ui.Box().Style(
				style.Width(style.Fill), style.Height(portrait.Hairline), style.Margin(portrait.Form.PopoverGap, inset),
				portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Line }),
			).AccessHidden(true)
			activeID, _ := p.settings.GenUI.Active()
			canGenerate := !busy && !v.awaitingCommit && d.Path != "" && !p.backendBlocked(activeID)
			if ids := v.changedIDs(); len(ids) > 0 {
				label := fmt.Sprintf("Regenerate changed (%d)", len(ids))
				optionMenuRow(label, label, portrait.IconSparkle, !canGenerate).OnClick(func() {
					v.setOptions(false)
					p.generate(v, ids, genui.UpdateRefresh)
				})
			}
			if v.snapshot.CanUndo {
				optionMenuRow("Restore previous view", "Restore previous view", portrait.IconClockCounterClockwise, busy || v.awaitingCommit).OnClick(func() {
					if busy || v.awaitingCommit {
						return
					}
					v.setOptions(false)
					err := p.restorePreviousView(d.ID)
					v.message = message(err)
					if err != nil {
						v.bump()
						return
					}
					v.awaitingCommit = false
					v.committedInRun = false
					v.rollbackPreview()
					if v.refineTarget != "" || v.refineRestore {
						v.restoreRefineDraft()
					}
					v.bump()
				})
			}
			ui.Box().Style(
				style.Width(style.Fill), style.Height(portrait.Hairline), style.Margin(portrait.Form.PopoverGap, inset),
				portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Line }),
			).AccessHidden(true)
			optionMenuRow("Export HTML…", "Export HTML", portrait.IconExport, false).OnClick(func() {
				v.setOptions(false)
				p.exportHTML(v, d, c.KeyboardInput())
			})
			optionMenuRow("Export PDF…", "Export PDF", portrait.IconExport, false).OnClick(func() {
				v.setOptions(false)
				p.exportPDF(v, d, c.KeyboardInput())
			})
			includeNotesSig := ui.NewSignal(p.win.IncludeReaderNotes())
			ui.Row().Style(style.Width(style.Fill), style.Padding(0, inset), style.MinHeight(portrait.GenUI.MenuRow), style.Align(style.Center)).Children(func() {
				cb := portrait.CompactCheckbox(includeNotesSig, "Include reader notes")
				cb.OnChange(func() {
					value := "off"
					if includeNotesSig.Peek() {
						value = "on"
					}
					p.win.SetPreference(nativeui.ReaderNotesPreference, value)
				})
			})
			optionMenuRow("Configure…", "Configure GenUI", portrait.IconSlidersHorizontal, false).OnClick(func() {
				v.setOptions(false)
				p.openGenUISettings(c.KeyboardInput())
			})
		})
	})
}

func optionMenuRow(title, label string, icon portrait.Icon, disabled bool) ui.Element {
	inset := portrait.Form.PadX - 2
	row := ui.ButtonBase().Key(label).Label(label).Style(
		style.Width(style.Fill), style.Height(portrait.GenUI.MenuRow),
		style.Padding(0, inset), style.Gap(portrait.Form.Gap),
		style.Radius(portrait.Form.MenuRadius), style.Align(style.Center), style.Justify(style.Start),
		portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
			if disabled {
				return style.Attr{}
			}
			return style.Hover(tok.Materials.GlassCapsule.Attr())
		}),
	).Disabled(disabled)
	row.Children(func() {
		portrait.Glyph(icon, portrait.IconSizes.M, style.Palette.Text).Style(
			style.NoShrink(true),
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color {
				if disabled {
					return tok.Colors.Ink3
				}
				return tok.Colors.Ink2
			}),
		)
		portrait.Type.UI.Apply(ui.Text(title)).Style(
			portrait.ColorStyle(func(tok *portrait.Tokens) style.Color {
				if disabled {
					return tok.Colors.Ink3
				}
				return tok.Colors.Ink
			}),
			style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"),
		)
	})
	return row
}

func drawSourceStatus(v *documentView, n Node, srcRev *ui.Signal[uint64], owner ui.Element) {
	_ = srcRev.Get()
	status, missing := "", false
	for _, id := range n.Sources {
		ref, sec, ok := v.source(id)
		if !ok {
			status, missing = "Source missing", true
		} else if ref.Hash != "" && !sec.UnchangedSince(ref.Hash) && status == "" {
			status = "Source changed"
		}
	}
	if status == "" {
		return
	}
	isMissing := missing
	dot := ui.Box().Style(
		style.Width(portrait.GenUI.StatusDot), style.Height(portrait.GenUI.StatusDot),
		style.Radius(portrait.Radii.Pill), style.NoShrink(true),
		portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color {
			if isMissing {
				return tok.Tones.Danger.Solid
			}
			return tok.Tones.Warning.Solid
		}),
	).Role(ui.RoleStatus).Label(status)
	if !n.Framed && n.Gutter {
		dot.Style(style.Position(style.Absolute), style.Top(6), style.Left(-12), style.ZIndex(1))
	}
	portrait.Tooltip(dot, status)
}

func (p *panel) drawSources(v *documentView, d workspace.DocumentInfo, n Node, busy bool) {
	srcRev := v.sourceRevision()
	noteTargetSig := v.noteTargetSignal()
	previewSig := v.previewSourceSignal()

	owner := v.reader().owners.owner()
	ownerHovered := ui.NewSignal(false)
	cornerHovered := ui.NewSignal(false)
	refineTargetSig := v.refineTargetSignal()
	selected := func() bool {
		if noteTargetSig.Get() == n.ID {
			return true
		}
		id := n.ComponentID
		if id == "" {
			id = n.ID
		}
		target := refineTargetSig.Get()
		return target != "" && (target == id || target == n.ID)
	}
	if owner.Valid() {
		owner.OnHover(ownerHovered.Set)
		owner.Style(portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
			if selected() {
				if n.Framed {
					shadows := append(tok.GenUI.Card.Shadows.BoxShadows(), style.BoxShadow{X: tok.GenUI.SelectionBorder, Color: tok.Colors.Accent, Inset: true})
					return style.Shadow(shadows[0], shadows[1:]...)
				}
				return style.Shadow(style.BoxShadow{X: tok.GenUI.SelectionBorder, Color: tok.Colors.Accent, Inset: true})
			}
			if !n.Framed && !n.Gutter && (ownerHovered.Get() || cornerHovered.Get() || owner.FocusWithin()) {
				return style.Background(tok.Colors.Ink.Alpha(0.04))
			}
			return style.Attr{}
		}))
		if !n.Framed {
			owner.Style(style.Dynamic(func() style.Attr {
				if selected() {
					return style.Padding(0, 0, 0, portrait.Form.PadX)
				}
				return style.Attr{}
			}))
		}
	}

	ui.Dynamic(func() {
		_ = srcRev.Get()
		ss := v.matches(n)
		var notes []string
		for _, note := range v.notes {
			if slices.ContainsFunc(ss, func(s workspace.Section) bool { return note.Start >= s.Start && note.End <= s.End }) {
				notes = append(notes, note.Text)
			}
		}
		if len(notes) > 0 {
			ui.Column().Style(style.Gap(portrait.Form.Gap), style.Margin(portrait.Form.HelpGap/2, 0, 0, 0)).Role(ui.RoleList).Label("Notes").Children(func() {
				for i, note := range notes {
					ui.Row().Key(i).Style(style.Align(style.Stretch)).Children(func() {
						ui.Column().Style(
							style.Width(portrait.GenUI.NoteRule), style.NoShrink(true),
							portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Tones.Warning.Border }),
						).AccessHidden(true)
						portrait.Type.Meta.Apply(ui.Text(note)).Style(
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
							style.Padding(0, 0, 0, portrait.Form.PadX),
						).Selectable()
					})
				}
			})
		}
	})

	var corner ui.Element
	var addNote ui.Element

	buildCorner := func() {
		corner = ui.Row().Key("source-corner-"+n.ID).Style(style.Gap(portrait.Form.PopoverGap), style.Align(style.Center))
		corner.OnHover(cornerHovered.Set)
		foldOpen := ui.NewSignal(false)
		c := ui.Current()
		reveal := func() bool {
			ps := previewSig.Get()
			return !owner.Valid() || ownerHovered.Get() || owner.FocusWithin() || cornerHovered.Get() || corner.FocusWithin() ||
				noteTargetSig.Get() == n.ID || (ps.open && ps.cardID == n.ID) || foldOpen.Get()
		}
		shown := func() bool {
			return reveal() || !c.Preferences().Hover()
		}
		corner.Style(style.Dynamic(func() style.Attr {
			if shown() {
				return style.ZIndex(2)
			}
			return style.ZIndex(0)
		}))
		var ownerSize ui.Reader[ui.Size]
		if owner.Valid() {
			ownerSize = owner.Size()
			if !n.Framed {
				corner.Style(
					style.AlignSelf(style.End), style.Height(portrait.Sizes.Compact),
					style.Dynamic(func() style.Attr {
						if w := ownerSize.Get().Width; w > 0 {
							return style.MaxWidth(max(0, w))
						}
						return style.Attr{}
					}),
				)
			} else {
				corner.Style(
					style.Position(style.Absolute), style.Top(-14), style.Right(innerGap),
					style.Dynamic(func() style.Attr {
						if w := ownerSize.Get().Width; w > 0 {
							return style.MaxWidth(max(0, w-innerGap))
						}
						return style.Attr{}
					}),
				)
			}
		} else {
			corner.Style(style.AlignSelf(style.End))
		}

		corner.Children(func() {
			if !n.Framed && !n.Gutter {
				ui.Dynamic(func() {
					drawSourceStatus(v, n, srcRev, owner)
				})
			}
			pad := portrait.Form.PopoverGap
			if !n.Framed {
				pad = 0
			}
			actions := ui.Row().Style(
				style.Gap(portrait.Form.PopoverGap), style.Align(style.Center), style.MinWidth(0),
				style.Padding(pad, portrait.Form.PopoverGap), style.Radius(portrait.Radii.Pill),
				portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.Materials.Pop }),
				style.Dynamic(func() style.Attr {
					if ownerSize != nil {
						if w := ownerSize.Get().Width; w > 0 {
							inset := float32(0)
							if n.Framed {
								inset = innerGap
							}
							return style.MaxWidth(max(0, w-inset))
						}
					}
					return style.Attr{}
				}),
			)
			portrait.RevealFor(actions, reveal)

			actions.Children(func() {
				ui.Dynamic(func() {
					_ = srcRev.Get()
					ss := v.matches(n)
					labels := make([]string, len(n.Sources))
					for i, id := range n.Sources {
						ref, _, _ := v.source(id)
						label := ref.Heading
						if label == "" {
							label = id
						}
						if ref.Occurrence > 1 {
							label = fmt.Sprintf("%s (%d)", label, ref.Occurrence)
						}
						labels[i] = label
					}
					fold := false
					if !n.Framed && len(n.Sources) > 1 && ownerSize != nil {
						if w := ownerSize.Get().Width; w > 0 && sourceActionsNeed(labels, v.cardSourceChanged(n)) > w {
							fold = true
						}
					}
					if fold {
						drawFoldedSources(v, n, labels, foldOpen)
					} else {
						for i, id := range n.Sources {
							drawSourcePill(v, n, i, id, labels[i])
						}
					}
					addNote = sourceButton("Add note", d.ReadOnly || len(ss) == 0).Style(style.NoShrink(true))
					addNote.OnClick(func() {
						v.setNote("")
						v.setNoteError("")
						v.setNoteTarget(n.ID)
					})
					if v.focusNoteTarget == n.ID {
						addNote.AutoFocus()
						v.focusNoteTarget = ""
					}
					if v.cardSourceChanged(n) {
						refresh := portrait.ButtonWith("Refresh", "Refresh card", portrait.ButtonSpec{
							Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact,
							DisabledFunc: func() bool {
								_ = v.revision().Get()
								return busy || v.busy(d) || d.Path == "" || n.ComponentID == "" && v.reader().surface.Session != nil
							},
						}).Style(portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }), style.NoShrink(true))
						refresh.OnClick(func() {
							id := n.ComponentID
							if id == "" {
								id = n.ID
							}
							if id == "" {
								return
							}
							p.generate(v, []string{id}, genui.UpdateRefresh)
						})
					}
					update := portrait.ButtonWith("Adjust…", "Adjust…", portrait.ButtonSpec{
						Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact,
						DisabledFunc: func() bool {
							_ = v.revision().Get()
							return busy || v.busy(d) || d.Path == "" || n.ComponentID == "" && v.reader().surface.Session != nil
						},
					}).Style(portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }), style.NoShrink(true))
					update.OnClick(func() {
						v.selectRefine(n)
					})
				})
			})
			ui.Dynamic(func() {
				if !n.Framed {
					return
				}
				drawSourceStatus(v, n, srcRev, owner)
			})
		})
	}

	if owner.Valid() && !n.Framed && n.Gutter {
		ui.Show(func() bool {
			return !selected() && (ownerHovered.Get() || cornerHovered.Get() || owner.FocusWithin())
		}, func() {
			ui.Box().Style(
				style.Position(style.Absolute), style.Left(-8), style.Top(0), style.Bottom(0),
				style.Width(portrait.GenUI.SelectionBorder),
				portrait.BackgroundStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
			).AccessHidden(true).IgnoreInput(true)
		})
	}

	buildCorner()
	if !n.Framed && n.Gutter {
		ui.Dynamic(func() {
			drawSourceStatus(v, n, srcRev, owner)
		})
	}

	ui.Show(func() bool { return noteTargetSig.Get() == n.ID }, func() {
		noteSig := v.noteSignal()
		noteErrSig := v.noteErrorSignal()
		openSig := ui.NewSignal(true)
		closedManually := false
		closeNote := func(restoreFocus bool) {
			closedManually = true
			openSig.Set(false)
			v.setNoteTarget("")
			v.setNote("")
			v.setNoteError("")
			if restoreFocus && addNote.Valid() {
				addNote.Focus()
				v.focusNoteTarget = n.ID
			}
		}
		var noteEl *ui.TextAreaElement
		ui.Watch(openSig.Get, func(open, prev bool) {
			if prev && !open && !closedManually {
				if noteEl != nil && noteEl.Composing() {
					openSig.Set(true)
					return
				}
				v.setNoteTarget("")
				v.setNote("")
				v.setNoteError("")
			}
		})
		pane := v.paneBoundsPeek()
		width := min(portrait.Form.PopoverWide, max(0, pane.W-2*portrait.Shell.PageInset))
		above, maxHeight := notePopoverRoom(pane, addNote)
		portrait.PopoverWithSpec(addNote, openSig, portrait.PopoverSpec{
			Width: width, MaxHeight: maxHeight, Opaque: true, Placement: popoverPlacement(above),
			OnPanel: func(panel ui.Element) {
				constrainPopoverInPane(panel, addNote, v, portrait.Form.PopoverWide, func(pane ui.Rect) float32 {
					_, h := notePopoverRoom(pane, addNote)
					return h
				})
			},
		}, func() {
			portrait.RaisedCard().Style(style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(portrait.Form.Gap), style.Padding(portrait.Form.PadX)).Children(func() {
					portrait.Type.Meta.Apply(ui.Text("Reader note")).Style(
						style.FontWeight(500),
						portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
					).AccessHidden(true).IgnoreInput(true)
					saveNote := func() {
						ss := v.matches(n)
						text := noteSig.Peek()
						if len(ss) == 0 || d.ReadOnly || strings.TrimSpace(text) == "" {
							return
						}
						errText := message(p.addNote(ss[0], text))
						v.setNoteError(errText)
						v.message = errText
						if errText == "" {
							closeNote(true)
						}
					}
					note := portrait.TextArea(noteSig, portrait.AreaSpec{Label: "Reader note", Placeholder: "Reader note", Rows: 3, Bare: true})
					noteEl = note
					note.AutoFocus()
					note.OnChange(func() {
						v.note = noteSig.Peek()
						v.setNoteError("")
					})
					note.OnKey(func(ev ui.KeyEvent) bool {
						if note.Composing() {
							return ev.Key == ui.KeyEscape || (ev.Key == ui.KeyEnter && ev.Mods == ui.Cmd)
						}
						if ev.Key == ui.KeyEscape && ev.Mods == 0 {
							closeNote(true)
							return true
						}
						if ev.Key == ui.KeyEnter && ev.Mods == ui.Cmd {
							saveNote()
							return true
						}
						return false
					})
					ui.Show(func() bool { return noteErrSig.Get() != "" }, func() {
						portrait.Type.Meta.Apply(ui.Text(noteErrSig.Get)).Style(
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Tones.Danger.Ink }),
							style.Wrap(true),
						).Role(ui.RoleAlert)
					})
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
						portrait.Type.Meta.Apply(ui.Text("⌘↩")).Style(
							portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }),
							style.Grow(1), style.MinWidth(0),
						)
						portrait.ButtonWith("Cancel note", "Cancel note", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact}).OnClick(func() {
							closeNote(true)
						})
						save := portrait.ButtonWith("Save note", "Save note", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Compact}).Disabled(func() bool {
							_ = srcRev.Get()
							return len(v.matches(n)) == 0 || d.ReadOnly || strings.TrimSpace(noteSig.Get()) == ""
						})
						save.OnClick(saveNote)
					})
				})
			})
		})
	})
}

func highlightCard(reader *Reading, n Node) {
	id := n.ComponentID
	if id == "" {
		id = n.ID
	}
	reader.Highlight(id)
}

func (v *documentView) drawReading() {
	var size ui.Reader[float32]
	if editor := v.editor; editor != nil {
		size = ui.NewMemo(func() float32 { return editor.Get().Body.Size })
	}
	vRev := v.revision()
	activeReader := ui.NewMemo(func() *Reading {
		_ = vRev.Get()
		return v.reader()
	})
	ui.Dynamic(func() {
		v.previewTargets = v.previewTargets[:0]
		reader := activeReader.Get()
		var points float32
		if size != nil {
			points = size.Get()
		}
		reader.view(points)
		v.drawSourcePreview()
	})
}

func compactActionNeed(title string) float32 {
	return ui.ShapeText(title, style.Of(portrait.Type.Meta.Attr(), style.FontWeight(500)), 0).Width + 16
}

func sourceActionsNeed(labels []string, refresh bool) float32 {
	need := compactActionNeed("Add note") + compactActionNeed("Adjust…")
	if refresh {
		need += compactActionNeed("Refresh")
	}
	for _, label := range labels {
		need += compactActionNeed("§ " + label)
	}
	need += float32(len(labels)+2) * portrait.Form.PopoverGap
	return need
}

func drawSourcePill(v *documentView, n Node, i int, id, label string) {
	ref, sec, ok := v.source(id)
	var heading ui.Element
	anchor := ui.Box().Key(i).Style(style.MinWidth(0), style.Shrink(1)).Children(func() {
		heading = sourceHeading(label, !ok).Style(style.MinWidth(0))
	})
	if !ok {
		anchor.Focusable().Role(ui.RoleStatus).Label(label + ", source missing").Style(style.Radius(portrait.Radii.S))
	}
	key := fmt.Sprintf("%s/%d/%s", n.ID, i, id)
	if v.previewAnchors == nil {
		v.previewAnchors = map[string]*ui.Element{}
	}
	handle := v.previewAnchors[key]
	if handle == nil {
		handle = new(ui.Element)
		v.previewAnchors[key] = handle
	}
	if ok {
		heading.Ref(handle)
	} else {
		anchor.Ref(handle)
	}
	target := sourcePreviewTarget{
		anchor: handle, key: key, label: label, cardID: n.ID,
		ref: ref, section: sec, node: n, found: ok,
	}
	if existing := sourcePreviewTargetForKey(v.previewTargets, key); existing != nil {
		*existing = target
	} else {
		v.previewTargets = append(v.previewTargets, target)
	}
	clickKey := key
	cardID := n.ID
	heading.OnClick(func() {
		v.toggleSourcePreview(clickKey, cardID)
	})
}

func drawFoldedSources(v *documentView, n Node, labels []string, open *ui.Signal[bool]) {
	count := fmt.Sprintf("%d sources", len(n.Sources))
	btn := sourceHeading(count, false)
	btn.OnClick(func() {
		open.Set(!open.Peek())
	})
	key := n.ID + "/sources"
	if v.previewAnchors == nil {
		v.previewAnchors = map[string]*ui.Element{}
	}
	handle := v.previewAnchors[key]
	if handle == nil {
		handle = new(ui.Element)
		v.previewAnchors[key] = handle
	}
	btn.Ref(handle)
	for i, id := range n.Sources {
		ref, sec, ok := v.source(id)
		label := labels[i]
		pillKey := fmt.Sprintf("%s/%d/%s", n.ID, i, id)
		target := sourcePreviewTarget{
			anchor: handle, key: pillKey, label: label, cardID: n.ID,
			ref: ref, section: sec, node: n, found: ok,
		}
		if existing := sourcePreviewTargetForKey(v.previewTargets, pillKey); existing != nil {
			*existing = target
		} else {
			v.previewTargets = append(v.previewTargets, target)
		}
	}
	pane := v.paneBoundsPeek()
	above, maxHeight := notePopoverRoom(pane, btn)
	portrait.PopoverWithSpec(btn, open, portrait.PopoverSpec{
		Width: 240, MaxHeight: maxHeight, Opaque: true, Title: count, Placement: popoverPlacement(above),
		OnPanel: func(panel ui.Element) {
			constrainPopoverInPane(panel, btn, v, 240, func(pane ui.Rect) float32 {
				_, h := notePopoverRoom(pane, btn)
				return h
			})
		},
	}, func() {
		ui.Column().Style(style.Gap(portrait.Form.Gap), style.Padding(portrait.Form.PadX)).Children(func() {
			for i, id := range n.Sources {
				label := labels[i]
				pillKey := fmt.Sprintf("%s/%d/%s", n.ID, i, id)
				item := sourceHeading(label, false)
				item.OnClick(func() {
					open.Set(false)
					v.toggleSourcePreview(pillKey, n.ID)
				})
			}
		})
	})
}

func sourceHeading(label string, disabled bool) ui.Element {
	btn := portrait.ButtonWith("§ "+label, label, portrait.ButtonSpec{
		Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, Disabled: disabled,
	})
	btn.Style(portrait.ColorStyle(func(tok *portrait.Tokens) style.Color {
		if disabled {
			return tok.Colors.Ink3
		}
		return tok.Colors.Accent
	}))
	return btn
}

func sourceButton(label string, disabled bool) ui.Element {
	btn := portrait.ButtonWith(label, label, portrait.ButtonSpec{
		Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, Disabled: disabled,
	})
	btn.Style(portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }))
	return btn
}

func loading(title, detail string) {
	ui.Column().Key("loading").Style(style.Gap(12), style.Padding(72, 0, 24, 0), style.Width(style.Fill), style.MaxWidth(520), style.AlignSelf(style.Center)).Busy(true).Role(ui.RoleStatus).Label(title).Children(func() {
		ui.Column().Style(style.Gap(4)).Children(func() {
			portrait.Type.Title.In(portrait.FontDisplay).Apply(ui.Text(title)).Style(
				style.FontWeight(600),
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink }),
			)
			portrait.Type.Small.Apply(ui.Text(detail)).Style(
				portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink2 }),
			)
		})
		viewSkeleton()
	})
}

func message(err error) string {
	if msg, ok := errors.AsType[*usererror.Message](err); ok {
		return msg.Error()
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func utf16Length(s string) int {
	length := 0
	for _, r := range s {
		length += utf16.RuneLen(r)
	}
	return length
}

func byteAt(s string, offset int) int {
	for i, r := range s {
		if offset <= 0 {
			return i
		}
		offset -= utf16.RuneLen(r)
	}
	return len(s)
}

var noteClose = regexp.MustCompile(`--(\\*)(!?)>`)

func (p *panel) addNote(s workspace.Section, note string) error {
	d := p.win.Source()
	if d == nil {
		return usererror.New("Document closed")
	}
	raw := d.Source()
	at := byteAt(raw, s.End)
	at = len(strings.TrimRight(raw[:at], "\r\n"))
	newline := "\n"
	if strings.Contains(raw, "\r\n") {
		newline = "\r\n"
	}
	insert := newline + newline + "<!-- note: " + noteClose.ReplaceAllString(strings.TrimSpace(note), `--\${1}${2}>`) + " -->"
	if err := d.Apply(d.Version(), at, at, "", insert); err != nil {
		return err
	}
	return p.win.Publish()
}

func (v *documentView) generationRequest(text string, ids []string) genui.GenerateRequest {
	mode := "full"
	if len(ids) > 0 {
		mode = "update"
	}
	req := genui.GenerateRequest{Text: text, Mode: mode, Format: genuikit.Format(), Language: genui.StatementLanguage, Request: v.request, ReplaceIDs: ids, Sections: workspace.GenerationSections(text)}
	if mode == "update" {
		req.Reason = v.lastReason
		if req.Reason == "" {
			req.Reason = genui.UpdateRefresh
		}
		req.Request = v.pageRequest()
		if req.Reason == genui.UpdateRefine {
			req.Instruction = strings.TrimSpace(v.request)
			req.Conditions = v.readerConditions()
		}
	}
	if surface := v.reading.surface; mode == "update" && surface != nil && surface.Session == nil {
		req.Format, req.Language = catalog, ""
	}
	return req
}

func (v *documentView) pageRequest() string {
	if v.reading.surface != nil {
		return v.reading.surface.Request
	}
	return ""
}

func formatConditionValue(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case json.Number:
		return v.String()
	case *openuilang.Object:
		if v == nil {
			return "null"
		}
		parts := make([]string, 0, len(v.Keys))
		for _, key := range v.Keys {
			parts = append(parts, key+"="+formatConditionValue(v.Values[key]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = formatConditionValue(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(raw)
	}
}

func (v *documentView) readerConditions() string {
	session := v.reading.session
	if session == nil && v.reading.surface != nil {
		session = v.reading.surface.Session
	}
	if session == nil {
		return ""
	}
	var parts []string
	for _, key := range session.ModifiedStateKeys() {
		value, ok := session.Get(key)
		if !ok {
			continue
		}
		parts = append(parts, key+"="+formatConditionValue(value))
	}
	return strings.Join(parts, "; ")
}

func (v *documentView) refineIDs() []string {
	if v.refineTarget == "" {
		return nil
	}
	return []string{v.refineTarget}
}

func (v *documentView) refineScopeLabel(n Node) string {
	id := n.ComponentID
	if id == "" {
		id = n.ID
	}
	surface := v.reader().surface
	if surface != nil && surface.statementDrawsTable(id) {
		return "Adjust this table"
	}
	if surface != nil && surface.sharedStatement(id) {
		return "Adjust this shared block"
	}
	return "Adjust this block"
}

func (v *documentView) selectRefine(n Node) {
	id := n.ComponentID
	if id == "" {
		id = n.ID
	}
	if id == "" {
		return
	}
	if v.run.failed() {
		v.run.finish()
	}
	if v.refineTarget == "" {
		v.refineDraft = v.request
		v.refineDraftEdited = v.requestEdited
		v.refineRestore = true
		v.setRequest("")
		v.requestEdited = true
	}
	v.setRefineTarget(id)
	v.refineLabel = v.refineScopeLabel(n)
	v.requestFocus()
	v.bump()
}

func (v *documentView) cancelRefine() {
	if v.refineTarget == "" {
		return
	}
	v.restoreRefineDraft()
	v.requestFocus()
	v.bump()
}

func (v *documentView) applyRefineRestore() {
	if !v.refineRestore {
		return
	}
	v.setRequest(v.refineDraft)
	v.requestEdited = v.refineDraftEdited
	v.setRefineTarget("")
	v.refineLabel = ""
}

func (v *documentView) finishRefineRestore() {
	v.applyRefineRestore()
	v.refineDraft = ""
	v.refineDraftEdited, v.refineRun, v.refineRestore = false, false, false
	v.clearRefineRetry()
}

func (v *documentView) restoreRefineDraft() {
	v.finishRefineRestore()
}

func (v *documentView) clearRefineRetry() {
	if v.lastReason != genui.UpdateRefine {
		return
	}
	if v.run.active() || v.awaitingCommit {
		v.refineDetached = true
		return
	}
	v.refineDetached = false
	v.lastReason = ""
	v.lastIDs = nil
	if v.run.failed() {
		v.run.finish()
	}
}

func (v *documentView) clearRefine() {
	v.clearRefineRetry()
	if v.refineTarget == "" && !v.refineRestore {
		return
	}
	if v.refineRestore {
		v.restoreRefineDraft()
		return
	}
	v.setRefineTarget("")
	v.refineLabel = ""
	v.refineRun = false
}

func (v *documentView) dropMissingRefine() {
	if v.refineTarget == "" {
		return
	}
	if v.statementPresent(v.refineTarget) {
		return
	}
	v.clearRefine()
}

func (v *documentView) statementPresent(id string) bool {
	surface := v.reader().surface
	if surface == nil || id == "" {
		return false
	}
	if surface.statements[id] {
		return true
	}
	if _, ok := surface.Nodes[id]; ok {
		return true
	}
	for _, n := range surface.Nodes {
		if n.ComponentID == id {
			return true
		}
	}
	return surface.jumpTarget(id) != nil
}

func (v *documentView) cardSourceChanged(n Node) bool {
	for _, id := range n.Sources {
		ref, sec, ok := v.source(id)
		if !ok || (ref.Hash != "" && !sec.UnchangedSince(ref.Hash)) {
			return true
		}
	}
	return false
}

func (p *panel) restorePreviousView(documentID string) error {
	if p.undoView != nil {
		return p.undoView(p.win.Context(), documentID)
	}
	if p.host != nil {
		return p.host.UndoView(p.win.Context(), documentID)
	}
	return usererror.New("There is no earlier view to go back to.")
}

func (p *panel) postUI(fn func()) {
	if p.runOnUI != nil {
		p.runOnUI(fn)
		return
	}
	if p.win != nil {
		if native := p.win.Native(); native != nil {
			native.Update(fn)
			return
		}
	}
	fn()
}

func (p *panel) notify(spec portrait.ToastSpec) {
	if p.win == nil || p.win.Native() == nil {
		return
	}
	p.win.Notify(spec)
}

func (p *panel) generateCompose(v *documentView) {
	reason := ""
	if v.refineTarget != "" {
		reason = genui.UpdateRefine
	}
	p.generate(v, v.refineIDs(), reason)
}

func (p *panel) generate(v *documentView, ids []string, reason string) {
	if v.run.active() || v.awaitingCommit {
		return
	}
	if p.win == nil || p.win.Source() == nil {
		return
	}
	if reason == genui.UpdateRefine && (v.refineTarget == "" || len(ids) != 1 || ids[0] != v.refineTarget || strings.TrimSpace(v.request) == "") {
		return
	}
	d := p.win.Active()
	text := p.win.Source().Source()
	ctx, cancel := context.WithCancel(p.win.Context())
	if !v.run.start(cancel) {
		cancel()
		return
	}
	runID := v.run.currentID()
	v.bindPanel(p, d.ID)
	backend, _ := p.settings.GenUI.Active()
	p.requestFolderAccess()
	v.setOptions(false)
	v.setFailureOpen(false)
	v.lastIDs = slices.Clone(ids)
	v.lastReason = reason
	v.refineDetached = false
	if len(ids) == 0 {
		if v.refineTarget != "" {
			v.restoreRefineDraft()
		}
		v.lastReason = ""
		v.refineRun = false
	} else if reason == genui.UpdateRefine {
		v.refineRun = true
		v.refineRestore = true
	} else {
		v.lastReason = genui.UpdateRefresh
		v.refineRun = false
	}
	v.awaitingCommit = false
	v.committedInRun = false
	v.answerRecorded = false
	v.rollbackPreview()
	v.reading.setReplacing(v.lastIDs)
	req := v.generationRequest(text, ids)
	launch := p.launchGeneration
	if launch == nil && p.host != nil {
		launch = p.host.StartGeneration
	}
	if launch == nil {
		v.finishedWithBackend(usererror.New("Generation could not start."), backend)
		cancel()
		return
	}
	start := func() {
		v.message = "Starting generation…"
		v.bump()
		p.notify(portrait.ToastSpec{ID: "generation:" + d.ID, Tone: portrait.Resolve(portrait.DefaultSpace, false).Tones.Info, Title: "Generating…", Timeout: -1})
		done := launch(ctx, d.ID, req, func(progress genui.GenerateProgress) error {
			p.postUI(func() {
				if !p.closed && p.views[d.ID] == v && v.run.is(runID) {
					v.progressed(progress)
				}
			})
			return ctx.Err()
		})
		go func() {
			defer cancel()
			err := <-done
			p.postUI(func() {
				if p.closed || p.views[d.ID] != v || !v.run.is(runID) {
					return
				}
				v.finishedWithBackend(err, backend)
				p.noteGenerationFailure(err, backend)
				p.notify(generationOutcomeToast(d.ID, err))
			})
		}()
	}
	if folderAccessNeedsWait() {
		v.message = folderAccessWaitNote
		v.bump()
		go func() {
			if waitFolderAccess != nil {
				waitFolderAccess()
			}
			p.postUI(func() {
				if p.closed || p.views[d.ID] != v || !v.run.is(runID) {
					cancel()
					return
				}
				start()
			})
		}()
		return
	}
	start()
}

func generationOutcomeToast(docID string, err error) portrait.ToastSpec {
	tones := portrait.Resolve(portrait.DefaultSpace, false).Tones
	id := "generation:" + docID
	switch {
	case err == nil:
		return portrait.ToastSpec{ID: id, Tone: tones.Success, Title: "Generated"}
	case generationCancelled(err):
		return portrait.ToastSpec{ID: id, Tone: tones.Neutral, Title: "Generation canceled"}
	default:
		return portrait.ToastSpec{ID: id, Tone: tones.Danger, Title: "Generation failed"}
	}
}

func generationCancelled(err error) bool {
	return err != nil && (errors.Is(err, context.Canceled) || genui.FailureOf(err).Kind == genui.FailCancelled)
}

func (v *documentView) busy(d workspace.DocumentInfo) bool {
	return v.run.active() || v.awaitingCommit || d.Generating
}

func (v *documentView) finished(err error) {
	v.finishedWithBackend(err, "")
}

func (v *documentView) finishedWithBackend(err error, backend string) {
	v.reading.setReplacing(nil)
	v.message = ""
	if err != nil {
		v.awaitingCommit = false
		v.committedInRun = false
		v.answerRecorded = false
		v.refineRun = false
		v.rollbackPreview()
		if generationCancelled(err) {
			detached := v.refineDetached
			v.run.finish()
			if detached {
				v.clearRefineRetry()
			}
			if v.observe != nil && !v.panelClosed {
				v.observe(genui.UIEvent{Event: "abandon", Verdict: "cancelled"})
			}
			v.bump()
			return
		}
		if v.refineDetached || v.lastReason == genui.UpdateRefine && v.refineTarget == "" {
			v.run.finish()
			v.finishRefineRestore()
			if v.observe != nil && !v.panelClosed {
				v.observe(genui.UIEvent{Event: "abandon", Verdict: "failed"})
			}
			v.bump()
			return
		}
		v.refineDetached = false
		f := genui.FailureOf(err)
		if v.run.fail(&f, backend) {
			v.setFailureOpen(false)
		}
		if v.observe != nil && !v.panelClosed {
			v.observe(genui.UIEvent{Event: "abandon", Verdict: "failed"})
		}
		v.bump()
		return
	}
	v.run.finish()
	detached := v.refineDetached
	if v.refineRestore && v.refineRun {
		v.applyRefineRestore()
		if v.committedInRun {
			v.finishRefineRestore()
		}
	} else if !detached && len(v.lastIDs) == 0 && !v.refineRestore {
		v.requestEdited = false
	}
	if detached && v.committedInRun {
		v.clearRefineRetry()
	}
	if !v.committedInRun {
		v.awaitingCommit = true
		v.stream = nil
	}
	v.committedInRun = false
	v.answerRecorded = false
	if !v.panelClosed {
		v.reader().Halo()
	}
	v.bump()
}
