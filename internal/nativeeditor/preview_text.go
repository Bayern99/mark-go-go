package nativeeditor

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

type previewText struct {
	editor.Snapshot
	source string
	starts []int
}

func indexPreviewText(snap editor.Snapshot, source string) previewText {
	starts := make([]int, 1, snap.LineCount())
	for off := 0; off < len(source); {
		newline := strings.IndexByte(source[off:], '\n')
		if newline < 0 {
			break
		}
		off += newline + 1
		starts = append(starts, off)
	}
	return previewText{Snapshot: snap, source: source, starts: starts}
}

func (t previewText) LineOf(offset int) int {
	return max(0, sort.Search(len(t.starts), func(i int) bool { return t.starts[i] > offset })-1)
}

func (t previewText) LineStart(line int) int {
	if line >= len(t.starts) {
		return len(t.source)
	}
	return t.starts[max(0, line)]
}

func (t previewText) LineEnd(line int) int {
	if line+1 >= len(t.starts) {
		return len(t.source)
	}
	return t.LineStart(line+1) - 1
}

func (t previewText) Line(line int) string {
	return t.Slice(t.LineStart(line), t.LineEnd(line))
}

func (t previewText) Slice(start, end int) string {
	start = max(0, min(start, len(t.source)))
	end = max(start, min(end, len(t.source)))
	return t.source[start:end]
}
