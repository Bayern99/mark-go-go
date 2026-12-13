package nativefeynman

import (
	"image/color"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestControlButtonUsesActionSecondary(t *testing.T) {
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(24)).Children(func() {
			controlButton("Refresh", "Refresh Feynman CLI settings")
		})
	}, 360, 120)
	app.Frame()
	assertActionLook(t, app, "Refresh Feynman CLI settings", "Refresh", portrait.ActionSecondary, false)
}

func TestPackageUpdateAndDiagnosticsUseActionSecondary(t *testing.T) {
	p := fixtureSettingsPanel()
	p.state.packages = &feynman.CLIPackageListResult{Parsed: true, Packages: []feynman.CLIPackageEntry{
		{Name: "reader-notes", Description: "Local notes", Kind: "skill", Installed: true},
	}}
	packages := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() { p.packageSettings() })
	}, 900, 700)
	packages.Frame()
	assertActionLook(t, packages, "Update reader-notes", "Update", portrait.ActionSecondary, false)

	diagnostics := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() { p.statusSettings() })
	}, 900, 700)
	diagnostics.Frame()
	for _, label := range []string{"Run feynman setup preview", "Launch the Feynman setup wizard in Terminal", "Refresh Feynman CLI settings"} {
		title := map[string]string{
			"Run feynman setup preview":                   "Verify Preview",
			"Launch the Feynman setup wizard in Terminal": "Run Setup in Terminal",
			"Refresh Feynman CLI settings":                "Refresh",
		}[label]
		assertActionLook(t, diagnostics, label, title, portrait.ActionSecondary, false)
	}
}

func TestNonHostConfirmUsesActionRoles(t *testing.T) {
	p := &panel{state: newPaneState("/workspace")}
	question := feynman.ResearchUpdate{
		Kind:      "confirm",
		RequestID: "request-confirm",
		Text:      "Continue with the research?",
		Options: []feynman.ResearchOption{
			{ID: "keep", Name: "Keep going"},
			{ID: "stop", Name: "Stop now"},
		},
	}
	app := ui.NewTester(func() { p.question(question) }, 520, 360)
	app.Frame()
	assertActionLook(t, app, "Answer Keep going", "Keep going", portrait.ActionSecondary, false)
	assertActionLook(t, app, "Answer Stop now", "Stop now", portrait.ActionPrimary, false)
}

func TestAlphaXivSignInIsSecondaryWhileSearchSaveStaysPrimary(t *testing.T) {
	p := fixtureSettingsPanel()
	p.state.alphaStatus = &feynman.CLIAlphaStatusResult{Parsed: true}
	p.searchProvider = "auto"
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
			p.searchSettings()
			p.alphaSettings()
		})
	}, 900, 1100)
	app.Frame()
	assertActionLook(t, app, "Sign in to alphaXiv using Terminal", "Sign in to alphaXiv in Terminal", portrait.ActionSecondary, false)
	assertActionLook(t, app, "Set the selected web search provider and API key", "Save", portrait.ActionPrimary, false)
}

func TestResetToAutoUsesDangerText(t *testing.T) {
	p := fixtureSettingsPanel()
	p.searchProvider = "exa"
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() { p.searchSettings() })
	}, 900, 700)
	app.Frame()
	assertActionLook(t, app, "Reset search routing to automatic", "Reset to Auto", portrait.ActionSecondary, true)
}

func TestClearQueueUsesDangerText(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.queue = feynman.ResearchQueueState{Steering: []string{"steer the next turn"}, FollowUp: []string{"ask a follow-up"}}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(16)).Children(func() {
			p.composer()
		})
	}, 480, 360)
	app.Frame()
	assertActionLook(t, app, "Clear queued research messages", "Clear queue", portrait.ActionSecondary, true)
}

func assertActionLook(t *testing.T, app *ui.Tester, label, title string, want portrait.Look, dangerText bool) {
	t.Helper()
	info, ok := app.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("missing %q", label)
	}
	got := classifyActionLook(app, info.Bounds, title, label, info.Bounds.H)
	if got.look != want || got.dangerText != dangerText {
		t.Fatalf("%q look = %v dangerText=%v, want %v dangerText=%v (accent=%v relief=%d ink=%d)",
			label, lookName(got.look), got.dangerText, lookName(want), dangerText, got.accent, got.relief, got.dangerInk)
	}
}

type actionLook struct {
	look       portrait.Look
	dangerText bool
	accent     bool
	relief     int
	dangerInk  int
}

func classifyActionLook(app *ui.Tester, b ui.Rect, title, label string, size float32) actionLook {
	prod := measureLook(app, b)
	candidates := []portrait.Look{portrait.Raised, portrait.ActionSecondary, portrait.Accent, portrait.ActionPrimary}
	best, bestDist := portrait.Look(-1), 1<<30
	for _, look := range candidates {
		ref := measureRefLook(title, label, portrait.ButtonSpec{Look: look, Size: size})
		dist := absInt(prod.relief-ref.relief) + 400*boolInt(prod.accent != ref.accent)
		if dist < bestDist {
			best, bestDist = look, dist
		}
	}
	return actionLook{look: best, dangerText: prod.dangerInk > 8, accent: prod.accent, relief: prod.relief, dangerInk: prod.dangerInk}
}

func measureRefLook(title, label string, spec portrait.ButtonSpec) actionLook {
	if spec.Size == 0 {
		spec.Size = portrait.Sizes.Regular
	}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(40)).Children(func() {
			portrait.ButtonWith(title, label, spec)
		})
	}, 480, 140)
	app.Frame()
	info, _ := app.AccessByRole(ui.RoleButton, label)
	return measureLook(app, info.Bounds)
}

func measureLook(app *ui.Tester, b ui.Rect) actionLook {
	img := app.Image()
	face := img.RGBAAt(int(b.X)+5, int(b.Y+b.H/2))
	lip := img.RGBAAt(int(b.X)+5, int(b.Y+b.H)-2)
	under := img.RGBAAt(int(b.X+b.W/2), int(b.Y+b.H)+2)
	faceLuma := int(face.R) + int(face.G) + int(face.B)
	lipLuma := int(lip.R) + int(lip.G) + int(lip.B)
	underLuma := int(under.R) + int(under.G) + int(under.B)
	tok := portrait.Resolve(portrait.DefaultSpace, false)
	paper := tok.Colors.Paper
	accent := tok.Colors.Accent
	accentDist := colorDist(face, color.RGBA{R: accent.R, G: accent.G, B: accent.B, A: 255})
	paperDist := colorDist(face, color.RGBA{R: paper.R, G: paper.G, B: paper.B, A: 255})
	danger := tok.Tones.Danger.Ink
	dangerInk := 0
	for y := int(b.Y) + 2; y < int(b.Y+b.H)-2; y++ {
		for x := int(b.X) + 4; x < int(b.X+b.W)-4; x++ {
			px := img.RGBAAt(x, y)
			if colorDist(px, color.RGBA{R: danger.R, G: danger.G, B: danger.B, A: 255}) < 40 {
				dangerInk++
			}
		}
	}
	return actionLook{
		accent:    accentDist < paperDist,
		relief:    (faceLuma - lipLuma) + (faceLuma - underLuma),
		dangerInk: dangerInk,
	}
}

func boolInt(on bool) int {
	if on {
		return 1
	}
	return 0
}

func colorDist(a color.RGBA, b color.RGBA) int {
	return absInt(int(a.R)-int(b.R)) + absInt(int(a.G)-int(b.G)) + absInt(int(a.B)-int(b.B))
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func lookName(look portrait.Look) string {
	switch look {
	case portrait.ActionPrimary:
		return "ActionPrimary"
	case portrait.ActionSecondary:
		return "ActionSecondary"
	case portrait.Raised:
		return "Raised"
	case portrait.Accent:
		return "Accent"
	default:
		return "other"
	}
}
