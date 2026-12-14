package portrait_test

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestTokensForThemeUniqueAcrossAll32Looks(t *testing.T) {
	type fingerprint struct {
		dark         bool
		background   s.Color
		surfaceHover s.Color
		focus        s.Color
	}
	seen := make(map[fingerprint]string, len(portrait.Spaces)*2)
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			tok := portrait.Resolve(space, dark)
			if tok == nil || tok.Theme == nil || tok.QuietTheme == nil {
				t.Fatalf("Resolve(%s, %v) returned incomplete tokens", space.Name, dark)
			}
			fp := fingerprint{
				dark:         tok.Theme.Dark,
				background:   tok.Theme.Background,
				surfaceHover: tok.Theme.SurfaceHover,
				focus:        tok.Theme.Focus,
			}
			label := space.Name + "/" + appearanceName(dark)
			if prev, exists := seen[fp]; exists {
				t.Fatalf("theme fingerprint collision between %s and %s: %+v", prev, label, fp)
			}
			seen[fp] = label

			if got, ok := portrait.LookupTokensForTheme(tok.Theme); !ok || got != tok {
				t.Fatalf("%s: LookupTokensForTheme(Theme) = (%v, %v), want (%s/%v, true)", label, got, ok, space.Name, dark)
			}
			if got, ok := portrait.LookupTokensForTheme(tok.QuietTheme); !ok || got != tok {
				t.Fatalf("%s: LookupTokensForTheme(QuietTheme) = (%v, %v), want (%s/%v, true)", label, got, ok, space.Name, dark)
			}
			if got := portrait.TokensForTheme(tok.Theme); got != tok {
				t.Fatalf("%s: TokensForTheme(Theme) returned %s/%v, want %s/%v", label, got.Space.Name, got.Dark, space.Name, dark)
			}
			if got := portrait.TokensForTheme(tok.QuietTheme); got != tok {
				t.Fatalf("%s: TokensForTheme(QuietTheme) returned %s/%v, want %s/%v", label, got.Space.Name, got.Dark, space.Name, dark)
			}
			dimmed := *tok.Theme
			dimmed.Accent = dimmed.InactiveAccent
			dimmed.AccentHover = dimmed.InactiveAccent
			dimmed.AccentPressed = dimmed.InactiveAccent
			if got, ok := portrait.LookupTokensForTheme(&dimmed); !ok || got != tok {
				t.Fatalf("%s: LookupTokensForTheme(dimmed copy) = (%v, %v), want (%s/%v, true)", label, got, ok, space.Name, dark)
			}
			if got := portrait.TokensForTheme(&dimmed); got != tok {
				t.Fatalf("%s: TokensForTheme(dimmed copy) returned %s/%v, want %s/%v", label, got.Space.Name, got.Dark, space.Name, dark)
			}
		}
	}
	if len(seen) != 32 {
		t.Fatalf("distinct theme fingerprints = %d, want 32", len(seen))
	}
}

func TestTokensRoundTripThroughContextAndPainterAcrossAll32Looks(t *testing.T) {
	spaceSig := ui.NewSignal(portrait.Spaces[0])
	darkSig := ui.NewSignal(false)
	var fromCtx, fromCur, fromPaint *portrait.Tokens
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Effect(func() {
			c.SetTheme(portrait.Resolve(spaceSig.Get(), darkSig.Get()).Theme)
		})
		ui.Effect(func() {
			fromCtx = portrait.TokensOf(c)
			fromCur = portrait.CurrentTokens()
		})
		ui.Box().Style(s.Width(20), s.Height(20)).Draw(func(p *ui.Painter, _ ui.Rect) {
			fromPaint = portrait.TokensIn(p)
		})
	}, 40, 40)
	for _, space := range portrait.Spaces {
		for _, dark := range []bool{false, true} {
			spaceSig.Set(space)
			darkSig.Set(dark)
			tt.Frame()
			want := portrait.Resolve(space, dark)
			if fromCtx != want || fromCur != want || fromPaint != want {
				t.Fatalf("%s/%v: ctx=%v cur=%v paint=%v, want %v", space.Name, dark, fromCtx, fromCur, fromPaint, want)
			}
		}
	}
}

func TestLookupTokensForUnknownThemeFallsBackExplicitly(t *testing.T) {
	cases := []struct {
		name     string
		theme    *ui.Theme
		wantDark bool
	}{
		{name: "nil", theme: nil, wantDark: false},
		{name: "zero", theme: &ui.Theme{}, wantDark: false},
		{name: "zero-dark", theme: &ui.Theme{Dark: true}, wantDark: true},
		{name: "mygo-light", theme: ui.LightTheme(), wantDark: false},
		{name: "mygo-dark", theme: ui.DarkTheme(), wantDark: true},
		{name: "custom-light", theme: &ui.Theme{Background: s.Hex("#123456")}, wantDark: false},
		{name: "custom-dark", theme: &ui.Theme{Dark: true, Background: s.Hex("#123456")}, wantDark: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := portrait.LookupTokensForTheme(tc.theme); ok || got != nil {
				t.Fatalf("LookupTokensForTheme(%s) = (%v, %v), want (nil, false)", tc.name, got, ok)
			}
			want := portrait.Resolve(portrait.DefaultSpace, tc.wantDark)
			if got := portrait.TokensForTheme(tc.theme); got != want {
				t.Fatalf("TokensForTheme(%s) = %s/%v, want %s/%v", tc.name, got.Space.Name, got.Dark, want.Space.Name, want.Dark)
			}
		})
	}
}

func TestApplyWindowThemeFollowsSpaceAndAppearanceSignals(t *testing.T) {
	spaceSig := ui.NewSignal(portrait.DefaultSpace)
	appSig := ui.NewSignal(portrait.System)
	var current *portrait.Tokens
	tt := ui.NewTester(func() {
		portrait.ApplyWindowTheme(spaceSig.Get, appSig.Get)
		ui.Effect(func() {
			current = portrait.CurrentTokens()
		})
		ui.Box().Style(s.Width(40), s.Height(40), s.Background(s.Palette.Background))
	}, 80, 80)
	tt.Frame()
	if current != portrait.Resolve(portrait.DefaultSpace, false) {
		t.Fatalf("initial tokens = %s/%v, want FiveElements/light", current.Space.Name, current.Dark)
	}
	tt.SetDark(true)
	tt.Frame()
	if current != portrait.Resolve(portrait.DefaultSpace, true) {
		t.Fatalf("system dark tokens = %s/%v, want FiveElements/dark", current.Space.Name, current.Dark)
	}
	jia, ok := portrait.SpaceNamed("JiaWood")
	if !ok {
		t.Fatal("missing JiaWood")
	}
	spaceSig.Set(jia)
	appSig.Set(portrait.Light)
	tt.Frame()
	if current != portrait.Resolve(jia, false) {
		t.Fatalf("forced light tokens = %s/%v, want JiaWood/light", current.Space.Name, current.Dark)
	}
	appSig.Set(portrait.Dark)
	tt.Frame()
	if current != portrait.Resolve(jia, true) {
		t.Fatalf("forced dark tokens = %s/%v, want JiaWood/dark", current.Space.Name, current.Dark)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 || len(tt.OwnedWrites()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v owned=%v", tt.Untracked(), tt.StaticEffects(), tt.OwnedWrites())
	}
}
