package nativeeditor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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

func BenchmarkPreviewBackgroundsIdle(b *testing.B) {
	doc := New(strings.Repeat("> Quoted text\n\n", 1000))
	doc.prepareView()
	tok := portrait.Resolve(portrait.DefaultSpace, false)

	b.ReportAllocs()
	for b.Loop() {
		doc.decorate(nil, tok)
	}
}

func BenchmarkPreviewTableFrame(b *testing.B) {
	source := "| First | Second | Third | Fourth |\n| --- | --- | --- | --- |\n" +
		strings.Repeat("| **Bold text** | *Italic text* | `some code` | [A link](https://example.com) |\n", 20)
	doc := New(source)
	app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 960, 800)

	b.ReportAllocs()
	for b.Loop() {
		app.Frame()
	}
}

func BenchmarkPreviewInputDispatchAmongHeadings(b *testing.B) {
	var source strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&source, "## Section %d\n\nA paragraph of text.\n\n", i)
	}
	doc := New(source.String())
	doc.prepareView()
	doc.state.Select(source.Len()/2, source.Len()/2)
	event := editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyA}

	b.ReportAllocs()
	for b.Loop() {
		doc.previewInput(event)
	}
}

func BenchmarkPreviewEditAmongTables(b *testing.B) {
	for _, count := range []int{50, 250} {
		b.Run(fmt.Sprintf("%d", count), func(b *testing.B) {
			var source strings.Builder
			for i := range count {
				fmt.Fprintf(&source, "## Results %d\n\n| Name | Value | Units |\n| --- | --- | --- |\n| Alpha | 4 | kg |\n| Beta | 9 | kg |\n\n", i)
			}
			doc := New(source.String())
			doc.prepareView()
			offset := source.Len() - len("9 | kg |\n\n")
			next := "8"

			b.ReportAllocs()
			for b.Loop() {
				doc.state.Buffer.Edit(editor.Edit{Start: offset, End: offset + 1, Text: next})
				doc.prepareView()
				if next == "8" {
					next = "9"
				} else {
					next = "8"
				}
			}
		})
	}
}

func mixedDocumentSample() string {
	var source strings.Builder
	for i := range 160 {
		fmt.Fprintf(&source, "## 第 %d 节研究记录\n\n", i+1)
		source.WriteString("这是一次用于研究方法课的样本记录。学生将对照前后两次测量，对**排练速度**和主观节奏做区分。\n")
		source.WriteString("The analysis keeps source language and revised readings side by side, with `frameTime` recorded independently.\n\n")
		source.WriteString("> 记录现场发生的变化，并把已有观察与待验证的解释分开。\n\n")
		source.WriteString("| 组别 | 调查说明 | 次数 |\n| --- | --- | ---: |\n| 第一组 | **齐奏**与慢速重听 | 3 |\n| 第二组 | *独奏*与节奏调整 | 5 |\n\n")
		source.WriteString("用 $t_i-t_0$ 表示偏移，计算每段的平均速度。\n\n$$\n\\bar{v} = \\frac{1}{n} \\sum_{i=1}^{n} v_i\n$$\n\n")
		source.WriteString("```go\nfunc mean(seconds float64, beats int) float64 {\n    return float64(beats) / seconds\n}\n```\n\n")
	}
	return source.String()
}

func BenchmarkMixedDocumentInteraction(b *testing.B) {
	source := mixedDocumentSample()
	target := strings.Index(source, "样本记录")
	for _, mode := range []Mode{Preview, Markdown} {
		b.Run(string(mode)+"/Type", func(b *testing.B) {
			doc := New(source)
			doc.SetMode(mode)
			app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 960, 800)
			doc.state.Select(target, target+len("样"))
			app.Type("様")
			if got := doc.Source()[target : target+len("样")]; got != "様" {
				b.Fatalf("typed text did not reach the source: %q", got)
			}
			replacement := "样"

			b.ReportAllocs()
			for b.Loop() {
				doc.state.Select(target, target+len("样"))
				app.Type(replacement)
				if replacement == "様" {
					replacement = "样"
				} else {
					replacement = "様"
				}
			}
			if got := doc.Source()[target : target+len("样")]; got == replacement {
				b.Fatal("typed text did not reach the source")
			}
		})
	}
	b.Run("Preview/Scroll", func(b *testing.B) {
		doc := New(source)
		app := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 960, 800)
		app.Scroll(ui.Point{X: 480, Y: 220}, 0, 160)
		if doc.ScrollY() <= 0 {
			b.Fatal("scroll did not reach the preview")
		}
		delta := float32(-100)

		b.ReportAllocs()
		for b.Loop() {
			app.Scroll(ui.Point{X: 480, Y: 220}, 0, delta)
			delta = -delta
		}
	})
}
