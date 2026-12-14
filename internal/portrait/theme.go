package portrait

import (
	"github.com/egoist/mygo/ui"
)

func ThemePtr(space Space, dark bool) *ui.Theme {
	return Resolve(space, dark).Theme
}

func QuietThemePtr(space Space, dark bool) *ui.Theme {
	return Resolve(space, dark).QuietTheme
}

func buildTheme(colors Palette, materials MaterialSet, dark bool) ui.Theme {
	base, selection, scrollbar := ui.LightTheme(), colors.Accent.Alpha(0.24), black(0.32)
	if dark {
		base, selection, scrollbar = ui.DarkTheme(), colors.Accent.Alpha(0.32), white(0.30)
	}
	t := *base
	t.Selection, t.Scrollbar, t.Success = selection, scrollbar, colors.Success
	t.Font, t.FontSize = FontSans, Type.UI.Size
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = colors.Paper, colors.Paper, colors.Code, colors.Chrome
	t.Text, t.TextMuted, t.Border = colors.Ink, colors.Ink3, colors.LineStrong
	t.Accent, t.AccentText = colors.Accent, colors.OnAccent
	t.AccentHover, t.AccentPressed = materials.AccentRaisedHover.From, materials.AccentRaisedPress.From
	t.Danger, t.Warning, t.Focus = colors.Danger, colors.Warn, colors.Accent
	return t
}

type ShellTokens struct {
	WorkspaceName, Section                    TypeStyle
	PageInset, PageRadius, PageBar            float32
	Strip, Row, SidebarWidth, DrawerEdge      float32
	CommandWidth, CommandTop, CommandRow      float32
	Documents, ResultRows, Swatch             float32
	CommandInput                              float32
	ResearchWidth, ResearchMin, ResearchMax   float32
	SidebarMin, SidebarMax, PageMin           float32
	WelcomeMinWidth, WelcomeMinHeight         float32
	WelcomeTitle, WelcomeTitleCompact         TypeStyle
	WelcomeKicker                             TypeStyle
	WelcomeSubtitle, WelcomeSubtitleCompact   TypeStyle
	WelcomeRecentName                         TypeStyle
	WelcomeChrome, WelcomeChromeButton        float32
	WelcomeRecentRow                          float32
	WelcomeGutterRatio, WelcomeSubtitleWidth  float32
	WelcomeKickerGap, WelcomeSubtitleGap      float32
	WelcomeActionsGap, WelcomeActionLinkGap   float32
	WelcomeFootnoteBottom, WelcomeClusterLift float32
}

var Shell = ShellTokens{
	WorkspaceName: TypeStyle{FontSans, Type.Small.Size, Type.UI.Leading, -0.005 * Type.Small.Size},
	Section:       TypeStyle{FontSans, Type.Meta.Size, Type.Meta.Leading, 0.02 * Type.Meta.Size},
	PageInset:     8,
	PageRadius:    Radii.L,
	PageBar:       40,
	Strip:         40,
	Row:           Sizes.Large,
	SidebarWidth:  248,
	DrawerEdge:    8,
	CommandWidth:  620,
	CommandTop:    96,
	CommandRow:    36,
	Documents:     8 * Sizes.Large,
	ResultRows:    9,
	Swatch:        16,
	CommandInput:  52,
	ResearchWidth: 376, ResearchMin: 310, ResearchMax: 800,
	SidebarMin: 180, SidebarMax: 420, PageMin: 412,
	WelcomeMinWidth: 720, WelcomeMinHeight: 520,
	WelcomeTitle:           TypeStyle{FontWelcome, 49.5, 57, 0.002 * 49.5},
	WelcomeTitleCompact:    TypeStyle{FontWelcome, 36.5, 42, 0.002 * 36.5},
	WelcomeKicker:          TypeStyle{FontSans, 12, 20, 0.18 * 12},
	WelcomeSubtitle:        TypeStyle{FontWelcome, 21, 32, 0},
	WelcomeSubtitleCompact: TypeStyle{FontWelcome, 18, 18 * 1.6, 0},
	WelcomeRecentName:      TypeStyle{FontSans, 13, 22, 0},
	WelcomeChrome:          72, WelcomeChromeButton: 40, WelcomeRecentRow: 22,
	WelcomeGutterRatio: 0.065, WelcomeSubtitleWidth: 0.4,
	WelcomeKickerGap: 12, WelcomeSubtitleGap: 14, WelcomeActionsGap: 30, WelcomeActionLinkGap: 12, WelcomeFootnoteBottom: 40, WelcomeClusterLift: 24,
}

const (
	commandResultsPad    float32 = 6
	commandResultsBorder float32 = 1
	commandResultsChrome         = commandResultsBorder + commandResultsPad
	commandResultsStride float32 = 37
)

func (s ShellTokens) CommandDialogTop(height float32) float32 {
	return min(s.CommandTop, height/8)
}

func (s ShellTokens) CommandResultsVisibleRows(top, height float32) int {
	avail := height - top - s.CommandInput - s.Strip
	inner := avail - commandResultsChrome
	if inner < 0 {
		inner = 0
	}
	n := int(inner / commandResultsStride)
	if n < 1 {
		n = 1
	}
	if maxRows := int(s.ResultRows); n > maxRows {
		n = maxRows
	}
	return n
}

func (s ShellTokens) CommandResultsMaxHeight(top, height float32) float32 {
	return commandResultsChrome + commandResultsStride*float32(s.CommandResultsVisibleRows(top, height))
}

func (s ShellTokens) CommandResultsWindow(y float32, count int, top, height float32) (first, end int, above, below float32) {
	visible := s.CommandResultsVisibleRows(top, height)
	start := min(max(0, int(y/commandResultsStride)), max(0, count-visible))
	first, end = max(0, start-visible), min(count, start+2*visible)
	return first, end, float32(first) * commandResultsStride, float32(count-end) * commandResultsStride
}

func (s ShellTokens) CommandResultsScrollY(currentY float32, index int, top, height float32) float32 {
	visible := s.CommandResultsVisibleRows(top, height)
	rowTop := commandResultsPad + float32(index)*commandResultsStride
	rowBottom := rowTop + s.CommandRow
	viewportInner := commandResultsPad + float32(visible)*commandResultsStride
	if rowTop-currentY < commandResultsPad {
		return float32(index) * commandResultsStride
	}
	if rowBottom-currentY > viewportInner {
		return float32(index-visible+1) * commandResultsStride
	}
	return currentY
}

func (s ShellTokens) CommandResultsEndScrollY(count int, top, height float32) float32 {
	return float32(max(0, count-s.CommandResultsVisibleRows(top, height))) * commandResultsStride
}

var Clear = white(0)
