package portrait_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestButtonSpecLookSizeAndStateMatrix(t *testing.T) {
	looks := []struct {
		name string
		look portrait.Look
	}{
		{"raised", portrait.Raised},
		{"accent", portrait.Accent},
		{"quiet", portrait.Quiet},
		{"danger", portrait.Danger},
		{"link", portrait.Link},
	}
	sizes := []struct {
		name string
		size float32
	}{
		{"compact", portrait.Sizes.Compact},
		{"regular", portrait.Sizes.Regular},
		{"large", portrait.Sizes.Large},
	}
	states := []string{"rest", "hover", "pressed", "focus-visible", "disabled", "loading", "selected", "invalid", "long-cjk"}
	for _, look := range looks {
		for _, size := range sizes {
			for _, state := range states {
				t.Run(fmt.Sprintf("%s/%s/%s", look.name, size.name, state), func(t *testing.T) {
					title, label := "Save", "Save document"
					if state == "long-cjk" {
						title = "保存文档并同步所有更改"
						label = title
					}
					clicks := 0
					tt := ui.NewTester(onChrome(func() {
						b := portrait.ButtonWith(title, label, portrait.ButtonSpec{
							Look: look.look, Size: size.size,
							Loading: state == "loading", Selected: state == "selected",
							Disabled: state == "disabled",
						})
						b.OnClick(func() { clicks++ })
					}), 360, 160)
					tt.Frame()
					info, ok := tt.AccessByRole(ui.RoleButton, label)
					if !ok {
						t.Fatal("button missing from the accessibility tree")
					}
					if info.Bounds.H != size.size {
						t.Fatalf("height %v, want %v", info.Bounds.H, size.size)
					}
					pt := ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}
					switch state {
					case "hover":
						tt.MoveTo(pt)
						tt.Advance(300 * time.Millisecond)
					case "pressed":
						tt.Press(pt, 0)
						tt.Advance(300 * time.Millisecond)
					case "focus-visible":
						tt.Key(0, ui.KeyTab)
						tt.Frame()
					case "disabled", "loading":
						tt.ClickAt(pt)
						tt.ClickAt(pt)
					}
					info, _ = tt.AccessByRole(ui.RoleButton, label)
					switch state {
					case "focus-visible":
						if !info.Focused {
							t.Fatal("keyboard focus did not reach the button")
						}
					case "disabled", "loading":
						if !info.Disabled || clicks != 0 {
							t.Fatalf("disabled button state %+v, clicks %d", info, clicks)
						}
						if state == "loading" && !info.Busy {
							t.Fatal("loading state is not exposed as busy")
						}
					case "selected":
						if !info.Checked {
							t.Fatal("selected state is not exposed")
						}
					}
					uitest.AssertReactiveClean(t, tt)
				})
			}
		}
	}
}

func TestDisabledButtonsDoNotPaintHoverFeedback(t *testing.T) {
	looks := []struct {
		name string
		look portrait.Look
	}{
		{"raised", portrait.Raised}, {"accent", portrait.Accent}, {"quiet", portrait.Quiet},
		{"danger", portrait.Danger}, {"link", portrait.Link},
	}
	for _, tc := range looks {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTester(onChrome(func() {
				portrait.ButtonWith("Save", "Save", portrait.ButtonSpec{Look: tc.look, Disabled: true})
			}), 240, 120)
			tt.Frame()
			info, _ := tt.AccessByRole(ui.RoleButton, "Save")
			rest := region(tt.Image(), info.Bounds)
			tt.MoveTo(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
			tt.Advance(300 * time.Millisecond)
			if n := differs(rest, region(tt.Image(), info.Bounds)); n != 0 {
				t.Fatalf("disabled hover changed %d pixels", n)
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}

func TestDangerButtonsSeparateFromSimilarAccents(t *testing.T) {
	eachLook(t, func(t *testing.T, tok *portrait.Tokens) {
		wantWarning := tokenHueDistance(tok.Colors.Accent, tok.Colors.Danger) <= 35
		for _, spec := range []portrait.ButtonSpec{{Look: portrait.Danger}, {Look: portrait.ActionSecondary, DangerText: true}} {
			render := func(leading portrait.Icon) []uint32 {
				tt := ui.NewTester(onChromeLook(tok, func() {
					s := spec
					s.Leading = leading
					portrait.ButtonWith("Delete", "Delete", s)
				}), 240, 120)
				tt.Frame()
				info, _ := tt.AccessByRole(ui.RoleButton, "Delete")
				return region(tt.Image(), info.Bounds)
			}
			automatic, explicit := render(portrait.IconNone), render(portrait.IconWarning)
			same := differs(automatic, explicit) == 0
			if same != wantWarning {
				t.Errorf("look %v: automatic warning = %v, want %v (hue distance %.1f)", spec.Look, same, wantWarning, tokenHueDistance(tok.Colors.Accent, tok.Colors.Danger))
			}
		}
	})
}

func TestButtonSpecDefaultsToRegularAndSupportsBothIcons(t *testing.T) {
	tt := ui.NewTester(onChrome(func() {
		portrait.ButtonWith("Synchronize", "Synchronize document", portrait.ButtonSpec{
			Leading: portrait.IconArrowUpRight, Trailing: portrait.IconCheck,
		})
	}), 300, 160)
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleButton, "Synchronize document")
	if !ok || info.Bounds.H != portrait.Sizes.Regular {
		t.Fatalf("zero-size button %+v (found %v), want regular height", info, ok)
	}
	for _, access := range tt.AccessAll() {
		if access.Name == portrait.IconArrowUpRight.Glyph || access.Name == portrait.IconCheck.Glyph {
			t.Fatalf("decorative icon exposed to assistive technology: %+v", access)
		}
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestDangerButtonUsesTheDangerTone(t *testing.T) {
	tt := ui.NewTester(onChrome(func() {
		portrait.ButtonWith("Delete", "Delete", portrait.ButtonSpec{Look: portrait.Danger})
	}), 240, 160)
	tt.Frame()
	info, _ := tt.AccessByRole(ui.RoleButton, "Delete")
	r, g, b, _ := tt.Image().At(int(info.Bounds.X+info.Bounds.W)-6, int(info.Bounds.Y+info.Bounds.H/2)).RGBA()
	if r>>8 != 171 || g>>8 != 55 || b>>8 != 47 {
		t.Fatalf("danger fill rgb(%d, %d, %d), want 鹅血石红 rgb(171, 55, 47)", r>>8, g>>8, b>>8)
	}
	uitest.AssertReactiveClean(t, tt)
}

func TestDisabledActionsShareTheNeutralFaceAndInk(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprint(dark), func(t *testing.T) {
			space, _ := portrait.SpaceNamed("BingFire")
			tok := portrait.Resolve(space, dark)
			render := func(spec portrait.ButtonSpec) []uint32 {
				app := ui.NewTester(onChromeLook(tok, func() {
					portrait.ButtonWith("Apply", "Apply", spec)
				}), 240, 120)
				app.Frame()
				info, ok := app.AccessByRole(ui.RoleButton, "Apply")
				if !ok || info.Disabled != spec.Disabled {
					t.Fatalf("Apply did not expose its availability: %+v", info)
				}
				return region(app.Image(), info.Bounds)
			}
			primary := render(portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: true})
			secondary := render(portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: true})
			danger := render(portrait.ButtonSpec{Look: portrait.Danger, Disabled: true})
			if differs(primary, secondary) != 0 || differs(danger, secondary) != 0 {
				t.Fatal("unavailable actions still use different meanings or emphasis")
			}
			if enabled := render(portrait.ButtonSpec{Look: portrait.ActionPrimary}); differs(primary, enabled) == 0 {
				t.Fatal("unavailable primary action still looks enabled")
			}
		})
	}
}

func TestButtonHintShowsOnceForPointerAndKeyboard(t *testing.T) {
	const hint = "Save document · ⌘S"
	for _, trigger := range []string{"focus", "hover"} {
		t.Run(trigger, func(t *testing.T) {
			tt := ui.NewTester(onChrome(func() {
				portrait.ButtonWith("Save", "Save document", portrait.ButtonSpec{Look: portrait.ActionPrimary, Hint: hint})
			}), 360, 160)
			tt.Frame()
			button, ok := tt.AccessByRole(ui.RoleButton, "Save document")
			if !ok {
				t.Fatal("button missing from the accessibility tree")
			}
			switch trigger {
			case "focus":
				tt.Key(0, ui.KeyTab)
			case "hover":
				tt.MoveTo(ui.Point{X: button.Bounds.X + button.Bounds.W/2, Y: button.Bounds.Y + button.Bounds.H/2})
			}
			tt.Advance(time.Second)
			shown := 0
			for _, text := range tt.Texts() {
				if text == hint {
					shown++
				}
			}
			if shown != 1 {
				t.Fatalf("%d hints show for the %s button: %q", shown, trigger, tt.Texts())
			}
			if button.Description != hint {
				t.Fatalf("description %q, want %q", button.Description, hint)
			}
			if r, found := tt.FindText(hint); !found || r.W <= 0 || r.H <= 0 {
				t.Fatalf("hint is not painted: %+v, found %v", r, found)
			}
			uitest.AssertReactiveClean(t, tt)
		})
	}
}
