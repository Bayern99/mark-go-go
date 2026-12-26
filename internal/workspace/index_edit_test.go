package workspace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/desktop"
	"github.com/egoist/mygo"
)

const indexedEditSource = "# Draft\n\nThis introduction supplies the navigation excerpt.\n\n## Chapter\n\nAn edited paragraph.\n"

func editedIndexFixture(tb testing.TB, count int) (*Service, context.Context, *docSession) {
	tb.Helper()
	root := tb.TempDir()
	for i := range count {
		name := fmt.Sprintf("note-%04d.md", i)
		if err := os.WriteFile(filepath.Join(root, name), []byte(indexedEditSource), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	win := &mygo.Window{}
	w := &workspace{id: "workspace", root: root, win: win, tabs: []string{"draft"}, active: "draft"}
	h := &Service{
		byWindow:          map[*mygo.Window]*workspace{win: w},
		byID:              map[string]*docSession{},
		disableWatch:      true,
		navigationChanged: func(*mygo.Window, NavSnapshot) error { return nil },
		searchReady:       func(*mygo.Window, NavSearchResult) error { return nil },
	}
	path := filepath.Join(root, "note-0000.md")
	s := &docSession{
		host:   h,
		id:     "draft",
		ws:     w,
		win:    win,
		pathFn: func() string { return path },
	}
	h.byID[s.id] = s
	ctx := desktop.WithWindow(tb.Context(), win)
	idx := h.indexOf(w)
	h.scanIndex(ctx, w, idx, idx.gen)
	initial, err := h.NavSnapshot(ctx)
	if err != nil || initial.Status != IndexReady || initial.Indexed != count || initial.Total != count {
		tb.Fatalf("initial navigation status = %s, %d of %d indexed, err = %v", initial.Status, initial.Indexed, initial.Total, err)
	}
	return h, ctx, s
}

func TestDocumentIndexRefreshesVisibleChanges(t *testing.T) {
	h, ctx, s := editedIndexFixture(t, 2)
	var navEvents []NavSnapshot
	var searchEvents []NavSearchResult
	h.navigationChanged = func(_ *mygo.Window, snapshot NavSnapshot) error {
		navEvents = append(navEvents, snapshot)
		return nil
	}
	h.searchReady = func(_ *mygo.Window, result NavSearchResult) error {
		searchEvents = append(searchEvents, result)
		return nil
	}

	s.edited = true
	source := indexedEditSource + "First unsaved edit.\n"
	h.refreshOpenDocumentIndex(s, &source, true)
	if len(navEvents) != 1 || !navEvents[0].Entries[0].Edited {
		t.Fatalf("first unsaved navigation = %+v", navEvents)
	}

	source += "More body.\n"
	h.refreshOpenDocumentIndex(s, &source, false)
	if len(navEvents) != 1 || len(searchEvents) != 1 {
		t.Fatalf("ordinary body edit emitted %d navigation and %d search events", len(navEvents)-1, len(searchEvents)-1)
	}

	initialFilter, err := h.SetFilter(ctx, "Chapter")
	if err != nil || len(initialFilter.Hits) != 2 || initialFilter.Hits[0].DocumentID != s.id {
		t.Fatalf("initial filter = %+v, err = %v", initialFilter, err)
	}
	originalOffset := strings.Index(source, "## Chapter")
	source = strings.Replace(source, "## Chapter", "An inserted paragraph.\n\n## Chapter", 1)
	h.refreshOpenDocumentIndex(s, &source, false)
	if len(navEvents) != 1 || len(searchEvents) != 2 {
		t.Fatalf("edit with active filter produced %d navigation and %d search events", len(navEvents)-1, len(searchEvents)-1)
	}
	active := searchEvents[1]
	for _, hit := range active.Hits {
		if hit.DocumentID != s.id {
			continue
		}
		wantOffset := strings.Index(source, "## Chapter")
		if wantOffset == originalOffset || len(hit.Headings) != 1 || hit.Headings[0].Offset != wantOffset {
			t.Fatalf("active filter kept a stale heading: %+v, want offset %d", hit.Headings, wantOffset)
		}
	}
	if len(active.Hits) != 2 || active.Hits[0].DocumentID != s.id {
		t.Fatalf("active filter lost the open document: %+v", active.Hits)
	}

	source = "# Renamed\n\nA new excerpt.\n\n<!-- note: keep this -->\n"
	h.refreshOpenDocumentIndex(s, &source, false)
	if len(navEvents) != 2 {
		t.Fatalf("title, excerpt and note change emitted %d navigation events", len(navEvents)-1)
	}
	nav, err := h.NavSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []NavEntry{navEvents[1].Entries[0], nav.Entries[0]} {
		if entry.Title != "Renamed" || entry.Excerpt != "A new excerpt." || entry.Notes != 1 {
			t.Fatalf("navigation metadata did not refresh: %+v", entry)
		}
	}

	s.edited = false
	source = indexedEditSource
	h.refreshOpenDocumentIndex(s, &source, true)
	if len(navEvents) != 3 || navEvents[2].Entries[0].Edited {
		t.Fatalf("cleared unsaved state was not published: %+v", navEvents)
	}
	h.refreshOpenDocumentIndex(s, &source, true)
	if len(navEvents) != 4 || len(searchEvents) != 5 {
		t.Fatalf("forced refresh of unchanged content did not publish both events: navigation %d, search %d", len(navEvents), len(searchEvents))
	}
}

func TestEmptyFilterReportsIndexProgress(t *testing.T) {
	win := &mygo.Window{}
	w := &workspace{root: t.TempDir(), win: win}
	h := &Service{byWindow: map[*mygo.Window]*workspace{win: w}}
	idx := newWorkspaceIndex(w.root, w)
	w.index = idx
	idx.status = IndexIndexing
	idx.files = map[string]*indexedFile{
		"ready.md":   {indexed: true},
		"pending.md": {},
		"missing.md": {missing: true},
	}
	result, err := h.SetFilter(desktop.WithWindow(t.Context(), win), "  ")
	if err != nil || result.Root != w.root || result.Status != IndexIndexing || !result.Incomplete ||
		result.Indexed != 1 || result.Total != 2 || result.Query != "" || result.Hits == nil || len(result.Hits) != 0 {
		t.Fatalf("empty filter status = %+v, err = %v", result, err)
	}
}

func BenchmarkIndexedDocumentEdit2000Files(b *testing.B) {
	h, ctx, s := editedIndexFixture(b, 2000)
	s.edited = true
	initial := indexedEditSource
	h.refreshOpenDocumentIndex(s, &initial, true)
	sources := [2]string{indexedEditSource + "Changed body A.\n", indexedEditSource + "Changed body B.\n"}
	for _, filter := range []struct {
		name  string
		query string
	}{
		{name: "NoFilter"},
		{name: "ActiveFilter", query: "draft"},
	} {
		b.Run(filter.name, func(b *testing.B) {
			if _, err := h.SetFilter(ctx, filter.query); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				h.refreshOpenDocumentIndex(s, &sources[i%len(sources)], false)
				i++
			}
		})
	}
	b.Run("EmptySearchResult", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := h.SetFilter(ctx, ""); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestLateReindexCannotRestoreClearedDocument(t *testing.T) {
	h, ctx, s := editedIndexFixture(t, 1)
	s.doc = &mygo.Document[string]{}
	stale := "# Field notes\n\nA new paragraph.\n\n## Chapter\n"
	h.reindexOpenDocument(s)
	h.refreshOpenDocumentIndex(s, &stale, true)

	nav, err := h.NavSnapshot(ctx)
	if err != nil || len(nav.Entries) != 1 || nav.Entries[0].Title != "" || nav.Entries[0].Excerpt != "" {
		t.Errorf("navigation after clearing document = %+v, %v", nav, err)
	}
}

func TestReindexSerializesTextCheckWithWrite(t *testing.T) {
	h, ctx, s := editedIndexFixture(t, 1)
	idx := h.indexOf(s.ws)
	stale := "# Field notes\n\nA new paragraph.\n"
	current := stale
	read, resume, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	s.textFn = func() string {
		snapshot := current
		close(read)
		<-resume
		return snapshot
	}
	go func() {
		defer close(done)
		h.refreshOpenDocumentIndex(s, &stale, true)
	}()
	select {
	case <-done:
		t.Fatal("reindex wrote without checking current text")
	case <-read:
	}
	current = "# Renamed\n"
	locked := idx.mu.TryLock()
	if !locked {
		close(resume)
		idx.mu.Lock()
	}
	rel := "note-0000.md"
	applyIndexedFileUpdate(idx.files[rel], indexMarkdown(rel, current))
	idx.mu.Unlock()
	if locked {
		close(resume)
	}
	<-done
	nav, err := h.NavSnapshot(ctx)
	if err != nil || len(nav.Entries) != 1 || nav.Entries[0].Title != "Renamed" {
		t.Fatalf("navigation after competing write = %+v, %v", nav, err)
	}
}

func TestReindexDoesNotRecreateMovedPath(t *testing.T) {
	h, _, s := editedIndexFixture(t, 1)
	idx := h.indexOf(s.ws)
	old := s.currentPath()
	s.pathFn = func() string {
		s.pathFn = func() string { return filepath.Join(idx.root, "moved.md") }
		delete(idx.files, "note-0000.md")
		return old
	}
	text := indexedEditSource
	h.refreshOpenDocumentIndex(s, &text, true)
	if idx.files["note-0000.md"] != nil {
		t.Fatal("reindex recreated old path")
	}
}

func TestPendingIndexDropsStaleResults(t *testing.T) {
	for _, source := range []string{"scan", "watch", "removed", "restarted"} {
		t.Run(source, func(t *testing.T) {
			h, ctx, s := editedIndexFixture(t, 1)
			idx := h.indexOf(s.ws)
			rel := "note-0000.md"
			s.doc = &mygo.Document[string]{}
			path := s.pathFn
			s.pathFn = func() string {
				s.pathFn = path
				idx.mu.Lock()
				switch source {
				case "removed":
					idx.files[rel].missing = true
				case "restarted":
					idx.gen++
				default:
					applyIndexedFileUpdate(idx.files[rel], indexMarkdown(rel, "# Renamed\n"))
				}
				idx.mu.Unlock()
				return path()
			}
			if source == "scan" {
				idx.files[rel].indexed = false
				h.indexPending(ctx, s.ws, idx, idx.gen)
			} else {
				h.applyWatch(s.ws, idx, idx.gen, []mygo.FileEvent{{Op: mygo.FileWrite, Path: rel}})
			}
			file := idx.files[rel]
			switch source {
			case "removed":
				if !file.missing {
					t.Fatal("watch restored removed file")
				}
			case "restarted":
				if file.indexed {
					t.Fatal("old watcher published into restarted scan")
				}
			default:
				if file.title != "Renamed" {
					t.Fatalf("title after pending write = %q", file.title)
				}
			}
		})
	}
}
