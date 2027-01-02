package nativeeditor

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type Mode string

const (
	Read     Mode = "read"
	Preview  Mode = "preview"
	Edit     Mode = Preview
	Markdown Mode = "markdown"
	Source   Mode = Markdown
)

func NormalizeMode(raw string) Mode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "read":
		return Read
	case "markdown", "source":
		return Markdown
	default:
		return Preview
	}
}

var (
	ErrRevision = errors.New("the document changed since the edit was prepared")
	ErrExpected = errors.New("the source at the requested range differs from the expected text")
	ErrReadOnly = errors.New("the document is read only")
)

var defaultEditorTokens = portrait.EditorFor(16, 13, portrait.DefaultReadingWidth)

type Document struct {
	OpticalLimit      func() float32
	lastOptical       float32
	preferences       readingPreferences
	state             editor.State
	preview           previewLayout
	mode              Mode
	docReadOnly       bool
	focusMode         bool
	focusScope        FocusScope
	focus             focusState
	focusCtx          *ui.Context
	index             *sourceIndex
	tables            map[int]*readingTable
	tableHistory      []tableWidthSnapshot
	draft             *blockDraft
	artwork           map[string]blockImage
	imageDir          string
	images            *inlineImages
	refocus           bool
	pendingScrollY    float32
	hasPendingScroll  bool
	folded            map[string]bool
	returns           map[string]int
	landing           jumpHighlight
	revealScroll      revealScroll
	lineNumbers       bool
	inlineOnly        bool
	openingEnabled    bool
	openingImage      *ui.Bitmap
	selectionValid    bool
	selectionVer      uint64
	selectionRaw      editor.Selection
	selectionAnchor   int
	selectionHead     int
	editorTokensFn    func() portrait.EditorTokens
	revSig            *ui.Signal[uint64]
	draftSig          *ui.Signal[uint64]
	readOnlySet       *ui.Signal[bool]
	readOnlySig       *ui.Signal[bool]
	openingHeadingSig *ui.Signal[bool]
	field             ui.Element
	frameLoop         *ui.FrameLoop
	lastTheme         *ui.Theme
	lastMode          Mode
	lastReadOnly      bool
	lastLineNumbers   bool
	lastOpening       bool
	lastOpeningImage  *ui.Bitmap
	lastEditorTokens  portrait.EditorTokens
	viewSynced        bool
}

func New(source string) *Document {
	buffer := editor.NewSourceBuffer(source)
	language := *editor.LanguageNamed("Markdown")
	language.Tokenizer = editor.HighlighterFunc(newMarkdownHighlighter)
	buffer.SetLanguage(&language)
	return &Document{
		mode:              Preview,
		focusScope:        FocusParagraph,
		images:            &inlineImages{},
		lineNumbers:       true,
		revSig:            ui.NewSignal(uint64(0)),
		draftSig:          ui.NewSignal(uint64(0)),
		readOnlySet:       ui.NewSignal(false),
		readOnlySig:       ui.NewSignal(false),
		openingHeadingSig: ui.NewSignal(hasOpeningHeadingSnapshot(buffer.Snapshot())),
		state: editor.State{
			Buffer: buffer, Label: "Markdown Preview", SoftWrap: true,
			NoAutoClose: true, NoIndentGuides: true, NoScrollPastEnd: true,
			Bindings: []editor.Binding{
				{Mods: ui.Cmd, Key: ui.KeyK, Command: editor.NoCommand},
				{Mods: ui.Cmd, Key: ui.KeyT, Command: editor.NoCommand},
			},
		},
	}
}

func (d *Document) bump() {
	if d.revSig != nil {
		d.revSig.Set(d.revSig.Peek() + 1)
	}
}

func (d *Document) bumpDraft() {
	if d.draftSig != nil {
		d.draftSig.Set(d.draftSig.Peek() + 1)
	}
	d.state.Refresh()
}

func (d *Document) editorTokens() portrait.EditorTokens {
	if d.editorTokensFn != nil {
		return d.editorTokensFn()
	}
	return defaultEditorTokens
}

func (d *Document) editorTokensPeek() portrait.EditorTokens {
	if d.editorTokensFn == nil {
		return defaultEditorTokens
	}
	return ui.Untrack(d.editorTokensFn)
}

func (d *Document) SetEditorTokens(read func() portrait.EditorTokens) {
	d.editorTokensFn = read
	d.preview.dirty = true
	d.bump()
}

func (d *Document) SetReadOnly(readOnly bool) {
	d.docReadOnly = readOnly
	d.state.ReadOnly = readOnly || d.isReadMode()
	if d.readOnlySet != nil {
		d.readOnlySet.Set(true)
	}
	if d.readOnlySig != nil {
		d.readOnlySig.Set(readOnly)
	}
	d.bumpDraft()
	d.bump()
}

func (d *Document) SetLineNumbers(on bool) {
	if d.lineNumbers == on {
		return
	}
	d.lineNumbers = on
	d.bump()
}

func (d *Document) sourceIndex() *sourceIndex {
	snap := d.state.Buffer.Snapshot()
	if d.index == nil || d.index.version != snap.Version() {
		var out strings.Builder
		snap.WriteTo(&out)
		d.index = indexSource(out.String(), snap.Version())
	}
	return d.index
}

func (d *Document) Source() string { return d.sourceIndex().raw }

func (d *Document) Apply(revision uint64, start, end int, expected, replacement string) error {
	return d.apply(revision, start, end, expected, replacement, nil)
}

func (d *Document) apply(revision uint64, start, end int, expected, replacement string, owner any) error {
	if d.docReadOnly {
		return ErrReadOnly
	}
	if revision != d.Version() {
		return ErrRevision
	}
	idx := d.sourceIndex()
	if idx.version != revision {
		return ErrRevision
	}
	raw := idx.raw
	if end < start || !validByteBoundary(raw, start) || !validByteBoundary(raw, end) || !utf8.ValidString(replacement) {
		return ErrPosition
	}
	if raw[start:end] != expected {
		return ErrExpected
	}
	if idx.insideCRLF(start) {
		start--
		replacement = "\r" + replacement
	}
	if idx.insideCRLF(end) {
		end++
		replacement += "\n"
	}
	var applied bool
	if owner != nil {
		applied = d.state.Buffer.ReplaceCompositionAtVersion(revision, idx.editorAtRaw(start), idx.editorAtRaw(end), replacement, owner)
	} else {
		applied = d.state.Buffer.ReplaceAtVersion(revision, idx.editorAtRaw(start), idx.editorAtRaw(end), replacement)
	}
	if !applied {
		return ErrRevision
	}
	d.syncOpeningHeadingFromBuffer()
	return nil
}

func (d *Document) SelectUTF16(anchor, head int) error {
	idx := d.sourceIndex()
	a, err := idx.rawAtUTF16(anchor)
	if err != nil {
		return err
	}
	z, err := idx.rawAtUTF16(head)
	if err != nil {
		return err
	}
	start, end := idx.editorAtRaw(a), idx.editorAtRaw(z)
	if d.isProjectedMode() && !d.inlineOnly {
		d.refreshProjection()
		changed := false
		documentEnd := d.state.Buffer.Len()
		for _, section := range d.preview.sections {
			if d.folded[section.key] && (section.hides(start, documentEnd) || section.hides(end, documentEnd)) {
				delete(d.folded, section.key)
				changed = true
			}
		}
		if changed {
			d.preview.dirty = true
			d.preview.saveFolds()
			d.bump()
		}
	}
	d.state.Select(start, end)
	d.state.Refresh()
	return nil
}

func (d *Document) SelectionUTF16() (anchor, head int) {
	ver := d.state.Buffer.Version()
	s := d.state.Selection()
	if d.selectionValid && d.selectionVer == ver && d.selectionRaw == s {
		return d.selectionAnchor, d.selectionHead
	}
	idx := d.sourceIndex()
	anchor, head = idx.utf16AtEditor(s.Anchor), idx.utf16AtEditor(s.Head)
	d.selectionValid = true
	d.selectionVer = idx.version
	d.selectionRaw = s
	d.selectionAnchor = anchor
	d.selectionHead = head
	return anchor, head
}

func (d *Document) Mode() Mode { return d.mode }

func (d *Document) isProjectedMode() bool { return d.mode == Preview || d.mode == Read }

func (d *Document) isReadMode() bool { return d.mode == Read }

func (d *Document) editorLabel() string {
	switch {
	case d.inlineOnly:
		return "Table cell"
	case d.mode == Read:
		return "Markdown reader"
	case d.mode == Markdown:
		return "Markdown source"
	default:
		return "Markdown Preview"
	}
}

func (d *Document) applyModeViewState() {
	d.state.Label = d.editorLabel()
	d.state.ReadOnly = d.docReadOnly || d.isReadMode()
	if d.isReadMode() {
		d.state.CursorShape = editor.CursorNone
	} else {
		d.state.CursorShape = editor.CursorBar
	}
	if d.field.Valid() {
		d.field.Label(d.state.Label)
	}
}

func (d *Document) SetMode(raw Mode) bool {
	mode := NormalizeMode(string(raw))
	if mode == d.mode {
		return false
	}
	d.draft = nil
	for _, table := range d.tables {
		for child := range table.composing {
			d.state.Buffer.EndComposition(&child.state)
		}
		clear(table.composing)
	}
	d.state.Buffer.EndTyping()
	d.cancelReveal()
	d.mode = mode
	d.applyModeViewState()
	d.updateFocusOverlay()
	if mode == Preview || mode == Read {
		d.syncOpeningHeadingFromBuffer()
	}
	d.bumpDraft()
	d.bump()
	d.state.Refresh()
	return true
}

func (d *Document) Reload(source string) {
	d.cancelReveal()
	d.tableHistory = nil
	d.selectionValid = false
	d.preview.dirty = true
	d.preview.applied = false
	d.state.Buffer.Reset(source)
	d.syncOpeningHeadingFromBuffer()
	d.retryFailedInlineImages()
	d.bump()
}

func (d *Document) Version() uint64 { return d.state.Buffer.Version() }
func (d *Document) CanUndo() bool   { return !d.state.ReadOnly && d.state.Buffer.CanUndo() }
func (d *Document) CanRedo() bool   { return !d.state.ReadOnly && d.state.Buffer.CanRedo() }
func (d *Document) Undo() bool {
	if !d.CanUndo() || !d.state.Run(editor.Undo) {
		return false
	}
	d.syncOpeningHeadingFromBuffer()
	d.bump()
	return true
}

func (d *Document) Redo() bool {
	if !d.CanRedo() || !d.state.Run(editor.Redo) {
		return false
	}
	d.syncOpeningHeadingFromBuffer()
	d.bump()
	return true
}

func (d *Document) syncOpeningHeadingFromBuffer() {
	if !d.inlineOnly && d.openingHeadingSig != nil {
		d.openingHeadingSig.Set(hasOpeningHeadingSnapshot(d.state.Buffer.Snapshot()))
	}
}
func (d *Document) Modified() bool { return d.state.Buffer.Modified() }
func (d *Document) MarkSaved()     { d.state.Buffer.MarkSaved() }
func (d *Document) Focused() bool  { return d.state.Focused() }

func (d *Document) ScrollY() float32 {
	if d.hasPendingScroll {
		return d.pendingScrollY
	}
	return float32(d.state.ScrollY())
}

func (d *Document) SetScrollY(y float32) {
	d.cancelReveal()
	if y < 0 {
		y = 0
	}
	if d.state.ViewportHeight() <= 0 {
		if y == 0 && !d.hasPendingScroll {
			return
		}
		d.pendingScrollY = y
		d.hasPendingScroll = y > 0
		d.bump()
		return
	}
	d.hasPendingScroll = false
	d.state.SetScrollY(float64(y))
}

type docSyncKey struct {
	optical      float32
	version      uint64
	rev          uint64
	readOnly     bool
	theme        *ui.Theme
	editorTokens portrait.EditorTokens
}

func (d *Document) View(readOnly bool) ui.Element {
	return d.ViewReadOnly(func() bool {
		if d.readOnlySet.Get() {
			return d.readOnlySig.Get()
		}
		return readOnly
	})
}

func (d *Document) ViewReadOnly(readOnly func() bool) ui.Element {
	c := ui.Current()
	d.focusCtx = c
	d.applyModeViewState()
	field := editor.View(&d.state)
	d.field = field
	d.frameLoop = nil
	d.viewSynced = false
	d.lastOpeningImage = nil
	if d.refocus {
		field.AutoFocus()
		d.refocus = false
	}
	ui.OnCleanup(func() {
		if d.field == field {
			d.field = ui.Element{}
			d.frameLoop = nil
			if d.focusCtx == c {
				d.focusCtx = nil
			}
		}
	})
	ui.Watch(func() docSyncKey {
		var limit float32
		if d.OpticalLimit != nil && d.isProjectedMode() && !d.inlineOnly {
			limit = d.OpticalLimit()
		}
		return docSyncKey{
			optical:      limit,
			version:      d.state.Version(),
			rev:          d.revSig.Get(),
			readOnly:     readOnly(),
			theme:        c.Theme(),
			editorTokens: d.editorTokens(),
		}
	}, func(cur, _ docSyncKey) {
		d.syncView(c, cur)
	})
	return field
}

func (d *Document) syncView(c *ui.Context, cur docSyncKey) {
	tok := portrait.TokensForTheme(cur.theme)
	edTok := cur.editorTokens
	d.focusCtx = c
	d.docReadOnly = cur.readOnly
	d.applyModeViewState()
	changed := !d.viewSynced ||
		d.lastTheme != cur.theme ||
		d.lastMode != d.mode ||
		d.lastReadOnly != cur.readOnly ||
		d.lastLineNumbers != d.lineNumbers ||
		d.lastEditorTokens != edTok
	previewChanged := d.prepareViewFor(c, tok, edTok)
	if cur.optical > 0 {
		d.state.ReadingColumn.OpticalLimit = cur.optical
		d.state.ReadingColumn.OpticalFraction = portrait.ReadingOffsetFraction
	}
	changed = changed || d.lastOptical != cur.optical
	d.lastOptical = cur.optical
	if d.isProjectedMode() {
		d.openingHeadingSig.Set(!d.inlineOnly && d.preview.hasOpeningHeading)
	}
	if changed || d.state.Theme == nil {
		themeMode := d.mode
		if themeMode == Read {
			themeMode = Preview
		}
		d.state.Theme = documentTheme(cur.theme, themeMode)
	}
	if d.hasPendingScroll && d.state.ViewportHeight() > 0 {
		d.hasPendingScroll = false
		d.state.SetScrollY(float64(d.pendingScrollY))
	}
	d.updateFocusOverlay()
	wantOpening := d.isProjectedMode() && d.preview.openingBlock > 0 && d.openingImage != nil
	if wantOpening {
		d.state.PaintContentBackground = d.paintOpening
	} else {
		d.state.PaintContentBackground = nil
	}
	if wantOpening != d.lastOpening {
		changed = true
	}
	if wantOpening && d.openingImage != d.lastOpeningImage && d.field.Valid() {
		d.field.Repaint()
	}
	if wantOpening {
		d.lastOpeningImage = d.openingImage
	} else {
		d.lastOpeningImage = nil
	}
	jumpChanged := d.decorate(c, tok)
	d.applyRevealScroll()
	if d.field.Valid() && d.lastMode != d.mode {
		d.field.Label(d.state.Label)
	}
	d.lastTheme = cur.theme
	d.lastMode = d.mode
	d.lastReadOnly = cur.readOnly
	d.lastLineNumbers = d.lineNumbers
	d.lastOpening = wantOpening
	d.lastEditorTokens = edTok
	d.viewSynced = true
	if changed || previewChanged || jumpChanged {
		d.state.Refresh()
	}
	if d.refocus && d.field.Valid() {
		d.field.Focus(ui.FocusOptions{PreventScroll: true})
		d.refocus = false
	}
	d.ensureFrameLoop(c)
}

func (d *Document) onEditorInput(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputScroll && ev.DY != 0 {
		d.cancelReveal()
	}
	if d.focusInput(ev) {
		return true
	}
	if d.isProjectedMode() && !d.inlineOnly {
		return d.previewInput(ev)
	}
	return false
}

func (d *Document) RectUTF16(pos int) (ui.Rect, bool) {
	idx := d.sourceIndex()
	raw, err := idx.rawAtUTF16(pos)
	if err != nil {
		return ui.Rect{}, false
	}
	return d.state.Rect(idx.editorAtRaw(raw))
}
