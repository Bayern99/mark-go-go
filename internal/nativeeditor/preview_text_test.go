package nativeeditor

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestPreviewLineIndexMatchesEditorSnapshot(t *testing.T) {
	for _, raw := range []string{"", "汉字🙂", "\r\n> 引文\r\n公式 $x$\r代码\n\n"} {
		t.Run(raw, func(t *testing.T) {
			snap := editor.NewSourceBuffer(raw).Snapshot()
			indexed := indexPreviewText(snap, snap.String())
			for off := -1; off <= snap.Len()+1; off++ {
				if got, want := indexed.LineOf(off), snap.LineOf(off); got != want {
					t.Fatalf("line at byte %d = %d, want %d", off, got, want)
				}
			}
			for line := -1; line <= snap.LineCount(); line++ {
				if a, z := indexed.LineStart(line), indexed.LineEnd(line); a != snap.LineStart(line) || z != snap.LineEnd(line) {
					t.Fatalf("line %d range = %d..%d, want %d..%d", line, a, z, snap.LineStart(line), snap.LineEnd(line))
				}
				if got, want := indexed.Line(line), snap.Line(line); got != want {
					t.Fatalf("line %d = %q, want %q", line, got, want)
				}
			}
		})
	}
}
