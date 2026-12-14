package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestTesterFindTextIgnoresControlsWithSameLabel(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Gap(10)).Children(func() {
			ButtonBase().Style(style.Size(100, 30)).Label("Duplicate")
			Text("Duplicate")
		})
	}, 240, 120)
	tt.Frame()

	anyBox, ok := tt.Find("Duplicate")
	if !ok {
		t.Fatal("Find(\"Duplicate\") found nothing")
	}
	textBox, ok := tt.FindText("Duplicate")
	if !ok {
		t.Fatal("FindText(\"Duplicate\") found nothing")
	}
	if textBox.Y <= anyBox.Y {
		t.Fatalf("FindText returned control box %+v instead of text box below %+v", textBox, anyBox)
	}
	if _, ok := tt.FindText("ButtonOnly"); ok {
		t.Fatal("FindText matched missing text")
	}
}
