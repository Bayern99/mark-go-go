package nativegenui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func genuiSettingsModel(on bool) nativeui.Model {
	root := "/library"
	return nativeui.Model{
		GenUI: on,
		Workspace: workspace.WorkspaceSnapshot{
			Kind: "folder", Name: "Library", Root: root, ActiveID: "a",
			Documents: []workspace.DocumentInfo{
				{ID: "a", Name: "One.md", Path: root + "/One.md", ViewMode: "preview"},
			},
		},
		Preferences: map[string]string{},
	}
}

func openGenUISettingsFixture(t *testing.T, width int, on bool) (*ui.Tester, *nativeui.Shell, *nativeui.ShellState) {
	t.Helper()
	shell := new(nativeui.Shell)
	model := genuiSettingsModel(on)
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendAntigravity
	page := SceneSettingsPage(settings)
	var state *nativeui.ShellState
	app := ui.NewTester(func() {
		state = shell.MountModel(model, nativeui.Actions{}, nativeui.Slots{Settings: []nativeui.SettingsPage{page}})
	}, float32(width), 820)
	app.Frame()
	return app, shell, state
}

func TestPluginsBreadcrumbIsAnInlineLink(t *testing.T) {
	app, shell, _ := openGenUISettingsFixture(t, 1280, true)
	shell.OpenSettings("genui")
	app.Frame()
	crumb, ok := app.AccessNamed("Back to Plugins")
	if !ok {
		t.Fatal("the Plugins breadcrumb is missing")
	}
	x := int(crumb.Bounds.X + crumb.Bounds.W/2)
	header := lumaAt(app, x, int(crumb.Bounds.Y-4))
	aboveText := lumaAt(app, x, int(crumb.Bounds.Y+2))
	if aboveText != header {
		t.Fatalf("Plugins breadcrumb paints a fill (inside %d, header %d)", aboveText, header)
	}
}

func lumaAt(app *ui.Tester, x, y int) uint32 {
	r, g, b, _ := app.Image().At(x, y).RGBA()
	return r + g + b
}

func TestGenUISettingsConfigureOpensPluginDetailWithoutASectionList(t *testing.T) {
	app, shell, _ := openGenUISettingsFixture(t, 1280, true)
	shell.OpenSettings("plugins")
	app.Frame()
	if err := app.Click("Configure GenUI"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessNamed("Back to Plugins"); !ok {
		t.Fatal("Configure did not open the GenUI plugin detail")
	}
	if _, ok := app.AccessByRole(ui.RoleTabList, "GenUI sections"); ok {
		t.Fatal("GenUI still shows a second-level section list")
	}
	if _, ok := app.AccessByRole(ui.RoleMenuButton, "GenUI section"); ok {
		t.Fatal("GenUI still shows a section Select")
	}
	if _, ok := app.AccessNamed("Test & Refresh"); !ok {
		t.Fatal("Configure did not open the GenUI backend settings")
	}
	if _, ok := app.AccessByRole(ui.RoleTab, "GenUI"); ok {
		t.Fatal("GenUI is still a core category beside Plugins")
	}
	if err := app.Click("Back to Plugins"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleSwitch, "Enable GenUI"); !ok {
		t.Fatal("Plugins breadcrumb did not reopen the plugin list")
	}
}

func TestGenUISettingsLegacyLinkRespectsThePluginSwitch(t *testing.T) {
	app, shell, model := openGenUISettingsFixture(t, 1280, true)
	shell.OpenSettings("genui")
	app.Frame()
	if _, ok := app.AccessNamed("Test & Refresh"); !ok {
		t.Fatal("the old genui link did not open the plugin detail")
	}
	if _, ok := app.AccessNamed("Back to Plugins"); !ok {
		t.Fatal("the old genui link did not nest GenUI under Plugins")
	}
	model.GenUI.Set(false)
	shell.OpenSettings("genui")
	app.Frame()
	if !app.Focused("Enable GenUI") {
		t.Fatal("the disabled link did not locate the GenUI switch")
	}
	if _, ok := app.AccessNamed("Configure GenUI"); ok {
		t.Fatal("the disabled plugin still offered a Configure link")
	}
	if _, ok := app.AccessNamed("Test & Refresh"); ok {
		t.Fatal("the disabled link opened GenUI settings")
	}
}

func TestGenUISettingsSearchResultsOpenThePluginDetail(t *testing.T) {
	app, shell, _ := openGenUISettingsFixture(t, 1280, true)
	shell.OpenSettings("plugins")
	app.Frame()
	app.Key(0, ui.KeySlash)
	app.Frame()
	app.Type("backend")
	app.Frame()
	if link, ok := app.AccessNamed("Open GenUI"); !ok || !link.Focusable {
		t.Fatalf("the result did not identify the GenUI plugin: %v", app.Texts())
	}
	if _, ok := app.AccessNamed("Open GenUI / GenUI"); ok {
		t.Fatal("a single-section plugin still repeats its section in the path")
	}
	if _, ok := app.AccessNamed("Test & Refresh"); !ok && !app.HasText("Agent backend") && !app.HasText("Backend") {
		t.Fatal("search did not show the real backend controls")
	}
	if err := app.Click("Open GenUI"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if _, ok := app.AccessNamed("Back to Plugins"); !ok {
		t.Fatal("opening the result did not enter the plugin detail")
	}
	if _, ok := app.AccessByRole(ui.RoleTabList, "GenUI sections"); ok {
		t.Fatal("opening the result still showed a section list")
	}
}

func TestGenUISettingsCommandOpensThePluginDetail(t *testing.T) {
	app, _, model := openGenUISettingsFixture(t, 1280, true)
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("settings: genui")
	app.Frame()
	if !commandTitle(app, "Settings: GenUI") {
		t.Fatalf("command titles = %q, want Settings: GenUI", app.Texts())
	}
	if commandTitle(app, "Settings: GenUI / GenUI") {
		t.Fatal("the command bar still repeats the GenUI section")
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if _, ok := app.AccessNamed("Test & Refresh"); !ok {
		t.Fatal("the command did not reach the GenUI plugin detail")
	}
	app.Key(0, ui.KeyEscape)
	app.Frame()
	model.GenUI.Set(false)
	app.Key(ui.Cmd, ui.KeyK)
	app.Type("settings: genui")
	app.Frame()
	app.Key(0, ui.KeyEnter)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleMain, "Settings"); ok {
		t.Fatal("the disabled plugin still has a command")
	}
}

func TestREADMEsSendModelChoiceToTheGenUISettingsPage(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, name := range []string{"README.md", "README.en.md"} {
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if strings.Contains(text, "Generation") {
			t.Errorf("%s still sends model choice to the removed Generation group", name)
		}
		if !strings.Contains(text, "Generate") {
			t.Errorf("%s does not name the Generate button", name)
		}
		if !strings.Contains(text, "docs/genui/backends") {
			t.Errorf("%s does not point to the GenUI backends page", name)
		}
	}
	for _, name := range []string{"docs/genui/backends.md", "docs/genui/backends.en.md"} {
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "Settings / Plugins / GenUI") {
			t.Errorf("%s does not name Settings / Plugins / GenUI", name)
		}
	}
}

func TestTheRefreshNoteIsFullyReadableInDefaultAndNarrowWindows(t *testing.T) {
	for _, width := range []int{1280, 640} {
		app, shell, _ := openGenUISettingsFixture(t, width, true)
		shell.OpenSettings("genui")
		app.Frame()
		text, rect, ok := visibleRefreshNote(app)
		if !ok {
			t.Fatalf("width %d: Test & Refresh note is missing: %q", width, app.Texts())
		}
		if !strings.Contains(text, "in its own state") || strings.Contains(text, "…") {
			t.Fatalf("width %d: Test & Refresh note is truncated: %q", width, text)
		}
		if rect.H <= 2*portrait.Type.Meta.Leading {
			t.Fatalf("width %d: Test & Refresh note is capped at two lines: %+v", width, rect)
		}
	}
}

func visibleRefreshNote(app *ui.Tester) (string, ui.Rect, bool) {
	if rect, ok := app.Find(refreshNote); ok {
		return refreshNote, rect, true
	}
	for _, text := range app.Texts() {
		if strings.Contains(text, "record the session") {
			rect, ok := app.Find(text)
			return text, rect, ok
		}
	}
	return "", ui.Rect{}, false
}

func commandTitle(app *ui.Tester, title string) bool {
	for _, text := range app.Texts() {
		if text == title {
			return true
		}
	}
	return false
}

func TestGenUISettingsNarrowWindowHasNoSectionSelect(t *testing.T) {
	app, shell, _ := openGenUISettingsFixture(t, 640, true)
	shell.OpenSettings("genui")
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleMenuButton, "GenUI section"); ok {
		t.Fatal("narrow GenUI detail still has a section Select")
	}
	if _, ok := app.AccessNamed("Back to Plugins"); !ok {
		t.Fatal("narrow GenUI detail lost the Plugins breadcrumb")
	}
	if _, ok := app.AccessNamed("Test & Refresh"); !ok {
		t.Fatal("narrow GenUI detail did not show backend settings")
	}
}
