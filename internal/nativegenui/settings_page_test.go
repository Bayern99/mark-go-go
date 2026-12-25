package nativegenui

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/folderaccess"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func settingsPanel(t *testing.T, settings workspace.Settings) (*panel, *[]workspace.SettingsPatch) {
	t.Helper()
	if settings.GenUI.Backend == "" {
		settings.GenUI.Backend = genui.BackendAntigravity
	}
	saved := &[]workspace.SettingsPatch{}
	p := &panel{settings: settings, settingsMessage: ""}
	p.save = func(patch workspace.SettingsPatch) (workspace.Settings, error) {
		*saved = append(*saved, patch)
		applyTestSettings(&p.settings, patch)
		return p.settings, nil
	}
	return p, saved
}

func applyTestSettings(settings *workspace.Settings, patch workspace.SettingsPatch) {
	if patch.GenUI == nil {
		return
	}
	if patch.GenUI.Backend != nil {
		settings.GenUI.Backend = *patch.GenUI.Backend
	}
	for id, backendPatch := range patch.GenUI.Backends {
		backend := settings.GenUI.For(id)
		if backendPatch.Command != nil {
			backend.Command = *backendPatch.Command
		}
		if backendPatch.Args != nil {
			backend.Args = *backendPatch.Args
		}
		if backendPatch.Model != nil {
			backend.Model = *backendPatch.Model
		}
		if backendPatch.Provider != nil {
			backend.Provider = *backendPatch.Provider
		}
		if backendPatch.Models != nil {
			backend.Models = *backendPatch.Models
		}
		if backendPatch.ThoughtLevel != nil {
			backend.ThoughtLevel = *backendPatch.ThoughtLevel
		}
		if settings.GenUI.Backends == nil {
			settings.GenUI.Backends = map[string]workspace.GenUIBackend{}
		}
		settings.GenUI.Backends[id] = backend
	}
}

func pageTester(p *panel, query string) *ui.Tester {
	page := p.settingsPage()
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
			page.Draw(nativeui.SettingsQuery{Text: query})
		})
	}, 640, 900)
	app.Frame()
	return app
}

func chooseBackend(t *testing.T, app *ui.Tester, name string) {
	t.Helper()
	card, ok := app.AccessByRole(ui.RoleRadio, name+" backend")
	if !ok {
		t.Fatalf("no %s backend card; texts: %q", name, app.Texts())
	}
	app.ClickAt(ui.Point{X: card.Bounds.X + card.Bounds.W/2, Y: card.Bounds.Y + card.Bounds.H/2})
	app.Frame()
}

func TestTheDefaultPageGroupsBackendConnectionGenerationAndAdvanced(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	app := pageTester(p, "")
	headings := []string{"Backend", "Connection", "Generation", "Advanced"}
	wants := []string{"Model", "Test & Refresh"}
	if runtime.GOOS == "darwin" {
		headings = []string{"Backend", "Connection", "Generation", "Privacy", "Advanced"}
		wants = append(wants, "Documents and Downloads", "macOS may ask to access Documents and Downloads because the agent CLI reads its own configuration. Choose Allow.", "Full Disk Access", "Open System Settings")
	}
	for _, heading := range headings {
		if _, ok := app.AccessByRole(ui.RoleHeading, heading); !ok {
			t.Fatalf("the default page has no %q group heading: %q", heading, app.Texts())
		}
	}
	for _, want := range wants {
		if !app.HasText(want) {
			t.Fatalf("the default page lacks %q: %q", want, app.Texts())
		}
	}
	if _, ok := app.AccessByRole(ui.RoleMenuButton, "Backend"); ok {
		t.Fatal("the backend is still a select instead of the cards")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Sign in in Terminal"); ok {
		t.Fatal("Sign in is on the default page before the backend needs it")
	}
	if app.HasText("Agent command") || app.HasText("Arguments") {
		t.Fatalf("a known backend's Advanced rows start open: %q", app.Texts())
	}
	for _, name := range []string{"Codex backend", "Pi backend", "Antigravity backend", "Custom ACP backend"} {
		if _, ok := app.AccessByRole(ui.RoleRadio, name); !ok {
			t.Fatalf("the 2×2 backend cards lack %q: %q", name, app.Texts())
		}
	}
}

func TestSelectingOrSavingABackendRequestsFolderAccess(t *testing.T) {
	calls := 0
	orig := startFolderAccess
	startFolderAccess = func() { calls++ }
	t.Cleanup(func() { startFolderAccess = orig })

	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = ""
	p := &panel{settings: settings}
	p.save = func(patch workspace.SettingsPatch) (workspace.Settings, error) {
		applyTestSettings(&p.settings, patch)
		return p.settings, nil
	}
	p.selectBackend(genui.BackendCodex)
	if calls != 1 {
		t.Fatalf("selecting a backend requested folder access %d times, want 1", calls)
	}
	command := "codex-acp"
	p.saveBackend(genui.BackendCodex, workspace.GenUIBackendPatch{Command: &command})
	if calls != 2 {
		t.Fatalf("saving a backend requested folder access %d times, want 2", calls)
	}
}

func TestAFailedBackendSaveDoesNotRequestFolderAccess(t *testing.T) {
	calls := 0
	orig := startFolderAccess
	startFolderAccess = func() { calls++ }
	t.Cleanup(func() { startFolderAccess = orig })

	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = ""
	p := &panel{settings: settings}
	p.save = func(workspace.SettingsPatch) (workspace.Settings, error) {
		return workspace.Settings{}, errors.New("disk full")
	}
	p.selectBackend(genui.BackendCodex)
	if calls != 0 {
		t.Fatalf("a failed backend save requested folder access %d times", calls)
	}
}

func TestGenUISettingsKeywordsOmitDiskAccessOffMacOS(t *testing.T) {
	src, err := os.ReadFile("settings.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	start := strings.Index(text, "func genuiSettingsKeywords()")
	if start < 0 {
		t.Fatal("genuiSettingsKeywords is missing")
	}
	fn := text[start:]
	if i := strings.Index(fn[1:], "\nfunc "); i >= 0 {
		fn = fn[:i+1]
	}
	if !strings.Contains(fn, `runtime.GOOS == "darwin"`) || !strings.Contains(fn, "diskAccessKeywords") || !strings.Contains(fn, "folderAccessKeywords") {
		t.Fatal("disk and folder access search keywords must be added only on macOS")
	}
	darwin := strings.Index(fn, `runtime.GOOS == "darwin"`)
	if darwin < 0 || strings.Contains(fn[:darwin], "folderAccessKeywords") || strings.Contains(fn[:darwin], "diskAccessKeywords") {
		t.Fatal("folder and disk access search keywords must stay inside the macOS branch")
	}
	keywords := strings.Join(genuiSettingsKeywords(), " ")
	if runtime.GOOS == "darwin" {
		if !strings.Contains(keywords, diskAccessKeywords) || !strings.Contains(keywords, folderAccessKeywords) {
			t.Fatalf("macOS keywords = %q", keywords)
		}
		return
	}
	if strings.Contains(keywords, "full disk access") || strings.Contains(keywords, diskAccessKeywords) {
		t.Fatalf("non-macOS keywords still include disk access: %q", keywords)
	}
	if strings.Contains(keywords, folderAccessKeywords) || strings.Contains(keywords, "folder access") {
		t.Fatalf("non-macOS keywords still include folder access: %q", keywords)
	}
}

func TestPrivacyButtonOpensSystemSettings(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Full Disk Access is a macOS settings entry")
	}
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	app := pageTester(p, "")
	if err := app.Click("Open System Settings"); err != nil {
		t.Fatal(err)
	}
	opened := app.OpenedURLs()
	if len(opened) != 1 || opened[0] != folderaccess.FullDiskAccessURL {
		t.Fatalf("opened URLs = %v, want %q", opened, folderaccess.FullDiskAccessURL)
	}
}

func TestAnEmptyModelListKeepsTheLoadHintOnce(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	app := pageTester(p, "")
	chooseBackend(t, app, "Custom ACP")
	count := 0
	hint := "Test & Refresh to load the models the backend offers."
	for _, text := range app.Texts() {
		if text == hint {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("empty model hint appeared %d times: %q", count, app.Texts())
	}
}

func TestGenUISettingsOffersFourChoosableBackends(t *testing.T) {
	p, saved := settingsPanel(t, workspace.DefaultSettings())
	app := pageTester(p, "")

	for name, prompt := range map[string]string{
		"Codex": "codex-acp", "Pi": "pi --mode rpc", "Antigravity": "agy acp", "Custom ACP": "Your own ACP agent over stdio",
	} {
		card, ok := app.AccessByRole(ui.RoleRadio, name+" backend")
		if !ok {
			t.Fatalf("the page has no %s backend card: %q", name, app.Texts())
		}
		if !uitest.Inside(uitest.Text(t, app, prompt).Bounds, card.Bounds) {
			t.Fatalf("the %s card does not name the command it runs: %q", name, app.Texts())
		}
	}
	if app.HasText("Coming soon") {
		t.Fatalf("a backend is still offered as coming soon: %q", app.Texts())
	}
	chooseBackend(t, app, "Codex")
	if len(*saved) != 1 || (*saved)[0].GenUI == nil || (*saved)[0].GenUI.Backend == nil || *(*saved)[0].GenUI.Backend != genui.BackendCodex {
		t.Fatalf("saved patches = %+v, want the codex backend selected", *saved)
	}
	if id, _ := p.settings.GenUI.Active(); id != genui.BackendCodex {
		t.Fatalf("active backend = %q, want codex", id)
	}
	chooseBackend(t, app, "Pi")
	last := (*saved)[len(*saved)-1]
	if last.GenUI == nil || last.GenUI.Backend == nil || *last.GenUI.Backend != genui.BackendPi {
		t.Fatalf("saved patches = %+v, want the Pi backend selected last", *saved)
	}
	if id, _ := p.settings.GenUI.Active(); id != genui.BackendPi {
		t.Fatalf("active backend = %q, want pi", id)
	}
}

func TestBackendCardsShowEachBackendsStatus(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	p.status(genui.BackendAntigravity).probe.Status = genui.AgentReady
	p.status(genui.BackendPi).probe.Status = genui.AgentLoginRequired
	app := pageTester(p, "")

	for name, want := range map[string]string{"Antigravity backend": "Ready", "Pi backend": "Needs sign-in"} {
		card, ok := app.AccessByRole(ui.RoleRadio, name)
		if !ok {
			t.Fatalf("no %s card: %q", name, app.Texts())
		}
		if card.Description != "Status: "+want {
			t.Fatalf("the %s card describes %q, want %q", name, card.Description, "Status: "+want)
		}
		if !app.HasText(want) {
			t.Fatalf("the %s card does not show %q: %q", name, want, app.Texts())
		}
	}

	p.status(genui.BackendPi).busy = true
	p.bump()
	app.Frame()
	if card, ok := app.AccessByRole(ui.RoleRadio, "Pi backend"); !ok || card.Description != "Status: Testing…" {
		t.Fatalf("busy Pi card = %+v, present=%t", card, ok)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestPiReadyConnectionExplainsTheSandboxWithoutInstallCopy(t *testing.T) {
	backend, _ := genui.BackendByID(genui.BackendPi)
	state := &backendStatus{probe: genui.ProbeResult{Status: genui.AgentReady}}
	got := connectionDescription(state, backend)
	if got != piReadyNote || strings.Contains(got, "Install") || strings.Contains(got, backend.InstallHint) {
		t.Fatalf("ready Pi connection copy = %q, want ready and temporary-folder guidance only", got)
	}
	state.probe.Status = genui.AgentMissing
	if got := connectionDescription(state, backend); !strings.Contains(got, backend.InstallHint) {
		t.Fatalf("missing Pi connection copy = %q, want install guidance", got)
	}
}

func TestTestAndRefreshReportsTheBackendAndLoadsItsModels(t *testing.T) {
	settings := workspace.DefaultSettings()
	backend := settings.GenUI.For(genui.BackendAntigravity)
	backend.Model = "model-no-longer-offered"
	settings.GenUI.Backends[genui.BackendAntigravity] = backend
	p, _ := settingsPanel(t, settings)
	started, release := make(chan struct{}), make(chan struct{})
	work := syncedUI(p)
	p.probe = func(id string) (genui.ProbeResult, error) {
		close(started)
		<-release
		return genui.ProbeResult{Status: genui.AgentUnknown, Version: "codex-acp 1.13.1"}, nil
	}
	p.refresh = func(id string) (genui.ModelCatalog, error) {
		return genui.ModelCatalog{
			Models:        []genui.ModelOption{{ID: "gpt-6-sol", Name: "6 Sol"}, {ID: "gpt-6-luna", Name: "6 Luna"}},
			CurrentModel:  "gpt-6-sol",
			ThoughtLevels: []genui.Choice{{Value: "low"}, {Value: "high"}},
			ThoughtLevel:  "high",
		}, nil
	}
	app := pageTester(p, "")
	clickButton(t, app, "Test & Refresh")
	<-started
	if !p.status(genui.BackendAntigravity).busy {
		t.Fatal("the card does not show that the test is running")
	}
	close(release)
	runUI(t, work)
	app.Frame()

	state := p.status(genui.BackendAntigravity)
	if state.probe.Status != genui.AgentReady {
		t.Fatalf("status = %+v, want ready after a nonempty model list", state)
	}
	if !app.HasText("Ready") {
		t.Fatalf("the card does not show the probe result: %q", app.Texts())
	}
	if got := state.catalog.Models; len(got) != 2 || got[0].ID != "gpt-6-sol" {
		t.Fatalf("refreshed models = %+v, want the two the agent declared", got)
	}
	if !app.HasText("The backend no longer offers") {
		t.Fatalf("a saved model outside the refreshed list is not reported: %q", app.Texts())
	}
	trigger, ok := app.AccessByRole(ui.RoleMenuButton, "Model")
	if !ok {
		t.Fatalf("the model row has no menu: %q", app.Texts())
	}
	app.ClickAt(ui.Point{X: trigger.Bounds.X + trigger.Bounds.W/2, Y: trigger.Bounds.Y + trigger.Bounds.H/2})
	app.Frame()
	if !app.HasText("6 Sol") || !app.HasText("6 Luna") {
		t.Fatalf("the refreshed models are not on offer: %q", app.Texts())
	}
}

func TestReasoningEffortAppearsOnlyForAModelThatOffersIt(t *testing.T) {
	settings := workspace.DefaultSettings()
	backend := settings.GenUI.For(genui.BackendAntigravity)
	backend.Model = "gpt-6-astra"
	settings.GenUI.Backends[genui.BackendAntigravity] = backend
	p, _ := settingsPanel(t, settings)
	p.status(genui.BackendAntigravity).catalog = genui.ModelCatalog{
		Models:       []genui.ModelOption{{ID: "gpt-6-astra"}},
		CurrentModel: "gpt-6-astra",
	}
	if app := pageTester(p, ""); app.HasText("Reasoning effort") {
		t.Fatalf("a model without an effort option still shows the choice: %q", app.Texts())
	}

	backend.Model = "gpt-6-sol"
	settings.GenUI.Backends[genui.BackendAntigravity] = backend
	p, _ = settingsPanel(t, settings)
	p.status(genui.BackendAntigravity).catalog = genui.ModelCatalog{
		Models:        []genui.ModelOption{{ID: "gpt-6-sol"}},
		CurrentModel:  "gpt-6-sol",
		ThoughtLevels: []genui.Choice{{Value: "low"}, {Value: "high"}},
	}
	app := pageTester(p, "")
	if !app.HasText("Reasoning effort") {
		t.Fatalf("a model with effort levels hides the choice: %q", app.Texts())
	}
	if app.HasText("How long the model may think before answering.") {
		t.Fatal("Reasoning effort still shows its removed description")
	}
	app = pageTester(p, "think before answering")
	if !app.HasText("Reasoning effort") {
		t.Fatalf("think before answering did not keep Reasoning effort: %q", app.Texts())
	}
	if app.HasText("How long the model may think before answering.") {
		t.Fatal("search surfaced the removed Reasoning effort description")
	}
}

func TestReasoningEffortDisplayMatchesTheGenerationDefault(t *testing.T) {
	for _, tt := range []struct {
		name     string
		backend  string
		explicit string
		levels   []genui.Choice
		want     string
	}{
		{name: "ACP default", backend: genui.BackendAntigravity, levels: []genui.Choice{{Value: "low", Name: "Low"}, {Value: "medium", Name: "Medium"}, {Value: "high", Name: "High"}}, want: "Medium"},
		{name: "ACP explicit", backend: genui.BackendAntigravity, explicit: "high", levels: []genui.Choice{{Value: "low", Name: "Low"}, {Value: "medium", Name: "Medium"}, {Value: "high", Name: "High"}}, want: "High"},
		{name: "ACP without medium", backend: genui.BackendAntigravity, levels: []genui.Choice{{Value: "low", Name: "Low"}, {Value: "high", Name: "High"}}, want: "High"},
		{name: "Pi default", backend: genui.BackendPi, levels: []genui.Choice{{Value: "low", Name: "Low"}, {Value: "medium", Name: "Medium"}, {Value: "high", Name: "High"}}, want: "High"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			settings := workspace.DefaultSettings()
			settings.GenUI.Backend = tt.backend
			backend := settings.GenUI.For(tt.backend)
			backend.ThoughtLevel = tt.explicit
			settings.GenUI.Backends[tt.backend] = backend
			p, _ := settingsPanel(t, settings)
			p.status(tt.backend).catalog = genui.ModelCatalog{ThoughtLevels: tt.levels, ThoughtLevel: "high"}
			app := pageTester(p, "")
			trigger, ok := app.AccessByRole(ui.RoleMenuButton, "Reasoning effort")
			if !ok {
				t.Fatalf("reasoning effort selector is missing: %q", app.Texts())
			}
			if shown := uitest.Text(t, app, tt.want); !uitest.Inside(shown.Bounds, trigger.Bounds) {
				t.Fatalf("selected effort %q is outside the selector: %q", tt.want, app.Texts())
			}
		})
	}
}

func TestAdvancedHoldsTheCommandAndArgumentsAndIsOpenForCustomACP(t *testing.T) {
	p, saved := settingsPanel(t, workspace.DefaultSettings())
	if app := pageTester(p, ""); app.HasText("Agent command") {
		t.Fatalf("a known backend's advanced rows start open: %q", app.Texts())
	}
	custom := genui.BackendCustom
	if _, err := p.save(workspace.SettingsPatch{GenUI: &workspace.GenUIPatch{Backend: &custom}}); err != nil {
		t.Fatal(err)
	}
	app := pageTester(p, "")
	if !app.HasText("Agent command") || !app.HasText("Arguments") {
		t.Fatalf("Custom ACP does not show its command and arguments: %q", app.Texts())
	}

	clickField(t, app, "Agent command")
	app.Type("pi-acp --json")
	app.Frame()
	if err := app.Click("Save command"); err != nil {
		t.Fatalf("saving the command: %v", err)
	}
	app.Frame()
	last := (*saved)[len(*saved)-1]
	if last.GenUI == nil || last.GenUI.Backends[genui.BackendCustom].Command == nil || *last.GenUI.Backends[genui.BackendCustom].Command != "pi-acp --json" {
		t.Fatalf("saved patches = %+v, want the custom command", *saved)
	}
}

func TestSignInInTerminalRunsTheChosenBackendAndIsUnavailableForCustomACP(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	p.status(genui.BackendAntigravity).probe.Status = genui.AgentLoginRequired
	signed := make(chan string, 1)
	work := syncedUI(p)
	p.signIn = func(id string) error {
		signed <- id
		return nil
	}
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	app := setupPageTester(p)
	clickButton(t, app, "Sign in in Terminal")
	runUI(t, work)
	if got := <-signed; got != genui.BackendAntigravity {
		t.Fatalf("signed in %q, want the active backend", got)
	}

	p.setupDismissed = true
	app = setupPageTester(p)
	if _, ok := app.AccessByRole(ui.RoleButton, "Sign in in Terminal"); !ok {
		t.Fatalf("dismissing the guide left no way to sign in: %q", app.Texts())
	}

	custom := genui.BackendCustom
	if _, err := p.save(workspace.SettingsPatch{GenUI: &workspace.GenUIPatch{Backend: &custom}}); err != nil {
		t.Fatal(err)
	}
	app = setupPageTester(p)
	if _, ok := app.AccessByRole(ui.RoleButton, "Sign in in Terminal"); ok {
		t.Fatal("Custom ACP still offers a sign-in this app cannot run")
	}
}

func TestASaveErrorShowsAboveTheBackendControls(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	p.settingsMessage = "The agent command must not be empty."
	app := pageTester(p, "")
	if !app.HasText("The agent command must not be empty.") {
		t.Fatalf("the page hides its save error: %q", app.Texts())
	}
}

func TestTheRefreshFailureKeepsThePreviousModels(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	work := syncedUI(p)
	p.status(genui.BackendAntigravity).catalog = genui.ModelCatalog{
		Models:       []genui.ModelOption{{ID: "gpt-6-sol"}},
		CurrentModel: "gpt-6-sol",
	}
	p.probe = func(string) (genui.ProbeResult, error) {
		return genui.ProbeResult{Status: genui.AgentUnknown}, nil
	}
	p.refresh = func(string) (genui.ModelCatalog, error) {
		return genui.ModelCatalog{}, errors.New("The agent did not answer.")
	}
	app := pageTester(p, "")
	clickButton(t, app, "Test & Refresh")
	runUI(t, work)
	app.Frame()
	if !app.HasText("The agent did not answer.") {
		t.Fatalf("the refresh error is hidden: %q", app.Texts())
	}
	if got := p.status(genui.BackendAntigravity).catalog.Models; len(got) != 1 || got[0].ID != "gpt-6-sol" {
		t.Fatalf("a failed refresh replaced the models: %+v", got)
	}
}

func TestThePanelOptionsShowTheReadOnlyBackendSummaryAndConfigure(t *testing.T) {
	settings := workspace.DefaultSettings()
	p, _ := settingsPanel(t, settings)
	v := &documentView{options: true}
	app := ui.NewTester(func() { p.drawCommandDock(v, workspace.DocumentInfo{}, false) }, 520, 120)
	app.Frame()
	if !app.HasText("Antigravity · Agent default") {
		t.Fatalf("the panel does not summarise the backend and model: %q", app.Texts())
	}
	if _, ok := app.AccessNamed("Configure GenUI"); !ok {
		t.Fatalf("the panel offers no way into the settings: %q", app.Texts())
	}

	settings.GenUI.Backends[genui.BackendAntigravity] = workspace.GenUIBackend{Command: "agy", Args: []string{"acp"}}
	p, _ = settingsPanel(t, settings)
	v = &documentView{options: true}
	app = ui.NewTester(func() { p.drawCommandDock(v, workspace.DocumentInfo{}, false) }, 520, 120)
	app.Frame()
	if !app.HasText("Antigravity · Agent default") {
		t.Fatalf("an empty model is not reported as the agent's own: %q", app.Texts())
	}
}

func TestTheRefreshNotePromisesOnlyWhatTheAppCanKeep(t *testing.T) {
	if strings.Contains(refreshNote, "no local state") || !strings.Contains(refreshNote, "does not submit a generation request") {
		t.Fatalf("refresh note = %q, want a promise the app can keep", refreshNote)
	}
}

func TestAProbeErrorIsFullyReadableInsteadOfEllipsized(t *testing.T) {
	const detail = "The agent refused the session because stdin is not a tty and the sandbox blocked ~/.codex. Re-run Test & Refresh after signing in from a terminal that can reach the agent."
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	p.status(genui.BackendAntigravity).probe.Detail = detail
	app := pageTester(p, "")
	text, ok := visibleCaption(app, "sandbox blocked")
	if !ok {
		t.Fatalf("the probe detail is missing: %q", app.Texts())
	}
	if text != detail || strings.Contains(text, "…") {
		t.Fatalf("the probe detail is truncated: %q", text)
	}
	rect, ok := app.Find(text)
	if !ok || rect.H <= 2*portrait.Type.Meta.Leading {
		t.Fatalf("the probe detail is capped at two lines: %+v text=%q", rect, text)
	}
}

func visibleCaption(app *ui.Tester, needle string) (string, bool) {
	for _, text := range app.Texts() {
		if strings.Contains(text, needle) {
			return text, true
		}
	}
	return "", false
}

func syncedUI(p *panel) chan func() {
	work := make(chan func(), 8)
	p.runOnUI = func(fn func()) { work <- fn }
	return work
}

func runUI(t *testing.T, work chan func()) {
	t.Helper()
	fn := <-work
	fn()
}

func clickButton(t *testing.T, app *ui.Tester, name string) {
	t.Helper()
	info, ok := app.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("no button %q; texts: %q", name, app.Texts())
	}
	app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	app.Frame()
}

func clickField(t *testing.T, app *ui.Tester, name string) {
	t.Helper()
	for _, info := range app.AccessAll() {
		if info.Name != name || !info.Focusable {
			continue
		}
		app.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
		app.Frame()
		return
	}
	t.Fatalf("no focusable field %q; texts: %q", name, app.Texts())
}

func TestUnsetBackendShowsNotSetUpAndNoConcreteModel(t *testing.T) {
	for _, id := range []string{"", genui.BackendCustom} {
		t.Run(id, func(t *testing.T) {
			settings := workspace.DefaultSettings()
			settings.GenUI.Backend = id
			p := &panel{settings: settings}
			p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
				return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
			}
			app := setupPageTester(p)
			unset := "No GenUI backend is set up."
			if id == genui.BackendCustom {
				unset = "Set the command your ACP agent runs in Advanced below."
			}
			if !app.HasText(unset) {
				t.Fatalf("the guide does not say what is unset: %q", app.Texts())
			}
			custom, ok := app.AccessByRole(ui.RoleRadio, "Custom ACP backend")
			if !ok {
				t.Fatalf("the page has no Custom ACP card: %q", app.Texts())
			}
			if custom.Description != "Status: Not set up" {
				t.Fatalf("the Custom ACP card describes %q, want Not set up", custom.Description)
			}
			if !app.HasText("—") || app.HasText("gemini-4-hydrogen") {
				t.Fatalf("unset model row = %q", app.Texts())
			}
			if _, ok := app.AccessByRole(ui.RoleMenuButton, "Model"); ok {
				t.Fatal("an unset backend offered a model before one was read")
			}
		})
	}
}

func TestBackendCardsFollowTheProbeOrder(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	p.checkReadiness = func(id string) (readiness.Readiness, bool) {
		switch id {
		case genui.BackendCodex:
			return readiness.Readiness{State: readiness.Unverified}, true
		case genui.BackendPi:
			return readiness.Readiness{State: readiness.NotInstalled}, true
		case genui.BackendAntigravity:
			return readiness.Readiness{State: readiness.NeedsLogin}, true
		default:
			return readiness.Readiness{}, false
		}
	}
	p.refreshLightReadiness()
	app := pageTester(p, "")
	cards := []struct{ name, status string }{
		{"Codex backend", "Unverified"},
		{"Pi backend", "Not installed"},
		{"Antigravity backend", "Needs sign-in"},
		{"Custom ACP backend", "Not set up"},
	}
	previous := ui.Rect{}
	for i, card := range cards {
		info, ok := app.AccessByRole(ui.RoleRadio, card.name)
		if !ok {
			t.Fatalf("the page has no %q: %q", card.name, app.Texts())
		}
		if i > 0 && (info.Bounds.Y < previous.Y || info.Bounds.Y == previous.Y && info.Bounds.X <= previous.X) {
			t.Fatalf("%q is not laid out after the card before it: %+v", card.name, info.Bounds)
		}
		if info.Description != "Status: "+card.status {
			t.Fatalf("%q describes %q, want %q", card.name, info.Description, "Status: "+card.status)
		}
		if !app.HasText(card.status) {
			t.Fatalf("%q does not report %q: %q", card.name, card.status, app.Texts())
		}
		previous = info.Bounds
	}
}

func TestCheckAgainOnlyResolvesExecutables(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	checks := 0
	p.checkReadiness = func(id string) (readiness.Readiness, bool) {
		checks++
		return readiness.Readiness{State: readiness.NotInstalled}, true
	}
	p.probe = func(string) (genui.ProbeResult, error) {
		t.Fatal("Check again started a process-level probe")
		return genui.ProbeResult{}, nil
	}
	work := syncedUI(p)
	p.currentDocument = func() (*documentView, workspace.DocumentInfo, bool) {
		return &documentView{}, workspace.DocumentInfo{ID: "doc", Path: "doc.md"}, true
	}
	p.refreshLightReadiness()
	checks = 0
	app := setupPageTester(p)
	clickButton(t, app, "Check again")
	runUI(t, work)
	app.Frame()
	if checks != 4 {
		t.Fatalf("checks = %d, want all four backends", checks)
	}
	if card, ok := app.AccessByRole(ui.RoleRadio, "Codex backend"); !ok || card.Description != "Status: Not installed" {
		t.Fatalf("Check again did not update the cards: %+v, present=%t", card, ok)
	}
}

func TestFocusReloadsAnAutomaticBackendWithoutStartingAProcess(t *testing.T) {
	settings := workspace.DefaultSettings()
	p := &panel{settings: settings}
	p.reloadSettings = func() workspace.Settings {
		settings.GenUI.Backend = genui.BackendCodex
		return settings
	}
	p.checkReadiness = func(string) (readiness.Readiness, bool) {
		return readiness.Readiness{State: readiness.Unverified}, true
	}
	p.probe = func(string) (genui.ProbeResult, error) {
		t.Fatal("focus probed an untested backend")
		return genui.ProbeResult{}, nil
	}
	p.probeOnFocus()
	if p.settings.GenUI.Backend != genui.BackendCodex {
		t.Fatalf("focused settings backend = %q, want Codex", p.settings.GenUI.Backend)
	}
}

func TestResetClearsTheModelProvider(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendPi
	backend := settings.GenUI.For(genui.BackendPi)
	backend.Provider = "anthropic"
	settings.GenUI.Backends[genui.BackendPi] = backend
	p, saved := settingsPanel(t, settings)
	page := p.settingsPage()
	if !page.Dirty() {
		t.Fatal("a stored provider did not make the page resettable")
	}
	page.Reset()
	if len(*saved) != 1 {
		t.Fatalf("reset patches = %+v", *saved)
	}
	patch := (*saved)[0].GenUI.Backends[genui.BackendPi]
	if patch.Provider == nil || *patch.Provider != "" {
		t.Fatalf("reset provider = %+v, want an explicit empty provider", patch.Provider)
	}
}

func TestUnsetPanelOffersSetupInsteadOfGeneration(t *testing.T) {
	p := &panel{settings: workspace.DefaultSettings()}
	opened := ""
	p.openSettings = func(id string, _ bool) { opened = id }
	p.startGeneration = func(*documentView, []string) { t.Fatal("setup started generation") }
	v := &documentView{}
	app := ui.NewTester(func() {
		p.drawCommandDock(v, workspace.DocumentInfo{Path: "document.md"}, false)
	}, 520, 120)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Generate"); ok {
		t.Fatal("an unset backend still offers Generate")
	}
	clickButton(t, app, "Set up GenUI…")
	if opened != "genui" {
		t.Fatalf("setup opened %q, want GenUI settings", opened)
	}
}

func TestAFocusRecheckKeepsTheModelsAndOnlyRetestsTheLogin(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	probes, refreshes := 0, 0
	work := syncedUI(p)
	p.probe = func(string) (genui.ProbeResult, error) {
		probes++
		return genui.ProbeResult{Status: genui.AgentReady, Version: "codex-acp 1.13.1"}, nil
	}
	p.refresh = func(string) (genui.ModelCatalog, error) {
		refreshes++
		return genui.ModelCatalog{Models: []genui.ModelOption{{ID: "gpt-6-sol"}}, CurrentModel: "gpt-6-sol"}, nil
	}

	p.probeOnFocus()
	if probes != 0 || refreshes != 0 {
		t.Fatalf("focus probed an untested backend: probes=%d refreshes=%d", probes, refreshes)
	}

	p.status(genui.BackendAntigravity).tested = true
	p.status(genui.BackendAntigravity).catalog = genui.ModelCatalog{Models: []genui.ModelOption{{ID: "gpt-6-sol"}}}
	p.probeOnFocus()
	runUI(t, work)
	if probes != 1 || refreshes != 0 {
		t.Fatalf("focus probes=%d refreshes=%d, want one probe and no model session", probes, refreshes)
	}
	if got := p.status(genui.BackendAntigravity).probe.Status; got != genui.AgentReady {
		t.Fatalf("status after focus = %q, want the sign-in it found", got)
	}
	if got := p.status(genui.BackendAntigravity).catalog.Models; len(got) != 1 {
		t.Fatalf("focus dropped the known models: %+v", got)
	}
}

func TestAdvancedArgumentsRoundTripIndividualValues(t *testing.T) {
	settings := workspace.DefaultSettings()
	id := genui.BackendCustom
	settings.GenUI.Backend = id
	backend := settings.GenUI.For(id)
	backend.Args = []string{"--profile", "a b", ""}
	settings.GenUI.Backends[id] = backend
	p, saved := settingsPanel(t, settings)
	app := pageTester(p, "")
	field, ok := app.AccessByRole(ui.RoleTextField, "Arguments")
	if !ok || field.Value != `["--profile","a b",""]` {
		t.Errorf("arguments field = %+v", field)
	}
	clickField(t, app, "Arguments")
	app.Key(ui.Cmd, ui.KeyA)
	app.Type(`["--profile","a different profile","", "C:\\Agent"]`)
	app.Frame()
	clickButton(t, app, "Save arguments")
	if len(*saved) == 0 {
		t.Fatal("no argument patch was saved")
	}
	patch := (*saved)[len(*saved)-1].GenUI.Backends[id]
	if patch.Args == nil || !slices.Equal(*patch.Args, []string{"--profile", "a different profile", "", `C:\Agent`}) {
		t.Fatalf("saved arguments = %+v", patch)
	}
}

func TestPiAdvancedDoesNotOfferACPArguments(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendPi
	p, _ := settingsPanel(t, settings)
	app := pageTester(p, "agent command")
	if _, ok := app.AccessByRole(ui.RoleTextField, "Agent command"); !ok {
		t.Fatal("Pi command field is missing")
	}
	if app.HasText("Arguments") {
		t.Fatal("Pi offered unused ACP arguments")
	}
	if app = pageTester(p, "arguments"); app.HasText("Arguments") {
		t.Fatal("search exposes an ACP arguments field for Pi")
	}
}

func TestPiModelMenuCanChooseBetweenProvidersWithTheSameModelID(t *testing.T) {
	const id = genui.BackendPi
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = id
	p, _ := settingsPanel(t, settings)
	saved := make(chan workspace.GenUIBackendPatch, 1)
	work := syncedUI(p)
	p.confirmSelection = func(_ string, patch workspace.GenUIBackendPatch) (genui.ModelCatalog, workspace.Settings, error) {
		saved <- patch
		return genui.ModelCatalog{}, settings, nil
	}
	p.status(id).catalog = genui.ModelCatalog{Models: []genui.ModelOption{
		{ID: "shared", Name: "Shared Model", Provider: "alpha"},
		{ID: "shared", Name: "Shared Model", Provider: "beta"},
	}}
	app := pageTester(p, "")
	trigger, ok := app.AccessByRole(ui.RoleMenuButton, "Model")
	if !ok {
		t.Fatal("model selector is missing")
	}
	app.ClickAt(ui.Point{X: trigger.Bounds.X + trigger.Bounds.W/2, Y: trigger.Bounds.Y + trigger.Bounds.H/2})
	app.Frame()
	for _, provider := range []string{"alpha", "beta"} {
		if !app.HasText("Shared Model · " + provider) {
			t.Errorf("menu has no distinct choice for %s", provider)
		}
	}
	if err := app.Click("Shared Model · beta"); err != nil {
		t.Fatal(err)
	}
	runUI(t, work)
	patch := <-saved
	if patch.Provider == nil || *patch.Provider != "beta" || patch.Model == nil || *patch.Model != "shared" {
		t.Fatalf("selection = %+v", patch)
	}
}

func TestARejectedModelChoiceDoesNotSaveTheRequestedModel(t *testing.T) {
	settings := workspace.DefaultSettings()
	backend := settings.GenUI.For(genui.BackendAntigravity)
	backend.Model = "model-a"
	backend.Models = []string{"model-a", "model-b"}
	settings.GenUI.Backends[genui.BackendAntigravity] = backend
	p, saved := settingsPanel(t, settings)
	work := syncedUI(p)
	p.confirmSelection = func(_ string, _ workspace.GenUIBackendPatch) (genui.ModelCatalog, workspace.Settings, error) {
		return genui.ModelCatalog{}, workspace.Settings{}, errors.New("The agent rejected the model.")
	}
	app := pageTester(p, "")
	trigger, ok := app.AccessByRole(ui.RoleMenuButton, "Model")
	if !ok {
		t.Fatal("model selector is missing")
	}
	app.ClickAt(ui.Point{X: trigger.Bounds.X + trigger.Bounds.W/2, Y: trigger.Bounds.Y + trigger.Bounds.H/2})
	app.Frame()
	if err := app.Click("model-b"); err != nil {
		t.Fatal(err)
	}
	runUI(t, work)
	if len(*saved) != 0 || p.settings.GenUI.For(genui.BackendAntigravity).Model != "model-a" || p.settingsDetail != "The agent rejected the model." {
		t.Fatal("the requested model was saved without agent confirmation")
	}
}

func TestSearchFindsAgentCommandByBackendRuns(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	app := pageTester(p, "backend runs")
	if !app.HasText("Agent command") {
		t.Fatalf("backend runs did not keep the Agent command row: %q", app.Texts())
	}
}

func TestSearchOpensAdvancedWithoutPlayingTheExpandMotion(t *testing.T) {
	p, _ := settingsPanel(t, workspace.DefaultSettings())
	page := p.settingsPage()
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
			page.Draw(nativeui.SettingsQuery{Text: "agent command"})
			portrait.SecondaryButton("Following action", "Following action")
		})
	}, 640, 900)
	app.Frame()
	if !app.HasText("Agent command") {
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
}

func TestSelectedBackendWhoseCommandIsGoneOffersSetup(t *testing.T) {
	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p := &panel{settings: settings}
	p.checkReadiness = func(string) (readiness.Readiness, bool) {
		return readiness.Readiness{State: readiness.NotInstalled, Detail: "codex-acp was not found."}, true
	}
	p.refreshLightReadiness()
	p.openSettings = func(string, bool) {}
	p.startGeneration = func(*documentView, []string) { t.Fatal("a missing backend started generation") }
	v := &documentView{}
	app := ui.NewTester(func() {
		p.drawCommandDock(v, workspace.DocumentInfo{Path: "document.md"}, false)
	}, 520, 120)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Generate"); ok {
		t.Fatal("a selected backend whose command is gone still offers Generate")
	}
	clickButton(t, app, "Set up GenUI…")
}
