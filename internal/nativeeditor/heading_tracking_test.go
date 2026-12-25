package nativeeditor

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
)

func TestOnlyPlainPreviewH1AndH2AreTracked(t *testing.T) {
	tok := portrait.EditorFor(16, 13, 640)
	want := [6]float32{portrait.Type.Display.Tracking, portrait.Type.Title.Tracking}
	for level := 1; level <= 6; level++ {
		if got := headingStyle(0, level, tok).Font.LetterSpacing; got != want[level-1] {
			t.Errorf("H%d letter spacing %v, want %v", level, got, want[level-1])
		}
	}
	if got := openingTitleStyle(0).Font.LetterSpacing; got != 0 {
		t.Errorf("opening title letter spacing %v, want 0", got)
	}
}
