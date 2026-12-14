package portrait_test

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestUncheckedRadioBoundaryMeetsNonTextContrast(t *testing.T) {
	eachLook(t, func(t *testing.T, tok *portrait.Tokens) {
		for _, highContrast := range []bool{false, true} {
			pick := ui.NewSignal("other")
			tt := ui.NewTesterWith(onChromeLook(tok, func() {
				portrait.Radio(pick, "paper", "Published paper")
			}), 260, 120, ui.TesterOptions{Dark: tok.Dark, Preferences: ui.Preferences{HighContrast: highContrast}})
			tt.Frame()
			info, _ := tt.AccessByRole(ui.RoleRadio, "Published paper")
			border := tok.Colors.Ink3
			if highContrast {
				border = tok.Colors.Ink2
			}
			if ratio := wcagContrast(wcagColor(border), wcagColor(tok.Colors.Paper)); ratio < 3 {
				t.Errorf("high contrast %v: boundary token contrast %.3f, want >= 3", highContrast, ratio)
			}
			px := tt.Image().RGBAAt(int(info.Bounds.X), int(info.Bounds.Y+info.Bounds.H/2))
			ratio := wcagContrast(wcagColor(s.RGB(px.R, px.G, px.B)), wcagColor(tok.Colors.Paper))
			if ratio < 3 {
				t.Errorf("high contrast %v: rendered boundary #%02x%02x%02x has contrast %.3f, want >= 3", highContrast, px.R, px.G, px.B, ratio)
			}
		}
	})
}

func TestCompactRadioSetsItsLabelAtUIscale(t *testing.T) {
	pick := ui.NewSignal("paper")
	tt := ui.NewTester(onChrome(func() {
		ui.RadioGroup(func() {
			for _, option := range []struct{ value, label string }{{"paper", "Published paper"}, {"notes", "Local notes"}} {
				portrait.CompactRadio(pick, option.value, option.label)
			}
		}).Label("Source").Style(s.Gap(2))
	}), 260, 160)
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleRadio, "Local notes")
	if !ok {
		t.Fatal("compact radio missing from the accessibility tree")
	}
	if info.Bounds.H < portrait.Sizes.Compact {
		t.Fatalf("compact radio is %v tall, want at least %v", info.Bounds.H, portrait.Sizes.Compact)
	}
	first, _ := tt.AccessByRole(ui.RoleRadio, "Published paper")
	if pitch := info.Bounds.Y - first.Bounds.Y; pitch < 24 {
		t.Fatalf("compact radio pitch is %v, want at least 24", pitch)
	}
	if err := tt.Click("Local notes"); err != nil {
		t.Fatal(err)
	}
	if pick.Peek() != "notes" {
		t.Fatalf("clicking chose %q, want notes", pick.Peek())
	}
	if chosen, _ := tt.AccessByRole(ui.RoleRadio, "Local notes"); !chosen.Checked {
		t.Fatalf("compact radio does not expose its checked state: %+v", chosen)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestSegmentedHasVisibleFocusAndPressedFeedback(t *testing.T) {
	selected := ui.NewSignal(0)
	tt := ui.NewTester(onChrome(func() {
		portrait.Segmented(selected, []string{"Preview", "Markdown"}, "Document view")
	}), 320, 160)
	tt.Frame()
	track, _ := tt.AccessByRole(ui.RoleRadioGroup, "Document view")
	rest := region(tt.Image(), track.Bounds)
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Preview") {
		t.Fatal("Tab did not focus the selected segment")
	}
	if differs(rest, region(tt.Image(), track.Bounds)) == 0 {
		t.Fatal("focused segment has no visible focus ring")
	}
	segment, _ := tt.AccessByRole(ui.RoleRadio, "Markdown")
	beforePress := region(tt.Image(), segment.Bounds)
	tt.Press(ui.Point{X: segment.Bounds.X + segment.Bounds.W/2, Y: segment.Bounds.Y + segment.Bounds.H/2}, 0)
	tt.Advance(portrait.Motion.Press + 20*time.Millisecond)
	if differs(beforePress, region(tt.Image(), segment.Bounds)) == 0 {
		t.Fatal("pressed segment changed no pixels")
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestRadioKeepsTheReaderSize(t *testing.T) {
	pick := ui.NewSignal("paper")
	tt := ui.NewTester(onChrome(func() {
		portrait.Radio(pick, "paper", "Published paper")
	}), 260, 160)
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleRadio, "Published paper")
	if !ok || info.Bounds.H != portrait.Type.Small.Leading {
		t.Fatalf("radio = %+v, want the 14/22 reader line %v", info.Bounds, portrait.Type.Small.Leading)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestSegmentedWithSpecResolvesSurfacesFromTheWindowLook(t *testing.T) {
	for _, dark := range []bool{false, true} {
		var tracks, capsules []bool
		chosen := ui.NewSignal(0)
		tt := ui.NewTesterWith(func() {
			portrait.SetTheme(portrait.DefaultSpace, dark)
			portrait.SegmentedWithSpec(chosen, []string{"One", "Two"}, "Choice", portrait.SegmentedSpec{
				Track: func(tok *portrait.Tokens) portrait.Surface {
					tracks = append(tracks, tok.Dark)
					return tok.Materials.Track
				},
				Capsule: func(tok *portrait.Tokens) portrait.Surface {
					capsules = append(capsules, tok.Dark)
					return tok.Materials.Raised
				},
			})
		}, 260, 80, ui.TesterOptions{Dark: dark})
		tt.Frame()
		if len(tracks) == 0 || len(capsules) == 0 {
			t.Fatalf("dark=%v: surfaces never resolved (track %v, capsule %v)", dark, tracks, capsules)
		}
		if tracks[len(tracks)-1] != dark || capsules[len(capsules)-1] != dark {
			t.Errorf("dark=%v: track resolved for dark=%v, capsule for dark=%v", dark, tracks[len(tracks)-1], capsules[len(capsules)-1])
		}
	}
}
