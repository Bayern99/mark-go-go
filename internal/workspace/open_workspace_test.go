package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestWorkspacePageFollowsSelectedRootInsteadOfActiveDocument(t *testing.T) {
	win := &mygo.Window{}
	selected := &workspace{id: "selected", root: t.TempDir(), win: win}
	host := &Service{
		byWindow:    map[*mygo.Window]*workspace{win: selected},
		byWorkspace: map[string]*workspace{selected.id: selected},
		byID:        map[string]*docSession{},
	}

	snapshot, err := host.snapshotWorkspace(win)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Page != WindowPageWorkspace || snapshot.ActiveID != "" {
		t.Fatalf("empty folder page = %q active = %q, want workspace without a document", snapshot.Page, snapshot.ActiveID)
	}

	selected.root = ""
	snapshot, err = host.snapshotWorkspace(win)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Page != WindowPageHome {
		t.Fatalf("rootless page = %q, want home", snapshot.Page)
	}
}

func TestPickFolderOptionsAndUnsuccessfulOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths []string
		err   error
	}{
		{name: "cancel", err: mygo.ErrCanceled},
		{name: "picker failure", err: errors.New("panel unavailable")},
		{name: "open failure", paths: []string{filepath.Join(t.TempDir(), "missing")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := NewService()
			host.settings = &settingsStore{dir: t.TempDir()}
			t.Cleanup(host.CloseAgentCache)
			var options mygo.OpenDialogOptions
			host.OpenFilePanel = func(got mygo.OpenDialogOptions) ([]string, error) {
				options = got
				return tc.paths, tc.err
			}

			root, err := host.PickFolder(context.Background())
			if err == nil || root != "" {
				t.Fatalf("PickFolder = %q, %v, want an unsuccessful result", root, err)
			}
			if options.Title != "Open Folder" || options.ButtonLabel != "Open Folder" || options.Message != "Choose a folder to open as a workspace." || !options.Directory {
				t.Fatalf("folder dialog options = %+v", options)
			}
			host.mu.Lock()
			windows := len(host.byWindow)
			host.mu.Unlock()
			if windows != 0 {
				t.Fatalf("unsuccessful open changed service windows: %d", windows)
			}
		})
	}
}
