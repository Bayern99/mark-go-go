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

func TestTooltipPlacementAvoidsHiddenTitleBarControls(t *testing.T) {
	t.Run("left-controls-flip-below", func(t *testing.T) {
		bar := TitleBar{Height: 56, Left: 78, Bottom: 35, ControlsLeft: 16}
		tt := NewTester(func() {
			Box().Style(style.Padding(56, 0, 0, 16)).Children(func() {
				ButtonBase().Style(style.Size(28, 28)).Label("Close settings").Tooltip("Close settings")
			})
		}, 400, 300)
		tt.SetTitleBar(bar)
		tt.Key(0, KeyTab)
		tt.Frame()

		anchor, ok := tt.AccessByRole(RoleButton, "Close settings")
		if !ok {
			t.Fatal("missing Close settings button")
		}
		tip, ok := tt.AccessByRole(RoleTooltip, "")
		if !ok {
			t.Fatal("missing tooltip for focused button")
		}
		controls := Rect{X: 0, Y: 0, W: bar.Left, H: bar.Bottom}
		if !tip.Bounds.Intersect(controls).Empty() {
			t.Fatalf("tooltip %v overlaps left titlebar controls %v", tip.Bounds, controls)
		}
		if tip.Bounds.Y < anchor.Bounds.Y+anchor.Bounds.H {
			t.Fatalf("tooltip %v did not flip below anchor %v", tip.Bounds, anchor.Bounds)
		}
	})

	t.Run("right-controls-flip-below", func(t *testing.T) {
		bar := TitleBar{Height: 40, Right: 138, Bottom: 40}
		tt := NewTester(func() {
			Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Padding(52, 16, 0, 0)).Children(func() {
				ButtonBase().Style(style.Size(28, 28)).Label("Options").Tooltip("Window options")
			})
		}, 400, 300)
		tt.SetTitleBar(bar)
		tt.Key(0, KeyTab)
		tt.Frame()

		anchor, ok := tt.AccessByRole(RoleButton, "Options")
		if !ok {
			t.Fatal("missing Options button")
		}
		tip, ok := tt.AccessByRole(RoleTooltip, "")
		if !ok {
			t.Fatal("missing tooltip for right-side button")
		}
		controls := Rect{X: 400 - bar.Right, Y: 0, W: bar.Right, H: bar.Bottom}
		if !tip.Bounds.Intersect(controls).Empty() {
			t.Fatalf("tooltip %v overlaps right titlebar controls %v", tip.Bounds, controls)
		}
		if tip.Bounds.Y < anchor.Bounds.Y+anchor.Bounds.H {
			t.Fatalf("tooltip %v did not flip below anchor %v", tip.Bounds, anchor.Bounds)
		}
	})

	t.Run("clear-of-controls-stays-above", func(t *testing.T) {
		bar := TitleBar{Height: 56, Left: 78, Bottom: 35, ControlsLeft: 16}
		tt := NewTester(func() {
			Box().Style(style.Padding(56, 0, 0, 180)).Children(func() {
				ButtonBase().Style(style.Size(28, 28)).Label("Center action").Tooltip("Center action")
			})
		}, 400, 300)
		tt.SetTitleBar(bar)
		tt.Key(0, KeyTab)
		tt.Frame()

		anchor, ok := tt.AccessByRole(RoleButton, "Center action")
		if !ok {
			t.Fatal("missing Center action button")
		}
		tip, ok := tt.AccessByRole(RoleTooltip, "")
		if !ok {
			t.Fatal("missing tooltip for center button")
		}
		if tip.Bounds.Y+tip.Bounds.H > anchor.Bounds.Y {
			t.Fatalf("tooltip %v unexpectedly moved below anchor %v when clear of controls", tip.Bounds, anchor.Bounds)
		}
	})
}
