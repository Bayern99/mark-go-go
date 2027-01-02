package nativegenui_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func segmentAndTrackBounds(t *testing.T, tt *ui.Tester, label string, viewportWidth int) (ui.Rect, ui.Rect) {
	t.Helper()
	seg, ok := tt.AccessByRole(ui.RoleRadio, label)
	if !ok || seg.Offscreen {
		t.Fatalf("segment %q missing or offscreen: ok=%v info=%+v", label, ok, seg)
	}
	assertInViewport(t, label, seg.Bounds, viewportWidth, 20)

	var track ui.Rect
	found := false
	center := seg.Bounds.Center()
	for _, el := range tt.AccessAll() {
		if el.Role != ui.RoleRadioGroup {
			continue
		}
		if center.X >= el.Bounds.X && center.X <= el.Bounds.X+el.Bounds.W &&
			center.Y >= el.Bounds.Y && center.Y <= el.Bounds.Y+el.Bounds.H {
			track = el.Bounds
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no radio group track around segment %q at %+v", label, seg.Bounds)
	}
	assertInViewport(t, "track for "+label, track, viewportWidth, 20)
	if seg.Bounds.X < track.X-0.5 || seg.Bounds.X+seg.Bounds.W > track.X+track.W+0.5 ||
		seg.Bounds.Y < track.Y-0.5 || seg.Bounds.Y+seg.Bounds.H > track.Y+track.H+0.5 {
		t.Fatalf("segment %q bounds %+v extend outside track %+v", label, seg.Bounds, track)
	}

	textBox, ok := tt.FindText(label)
	if !ok {
		t.Fatalf("label text %q not painted", label)
	}
	if textBox.W <= 0 || textBox.H <= 0 ||
		textBox.X < seg.Bounds.X-0.5 || textBox.X+textBox.W > seg.Bounds.X+seg.Bounds.W+0.5 ||
		textBox.Y < seg.Bounds.Y-0.5 || textBox.Y+textBox.H > seg.Bounds.Y+seg.Bounds.H+0.5 {
		t.Fatalf("label text %q box %+v not fully inside segment %+v", label, textBox, seg.Bounds)
	}
	return seg.Bounds, track
}

func TestSegmentedControlNarrowOptionsStayWholeAndClickable(t *testing.T) {
	labels := []string{"Profile", "Statistics", "Notifications", "Permissions"}

	t.Run("root string options", func(t *testing.T) {
		tt := shownSized(t, statementView(t,
			`$tab = "Profile"`,
			`root = SegmentedControl($tab, ["Profile", "Statistics", "Notifications", "Permissions"])`,
		), 380, 600)
		assertNoViewportOverflow(t, tt, 380)

		firstBox, track := segmentAndTrackBounds(t, tt, labels[0], 380)
		lastBox, _ := segmentAndTrackBounds(t, tt, labels[3], 380)
		if lastBox.Y <= firstBox.Y {
			t.Fatalf("expected options to wrap into multiple rows at 380: first=%+v last=%+v", firstBox, lastBox)
		}
		if track.H <= lastBox.H+4 {
			t.Fatalf("track does not enclose all wrapped rows: track=%+v last=%+v", track, lastBox)
		}

		for _, label := range []string{"Permissions", "Notifications", "Statistics", "Profile"} {
			seg, ok := tt.AccessByRole(ui.RoleRadio, label)
			if !ok {
				t.Fatalf("missing segment %q", label)
			}
			beforeY := seg.Bounds.Y
			tt.ClickAt(seg.Bounds.Center())
			tt.Frame()
			tt.Frame()
			seg, ok = tt.AccessByRole(ui.RoleRadio, label)
			if !ok || !seg.Checked || seg.Bounds.Y != beforeY {
				t.Fatalf("clicking %q did not check it in place: ok=%v info=%+v", label, ok, seg)
			}
			segmentAndTrackBounds(t, tt, label, 380)
		}
	})

	t.Run("object options map to value", func(t *testing.T) {
		for _, blockProp := range []string{"", ", block: true"} {
			tt := shownSized(t, statementView(t,
				`$tab = "pf"`,
				`root = Col([SegmentedControl($tab, [{value: "pf", label: "Profile"}, {value: "st", label: "Statistics"}, {value: "nt", label: "Notifications"}, {value: "pm", label: "Permissions"}]`+blockProp+`), Text("TAB:" + $tab)])`,
			), 380, 600)
			assertNoViewportOverflow(t, tt, 380)
			wantValues := map[string]string{"Profile": "pf", "Statistics": "st", "Notifications": "nt", "Permissions": "pm"}
			for _, label := range labels {
				segmentAndTrackBounds(t, tt, label, 380)
				if err := tt.Click(label); err != nil {
					t.Fatalf("blockProp %q clicking %q: %v", blockProp, label, err)
				}
				tt.Frame()
				if got := texts(tt); !strings.Contains(got, "TAB:"+wantValues[label]) {
					t.Fatalf("blockProp %q clicking label %q did not set value %q:\n%s", blockProp, label, wantValues[label], got)
				}
				seg, _ := tt.AccessByRole(ui.RoleRadio, label)
				if !seg.Checked {
					t.Fatalf("clicked segment %q not marked Checked", label)
				}
			}
		}
	})

	t.Run("row placement with sibling button", func(t *testing.T) {
		tt := shownSized(t, statementView(t,
			`$tab = "pf"`,
			`root = Col([Row([SegmentedControl($tab, [{value: "pf", label: "Profile"}, {value: "st", label: "Statistics"}, {value: "nt", label: "Notifications"}, {value: "pm", label: "Permissions"}]), Button("Reset", @Set($tab, "pf"))], gap: 2), Text("TAB:" + $tab)])`,
		), 380, 600)
		assertNoViewportOverflow(t, tt, 380)
		for _, label := range labels {
			segmentAndTrackBounds(t, tt, label, 380)
		}
		segment, ok := tt.AccessByRole(ui.RoleRadio, "Permissions")
		if !ok {
			t.Fatal("missing Permissions in row placement")
		}
		tt.ClickAt(segment.Bounds.Center())
		tt.Frame()
		tt.Frame()
		if got := texts(tt); !strings.Contains(got, "TAB:pm") {
			t.Fatalf("clicking Permissions in Row did not update $tab:\n%s", got)
		}
	})

	t.Run("very long label wraps without clipping", func(t *testing.T) {
		longLabel := "Extraordinarily comprehensive integration configuration overview"
		tt := shownSized(t, statementView(t,
			`$tab = "a"`,
			`root = Col([SegmentedControl($tab, [{value: "a", label: "`+longLabel+`"}, {value: "b", label: "Short"}], block: true), Text("TAB:" + $tab)])`,
		), 380, 600)
		assertNoViewportOverflow(t, tt, 380)
		_, track := segmentAndTrackBounds(t, tt, longLabel, 380)
		segmentAndTrackBounds(t, tt, "Short", 380)
		if track.H <= 40 {
			t.Fatalf("long label did not expand track height to wrap: %+v", track)
		}
		if err := tt.Click("Short"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got := texts(tt); !strings.Contains(got, "TAB:b") {
			t.Fatalf("clicking Short after wrap failed:\n%s", got)
		}
	})
}

func TestSegmentedControlWideKeepsSingleRowAppearance(t *testing.T) {
	labels := []string{"Profile", "Statistics", "Notifications", "Permissions"}
	naturalSegW := map[string]float32{}

	for _, width := range []int{720, 1080} {
		for _, block := range []bool{false, true} {
			blockProp := ""
			if block {
				blockProp = ", block: true"
			}
			t.Run(fmt.Sprintf("block=%t/%d", block, width), func(t *testing.T) {
				tt := shownSized(t, statementView(t,
					`$tab = "pf"`,
					`root = Col([SegmentedControl($tab, [{value: "pf", label: "Profile"}, {value: "st", label: "Statistics"}, {value: "nt", label: "Notifications"}, {value: "pm", label: "Permissions"}]`+blockProp+`), Text("TAB:" + $tab)])`,
				), width, 600)
				assertNoViewportOverflow(t, tt, width)

				var boxes []ui.Rect
				_, track := segmentAndTrackBounds(t, tt, labels[0], width)
				for _, label := range labels {
					box, _ := segmentAndTrackBounds(t, tt, label, width)
					if math.Abs(float64(box.Y-track.Y-2)) > 1 {
						t.Fatalf("width %d block=%t: segment %q wrapped off first row: box=%+v track=%+v", width, block, label, box, track)
					}
					boxes = append(boxes, box)
				}
				for i := 1; i < len(boxes); i++ {
					if boxes[i].X < boxes[i-1].X+boxes[i-1].W-0.5 {
						t.Fatalf("width %d: segment %d not ordered on one line: %+v then %+v", width, i, boxes[i-1], boxes[i])
					}
				}
				if track.H > boxes[0].H+8 {
					t.Fatalf("width %d: track is taller than one segment row: track=%+v seg=%+v", width, track, boxes[0])
				}
				if !block {
					if track.W >= 500 {
						t.Fatalf("width %d: non-block SegmentedControl stretched to full width %+v", width, track)
					}
					for i, label := range labels {
						if prev, seen := naturalSegW[label]; !seen {
							naturalSegW[label] = boxes[i].W
						} else if math.Abs(float64(prev-boxes[i].W)) > 0.5 {
							t.Fatalf("natural segment width for %q changed with viewport width: %v vs %v", label, prev, boxes[i].W)
						}
					}
				} else {
					wantTrackW := min(float32(width)-48, 760)
					if math.Abs(float64(track.W-wantTrackW)) > 1 {
						t.Fatalf("block track width %.1f does not fill content width %.1f", track.W, wantTrackW)
					}
				}

				if err := tt.Click("Permissions"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if got := texts(tt); !strings.Contains(got, "TAB:pm") {
					t.Fatalf("width %d: clicking Permissions failed:\n%s", width, got)
				}
			})
		}
	}
}
