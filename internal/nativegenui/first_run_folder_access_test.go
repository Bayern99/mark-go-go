package nativegenui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestFirstRunPreselectedBackendClickSavesAndSerializesFolderAccess(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MARKGOGO_USER_DATA", dir)
	accessCalls := 0
	origStart := startFolderAccess
	startFolderAccess = func() { accessCalls++ }
	t.Cleanup(func() { startFolderAccess = origStart })

	settings := workspace.DefaultSettings()
	settings.GenUI.Backend = genui.BackendCodex
	p, saved := settingsPanel(t, settings)
	p.save = func(patch workspace.SettingsPatch) (workspace.Settings, error) {
		*saved = append(*saved, patch)
		applyTestSettings(&p.settings, patch)
		data, err := json.MarshalIndent(p.settings, "", "  ")
		if err != nil {
			return workspace.Settings{}, err
		}
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), append(data, '\n'), 0o644); err != nil {
			return workspace.Settings{}, err
		}
		return p.settings, nil
	}

	app := pageTester(p, "")
	card, ok := app.AccessByRole(ui.RoleRadio, "Codex backend")
	if !ok || !card.Selected {
		t.Fatalf("Codex was not preselected: %+v texts=%q", card, app.Texts())
	}
	chooseBackend(t, app, "Codex")
	if accessCalls != 1 {
		t.Fatalf("clicking the preselected backend requested folder access %d times, want 1", accessCalls)
	}
	if len(*saved) != 1 || (*saved)[0].GenUI == nil || (*saved)[0].GenUI.Backend == nil || *(*saved)[0].GenUI.Backend != genui.BackendCodex {
		t.Fatalf("clicking the preselected backend saved %+v", *saved)
	}
	stored, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(stored) {
		t.Fatalf("settings.json = %s", stored)
	}

	waitEntered := make(chan struct{})
	releaseWait := make(chan struct{})
	origWait := waitFolderAccess
	origNeeds := folderAccessNeedsWait
	waitFolderAccess = func() {
		close(waitEntered)
		<-releaseWait
	}
	folderAccessNeedsWait = func() bool { return true }
	t.Cleanup(func() {
		waitFolderAccess = origWait
		folderAccessNeedsWait = origNeeds
	})

	probeStarted := make(chan struct{})
	work := syncedUI(p)
	p.probe = func(string) (genui.ProbeResult, error) {
		close(probeStarted)
		return genui.ProbeResult{Status: genui.AgentUnknown}, nil
	}
	p.refresh = func(string) (genui.ModelCatalog, error) {
		return genui.ModelCatalog{Models: []genui.ModelOption{{ID: "gpt-6-sol"}}, CurrentModel: "gpt-6-sol"}, nil
	}
	app = pageTester(p, "")
	clickButton(t, app, "Test & Refresh")
	select {
	case <-waitEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("folder access wait did not start")
	}
	select {
	case <-probeStarted:
		t.Fatal("Probe started before folder access finished")
	default:
	}
	if !p.status(genui.BackendCodex).waitingFolder.Load() {
		t.Fatal("settings did not show the folder-access wait")
	}
	app.Frame()
	if !app.HasText(folderAccessWaitNote) {
		t.Fatalf("wait status missing: %q", app.Texts())
	}
	close(releaseWait)
	<-probeStarted
	runUI(t, work)
	app.Frame()
	if p.settings.GenUI.Backend != genui.BackendCodex {
		t.Fatalf("successful test left backend %q", p.settings.GenUI.Backend)
	}
	backendSaves := 0
	for _, patch := range *saved {
		if patch.GenUI != nil && patch.GenUI.Backend != nil && *patch.GenUI.Backend == genui.BackendCodex {
			backendSaves++
		}
	}
	if backendSaves < 2 {
		t.Fatalf("successful Test & Refresh did not persist the backend choice: %+v", *saved)
	}

	p.probe = func(string) (genui.ProbeResult, error) {
		return genui.ProbeResult{}, context.DeadlineExceeded
	}
	waitFolderAccess = func() {}
	folderAccessNeedsWait = func() bool { return false }
	app = pageTester(p, "")
	clickButton(t, app, "Test & Refresh")
	runUI(t, work)
	app.Frame()
	if runtime.GOOS == "darwin" {
		if !app.HasText("folder access") || !app.HasText("Open System Settings") {
			t.Fatalf("timeout copy lacks folder permission guidance: %q", app.Texts())
		}
	} else if !app.HasText("Run the command in Terminal") {
		t.Fatalf("timeout copy = %q", app.Texts())
	}
}

func TestGenerateWaitsForFolderAccessBeforeLaunch(t *testing.T) {
	doc := workspace.DocumentInfo{ID: "doc", Name: "a.md", Path: "a.md"}
	v := &documentView{loaded: true}
	started := 0
	done := make(chan error, 1)
	p := &panel{
		win:      lifecycleWindow(doc, "# Title\n"),
		views:    map[string]*documentView{"doc": v},
		settings: lifecycleSettings(),
		launchGeneration: func(context.Context, string, genui.GenerateRequest, func(genui.GenerateProgress) error) <-chan error {
			started++
			return done
		},
	}
	uiq := queuePanelUI(p)
	waitEntered := make(chan struct{})
	releaseWait := make(chan struct{})
	origWait := waitFolderAccess
	origNeeds := folderAccessNeedsWait
	waitFolderAccess = func() {
		close(waitEntered)
		<-releaseWait
	}
	folderAccessNeedsWait = func() bool { return true }
	t.Cleanup(func() {
		waitFolderAccess = origWait
		folderAccessNeedsWait = origNeeds
	})
	p.generate(v, nil, "")
	select {
	case <-waitEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("folder access wait did not start")
	}
	if started != 0 {
		t.Fatal("generation launched before folder access finished")
	}
	if v.message != folderAccessWaitNote {
		t.Fatalf("generation wait message = %q", v.message)
	}
	close(releaseWait)
	fn := <-uiq
	fn()
	if started != 1 {
		t.Fatalf("generation launched %d times after folder access, want 1", started)
	}
}
