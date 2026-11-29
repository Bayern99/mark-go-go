package portrait

import "github.com/egoist/mygo/ui"

func Theme() ui.Theme {
	base, selection, scrollbar := ui.LightTheme(), Colors.Accent.Alpha(0.24), black(0.32)
	if active.dark {
		base, selection, scrollbar = ui.DarkTheme(), Colors.Accent.Alpha(0.32), white(0.30)
	}
	t := *base
	t.Selection, t.Scrollbar, t.Success = selection, scrollbar, Colors.Success
	t.Font, t.FontSize = FontSans, Type.UI.Size
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = Colors.Paper, Colors.Paper, Colors.Code, Colors.Chrome
	t.Text, t.TextMuted, t.Border = Colors.Ink, Colors.Ink3, Colors.LineStrong
	t.Accent, t.AccentText = Colors.Accent, Colors.OnAccent
	t.AccentHover, t.AccentPressed = Materials.AccentRaisedHover.From, Materials.AccentRaisedPress.From
	t.Danger, t.Warning, t.Focus = Colors.Danger, Colors.Warn, Colors.Accent
	return t
}

type ShellTokens struct {
	WorkspaceName, Section                    TypeStyle
	PageInset, PageRadius, PageBar            float32
	Strip, Row, SidebarWidth, DrawerEdge      float32
	CommandWidth, CommandTop, CommandRow      float32
	Documents, Results, Swatch                float32
	CommandInput                              float32
	SpaceDotButton, SpaceDotCircle            float32
	ResearchWidth, ResearchMin, ResearchMax   float32
	SidebarMin, SidebarMax, PageMin           float32
	WelcomeMinWidth, WelcomeMinHeight         float32
	WelcomeTitle, WelcomeTitleCompact         TypeStyle
	WelcomeKicker                             TypeStyle
	WelcomeSubtitle, WelcomeSubtitleCompact   TypeStyle
	WelcomeButtonText, WelcomeRecentName      TypeStyle
	WelcomeChrome, WelcomeChromeButton        float32
	WelcomeActionHeight, WelcomeRecentRow     float32
	WelcomeGutterRatio, WelcomeSubtitleWidth  float32
	WelcomeKickerGap, WelcomeSubtitleGap      float32
	WelcomeActionsGap, WelcomeActionLinkGap   float32
	WelcomeFootnoteBottom, WelcomeClusterLift float32
}

var Shell = ShellTokens{
	WorkspaceName:  TypeStyle{FontSans, Type.Small.Size, Type.UI.Leading, -0.005 * Type.Small.Size},
	Section:        TypeStyle{FontSans, Type.Meta.Size, Type.Meta.Leading, 0.02 * Type.Meta.Size},
	PageInset:      8,
	PageRadius:     Radii.L,
	PageBar:        40,
	Strip:          40,
	Row:            Sizes.Large,
	SidebarWidth:   248,
	DrawerEdge:     8,
	CommandWidth:   620,
	CommandTop:     96,
	CommandRow:     36,
	Documents:      8 * Sizes.Large,
	Results:        10 * 36,
	Swatch:         16,
	CommandInput:   52,
	SpaceDotButton: Sizes.Compact, SpaceDotCircle: 10,
	ResearchWidth: 376, ResearchMin: 310, ResearchMax: 800,
	SidebarMin: 180, SidebarMax: 420, PageMin: 412,
	WelcomeMinWidth: 720, WelcomeMinHeight: 520,
	WelcomeTitle:           TypeStyle{FontWelcome, 49.5, 57, 0.002 * 49.5},
	WelcomeTitleCompact:    TypeStyle{FontWelcome, 36.5, 42, 0.002 * 36.5},
	WelcomeKicker:          TypeStyle{FontSans, 12, 20, 0.18 * 12},
	WelcomeSubtitle:        TypeStyle{FontWelcome, 21, 32, 0},
	WelcomeSubtitleCompact: TypeStyle{FontWelcome, 18, 18 * 1.6, 0},
	WelcomeButtonText:      TypeStyle{FontSans, 15, 24, 0},
	WelcomeRecentName:      TypeStyle{FontSans, 13, 22, 0},
	WelcomeChrome:          72, WelcomeChromeButton: 40, WelcomeActionHeight: 28, WelcomeRecentRow: 22,
	WelcomeGutterRatio: 0.065, WelcomeSubtitleWidth: 0.4,
	WelcomeKickerGap: 12, WelcomeSubtitleGap: 14, WelcomeActionsGap: 30, WelcomeActionLinkGap: 28, WelcomeFootnoteBottom: 40, WelcomeClusterLift: 24,
}

var Clear = white(0)
