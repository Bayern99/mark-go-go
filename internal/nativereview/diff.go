package nativereview

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var diffLayout = portrait.Resolve(portrait.DefaultSpace, false).Diff

type diffSides struct{ before, after string }

func (s diffSides) known() bool { return s.before != "" || s.after != "" }

type diffMarks struct {
	glyphs string
	eof    bool
	words  []string
}

func (m diffMarks) describe(desc string) string {
	if len(m.words) == 0 {
		return desc
	}
	return desc + "; " + strings.Join(m.words, ", ")
}

func (m *diffMarks) add(glyphs string, word string) {
	m.glyphs += glyphs
	if word != "" {
		m.words = append(m.words, word)
	}
}

func drawDiff(hunks []review.DiffHunk, decisions map[string]review.HunkDecision) {
	drawDiffSidesWithVer(hunks, decisions, nil, diffSides{})
}

func drawDiffSides(hunks []review.DiffHunk, decisions map[string]review.HunkDecision, sides diffSides) {
	drawDiffSidesWithVer(hunks, decisions, nil, sides)
}

func drawDiffSidesWithVer(hunks []review.DiffHunk, decisions map[string]review.HunkDecision, ver *ui.Signal[uint64], sides diffSides) {
	if len(hunks) == 0 {
		ui.Text("No changes.").Style(portrait.Type.UI.Attr(), style.TextColor(style.Palette.Text))
		return
	}
	if decisions != nil && ver == nil {
		ver = ui.NewSignal(uint64(0))
	}
	ui.ScrollView().Style(style.MaxHeight(diffLayout.PanelMax), style.MinHeight(diffLayout.PanelMin)).Label("Document diff").Children(func() {
		ui.Column().Style(style.Gap(8)).Children(func() {
			for i, h := range hunks {
				drawHunk(i, h, decisions, ver, sides)
			}
		})
	})
}

func drawHunk(index int, h review.DiffHunk, decisions map[string]review.HunkDecision, ver *ui.Signal[uint64], sides diffSides) {
	key := h.ID
	if key == "" {
		key = strconv.Itoa(index)
	}
	borderColor := portrait.BorderColorStyle(func(t *portrait.Tokens) style.Color {
		if h.Conflict {
			return t.Colors.Danger
		}
		return t.Colors.Line
	})
	marks := hunkMarks(h.Lines, sides)
	ui.Column().Key(key).Style(
		style.BorderWidth(0.5),
		borderColor,
		style.Radius(diffLayout.Radius),
		style.Overflow(style.Clip),
		portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Paper }),
	).Children(func() {
		ui.Row().Style(
			style.Wrap(true),
			style.Gap(6),
			style.Padding(5, 8),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			portrait.BorderColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Line }),
			style.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			ui.Text(h.Header).Style(
				diffLayout.Range.Attr(),
				portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink3 }),
				style.FontFeatures("tnum"),
			)
			if h.Conflict {
				conflict := "Conflict"
				if h.ConflictReason != "" {
					conflict += ": " + h.ConflictReason
				}
				ui.Text(conflict).Style(
					diffLayout.Conflict.Attr(),
					style.Wrap(true),
					style.FontWeight(500),
					portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Danger }),
				).Role(ui.RoleStatus)
			}
			if decisions != nil {
				hunkButtons(h, decisions, ver)
			}
		})
		ui.Column().Role(ui.RoleGroup).Label("Hunk " + h.Header).Children(func() {
			for i, line := range h.Lines {
				diffLine(i, line, marks[i])
			}
		})
	})
}

func diffLine(index int, line review.DiffLine, marks diffMarks) {
	sigil := " "
	var sigilColor, tint style.Attr
	switch line.Kind {
	case review.DiffLineInsert:
		sigil = "+"
		sigilColor = portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Success })
		tint = portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Diff.Insert })
	case review.DiffLineDelete:
		sigil = "−"
		sigilColor = portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Danger })
		tint = portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Diff.Delete })
	default:
		sigilColor = portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink3 })
		tint = style.Background(style.Transparent)
	}
	number := func(n int) {
		label := ""
		if n > 0 {
			label = strconv.Itoa(n)
		}
		ui.Text(label).Style(
			diffLayout.Lines.Attr(),
			style.Width(diffLayout.NumberWidth),
			style.TextAlign(style.End),
			style.FontFeatures("tnum"),
			portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }),
		).AccessHidden(true)
	}
	desc := "Unchanged, lines " + strconv.Itoa(line.OldLine) + "→" + strconv.Itoa(line.NewLine)
	switch line.Kind {
	case review.DiffLineInsert:
		desc = "Added, line " + strconv.Itoa(line.NewLine)
	case review.DiffLineDelete:
		desc = "Removed, line " + strconv.Itoa(line.OldLine)
	}
	desc = marks.describe(desc)
	ui.Row().Key(index).Style(style.Gap(4), style.Padding(1, 6), tint).Children(func() {
		number(line.OldLine)
		number(line.NewLine)
		ui.Text(sigil).Style(
			diffLayout.Lines.Attr(),
			style.Width(diffLayout.SigilWidth),
			style.TextAlign(style.Center),
			sigilColor,
		).AccessHidden(true)
		content := ui.Text(line.Text).Style(
			diffLayout.Lines.Attr(),
			style.Wrap(true),
			style.Grow(1),
			style.Shrink(1),
			style.MinWidth(0),
			portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink }),
		)
		if line.Text == "" {
			content.Role(ui.RoleText).Label(desc)
		} else {
			content.Selectable().Description(desc)
		}
		if marks.glyphs != "" {
			ui.Text(marks.glyphs).Style(
				diffLayout.Lines.Attr(),
				style.NoShrink(true),
				portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink3 }),
			).AccessHidden(true)
		}
		if marks.eof {
			ui.Text("no newline at end").Style(
				diffLayout.Lines.Attr(),
				style.NoShrink(true),
				portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink3 }),
			).AccessHidden(true)
		}
	})
}

func hunkMarks(lines []review.DiffLine, sides diffSides) []diffMarks {
	marks := make([]diffMarks, len(lines))
	before, after := rawLines(sides.before), rawLines(sides.after)
	for i := 0; i < len(lines); {
		if lines[i].Kind == review.DiffLineContext {
			i++
			continue
		}
		deletes := i
		for i < len(lines) && lines[i].Kind == review.DiffLineDelete {
			i++
		}
		inserts := i
		for i < len(lines) && lines[i].Kind == review.DiffLineInsert {
			i++
		}
		for k := deletes; k < i; k++ {
			marks[k] = textMarks(lines[k].Text)
		}
		if !sides.known() {
			continue
		}
		for k := 0; k < inserts-deletes && k < i-inserts; k++ {
			del, ins := lines[deletes+k], lines[inserts+k]
			deleted, delOK := rawAt(before, del.OldLine-1)
			inserted, insOK := rawAt(after, ins.NewLine-1)
			if !delOK || !insOK {
				continue
			}
			marks[deletes+k], marks[inserts+k] = pairMarks(deleted, inserted)
		}
		for k := deletes; k < i; k++ {
			markEOFEnding(&marks[k], lines[k], before, after)
		}
	}
	return marks
}

func markEOFEnding(m *diffMarks, line review.DiffLine, before, after []string) {
	if m.eof {
		return
	}
	switch line.Kind {
	case review.DiffLineDelete:
		if len(before) > 0 && line.OldLine == len(before) {
			if _, end := splitEnding(before[len(before)-1]); end == "" {
				m.eof = true
				m.add("", "no newline at end of file")
			}
		}
	case review.DiffLineInsert:
		if len(after) > 0 && line.NewLine == len(after) {
			if _, end := splitEnding(after[len(after)-1]); end == "" {
				m.eof = true
				m.add("", "no newline at end of file")
			}
		}
	}
}

func rawLines(text string) []string {
	var out []string
	for text != "" {
		i := strings.IndexAny(text, "\r\n")
		if i < 0 {
			out = append(out, text)
			break
		}
		end := i + 1
		if text[i] == '\r' && end < len(text) && text[end] == '\n' {
			end++
		}
		out = append(out, text[:end])
		text = text[end:]
	}
	return out
}

func rawAt(lines []string, index int) (string, bool) {
	if index < 0 || index >= len(lines) {
		return "", false
	}
	return lines[index], true
}

func splitEnding(raw string) (body, ending string) {
	switch {
	case strings.HasSuffix(raw, "\r\n"):
		return raw[:len(raw)-2], "\r\n"
	case strings.HasSuffix(raw, "\n"):
		return raw[:len(raw)-1], "\n"
	case strings.HasSuffix(raw, "\r"):
		return raw[:len(raw)-1], "\r"
	}
	return raw, ""
}

func pairMarks(deleted, inserted string) (diffMarks, diffMarks) {
	deletedBody, deletedEnd := splitEnding(deleted)
	insertedBody, insertedEnd := splitEnding(inserted)
	if normalizeLine(deletedBody) != normalizeLine(insertedBody) {
		return textMarks(deletedBody), textMarks(insertedBody)
	}
	left, right := whitespaceMarks(deletedBody), whitespaceMarks(insertedBody)
	if deletedLead, insertedLead := leadingRun(deletedBody), leadingRun(insertedBody); deletedLead != insertedLead {
		if deletedLead != "" {
			left.add(runGlyphs(deletedLead), describeRun(deletedLead, "leading"))
		}
		if insertedLead != "" {
			right.add(runGlyphs(insertedLead), describeRun(insertedLead, "leading"))
		}
	}
	if deletedEnd != insertedEnd {
		switch {
		case deletedEnd == "":
			left.eof = true
			left.add("", "no newline at end of file")
			right.add("", "the other side has no newline at the end")
		case insertedEnd == "":
			right.eof = true
			right.add("", "no newline at end of file")
			left.add("", "the other side has no newline at the end")
		}
		if deletedEnd == "\r\n" && insertedEnd == "\n" {
			left.add("␍", "CRLF line ending, the other side uses LF")
		}
		if insertedEnd == "\r\n" && deletedEnd == "\n" {
			right.add("␍", "CRLF line ending, the other side uses LF")
		}
	}
	return left, right
}

func normalizeLine(body string) string {
	body = strings.ReplaceAll(body, "\t", "    ")
	return strings.Trim(body, " ")
}

func leadingRun(body string) string {
	return body[:len(body)-len(strings.TrimLeft(body, " \t"))]
}

func runGlyphs(run string) string {
	glyphs := ""
	for _, r := range run {
		if r == '\t' {
			glyphs += "→"
			continue
		}
		glyphs += "·"
	}
	return glyphs
}

func describeRun(run, where string) string {
	spaces, tabs := strings.Count(run, " "), strings.Count(run, "\t")
	var parts []string
	if spaces > 0 {
		word := "spaces"
		if spaces == 1 {
			word = "space"
		}
		parts = append(parts, fmt.Sprintf("%d %s %s", spaces, where, word))
	}
	if tabs > 0 {
		word := "tabs"
		if tabs == 1 {
			word = "tab"
		}
		parts = append(parts, fmt.Sprintf("%d %s %s", tabs, where, word))
	}
	return strings.Join(parts, " and ")
}

func textMarks(body string) diffMarks {
	var marks diffMarks
	trailing := trailingRun(body)
	if trailing == "" {
		return marks
	}
	marks.add(runGlyphs(trailing), describeRun(trailing, "trailing"))
	return marks
}

func whitespaceMarks(body string) diffMarks {
	marks := textMarks(body)
	if tabs := strings.Count(strings.TrimRight(body, " \t"), "\t"); tabs > 0 {
		word := "tabs"
		if tabs == 1 {
			word = "tab"
		}
		marks.add(strings.Repeat("→", tabs), fmt.Sprintf("%d %s", tabs, word))
	}
	return marks
}

func trailingRun(body string) string {
	trimmed := strings.TrimRight(body, " \t")
	return body[len(trimmed):]
}

func hunkButtons(h review.DiffHunk, decisions map[string]review.HunkDecision, ver *ui.Signal[uint64]) {
	ui.Dynamic(func() {
		_ = ver.Get()
		group := portrait.Group("Hunk actions", func(g *portrait.GroupBuilder) {
			decide(g, "Accept", "Accept hunk", decisions[h.ID] == review.HunkAccepted, h.Conflict, func() {
				decisions[h.ID] = review.HunkAccepted
				ver.Set(ver.Peek() + 1)
			})
			decide(g, "Reject", "Reject hunk", decisions[h.ID] == review.HunkRejected, false, func() {
				decisions[h.ID] = review.HunkRejected
				ver.Set(ver.Peek() + 1)
			})
			if decisions[h.ID] != "" {
				decide(g, "Clear", "Clear choice", false, false, func() {
					delete(decisions, h.ID)
					ver.Set(ver.Peek() + 1)
				})
			}
		})
		group.Style(portrait.SurfaceStyle(func(t *portrait.Tokens) portrait.Surface { return t.Materials.Raised }))
	})
}

func decide(g *portrait.GroupBuilder, title, label string, selected, disabled bool, onClick func()) {
	b := portrait.ButtonWith(title, label, portrait.ButtonSpec{Look: portrait.ActionSecondary, Selected: selected}).Disabled(disabled)
	if disabled {
		b.Style(style.Opacity(0.5))
	}
	if onClick != nil {
		b.OnClick(onClick)
	}
	g.Add(b)
}
