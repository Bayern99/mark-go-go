package nativeui

import (
	"context"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestCommandBarTransitions(t *testing.T) {
	cases := []struct {
		name        string
		open        bool
		event       commandEvent
		wantOpen    bool
		wantChanged bool
		wantOpened  bool
		wantClosed  bool
	}{
		{
			name:        "closed open opens bar",
			open:        false,
			event:       commandEventOpen,
			wantOpen:    true,
			wantChanged: true,
			wantOpened:  true,
		},
		{
			name:     "closed close is noop",
			open:     false,
			event:    commandEventClose,
			wantOpen: false,
		},
		{
			name:        "closed toggle opens bar",
			open:        false,
			event:       commandEventToggle,
			wantOpen:    true,
			wantChanged: true,
			wantOpened:  true,
		},
		{
			name:     "open open is noop",
			open:     true,
			event:    commandEventOpen,
			wantOpen: true,
		},
		{
			name:        "open close closes bar",
			open:        true,
			event:       commandEventClose,
			wantOpen:    false,
			wantChanged: true,
			wantClosed:  true,
		},
		{
			name:        "open toggle closes bar",
			open:        true,
			event:       commandEventToggle,
			wantOpen:    false,
			wantChanged: true,
			wantClosed:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := transitionCommandBar(tc.open, tc.event)
			if got.nextOpen != tc.wantOpen || got.changed != tc.wantChanged || got.opened != tc.wantOpened || got.closed != tc.wantClosed {
				t.Fatalf("transition(%v, %v) = %+v, want open=%v changed=%v opened=%v closed=%v",
					tc.open, tc.event, got, tc.wantOpen, tc.wantChanged, tc.wantOpened, tc.wantClosed)
			}
		})
	}
}

func TestCommandShortcutSinglePathFromMarkdownEditor(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  ui.Key
	}{
		{name: "Cmd+K", key: ui.KeyK},
		{name: "Cmd+T", key: ui.KeyT},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newTestWindow()
			w.ctx = context.Background()
			w.snapshot = workspace.WorkspaceSnapshot{
				ID: "w", Page: workspace.WindowPageWorkspace, Kind: "folder", Root: "/notes", Name: "Notes",
				ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "One.md", Path: "/notes/One.md", ViewMode: "markdown"}},
			}
			doc := nativeeditor.New("# Heading\n\nBody text.\n")
			doc.SetEditorTokens(w.editorTokens.Get)
			doc.SetMode(nativeeditor.Markdown)
			w.documents["a"] = &openDocument{source: doc, published: doc.Version(), tokensBound: true}
			w.syncSignals()
			app := ui.NewTester(w.View, 1100, 720)
			app.Frame()

			app.Key(ui.Cmd, tc.key)
			if !w.shell.command.visible() {
				t.Fatalf("%s from markdown editor did not open command bar", tc.name)
			}
			app.Key(ui.Cmd, tc.key)
			if w.shell.command.visible() {
				t.Fatalf("second %s did not close command bar", tc.name)
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}
