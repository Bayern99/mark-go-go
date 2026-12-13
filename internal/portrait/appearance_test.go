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
			if got := portrait.TokensForTheme(&dimmed); got != tok {
				t.Fatalf("%s: TokensForTheme(dimmed copy) returned %s/%v, want %s/%v", label, got.Space.Name, got.Dark, space.Name, dark)
			}
		}
	}
	if len(seen) != 32 {
		t.Fatalf("distinct theme fingerprints = %d, want 32", len(seen))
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
