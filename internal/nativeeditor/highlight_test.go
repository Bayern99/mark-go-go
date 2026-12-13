package nativeeditor

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestMarkdownHighlighterUsesParsedCodeSpans(t *testing.T) {
	for _, source := range []string{
		"", "No code", "An unmatched `delimiter", "An escaped \\`delimiter`",
		"Hello **world** with `iW`.", "# Heading `iW`", "- List `iW`",
		"| Cell |\n| --- |\n| `iW` |", "**Strong `iW`**", "[Link `iW`](https://example.com)",
		"Code `` iW ` iW ``", "Code `iW\niW`",
	} {
		t.Run(source, func(t *testing.T) {
			buffer := editor.NewBuffer(source)
			h := newMarkdownHighlighter(buffer.Snapshot(), nil)
			h.Highlight(buffer.LineCount()-1, time.Second)
			for line := 0; line < buffer.LineCount(); line++ {
				text := buffer.Snapshot().Line(line)
				tokens, _ := h.Tokens(line, text, nil)
				start := 0
				for _, token := range tokens {
					if token.End < start || token.End > len(text) {
						t.Fatalf("invalid token range %d..%d for %q", start, token.End, text)
					}
					part := text[start:token.End]
					if strings.Contains(part, "iW") && token.Kind != editor.TokenCode {
						t.Fatalf("code %q has token kind %v", part, token.Kind)
					}
					if !strings.Contains(source, "iW") && token.Kind == editor.TokenCode {
						t.Fatalf("non-code %q has code styling", part)
					}
					start = token.End
				}
			}
		})
	}
}

func TestMarkdownHighlighterSeparatesATXMarkersFromBoldTitles(t *testing.T) {
	for _, source := range []string{"# Heading", "## Heading", "### Heading", "###### Heading"} {
		t.Run(source, func(t *testing.T) {
			buffer := editor.NewBuffer(source)
			h := newMarkdownHighlighter(buffer.Snapshot(), nil)
			h.Highlight(0, time.Second)
			tokens, _ := h.Tokens(0, source, nil)
			if len(tokens) != 2 {
				t.Fatalf("heading tokens = %+v, want separate marker and title", tokens)
			}
			marker := source[:strings.Index(source, " ")]
			if tokens[0].End != len(marker) || tokens[0].Kind != editor.TokenPunctuation {
				t.Errorf("marker token = %+v, want %q as punctuation", tokens[0], marker)
			}
			if tokens[1].End != len(source) || tokens[1].Kind != editor.TokenHeading || source[tokens[0].End:] != " Heading" {
				t.Errorf("title token = %+v, want bold heading text", tokens[1])
			}
		})
	}
	theme := documentTheme(&ui.Theme{}, Markdown)
	if !theme.Tokens[editor.TokenHeading].Bold || theme.Tokens[editor.TokenPunctuation].Bold {
		t.Fatal("heading title and marker do not have distinct font weights")
	}
}

func TestPreviewInlineCodeUsesPortraitFontAndPreservesBytes(t *testing.T) {
	font, err := os.ReadFile(filepath.Join("..", "portrait", "fonts", "ibm-plex-mono-400-normal.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ui.RegisterFont(font, "IBM Plex Mono"); err != nil {
		t.Fatal(err)
	}
	const source = "# Heading `iW`\r\n\r\nHello **world** with `iW`.\n\n- List `iW`\r\n\r\n| Cell |\n| --- |\n| `iW` |\n"
	d := New(source)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 900, 700)
	assertMono := func(doc *Document, offset int) {
		t.Helper()
		a, okA := doc.state.Rect(offset)
		b, okB := doc.state.Rect(offset + 1)
		z, okZ := doc.state.Rect(offset + 2)
		if !okA || !okB || !okZ || b.X <= a.X || math.Abs(float64((b.X-a.X)-(z.X-b.X))) > 0.1 {
			t.Fatalf("inline code is not monospaced: %v %v %v", a, b, z)
		}
		if got := doc.state.Theme.Tokens[editor.TokenCode].Family; got != portrait.FontMono {
			t.Fatalf("inline code font = %q", got)
		}
	}
	for round := 0; round < 2; round++ {
		d.SetMode(Preview)
		tt.Frame()
		text := d.state.Buffer.Snapshot().String()
		for offset, count := 0, 0; count < 3; count++ {
			offset += strings.Index(text[offset:], "iW")
			assertMono(d, offset)
			offset += 2
		}
		for _, table := range d.tables {
			cell := table.cells[1][0]
			assertMono(cell, strings.Index(cell.state.Buffer.Snapshot().String(), "iW"))
		}
		d.SetMode(Markdown)
		tt.Frame()
		d.MarkSaved()
		if d.Source() != source || d.Modified() || d.CanUndo() {
			t.Fatal("view round trip changed original source bytes or history")
		}
	}
	d.SetMode(Preview)
	tt.Frame()
	offset := strings.Index(d.Source(), "iW")
	if err := d.Apply(d.Version(), offset, offset+2, "iW", "Wi"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	assertMono(d, strings.Index(d.state.Buffer.Snapshot().String(), "Wi"))
}

func TestBlockquoteProseTakesInk2RatherThanTheWarningTone(t *testing.T) {
	const line = "> Quoted prose"
	buffer := editor.NewBuffer(line)
	h := newMarkdownHighlighter(buffer.Snapshot(), nil)
	h.Highlight(0, time.Second)
	tokens, _ := h.Tokens(0, line, nil)
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	theme := documentTheme(tok.Theme, Preview)
	seen, pos := 0, 0
	for _, token := range tokens {
		part := line[pos:token.End]
		pos = token.End
		if strings.TrimSpace(part) == "" {
			continue
		}
		seen++
		if got := theme.Tokens[token.Kind].Color; got != tok.Colors.Ink2 {
			t.Errorf("blockquote %q is painted %v; want Ink2 %v", part, got, tok.Colors.Ink2)
		}
	}
	if seen == 0 {
		t.Fatalf("the quoted line has no tokens: %+v", tokens)
	}
	if theme.Tokens[quoteInk].Color == tok.Colors.Warn {
		t.Fatal("blockquote prose still takes the warning tone")
	}
}

func TestMarkdownHighlighterIncrementalEditsMatchFullRebuild(t *testing.T) {
	initial := strings.Join([]string{
		"# Heading `alpha`",
		"",
		"Paragraph with `one` and ``two ` inner`` end.",
		"Next line with escaped \\`tick` here.",
		"",
		"> Quoted prose line",
		"> - [x] Checked inside quote",
		"",
		"- [x] Completed task with `code`",
		"- [ ] Unchecked task with `code`",
		"",
		"```go",
		"// > not quote, - [x] not task, `not inline`",
		"x := 1",
		"```",
		"",
		"Code `multi",
		"line` span",
		"",
		"~~~txt",
		"`inside tilde`",
		"~~~",
	}, "\n")

	assertMatchesFresh := func(t *testing.T, label string, snap editor.Snapshot, inc editor.Highlighter) {
		t.Helper()
		inc.Highlight(snap.LineCount()-1, time.Second)
		fresh := newMarkdownHighlighter(snap, nil)
		fresh.Highlight(snap.LineCount()-1, time.Second)
		var incDst, freshDst []editor.Token
		for line := 0; line < snap.LineCount(); line++ {
			text := snap.Line(line)
			incDst, _ = inc.Tokens(line, text, incDst[:0])
			freshDst, _ = fresh.Tokens(line, text, freshDst[:0])
			if len(incDst) != len(freshDst) {
				t.Fatalf("%s line %d (%q): incremental tokens %+v != fresh %+v", label, line, text, incDst, freshDst)
			}
			for i := range incDst {
				if incDst[i] != freshDst[i] {
					t.Fatalf("%s line %d (%q) token %d: incremental %+v != fresh %+v", label, line, text, i, incDst[i], freshDst[i])
				}
			}
		}
	}

	buffer := editor.NewBuffer(initial)
	h := newMarkdownHighlighter(buffer.Snapshot(), nil)
	assertMatchesFresh(t, "initial", buffer.Snapshot(), h)

	apply := func(label string, start, end int, text string) {
		t.Helper()
		old := buffer.Snapshot()
		buffer.Edit(editor.Edit{Start: start, End: end, Text: text})
		next := buffer.Snapshot()
		h.Edit(old, next, []editor.Change{{
			OldStart: start,
			OldEnd:   end,
			NewStart: start,
			NewEnd:   start + len(text),
		}})
		assertMatchesFresh(t, label, next, h)
	}

	findOffset := func(sub string) int {
		idx := strings.Index(buffer.String(), sub)
		if idx < 0 {
			t.Fatalf("substring %q not found", sub)
		}
		return idx
	}

	pos := findOffset("alpha")
	apply("single-char-in-heading-code", pos, pos+1, "A")

	pos = findOffset("Paragraph")
	apply("open-fence-above-quotes-and-tasks", pos, pos, "```\n")

	pos = findOffset("```\nParagraph")
	apply("close-removed-fence", pos, pos+4, "")

	pos = findOffset("- [ ] Unchecked")
	apply("check-task", pos+3, pos+4, "x")

	pos = findOffset("- [x] Unchecked")
	apply("uncheck-task", pos+3, pos+4, " ")

	pos = findOffset("> Quoted")
	apply("remove-quote-prefix", pos, pos+2, "")

	pos = findOffset("Quoted prose")
	apply("restore-quote-prefix", pos, pos, "> ")

	pos = findOffset("line` span")
	apply("break-multiline-code-with-blank", pos, pos, "\n")

	pos = findOffset("\nline` span")
	apply("merge-multiline-code-back", pos, pos+1, "")

	pos = findOffset("line` span")
	apply("delete-closing-multiline-tick", pos+4, pos+5, "")

	pos = findOffset("line span")
	apply("restore-closing-multiline-tick", pos+4, pos+4, "`")

	pos = findOffset("~~~txt")
	apply("delete-tilde-fence-open", pos, pos+7, "")

	pos = findOffset("# Heading")
	apply("break-atx-heading", pos+1, pos+2, "")
	apply("restore-atx-heading", pos+1, pos+1, " ")

	pos = findOffset("Next line")
	apply("multiline-paste", pos, pos, "Inserted `code`\n> New quote\n- [x] Done\n")

	pos = findOffset("Inserted `code`")
	apply("multiline-delete", pos, pos+len("Inserted `code`\n> New quote\n- [x] Done\n"), "")

	pos = findOffset("Next line")
	apply("open-html-comment", pos, pos, "<!-- ")

	pos = findOffset("<!-- Next line")
	apply("close-html-comment", pos, pos+5, "")

	pos = findOffset("x := 1")
	apply("open-go-block-comment-in-fence", pos, pos, "/* ")

	pos = findOffset("/* x := 1")
	apply("close-go-block-comment-in-fence", pos, pos+3, "")
}

func TestMarkdownHighlighterTokensZeroAllocsOnReusedDst(t *testing.T) {
	src := "# Heading `code`\nParagraph with `one` and ``two ` three``.\n> Quoted line\n- [x] Done task\n"
	buffer := editor.NewBuffer(src)
	h := newMarkdownHighlighter(buffer.Snapshot(), nil)
	h.Highlight(buffer.LineCount()-1, time.Second)
	snap := buffer.Snapshot()
	lines := make([]string, snap.LineCount())
	for i := range lines {
		lines[i] = snap.Line(i)
	}
	dst := make([]editor.Token, 0, 32)
	allocs := testing.AllocsPerRun(50, func() {
		for i, line := range lines {
			dst, _ = h.Tokens(i, line, dst[:0])
		}
	})
	if allocs > 2 {
		t.Fatalf("unexpected allocations in Tokens with reused dst: got %.1f", allocs)
	}
}
