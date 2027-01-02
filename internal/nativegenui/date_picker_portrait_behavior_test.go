package nativegenui

import (
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func syntheticDateSurface(t *testing.T, lines []string) *Surface {
	t.Helper()
	lib, err := genuikit.Library()
	if err != nil {
		t.Fatalf("load genuikit library: %v", err)
	}
	program := lib.Parse(strings.Join(lines, "\n"))
	if len(program.Errors) > 0 {
		t.Fatalf("unexpected parse errors: %+v", program.Errors)
	}
	surface := newStatementSurface(program, nil, "", lines, openuilang.NewSession())
	if surface.tree == nil {
		t.Fatal("expected parsed root tree")
	}
	return surface
}

func samplePixel(t *testing.T, tt *ui.Tester, x, y float32) color.RGBA {
	t.Helper()
	img := tt.Image()
	ix, iy := int(math.Round(float64(x))), int(math.Round(float64(y)))
	if ix < 0 || iy < 0 || ix >= img.Bounds().Dx() || iy >= img.Bounds().Dy() {
		t.Fatalf("pixel (%d,%d) out of bounds %v", ix, iy, img.Bounds())
	}
	return img.RGBAAt(ix, iy)
}

func TestDatePickerPortraitSyntheticBehavior(t *testing.T) {
	now := time.Date(2026, time.May, 10, 12, 0, 0, 0, time.UTC)

	t.Run("placeholder_placement_mouse_keyboard_range_focus", func(t *testing.T) {
		surface := syntheticDateSurface(t, []string{
			`$due = ""`,
			`form = Form([DatePicker($due, "Due date", "2026-05-05", "2026-05-20", { required: true })])`,
			`root = Col([form])`,
		})
		var reading Reading
		reading.Load(surface)

		tt := ui.NewTesterWith(func() {
			portrait.SetTheme(portrait.DefaultSpace, false)
			reading.View()
		}, 720, 560, ui.TesterOptions{Now: now})
		t.Cleanup(tt.Close)
		tt.SetLocale("en-US")

		if !tt.HasExactText(datePlaceholder) {
			t.Fatalf("expected empty placeholder %q, texts=%q", datePlaceholder, tt.Texts())
		}
		trig, ok := tt.AccessByRole(ui.RolePopUpButton, "Due date, required")
		if !ok {
			t.Fatalf("missing popup button with required accessible name, all=%+v", tt.AccessAll())
		}
		if trig.Value != "" {
			t.Fatalf("expected empty accessible value before pick, got %q", trig.Value)
		}
		if trig.Expanded || trig.Invalid {
			t.Fatalf("unexpected initial state expanded=%v invalid=%v", trig.Expanded, trig.Invalid)
		}

		if err := tt.Click("Due date, required"); err != nil {
			t.Fatalf("click trigger: %v", err)
		}
		trigOpen, ok := tt.AccessByRole(ui.RolePopUpButton, "Due date, required")
		if !ok || !trigOpen.Expanded {
			t.Fatalf("expected expanded trigger immediately after click, info=%+v", trigOpen)
		}
		popupImmediate, ok := tt.AccessByRole(ui.RolePopup, "")
		if !ok {
			t.Fatalf("expected popover panel immediately after click, all=%+v", tt.AccessAll())
		}
		if popupImmediate.Bounds.Y < trigOpen.Bounds.Y+trigOpen.Bounds.H {
			t.Fatalf("expected calendar popover below trigger at t=0: popup=%+v trigger=%+v", popupImmediate.Bounds, trigOpen.Bounds)
		}

		tt.Advance(200 * time.Millisecond)
		popup, ok := tt.AccessByRole(ui.RolePopup, "")
		if !ok {
			t.Fatalf("expected popover panel settled after animation, all=%+v", tt.AccessAll())
		}
		if popup.Bounds.Y < trigOpen.Bounds.Y+trigOpen.Bounds.H {
			t.Fatalf("expected calendar popover below trigger: popup=%+v trigger=%+v", popup.Bounds, trigOpen.Bounds)
		}
		if math.Abs(float64(popup.Bounds.X-trigOpen.Bounds.X)) > 2 {
			t.Fatalf("expected calendar popover aligned to trigger start: popup=%+v trigger=%+v", popup.Bounds, trigOpen.Bounds)
		}
		if popup.Bounds.W >= trigOpen.Bounds.W-40 {
			t.Fatalf("expected compact calendar width rather than stretching to wide trigger: popup=%+v trigger=%+v", popup.Bounds, trigOpen.Bounds)
		}

		if err := tt.Click("Due date, required"); err != nil {
			t.Fatalf("toggle trigger closed: %v", err)
		}
		if _, ok := tt.AccessByRole(ui.RolePopup, ""); ok {
			t.Fatal("expected second click on trigger to close popover immediately")
		}
		if trigToggled, _ := tt.AccessByRole(ui.RolePopUpButton, "Due date, required"); !trigToggled.Focused {
			t.Fatal("expected focus on trigger after toggle close")
		}

		if err := tt.Click("Due date, required"); err != nil {
			t.Fatalf("reopen trigger: %v", err)
		}
		if err := tt.Click("May 15, 2026"); err != nil {
			t.Fatalf("click valid calendar day immediately after open: %v", err)
		}
		if _, ok := tt.AccessByRole(ui.RolePopup, ""); ok {
			t.Fatal("expected popover immediately dismissed after choosing day")
		}

		if got, _ := surface.Session.Get("$due"); got != "2026-05-15" {
			t.Fatalf("expected bound state 2026-05-15, got %#v (keys=%v)", got, surface.Session.ModifiedStateKeys())
		}
		trigAfterMouse, ok := tt.AccessByRole(ui.RolePopUpButton, "Due date, required")
		if !ok {
			t.Fatalf("missing trigger after mouse pick")
		}
		if trigAfterMouse.Expanded {
			t.Fatal("expected popover closed after choosing day")
		}
		if !trigAfterMouse.Focused {
			t.Fatal("expected focus restored to trigger after mouse pick")
		}
		if trigAfterMouse.Value == "" || trigAfterMouse.Value == datePlaceholder {
			t.Fatalf("expected formatted date accessible value, got %q", trigAfterMouse.Value)
		}
		if tt.HasExactText(datePlaceholder) {
			t.Fatalf("placeholder should disappear once date is selected, texts=%q", tt.Texts())
		}

		tt.Key(0, ui.KeyEnter)
		if _, ok := tt.AccessByRole(ui.RolePopup, ""); !ok {
			t.Fatal("expected popover opened by Enter key")
		}
		tt.Key(0, ui.KeyEscape)
		if _, ok := tt.AccessByRole(ui.RolePopup, ""); ok {
			t.Fatal("expected popover closed by Escape key")
		}
		trigAfterEsc, _ := tt.AccessByRole(ui.RolePopUpButton, "Due date, required")
		if !trigAfterEsc.Focused {
			t.Fatal("expected focus restored to trigger after Escape")
		}
		if got, _ := surface.Session.Get("$due"); got != "2026-05-15" {
			t.Fatalf("expected Escape to keep 2026-05-15, got %#v", got)
		}

		tt.Key(0, ui.KeyDown)
		if _, ok := tt.AccessByRole(ui.RolePopup, ""); !ok {
			t.Fatal("expected popover opened by Down key")
		}
		tt.Key(0, ui.KeyRight)
		if got, _ := surface.Session.Get("$due"); got != "2026-05-15" {
			t.Fatalf("expected browse movement not to commit before Enter, got %#v", got)
		}
		tt.Key(0, ui.KeyEnter)
		if got, _ := surface.Session.Get("$due"); got != "2026-05-16" {
			t.Fatalf("expected keyboard pick to commit 2026-05-16, got %#v", got)
		}
		trigAfterKey, _ := tt.AccessByRole(ui.RolePopUpButton, "Due date, required")
		if trigAfterKey.Expanded || !trigAfterKey.Focused {
			t.Fatalf("expected closed popover and focus on trigger after keyboard pick, info=%+v", trigAfterKey)
		}

		tt.Key(0, ui.KeySpace)
		if _, ok := tt.AccessByRole(ui.RolePopup, ""); !ok {
			t.Fatal("expected popover opened by Space key")
		}
		tt.ClickAt(ui.Point{X: 700, Y: 540})
		if _, ok := tt.AccessByRole(ui.RolePopup, ""); ok {
			t.Fatal("expected outside click to close popover")
		}

		if err := tt.Click("Due date, required"); err != nil {
			t.Fatalf("open for lower-bound check: %v", err)
		}
		if err := tt.Click("May 2, 2026"); err != nil {
			t.Fatalf("click below-min calendar day: %v", err)
		}
		if got, _ := surface.Session.Get("$due"); got != "2026-05-16" {
			t.Fatalf("expected below-min pick not to overwrite 2026-05-16, got %#v", got)
		}
		trigInvalidLow, _ := tt.AccessByRole(ui.RolePopUpButton, "Due date, required")
		if !trigInvalidLow.Invalid || !trigInvalidLow.Focused {
			t.Fatalf("expected invalid state and focus restored after below-min pick, info=%+v", trigInvalidLow)
		}
		if !tt.HasText("Choose May 5, 2026 or later") {
			t.Fatalf("expected lower-bound error alert, texts=%q", tt.Texts())
		}

		tt.Key(0, ui.KeyEnter)
		if err := tt.Click("May 25, 2026"); err != nil {
			t.Fatalf("click above-max calendar day: %v", err)
		}
		if got, _ := surface.Session.Get("$due"); got != "2026-05-16" {
			t.Fatalf("expected above-max pick not to overwrite 2026-05-16, got %#v", got)
		}
		if !tt.HasText("Choose May 20, 2026 or earlier") {
			t.Fatalf("expected upper-bound error alert, texts=%q", tt.Texts())
		}

		invalidRingPx := samplePixel(t, tt, trigInvalidLow.Bounds.X+trigInvalidLow.Bounds.W/2, trigInvalidLow.Bounds.Y-1)

		tt.Key(0, ui.KeyEnter)
		if err := tt.Click("May 18, 2026"); err != nil {
			t.Fatalf("click in-range recovery day: %v", err)
		}
		if got, _ := surface.Session.Get("$due"); got != "2026-05-18" {
			t.Fatalf("expected recovery pick 2026-05-18, got %#v", got)
		}
		trigRecovered, _ := tt.AccessByRole(ui.RolePopUpButton, "Due date, required")
		if trigRecovered.Invalid {
			t.Fatal("expected invalid state cleared after valid pick")
		}
		validRingPx := samplePixel(t, tt, trigRecovered.Bounds.X+trigRecovered.Bounds.W/2, trigRecovered.Bounds.Y-1)
		if invalidRingPx == validRingPx {
			t.Fatalf("expected error ring visual change between invalid (%v) and valid (%v) states", invalidRingPx, validRingPx)
		}

		if untracked := tt.Untracked(); len(untracked) > 0 {
			t.Fatalf("unexpected untracked reads: %v", untracked)
		}
		if owned := tt.OwnedWrites(); len(owned) > 0 {
			t.Fatalf("unexpected owned writes: %v", owned)
		}
	})

	t.Run("dark_theme_fallback_name_and_font_scale", func(t *testing.T) {
		surface := syntheticDateSurface(t, []string{
			`root = Col([DatePicker("", "")])`,
		})
		var reading Reading
		reading.Load(surface)

		darkSig := ui.NewSignal(false)
		tt := ui.NewTesterWith(func() {
			ui.Effect(func() {
				portrait.SetTheme(portrait.DefaultSpace, darkSig.Get())
			})
			reading.view(24)
		}, 520, 480, ui.TesterOptions{Now: now})
		t.Cleanup(tt.Close)

		trig, ok := tt.AccessByRole(ui.RolePopUpButton, "Date")
		if !ok {
			t.Fatalf("expected fallback accessible name Date, all=%+v", tt.AccessAll())
		}
		wantHeight := portrait.Form.Field * 1.5
		if math.Abs(float64(trig.Bounds.H-wantHeight)) > 1 {
			t.Fatalf("expected scaled trigger height %.1f, got %.1f", wantHeight, trig.Bounds.H)
		}
		lightPx := samplePixel(t, tt, trig.Bounds.X+trig.Bounds.W/2, trig.Bounds.Y+trig.Bounds.H/2)

		darkSig.Set(true)
		tt.Frame()
		darkPx := samplePixel(t, tt, trig.Bounds.X+trig.Bounds.W/2, trig.Bounds.Y+trig.Bounds.H/2)
		if lightPx == darkPx {
			t.Fatalf("expected trigger surface to adapt to dark theme: light=%v dark=%v", lightPx, darkPx)
		}

		if err := tt.Click("Date"); err != nil {
			t.Fatalf("click unlabelled trigger in dark theme: %v", err)
		}
		tt.Advance(200 * time.Millisecond)
		popup, ok := tt.AccessByRole(ui.RolePopup, "")
		if !ok {
			t.Fatal("expected dark-theme popover to open")
		}
		popDarkPx := samplePixel(t, tt, popup.Bounds.X+4, popup.Bounds.Y+4)
		if popDarkPx.R > 80 && popDarkPx.G > 80 && popDarkPx.B > 80 {
			t.Fatalf("expected dark-theme Portrait popover background, got %v", popDarkPx)
		}
		if untracked := tt.Untracked(); len(untracked) > 0 {
			t.Fatalf("unexpected untracked reads in dark theme: %v", untracked)
		}
	})
}
