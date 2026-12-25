package nativegenui

import (
	"runtime"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func laidOutPage(p *panel, width int) *ui.Tester {
	page := p.settingsPage()
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
			if page.DrawHead != nil {
				page.DrawHead(nativeui.SettingsQuery{})
			}
			page.Draw(nativeui.SettingsQuery{})
		})
	}, float32(width), 1200)
	app.Frame()
	return app
}

func TestTheBackendGroupPairsTheFourBackendsOnCards(t *testing.T) {
	for _, width := range []int{1280, 720} {
		p, _ := settingsPanel(t, workspace.DefaultSettings())
		app := laidOutPage(p, width)
		codex := uitest.Access(t, app, ui.RoleRadio, "Codex backend")
		pi := uitest.Access(t, app, ui.RoleRadio, "Pi backend")
		antigravity := uitest.Access(t, app, ui.RoleRadio, "Antigravity backend")
		custom := uitest.Access(t, app, ui.RoleRadio, "Custom ACP backend")
		uitest.SameRow(t, codex, pi)
		uitest.SameRow(t, antigravity, custom)
		if codex.Bounds.W != pi.Bounds.W || codex.Bounds.W != antigravity.Bounds.W {
			t.Fatalf("backend cards are not equal widths at %d: %+v %+v %+v", width, codex.Bounds, pi.Bounds, antigravity.Bounds)
		}
		if antigravity.Bounds.Y <= codex.Bounds.Y {
			t.Fatalf("the second row of backend cards starts above the first: %+v %+v", codex.Bounds, antigravity.Bounds)
		}
	}
}

func TestEachGenUIGroupKeepsAHeadingAboveItsCard(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	p.status(genui.BackendAntigravity).probe.Status = genui.AgentReady
	app := laidOutPage(p, 1280)
	groups := []struct{ heading, row string }{
		{"Backend", "Agent backend"},
		{"Connection", "Test & Refresh"},
		{"Generation", "Model"},
		{"Advanced", "Command and arguments"},
	}
	if runtime.GOOS == "darwin" {
		groups = []struct{ heading, row string }{
			{"Backend", "Agent backend"},
			{"Connection", "Test & Refresh"},
			{"Generation", "Model"},
			{"Privacy", "Documents and Downloads"},
			{"Advanced", "Command and arguments"},
		}
	}
	for _, group := range groups {
		heading := uitest.Access(t, app, ui.RoleHeading, group.heading)
		row := uitest.Text(t, app, group.row)
		if row.Bounds.Y <= heading.Bounds.Y {
			t.Fatalf("the %q card is not below its heading: heading %+v row %+v", group.heading, heading.Bounds, row)
		}
	}
}

func TestTheSetupGuideKeepsAStepsStatusTitleAndActionsOnOneRow(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, _ := settingsPanel(t, settings)
	p.status(genui.BackendCodex).probe.Status = genui.AgentUnknown
	p.setupStarted = true
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	app := laidOutPage(p, 1280)
	card := uitest.Access(t, app, ui.RoleGroup, "GenUI setup")
	step := uitest.Access(t, app, ui.RoleGroup, "Install Codex")
	uitest.SameRow(t,
		insideAccess(t, app, step.Bounds, ui.RoleStatus, "Done"),
		uitest.Text(t, app, "Install Codex"),
		uitest.Access(t, app, ui.RoleButton, "Open Codex guide"),
		uitest.Access(t, app, ui.RoleButton, "Check again"),
	)
	uitest.UniqueActions(t, app, card.Bounds)
}

func insideAccess(t *testing.T, app *ui.Tester, within ui.Rect, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	for _, info := range app.AccessAll() {
		if info.Role == role && info.Name == name && uitest.Inside(info.Bounds, within) {
			return info
		}
	}
	t.Fatalf("no %q inside %+v; the tree names %v", name, within, uitest.Names(app))
	return ui.AccessInfo{}
}

func TestTheSetupGuideKeepsItsSelfCheckCollapsed(t *testing.T) {
	t.Setenv("CODEX_PATH", "/opt/agents/bin/codex")
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, _ := settingsPanel(t, settings)
	p.status(genui.BackendCodex).probe.Status = genui.AgentMissing
	p.status(genui.BackendCodex).searchedDirs = []string{"/opt/homebrew/bin"}
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	app := laidOutPage(p, 1280)
	if app.HasText("codex-acp --version") || app.HasText("/opt/homebrew/bin") {
		t.Fatalf("the diagnosis fills the guide instead of its disclosure: %q", app.Texts())
	}
	trigger := uitest.Access(t, app, ui.RoleDisclosure, "Searched folders and the self-check")
	if trigger.Expanded {
		t.Fatal("the diagnosis starts expanded")
	}
	if err := app.Click("Searched folders and the self-check"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !app.HasText("codex-acp --version && /opt/agents/bin/codex --version") || !app.HasText("/opt/homebrew/bin") {
		t.Fatalf("the expanded diagnosis lacks the searched folders and the self-check: %q", app.Texts())
	}
}

func TestTheSetupGuideShowsTheSignedInBackendOnce(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendAntigravity
	p, _ := settingsPanel(t, settings)
	p.status(genui.BackendAntigravity).probe.Status = genui.AgentLoginRequired
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	app := laidOutPage(p, 1280)
	card := uitest.Access(t, app, ui.RoleGroup, "GenUI setup")
	count := 0
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == "Sign in in Terminal" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("Sign in in Terminal appears %d times beside the guide: %q", count, app.Texts())
	}
	uitest.UniqueActions(t, app, card.Bounds)
}

func TestADocumentWithoutAViewKeepsOneSetupActionAndNoStepNumbers(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = ""
	p := &panel{settings: settings}
	v := &documentView{loaded: true}
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return v, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	app := ui.NewTester(func() {
		p.drawReader(v, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, "# Document", false)
	}, 1280, 820)
	app.Frame()
	setup := uitest.Access(t, app, ui.RoleButton, "Set up GenUI…")
	if _, ok := app.AccessByRole(ui.RoleGroup, "GenUI setup"); ok {
		t.Fatal("the document carries the setup guide")
	}
	for _, text := range app.Texts() {
		if strings.HasPrefix(text, "Step ") {
			t.Fatalf("the document empty state numbers the setup steps: %q", app.Texts())
		}
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Generate"); ok {
		t.Fatal("an unset backend still offers Generate")
	}
	for _, info := range app.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == "Set up GenUI…" && info.Bounds.Y < setup.Bounds.Y {
			t.Fatalf("a second setup action sits above the generation area: %+v", info.Bounds)
		}
	}
}

func TestASearchHitOpensTheAdvancedGroupOnlyOnce(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCustom
	backend := settings.GenUI.For(genui.BackendCustom)
	backend.Command = "agent-acp"
	settings.GenUI.Backends[genui.BackendCustom] = backend
	p, _ := settingsPanel(t, settings)
	app := laidOutPage(p, 1280)
	uitest.Access(t, app, ui.RoleDisclosure, "Command and arguments")
	uitest.Access(t, app, ui.RoleTextField, "Agent command")
	uitest.Access(t, app, ui.RoleTextField, "Arguments")
}
