//go:build premerge && !race

package nativeui

import (
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestRapidSpaceChangesSettleOnTheLatest(t *testing.T) {
	for _, screen := range []string{"Workspace", "Settings"} {
		t.Run(screen, func(t *testing.T) {
			shell, model, state, app := newSceneryApp(t, "FiveElements", ui.Preferences{})
			x, y := sceneryGap(t, app)
			selectSpace := func(name, _ string) {
				model.Spaces[model.Workspace.Root] = name
				state.Apply(*model)
				app.Frame()
			}
			if screen == "Settings" {
				openAppearanceSettings(t, shell, app)
				x, y = 24, 700
				selectSpace = func(_, label string) {
					if err := app.Click("Space: " + label); err != nil {
						t.Fatal(err)
					}
				}
			}
			pixel := func() [3]uint8 { return sceneryRGB(app, x, y) }
			selectSpace("JiaWood", "Jia Wood")
			for _, change := range []struct{ name, label string }{
				{"BingFire", "Bing Fire"}, {"WuEarth", "Wu Earth"},
			} {
				app.Advance(50 * time.Millisecond)
				before := pixel()
				selectSpace(change.name, change.label)
				if got := pixel(); got != before {
					t.Fatalf("selecting %s jumped from %v to %v on the input frame", change.label, before, got)
				}
				if !shell.sceneryPhase.active() {
					t.Fatalf("selecting %s stopped the running transition", change.label)
				}
			}
			app.Advance(portrait.Motion.Scenery + 20*time.Millisecond)
			if shell.sceneryPhase.active() || shell.sceneryShown.Name != "WuEarth" || shell.sceneryFromPlate != nil || !pixelWithin(pixel(), mustSpace(t, "WuEarth")) {
				t.Fatalf("rapid selection settled at %v with a running fade = %v", pixel(), shell.sceneryPhase.active())
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestWelcomePlateCrossfadesAndDropsAMissingPlate(t *testing.T) {
	store := plateStore(t, map[string][3]uint8{
		"five_elements_light": {20, 40, 180},
		"jia_wood_light":      {180, 40, 30},
		"bing_fire_light":     {20, 140, 40},
	})
	shell, model, state, app := newWelcomeApp(t, store, "welcome-plates", "FiveElements")
	if _, ok := store.Full("welcome-plates", mustSpace(t, "JiaWood"), false); !ok {
		t.Fatal("failed to warm Jia Wood")
	}
	probeX, probeY := plateProbe(t, app)
	before := sceneryRGB(app, probeX, probeY)
	if before == [3]uint8{255, 255, 255} {
		t.Fatal("warmed welcome plate did not paint")
	}
	model.Spaces[model.Workspace.Root] = "JiaWood"
	state.Apply(*model)
	app.Frame()
	if !shell.sceneryPhase.active() || shell.sceneryOpacity != 1 || shell.sceneryFromPlate == nil {
		t.Fatalf("plate fade opening = fading %v opacity %v retained %v", shell.sceneryPhase.active(), shell.sceneryOpacity, shell.sceneryFromPlate != nil)
	}
	if got := sceneryRGB(app, probeX, probeY); got != before {
		t.Fatalf("opening plate pixel %v, want the outgoing plate %v", got, before)
	}
	app.Advance(100 * time.Millisecond)
	if shell.sceneryOpacity <= 0 || shell.sceneryOpacity >= 1 || shell.sceneryFromPlate == nil {
		t.Fatalf("plate fade at 100ms = opacity %v retained %v", shell.sceneryOpacity, shell.sceneryFromPlate != nil)
	}
	app.Advance(portrait.Motion.Scenery)
	if shell.sceneryPhase.active() || shell.sceneryFromPlate != nil {
		t.Fatalf("settled plate fade leaked fading %v plate %v", shell.sceneryPhase.active(), shell.sceneryFromPlate != nil)
	}
	if _, ok := app.AccessByRole(ui.RoleImage, "Jia Wood welcome plate"); !ok {
		t.Fatal("settled welcome is missing Jia Wood's plate")
	}
	if got := sceneryRGB(app, probeX, probeY); got == before {
		t.Fatalf("settled plate pixel stayed on the outgoing color %v", got)
	}

	model.Spaces[model.Workspace.Root] = "WuEarth"
	state.Apply(*model)
	app.Frame()
	if shell.sceneryPhase.active() || shell.sceneryFromPlate != nil {
		t.Fatalf("missing plate faded: fading %v retained %v", shell.sceneryPhase.active(), shell.sceneryFromPlate != nil)
	}
	if _, ok := app.AccessByRole(ui.RoleImage, "Wu Earth welcome plate"); ok {
		t.Fatal("an unready plate left a photographic frame")
	}
	if got := sceneryRGB(app, probeX, probeY); got != [3]uint8{255, 255, 255} {
		t.Fatalf("unready welcome pixel %v, want paper", got)
	}
	if _, ok := store.Full("welcome-plates", mustSpace(t, "BingFire"), false); !ok {
		t.Fatal("failed to warm Bing Fire")
	}
	model.Spaces[model.Workspace.Root] = "BingFire"
	state.Apply(*model)
	app.Frame()
	app.Advance(portrait.Motion.Scenery)
	if _, ok := app.AccessByRole(ui.RoleImage, "Bing Fire welcome plate"); !ok {
		t.Fatal("a stale load replaced the latest plate")
	}
	if shell.sceneryFromPlate != nil {
		t.Fatal("the latest plate kept the outgoing reference")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWelcomeCoverUsesPortraitPrimaryAndSecondaryActions(t *testing.T) {
	app, _ := welcomeCoverApp(t, Model{Recents: []workspace.RecentWorkspace{{Name: "Field Notes", Root: "/field"}}})
	jiaWood, _ := portrait.SpaceNamed("JiaWood")
	tok := portrait.Resolve(jiaWood, false)
	title, ok := app.Find("A Place for Your Markdown")
	if !ok {
		t.Fatal("missing cover title")
	}
	subtitle, ok := app.Find("Open a folder to read and write, or start a blank page.")
	if !ok {
		t.Fatal("missing cover subtitle")
	}
	open := mustWelcomeAccess(t, app, ui.RoleButton, "Open Folder").Bounds
	doc := mustWelcomeAccess(t, app, ui.RoleButton, "New Document").Bounds
	if open.H != portrait.Sizes.Large || doc.H != portrait.Sizes.Large {
		t.Fatalf("action heights = %.0f/%.0f, want Sizes.Large %.0f", open.H, doc.H, portrait.Sizes.Large)
	}
	if open.X != title.X {
		t.Fatalf("Open Folder left = %.0f, want the cluster edge %.0f", open.X, title.X)
	}
	if doc.Y != open.Y || doc.X <= open.X+open.W {
		t.Fatalf("New Document = %+v, want the same row to the right of Open Folder %+v", doc, open)
	}
	if gap := open.Y - (subtitle.Y + subtitle.H); gap != portrait.Shell.WelcomeActionsGap {
		t.Fatalf("subtitle-to-actions gap = %.0f, want %.0f", gap, portrait.Shell.WelcomeActionsGap)
	}

	img := app.Image()
	openFace := welcomeRGB(img, int(open.X+8), int(open.Y+open.H/2))
	docFace := welcomeRGB(img, int(doc.X+8), int(doc.Y+doc.H/2))
	if d := welcomeColorDist(openFace, tok.Colors.Accent); d > 48 {
		t.Fatalf("Open Folder face %v is not AccentRaised (accent %v, dist %d)", openFace, tok.Colors.Accent, d)
	}
	if d := welcomeColorDist(docFace, tok.Materials.Raised.From); d > 48 {
		t.Fatalf("New Document face %v is not Raised (raised %v, dist %d)", docFace, tok.Materials.Raised.From, d)
	}
	if d := welcomeColorDist(docFace, tok.Colors.Accent); d < 80 {
		t.Fatalf("New Document face %v is too close to Accent %v; this view has one primary", docFace, tok.Colors.Accent)
	}

	for i, action := range []struct {
		name   string
		bounds ui.Rect
	}{{"Open Folder", open}, {"New Document", doc}} {
		b := action.bounds
		if i > 0 {
			img = app.Image()
		}
		assertWelcomeBevel(t, img, action.name, b)
		app.Press(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, 0)
		app.Advance(300 * time.Millisecond)
		if changed, total := welcomeChangedPixels(img, app.Image(), b); changed < total/4 {
			t.Errorf("pressing %q changes %d of %d pixels", action.name, changed, total)
		}
		app.Release(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		app.MoveTo(ui.Point{X: 0, Y: 0})
		app.Advance(300 * time.Millisecond)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestHomeWorkspaceEntryRequiresExplicitPresentationAndSettles(t *testing.T) {
	for _, tc := range []struct {
		name     string
		explicit bool
	}{
		{name: "explicit Home to Workspace presentation", explicit: true},
		{name: "page state without presentation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell, model, app := newHomeWorkspaceEntryApp(t, "metal-water-explicit", "MetalWater", false, ui.Preferences{}, true)
			if tc.explicit {
				shell.queueHomeWorkspaceEntry()
			}
			showHomeWorkspaceEntryTarget(model)
			app.Frame()
			if tc.explicit {
				if !shell.homeEntryPhase.active() || shell.homeEntryOpacity != 1 || shell.homeEntryPlate == nil {
					t.Fatalf("opening entry = active %v opacity %v plate %v", shell.homeEntryPhase.active(), shell.homeEntryOpacity, shell.homeEntryPlate != nil)
				}
				if got := shell.Plates.WindowFullCount(shell.WindowID); got != 1 {
					t.Fatalf("opening full plates = %d, want the existing cover slot", got)
				}
				gapX, gapY := sceneryGap(t, app)
				openingPixel := sceneryRGB(app, gapX, gapY)
				mustWelcomeAccess(t, app, ui.RoleMain, "Document")
				mustWelcomeAccess(t, app, ui.RoleNavigation, "Workspace navigation")
				if err := app.Click("Markdown source"); err != nil {
					t.Fatal(err)
				}
				app.Type("first frame")
				if got := model.DocumentText.Peek(); got != "first frame" {
					t.Fatalf("first-frame input = %q", got)
				}
				if shell.homeEntryOpacity <= 0 || shell.homeEntryOpacity >= 1 {
					t.Fatalf("entry opacity at midpoint = %v", shell.homeEntryOpacity)
				}
				middlePixel := sceneryRGB(app, gapX, gapY)
				app.Advance(portrait.Motion.Scenery + 20*time.Millisecond)
				if shell.homeEntryPhase.active() || shell.homeEntryPlate != nil || shell.homeEntryOpacity != 0 {
					t.Fatalf("settled entry = active %v opacity %v plate %v", shell.homeEntryPhase.active(), shell.homeEntryOpacity, shell.homeEntryPlate != nil)
				}
				if got := shell.Plates.WindowFullCount(shell.WindowID); got != 0 {
					t.Fatalf("settled full plates = %d, want 0", got)
				}
				settledPixel := sceneryRGB(app, gapX, gapY)
				if openingPixel == settledPixel || middlePixel == openingPixel || middlePixel == settledPixel {
					t.Fatalf("entry pixels opening %v middle %v settled %v", openingPixel, middlePixel, settledPixel)
				}
				if !pixelWithin(settledPixel, mustSpace(t, "MetalWater")) {
					t.Fatalf("settled pixel %v is not the target Space gradient", settledPixel)
				}
				uitest.AssertReactiveClean(t, app)
				return
			}
			if shell.homeEntryPhase.active() || shell.homeEntryPlate != nil {
				t.Fatal("an ordinary page update started the entry transition")
			}
			if got := shell.Plates.WindowFullCount(shell.WindowID); got != 0 {
				t.Fatalf("ordinary page update retained %d full plates", got)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}
