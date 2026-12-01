package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/desktop"
	"github.com/egoist/mygo"
)

func TestWorkspaceActivationReportsOnlyHomePresentation(t *testing.T) {
	for _, tc := range []struct {
		name string
		page WindowPage
		want bool
	}{
		{name: "Home", page: WindowPageHome, want: true},
		{name: "Workspace", page: WindowPageWorkspace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			win := &mygo.Window{}
			current := &workspace{id: "current", win: win, page: tc.page}
			host := &Service{
				byWindow:     map[*mygo.Window]*workspace{win: current},
				byWorkspace:  map[string]*workspace{current.id: current},
				byID:         map[string]*docSession{},
				settings:     &settingsStore{dir: t.TempDir()},
				disableWatch: true,
			}
			opened := host.addWorkspaceToWindow("opened", t.TempDir(), "Opened", win)
			if got := host.activateWorkspace(opened); got != tc.want {
				t.Fatalf("Home presentation = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShowHomePreservesSessionAndWorkspaceRestore(t *testing.T) {
	for _, tc := range []struct {
		name string
		root bool
	}{
		{name: "saved document in a folder", root: true},
		{name: "unsaved untitled document"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			win := &mygo.Window{}
			root := ""
			path := ""
			text := "# Unsaved draft\n"
			if tc.root {
				root = t.TempDir()
				path = filepath.Join(root, "Draft.md")
				if err := os.WriteFile(path, []byte("# On disk\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			w := &workspace{id: "workspace", windowID: "window", root: root, win: win, tabs: []string{"document"}, active: "document"}
			host := &Service{
				byWindow:       map[*mygo.Window]*workspace{win: w},
				byWorkspace:    map[string]*workspace{w.id: w},
				byID:           map[string]*docSession{},
				workspaceOrder: []string{w.id},
				settings:       &settingsStore{dir: t.TempDir()},
				disableWatch:   true,
			}
			session := &docSession{
				host: host, id: "document", win: win, ws: w, edited: true, viewMode: "markdown", scrollY: 87,
				pathFn: func() string { return path }, textFn: func() string { return text },
			}
			host.byID[session.id] = session
			ctx := desktop.WithWindow(context.Background(), win)
			if err := host.ShowHome(ctx); err != nil {
				t.Fatal(err)
			}
			snapshot, err := host.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if snapshot.Page != WindowPageHome || snapshot.ActiveID != session.id || snapshot.Root != root || len(snapshot.Documents) != 1 || !snapshot.Documents[0].Edited {
				t.Fatalf("Home snapshot = %+v", snapshot)
			}
			host.emitWorkspace(w)
			snapshot, err = host.Snapshot(ctx)
			if err != nil || snapshot.Page != WindowPageHome {
				t.Fatalf("late workspace notification changed Home: %+v, %v", snapshot, err)
			}
			stored := host.settings.loadSession()
			if len(stored.Workspaces) != 1 || !stored.Workspaces[0].Active || stored.Workspaces[0].ActiveID != session.id || len(stored.Workspaces[0].Tabs) != 1 || stored.Workspaces[0].Tabs[0].ScrollY != 87 {
				t.Fatalf("session stored from Home = %+v", stored.Workspaces)
			}
			plan := planSessionRestore(stored, host.liveRestoreState(nil))
			host.applyRestorePlan(plan)
			snapshot, err = host.Snapshot(ctx)
			if err != nil || snapshot.Page != WindowPageWorkspace || snapshot.ActiveID != session.id {
				t.Fatalf("restart from Home = %+v, %v", snapshot, err)
			}
			if err := host.ShowHome(ctx); err != nil {
				t.Fatal(err)
			}
			host.activateWorkspace(w)
			snapshot, err = host.Snapshot(ctx)
			if err != nil || snapshot.Page != WindowPageWorkspace || snapshot.ActiveID != session.id || session.currentText() != text || session.viewMode != "markdown" || session.scrollY != 87 {
				t.Fatalf("Resume snapshot = %+v, %v; session = %+v", snapshot, err, session)
			}
			if path != "" {
				disk, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if string(disk) != "# On disk\n" {
					t.Fatalf("Home or Resume saved the hidden document: %q", disk)
				}
			}
		})
	}
}
