package nativeeditor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

type foldSection struct {
	start, body, end int
	block, next      int
	order            int
	key, title       string
}

func (s foldSection) contains(off, end int) bool {
	return off >= s.start && (off < s.end || (off == s.end && off == end))
}

func (s foldSection) hides(off, documentEnd int) bool {
	return off >= s.body && s.contains(off, documentEnd)
}

func headingBody(snap previewText, b *parser.Block) (body, underline int) {
	last := snap.LineOf(b.End)
	underline = -1
	firstEnd := snap.LineEnd(snap.LineOf(b.Start))
	if last+1 < snap.LineCount() && atxHeadingMarkerEnd(snap.Slice(b.Start, firstEnd)) == 0 {
		marker := "="
		if b.Level == 2 {
			marker = "-"
		}
		mark := strings.TrimSpace(snap.Line(last + 1))
		if mark != "" && strings.Trim(mark, marker) == "" {
			last++
			underline = snap.LineStart(last)
		}
	}
	return snap.LineStart(last + 1), underline
}

func (p *previewLayout) indexFolds(snap previewText) {
	p.sections = p.sections[:0]
	p.visibleSections = p.visibleSections[:0]
	orders := map[string]int{}
	var open []int
	for i := range p.document.Children(0) {
		b := p.document.Block(i)
		if b.Kind != parser.Heading {
			continue
		}
		title := strings.TrimSpace(p.document.Lines(i))
		order := orders[title]
		orders[title]++
		if b.Start < p.frontEnd {
			continue
		}
		for len(open) > 0 {
			previous := &p.sections[open[len(open)-1]]
			if p.document.Block(previous.block).Level < b.Level {
				break
			}
			previous.end = snap.LineStart(snap.LineOf(b.Start))
			previous.next = i
			open = open[:len(open)-1]
		}
		body, _ := headingBody(snap, b)
		open = append(open, len(p.sections))
		p.sections = append(p.sections, foldSection{
			start: b.Start, body: body, end: snap.Len(), block: i, next: p.document.Len(),
			order: order, key: headingKey(b.Level, title, order), title: title,
		})
	}
	sections := p.sections[:0]
	for _, section := range p.sections {
		if section.body < section.end && strings.TrimSpace(snap.Slice(section.body, section.end)) != "" {
			sections = append(sections, section)
		}
	}
	p.sections = sections
}

func (p *previewLayout) heading(snap previewText, i, firstText int, style editor.LineStyle) {
	b := p.document.Block(i)
	p.replace(b.Start, firstText, "")
	n := sort.Search(len(p.sections), func(j int) bool { return p.sections[j].block >= i })
	if n == len(p.sections) || p.sections[n].block != i {
		return
	}
	section := p.sections[n]
	p.visibleSections = append(p.visibleSections, section)
	folded := p.owner.folded[section.key]
	action := "Fold "
	if folded {
		action = "Expand "
		p.foldUntil = section.end
		p.replace(section.body, section.end, "")
		p.hiddenRanges = append(p.hiddenRanges, [2]int{section.body, section.end})
	}
	headingLine := snap.LineOf(b.Start)
	lineStart, lineEnd := snap.LineStart(headingLine), snap.LineEnd(headingLine)
	label := action + section.title
	leading := style.LineHeight * style.Font.Size
	mark := foldMarkSize(style.Font.Size)
	owner := p.owner
	p.blocks = append(p.blocks, editor.Block{
		Line: headingLine, Above: true, Height: portrait.Hairline, Interactive: true,
		Content: func(e ui.Element, _ editor.Block) {
			c := ui.Current()
			e.Style(mygostyle.Height(portrait.Hairline)).Children(func() {
				hovered := ui.NewSignal(false)
				pressed := ui.NewSignal(false)
				focused := ui.NewSignal(false)
				btn := ui.ButtonBase().Style(
					mygostyle.Position(mygostyle.Absolute),
					mygostyle.Left(-foldToggleSize-foldToggleGap),
					mygostyle.Top((leading-foldToggleSize)/2),
					mygostyle.Width(foldToggleSize),
					mygostyle.Height(foldToggleSize),
					mygostyle.Radius(portrait.Radii.S),
					mygostyle.Align(mygostyle.Center),
					mygostyle.Justify(mygostyle.Center),
				).Label(label).KeepFocus()
				btn.OnHover(func(in bool) { hovered.Set(in) }).
					OnPress(func(down bool) { pressed.Set(down) }).
					OnFocus(func(in bool) { focused.Set(in) })
				if p.foldFocusKey == section.key {
					p.foldFocusKey = ""
					btn.AutoFocus()
				}
				portrait.Tooltip(btn, label)
				portrait.Press(btn, portrait.Quiet)
				var markBox ui.Element
				btn.Children(func() {
					markBox = ui.Box().Style(
						mygostyle.Width(mark),
						mygostyle.Height(mark),
						mygostyle.NoShrink(true),
						mygostyle.Opacity(func() float32 {
							selection := owner.state.Selection()
							onHeading := (selection.Anchor == selection.Head && selection.Start() <= lineEnd && selection.End() >= lineStart) ||
								(selection.Start() >= lineStart && selection.End() <= lineEnd)
							if folded || hovered.Get() || pressed.Get() || (focused.Get() && btn.FocusVisible()) || !c.Preferences().Hover() || onHeading {
								return 1
							}
							return 0
						}),
					).AccessHidden(true).Draw(func(p *ui.Painter, r ui.Rect) {
						tok := portrait.TokensIn(p)
						ink := tok.Colors.Ink3
						if hovered.Peek() || pressed.Peek() {
							ink = tok.Colors.Ink
						}
						drawFoldMark(p, r, folded, ink)
					})
				})
				ui.Watch(func() bool {
					return hovered.Get() || pressed.Get()
				}, func(_, _ bool) {
					if markBox.Valid() {
						markBox.Repaint()
					}
				})
				btn.OnClick(func() {
					if focused.Peek() {
						p.foldFocusKey = section.key
					}
					p.toggleFold(section)
					owner.bump()
				})
			})
		},
	})
}

var foldToggleSize, foldToggleGap = portrait.Sizes.Compact, portrait.Hairline * 4

func foldMarkSize(fontSize float32) float32 {
	return 4.5 + fontSize*0.2
}

func drawFoldMark(p *ui.Painter, r ui.Rect, folded bool, ink mygostyle.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	long, short := r.W*0.86, r.W*0.62
	var mark ui.Path
	if folded {
		mark.MoveTo(cx-short*0.42, cy-long/2).LineTo(cx+short*0.58, cy).LineTo(cx-short*0.42, cy+long/2).Close()
	} else {
		mark.MoveTo(cx-long/2, cy-short*0.42).LineTo(cx+long/2, cy-short*0.42).LineTo(cx, cy+short*0.58).Close()
	}
	mark.Join(ui.RoundJoin)
	p.FillPath(&mark, ink)
	p.StrokePath(&mark, r.W*0.16, ink)
}

func (p *previewLayout) toggleFold(section foldSection) {
	d := p.owner
	folded := !d.folded[section.key]
	if folded {
		if d.folded == nil {
			d.folded = make(map[string]bool)
		}
		d.folded[section.key] = true
		end := d.state.Buffer.Len()
		selections := d.state.Selections()
		moved := false
		for i, sel := range selections {
			if section.contains(sel.Anchor, end) || section.contains(sel.Head, end) || (sel.Start() < section.start && sel.End() >= section.end) {
				landed := editor.Selection{Anchor: section.start, Head: section.start}
				moved = moved || landed != sel
				selections[i] = landed
			}
		}
		if moved {
			d.state.SetSelections(selections...)
		}
	} else {
		delete(d.folded, section.key)
	}
	p.dirty = true
	p.saveFolds()
}

func (d *Document) previewInput(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputKeyDown {
		return false
	}
	erase := ev.Mods == 0 && (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete)
	foldShortcut := ev.Mods == ui.Cmd|ui.Alt && (ev.Key == ui.KeyLeft || ev.Key == ui.KeyRight)
	if !erase && !foldShortcut {
		return false
	}
	d.refreshProjection()
	selection := d.state.Selection()
	if erase && (!selection.Empty() || len(d.state.Selections()) != 1) {
		return false
	}
	off := selection.Head
	end := d.state.Buffer.Len()
	for i := len(d.preview.visibleSections) - 1; i >= 0; i-- {
		section := d.preview.visibleSections[i]
		folded := d.folded[section.key]
		if folded && erase && ((ev.Key == ui.KeyBackspace && off == section.end) || (ev.Key == ui.KeyDelete && off == section.body)) {
			d.preview.toggleFold(section)
			d.bump()
			return true
		}
		if foldShortcut && (ev.Key == ui.KeyLeft || folded) && section.contains(off, end) {
			d.preview.toggleFold(section)
			d.bump()
			return true
		}
	}
	return false
}

func (p *previewLayout) footnote(in parser.Inline) {
	at, ok := p.document.Footnote(in.Text)
	if !ok {
		return
	}
	r := len(p.refs[in.Text])
	p.refs[in.Text] = append(p.refs[in.Text], in.Start)
	label := fmt.Sprintf("Read footnote %s, reference %d", in.Text, r+1)
	shown := "[" + in.Text + "]"
	p.reading(in.Start, shown)
	target := p.document.Block(at).Start
	owner := p.owner
	p.replacements = append(p.replacements, editor.Replacement{
		Start: p.at(in.Start), End: p.at(in.End), Width: max(18, float32(len(shown))*7), Interactive: true, Label: label,
		Content: func(e ui.Element, _ editor.Replacement) {
			e.Children(func() {
				ref := ui.ButtonBase().Label(label).KeepFocus().Style(mygostyle.Padding(0, 2), mygostyle.Align(mygostyle.Center))
				ref.Children(func() {
					portrait.Type.Meta.Apply(ui.Text(shown)).Style(
						mygostyle.FontFeatures("tnum"),
						portrait.ColorStyle(func(tok *portrait.Tokens) mygostyle.Color { return tok.Colors.Accent }),
					)
				})
				ref.OnClick(func() {
					if owner.returns == nil {
						owner.returns = map[string]int{}
					}
					owner.returns[in.Text] = r
					owner.jump(target)
					owner.bump()
				})
			})
		},
	})
}

func (p *previewLayout) returnTo(label string) {
	refs := p.refs[label]
	if len(refs) > 0 {
		p.owner.jump(refs[min(len(refs)-1, p.owner.returns[label])])
	}
}

func (d *Document) jump(off int) {
	d.state.Select(off, off)
	d.state.ScrollTo(d.state.Buffer.Pos(off).Line)
	d.refocus = true
}
