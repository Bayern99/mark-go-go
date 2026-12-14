package nativeai

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agentcli"
	"github.com/Bayern99/mark-go-go/internal/agentguide"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func testPanel(t *testing.T) (*panel, *[]workspace.SettingsPatch) {
	t.Helper()
	source := filepath.Join(t.TempDir(), agentcli.Name)
	if err := os.WriteFile(source, []byte("#!/bin/sh\necho markgogo\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	saved := &[]workspace.SettingsPatch{}
	p := &panel{
		install:  agentcli.Installer{Source: source, Dir: filepath.Join(t.TempDir(), ".local", "bin")},
		userData: t.TempDir(),
		settings: workspace.DefaultSettings(),
		harness:  agentguide.HarnessCodex,
	}
	p.save = func(patch workspace.SettingsPatch) (workspace.Settings, error) {
		*saved = append(*saved, patch)
		if patch.ExternalIPC != nil {
			p.settings.ExternalIPC = *patch.ExternalIPC
		}
		return p.settings, nil
	}
	p.channel = Channel{
		Listening: func() bool { return p.settings.ExternalIPC },
		LastCall:  func() (string, time.Time, bool) { return "", time.Time{}, false },
	}
	return p, saved
}

func pageTester(p *panel, query string) *ui.Tester {
	return pageTesterSize(p, query, 640, 1400)
}

func pageTesterSize(p *panel, query string, width, height float32) *ui.Tester {
	page := p.settingsPage()
	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
			page.Draw(nativeui.SettingsQuery{Text: query})
		})
	}, width, height)
	app.Frame()
	return app
}

func openAdvanced(t *testing.T, app *ui.Tester) {
	t.Helper()
	info, ok := app.AccessByRole(ui.RoleDisclosure, "Advanced")
	if !ok {
		t.Fatal("the page has no Advanced disclosure")
	}
	app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	app.Advance(portrait.Motion.Expand)
	app.Frame()
}

func chooseAgent(t *testing.T, app *ui.Tester, name string) {
	t.Helper()
	trigger, ok := app.AccessByRole(ui.RoleMenuButton, "Agent")
	if !ok {
		t.Fatal("the page has no Agent select")
	}
	app.ClickAt(ui.Point{X: trigger.Bounds.X + trigger.Bounds.W/2, Y: trigger.Bounds.Y + trigger.Bounds.H/2})
	app.Frame()
	if err := app.Click(name); err != nil {
		t.Fatalf("choosing %s: %v", name, err)
	}
	app.Frame()
}

func TestThePageShowsEveryWayAnAgentReachesTheWindow(t *testing.T) {
	p, _ := testPanel(t)
	app := pageTester(p, "")

	for _, want := range []string{
		"Allow external agents", "Agent", "Copy prompt", "Command Line Tool", "Advanced",
	} {
		if !app.HasText(want) {
			t.Errorf("the default page lacks %q: %q", want, app.Texts())
		}
	}
	if !app.HasText("A GenUI backend is not one") {
		t.Errorf("the page does not tell an external agent from a GenUI backend: %q", app.Texts())
	}
	for _, leftover := range []string{
		"External Agent Capabilities", "Agent Prompt", "Agent Skill",
		"Last external call", "Install path", "MCP (stdio)",
	} {
		if app.HasText(leftover) {
			t.Errorf("the default page still shows %q: %q", leftover, app.Texts())
		}
	}
	if _, ok := app.AccessByRole(ui.RoleMenuButton, "Agent"); !ok {
		t.Error("Agent is not a select")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestExternalAgentsDefaultTasksFitInTheSettingsPaper(t *testing.T) {
	p, _ := testPanel(t)
	shell := nativeui.NewShell()
	shell.OpenSettings("ai-integration")
	app := ui.NewTester(func() {
		shell.MountModel(nativeui.Model{}, nativeui.Actions{}, nativeui.Slots{Settings: []nativeui.SettingsPage{p.settingsPage()}})
	}, 560, 720)
	app.Frame()
	paper, ok := app.AccessByRole(ui.RoleMain, "Settings")
	if !ok {
		t.Fatal("missing Settings paper")
	}
	for _, label := range []string{"Allow external agents", "Copy prompt", "Command Line Tool", "Advanced"} {
		info, ok := app.AccessByRole(ui.RoleGroup, label)
		if !ok {
			info, ok = app.AccessNamed(label)
		}
		if !ok {
			t.Fatalf("the Settings page cannot reach %q: %q", label, app.Texts())
		}
		if info.Offscreen || info.Bounds.Y+info.Bounds.H > paper.Bounds.Y+paper.Bounds.H {
			t.Errorf("%q at %v is outside the Settings paper %v", label, info.Bounds, paper.Bounds)
		}
	}
	uitest.AssertReactiveClean(t, app)
}

const nativeuiPageLabel = "External Agents"

func TestThePageIsRegisteredUnderTheWorkspaceSection(t *testing.T) {
	p, _ := testPanel(t)
	page := p.settingsPage()
	if page.ID != "ai-integration" || page.Label != nativeuiPageLabel {
		t.Fatalf("page %q is labelled %q", page.ID, page.Label)
	}
	if page.Section != "Workspace" {
		t.Fatalf("page section = %q, want Workspace", page.Section)
	}
	if page.Icon == (portrait.Icon{}) {
		t.Fatal("the page has no icon")
	}
}

func TestTheSocketSwitchSavesTheSettingTheAppStartsOn(t *testing.T) {
	p, saved := testPanel(t)
	app := pageTester(p, "")
	info, ok := app.AccessByRole(ui.RoleSwitch, "Allow external agents")
	if !ok {
		t.Fatal("the page has no switch for external agents")
	}
	app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	app.Frame()

	if len(*saved) != 1 || (*saved)[0].ExternalIPC == nil || !*(*saved)[0].ExternalIPC {
		t.Fatalf("saved patches = %+v, want externalIPC on", *saved)
	}
	if !p.settings.ExternalIPC {
		t.Fatal("the page did not take the saved setting")
	}
	openAdvanced(t, app)
	if !app.HasText("Answering below.") {
		t.Fatalf("the socket still reads off after turning it on: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestASwitchThatCouldNotOpenTheSocketSaysSo(t *testing.T) {
	p, _ := testPanel(t)
	p.settings.ExternalIPC = true
	p.channel.Listening = func() bool { return false }
	app := pageTester(p, "")
	if !app.HasText("Not answering") && !app.HasText("Another copy of Mark Go Go may already be listening") {
		t.Fatalf("a switch with no socket behind it reads as listening or off: %q", app.Texts())
	}
	if !app.HasText("Another copy of Mark Go Go may already be listening") {
		t.Fatalf("the page does not say why nothing answers: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestResetTurnsTheSocketBackOff(t *testing.T) {
	p, saved := testPanel(t)
	p.settings.ExternalIPC = true
	page := p.settingsPage()
	if !page.Dirty() {
		t.Fatal("a page with the channel on does not report a change from the default")
	}
	page.Reset()

	if len(*saved) != 1 || (*saved)[0].ExternalIPC == nil || *(*saved)[0].ExternalIPC {
		t.Fatalf("saved patches = %+v, want externalIPC off", *saved)
	}
	if p.settings.ExternalIPC || page.Dirty() {
		t.Fatal("reset left the channel on")
	}
}

func TestInstallingAndUninstallingTheCommandFromThePage(t *testing.T) {
	p, _ := testPanel(t)
	app := pageTester(p, "")
	if !app.HasText("Not installed") {
		t.Fatalf("a missing command is not reported: %q", app.Texts())
	}
	if err := app.Click("Install the markgogo command"); err != nil {
		t.Fatalf("clicking Install: %v", err)
	}
	app.Frame()
	if _, err := os.Lstat(p.install.Path()); err != nil {
		t.Fatalf("Install left no command: %v", err)
	}
	if !app.HasText("Installed") {
		t.Fatalf("the page still reports the command missing: %q", app.Texts())
	}
	if err := app.Click("Uninstall the markgogo command"); err != nil {
		t.Fatalf("clicking Uninstall: %v", err)
	}
	app.Frame()
	if _, err := os.Lstat(p.install.Path()); !os.IsNotExist(err) {
		t.Fatalf("Uninstall left the command: %v", err)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestABuildWithoutTheCommandSaysHowToGetOne(t *testing.T) {
	p, _ := testPanel(t)
	p.install.Source = ""
	app := pageTester(p, "")
	if !app.HasText("Not in this build") {
		t.Fatalf("the page does not report a build without markgogo: %q", app.Texts())
	}
	const command = "go build -o ~/.local/bin/markgogo ./cmd/markgogo"
	if _, ok := app.Find(command); !ok {
		t.Fatalf("the build command is not fully visible: %q", app.Texts())
	}
	if _, ok := app.AccessNamed("Copy Build command"); !ok {
		t.Fatalf("the build command is not in a copyable block: %q", app.Texts())
	}
	if _, ok := app.Find("Keep ~/.local/bin on your PATH."); !ok {
		t.Fatalf("the PATH note is not its own readable line: %q", app.Texts())
	}
	if info, ok := app.AccessNamed("Install the markgogo command"); !ok || !info.Disabled {
		t.Fatalf("Install = %+v, %t; want a disabled button", info, ok)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestAForeignCommandAtTheInstallPathIsLeftAlone(t *testing.T) {
	p, _ := testPanel(t)
	if err := os.MkdirAll(p.install.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.install.Path(), []byte("#!/bin/sh\necho someone else\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	app := pageTester(p, "")
	if !app.HasText("In the way") {
		t.Fatalf("a foreign command is not reported: %q", app.Texts())
	}
	if !app.HasText("Another program's markgogo is at this path") {
		t.Fatalf("the page does not say why it leaves the path alone: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCopyPromptDescribesThePromptNotTheConnection(t *testing.T) {
	p, _ := testPanel(t)
	app := pageTester(p, "")
	if !app.HasText("Copy Codex's workspace instructions") {
		t.Fatalf("Copy prompt does not say what it copies: %q", app.Texts())
	}
	if app.HasText("A sandboxed tool") {
		t.Fatalf("Copy prompt still uses the connection summary: %q", app.Texts())
	}
	if err := app.Click("Copy the prompt for Codex"); err != nil {
		t.Fatal(err)
	}
	if got := app.Clipboard(); !strings.Contains(got, "sandbox") {
		t.Fatalf("copied %q, want the unchanged Codex prompt", got)
	}

	openAdvanced(t, app)
	if !app.HasText("A sandboxed tool") {
		t.Fatalf("the connection summary left the page: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestCopyingAPromptCopiesTheSelectedHarness(t *testing.T) {
	p, _ := testPanel(t)
	app := pageTester(p, "")
	chooseAgent(t, app, "Pi")
	if err := app.Click("Copy the prompt for Pi"); err != nil {
		t.Fatalf("copying the prompt: %v", err)
	}
	if got := app.Clipboard(); !strings.Contains(got, "SKILL.md") || !strings.Contains(got, "ipc.sock") {
		t.Fatalf("copied %q, want the Pi prompt", got)
	}

	chooseAgent(t, app, "Codex")
	if err := app.Click("Copy the prompt for Codex"); err != nil {
		t.Fatalf("copying the Codex prompt: %v", err)
	}
	if got := app.Clipboard(); !strings.Contains(got, "sandbox") {
		t.Fatalf("copied %q, want what Codex is told about its sandbox", got)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestOtherKeepsTheMCPConnectionReachable(t *testing.T) {
	p, _ := testPanel(t)
	app := pageTester(p, "")
	chooseAgent(t, app, "Other")
	openAdvanced(t, app)
	if err := app.Click("Copy what connects Other"); err != nil {
		t.Fatalf("copying the Other connection: %v", err)
	}
	if got := app.Clipboard(); got != agentguide.MCPConfig {
		t.Fatalf("copied %q, want the MCP configuration", got)
	}
	if !app.HasText(agentguide.MCPConfig) {
		t.Fatalf("Other's MCP configuration is not on screen: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestTheSkillCanBeCopiedAndInstalled(t *testing.T) {
	p, _ := testPanel(t)
	app := pageTester(p, "")
	openAdvanced(t, app)
	if err := app.Click("Copy SKILL.md"); err != nil {
		t.Fatalf("copying the skill: %v", err)
	}
	if got := app.Clipboard(); got != agentguide.Skill() {
		t.Fatalf("copied %q, want the static SKILL.md", got)
	}
	if err := app.Click("Install SKILL.md"); err != nil {
		t.Fatalf("installing the skill: %v", err)
	}
	app.Frame()
	path := agentguide.SkillPath(p.userData)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Install SKILL.md wrote nothing: %v", err)
	}
	if !app.HasText("Written to") {
		t.Fatalf("the page does not say where the skill went: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestTheMCPConfigurationStartsCollapsedAndCanBeCopied(t *testing.T) {
	p, _ := testPanel(t)
	app := pageTester(p, "")
	if app.HasText(agentguide.MCPConfig) {
		t.Fatal("the MCP configuration is on screen before the reader opens Advanced")
	}
	openAdvanced(t, app)
	if !app.HasText(agentguide.MCPConfig) {
		t.Fatalf("the opened configuration is not on screen: %q", app.Texts())
	}
	if err := app.Click("Copy MCP configuration"); err != nil {
		t.Fatalf("copying the configuration: %v", err)
	}
	if got := app.Clipboard(); got != agentguide.MCPConfig {
		t.Fatalf("copied %q, want the MCP configuration", got)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestTheLastExternalCallNamesTheClientAndTheTime(t *testing.T) {
	p, _ := testPanel(t)
	at := time.Date(2026, 11, 25, 9, 11, 0, 0, time.UTC)
	p.channel.LastCall = func() (string, time.Time, bool) { return "markgogo-mcp 0.6.0", at, true }
	app := pageTester(p, "")
	openAdvanced(t, app)
	if !app.HasText("markgogo-mcp 0.6.0 · 2026-11-25 09:11 UTC") {
		t.Fatalf("the last call is not on screen: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestASocketNobodyHasUsedSaysSo(t *testing.T) {
	p, _ := testPanel(t)
	app := pageTester(p, "")
	openAdvanced(t, app)
	if !app.HasText("No external agent has used the socket since Mark Go Go started.") {
		t.Fatalf("a socket nobody has used reads oddly: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSearchFindsOnlyTheRowsThatMatch(t *testing.T) {
	p, _ := testPanel(t)
	at := time.Date(2026, 11, 25, 9, 11, 0, 0, time.UTC)
	p.channel.LastCall = func() (string, time.Time, bool) { return "markgogo-mcp 0.6.0", at, true }
	app := pageTester(p, "markgogo-mcp")
	if !app.HasText("Last external call") || !app.HasText("markgogo-mcp 0.6.0 · 2026-11-25 09:11 UTC") {
		t.Fatalf("search lost the row that matched: %q", app.Texts())
	}
	if app.HasText("Copy prompt") || app.HasText("Not installed") {
		t.Fatalf("search left unrelated rows: %q", app.Texts())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSearchOpensAdvancedWithoutPlayingTheExpandMotion(t *testing.T) {
	p, _ := testPanel(t)
	page := p.settingsPage()
	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			page.Draw(nativeui.SettingsQuery{Text: "socket"})
			portrait.SecondaryButton("Following action", "Following action")
		})
	}, 640, 900)
	app.Frame()
	if !app.HasText("Socket") || !p.advancedOpen {
		t.Fatalf("search did not open Advanced onto the matching row: %q", app.Texts())
	}
	first, ok := app.AccessByRole(ui.RoleButton, "Following action")
	if !ok {
		t.Fatal("Following action not found after search opened Advanced")
	}
	app.Advance(portrait.Motion.Expand)
	app.Frame()
	settled, ok := app.AccessByRole(ui.RoleButton, "Following action")
	if !ok {
		t.Fatal("Following action not found after settling")
	}
	if first.Bounds.Y != settled.Bounds.Y {
		t.Fatalf("search opened Advanced with animation from y=%v to y=%v, want immediate landing", first.Bounds.Y, settled.Bounds.Y)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestExpandedConnectionCopyHasARaisedFace(t *testing.T) {
	p, _ := testPanel(t)
	app := pageTester(p, "")
	openAdvanced(t, app)
	copy, ok := app.AccessByRole(ui.RoleButton, "Copy what connects Codex")
	if !ok {
		t.Fatal("missing connection Copy button")
	}
	x, y := int(copy.Bounds.X), int(copy.Bounds.Y+copy.Bounds.H/2)
	img := app.Image()
	if face, behind := img.RGBAAt(x+5, y), img.RGBAAt(x-6, y); face == behind {
		t.Errorf("Copy has no face of its own: button and card are both %v", face)
	}
	uitest.AssertReactiveClean(t, app)
}
