package nativeui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func benchmarkWindow(fileCount int) (*Window, *ui.Tester) {
	const root = "/library"
	var text strings.Builder
	text.WriteString("# Architecture Notes\n\n")
	for i := range 24 {
		fmt.Fprintf(&text, "## Section %02d\n\nParagraph text for section %02d with **emphasis**, `inline code`, and [reference](https://example.com/%02d).\n\n", i, i, i)
	}
	doc := nativeeditor.New(text.String())
	doc.SetMode(nativeeditor.Mode("preview"))

	w := newWindow(workspace.NewService(), &headlessWindowSurface{})
	w.ctx = context.Background()
	w.preferences = &preferenceStore{
		values: map[string]string{
			readingSizePreference:  "16",
			codeSizePreference:     "13",
			readingWidthPreference: "700",
		},
		windows: map[*Window]bool{},
	}
	w.applyShellPreferences()
	w.documents = map[string]*openDocument{
		"doc-0000": {
			source:    doc,
			published: doc.Version(),
		},
	}
	w.snapshot = workspace.WorkspaceSnapshot{
		ID:       "library",
		Page:     workspace.WindowPageWorkspace,
		Kind:     "folder",
		Name:     "Library",
		Root:     root,
		ActiveID: "doc-0000",
		Workspaces: []workspace.WorkspaceSummary{
			{ID: "library", Root: root, Name: "Library", Kind: "folder"},
			{ID: "notes", Root: "/notes", Name: "Notes", Kind: "folder"},
		},
	}
	w.recents = []workspace.RecentWorkspace{
		{Name: "Archive", Root: "/archive"},
		{Name: "Drafts", Root: "/drafts"},
	}

	openCount := min(fileCount, 6)
	w.snapshot.Documents = make([]workspace.DocumentInfo, 0, openCount)
	w.navigation.Root = root
	w.navigation.Total = fileCount
	w.navigation.Entries = make([]workspace.NavEntry, 0, fileCount)
	for i := range fileCount {
		name := fmt.Sprintf("note-%04d.md", i)
		path := root + "/" + name
		docID := ""
		if i < openCount {
			docID = fmt.Sprintf("doc-%04d", i)
			w.snapshot.Documents = append(w.snapshot.Documents, workspace.DocumentInfo{
				ID:            docID,
				Name:          name,
				Path:          path,
				WorkspaceRoot: root,
				ViewMode:      "preview",
			})
		}
		w.navigation.Entries = append(w.navigation.Entries, workspace.NavEntry{
			ID:         "file:" + name,
			Kind:       "file",
			Name:       name,
			Path:       path,
			DocumentID: docID,
		})
	}

	app := ui.NewTester(w.View, 1280, 820)
	app.Frame()
	app.Frame()
	return w, app
}

func BenchmarkWindowIdleAndHoverFrame(b *testing.B) {
	_, app := benchmarkWindow(24)
	b.Run("Idle", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			app.Frame()
		}
	})
	b.Run("HoverSweep", func(b *testing.B) {
		coords := [][2]float32{
			{120, 140},
			{120, 176},
			{120, 212},
			{120, 320},
			{120, 360},
			{640, 28},
			{900, 28},
			{640, 300},
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := range b.N {
			pt := coords[i%len(coords)]
			app.MoveTo(ui.Point{X: pt[0], Y: pt[1]})
		}
	})
}

func BenchmarkSidebar2000FilesFrame(b *testing.B) {
	_, app := benchmarkWindow(2000)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		app.Frame()
	}
}
