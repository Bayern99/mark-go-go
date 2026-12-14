package nativeui

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestWelcomeStageExactAvailableBounds(t *testing.T) {
	for _, tc := range []struct {
		name           string
		availW, availH float32
		stage          bool
	}{
		{name: "719x520 falls back to paper", availW: 719, availH: 520},
		{name: "720x519 falls back to paper", availW: 720, availH: 519},
		{name: "720x520 shows the full-window cover", availW: 720, availH: 520, stage: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const windowID = "welcome-bounds"
			store := welcomeFixtureStore(t, true, false)
			space := portrait.DefaultSpace
			if bitmap, ok := store.Full(windowID, space, false); !ok || bitmap == nil {
				t.Fatal("failed to warm the deterministic full-plate fixture")
			}
			shell := Shell{Plates: store, WindowID: windowID}
			width, height := int(tc.availW), int(tc.availH)
			app := ui.NewTester(func() {
				shell.MountModel(homeModel(), Actions{}, Slots{})
			}, float32(width), float32(height))
			app.Frame()
			page := mustWelcomeAccess(t, app, ui.RoleMain, "Document").Bounds
			_, photographed := app.AccessByRole(ui.RoleImage, space.Label+" welcome plate")
			if photographed != tc.stage {
				t.Fatalf("photographic stage = %v, want %v; available %.0fx%.0f", photographed, tc.stage, tc.availW, tc.availH)
			}
			if !tc.stage {
				if got := welcomeRGB(app.Image(), int(page.X+page.W-24), int(page.Y+page.H-24)); got != [3]uint8{255, 255, 255} {
					t.Fatalf("fallback page pixel = %v, want opaque white paper", got)
				}
				uitest.AssertReactiveClean(t, app)
				return
			}
			if page.X != 0 || page.Y != 0 || int(page.W) != width || int(page.H) != height {
				t.Fatalf("cover bounds = %+v, want the full %dx%d window", page, width, height)
			}
			image := mustWelcomeAccess(t, app, ui.RoleImage, space.Label+" welcome plate").Bounds
			if image != page {
				t.Fatalf("plate bounds = %+v, want cover bounds %+v", image, page)
			}
			if _, ok := app.AccessByRole(ui.RoleNavigation, "Workspace navigation"); ok {
				t.Fatal("the full-window cover kept the docked sidebar")
			}
			if _, ok := app.AccessByRole(ui.RoleGroup, "Welcome slip"); ok {
				t.Fatal("the full-window cover kept the retired paper slip")
			}
			title, ok := app.Find("A Place for Your Markdown")
			if !ok || title.X != tc.availW*portrait.Shell.WelcomeGutterRatio {
				t.Fatalf("cover title = %+v, want left inset %.0f", title, tc.availW*portrait.Shell.WelcomeGutterRatio)
			}
			if !app.HasText("MARK GO GO") || !app.HasText("Open a folder to read and write, or start a blank page.") {
				t.Fatal("the quiet English cover copy is incomplete")
			}
			if _, ok := app.AccessByRole(ui.RoleButton, "Space"); ok || app.HasText(space.Element) {
				t.Fatal("the photographic cover kept a Space switcher or Chinese Space title")
			}
			if _, ok := app.AccessByRole(ui.RoleButton, "Switch to Dark Mode"); ok {
				t.Fatal("the photographic cover kept an appearance toggle")
			}
			img := app.Image()
			if got := welcomeRGB(img, int(page.X+page.W/2), int(page.Y+portrait.Shell.PageBar/2)); got == [3]uint8{255, 255, 255} {
				t.Fatal("the cover retained an opaque paper masthead")
			}
			open := welcomeRGB(img, int(page.X+page.W-24), int(page.Y+page.H/2))
			if open == [3]uint8{255, 255, 255} || open[2] <= open[0] {
				t.Fatalf("open right side pixel = %v, want the blue photographic fixture", open)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestWelcomeStageFallsBackForHighContrastAndBanners(t *testing.T) {
	for _, tc := range []struct {
		name     string
		model    Model
		prefs    ui.Preferences
		hideSide bool
	}{
		{name: "high contrast", prefs: ui.Preferences{HighContrast: true}, hideSide: true},
		{name: "message banner at minimum height", model: Model{Message: "Workspace failed to load."}, hideSide: true},
		{name: "restore error banner at minimum height", model: Model{Workspace: workspace.WorkspaceSnapshot{RestoreError: "Previous session could not be restored."}}, hideSide: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const windowID = "welcome-gates"
			store := welcomeFixtureStore(t, true, false)
			if _, ok := store.Full(windowID, portrait.DefaultSpace, false); !ok {
				t.Fatal("failed to warm full plate")
			}
			tc.model.Workspace.Page = workspace.WindowPageHome
			shell := Shell{Plates: store, WindowID: windowID, hideSidebar: tc.hideSide}
			width, height := 736, 576
			app := ui.NewTesterWith(func() {
				shell.MountModel(tc.model, Actions{}, Slots{})
			}, float32(width), float32(height), ui.TesterOptions{Preferences: tc.prefs})
			app.Frame()
			if _, ok := app.AccessByRole(ui.RoleImage, portrait.DefaultSpace.Label+" welcome plate"); ok {
				t.Fatal("a disabled gate left the photographic stage visible")
			}
			page := mustWelcomeAccess(t, app, ui.RoleMain, "Document").Bounds
			if got := welcomeRGB(app.Image(), int(page.X+page.W-24), int(page.Y+page.H-24)); got != [3]uint8{255, 255, 255} {
				t.Fatalf("fallback page pixel = %v, want opaque white paper", got)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestWelcomeStageHidesDockedResearch(t *testing.T) {
	const windowID = "welcome-hidden-research"
	store := welcomeFixtureStore(t, true, false)
	if _, ok := store.Full(windowID, portrait.DefaultSpace, false); !ok {
		t.Fatal("failed to warm full plate")
	}
	model := Model{Feynman: true, Preferences: map[string]string{researchHiddenPreference: "off"}, Workspace: workspace.WorkspaceSnapshot{Page: workspace.WindowPageHome}}
	shell := Shell{Plates: store, WindowID: windowID, hideSidebar: true}
	app := ui.NewTester(func() {
		shell.MountModel(model, Actions{}, Slots{})
	}, 1600, 900)
	app.Frame()
	mustWelcomeAccess(t, app, ui.RoleImage, portrait.DefaultSpace.Label+" welcome plate")
	if _, ok := app.AccessByRole(ui.RoleComplementary, "Feynman research"); ok {
		t.Fatal("Home left the research panel visible")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWelcomeStageMissingPlatesFallsBackWithoutCrashing(t *testing.T) {
	store := plates.New(fstest.MapFS{})
	shell := Shell{Plates: store, WindowID: "missing-plates", hideSidebar: true}
	app := ui.NewTester(func() {
		shell.MountModel(homeModel(), Actions{}, Slots{})
	}, 736, 576)
	awaitWelcomePlateResult(t, &shell)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleImage, portrait.DefaultSpace.Label+" welcome plate"); ok {
		t.Fatal("missing assets produced a photographic stage")
	}
	if !app.HasText("A Place for Your Markdown") || store.FullCount() != 0 || shell.plate.phase != plateFailed {
		t.Fatalf("missing assets did not retain the safe paper welcome; full count = %d, phase = %v", store.FullCount(), shell.plate.phase)
	}
	store.ReleaseWindow(shell.WindowID)
	uitest.AssertReactiveClean(t, app)
}

func TestLeavingWelcomeReleasesWindowFullPlates(t *testing.T) {
	const windowID = "welcome-release"
	store := welcomeFixtureStore(t, true, false)
	if _, ok := store.Full(windowID, portrait.DefaultSpace, false); !ok {
		t.Fatal("failed to warm full plate")
	}
	shell := Shell{Plates: store, WindowID: windowID, hideSidebar: true}
	model := homeModel()
	state := NewShellState(model)
	slots := Slots{Document: func() {
		c := ui.Current()
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(func() s.Attr {
			return s.Background(portrait.TokensOf(c).Colors.Paper)
		}))
	}}
	app := ui.NewTester(func() {
		shell.Mount(state, Actions{}, slots)
	}, 736, 576)
	app.Frame()
	if store.WindowFullCount(windowID) != 1 {
		t.Fatalf("welcome full count = %d, want 1", store.WindowFullCount(windowID))
	}
	model.Workspace.Page = workspace.WindowPageWorkspace
	model.Workspace.ActiveID = "untitled"
	model.Workspace.Documents = []workspace.DocumentInfo{{ID: "untitled", Name: "Untitled", ViewMode: "preview"}}
	state.Apply(model)
	app.Frame()
	if got := store.WindowFullCount(windowID); got != 0 {
		t.Fatalf("full count after opening a document = %d, want 0", got)
	}
	if app.HasText("Recent workspaces") {
		t.Fatal("an existing untitled document returned to the welcome page")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestHomeResumeKeepsKeyboardFocusWhenCoverArrives(t *testing.T) {
	const windowID = "home-late-cover-focus"
	store := welcomeFixtureStore(t, true, false)
	model := homeModel()
	model.Workspace = workspace.WorkspaceSnapshot{
		Page: workspace.WindowPageWorkspace, Root: "/library", Name: "Library", Kind: "folder", ActiveID: "doc",
		Documents: []workspace.DocumentInfo{{ID: "doc", Name: "One.md", ViewMode: "preview"}},
	}
	model.Spaces = map[string]string{"/library": portrait.DefaultSpace.Name}
	state := NewShellState(model)
	resumed := 0
	actions := Actions{
		ShowHome: func() {
			model.Workspace.Page = workspace.WindowPageHome
			state.Apply(model)
		},
		Resume: func() { resumed++ },
	}
	shell := Shell{Plates: store, WindowID: windowID}
	app := ui.NewTester(func() {
		shell.Mount(state, actions, Slots{})
	}, 1280, 820)
	app.Frame()
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("Show Home")
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if _, ok := store.Full(windowID, portrait.DefaultSpace, false); !ok {
		t.Fatal("failed to finish the late full plate")
	}
	app.Frame()
	app.Frame()
	mustWelcomeAccess(t, app, ui.RoleImage, portrait.DefaultSpace.Label+" welcome plate")
	if !app.Focused("Resume") {
		t.Fatal("Resume lost keyboard focus when the photographic cover arrived")
	}
	app.Key(0, ui.KeyEnter)
	if resumed != 1 {
		t.Fatalf("Return executed Resume %d times, want 1", resumed)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWorkspacePageIgnoresLateWelcomePlate(t *testing.T) {
	const windowID = "workspace-late-plate"
	store := welcomeFixtureStore(t, true, false)
	shell := Shell{Plates: store, WindowID: windowID}
	model := homeModel()
	state := NewShellState(model)
	app := ui.NewTester(func() {
		shell.Mount(state, Actions{}, Slots{})
	}, 1280, 820)
	app.Frame()

	model.Workspace = workspace.WorkspaceSnapshot{Page: workspace.WindowPageWorkspace, Kind: "folder", Name: "Library", Root: "/library"}
	state.Apply(model)
	app.Frame()
	if _, ok := store.Full(windowID, portrait.DefaultSpace, false); !ok {
		t.Fatal("failed to finish the late full plate")
	}
	app.Frame()

	mustWelcomeAccess(t, app, ui.RoleNavigation, "Workspace navigation")
	mustWelcomeAccess(t, app, ui.RoleTab, "Files")
	mustWelcomeAccess(t, app, ui.RoleButton, "New Document")
	if _, ok := app.AccessByRole(ui.RoleImage, portrait.DefaultSpace.Label+" welcome plate"); ok {
		t.Fatal("late plate changed the workspace back to the welcome cover")
	}
	if !app.HasText("Open a Markdown file from this folder.") {
		t.Fatal("folder empty state disappeared after the late plate completed")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestAppearanceGalleryDecodesOnlyThumbnailPlates(t *testing.T) {
	const windowID = "appearance-thumbnails"
	store := welcomeFixtureStore(t, false, true)
	shell := Shell{Plates: store, WindowID: windowID, hideSidebar: true}
	model := Model{Workspace: workspace.WorkspaceSnapshot{
		ID: "workspace", Root: "/library", Name: "Library", Kind: "folder", ActiveID: "doc",
		Documents: []workspace.DocumentInfo{{ID: "doc", Name: "One.md", ViewMode: "preview"}},
	}}
	slots := Slots{Document: func() {
		c := ui.Current()
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(func() s.Attr {
			return s.Background(portrait.TokensOf(c).Colors.Paper)
		}))
	}}
	shell.OpenSettings("appearance")
	app := ui.NewTester(func() {
		shell.MountModel(model, Actions{}, slots)
	}, 1280, 820)
	load := store.PrefetchThumbnails(windowID, shell.dark, nil)
	select {
	case <-load.Done():
		if status := load.Status(); status.Phase != plates.ArtworkReady {
			t.Fatalf("thumbnail batch = %+v", status)
		}
	case <-time.After(feedbackTimeout(t)):
		t.Fatal("thumbnail batch did not finish")
	}
	app.Frame()
	if got := store.ThumbCount(); got != len(portrait.Spaces) || got > 16 {
		t.Fatalf("thumbnail count = %d, want one for each of %d Spaces and never more than 16", got, len(portrait.Spaces))
	}
	if got := store.FullCount(); got != 0 {
		t.Fatalf("Appearance decoded %d full-size plates, want 0", got)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWelcomePlateReleasesPixelsOnlyAfterPaintAndAcrossReload(t *testing.T) {
	const windowID = "welcome-paint-release"
	store := welcomeFixtureStore(t, true, false)
	first, ok := store.Full(windowID, portrait.DefaultSpace, false)
	if !ok || first == nil {
		t.Fatal("failed to warm first full plate")
	}
	shell := Shell{Plates: store, WindowID: windowID, hideSidebar: true}
	app := ui.NewTester(func() {
		shell.MountModel(homeModel(), Actions{}, Slots{})
	}, 736, 576)

	app.Frame()
	if shell.platePainted != first || shell.plateReleased != first {
		t.Fatalf("after initial paint: painted=%p released=%p, want %p", shell.platePainted, shell.plateReleased, first)
	}

	store.ReleaseWindow(windowID)
	second, ok := store.Full(windowID, portrait.DefaultSpace, false)
	if !ok || second == nil || second == first {
		t.Fatalf("reloaded bitmap = %p (first %p), want a distinct bitmap", second, first)
	}
	if shell.plateTick != nil {
		shell.plateTick.Update(func(v uint64) uint64 { return v + 1 })
	}
	app.Frame()
	if shell.platePainted != second || shell.plateReleased != second {
		t.Fatalf("after reload paint: painted=%p released=%p, want %p", shell.platePainted, shell.plateReleased, second)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWelcomeStageBannerDropsActivePlateAndReleasesWindowSlots(t *testing.T) {
	for _, tc := range []struct {
		name  string
		apply func(*Model)
	}{
		{name: "message banner", apply: func(m *Model) { m.Message = "Workspace failed to load." }},
		{name: "restore error banner", apply: func(m *Model) { m.Workspace.RestoreError = "Session restore failed." }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const windowID = "welcome-banner-drop"
			store := welcomeFixtureStore(t, true, false)
			if _, ok := store.Full(windowID, portrait.DefaultSpace, false); !ok {
				t.Fatal("failed to warm full plate")
			}
			shell := Shell{Plates: store, WindowID: windowID, hideSidebar: true}
			model := homeModel()
			state := NewShellState(model)
			app := ui.NewTester(func() {
				shell.Mount(state, Actions{}, Slots{})
			}, 736, 576)
			app.Frame()
			if _, ok := app.AccessByRole(ui.RoleImage, portrait.DefaultSpace.Label+" welcome plate"); !ok {
				t.Fatal("welcome plate did not render before banner appeared")
			}
			if got := store.WindowFullCount(windowID); got != 1 {
				t.Fatalf("WindowFullCount before banner = %d, want 1", got)
			}

			tc.apply(&model)
			state.Apply(model)
			app.Frame()
			if _, ok := app.AccessByRole(ui.RoleImage, portrait.DefaultSpace.Label+" welcome plate"); ok {
				t.Fatal("welcome plate remained visible after banner appeared")
			}
			if got := store.WindowFullCount(windowID); got != 0 {
				t.Fatalf("WindowFullCount after banner = %d, want 0", got)
			}
			page := mustWelcomeAccess(t, app, ui.RoleMain, "Document").Bounds
			if got := welcomeRGB(app.Image(), int(page.X+page.W-24), int(page.Y+page.H-24)); got != [3]uint8{255, 255, 255} {
				t.Fatalf("fallback pixel after banner = %v, want opaque white paper", got)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestWelcomeStageFifthWindowRecoversWhenAnotherWindowEntersSettings(t *testing.T) {
	store := welcomeFixtureStore(t, true, false)
	for i, win := range []string{"w1", "w2", "w3", "w4"} {
		space := portrait.Spaces[i]
		if _, ok := store.Full(win, space, false); !ok {
			t.Fatalf("failed to warm %s", win)
		}
		store.SetWindowActive(win, plates.Key{Base: space.PlateBase, Dark: false})
	}
	firstShell := Shell{Plates: store, WindowID: "w1", hideSidebar: true}
	first := ui.NewTester(func() {
		firstShell.MountModel(homeModel(), Actions{}, Slots{})
	}, 736, 576)
	coverLabel := portrait.DefaultSpace.Label + " welcome plate"
	mustWelcomeAccess(t, first, ui.RoleImage, coverLabel)
	shell := Shell{Plates: store, WindowID: "w5", hideSidebar: true}
	app := ui.NewTester(func() {
		shell.MountModel(homeModel(), Actions{}, Slots{})
	}, 736, 576)
	app.Frame()
	if shell.plate.phase != plateSlotsBusy {
		t.Fatalf("5th window under full budget: phase=%v, want slots busy", shell.plate.phase)
	}
	if _, ok := app.AccessByRole(ui.RoleImage, coverLabel); ok {
		t.Fatal("5th window rendered a plate while 4 other windows were pinned")
	}

	first.Key(ui.Cmd, ui.KeyComma)
	mustWelcomeAccess(t, first, ui.RoleMain, "Settings")
	app.Frame()
	if shell.plate.phase != plateLoading && shell.plate.phase != plateReady {
		t.Fatalf("5th window did not start loading when w1 hid its plate in Settings: phase=%v", shell.plate.phase)
	}
	awaitWelcomePlateResult(t, &shell)
	app.Frame()
	if shell.plate.phase != plateReady {
		t.Fatalf("5th window after its prefetch completed: phase=%v, want ready", shell.plate.phase)
	}
	if shell.plate.done != nil {
		t.Fatal("5th window kept its prefetch result after a frame consumed it")
	}
	awaitWelcomePlateResult(t, &shell)
	app.Frame()
	mustWelcomeAccess(t, app, ui.RoleImage, coverLabel)
	first.Key(0, ui.KeyEscape)
	store.ReleaseWindow("w2")
	first.Frame()
	awaitWelcomePlateResult(t, &firstShell)
	first.Frame()
	mustWelcomeAccess(t, first, ui.RoleImage, coverLabel)
	uitest.AssertReactiveClean(t, first)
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

func TestWelcomeDarkCoverHasNoActionBlob(t *testing.T) {
	app := welcomeDarkQuietCover(t)
	open := mustWelcomeAccess(t, app, ui.RoleButton, "Open Folder").Bounds
	doc := mustWelcomeAccess(t, app, ui.RoleButton, "New Document").Bounds
	img := app.Image()
	assertWelcomeBevel(t, img, "New Document", doc)

	glow := welcomeMeanLuma(img, ui.Rect{
		X: open.X, Y: open.Y + open.H + 36, W: doc.X + doc.W - open.X, H: 48,
	})
	field := welcomeMeanLuma(img, ui.Rect{
		X: doc.X + doc.W + 240, Y: open.Y + open.H + 36, W: 120, H: 48,
	})
	if glow > field+6 {
		t.Fatalf("dark action scrim reads as a brighter ellipse: under buttons %d vs quiet field %d", glow, field)
	}
	uitest.AssertReactiveClean(t, app)
}

func assertWelcomeBevel(t *testing.T, img *image.RGBA, name string, b ui.Rect) {
	t.Helper()
	bottom := float32(math.Round(float64(b.Y + b.H)))
	strip := ui.Rect{X: b.X + b.W/4, Y: bottom - 2, W: b.W / 2, H: 2}
	edge := welcomeMeanLuma(img, strip)
	strip.Y = bottom - 7
	face := welcomeMeanLuma(img, strip)
	if edge >= face-6 {
		t.Errorf("%q lower edge does not read as a bevel: edge %d vs face %d", name, edge, face)
	}
}

func TestWelcomeCoverResumeAndOpenWorkspaceActions(t *testing.T) {
	model := homeModel()
	model.Workspace = workspace.WorkspaceSnapshot{
		Page: workspace.WindowPageHome, Kind: "folder", Name: "Library", Root: "/library", ActiveID: "doc",
		Workspaces: []workspace.WorkspaceSummary{{ID: "library", Kind: "folder", Name: "Library", Root: "/library"}},
		Documents:  []workspace.DocumentInfo{{ID: "doc", Name: "Notes.md", ViewMode: "markdown", Edited: true}},
	}
	model.Spaces = map[string]string{"/library": "JiaWood"}
	jiaWood, _ := portrait.SpaceNamed("JiaWood")
	tok := portrait.Resolve(jiaWood, false)
	app, _ := welcomeCoverApp(t, model)
	app.Frame()
	if !app.Focused("Resume") {
		t.Error("Home did not focus Resume")
	}
	if got := mustWelcomeAccess(t, app, ui.RoleButton, "Resume").Description; got != "Library · Notes.md" {
		t.Errorf("Resume description %q does not identify its workspace and document", got)
	}
	if app.HasText("Library · Notes.md") {
		t.Error("Home shows a visible caption under Resume")
	}
	resume := mustWelcomeAccess(t, app, ui.RoleButton, "Resume").Bounds
	open := mustWelcomeAccess(t, app, ui.RoleButton, "Open Folder").Bounds
	newDoc := mustWelcomeAccess(t, app, ui.RoleButton, "New Document").Bounds
	for name, b := range map[string]ui.Rect{"Open Folder": open, "New Document": newDoc} {
		if b.Y != resume.Y || b.H != resume.H {
			t.Errorf("%s at y=%v h=%v, Resume at y=%v h=%v; Home actions are not one aligned row", name, b.Y, b.H, resume.Y, resume.H)
		}
	}
	if gap, want := open.X-(resume.X+resume.W), newDoc.X-(open.X+open.W); gap != want {
		t.Errorf("Resume to Open Folder gap %v, Open Folder to New Document gap %v", gap, want)
	}
	img := app.Image()
	if d := welcomeColorDist(welcomeRGB(img, int(resume.X+8), int(resume.Y+resume.H/2)), tok.Colors.Accent); d > 48 {
		t.Fatalf("Resume is not the primary action: color distance %d", d)
	}
	if d := welcomeColorDist(welcomeRGB(img, int(open.X+8), int(open.Y+open.H/2)), tok.Colors.Accent); d < 80 {
		t.Fatalf("Open Folder remained primary beside Resume: color distance %d", d)
	}
	mustWelcomeAccess(t, app, ui.RoleButton, "Library — /library")
	uitest.AssertReactiveClean(t, app)
}

func TestWelcomeCoverKeyboardOrder(t *testing.T) {
	app, _ := welcomeCoverApp(t, Model{Recents: []workspace.RecentWorkspace{{Name: "Field Notes", Root: "/field"}}})
	for _, name := range []string{"Search or run a command", "Settings", "Open Folder", "New Document", "Field Notes — /field"} {
		reached := false
		for i := 0; i < 24; i++ {
			if app.Focused(name) {
				reached = true
				break
			}
			app.Key(0, ui.KeyTab)
		}
		if !reached {
			t.Fatalf("Tab never reached %s", name)
		}
		app.Key(0, ui.KeyTab)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWelcomeCoverActions(t *testing.T) {
	for _, tc := range []struct {
		name, action string
		folder       bool
	}{
		{name: "open folder", action: "Open Folder"},
		{name: "new document", action: "New Document"},
		{name: "open recent", action: "Field Notes — /field"},
		{name: "new document in a folder workspace", action: "New Document", folder: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const windowID = "welcome-actions"
			store := welcomeFixtureStore(t, true, false)
			if _, ok := store.Full(windowID, portrait.DefaultSpace, false); !ok {
				t.Fatal("failed to warm full plate")
			}
			model := homeModel()
			model.Recents = []workspace.RecentWorkspace{{Name: "Field Notes", Root: "/field"}}
			if tc.folder {
				model.Workspace = workspace.WorkspaceSnapshot{Page: workspace.WindowPageWorkspace, Kind: "folder", Name: "Library", Root: "/library"}
				model.Spaces = map[string]string{"/library": "FiveElements"}
			}
			calls := 0
			count := func() { calls++ }
			shell := Shell{Plates: store, WindowID: windowID}
			app := ui.NewTester(func() {
				shell.MountModel(model, Actions{OpenFolder: count, OpenFiles: count, NewDocument: count, OpenRecent: func(string) { count() }}, Slots{})
			}, 1280, 820)
			app.Frame()
			if tc.folder {
				mustWelcomeAccess(t, app, ui.RoleNavigation, "Workspace navigation")
				mustWelcomeAccess(t, app, ui.RoleTab, "Files")
				mustWelcomeAccess(t, app, ui.RoleTree, "Workspace files")
				if !app.HasText("Open a Markdown file from this folder.") || app.HasText("A Place for Your Markdown") {
					t.Fatal("folder workspace did not keep its files and paper empty state")
				}
			}
			if err := app.Click(tc.action); err != nil {
				t.Fatal(err)
			}
			if calls != 1 {
				t.Fatalf("%s calls = %d, want 1", tc.action, calls)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestWelcomeChromeHasCommandAndSettingsWithoutAppearance(t *testing.T) {
	const windowID = "welcome-chrome"
	store := welcomeFixtureStore(t, true, false)
	if _, ok := store.Full(windowID, portrait.DefaultSpace, false); !ok {
		t.Fatal("failed to warm full plate")
	}
	var appearances []portrait.Appearance
	shell := Shell{Plates: store, WindowID: windowID}
	model := homeModel()
	state := NewShellState(model)
	app := ui.NewTester(func() {
		shell.Mount(state, Actions{SetAppearance: func(a portrait.Appearance) {
			appearances = append(appearances, a)
			model.Appearance = a
			state.Apply(model)
		}}, Slots{})
	}, 1280, 820)
	app.Frame()
	mustWelcomeAccess(t, app, ui.RoleButton, "Search or run a command")
	mustWelcomeAccess(t, app, ui.RoleButton, "Settings")
	mustWelcomeAccess(t, app, ui.RoleButton, "Open Folder")
	mustWelcomeAccess(t, app, ui.RoleButton, "New Document")
	if _, ok := app.AccessByRole(ui.RoleButton, "Switch to Dark Mode"); ok {
		t.Fatal("welcome chrome still exposes an appearance toggle")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Switch to Light Mode"); ok {
		t.Fatal("welcome chrome still exposes an appearance toggle")
	}
	shell.OpenSettings("appearance")
	app.Frame()
	if err := app.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(appearances, []portrait.Appearance{portrait.Dark}) {
		t.Fatalf("Appearance settings stored %v, want [Dark]", appearances)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestWelcomeChromeSymmetricWindowAlignment(t *testing.T) {
	for _, size := range [][2]int{{1280, 820}, {960, 700}} {
		const windowID = "welcome-chrome-align"
		store := welcomeFixtureStore(t, true, false)
		if _, ok := store.Full(windowID, portrait.DefaultSpace, false); !ok {
			t.Fatal("failed to warm full plate")
		}
		shell := Shell{Plates: store, WindowID: windowID}
		app := ui.NewTester(func() {
			shell.MountModel(homeModel(), Actions{}, Slots{})
		}, float32(size[0]), float32(size[1]))
		app.Frame()
		search := mustWelcomeAccess(t, app, ui.RoleButton, "Search or run a command").Bounds
		settings := mustWelcomeAccess(t, app, ui.RoleButton, "Settings").Bounds
		wantRight := float32(size[0]) - portrait.Shell.PageInset*2
		wantCenterY := portrait.Shell.PageInset + portrait.Shell.PageBar/2
		if math.Abs(float64((settings.X+settings.W)-wantRight)) > 1 {
			t.Fatalf("%dx%d: settings right edge = %.1f, want %.1f (16pt inset)", size[0], size[1], settings.X+settings.W, wantRight)
		}
		for name, box := range map[string]ui.Rect{"Search": search, "Settings": settings} {
			if box.W != portrait.Sizes.Regular || box.H != portrait.Sizes.Regular {
				t.Fatalf("%dx%d: %s size = %.1fx%.1f, want %.1fx%.1f", size[0], size[1], name, box.W, box.H, portrait.Sizes.Regular, portrait.Sizes.Regular)
			}
			if math.Abs(float64((box.Y+box.H/2)-wantCenterY)) > 1 {
				t.Fatalf("%dx%d: %s vertical center = %.1f, want %.1f", size[0], size[1], name, box.Y+box.H/2, wantCenterY)
			}
		}
		if gap := settings.X - (search.X + search.W); math.Abs(float64(gap-portrait.Form.Gap)) > 1 {
			t.Fatalf("%dx%d: search-to-settings gap = %.1f, want %.1f", size[0], size[1], gap, portrait.Form.Gap)
		}
		uitest.AssertReactiveClean(t, app)
	}
}

func welcomeDarkQuietCover(t *testing.T) *ui.Tester {
	t.Helper()
	const windowID = "welcome-dark-quiet"
	store := welcomeFixtureStoreColor(t, true, false, color.NRGBA{R: 8, G: 8, B: 10, A: 255})
	space, ok := portrait.SpaceNamed("GengMetal")
	if !ok {
		t.Fatal("GengMetal is missing")
	}
	if _, ok := store.Full(windowID, space, true); !ok {
		t.Fatal("failed to warm GengMetal dark plate")
	}
	shell := &Shell{Plates: store, WindowID: windowID}
	model := Model{Workspace: workspace.WorkspaceSnapshot{Page: workspace.WindowPageHome}, Appearance: portrait.Dark, Spaces: map[string]string{"": space.Name}}
	app := ui.NewTester(func() {
		shell.MountModel(model, Actions{}, Slots{})
	}, 1280, 820)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleImage, space.Label+" welcome plate"); !ok {
		t.Fatal("photographic cover did not render")
	}
	return app
}

func homeModel() Model {
	return Model{Workspace: workspace.WorkspaceSnapshot{Page: workspace.WindowPageHome}}
}

func awaitWelcomePlateResult(t *testing.T, shell *Shell) {
	t.Helper()
	if shell.plate.phase != plateLoading || shell.plate.done == nil {
		return
	}
	timer := time.NewTimer(feedbackTimeout(t))
	defer timer.Stop()
	select {
	case result := <-shell.plate.done:
		shell.plate.done <- result
	case <-timer.C:
		t.Fatal("welcome plate prefetch reported no result")
	}
}

func welcomeFixtureStore(t *testing.T, full, thumbnails bool) *plates.Store {
	t.Helper()
	return welcomeFixtureStoreColor(t, full, thumbnails, color.NRGBA{R: 20, G: 90, B: 140, A: 255})
}

func welcomeFixtureStoreColor(t *testing.T, full, thumbnails bool, fill color.NRGBA) *plates.Store {
	t.Helper()
	var encoded bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 64, 36))
	for y := 0; y < 36; y++ {
		for x := 0; x < 64; x++ {
			img.SetNRGBA(x, y, fill)
		}
	}
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	files := make(fstest.MapFS)
	for _, space := range portrait.Spaces {
		for _, appearance := range []string{"light", "dark"} {
			base := space.PlateBase + "_" + appearance
			if full {
				files[base+".jpg"] = &fstest.MapFile{Data: bytes.Clone(encoded.Bytes())}
			}
			if thumbnails {
				files[base+"_thumb.jpg"] = &fstest.MapFile{Data: bytes.Clone(encoded.Bytes())}
			}
		}
	}
	return plates.New(files)
}

func mustWelcomeAccess(t *testing.T, app *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := app.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing accessible %v %q", role, name)
	}
	return info
}

func welcomeRGB(img *image.RGBA, x, y int) [3]uint8 {
	p := img.RGBAAt(x, y)
	return [3]uint8{p.R, p.G, p.B}
}

func welcomeCoverApp(t *testing.T, model Model) (*ui.Tester, *Shell) {
	t.Helper()
	model.Workspace.Page = workspace.WindowPageHome
	const windowID = "welcome-cover"
	store := welcomeFixtureStore(t, true, false)
	space, ok := portrait.SpaceNamed("JiaWood")
	if !ok {
		t.Fatal("JiaWood is missing")
	}
	if _, ok := store.Full(windowID, space, false); !ok {
		t.Fatal("failed to warm JiaWood plate")
	}
	if model.Spaces == nil {
		model.Spaces = map[string]string{"": "JiaWood"}
	}
	shell := &Shell{Plates: store, WindowID: windowID}
	app := ui.NewTester(func() {
		shell.MountModel(model, Actions{}, Slots{})
	}, 1280, 820)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleImage, space.Label+" welcome plate"); !ok {
		t.Fatal("photographic cover did not render")
	}
	return app, shell
}

func welcomeColorDist(got [3]uint8, want s.Color) int {
	d := func(a, b uint8) int {
		n := int(a) - int(b)
		if n < 0 {
			return -n
		}
		return n
	}
	return d(got[0], want.R) + d(got[1], want.G) + d(got[2], want.B)
}

func welcomeLuma(img *image.RGBA, x, y int) int {
	p := welcomeRGB(img, x, y)
	return int(p[0]) + int(p[1]) + int(p[2])
}

func welcomeMeanLuma(img *image.RGBA, r ui.Rect) int {
	sum, n := 0, 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			sum += welcomeLuma(img, x, y)
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / n
}

func welcomeChangedPixels(before, after *image.RGBA, r ui.Rect) (changed, total int) {
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			total++
			if welcomeRGB(before, x, y) != welcomeRGB(after, x, y) {
				changed++
			}
		}
	}
	return changed, total
}

func TestHomeLinksRemainDistinctAndUsableAcrossWindowSizes(t *testing.T) {
	const id = "home-workspaces"
	store := welcomeFixtureStore(t, true, false)
	if _, ok := store.Full(id, portrait.DefaultSpace, false); !ok {
		t.Fatal("could not load plate")
	}
	model := homeModel()
	model.Workspace.Workspaces = []workspace.WorkspaceSummary{{ID: "active", Root: "/notes", Name: "Field Notes"}}
	model.Recents = []workspace.RecentWorkspace{
		{Name: "Field Notes", Root: "/notes"},
		{Name: "Studies in orchestration and musical acoustics", Root: "/music"},
		{Name: "跨学科文献研读与课堂教学备忘录", Root: "/research"},
		{Name: "Archive", Root: "/archive"},
	}
	shell := Shell{WindowID: id, Plates: store}
	var opened []string
	record := func(target string) { opened = append(opened, target) }
	actions := Actions{ActivateWorkspace: record, OpenRecent: record}
	app := ui.NewTester(func() { shell.MountModel(model, actions, Slots{}) }, 720, 520)
	for _, width := range []int{720, 420} {
		app.Resize(float32(width), 600)
		app.Frame()
		for _, recent := range model.Recents {
			label := recent.Name
			if width == 720 {
				label += " — " + recent.Root
			}
			row := mustWelcomeAccess(t, app, ui.RoleButton, label)
			if row.Offscreen || row.Bounds.X < 0 || row.Bounds.X+row.Bounds.W > float32(width) || row.Bounds.W < 44 {
				t.Fatalf("%d: %s is unreachable at %v", width, label, row.Bounds)
			}
			if err := app.Click(label); err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(opened, []string{"active", "/music", "/research", "/archive"}) {
			t.Fatalf("width %d opened %v", width, opened)
		}
		opened = nil
		if width == 420 {
			count := 0
			for _, item := range app.AccessAll() {
				if item.Role == ui.RoleButton && item.Name == "Field Notes" {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("found %d links to the open workspace", count)
			}
		}
	}
	uitest.AssertReactiveClean(t, app)
}
