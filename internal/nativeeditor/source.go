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
	Preview  Mode = "preview"
	Markdown Mode = "markdown"
)

var (
	ErrRevision = errors.New("the document changed since the edit was prepared")
	ErrExpected = errors.New("the source at the requested range differs from the expected text")
	ErrReadOnly = errors.New("the document is read only")
)

type Document struct {
	preferences      readingPreferences
	state            editor.State
	preview          previewLayout
	mode             Mode
	index            *sourceIndex
	tables           map[int]*readingTable
	tableHistory     []tableWidthSnapshot
	draft            *blockDraft
	artwork          map[string]blockImage
	imageDir         string
	images           *inlineImages
	refocus          bool
	pendingScrollY   float32
	hasPendingScroll bool
	folded           map[string]bool
	returns          map[string]int
	landing          jumpHighlight
	revealScroll     revealScroll
	lineNumbers      bool
	inlineOnly       bool
	openingEnabled   bool
	openingImage     *ui.Bitmap
	openingArt       portrait.OpeningImage
	selectionValid   bool
	selectionVer     uint64
	selectionRaw     editor.Selection
	selectionAnchor  int
	selectionHead    int
}

func New(source string) *Document {
	buffer := editor.NewSourceBuffer(source)
	language := *editor.LanguageNamed("Markdown")
	language.Highlighter = newMarkdownHighlighter
	buffer.SetLanguage(&language)
	return &Document{mode: Preview, images: &inlineImages{}, lineNumbers: true, state: editor.State{
		Buffer: buffer, Label: "Markdown Preview", SoftWrap: true,
		NoAutoClose: true, NoIndentGuides: true, NoScrollPastEnd: true,
	}}
}

func (d *Document) SetLineNumbers(on bool) { d.lineNumbers = on }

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
	if d.state.ReadOnly {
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
	if d.mode == Preview && !d.inlineOnly {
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
		}
	}
	d.state.Select(start, end)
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
func (d *Document) SetMode(mode Mode) bool {
	if (mode != Preview && mode != Markdown) || mode == d.mode {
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
	return true
}

func (d *Document) Reload(source string) {
	d.cancelReveal()
	d.tableHistory = nil
	d.selectionValid = false
	d.state.Buffer.Reset(source)
	d.retryFailedInlineImages()
}
func (d *Document) Version() uint64 { return d.state.Buffer.Version() }
func (d *Document) CanUndo() bool   { return !d.state.ReadOnly && d.state.Buffer.CanUndo() }
func (d *Document) CanRedo() bool   { return !d.state.ReadOnly && d.state.Buffer.CanRedo() }
func (d *Document) Undo() bool      { return d.CanUndo() && d.state.Run(editor.Undo) }
func (d *Document) Redo() bool      { return d.CanRedo() && d.state.Run(editor.Redo) }
func (d *Document) Modified() bool  { return d.state.Buffer.Modified() }
func (d *Document) MarkSaved()      { d.state.Buffer.MarkSaved() }
func (d *Document) Focused() bool   { return d.state.Focused() }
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
		return
	}
	d.hasPendingScroll = false
	d.state.SetScrollY(float64(y))
}

func (d *Document) View(c *ui.Context, readOnly bool) ui.Element {
	d.state.ReadOnly = readOnly
	d.prepareView(c)
	d.state.Theme = documentTheme(c.Theme(), d.mode)
	if d.hasPendingScroll && d.state.ViewportHeight() > 0 {
		d.hasPendingScroll = false
		d.state.SetScrollY(float64(d.pendingScrollY))
	}
	d.state.Theme.Background = c.Theme().Background
	d.state.PaintContentBackground = nil
	d.openingArt = portrait.OpeningImage{}
	if d.mode == Preview && d.preview.openingBlock > 0 && d.openingImage != nil {
		d.openingArt = portrait.NewOpeningImage(d.openingImage)
		d.state.PaintContentBackground = d.paintOpening
	}
	d.decorate(c)
	field := editor.View(c, &d.state).ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputScroll && ev.DY != 0 {
			d.cancelReveal()
		}
	})
	d.applyRevealScroll(c)
	if d.mode == Markdown {
		field.FontFeatures("liga=0", "clig=0", "calt=0")
	}
	if d.hasPendingScroll {
		c.Invalidate()
	}
	if d.refocus {
		field.Focus()
		d.refocus = false
	}
	return field
}

func (d *Document) RectUTF16(pos int) (ui.Rect, bool) {
	idx := d.sourceIndex()
	raw, err := idx.rawAtUTF16(pos)
	if err != nil {
		return ui.Rect{}, false
	}
	return d.state.Rect(idx.editorAtRaw(raw))
}
