package nativeeditor

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

type previewLayout struct {
	document                  *parser.Document
	owner                     *Document
	dirty                     bool
	draftAnchored             bool
	foldUntil                 int
	hiddenRanges              [][2]int
	sections, visibleSections []foldSection
	refs                      map[string][]int
	frontEnd                  int
	version                   uint64
	space                     string
	dark                      bool
	openingBlock              int
	applied                   bool
	shift                     int
	replacements              []editor.Replacement
	readable                  map[int]string
	styles                    []editor.LineStyle
	backgrounds               []editor.LineBackground
	blocks                    []editor.Block
	display                   string
	segments                  []displaySegment
}

type displaySegment struct {
	from, to, shownFrom, shownTo int
}

func (p *previewLayout) at(off int) int { return off + p.shift }

func (p *previewLayout) reading(off int, text string) { p.readable[p.at(off)] = text }

func (p *previewLayout) replace(start, end int, text string) {
	if end > start {
		p.replacements = append(p.replacements, editor.Replacement{Start: p.at(start), End: p.at(end), Text: text})
	}
}

const markerWidth = 20

func (p *previewLayout) bulletMarker(start, end int) {
	if end <= start {
		return
	}
	p.readable[start] = "•"
	p.replacements = append(p.replacements, editor.Replacement{
		Start: start, End: end, Width: markerWidth,
		Content: func(c *ui.Context, e ui.Element, _ editor.Replacement) {
			e.AlignItems(ui.Center).Justify(ui.Center)
			e.Children(func() {
				portrait.Editor.Body.Apply(ui.Text(c, "•")).TextColor(portrait.Colors.Ink)
			})
		},
	})
}

func previewTaskCheckbox(c *ui.Context, checked *bool) ui.Element {
	control := ui.CheckboxBase(c, checked).FocusRing(false).AlignItems(ui.Center)
	state := ui.CheckOff
	if *checked {
		state = ui.CheckOn
	}
	portrait.CheckboxFace(c, control, state, "")
	return control
}

func (p *previewLayout) build(buffer *editor.Buffer) {
	if p.document == nil {
		p.document = parser.New(parser.Default | parser.ExtDollarMath)
	}
	p.shift = 0
	snapshot := buffer.Snapshot()
	p.version = snapshot.Version()
	p.dirty = false
	p.draftAnchored = false
	p.foldUntil = 0
	p.hiddenRanges = p.hiddenRanges[:0]
	p.refs = map[string][]int{}
	src := snapshot.String()
	snap := indexPreviewText(snapshot, src)
	p.document.Set(src)
	p.owner.pruneInlineImages(previewImageURLs(p.document))
	p.readable = make(map[int]string)
	p.replacements = p.replacements[:0]
	p.styles = p.styles[:0]
	p.backgrounds = p.backgrounds[:0]
	p.blocks = append(p.blocks[:0], pageMargin(0, true, 44), pageMargin(snap.LineCount()-1, false, 120))
	p.frontEnd = p.frontmatter(snap)
	p.indexFolds(snap)
	p.restoreFolds()
	p.openingBlock = p.openingHeading(snap)
	if p.openingBlock > 0 {
		line := snap.LineOf(p.document.Block(p.openingBlock).Start)
		p.blocks[0] = verticalSpace(line, portrait.OpeningTitleTop, true)
	}
	frontEnd := p.frontEnd
	p.verticalRhythm(snap, frontEnd)
	tableOrdinal, countedUntil := 0, 1
	for i := 1; i < p.document.Len(); i++ {
		b := p.document.Block(i)
		if b.Start < frontEnd || b.Start < p.foldUntil {
			continue
		}
		if p.special(snap, i) {
			i = b.Next - 1
			continue
		}
		if b.Kind == parser.Table {
			for ; countedUntil < i; countedUntil++ {
				if p.document.Block(countedUntil).Kind == parser.Table {
					tableOrdinal++
				}
			}
			p.table(snap, i, tableOrdinal)
			i = b.Next - 1
			continue
		}
		switch b.Kind {
		case parser.CodeBlock:
			p.codeBlock(snap, i)
		case parser.ThematicBreak:
			p.thematicBreak(snap, b.Start, b.End)
		case parser.Heading:
			line := snap.LineOf(b.Start)
			last := snap.LineOf(b.End)
			style := headingStyle(line, b.Level)
			if i == p.openingBlock {
				style = openingTitleStyle(line)
				for continuation := line + 1; continuation <= last; continuation++ {
					p.styles = append(p.styles, openingTitleStyle(continuation))
				}
				p.blocks = append(p.blocks, verticalSpace(last, portrait.OpeningTitleAfter, false))
			}
			p.styles = append(p.styles, style)
			if p.document.LineCount(i) > 0 {
				_, start := p.document.Line(i, 0)
				p.heading(snap, i, start, style)
			}
			p.replace(b.End, snap.LineEnd(last), "")
			if body, underline := headingBody(snap, b); underline >= 0 {
				p.replace(underline, body, "")
			}
		case parser.Item:
			parent := p.document.Block(b.Parent)
			markerEnd := b.Start + 1
			if parent.Ordered {
				markerEnd = b.Start
				for markerEnd < b.End && src[markerEnd] >= '0' && src[markerEnd] <= '9' {
					markerEnd++
				}
				markerEnd = min(markerEnd+1, b.End)
			}
			if b.Task != parser.NoTask {
				task := markerEnd
				for task < b.End && (src[task] == ' ' || src[task] == '\t') {
					task++
				}
				if task+3 <= b.End && src[task] == '[' && src[task+2] == ']' {
					mark := "☐"
					checked := b.Task == parser.Checked
					if checked {
						mark = "☑"
					}
					p.replace(b.Start, task, "")
					p.readable[task] = mark
					line := snap.LineOf(task + 3)
					lineText := snap.Line(line)
					textAt := task + 3 - snap.LineStart(line)
					description := strings.TrimSpace(lineText[min(textAt, len(lineText)):])
					if description != "" {
						description = "Task: " + description
					} else {
						description = "Task"
					}
					p.replacements = append(p.replacements, editor.Replacement{
						Start:       task,
						End:         task + 3,
						Width:       markerWidth,
						Interactive: true,
						Content: func(c *ui.Context, e ui.Element, _ editor.Replacement) {
							e.AlignItems(ui.Center).Justify(ui.Center)
							e.Children(func() {
								value := checked
								control := previewTaskCheckbox(c, &value).Label(description).Disabled(p.owner.state.ReadOnly)
								if control.Changed() && !p.owner.state.ReadOnly {
									idx := p.owner.sourceIndex()
									a, z := idx.rawAtEditor(task), idx.rawAtEditor(task+3)
									next := "[ ]"
									if value {
										next = "[x]"
									}
									if p.owner.Apply(snap.Version(), a, z, src[task:task+3], next) == nil {
										c.Invalidate()
									}
								}
							})
						},
					})
				}
			} else if !parent.Ordered {
				p.bulletMarker(b.Start, markerEnd)
			}
		}
		if b.Kind != parser.Paragraph && b.Kind != parser.Heading {
			continue
		}
		for k := range p.document.LineCount(i) {
			_, start := p.document.Line(i, k)
			line := snap.LineOf(start)
			lineStart := snap.LineStart(line)
			quoteDepth := 0
			for n := lineStart; n < start; n++ {
				if src[n] == '>' {
					quoteDepth++
					p.readable[n] = ""
					p.replacements = append(p.replacements, editor.Replacement{Start: n, End: n + 1, Width: portrait.Editor.QuoteBarWidth, Content: quoteBar})
				}
			}
			if quoteDepth > 0 {
				p.addIndent(line, float32(quoteDepth*quoteBarInset), 0)
				p.backgrounds = append(p.backgrounds, editor.LineBackground{First: line, Last: line, Color: portrait.Colors.AccentSoft, ReadingColumn: true})
			}
		}
		inlines := p.document.Inlines(i)
		if b.Kind == parser.Paragraph && imageOnlyParagraph(inlines) {
			p.standaloneImages(snap, i, inlines)
			continue
		}
		p.inlineContent(src, b, inlines)
	}
	for offset, t := range p.owner.tables {
		if t.seen == p.version {
			continue
		}
		if !p.foldHidesOffset(offset) {
			delete(p.owner.tables, offset)
		}
	}
	resaveTables := false
	for _, t := range p.owner.tables {
		if t.resave {
			t.resave = false
			resaveTables = true
		}
	}
	if resaveTables {
		p.owner.saveTables()
	}
	p.referenceDefinitions(snap, frontEnd)
	if draft := p.owner.draft; draft != nil && (draft.kind == "new note" || !p.draftAnchored) {
		p.blocks = append(p.blocks, editor.Block{Line: snap.LineOf(min(snap.Len(), draft.anchor)), Height: 140, Interactive: true, Label: draftLabel(draft), Content: func(c *ui.Context, e ui.Element, _ editor.Block) {
			if p.owner.draft == draft {
				e.Children(func() { p.owner.drawDraft(c, draft) })
			}
		}})
	}
	slices.SortStableFunc(p.replacements, func(a, b editor.Replacement) int { return a.Start - b.Start })
	p.indexDisplay(src)
}

func (p *previewLayout) foldHidesOffset(offset int) bool {
	i := sort.Search(len(p.hiddenRanges), func(i int) bool { return p.hiddenRanges[i][1] > offset })
	return i < len(p.hiddenRanges) && p.hiddenRanges[i][0] <= offset
}

const quoteBarInset = 14

func (p *previewLayout) inlineContent(src string, b *parser.Block, inlines []parser.Inline) {
	for j, in := range inlines {
		switch in.Kind {
		case parser.SoftBreak, parser.LineBreak:
			p.reflowBreak(src, inlines, j, inlineFloor(b, inlines, j))
		case parser.Strong, parser.Emphasis, parser.Strikethrough:
			if in.Next > j+1 {
				p.replace(in.Start, inlines[j+1].Start, "")
				p.replace(inlines[in.Next-1].End, in.End, "")
			}
		case parser.Link:
			if in.Next > j+1 {
				prefixEnd := inlines[j+1].Start
				if ui.SafeToOpen(in.Dest) {
					p.replacements = append(p.replacements, editor.Replacement{
						Start:       p.at(in.Start),
						End:         p.at(prefixEnd),
						Width:       16,
						Interactive: true,
						Label:       "Open " + in.Dest,
						Content:     linkMarker(in.Dest),
					})
				} else {
					p.replace(in.Start, prefixEnd, "")
				}
				p.replace(inlines[in.Next-1].End, in.End, "")
			}
		case parser.Image:
			alt := parser.PlainText(inlines[j+1 : in.Next])
			label := alt
			if label == "" {
				label = "Image"
			}
			p.reading(in.Start, label)
			p.replacements = append(p.replacements, editor.Replacement{
				Start: p.at(in.Start),
				End:   p.at(in.End),
				Width: min(240, max(72, float32(utf8.RuneCountInString(label))*7)),
				Label: label,
				Content: func(c *ui.Context, e ui.Element, _ editor.Replacement) {
					e.Children(func() {
						img := p.owner.loadInlineImage(c, in.Dest)
						if img == nil {
							portrait.Type.Meta.Apply(ui.Text(c, label)).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…")
							return
						}
						w, h := ui.ImageSize(img)
						scale := min(float32(1), 68/max(1, w), 24/max(1, h))
						view := ui.Image(c, img).Size(max(1, w*scale), max(1, h*scale)).Label(label)
						if in.Title != "" {
							view.Tooltip(in.Title)
						}
					})
				},
			})
		case parser.Code:
			raw := src[in.Start:in.End]
			n := len(raw) - len(strings.TrimLeft(raw, "`"))
			if n > 0 && len(raw) >= 2*n {
				a, z := in.Start+n, in.End-n
				if z-a >= 2 && src[a] == ' ' && src[z-1] == ' ' && strings.TrimSpace(src[a:z]) != "" {
					a++
					z--
				}
				p.replace(in.Start, a, "")
				p.replace(z, in.End, "")
			}
		case parser.FootnoteRef:
			p.footnote(in)
		case parser.Math:
			p.inlineMath(in)
		case parser.Text:
			p.literal(src, in)
		}
	}
}

func inlineFloor(block *parser.Block, inlines []parser.Inline, i int) int {
	if i > 0 {
		return inlines[i-1].End
	}
	return block.Start
}

func (p *previewLayout) reflowBreak(src string, inlines []parser.Inline, index, floor int) {
	in := inlines[index]
	start, end := in.Start, in.End
	for start > floor && (src[start-1] == ' ' || src[start-1] == '\t') {
		start--
	}
	for end < len(src) && (src[end] == ' ' || src[end] == '\t') {
		end++
	}
	sep := "\n"
	if in.Kind == parser.SoftBreak {
		sep = " "
		if joinsWithoutSpace(inlines, index) {
			sep = ""
		}
	}
	p.reading(start, sep)
	p.replace(start, end, sep)
}

func joinsWithoutSpace(inlines []parser.Inline, index int) bool {
	beforeText := strings.TrimRight(parser.PlainText(inlines[:index]), " \t")
	afterText := strings.TrimLeft(parser.PlainText(inlines[index+1:]), " \t")
	if beforeText == "" || afterText == "" {
		return false
	}
	before, _ := utf8.DecodeLastRuneInString(beforeText)
	after, _ := utf8.DecodeRuneInString(afterText)
	return cjkRune(before) && cjkRune(after)
}

func cjkRune(r rune) bool {
	switch {
	case r >= 0x2E80 && r <= 0x33FF:
		return true
	case r >= 0x3400 && r <= 0x4DBF:
		return true
	case r >= 0x4E00 && r <= 0x9FFF:
		return true
	case r >= 0xF900 && r <= 0xFAFF:
		return true
	case r >= 0xFE30 && r <= 0xFE4F:
		return true
	case r >= 0xFF00 && r <= 0xFF65:
		return true
	case r >= 0x20000 && r <= 0x3FFFF:
		return true
	}
	return false
}

func (p *previewLayout) addIndent(line int, left, right float32) {
	for i := len(p.styles) - 1; i >= 0; i-- {
		if p.styles[i].Line == line {
			p.styles[i].Left += left
			p.styles[i].Right += right
			return
		}
	}
	p.styles = append(p.styles, editor.LineStyle{Line: line, Left: left, Right: right})
}

func quoteBar(c *ui.Context, e ui.Element, _ editor.Replacement) {
	e.Children(func() {
		ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(portrait.Editor.QuoteBarWidth).Background(portrait.Colors.Accent)
	})
}

func (p *previewLayout) thematicBreak(snap previewText, start, end int) {
	height := portrait.Editor.ThematicBreakHeight
	block := editor.Block{Line: snap.LineOf(start), Height: height, Width: portrait.Editor.Column, Label: "Thematic break", Content: func(c *ui.Context, e ui.Element, _ editor.Block) {
		e.Height(height).Justify(ui.Center).Children(func() {
			ui.Box(c).FillWidth().Height(portrait.Editor.Hairline).Background(portrait.Colors.Line).AccessHidden(true)
		})
	}}
	p.hideLines(snap, start, end, "", block)
}

func draftLabel(draft *blockDraft) string {
	switch draft.kind {
	case "link":
		return "Link editor"
	case "note", "new note":
		return "Note composer"
	}
	return "Block editor"
}

func (p *previewLayout) hideLines(snap previewText, start, end int, visible string, block editor.Block) {
	first := snap.LineStart(snap.LineOf(start))
	last := snap.LineEnd(snap.LineOf(max(start, end-1)))
	if last < snap.Len() {
		last++
	}
	p.replace(first, last, "")
	p.readable[first] = visible + "\n"
	block.Line = snap.LineOf(first)
	p.blocks = append(p.blocks, block)
}

func previewImageURLs(doc *parser.Document) map[string]struct{} {
	used := map[string]struct{}{}
	for i := 1; i < doc.Len(); i++ {
		for _, in := range doc.Inlines(i) {
			if in.Kind == parser.Image {
				used[in.Dest] = struct{}{}
			}
		}
	}
	return used
}

type previewImage struct {
	destination string
	title       string
	label       string
}

func imageOnlyParagraph(inlines []parser.Inline) bool {
	count := 0
	for i := 0; i < len(inlines); {
		in := inlines[i]
		switch in.Kind {
		case parser.Image:
			count++
		case parser.Text:
			if strings.TrimSpace(in.Text) != "" {
				return false
			}
		case parser.SoftBreak, parser.LineBreak:
		default:
			return false
		}
		i = max(i+1, in.Next)
	}
	return count > 0
}

func (p *previewLayout) standaloneImages(snap previewText, blockIndex int, inlines []parser.Inline) {
	images := make([]previewImage, 0, len(inlines))
	labels := make([]string, 0, len(inlines))
	for i := 0; i < len(inlines); {
		in := inlines[i]
		if in.Kind == parser.Image {
			label := parser.PlainText(inlines[i+1 : in.Next])
			if label == "" {
				label = "Image"
			}
			images = append(images, previewImage{destination: in.Dest, title: in.Title, label: label})
			labels = append(labels, label)
		}
		i = max(i+1, in.Next)
	}
	block := p.document.Block(blockIndex)
	p.hideLines(snap, block.Start, block.End, strings.Join(labels, "\n"), editor.Block{
		Height: 180,
		Width:  portrait.Editor.Column,
		Label:  "Markdown image",
		Content: func(c *ui.Context, e ui.Element, _ editor.Block) {
			maxWidth := e.LayoutBounds().W
			if maxWidth <= 0 || maxWidth > portrait.Editor.Column {
				maxWidth = portrait.Editor.Column
			}
			e.Children(func() {
				ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Children(func() {
					for _, figure := range images {
						src := p.owner.loadInlineImage(c, figure.destination)
						if src == nil {
							ui.Text(c, figure.label).Role(ui.RoleImage).Label(figure.label).TextColor(c.Theme().TextMuted)
							continue
						}
						w, h := ui.ImageSize(src)
						scale := min(float32(1), maxWidth/max(1, w), float32(420)/max(1, h))
						img := ui.Image(c, src).Size(max(1, w*scale), max(1, h*scale)).Label(figure.label).AlignSelf(ui.Center).
							Radius(portrait.Radii.M).Clip().Border(portrait.Editor.Hairline, portrait.Colors.Line)
						if figure.title != "" {
							img.Tooltip(figure.title)
						}
					}
				})
			})
		},
	})
}

func pageMargin(line int, above bool, height float32) editor.Block {
	return editor.Block{Line: line, Above: above, Height: height, Content: func(c *ui.Context, e ui.Element, _ editor.Block) {
		if width, _ := c.Size(); above && width <= 640 {
			e.Height(12)
			return
		}
		e.Height(height)
	}}
}

func headingStyle(line, level int) editor.LineStyle {
	style := [6]portrait.TypeStyle{
		portrait.Type.Display.In(portrait.FontDisplay),
		portrait.Type.Title.In(portrait.FontDisplay),
		portrait.Type.H3,
		portrait.Editor.Body,
		portrait.Type.Small,
		portrait.Type.UI,
	}[level-1]
	style.Leading = max(style.Leading, portrait.Editor.Body.Leading)
	return editor.LineStyle{Line: line, Font: style.Font(600), LineHeight: style.LineHeight()}
}

func (p *previewLayout) verticalRhythm(snap previewText, frontEnd int) {
	var walk func(int)
	walk = func(parent int) {
		previous := -1
		for current := range p.document.Children(parent) {
			b := p.document.Block(current)
			if b.Start < frontEnd {
				continue
			}
			if previous >= 0 {
				prev := p.document.Block(previous)
				gap := semanticBlockGap(prev, b)
				switch p.document.Block(parent).Kind {
				case parser.List:
					gap = portrait.Editor.ParagraphGap
					if p.document.Block(parent).Tight {
						gap = portrait.Editor.ListGap
					}
				case parser.Item:
					if b.Kind == parser.List {
						gap = portrait.Editor.NestedListGap
					}
				}
				p.applyBlockGap(snap, prev, b, gap)
			}
			switch b.Kind {
			case parser.Quote:
				if b.Alert == parser.NoAlert {
					walk(current)
				}
			case parser.List, parser.Item:
				walk(current)
			}
			previous = current
		}
	}
	walk(0)
}

func semanticBlockGap(previous, current *parser.Block) float32 {
	before, after := float32(0), portrait.Editor.ParagraphGap
	if previous.Kind == parser.Heading {
		after = portrait.Editor.HeadingAfter[previous.Level-1]
	}
	if current.Kind == parser.Heading {
		before = portrait.Editor.HeadingBefore[current.Level-1]
		if previous.Kind == parser.Heading {
			before /= 2
		}
	}
	return max(after, before)
}

func (p *previewLayout) applyBlockGap(snap previewText, previous, current *parser.Block, gap float32) {
	if gap <= 0 {
		return
	}
	first, last := snap.LineOf(previous.End), snap.LineOf(current.Start)
	remaining := gap
	for line := first + 1; line < last; line++ {
		if !structuralBlank(snap.Line(line)) {
			continue
		}
		blankGap := portrait.Editor.ParagraphGap
		p.styles = append(p.styles, editor.LineStyle{Line: line, LineHeight: blankGap / portrait.Editor.Body.Size})
		remaining = gap - blankGap
		break
	}
	if remaining <= 0 {
		return
	}
	line := snap.LineOf(current.Start)
	if current.Kind == parser.CodeBlock && current.Fenced && ordinaryCodeLines(current) {
		lastCodeFence := snap.LineOf(max(current.End-1, current.Start))
		if line < lastCodeFence {
			line++
		}
	}
	p.blocks = append(p.blocks, verticalSpace(line, remaining, true))
}

func structuralBlank(line string) bool {
	line = strings.TrimSpace(line)
	for strings.HasPrefix(line, ">") {
		line = strings.TrimSpace(strings.TrimPrefix(line, ">"))
	}
	return line == ""
}

func ordinaryCodeLines(b *parser.Block) bool {
	meta := strings.TrimSpace(strings.TrimPrefix(b.Info(), b.Language()))
	return !strings.EqualFold(b.Language(), "mermaid") && meta == ""
}

func verticalSpace(line int, height float32, above bool) editor.Block {
	return editor.Block{Line: line, Above: above, Height: height, Content: func(_ *ui.Context, e ui.Element, _ editor.Block) {
		e.Height(height)
	}}
}

func (p *previewLayout) literal(src string, in parser.Inline) {
	if src[in.Start:in.End] == in.Text {
		return
	}
	lit := in.Text
	for i := in.Start; i < in.End && len(lit) > 0; {
		switch {
		case src[i] == '\\' && i+1 < in.End && src[i+1] >= 33 && src[i+1] <= 126 && strings.ContainsRune("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", rune(src[i+1])) && src[i+1] == lit[0]:
			p.replace(i, i+2, lit[:1])
			i += 2
			lit = lit[1:]
		case src[i] == '&':
			n, decoded := parser.Entity(src[i:in.End])
			if n > 0 && strings.HasPrefix(lit, decoded) {
				p.replace(i, i+n, decoded)
				i += n
				lit = lit[len(decoded):]
				continue
			}
			if lit[0] != '&' {
				return
			}
			i++
			lit = lit[1:]
		default:
			if lit[0] != src[i] {
				return
			}
			i++
			lit = lit[1:]
		}
	}
}

func (p *previewLayout) indexDisplay(src string) {
	var out strings.Builder
	off := 0
	p.segments = p.segments[:0]
	for _, r := range p.replacements {
		if r.Start < off {
			continue
		}
		out.WriteString(src[off:r.Start])
		begin := out.Len()
		if visible, ok := p.readable[r.Start]; ok {
			out.WriteString(visible)
		} else {
			out.WriteString(r.Text)
		}
		p.segments = append(p.segments, displaySegment{r.Start, r.End, begin, out.Len()})
		off = r.End
	}
	out.WriteString(src[off:])
	p.display = out.String()
}

func (p *previewLayout) displayOffset(off int) int {
	i := sort.Search(len(p.segments), func(i int) bool { return p.segments[i].to > off })
	if i < len(p.segments) && off >= p.segments[i].from {
		return p.segments[i].shownFrom
	}
	if i == 0 {
		return off
	}
	last := p.segments[i-1]
	return last.shownTo + off - last.to
}

func (p *previewLayout) sourceOffset(runes int) int {
	off := 0
	for ; off < len(p.display) && runes > 0; runes-- {
		_, n := utf8.DecodeRuneInString(p.display[off:])
		off += n
	}
	i := sort.Search(len(p.segments), func(i int) bool { return p.segments[i].shownTo > off })
	if i < len(p.segments) && off >= p.segments[i].shownFrom {
		return p.segments[i].from
	}
	if i == 0 {
		return off
	}
	last := p.segments[i-1]
	return last.to + off - last.shownTo
}

func (d *Document) prepareView(c *ui.Context) {
	st, p := &d.state, &d.preview
	p.owner = d
	st.NoActiveLine = d.mode == Preview
	st.RenderFindBar = renderFindBar
	st.RenderGoToLine = renderGoToLine
	st.RenderHover = renderHover
	if d.mode == Markdown {
		st.ContextMenu = nil
		st.OnInput = nil
		st.OnHover = nil
		st.Label = "Markdown source"
		st.Font = portrait.Editor.Code.Font(400)
		st.Font.Features = "liga=0, calt=0"

		st.ReadingColumn = editor.ReadingColumn{}
		st.LineBackgrounds = nil
		st.LineNumbers = editor.LineNumbersOn
		if !d.lineNumbers {
			st.LineNumbers = editor.LineNumbersOff
		}
		st.LineHeight = portrait.Editor.Code.LineHeight()
		if st.Projection != nil {
			st.SetReplacements(nil)
			st.SetBlocks(nil)
			st.SetLineStyles(nil)
			st.Projection = nil
			p.applied = false
		}
		return
	}
	st.ContextMenu = func(m *ui.Menu) {
		links := d.previewLinkMenu(c.Services(), m)
		if !d.state.ReadOnly {
			if links {
				m.Separator()
			}
			if m.Item("Add note").Chosen() {
				d.beginNote(true)
			}
		}
	}
	st.OnInput = d.previewInput
	st.OnHover = d.previewHover
	st.Label = "Markdown Preview"
	st.Font = portrait.Editor.Body.Font(400)
	st.LineHeight = portrait.Editor.Body.LineHeight()
	st.LineNumbers = editor.LineNumbersOff
	st.ReadingColumn = editor.ReadingColumn{Width: portrait.Editor.Column, Left: portrait.Editor.GutterLeft, Right: portrait.Editor.GutterRight}
	if d.inlineOnly {
		st.ContextMenu, st.OnInput, st.OnHover = nil, nil, nil
		st.Label = "Table cell"
		st.Font = portrait.Type.Small.Font(400)
		st.LineHeight = portrait.Type.Small.LineHeight()
		st.ReadingColumn = editor.ReadingColumn{}
		version := d.Version()
		if p.applied && !p.dirty && p.version == version {
			return
		}
		if p.dirty || p.document == nil || p.version != version {
			d.buildPreview(st.Buffer)
		}
		st.SetBlocks(nil)
		st.SetReplacements(p.replacements)
		st.SetLineStyles(nil)
		p.applied = true
		d.project(p)
		return
	}
	space, dark := portrait.ActiveSpace()
	if p.applied && !p.dirty && p.version == d.Version() && p.space == space.Name && p.dark == dark {
		return
	}
	if p.dirty || p.document == nil || p.version != d.Version() || p.space != space.Name || p.dark != dark {
		p.space, p.dark = space.Name, dark
		d.buildPreview(st.Buffer)
	}
	st.SetBlocks(p.blocks)
	st.SetReplacements(p.replacements)
	st.SetLineStyles(p.styles)
	p.applied = true
	d.project(p)
}

func (d *Document) buildPreview(buffer *editor.Buffer) {
	d.preview.owner = d
	if d.inlineOnly {
		d.preview.buildInline(buffer)
		return
	}
	d.preview.build(buffer)
}

func (d *Document) project(p *previewLayout) {
	d.state.Projection = &editor.TextProjection{
		Text:         func(a, z int) string { d.refreshProjection(); return p.display[p.displayOffset(a):p.displayOffset(z)] },
		SourceOffset: func(n int) int { d.refreshProjection(); return p.sourceOffset(n) },
		Markdown:     func(a, z int) string { idx := d.sourceIndex(); return idx.raw[idx.rawAtEditor(a):idx.rawAtEditor(z)] },
	}
}

func (d *Document) refreshProjection() {
	if d.preview.document == nil || d.preview.dirty || d.preview.version != d.Version() {
		d.buildPreview(d.state.Buffer)
		d.preview.applied = false
	}
}
