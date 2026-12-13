package nativeeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestEditorSnapshotLineOfAcrossChunksAndEdits(t *testing.T) {
	const rawSection = "中🙂 English\r\n空行之前\rEnglish and 文档🎼\n\n"
	const section = "中🙂 English\n空行之前\nEnglish and 文档🎼\n\n"
	buffer := editor.NewSourceBuffer(strings.Repeat(rawSection, 1800))
	initial := buffer.Snapshot()
	source := strings.Repeat(section, 1800)

	check := func(snap editor.Snapshot, want string) {
		t.Helper()
		if snap.String() != want {
			t.Fatal("snapshot changed the expected normalized source")
		}
		chunks := 0
		snap.Chunks(0, snap.Len(), func(string) bool {
			chunks++
			return true
		})
		if chunks < 2 {
			t.Fatal("fixture did not span multiple chunks")
		}
		line := 0
		for byteOffset := 0; byteOffset <= len(want); byteOffset++ {
			if got := snap.LineOf(byteOffset); got != line {
				t.Fatalf("byte %d is on line %d, want %d", byteOffset, got, line)
			}
			if byteOffset < len(want) && want[byteOffset] == '\n' {
				line++
			}
		}
		if first, last := snap.LineOf(-1), snap.LineOf(len(want)+1); first != 0 || last != line {
			t.Fatalf("out of bounds offsets map to lines %d and %d, want 0 and %d", first, last, line)
		}
	}
	check(initial, source)

	start, end := 127*len(section), 367*len(section)
	const replacement = "\n新的😀内容\nsecond line\n\n"
	buffer.Edit(editor.Edit{Start: start, End: end, Text: replacement})
	check(buffer.Snapshot(), source[:start]+replacement+source[end:])
	check(initial, source)

	if !buffer.Undo() {
		t.Fatal("could not undo the edit")
	}
	check(buffer.Snapshot(), source)
}
