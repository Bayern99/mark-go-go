package nativeeditor

import (
	"strings"
	"time"

	"github.com/Bayern99/mark-go-go/internal/markdown/svgfigure"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

type blockImage struct {
	svg    *ui.SVG
	reason string
}

type blockDraft struct {
	rev                      uint64
	start, end, anchor       int
	original, text, kind     string
	textSig                  *ui.Signal[string]
	errSig                   *ui.Signal[error]
	focus, focused, keyboard bool
	err                      error
	prefix, suffix           string
}

func (d *Document) renderImage(kind, body string) blockImage {
	key := kind + "\x00" + body
	if img, ok := d.artwork[key]; ok {
		return img
	}
	var svg []byte
	var err error
	switch kind {
	case "Mermaid":
		svg, err = svgfigure.RenderMermaidSVG(body)
	default:
		var output string
		display, size := false, 16
		if kind != "inline math" {
			display, size = true, 22
		}
		output, err = svgfigure.RenderMathSVG(body, display, size)
		svg = []byte(output)
	}
	img := blockImage{}
	if err == nil {
		img.svg, err = ui.ParseSVG(svg)
	}
	if err != nil {
		img.reason = err.Error()
	}
	if len(d.artwork) >= 128 || d.artwork == nil {
		d.artwork = map[string]blockImage{}
	}
	d.artwork[key] = img
	return img
}

func (p *previewLayout) inlineMath(in parser.Inline) {
	img := p.owner.renderImage("inline math", in.Text)
	if img.svg == nil {
		return
	}
	w, h := img.svg.Size()
	width := min(w, 280) * min(float32(1), 25/max(1, h))
	height := min(25, h)
	p.reading(in.Start, in.Text)
	p.replacements = append(p.replacements, editor.Replacement{
		Start: p.at(in.Start), End: p.at(in.End), Width: width, Label: in.Text,
		Content: func(e ui.Element, _ editor.Replacement) {
			e.Children(func() {
				ui.Image(img.svg).Style(style.Width(width), style.Height(height)).Label(in.Text)
			})
		},
	})
}

func (p *previewLayout) special(snap previewText, i int) bool {
	b := p.document.Block(i)
	kind, body, detail := "", "", ""
	switch b.Kind {
	case parser.MathBlock:
		kind = "math"
		body = strings.TrimSuffix(p.document.Lines(i), "\n")
	case parser.CodeBlock:
		if ordinaryCodeLines(b) {
			return false
		}
		kind = "code"
		if strings.EqualFold(b.Language(), "mermaid") {
			kind = "Mermaid"
		}
		body = strings.TrimSuffix(p.document.Lines(i), "\n")
	case parser.FootnoteDefinition:
		kind = "footnote"
		body = snap.Slice(b.Start, b.End)
		_, body, _ = strings.Cut(body, "]:")
		body = strings.TrimSpace(body)
	case parser.HTMLBlock:
		kind = "HTML"
		body = snap.Slice(b.Start, b.End)
		if _, value, ok := readNote(body); ok {
			kind = "note"
			body = value
		}
	case parser.Quote:
		if b.Alert == parser.NoAlert {
			return false
		}
		kind = b.Alert.String() + " alert"
		body = strings.TrimSpace(snap.Slice(b.Start, b.End))
		lines := strings.Split(body, "\n")
		if len(lines) > 0 {
			lines[0] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(lines[0], ">")), "[!"+strings.ToUpper(b.Alert.String())+"]"))
		}
		for n := 1; n < len(lines); n++ {
			lines[n] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[n]), ">"))
		}
		body = strings.TrimSpace(strings.Join(lines, "\n"))
	default:
		return false
	}
	label := kind
	if b.Kind == parser.FootnoteDefinition {
		label = b.Label()
	}
	if kind == "code" && b.Language() != "" {
		label = b.Language()
		detail = strings.TrimSpace(strings.TrimPrefix(b.Info(), b.Language()))
	}
	p.specialBlock(snap, b.Start, b.End, kind, label, detail, body)
	return true
}

func (p *previewLayout) codeBlock(snap previewText, i int) {
	tok := p.activeTokens()
	edTok := p.activeEditorTokens()
	b := p.document.Block(i)
	body := strings.TrimSuffix(p.document.Lines(i), "\n")
	firstLine := snap.LineOf(b.Start)
	lastLine := snap.LineOf(max(b.End-1, b.Start))
	if b.Fenced {
		p.hideFenceLine(snap, firstLine)
		if !b.Open && lastLine > firstLine {
			p.hideFenceLine(snap, lastLine)
		}
	}

	for line := range p.document.LineCount(i) {
		_, start := p.document.Line(i, line)
		p.styles = append(p.styles, editor.LineStyle{
			Line:       snap.LineOf(start),
			Font:       portrait.Type.Code.Font(400),
			LineHeight: portrait.Type.Code.LineHeight(),
			Left:       codePanelInset,
			Right:      codePanelInset,
		})
	}

	label := b.Language()
	if label == "" {
		label = "Code"
	}
	headerLine := firstLine
	if b.Fenced && firstLine < lastLine {
		headerLine++
	}
	if n := p.document.LineCount(i); n > 0 {
		_, last := p.document.Line(i, n-1)
		lastCodeLine := snap.LineOf(last)
		p.backgrounds = append(p.backgrounds, editor.LineBackground{
			First: headerLine, Last: lastCodeLine,
			Color: tok.Colors.Code, Radius: portrait.Radii.M,
			Stroke: 0.5, StrokeColor: tok.Colors.Line,
			ReadingColumn: true,
			PaddingTop:    codeHeaderHeight, PaddingBottom: edTok.CodeBlockBottom,
		})
		p.blocks = append(p.blocks, verticalSpace(lastCodeLine, edTok.CodeBlockBottom, false))
	}
	p.blocks = append(p.blocks, editor.Block{
		Line:        headerLine,
		Above:       true,
		Height:      codeHeaderHeight,
		Interactive: true,
		Label:       "Code block: " + label,
		Content:     codeHeader(label, body),
	})
}

func (p *previewLayout) hideFenceLine(snap previewText, line int) {
	start, end := snap.LineStart(line), snap.LineEnd(line)
	if end < snap.Len() && snap.Slice(end, end+1) == "\n" {
		end++
	}
	p.replace(start, end, "")
}

const (
	codeHeaderHeight = 30
	codePanelInset   = 16
)

func codeHeader(label, body string) func(ui.Element, editor.Block) {
	return func(e ui.Element, _ editor.Block) {
		hovered := ui.NewSignal(false)
		e.OnHover(func(in bool) { hovered.Set(in) })
		e.Style(style.Height(codeHeaderHeight), style.Padding(0, codePanelInset)).Children(func() {
			ui.Row().Style(style.Height(codeHeaderHeight), style.Align(style.Center), style.Gap(8)).Children(func() {
				codeKicker(label, portrait.ColorStyle(func(tok *portrait.Tokens) style.Color { return tok.Colors.Ink3 }))
				ui.Spacer()
				copyButton(body, e, hovered)
			})
		})
	}
}

func copyButton(body string, owner ui.Element, ownerHovered *ui.Signal[bool]) {
	c := ui.Current()
	focused := ui.NewSignal(false)
	b := ui.ButtonBase().Key("copy").Label("Copy code").KeepFocus().Style(
		style.Width(portrait.Sizes.Compact),
		style.Height(portrait.Sizes.Compact),
		style.Radius(portrait.Radii.S),
		style.Align(style.Center),
		style.Justify(style.Center),
	)
	b.OnFocus(func(in bool) { focused.Set(in) })
	if owner.Valid() {
		portrait.Reveal(b, func() bool {
			return (ownerHovered != nil && ownerHovered.Get()) || owner.FocusWithin() || (focused.Get() && b.FocusVisible()) || !c.Preferences().Hover()
		})
	}
	portrait.Tooltip(b, "Copy code")
	ink := portrait.Press(b, portrait.Quiet)
	copied := ui.NewSignal(false)
	var cancelTimer func()
	ui.OnCleanup(func() {
		if cancelTimer != nil {
			cancelTimer()
		}
	})
	b.OnClick(func() {
		if body == "" {
			return
		}
		c.WriteClipboardThen(body, func(err error) {
			if err != nil {
				return
			}
			copied.Set(true)
			tok := ui.Untrack(func() *portrait.Tokens { return portrait.TokensOf(c) })
			portrait.Notify(portrait.ToastSpec{ID: "copy", Tone: tok.Tones.Success, Title: "Copied"})
			if cancelTimer != nil {
				cancelTimer()
			}
			cancelTimer = c.After(copiedFor, func() {
				copied.Set(false)
			})
		})
	})
	b.Children(func() {
		ui.Show(copied, func() {
			ui.Box().Key("check").Style(
				style.Enter(style.Opacity(0.25), style.Scale(0.76)),
				style.Dynamic(func() style.Attr {
					tr := portrait.TransitionFor(c, false, ui.Transition{
						Animation: ui.Animation{Duration: portrait.Motion.Morph, Ease: portrait.Motion.EaseOut.Easing()},
						Colors:    true,
						Opacity:   true,
						Pose:      true,
					})
					return ui.Animate(&tr)
				}),
			).Children(func() {
				portrait.Glyph(portrait.IconCheck, portrait.IconSizes.S, style.Palette.Success)
			})
		})
		ui.Show(func() bool { return !copied.Get() }, func() {
			portrait.Glyph(portrait.IconCopy, portrait.IconSizes.S, ink)
		})
	})
}

const copiedFor = 1200 * time.Millisecond

func kicker(label string, ink style.Attr) ui.Element {
	return codeKicker(strings.ToUpper(label), ink)
}

func codeKicker(label string, ink style.Attr) ui.Element {
	return portrait.Type.Meta.Apply(ui.Text(label)).Style(
		style.FontWeight(500),
		style.LetterSpacing(0.04*portrait.Type.Meta.Size),
		ink,
		style.MaxLines(1),
		style.Ellipsis("…"),
	)
}

type blockLook struct {
	fill, ink, kickerInk style.Color
	icon                 portrait.Icon
	rim, stripes         bool
	padY, padX           float32
	text                 portrait.TypeStyle
}

func lookOf(tok *portrait.Tokens, edTok portrait.EditorTokens, kind string) blockLook {
	paper := blockLook{
		fill: tok.Colors.Code, ink: tok.Colors.Ink, kickerInk: tok.Colors.Ink3,
		rim: true, padY: edTok.BlockPadY, padX: edTok.BlockPadX, text: edTok.Code,
	}
	switch kind = strings.ToLower(kind); kind {
	case "note alert", "tip alert", "important alert", "warning alert", "caution alert":
		l := blockLook{
			fill: tok.Colors.NoteSoft, ink: tok.Colors.Ink, kickerInk: tok.Colors.Note,
			padY: edTok.BlockPadY, padX: edTok.BlockPadX, text: edTok.Body,
		}
		switch kind {
		case "note alert":
			l.icon = portrait.IconNote
		case "tip alert":
			l.icon, l.fill, l.kickerInk = portrait.IconLightbulb, tok.Colors.TipSoft, tok.Colors.Tip
		case "important alert":
			l.icon, l.fill, l.kickerInk = portrait.IconInfo, tok.Colors.ImportantSoft, tok.Colors.Important
		case "warning alert":
			l.icon, l.fill, l.kickerInk = portrait.IconWarning, tok.Colors.WarningSoft, tok.Colors.Warning
		case "caution alert":
			l.icon, l.fill, l.kickerInk = portrait.IconWarningOctagon, tok.Colors.CautionSoft, tok.Colors.Caution
		}
		return l
	case "note":
		return blockLook{
			fill: tok.Colors.Fill, ink: tok.Colors.Ink2, kickerInk: tok.Colors.Accent,
			icon: portrait.IconNote, padY: edTok.BlockPadY, padX: edTok.BlockPadX, text: portrait.Type.Small,
		}
	case "footnote":
		return blockLook{
			fill: tok.Colors.Fill, ink: tok.Colors.Ink2, kickerInk: tok.Colors.Accent,
			padY: edTok.BlockPadY, padX: edTok.BlockPadX, text: portrait.Type.Small,
		}
	case "html", "frontmatter", "reference definition":
		paper.fill, paper.stripes, paper.ink = style.Transparent, true, tok.Colors.Ink2
		if kind == "frontmatter" {
			paper.stripes, paper.text = false, portrait.Type.Control
		}
		return paper
	}
	return paper
}

func (l blockLook) attr(tok *portrait.Tokens, edTok portrait.EditorTokens) style.Attr {
	attrs := []style.Attr{
		style.Radius(edTok.BlockRadius),
		style.Padding(l.padY, l.padX),
		style.Gap(4),
		style.Overflow(style.Clip),
	}
	if l.fill.A > 0 {
		attrs = append(attrs, style.Background(l.fill))
	}
	if l.stripes {
		attrs = append(attrs, ui.GradientFill(ui.Stripes{Color: tok.Colors.Fill, Width: 1, Gap: 6, Angle: 135}))
	}
	if l.rim {
		attrs = append(attrs, style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 0.5, Color: tok.Colors.Line, Inset: true}))
	}
	return style.Of(attrs...)
}

func (p *previewLayout) specialBlock(snap previewText, start, end int, kind, label, detail, body string) {
	d := p.owner
	if d.draft != nil && d.draft.anchor == start && d.draft.kind == kind {
		p.draftAnchored = true
	}
	edTok := p.activeEditorTokens()
	rawSlice := snap.Slice(start, end)
	startLine := snap.LineOf(start)
	endLine := snap.LineOf(max(start, end-1))
	startCol := start - snap.LineStart(startLine)
	endTail := snap.LineEnd(endLine) - end
	resolveRange := func() (editor.Snapshot, int, int, bool) {
		curSnap := d.state.Buffer.Snapshot()
		if endLine >= curSnap.LineCount() {
			return curSnap, 0, 0, false
		}
		curStart := curSnap.LineStart(startLine) + startCol
		curEnd := curSnap.LineEnd(endLine) - endTail
		if curStart < 0 || curEnd < curStart || curEnd > curSnap.Len() || curSnap.Slice(curStart, curEnd) != rawSlice {
			return curSnap, 0, 0, false
		}
		return curSnap, curStart, curEnd, true
	}
	p.standIn(snap, start, end, body, editor.Block{
		Label: label + " block", Height: 80,
		Content: func(e ui.Element, _ editor.Block) {
			hovered := ui.NewSignal(false)
			e.OnHover(func(in bool) { hovered.Set(in) })
			e.Children(func() {
				frame := ui.Column().Style(
					style.Width(style.Fill),
					portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
						return lookOf(tok, edTok, kind).attr(tok, edTok)
					}),
				)
				frame.Children(func() {
					ui.Dynamic(func() {
						_ = d.draftSig.Get()
						if draft := d.draft; draft != nil && draft.kind == kind {
							if _, curStart, _, ok := resolveRange(); (ok && draft.anchor == curStart) || draft.anchor == start {
								d.drawDraft(draft)
								return
							}
						}
						tok := portrait.CurrentTokens()
						look := lookOf(tok, edTok, kind)
						var art blockImage
						if kind == "math" || kind == "Mermaid" {
							art = d.renderImage(kind, body)
						}
						heading := func() {
							ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
								if look.icon.Glyph != "" {
									portrait.Glyph(look.icon, portrait.IconSizes.S, look.kickerInk)
								}
								name := strings.TrimSuffix(label, " alert")
								kickerForKind := kicker
								if kind == "code" {
									kickerForKind = codeKicker
								}
								k := kickerForKind(name, style.TextColor(look.kickerInk))
								if look.icon.Glyph != "" {
									k.Style(style.FontWeight(600), style.LetterSpacing(0.07*portrait.Type.Meta.Size))
								}
								if detail != "" {
									portrait.Type.Meta.In(portrait.FontMono).Apply(ui.Text(detail)).Style(style.TextColor(tok.Colors.Ink3))
								}
								ui.Spacer()
								d.blockActions(e, hovered, resolveRange, kind, label)
							})
						}
						switch {
						case art.reason != "":
							heading()
							portrait.Type.Meta.Apply(ui.Text(label+" could not render: "+art.reason)).Role(ui.RoleAlert).Style(style.TextColor(tok.Colors.Danger), style.Wrap(true))
							portrait.Type.Code.Apply(ui.Text(rawSlice)).Style(style.TextColor(tok.Colors.Ink), style.Wrap(true))
						case art.svg != nil:
							heading()
							w, h := art.svg.Size()
							scale := min(float32(1), 600/max(1, w), 360/max(1, h))
							imgW, imgH := max(1, w*scale), max(1, h*scale)
							name := "Typeset equation"
							if kind == "Mermaid" {
								name = "Mermaid diagram"
							}
							ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(4, 2)).Children(func() {
								ui.Image(art.svg).Style(style.Width(imgW), style.Height(imgH)).Label(name).Tooltip(body)
							})
						case kind == "frontmatter":
							heading()
							frontmatterRows(body)
						case kind == "code":
							heading()
							look.text.Apply(ui.Text(body)).Style(style.TextColor(look.ink), style.Wrap(true)).PreserveSpaces().Selectable()
						case kind == "footnote" || kind == "note":
							ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start)).Children(func() {
								if kind == "note" {
									portrait.Glyph(look.icon, portrait.IconSizes.M, look.kickerInk).Style(style.Margin(3, 0, 0, 0))
								} else {
									portrait.Type.Meta.Apply(ui.Text(label)).Style(style.FontFeatures("tnum"), style.TextColor(look.kickerInk), style.Margin(3, 0, 0, 0))
								}
								look.text.Apply(ui.Text(body)).Style(style.TextColor(look.ink), style.Wrap(true), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Selectable()
								d.blockActions(e, hovered, resolveRange, kind, label)
							})
						default:
							heading()
							look.text.Apply(ui.Text(body)).Style(style.TextColor(look.ink), style.Wrap(true)).Selectable()
						}
					})
				})
			})
		},
	})
}

func (d *Document) blockActions(block ui.Element, hovered *ui.Signal[bool], resolveRange func() (editor.Snapshot, int, int, bool), kind, label string) {
	c := ui.Current()
	row := portrait.RevealFor(ui.Row().Style(style.Gap(4), style.Align(style.Center)), func() bool {
		return hovered.Get() || block.FocusWithin()
	})
	row.Children(func() {
		if kind == "footnote" {
			smallButton("Return to reference "+label, "Return to reference "+label).OnClick(func() {
				d.preview.returnTo(label)
				d.bump()
			})
		}
		if kind == "note" && !d.state.ReadOnly && !d.isReadMode() {
			portrait.ButtonWith("Delete note", "Delete note", portrait.ButtonSpec{
				Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, DangerText: true,
			}).OnClick(func() {
				if curSnap, curStart, curEnd, ok := resolveRange(); ok {
					d.deleteNote(curSnap, curStart, curEnd)
					d.bump()
				}
			})
		}
		if !d.state.ReadOnly && !d.isReadMode() {
			smallButton("Edit", "Edit "+kind).OnClick(func() {
				if _, curStart, curEnd, ok := resolveRange(); ok {
					d.openDraft(curStart, curEnd, kind, c.KeyboardInput())
					d.bumpDraft()
				}
			})
		}
	})
}

func smallButton(title, label string) ui.Element {
	return portrait.ButtonWith(title, label, portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact})
}

func (d *Document) openDraft(start, end int, kind string, keyboard bool) {
	if d.isReadMode() {
		return
	}
	idx := d.sourceIndex()
	a, z := idx.rawAtEditor(start), idx.rawAtEditor(end)
	src := idx.raw[a:z]
	text := normalizeLines(src)
	if kind == "note" {
		_, text, _ = readNote(src)
	}
	d.draft = &blockDraft{
		rev:      d.Version(),
		anchor:   start,
		start:    a,
		end:      z,
		original: src,
		text:     text,
		textSig:  ui.NewSignal(text),
		errSig:   ui.NewSignal[error](nil),
		kind:     kind,
		focus:    true,
		keyboard: keyboard,
	}
}

func normalizeLines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func preserveLines(raw, next string) string {
	var endings []string
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\r' && raw[i] != '\n' {
			continue
		}
		a := i
		if raw[i] == '\r' && i+1 < len(raw) && raw[i+1] == '\n' {
			i++
		}
		endings = append(endings, raw[a:i+1])
	}
	lines := strings.Split(normalizeLines(next), "\n")
	var out strings.Builder
	for i, line := range lines {
		if i > 0 {
			ending := "\n"
			if len(endings) > 0 {
				ending = endings[min(i-1, len(endings)-1)]
			}
			out.WriteString(ending)
		}
		out.WriteString(line)
	}
	return out.String()
}

func (d *Document) drawDraft(draft *blockDraft) {
	tr := portrait.Transition(draft.keyboard, ui.Transition{
		Animation: ui.Animation{Duration: portrait.Motion.Expand, Ease: portrait.Motion.EaseOut.Easing()},
		Colors:    true,
		Opacity:   true,
		Pose:      true,
	})
	ui.Column().Key("composer").Style(
		style.Width(style.Fill),
		style.Enter(style.Y(-3), style.Opacity(0)),
		ui.Animate(&tr),
	).Children(func() {
		d.composer(draft)
	})
}

func (d *Document) composer(draft *blockDraft) {
	c := ui.Current()
	if draft.textSig == nil {
		draft.textSig = ui.NewSignal(draft.text)
	}
	if draft.errSig == nil {
		draft.errSig = ui.NewSignal(draft.err)
	}
	name := "Markdown block editor"
	if draft.kind == "link" {
		name = "Link destination"
	} else if draft.kind == "note" || draft.kind == "new note" {
		name = "Note"
	}
	var entry ui.Element
	var isComposing func() bool
	if draft.kind == "link" {
		field := portrait.TextField(draft.textSig, portrait.FieldSpec{Label: name, Placeholder: "Link destination"})
		field.Frame().Style(style.Width(style.Fill), style.MinWidth(portrait.Form.PopupMenuMin))
		in := field.Input()
		entry = in.Element
		isComposing = in.Composing
	} else {
		kind := strings.ToLower(draft.kind)
		mono := kind == "code" || kind == "html" || kind == "frontmatter"
		area := portrait.TextArea(draft.textSig, portrait.AreaSpec{Label: name, Placeholder: name, Rows: 4, Mono: mono})
		entry = area.Element
		isComposing = area.Composing
	}
	if draft.focus || draft.focused {
		entry.AutoFocus()
		draft.focus = false
	}
	entry.OnFocus(func(in bool) {
		draft.focused = in
	})
	requiresText := draft.kind == "link" || draft.kind == "note" || draft.kind == "new note"
	canSave := func() bool {
		if d.state.ReadOnly || d.isReadMode() || isComposing() {
			return false
		}
		if requiresText && strings.TrimSpace(draft.textSig.Get()) == "" {
			return false
		}
		return true
	}
	canSavePeek := func() bool {
		if d.state.ReadOnly || d.isReadMode() || isComposing() {
			return false
		}
		if requiresText && strings.TrimSpace(draft.textSig.Peek()) == "" {
			return false
		}
		return true
	}
	doCancel := func() {
		if isComposing() {
			return
		}
		d.draft = nil
		d.preview.dirty = true
		d.refocus = true
		d.bumpDraft()
		d.bump()
	}
	doSave := func() {
		if !canSavePeek() {
			return
		}
		draft.text = draft.textSig.Peek()
		next := preserveLines(draft.original, draft.text)
		if draft.kind == "note" || draft.kind == "new note" {
			head, _, ok := readNote(draft.original)
			if !ok {
				head = "<!-- note:"
			}
			next = head + " " + escapeNoteEnd.ReplaceAllString(strings.TrimSpace(next), `--\${1}${2}>`) + " -->"
			if draft.kind == "new note" {
				next = draft.prefix + next + draft.suffix
			}
		}
		err := d.Apply(draft.rev, draft.start, draft.end, draft.original, next)
		draft.err = err
		draft.errSig.Set(err)
		if err == nil {
			d.draft = nil
			d.refocus = true
			d.bumpDraft()
			d.bump()
		} else {
			d.state.Refresh()
		}
	}
	entry.OnShortcut(ui.Cmd, ui.KeyEnter, doSave).OnShortcut(0, ui.KeyEscape, doCancel)
	ui.Row().Style(style.Gap(6), style.Margin(8, 0, 0, 0), style.Justify(style.End)).Children(func() {
		portrait.SecondaryButton("Cancel", "Cancel").OnClick(doCancel)
		portrait.PrimaryButton("Save", "Save").Disabled(func() bool { return !canSave() }).OnClick(doSave)
	})
	ui.Show(func() bool { return draft.errSig.Get() != nil }, func() {
		ui.Dynamic(func() {
			err := draft.errSig.Get()
			if err != nil {
				portrait.Alert(portrait.TokensOf(c).Tones.Danger, "Unable to save block", err.Error())
			}
		})
	})
}
