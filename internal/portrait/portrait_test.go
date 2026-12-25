package portrait_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
)

func TestFontStacksMatchTheirLockedValues(t *testing.T) {
	for _, tc := range []struct{ name, got, want string }{
		{"sans", portrait.FontSans, "Inter, IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI"},
		{"display", portrait.FontDisplay, "Inter Display, Inter, IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI"},
		{"mono", portrait.FontMono, "IBM Plex Mono, IBM Plex Sans SC, PingFang SC, Microsoft YaHei UI"},
		{"icons", portrait.FontIcons, "Phosphor"},
		{"welcome", portrait.FontWelcome, "Libertinus Sans"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s stack = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestTypeScaleMatchesItsLockedValues(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		got                     portrait.TypeStyle
		size, leading, tracking float32
		family                  string
	}{
		{"display", portrait.Type.Display, 28, 36, -0.56, portrait.FontSans},
		{"title", portrait.Type.Title, 20, 28, -0.24, portrait.FontSans},
		{"reading", portrait.Type.Reading, 16, 28, 0, portrait.FontSans},
		{"small", portrait.Type.Small, 14, 22, 0, portrait.FontSans},
		{"ui", portrait.Type.UI, 13, 18, 0, portrait.FontSans},
		{"control", portrait.Type.Control, 13, 20, 0, portrait.FontSans},
		{"meta", portrait.Type.Meta, 12, 16, 0, portrait.FontSans},
		{"code", portrait.Type.Code, 13, 22, 0, portrait.FontMono},
		{"h4", portrait.Type.H4, 15, 28, 0, portrait.FontSans},
		{"h5", portrait.Type.H5, 14, 28, 0, portrait.FontSans},
		{"h6", portrait.Type.H6, 13, 28, 0, portrait.FontSans},
	} {
		s := tc.got
		if s.Size != tc.size || s.Leading != tc.leading || !near(s.Tracking, tc.tracking) || s.Family != tc.family {
			t.Errorf("%s = %+v, want %v/%v tracking %v in %q", tc.name, s, tc.size, tc.leading, tc.tracking, tc.family)
		}
	}
}

func TestWelcomeCoverTokens(t *testing.T) {
	title := portrait.Shell.WelcomeTitle
	if title.Family != portrait.FontWelcome || title.Size != 49.5 || !near(title.Leading, 57) || !near(title.Tracking, 0.099) {
		t.Fatalf("welcome title = %+v, want Libertinus Sans 49.5/57 with +0.002em tracking", title)
	}
	if portrait.Shell.WelcomeTitleCompact.Size != 36.5 || portrait.Shell.WelcomeSubtitleCompact.Size != 18 {
		t.Fatalf("compact welcome type = %g/%g, want 36.5/18", portrait.Shell.WelcomeTitleCompact.Size, portrait.Shell.WelcomeSubtitleCompact.Size)
	}
	if portrait.Shell.WelcomeGutterRatio != 0.065 || portrait.Shell.WelcomeSubtitleWidth != 0.4 {
		t.Fatalf("welcome measures = %.3f/%.1f, want 0.065/0.4", portrait.Shell.WelcomeGutterRatio, portrait.Shell.WelcomeSubtitleWidth)
	}
	if portrait.Shell.WelcomeRecentRow != 22 {
		t.Fatalf("welcome recent row = %.0f, want 22", portrait.Shell.WelcomeRecentRow)
	}
}

func TestNoTextStyleIsSmallerThanTwelve(t *testing.T) {
	typeStyle := reflect.TypeOf(portrait.TypeStyle{})
	typeScale := reflect.ValueOf(portrait.Type)
	for i := 0; i < typeScale.NumField(); i++ {
		field := typeScale.Field(i)
		if field.Type() != typeStyle {
			continue
		}
		if size := field.FieldByName("Size").Float(); size < 12 {
			t.Errorf("Type.%s.Size = %v, want at least 12px", typeScale.Type().Field(i).Name, size)
		}
	}

	tok := portrait.Resolve(portrait.DefaultSpace, false)
	reader := reflect.ValueOf(tok.Reader)
	for i := 0; i < reader.NumField(); i++ {
		field := reader.Field(i)
		if field.Kind() != reflect.Float32 && field.Kind() != reflect.Float64 {
			continue
		}
		if size := field.Float(); size < 12 {
			t.Errorf("Reader.%s = %v, want at least 12px", reader.Type().Field(i).Name, size)
		}
	}
}

func TestDisplayFamilyKeepsItsSizeAndTightensTracking(t *testing.T) {
	h1 := portrait.Type.Display.In(portrait.FontDisplay)
	if font := h1.Font(600); font.Family != portrait.FontDisplay || font.Size != 28 || font.Weight != 600 {
		t.Fatalf("display h1 font %+v, want 28px Inter Display stack", font)
	}
	if h1.RenderedSize() != h1.Size || h1.Leading != 36 || !near(h1.LineHeight(), 36.0/28) {
		t.Fatalf("display h1 %+v renders at %v with line height %v, want 28/36 unadjusted", h1, h1.RenderedSize(), h1.LineHeight())
	}
	h2 := portrait.Type.Title.In(portrait.FontDisplay)
	if h2.RenderedSize() != 20 || h2.Leading != 28 {
		t.Fatalf("display h2 %+v, want 20/28", h2)
	}
	if !(h1.Tracking < h2.Tracking && h2.Tracking < 0) || !near(h1.Tracking/h1.Size, -0.02) || !near(h2.Tracking/h2.Size, -0.012) {
		t.Fatalf("tracking h1 %v h2 %v, want -0.02em then -0.012em: tighter as the size grows", h1.Tracking, h2.Tracking)
	}
	if got := h1.Font(600).LetterSpacing; got != h1.Tracking {
		t.Fatalf("display h1 font letter spacing %v, want its tracking %v", got, h1.Tracking)
	}
	if got := h2.Font(600).LetterSpacing; got != h2.Tracking {
		t.Fatalf("display h2 font letter spacing %v, want its tracking %v", got, h2.Tracking)
	}
	for name, style := range map[string]portrait.TypeStyle{"h3": portrait.Type.H3, "opening": portrait.OpeningTitle(), "reading": portrait.Type.Reading} {
		if got := style.Font(600).LetterSpacing; got != 0 {
			t.Fatalf("%s font letter spacing %v, want untracked", name, got)
		}
	}
	if body := portrait.Type.Reading; body.Font(400).Size != 16 || body.Family != portrait.FontSans || body.Tracking != 0 {
		t.Fatalf("reading style %+v, want untracked 16px Inter", body)
	}
	if code := portrait.Type.Code.LineHeight(); !near(code, 22.0/13) {
		t.Fatalf("code line height %v, want 22/13", code)
	}
}

func TestColorsMatchTheirLockedValues(t *testing.T) {
	c := portrait.Resolve(portrait.DefaultSpace, false).Colors
	accent, warn, danger := style.Hex("#2E5D8C"), style.Hex("#815F25"), style.Hex("#AB372F")
	for _, tc := range []struct {
		name string
		got  style.Color
		want style.Color
	}{
		{"chrome", c.Chrome, style.Hex("#FFFFFF").Mix(style.Hex("#1D1B1C"), 0.05)},
		{"paper", c.Paper, style.Hex("#FFFFFF")},
		{"code", c.Code, style.Hex("#FBF7EE")},
		{"ink", c.Ink, style.Hex("#1D1B1C")},
		{"ink-2", c.Ink2, style.Hex("#48484D")},
		{"ink-3", c.Ink3, style.Hex("#6E6E73")},
		{"ink-4", c.Ink4, style.Hex("#A1A1A6")},
		{"line", c.Line, style.RGBA(0, 0, 0, 0.08)},
		{"line-strong", c.LineStrong, style.RGBA(0, 0, 0, 0.16)},
		{"fill", c.Fill, style.RGBA(0, 0, 0, 0.045)},
		{"fill-hover", c.FillHover, style.RGBA(0, 0, 0, 0.07)},
		{"fill-strong", c.FillStrong, style.RGBA(0, 0, 0, 0.11)},
		{"accent", c.Accent, accent},
		{"on-accent", c.OnAccent, style.Hex("#FFFFFF")},
		{"accent-soft", c.AccentSoft, accent.Alpha(0.1)},
		{"success", c.Success, style.Hex("#1A6840")},
		{"warn", c.Warn, warn},
		{"warn-soft", c.WarnSoft, warn.Alpha(0.09)},
		{"danger", c.Danger, danger},
		{"danger-soft", c.DangerSoft, danger.Alpha(0.08)},
		{"content-note", c.Note, accent},
		{"content-note-soft", c.NoteSoft, accent.Alpha(0.1)},
		{"content-warning", c.Warning, warn},
		{"content-warning-soft", c.WarningSoft, warn.Alpha(0.09)},
		{"content-caution", c.Caution, danger},
		{"content-caution-soft", c.CautionSoft, danger.Alpha(0.08)},
		{"focus", c.Focus, accent.Alpha(0.28)},
		{"scrim", c.Scrim, style.RGBA(29, 27, 28, 0.08)},
	} {
		if !sameColor(tc.got, tc.want) {
			t.Errorf("%s = %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}
}

func TestDarkColorsMatchTheirLockedValues(t *testing.T) {
	tok := portrait.Resolve(portrait.DefaultSpace, true)
	c := tok.Colors
	accent := style.Hex("#B0D8E8")
	for _, tc := range []struct {
		name string
		got  style.Color
		want style.Color
	}{
		{"paper", c.Paper, style.Hex("#1A1A1A")},
		{"code", c.Code, style.Hex("#25211C")},
		{"ink", c.Ink, style.Hex("#F2F3F4")},
		{"ink-2", c.Ink2, style.Hex("#CDD1D3")},
		{"ink-3", c.Ink3, style.Hex("#959DA2")},
		{"line", c.Line, style.RGBA(255, 255, 255, 0.1)},
		{"line-strong", c.LineStrong, style.RGBA(255, 255, 255, 0.2)},
		{"accent", c.Accent, accent},
		{"on-accent", c.OnAccent, style.Hex("#0E100F")},
		{"accent-soft", c.AccentSoft, accent.Alpha(0.16)},
		{"success", c.Success, style.Hex("#A4C2A8")},
		{"warn", c.Warn, style.Hex("#D8C37C")},
		{"danger", c.Danger, style.Hex("#F6AD8F")},
		{"focus", c.Focus, accent.Alpha(0.4)},
	} {
		if !sameColor(tc.got, tc.want) {
			t.Errorf("%s = %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}
	if g := tok.Materials.GlassSelected; !sameColor(g, style.Hex("#1A1A1A").Alpha(0.85)) {
		t.Errorf("dark glass-selected %+v", g)
	}
	if echo := tok.Materials.Echo; !sameColor(echo, style.RGBA(255, 255, 255, 0.14)) {
		t.Errorf("dark echo %+v", echo)
	}
}

func TestMaterialsMatchTheirLockedValues(t *testing.T) {
	black := func(a float32) style.Color { return style.RGBA(0, 0, 0, a) }
	white := func(a float32) style.Color { return style.RGBA(255, 255, 255, a) }
	accent := style.Hex("#2E5D8C")
	glow := func(a float32) style.Color { return accent.Alpha(a) }
	edge := func(a float32) style.Color { return accent.Mix(style.RGB(0, 0, 0), 0.35).Alpha(a) }
	paper, ink := style.Hex("#ffffff"), style.Hex("#1D1B1C")
	m := portrait.Resolve(portrait.DefaultSpace, false).Materials
	for _, tc := range []struct {
		name     string
		got      portrait.Surface
		from, to style.Color
		shadows  []portrait.Shadow
	}{
		{"raised", m.Raised, paper, paper.Mix(ink, 0.02), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, white(0.90)), lockedIn(0, 0, 0, 0.5, black(0.11)), lockedOut(0, 1, 2, 0, black(0.05)), lockedOut(0, 2, 6, -2, black(0.04))}},
		{"raised-hover", m.RaisedHover, paper, paper.Mix(ink, 0.015), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, white(0.95)), lockedIn(0, 0, 0, 0.5, black(0.14)), lockedOut(0, 1, 3, 0, black(0.07)), lockedOut(0, 4, 10, -3, black(0.07))}},
		{"raised-press", m.RaisedPress, paper.Mix(ink, 0.07), paper.Mix(ink, 0.07), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, style.Transparent), lockedIn(0, 0, 0, 0.5, black(0.18)), lockedOut(0, 0.5, 1, 0, black(0.03)), lockedOut(0, 0, 0, 0, style.Transparent)}},
		{"accent-raised", m.AccentRaised, accent, accent, []portrait.Shadow{
			lockedIn(0, 1, 0, 0, white(0.18)), lockedIn(0, 0, 0, 0.5, edge(0.5)), lockedOut(0, 1, 2, 0, glow(0.25)), lockedOut(0, 4, 12, -4, glow(0.35))}},
		{"accent-raised-hover", m.AccentRaisedHover, accent.Mix(paper, 0.08), accent.Mix(paper, 0.08), []portrait.Shadow{
			lockedIn(0, 1, 0, 0, white(0.22)), lockedIn(0, 0, 0, 0.5, edge(0.5)), lockedOut(0, 2, 4, 0, glow(0.28)), lockedOut(0, 6, 16, -4, glow(0.42))}},
		{"accent-raised-press", m.AccentRaisedPress, accent.Mix(style.RGB(0, 0, 0), 0.1), accent.Mix(style.RGB(0, 0, 0), 0.1), []portrait.Shadow{
			lockedIn(0, 1, 2, 0, black(0.22)), lockedIn(0, 0, 0, 0.5, edge(0.55)), lockedOut(0, 0.5, 1, 0, glow(0.2)), lockedOut(0, 0, 0, 0, style.Transparent)}},
		{"card", m.Card, paper.Mix(accent, 0.018), paper.Mix(accent, 0.035), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, white(0.94)), lockedIn(0, 0, 0, 0.5, black(0.16)), lockedOut(0, 2, 6, -1, black(0.10))}},
		{"paper-capsule", m.PaperCapsule, paper, paper.Mix(ink, 0.012), []portrait.Shadow{
			lockedIn(0, 1, 0, 0, white(0.95)), lockedIn(0, 0, 0, 0.5, black(0.10)), lockedOut(0, 1.5, 4, -0.5, black(0.12))}},
		{"glass-capsule", m.GlassCapsule, white(0.94), white(0.94), []portrait.Shadow{
			lockedIn(0, 1, 0, 0, white(0.95)), lockedIn(0, 0, 0, 0.5, black(0.10)), lockedOut(0, 1.5, 4, -0.5, black(0.10))}},
		{"row", m.Row, black(0.055), black(0.055), nil},
		{"sunken", m.Sunken, black(0.05), black(0.05), []portrait.Shadow{lockedIn(0, 0, 0, 0.5, black(0.05))}},
		{"track", m.Track, black(0.085), black(0.085), nil},
		{"sheet", m.Sheet, paper, paper, []portrait.Shadow{
			lockedIn(0, 0, 0, 0.5, black(0.08)), lockedOut(0, 1, 2, 0, black(0.04))}},
		{"pop", m.Pop, paper, paper, []portrait.Shadow{
			lockedIn(0, 0, 0, 0.5, black(0.10)), lockedOut(0, 4, 14, 0, black(0.08)), lockedOut(0, 18, 44, -10, black(0.16))}},
		{"page", m.Page, paper, paper, []portrait.Shadow{
			lockedIn(0, 0, 0, 0.5, black(0.10)), lockedOut(0, 1, 2, 0, black(0.05)), lockedOut(0, 6, 20, -6, black(0.10))}},
	} {
		assertLockedSurface(t, tc.name, tc.got, tc.from, tc.to, tc.shadows)
	}
	for name, states := range map[string][3]portrait.Surface{
		"raised": {m.Raised, m.RaisedHover, m.RaisedPress},
		"accent": {m.AccentRaised, m.AccentRaisedHover, m.AccentRaisedPress},
	} {
		if len(states[0].Shadows) != len(states[1].Shadows) || len(states[1].Shadows) != len(states[2].Shadows) {
			t.Errorf("%s rest, hover and press have different shadow layers, so they cannot blend layer by layer", name)
		}
	}
}

func TestDarkMaterialsMatchTheirLockedValues(t *testing.T) {
	black := func(a float32) style.Color { return style.RGBA(0, 0, 0, a) }
	white := func(a float32) style.Color { return style.RGBA(255, 255, 255, a) }
	accent := style.Hex("#B0D8E8")
	paper, ink := style.Hex("#1A1A1A"), style.Hex("#F2F3F4")
	m := portrait.Resolve(portrait.DefaultSpace, true).Materials
	for _, tc := range []struct {
		name     string
		got      portrait.Surface
		from, to style.Color
		shadows  []portrait.Shadow
	}{
		{"raised", m.Raised, paper.Mix(ink, 0.085), paper.Mix(ink, 0.055), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, white(0.12)), lockedIn(0, 0, 0, 0.5, white(0.10)), lockedOut(0, 1, 2, 0, black(0.30)), lockedOut(0, 2, 6, -2, black(0.24))}},
		{"raised-hover", m.RaisedHover, paper.Mix(ink, 0.115), paper.Mix(ink, 0.085), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, white(0.16)), lockedIn(0, 0, 0, 0.5, white(0.14)), lockedOut(0, 1, 3, 0, black(0.34)), lockedOut(0, 4, 10, -3, black(0.30))}},
		{"raised-press", m.RaisedPress, paper.Mix(ink, 0.045), paper.Mix(ink, 0.035), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, style.Transparent), lockedIn(0, 0, 0, 0.5, white(0.12)), lockedOut(0, 0.5, 1, 0, black(0.20)), lockedOut(0, 0, 0, 0, style.Transparent)}},
		{"card", m.Card, paper.Mix(accent, 0.095), paper.Mix(accent, 0.055), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, white(0.12)), lockedIn(0, 0, 0, 0.5, white(0.05)), lockedOut(0, 2, 6, -1, black(0.40))}},
		{"paper-capsule", m.PaperCapsule, paper.Mix(ink, 0.06), paper.Mix(ink, 0.03), []portrait.Shadow{
			lockedIn(0, 1, 0, 0, white(0.14)), lockedIn(0, 0, 0, 0.5, white(0.08)), lockedOut(0, 1.5, 4, -0.5, black(0.42))}},
		{"glass-capsule", m.GlassCapsule, white(0.10), white(0.065), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, white(0.18)), lockedIn(0, 0, 0, 0.5, white(0.05)), lockedOut(0, 1.5, 4, -0.5, black(0.32))}},
		{"pop", m.Pop, paper.Mix(ink, 0.04), paper.Mix(ink, 0.04), []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, white(0.12)), lockedIn(0, 0, 0, 0.5, white(0.06)), lockedOut(0, 4, 14, 0, black(0.30)), lockedOut(0, 18, 44, -10, black(0.50))}},
		{"page", m.Page, paper, paper, []portrait.Shadow{
			lockedIn(0, 1, 0.5, 0, white(0.08)), lockedIn(0, 0, 0, 0.5, white(0.04)), lockedOut(0, 1, 2, 0, black(0.30)), lockedOut(0, 6, 20, -6, black(0.36))}},
	} {
		assertLockedSurface(t, tc.name, tc.got, tc.from, tc.to, tc.shadows)
	}
	assertLockedGlass(t, "glass", m.Glass, paper.Alpha(0.72), []portrait.Shadow{
		lockedOut(0, 0, 0, 0.5, black(0.40)), lockedOut(0, 8, 32, -8, black(0.40)),
	})
	assertLockedGlass(t, "glass-overlay", m.GlassOverlay, paper.Alpha(0.36), []portrait.Shadow{
		lockedOut(0, 0, 0, 0.5, black(0.50)), lockedOut(0, 4, 12, 0, black(0.24)), lockedOut(0, 24, 60, -12, black(0.55)),
	})
}

func TestGlassMatchesItsLockedValues(t *testing.T) {
	black := func(a float32) style.Color { return style.RGBA(0, 0, 0, a) }
	white := func(a float32) style.Color { return style.RGBA(255, 255, 255, a) }
	m := portrait.Resolve(portrait.DefaultSpace, false).Materials
	assertLockedGlass(t, "glass", m.Glass, style.Color{}, []portrait.Shadow{
		lockedOut(0, 0, 0, 0.5, black(0.08)), lockedOut(0, 8, 32, -8, black(0.14)),
	})
	assertLockedGlass(t, "glass-overlay", m.GlassOverlay, style.Color{}, []portrait.Shadow{
		lockedOut(0, 0, 0, 0.5, black(0.10)), lockedOut(0, 4, 12, 0, black(0.06)), lockedOut(0, 24, 60, -12, black(0.22)),
	})
	if s := m.GlassSelected; !sameColor(s, white(0.85)) {
		t.Errorf("glass-selected %+v", s)
	}
	if s := m.GlassHover; !sameColor(s, white(0.50)) {
		t.Errorf("glass-hover %+v", s)
	}
	if s := m.Echo; !sameColor(s, white(0.50)) {
		t.Errorf("echo %+v", s)
	}
}

func TestMotionMatchesTheWebUIBaseline(t *testing.T) {
	m := portrait.Motion
	for _, tc := range []struct {
		name string
		got  time.Duration
		want time.Duration
	}{
		{"press", m.Press, 45 * time.Millisecond},
		{"switch", m.Switch, 210 * time.Millisecond},
		{"expand", m.Expand, 210 * time.Millisecond},
		{"enter", m.Enter, 120 * time.Millisecond},
		{"menu", m.Menu, 200 * time.Millisecond},
		{"jump", m.Jump, 420 * time.Millisecond},
		{"morph", m.Morph, 100 * time.Millisecond},
		{"scenery", m.Scenery, 120 * time.Millisecond},
		{"hover", m.Hover, 0},
		{"celebration", m.Celebration, 1600 * time.Millisecond},
	} {
		if tc.got != tc.want {
			t.Errorf("duration-%s = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
	if got, want := m.EaseOut, (portrait.CubicBezier{X1: 0.23, Y1: 1, X2: 0.32, Y2: 1}); got != want {
		t.Errorf("ease-out %+v, want %+v", got, want)
	}
	if got, want := m.EaseInOut, (portrait.CubicBezier{X1: 0.32, Y1: 0.72, X2: 0, Y2: 1}); got != want {
		t.Errorf("ease-in-out %+v, want %+v", got, want)
	}
}

func TestCurvesEaseLikeTheirCSSCounterparts(t *testing.T) {
	ease := portrait.Motion.EaseOut.Easing()
	if ease(0) != 0 || ease(1) != 1 {
		t.Fatalf("endpoints %v %v", ease(0), ease(1))
	}
	if got := ease(0.5); got < 0.955 || got > 0.975 {
		t.Fatalf("ease-out(0.5) = %v, want ≈0.966", got)
	}
}

func lockedIn(x, y, blur, spread float32, c style.Color) portrait.Shadow {
	return portrait.Shadow{Inset: true, X: x, Y: y, Blur: blur, Spread: spread, Color: c}
}

func lockedOut(x, y, blur, spread float32, c style.Color) portrait.Shadow {
	return portrait.Shadow{X: x, Y: y, Blur: blur, Spread: spread, Color: c}
}

func assertLockedSurface(t *testing.T, name string, got portrait.Surface, from, to style.Color, shadows []portrait.Shadow) {
	t.Helper()
	if !sameColor(got.From, from) || !sameColor(got.To, to) {
		t.Errorf("%s fill %+v to %+v, want %+v to %+v", name, got.From, got.To, from, to)
	}
	if len(got.Shadows) != len(shadows) {
		t.Errorf("%s has %d shadow layers, want %d", name, len(got.Shadows), len(shadows))
		return
	}
	for i, want := range shadows {
		if !sameShadow(got.Shadows[i], want) {
			t.Errorf("%s layer %d = %+v, want %+v", name, i+1, got.Shadows[i], want)
		}
	}
}

func assertLockedGlass(t *testing.T, name string, got portrait.Glass, tint style.Color, rim []portrait.Shadow) {
	t.Helper()
	if !sameColor(got.Tint, tint) {
		t.Errorf("%s tint = %+v, want %+v", name, got.Tint, tint)
	}
	if len(got.Rim) != len(rim) {
		t.Errorf("%s rim has %d layers, want %d", name, len(got.Rim), len(rim))
		return
	}
	for i, want := range rim {
		if !sameShadow(got.Rim[i], want) {
			t.Errorf("%s rim layer %d = %+v, want %+v", name, i+1, got.Rim[i], want)
		}
	}
}

func near(a, b float32) bool { d := a - b; return d < 1e-3 && d > -1e-3 }

func sameColor(a, b style.Color) bool { return a == b }

func sameShadow(a, b portrait.Shadow) bool {
	return a.Inset == b.Inset && near(a.X, b.X) && near(a.Y, b.Y) && near(a.Blur, b.Blur) && near(a.Spread, b.Spread) && sameColor(a.Color, b.Color)
}
