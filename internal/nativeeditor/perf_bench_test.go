package nativeeditor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"
)

func benchmarkMarkdownDoc10kLines() string {
	var b strings.Builder
	b.Grow(512 * 1024)
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, "# Section %d with `inlineCode_%d`\n", i, i)
		b.WriteString("\n")
		b.WriteString("A realistic paragraph with **bold** text, `alpha()` inline code, and ``nested `tick` span`` here.\n")
		b.WriteString("Second line of prose with a [reference link](https://example.com) and escaped \\`literal` backtick.\n")
		b.WriteString("\n")
		b.WriteString("> Quoted prose line one with `quotedCode` inside.\n")
		b.WriteString("> Quoted prose line two continuing the thought.\n")
		b.WriteString("\n")
		b.WriteString("- [x] Completed task item with `done()` marker\n")
		b.WriteString("- [ ] Pending task item with `todo()` marker\n")
		b.WriteString("- Regular bullet item with `item` span\n")
		b.WriteString("\n")
		b.WriteString("## Subsection details\n")
		b.WriteString("```go\n")
		b.WriteString("func example(x int) int {\n")
		b.WriteString("\t// > not a quote, - [x] not a task, `not inline`\n")
		b.WriteString("\treturn x + 1\n")
		b.WriteString("}\n")
		b.WriteString("```\n")
		b.WriteString("\n")
		b.WriteString("| Column | Value |\n")
		b.WriteString("| --- | --- |\n")
		b.WriteString("| `key` | `val` |\n")
		b.WriteString("\n")
		b.WriteString("~~~text\n")
		b.WriteString("tilde fence body with `ticks` and > arrows\n")
		b.WriteString("~~~\n")
	}
	return b.String()
}

var benchmarkSink int

func BenchmarkMarkdownHighlightEdit10kLines(b *testing.B) {
	doc := benchmarkMarkdownDoc10kLines()
	buffer := editor.NewBuffer(doc)
	snapA := buffer.Snapshot()

	targetLine := snapA.LineCount() / 2
	for targetLine < snapA.LineCount() && !strings.Contains(snapA.Line(targetLine), "realistic paragraph") {
		targetLine++
	}
	editOff := snapA.LineStart(targetLine) + 2
	visStart := max(0, targetLine-20)
	visEnd := min(snapA.LineCount(), visStart+40)

	buffer.Edit(editor.Edit{Start: editOff, End: editOff + 1, Text: "b"})
	snapB := buffer.Snapshot()

	linesA := make([]string, visEnd-visStart)
	linesB := make([]string, visEnd-visStart)
	for i := range linesA {
		linesA[i] = snapA.Line(visStart + i)
		linesB[i] = snapB.Line(visStart + i)
	}

	h := newMarkdownHighlighter(snapA, nil)
	h.Highlight(snapA.LineCount()-1, time.Second)
	change := []editor.Change{{
		OldStart: editOff,
		OldEnd:   editOff + 1,
		NewStart: editOff,
		NewEnd:   editOff + 1,
	}}
	var dst []editor.Token
	toB := true

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var old, next editor.Snapshot
		var vis []string
		if toB {
			old, next, vis = snapA, snapB, linesB
		} else {
			old, next, vis = snapB, snapA, linesA
		}
		toB = !toB
		h.Edit(old, next, change)
		h.Highlight(visEnd-1, 16*time.Millisecond)
		total := 0
		for k, lineText := range vis {
			dst, _ = h.Tokens(visStart+k, lineText, dst[:0])
			total += len(dst)
		}
		benchmarkSink = total
	}
}

func BenchmarkSelectionUTF16Idle(b *testing.B) {
	doc := New(benchmarkMarkdownDoc10kLines())
	snap := doc.state.Buffer.Snapshot()
	line := snap.LineCount() / 2
	off := snap.LineStart(line) + min(40, snap.LineEnd(line)-snap.LineStart(line))
	doc.state.Select(off, off)
	a, z := doc.SelectionUTF16()
	benchmarkSink = a + z

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a, z := doc.SelectionUTF16()
		benchmarkSink = a + z
	}
}
