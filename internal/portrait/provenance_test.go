package portrait_test

import (
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
)

const (
	sourceWebUI    = "webui@c6504af"
	sourceCOSS     = "coss@b2336c4"
	sourceArc      = "arc@adr-0013"
	sourceWuxing   = "wuxing@adr-0014"
	sourceWuxing21 = "wuxing@adr-0021"
	sourceDerived  = "portrait-derived"
)

var tokenProvenance = func() map[string]string {
	provenance := make(map[string]string)
	register := func(source, prefix string, fields ...string) {
		for _, field := range fields {
			provenance[prefix+"."+field] = source
		}
	}
	register(sourceWuxing, "Colors", "Paper", "Accent", "Ink", "OnAccent", "Success", "Warn", "Danger")
	register(sourceWebUI, "Colors", "Ink2", "Ink3", "Ink4")
	register(sourceDerived, "Colors",
		"Chrome", "Code",
		"Line", "LineStrong",
		"Fill", "FillHover", "FillStrong",
		"AccentSoft", "WarnSoft", "DangerSoft",
		"Note", "NoteSoft", "Tip", "TipSoft", "Important", "ImportantSoft", "Warning", "WarningSoft",
		"Caution", "CautionSoft",
		"Focus", "Scrim", "ModalScrim",
	)
	for _, name := range []string{"Neutral", "Accent", "Success", "Info", "Warning", "Danger"} {
		register(sourceDerived, "Tones."+name, "Solid", "OnSolid", "Ink", "Soft", "Wash", "Border", "Ring")
	}
	register(sourceDerived, "Radii", "XS", "S", "M", "L", "XL", "Pill", "Track", "Segment")
	register(sourceDerived, "Sizes", "Compact", "Regular", "Large")
	register(sourceWebUI, "Type", "Small", "UI", "Control", "Meta", "Code", "H4", "H5", "H6")
	register(sourceDerived, "Type", "H3", "CodeSmall")
	register(sourceDerived, "Type", "Display", "Title", "Reading", "Heading")
	register(sourceWuxing, "Spaces", "FiveElements", "WoodFire")
	register(sourceWuxing21, "Spaces", "JiaWood", "BingFire", "WuEarth", "GengMetal", "RenWater", "YiWood", "DingFire", "JiEarth", "XinMetal", "GuiWater", "WaterWood", "FireEarth", "EarthMetal", "MetalWater")
	register(sourceDerived, "DefaultSkeleton", "Period", "Base", "Glint")
	for _, surface := range []string{"Card", "GlassCapsule"} {
		register(sourceDerived, "Materials."+surface, "From", "To", "Shadows")
	}
	register(sourceDerived, "Materials", "Echo")
	register(sourceDerived, "Frame", "Inset", "InnerRadius")
	register(sourceDerived, "Form", "Field", "FieldCompact", "Radius", "PadX", "Gap", "AreaMin", "AreaCompact", "AreaPadY", "LabelGap", "HelpGap", "SelectMin", "SelectMax", "MenuRow", "MenuRadius", "MenuPad", "MenuMin", "MenuMax", "PopupMenuMin", "PopoverPad", "PopoverGap", "PopoverHeader", "PopoverWide", "DialogWidth", "DialogPad", "DialogGap", "ListMax", "BubbleRatio", "BubbleMax")
	register(sourceDerived, "Settings", "TopBar", "Column", "FormColumn", "FormMin", "ColumnPadX", "ColumnPadTop", "ColumnPadBottom", "RailPadX", "RailSearchPad", "RailNavGap", "RailGroupGap", "SubRailWidth", "SubRailPadX", "SubRailPadY", "SubRailGap", "SubRailBar", "GroupGap", "HeadingGap", "NavRow", "NavIconGap", "Collapse", "Row", "RowCompact", "RowPadX", "RowPadY", "RowGap", "DescriptionMax", "StatusDot", "SpaceAspect", "SpaceBannerWidth", "SpaceSelectionRing", "SpaceColumns", "SpaceCardMin", "SpaceGap")
	register(sourceDerived, "Shell", "WorkspaceName", "Section", "PageInset", "PageRadius", "PageBar", "Strip", "Row", "SidebarWidth", "DrawerEdge", "CommandWidth", "CommandTop", "CommandRow", "Documents", "ResultRows", "Swatch", "CommandInput", "ResearchWidth", "ResearchMin", "ResearchMax", "SidebarMin", "SidebarMax", "PageMin", "WelcomeMinWidth", "WelcomeMinHeight", "WelcomeTitle", "WelcomeTitleCompact", "WelcomeKicker", "WelcomeSubtitle", "WelcomeSubtitleCompact", "WelcomeRecentName", "WelcomeChrome", "WelcomeChromeButton", "WelcomeRecentRow", "WelcomeGutterRatio", "WelcomeSubtitleWidth", "WelcomeKickerGap", "WelcomeSubtitleGap", "WelcomeActionsGap", "WelcomeActionLinkGap", "WelcomeFootnoteBottom", "WelcomeClusterLift")
	register(sourceDerived, "Editor", "Body", "Code", "Column", "GutterLeft", "GutterRight", "BlockRadius", "BlockPadX", "BlockPadY", "TableCellPadX", "TableCellPadY", "TableRadius", "TableColumnMin", "TableColumnMax", "TableColumnResizeMin", "TableRowMin", "TableEdgeFade", "TableGutter", "TableHandle", "TablePin", "TableInsertZone", "TableIndicator", "ListGap", "NestedListGap", "ParagraphGap", "HeadingBefore", "HeadingAfter", "CodeBlockBottom", "ThematicBreakHeight", "QuoteBarWidth", "Hairline", "FocusScrimLight", "FocusScrimDark", "FocusScrimScroll", "FocusHysteresis", "FocusPadX", "FocusPadY", "FocusRadius")
	register(sourceDerived, "IconSizes", "XS", "S", "M", "L")
	register(sourceWebUI, "Motion", "Press", "Switch", "Expand", "Enter", "Menu", "Jump")
	register(sourceDerived, "Motion", "Morph", "Scenery", "Hover", "Celebration")
	register(sourceWebUI, "Motion.EaseOut", "X1", "Y1", "X2", "Y2")
	register(sourceWebUI, "Motion.EaseInOut", "X1", "Y1", "X2", "Y2")
	register(sourceDerived, "GenUI",
		"Card.From", "Card.To", "Card.Shadows",
		"CardRadius", "CardPadding", "CardGap", "SkeletonRadius",
		"StatusDot", "BackendCardHeight", "BackendCardBorder", "SelectionBorder", "BackendCardSelectedInset",
		"CommandWidth", "CommandMenuWidth", "ReadingBottom", "NoteRule",
		"MenuPad", "MenuRow",
		"Replacing",
		"Enter.Duration", "Enter.Stagger", "Enter.MaxStagger", "Enter.Rise", "Enter.Blur",
		"Enter.Ease.X1", "Enter.Ease.Y1", "Enter.Ease.X2", "Enter.Ease.Y2",
		"Shimmer.Period", "Shimmer.Base", "Shimmer.Glint",
		"Halo.Duration", "Halo.Ease.X1", "Halo.Ease.Y1", "Halo.Ease.X2", "Halo.Ease.Y2",
		"Halo.From", "Halo.To", "Halo.Center.X", "Halo.Center.Y", "Halo.Inset",
		"Halo.Fill.Stops", "Halo.Fill.Center.X", "Halo.Fill.Center.Y", "Halo.Fill.Radius", "Halo.Fill.Oklab",
		"Source.From", "Source.To", "Source.Shadows",
		"SourceHover.From", "SourceHover.To", "SourceHover.Shadows",
		"SourcePress.From", "SourcePress.To", "SourcePress.Shadows",
	)
	return provenance
}()

func TestEveryTokenDeclaresProvenance(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	ed := portrait.EditorFor(16, 13, 624)
	actual := make(map[string]struct{})
	for _, root := range []struct {
		name  string
		value any
	}{
		{"Colors", tok.Colors},
		{"Tones", tok.Tones},
		{"Radii", portrait.Radii},
		{"Sizes", portrait.Sizes},
		{"Type", portrait.Type},
		{"DefaultSkeleton", tok.Skeleton},
		{"Materials.Card", tok.Materials.Card},
		{"Materials.GlassCapsule", tok.Materials.GlassCapsule},
		{"Materials.Echo", tok.Materials.Echo},
		{"Frame", struct {
			Inset, InnerRadius float32
		}{portrait.FrameInset, portrait.FrameInnerRadius}},
		{"Form", portrait.Form},
		{"Settings", portrait.Settings},
		{"Shell", portrait.Shell},
		{"Editor", ed},
		{"IconSizes", portrait.IconSizes},
		{"GenUI", tok.GenUI},
		{"Motion", portrait.Motion},
	} {
		collectTokenPaths(root.name, reflect.ValueOf(root.value), actual)
	}

	for _, space := range portrait.Spaces {
		actual["Spaces."+space.Name] = struct{}{}
	}

	allowed := map[string]bool{sourceWebUI: true, sourceCOSS: true, sourceArc: true, sourceWuxing: true, sourceWuxing21: true, sourceDerived: true}
	var failures []string
	for path := range actual {
		source, ok := tokenProvenance[path]
		if !ok {
			failures = append(failures, path+" has no provenance")
		} else if !allowed[source] {
			failures = append(failures, path+" has unknown source "+source)
		}
	}
	for path := range tokenProvenance {
		if _, ok := actual[path]; !ok {
			failures = append(failures, path+" is registered but no longer exists")
		}
	}
	sort.Strings(failures)
	for _, failure := range failures {
		t.Error(failure)
	}
}

func TestTokensMatchTheirSource(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	if got, want := portrait.Radii, (portrait.RadiusScale{XS: 4, S: 6, M: 8, L: 12, XL: 16, Pill: 999, Track: 10, Segment: 8}); got != want {
		t.Errorf("Radii = %+v, want %+v", got, want)
	}
	if got, want := portrait.Sizes, (portrait.SizeScale{Compact: 22, Regular: 28, Large: 32}); got != want {
		t.Errorf("Sizes = %+v, want %+v", got, want)
	}
	if got, want := tok.Colors.ModalScrim, s.RGBA(29, 27, 28, 0.12); got != want {
		t.Errorf("ModalScrim = %+v, want %+v", got, want)
	}
	if got, want := portrait.Type.Heading, portrait.Type.Reading.In(portrait.FontDisplay); got != want {
		t.Errorf("Heading = %+v, want Reading.In(FontDisplay) = %+v", got, want)
	}
	if got, want := tok.Skeleton, (portrait.Skeleton{
		Period: 1300 * time.Millisecond,
		Base:   tok.Colors.Fill,
		Glint:  s.RGBA(253, 253, 253, 0.828),
	}); got != want {
		t.Errorf("Skeleton = %+v, want %+v", got, want)
	}
	if portrait.FrameInset != 4 || portrait.FrameInnerRadius != portrait.Radii.M || portrait.FrameInnerRadius+portrait.FrameInset != portrait.Radii.L {
		t.Errorf("Frame tokens = (%v, %v), want (4, %v) with inner+inset = %v", portrait.FrameInset, portrait.FrameInnerRadius, portrait.Radii.M, portrait.Radii.L)
	}

	if got, want := tok.Colors.Accent, s.Hex("#2E5D8C"); got != want {
		t.Errorf("Accent = %+v, want Five Elements' 石青 %+v", got, want)
	}
	if got, want := tok.Colors.Success, s.Hex("#1A6840"); got != want {
		t.Errorf("Success = %+v, want 荷叶绿 %+v", got, want)
	}

	accent := expectedTone(tok.Colors, tok.Colors.Accent, tok.Colors.Accent)
	neutral := expectedTone(tok.Colors, tok.Colors.Ink, tok.Colors.Ink2)
	neutral.Border = tok.Colors.Line
	for _, tc := range []struct {
		name      string
		got, want portrait.Tone
	}{
		{"Neutral", tok.Tones.Neutral, neutral},
		{"Accent", tok.Tones.Accent, accent},
		{"Success", tok.Tones.Success, expectedTone(tok.Colors, tok.Colors.Success, tok.Colors.Success)},
		{"Info", tok.Tones.Info, accent},
		{"Warning", tok.Tones.Warning, expectedTone(tok.Colors, tok.Colors.Warn, tok.Colors.Warn)},
		{"Danger", tok.Tones.Danger, expectedTone(tok.Colors, tok.Colors.Danger, tok.Colors.Danger)},
	} {
		if !sameToneFields(tc.got, tc.want) {
			t.Errorf("Tones.%s = %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}

	assertTokenSources(t, sourceWuxing, "Colors.Accent", "Colors.Paper", "Colors.Success", "Spaces.FiveElements", "Spaces.WoodFire")
	assertTokenSources(t, sourceWuxing21, "Spaces.JiaWood", "Spaces.BingFire", "Spaces.WuEarth", "Spaces.GengMetal", "Spaces.RenWater", "Spaces.YiWood", "Spaces.DingFire", "Spaces.JiEarth", "Spaces.XinMetal", "Spaces.GuiWater", "Spaces.WaterWood", "Spaces.FireEarth", "Spaces.EarthMetal", "Spaces.MetalWater")
	assertTokenSources(t, sourceDerived,
		"Colors.ModalScrim", "Colors.Code", "Type.Heading", "Type.Display", "Type.Title", "Type.Reading",
		"Sizes.Compact", "Sizes.Regular", "Sizes.Large",
		"DefaultSkeleton.Period", "DefaultSkeleton.Base", "DefaultSkeleton.Glint",
		"GenUI.StatusDot", "GenUI.BackendCardHeight", "GenUI.BackendCardBorder", "GenUI.SelectionBorder", "GenUI.BackendCardSelectedInset",
		"GenUI.CommandWidth", "GenUI.CommandMenuWidth", "GenUI.ReadingBottom", "GenUI.NoteRule",
		"GenUI.MenuPad", "GenUI.MenuRow",
		"Radii.XS", "Radii.S", "Radii.M", "Radii.L", "Radii.XL", "Radii.Pill", "Radii.Track", "Radii.Segment",
	)
}

func sameToneFields(a, b portrait.Tone) bool {
	return a.Solid == b.Solid && a.OnSolid == b.OnSolid && a.Ink == b.Ink && a.Soft == b.Soft && a.Wash == b.Wash && a.Border == b.Border && a.Ring == b.Ring
}

func expectedTone(p portrait.Palette, solid, ink s.Color) portrait.Tone {
	alpha := func(c s.Color, a float32) s.Color { return s.RGBA(c.R, c.G, c.B, a) }
	return portrait.Tone{
		Solid:   solid,
		OnSolid: p.OnAccent,
		Ink:     ink,
		Soft:    alpha(solid, 0.16),
		Wash:    alpha(solid, 0.08),
		Border:  alpha(ink, 0.72),
		Ring:    alpha(ink, 0.85),
	}
}

func assertTokenSources(t *testing.T, want string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if got := tokenProvenance[path]; got != want {
			t.Errorf("%s source = %q, want %q", path, got, want)
		}
	}
}

func collectTokenPaths(path string, value reflect.Value, paths map[string]struct{}) {
	if value.Kind() == reflect.Struct && value.Type() != reflect.TypeOf(s.Color{}) && value.Type() != reflect.TypeOf(portrait.TypeStyle{}) {
		typ := value.Type()
		for i := 0; i < value.NumField(); i++ {
			if typ.Field(i).PkgPath == "" {
				collectTokenPaths(path+"."+typ.Field(i).Name, value.Field(i), paths)
			}
		}
		return
	}
	paths[path] = struct{}{}
}
