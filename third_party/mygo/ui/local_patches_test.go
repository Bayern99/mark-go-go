package ui

import "testing"

func TestTesterFindTextIgnoresControlsWithSameLabel(t *testing.T) {
	tt := NewTester(func(c *Context) {
		Column(c).Gap(10).Children(func() {
			ButtonBase(c.Key("btn")).Size(100, 30).Label("Duplicate")
			Text(c, "Duplicate")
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
