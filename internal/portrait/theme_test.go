package portrait_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func TestThemeBridgesTheWebUIMyGoVariables(t *testing.T) {
	th := portrait.Theme()
	for _, tc := range []struct {
		name      string
		got, want ui.Color
	}{
		{"background", th.Background, portrait.Colors.Paper},
		{"surface", th.Surface, portrait.Colors.Paper},
		{"surface hover", th.SurfaceHover, portrait.Colors.Code},
		{"surface pressed", th.SurfacePressed, portrait.Colors.Chrome},
		{"text", th.Text, portrait.Colors.Ink},
		{"muted", th.TextMuted, portrait.Colors.Ink3},
		{"border", th.Border, portrait.Colors.LineStrong},
		{"accent", th.Accent, portrait.Colors.Accent},
		{"accent text", th.AccentText, portrait.Colors.OnAccent},
		{"accent hover", th.AccentHover, portrait.Materials.AccentRaisedHover.From},
		{"accent pressed", th.AccentPressed, portrait.Materials.AccentRaisedPress.From},
		{"danger", th.Danger, portrait.Colors.Danger},
		{"warning", th.Warning, portrait.Colors.Warn},
		{"focus", th.Focus, portrait.Colors.Accent},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}
	if th.Font != portrait.FontSans || th.FontSize != portrait.Type.UI.Size {
		t.Errorf("theme font %q %v, want %q %v", th.Font, th.FontSize, portrait.FontSans, portrait.Type.UI.Size)
	}
}

func TestWorkspaceNameStyleMatchesTheWebUI(t *testing.T) {
	s := portrait.Shell.WorkspaceName
	if s.Size != 14 || s.Leading != 18 || !near(s.Tracking, -0.07) || s.Family != portrait.FontSans {
		t.Errorf("workspace name %+v", s)
	}
}

func TestCommandResultsViewportFitsWholeRows(t *testing.T) {
	if portrait.Shell.ResultRows != 9 {
		t.Fatalf("ResultRows = %v, want 9", portrait.Shell.ResultRows)
	}
	top := portrait.Shell.CommandDialogTop(820)
	if top != portrait.Shell.CommandTop {
		t.Fatalf("dialog top at 820 = %v, want CommandTop %v", top, portrait.Shell.CommandTop)
	}
	if got, want := portrait.Shell.CommandResultsMaxHeight(top, 820), float32(7+37*9); got != want {
		t.Fatalf("results max height at 820 = %v, want %v", got, want)
	}
	shortTop := portrait.Shell.CommandDialogTop(360)
	if shortTop != 360.0/8 {
		t.Fatalf("dialog top at 360 = %v, want height/8 = %v", shortTop, 360.0/8)
	}
	short := portrait.Shell.CommandResultsMaxHeight(shortTop, 360)
	n := int((short - 7) / 37)
	if short != 7+37*float32(n) || n < 1 || n > 9 {
		t.Fatalf("short-window height %v is not 7+37n for n in 1..9", short)
	}
	tinyTop := portrait.Shell.CommandDialogTop(80)
	tiny := portrait.Shell.CommandResultsMaxHeight(tinyTop, 80)
	if tiny != 7+37 {
		t.Fatalf("very short window height %v, want one row 44", tiny)
	}
}

func TestPopupMenuTokensStayOnTheClosedLadder(t *testing.T) {
	if portrait.Form.MenuPad != 6 || portrait.Form.MenuRow != portrait.Sizes.Large || portrait.Form.PopupMenuMin != 220 {
		t.Fatalf("popup menu pad %v row %v min %v, want 6, Large %v and 220", portrait.Form.MenuPad, portrait.Form.MenuRow, portrait.Form.PopupMenuMin, portrait.Sizes.Large)
	}
	if portrait.Form.MenuMin != 180 {
		t.Fatalf("MenuMin = %v, want 180 for selects and other popovers", portrait.Form.MenuMin)
	}
	if portrait.Settings.ColumnPadTop != 34 || portrait.Settings.RailPadX != 16 || portrait.Settings.RailSearchPad != 14 || portrait.Settings.RailNavGap != 6 || portrait.Settings.RailGroupGap != 14 {
		t.Fatalf("Settings rail tokens = %+v, want ColumnPadTop 34 RailPadX 16 RailSearchPad 14 RailNavGap 6 RailGroupGap 14", portrait.Settings)
	}
	if portrait.Settings.SubRailWidth != 216 || portrait.Settings.SubRailPadX != 20 || portrait.Settings.SubRailPadY != 20 || portrait.Settings.SubRailGap != 6 || portrait.Settings.SubRailBar != 2.5 {
		t.Fatalf("Settings sub-rail tokens = %+v, want SubRailWidth 216 SubRailPadX 20 SubRailPadY 20 SubRailGap 6 SubRailBar 2.5", portrait.Settings)
	}
	if portrait.Settings.FormColumn != 880 || portrait.Settings.FormMin != 560 || portrait.Settings.Column != 720 {
		t.Fatalf("FormColumn %v FormMin %v Column %v, want 880, 560 and 720", portrait.Settings.FormColumn, portrait.Settings.FormMin, portrait.Settings.Column)
	}
	if portrait.SettingsShowPluginSections(portrait.Settings.FormMin + portrait.Settings.SubRailWidth - 1) {
		t.Fatal("plugin sections should collapse when the remaining form column is below FormMin")
	}
	if !portrait.SettingsShowPluginSections(portrait.Settings.FormMin + portrait.Settings.SubRailWidth) {
		t.Fatal("plugin sections should stay when the remaining form column is FormMin")
	}
}

func TestClearIsTransparentButNotTheZeroColor(t *testing.T) {
	if portrait.Clear == (ui.Color{}) || portrait.Clear.A != 0 {
		t.Errorf("clear %+v", portrait.Clear)
	}
}

func TestCommandResultsScrollYClampsToTheVisibleWindow(t *testing.T) {
	top := portrait.Shell.CommandDialogTop(820)
	visible := portrait.Shell.CommandResultsVisibleRows(top, 820)
	if visible != 9 {
		t.Fatalf("visible rows at 820 = %d, want 9", visible)
	}
	scrolled := float32(4 * 37)
	if got := portrait.Shell.CommandResultsScrollY(scrolled, 8, top, 820); got != scrolled {
		t.Errorf("scrolling to a fully visible row moved the scroll to %v, want unchanged %v", got, scrolled)
	}
	if got := portrait.Shell.CommandResultsScrollY(scrolled, 3, top, 820); got != 3*37 {
		t.Errorf("scrolling up past the top visible row = %v, want row aligned at top %v", got, 3*37)
	}
	if got := portrait.Shell.CommandResultsScrollY(scrolled, 13, top, 820); got != 5*37 {
		t.Errorf("scrolling down past the bottom visible row = %v, want row aligned at bottom %v", got, 5*37)
	}
	if got := portrait.Shell.CommandResultsScrollY(0, 0, top, 820); got != 0 {
		t.Errorf("first row at rest = %v, want 0", got)
	}
	if got := portrait.Shell.CommandResultsEndScrollY(19, top, 820); got != 10*37 {
		t.Errorf("bottom snap = %v, want whole-row bottom alignment %v", got, 10*37)
	}
}
