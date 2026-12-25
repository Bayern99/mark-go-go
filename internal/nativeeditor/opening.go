package nativeeditor

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func (d *Document) SetOpeningImage(enabled bool, plate *ui.Bitmap) {
	changed := false
	if d.openingEnabled != enabled {
		d.openingEnabled = enabled
		d.preview.dirty = true
		changed = true
	}
	if d.openingImage != plate {
		d.openingImage = plate
		changed = true
	}
	if changed {
		d.bump()
	}
}

func (d *Document) ReleaseOpeningImage(plate *ui.Bitmap) {
	if plate != nil && d.openingImage == plate {
		d.openingImage = nil
		d.lastOpeningImage = nil
	}
}

func (d *Document) OpeningImage() *ui.Bitmap { return d.openingImage }

func (d *Document) HasOpeningHeading() bool {
	if d.openingHeadingSig == nil {
		return false
	}
	return d.openingHeadingSig.Get()
}

func (p *previewLayout) structuralOpeningBlock(snap previewText) int {
	if p.frontEnd > 0 {
		return -1
	}
	for child := range p.document.Children(0) {
		b := p.document.Block(child)
		if b.Kind == parser.Heading && b.Level == 1 && b.End > b.Start &&
			p.document.LineCount(child) > 0 && strings.TrimSpace(p.document.Lines(child)) != "" &&
			strings.TrimSpace(snap.Slice(0, b.Start)) == "" {
			return child
		}
		break
	}
	return -1
}

func hasOpeningHeadingPrefix(src string) bool {
	prefix := openingBlockPrefix(src)
	snap := editor.NewSourceBuffer(prefix).Snapshot()
	text := indexPreviewText(snap, prefix)
	doc := parser.New(parser.Default | parser.ExtDollarMath)
	doc.Set(prefix)
	p := previewLayout{document: doc, frontEnd: frontmatterEnd(text)}
	return p.structuralOpeningBlock(text) > 0
}

func openingBlockPrefix(src string) string {
	seenContent := false
	for offset := 0; offset < len(src); {
		next := len(src)
		if nl := strings.IndexByte(src[offset:], '\n'); nl >= 0 {
			next = offset + nl + 1
		}
		if strings.TrimSpace(src[offset:next]) == "" {
			if seenContent {
				return src[:offset]
			}
		} else {
			seenContent = true
		}
		offset = next
	}
	return src
}

func openingTitleStyle(line int) editor.LineStyle {
	style := portrait.OpeningTitle()
	return editor.LineStyle{Line: line, Font: style.Font(400), LineHeight: style.LineHeight(), RegularWeightFor: editor.TokenHeading}
}

func (d *Document) paintOpening(p *ui.Painter, viewport ui.Rect, scrollY float64) {
	if d.preview.openingBlock <= 0 || d.openingImage == nil {
		return
	}
	d.preview.ensureDocument()
	heading := d.preview.document.Block(d.preview.openingBlock)
	line := d.preview.lastSnap.LineOf(heading.Start)
	rowUpper := float64(max(d.state.Font.Size, 16)*max(d.state.LineHeight, 2) + 2)
	if _, last := d.state.VisibleLines(); line > last || scrollY >= float64(line)*rowUpper+float64(portrait.OpeningImageHeight) {
		return
	}
	top := float32(d.state.LineTop(d.state.Buffer.Pos(heading.Start).Line) - scrollY)
	if top >= viewport.H || top+portrait.OpeningImageHeight <= 0 {
		return
	}
	first, ok := d.state.Rect(heading.Start)
	if !ok {
		return
	}
	column := d.state.ReadingColumn
	right := min(viewport.W-column.Right, d.state.TextX()+column.Width)
	if last, ok := d.state.Rect(heading.End); ok && last.Y == first.Y {
		right = max(first.X, last.X)
	}
	box := ui.Rect{X: viewport.X, Y: viewport.Y + top, W: viewport.W, H: portrait.OpeningImageHeight}
	tok := portrait.TokensIn(p)
	portrait.NewOpeningImage(tok, d.openingImage).Paint(p, box, right)
}
