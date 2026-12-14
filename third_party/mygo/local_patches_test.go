package mygo

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

type testNativeWindow struct {
	platform.Window
	mu              sync.Mutex
	title           string
	representedFile string
	edited          bool
	visible         bool
	showCount       int
	focusCount      int
	closeCount      int
}

func (w *testNativeWindow) SetTitle(title string) {
	w.mu.Lock()
	w.title = title
	w.mu.Unlock()
}

func (w *testNativeWindow) SetRepresentedFile(path string) {
	w.mu.Lock()
	w.representedFile = path
	w.mu.Unlock()
}

func (w *testNativeWindow) SetDocumentEdited(edited bool) {
	w.mu.Lock()
	w.edited = edited
	w.mu.Unlock()
}

func (w *testNativeWindow) Show() {
	w.mu.Lock()
	w.visible = true
	w.showCount++
	w.mu.Unlock()
}

func (w *testNativeWindow) Focus() {
	w.mu.Lock()
	w.focusCount++
	w.mu.Unlock()
}

func (w *testNativeWindow) IsVisible() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.visible
}

func (w *testNativeWindow) Close() {
	w.mu.Lock()
	w.closeCount++
	w.mu.Unlock()
}

func (w *testNativeWindow) snapshot() (title, representedFile string, edited bool, showCount, focusCount, closeCount int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.title, w.representedFile, w.edited, w.showCount, w.focusCount, w.closeCount
}

func newTestGroupWindow(t *testing.T) (*Window, *testNativeWindow) {
	t.Helper()
	nw := &testNativeWindow{visible: true}
	w := &Window{native: nw, pageCancel: func() {}}
	offAllClosed := App.OnWindowAllClosed(func() {})
	windows.Lock()
	windows.list = append(windows.list, w)
	windows.Unlock()
	t.Cleanup(func() {
		offAllClosed()
		windows.Lock()
		if i := slices.Index(windows.list, w); i >= 0 {
			windows.list = slices.Delete(windows.list, i, i+1)
		}
		if windows.focused == w {
			windows.focused = nil
		}
		windows.Unlock()
	})
	return w, nw
}

func newTestDocsController(t *testing.T, opts DocumentsOptions[string]) *Documents[string] {
	t.Helper()
	if len(opts.Types) == 0 {
		opts.Types = []DocumentType{{Name: "Markdown", Extensions: []string{"md"}}}
	}
	if opts.Read == nil {
		opts.Read = func(r io.Reader) (string, error) {
			b, err := io.ReadAll(r)
			return string(b), err
		}
	}
	if opts.Write == nil {
		opts.Write = func(w io.Writer, s string) error {
			_, err := io.WriteString(w, s)
			return err
		}
	}
	if opts.Window == nil {
		shared, _ := newTestGroupWindow(t)
		opts.Window = func(*Document[string]) *Window { return shared }
	}
	ds := &Documents[string]{opts: opts}
	k := &docKind{
		docKindConfig: docKindConfig{
			types:      opts.Types,
			autosave:   AutosaveOff,
			noUntitled: opts.NoUntitled,
			create: func(content any, name string) (*docBase, error) {
				v, _ := content.(string)
				return &ds.newDocument(v, name).docBase, nil
			},
			read: func(r io.Reader) (any, error) { return opts.Read(r) },
			empty: func() any {
				if opts.New != nil {
					return opts.New()
				}
				return ""
			},
			command: func(role MenuRole, b *docBase, win *Window, keyboard bool) bool {
				if opts.Command == nil || b == nil {
					return false
				}
				return opts.Command(role, b.ops.(*Document[string]), win, keyboard)
			},
			focused: func(b *docBase) {
				if opts.DocumentFocused != nil && b != nil {
					opts.DocumentFocused(b.ops.(*Document[string]))
				}
			},
			opened: func(b *docBase) {
				if opts.DocumentOpened != nil {
					opts.DocumentOpened(b.ops.(*Document[string]))
				}
			},
			beforeClose: opts.BeforeWindowClose,
			pathChange: func(b *docBase) error {
				if opts.PathChange == nil {
					return nil
				}
				return opts.PathChange(b.ops.(*Document[string]))
			},
			reservePath: func(b *docBase, target string) (func(), error) {
				if opts.ReservePath == nil {
					return nil, nil
				}
				return opts.ReservePath(b.ops.(*Document[string]), target)
			},
			afterStart: opts.AfterStart,
		},
	}
	k.recovery = &recoveryStore{
		k:       k,
		dir:     t.TempDir(),
		entries: map[string]recoveryEntry{},
	}
	ds.kind = k
	docRegistry.Lock()
	prevRole, prevOpen := docRegistry.role, docRegistry.open
	docRegistry.kinds = append(docRegistry.kinds, k)
	docRegistry.role, docRegistry.open = documentRole, openDocumentPath
	docRegistry.Unlock()
	t.Cleanup(func() {
		docRegistry.Lock()
		docRegistry.role, docRegistry.open = prevRole, prevOpen
		docRegistry.Unlock()
	})
	return ds
}

func TestDocumentGroupSharedWindowAttachSetActiveClearActiveDetach(t *testing.T) {
	_ = useTestDocBackend(t)
	w1, nw1 := newTestGroupWindow(t)
	w2, _ := newTestGroupWindow(t)
	ds := newTestDocsController(t, DocumentsOptions[string]{
		Window: func(*Document[string]) *Window { return w1 },
	})
	dir := t.TempDir()
	pathA := filepath.Join(dir, "alpha.md")
	pathB := filepath.Join(dir, "beta.md")
	if err := os.WriteFile(pathA, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}

	docA, err := ds.Open(pathA)
	if err != nil {
		t.Fatal(err)
	}
	docB, err := ds.Open(pathB)
	if err != nil {
		t.Fatal(err)
	}
	if docA.ID() == "" || docB.ID() == "" || docA.ID() == docB.ID() {
		t.Fatalf("document IDs = %q, %q; want distinct non-empty IDs", docA.ID(), docB.ID())
	}
	stableID := docA.ID()

	all := ds.ForWindowAll(w1)
	if len(all) != 2 || all[0] != docA || all[1] != docB {
		t.Fatalf("ForWindowAll(w1) = %v, want [docA docB]", all)
	}
	if documentFor(w1) != &docB.docBase {
		t.Fatalf("active document = %v, want docB", documentFor(w1))
	}

	docA.Set("a-edited")
	ds.SetActive(docA)
	if documentFor(w1) != &docA.docBase {
		t.Fatalf("SetActive(docA) active = %v, want docA", documentFor(w1))
	}
	if w1.RepresentedFile() != pathA || !w1.IsDocumentEdited() {
		t.Fatalf("chrome after SetActive(docA): file=%q edited=%v", w1.RepresentedFile(), w1.IsDocumentEdited())
	}

	ds.ClearActive(w1, "Empty Workspace")
	active, cleared := documentSelection(w1)
	if active != nil || !cleared {
		t.Fatalf("documentSelection after ClearActive = (%v, %v), want (nil, true)", active, cleared)
	}
	if w1.Title() != "Empty Workspace" || w1.RepresentedFile() != "" || w1.IsDocumentEdited() {
		t.Fatalf("chrome after ClearActive: title=%q file=%q edited=%v", w1.Title(), w1.RepresentedFile(), w1.IsDocumentEdited())
	}
	if got := ds.ForWindowAll(w1); len(got) != 2 {
		t.Fatalf("ClearActive dropped open docs: %d", len(got))
	}

	ds.Attach(docA, w2)
	if docA.Window() != w2 || docA.ID() != stableID {
		t.Fatalf("after Attach(docA, w2): window=%v id=%q", docA.Window(), docA.ID())
	}
	if got := ds.ForWindowAll(w1); len(got) != 1 || got[0] != docB {
		t.Fatalf("w1 docs after moving docA = %v, want [docB]", got)
	}
	if got := ds.ForWindowAll(w2); len(got) != 1 || got[0] != docA {
		t.Fatalf("w2 docs after Attach = %v, want [docA]", got)
	}

	ds.Attach(docA, w1)
	ds.Detach(docA)
	if docA.Window() != nil || w1.IsDestroyed() {
		t.Fatalf("after Detach: docA.Window=%v w1.IsDestroyed=%v", docA.Window(), w1.IsDestroyed())
	}
	if documentFor(w1) != &docB.docBase {
		t.Fatalf("after Detach(docA), active = %v, want docB", documentFor(w1))
	}
	_, rep, _, _, _, closes := nw1.snapshot()
	if rep != pathB || closes != 0 {
		t.Fatalf("after Detach: represented=%q closes=%d, want %q and 0", rep, closes, pathB)
	}
}

func TestInactiveDocumentNotifyAndReloadDoNotClobberActiveWindow(t *testing.T) {
	_ = useTestDocBackend(t)
	w, nw := newTestGroupWindow(t)
	ds := newTestDocsController(t, DocumentsOptions[string]{
		Window: func(*Document[string]) *Window { return w },
	})
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.md")
	pathB := filepath.Join(dir, "b.md")
	if err := os.WriteFile(pathA, []byte("a1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, []byte("b1"), 0o644); err != nil {
		t.Fatal(err)
	}

	docA, err := ds.Open(pathA)
	if err != nil {
		t.Fatal(err)
	}
	docB, err := ds.Open(pathB)
	if err != nil {
		t.Fatal(err)
	}
	ds.SetActive(docB)
	onMain(func() {})

	reloadedA := make(chan struct{}, 1)
	docA.OnReload(func() {
		select {
		case reloadedA <- struct{}{}:
		default:
		}
	})

	docA.Set("a-unsaved")
	onMain(func() {})
	if w.RepresentedFile() != pathB || w.IsDocumentEdited() {
		t.Fatalf("inactive docA.Set clobbered active docB chrome: file=%q edited=%v", w.RepresentedFile(), w.IsDocumentEdited())
	}

	if err := os.WriteFile(pathA, []byte("a2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := docA.reload(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-reloadedA:
	case <-time.After(2 * time.Second):
		t.Fatal("inactive docA OnReload did not fire")
	}
	onMain(func() {})
	_, rep, edited, _, _, _ := nw.snapshot()
	if rep != pathB || edited {
		t.Fatalf("inactive docA reload changed window chrome: file=%q edited=%v", rep, edited)
	}
}

func TestCloseDocumentKeepsSharedWindowAndFiresOnClosed(t *testing.T) {
	tb := useTestDocBackend(t)
	w, nw := newTestGroupWindow(t)
	ds := newTestDocsController(t, DocumentsOptions[string]{
		Window: func(*Document[string]) *Window { return w },
	})

	docA := ds.New()
	docB := ds.New()
	ds.SetActive(docA)

	docA.Set("dirty")
	tb.mu.Lock()
	tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
		return platform.MessageBoxResult{Response: opts.CancelID}, nil
	}
	tb.mu.Unlock()
	if err := docA.ConfirmClose(); !errors.Is(err, ErrCanceled) {
		t.Fatalf("ConfirmClose cancel = %v, want ErrCanceled", err)
	}

	tb.mu.Lock()
	tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
		idx := slices.Index(opts.Buttons, menuMessages().DontSave())
		return platform.MessageBoxResult{Response: idx}, nil
	}
	tb.mu.Unlock()
	if err := docA.ConfirmClose(); err != nil {
		t.Fatalf("ConfirmClose discard = %v", err)
	}
	if docA.Window() != w {
		t.Fatal("ConfirmClose must not close the document")
	}

	closedA := 0
	docA.OnClosed(func() { closedA++ })
	docA.Close()
	onMain(func() {})
	if closedA != 1 {
		t.Fatalf("OnClosed count = %d, want 1", closedA)
	}
	if w.IsDestroyed() {
		t.Fatal("Close() destroyed shared workspace window")
	}
	_, _, _, _, _, closeCount := nw.snapshot()
	if closeCount != 0 {
		t.Fatalf("native window Close called %d times, want 0", closeCount)
	}
	if remaining := ds.ForWindowAll(w); len(remaining) != 1 || remaining[0] != docB {
		t.Fatalf("remaining docs = %v, want [docB]", remaining)
	}
	if documentFor(w) != &docB.docBase {
		t.Fatalf("active doc after closing docA = %v, want docB", documentFor(w))
	}
}

func TestCloseDocumentsClosesSubsetAndBeforeWindowCloseIntercepts(t *testing.T) {
	tb := useTestDocBackend(t)
	w, nw := newTestGroupWindow(t)
	intercepted := 0
	ds := newTestDocsController(t, DocumentsOptions[string]{
		Window: func(*Document[string]) *Window { return w },
		BeforeWindowClose: func(win *Window, _ bool) bool {
			if win == w {
				intercepted++
				return true
			}
			return false
		},
	})

	docA := ds.New()
	docB := ds.New()
	docC := ds.New()
	docA.Set("dirty-a")
	docB.Set("dirty-b")

	w.Close()
	if intercepted != 1 || w.IsDestroyed() {
		t.Fatalf("BeforeWindowClose intercepted=%d destroyed=%v, want 1 and false", intercepted, w.IsDestroyed())
	}

	asks := 0
	tb.mu.Lock()
	tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
		asks++
		if asks == 1 {
			idx := slices.Index(opts.Buttons, menuMessages().DontSave())
			return platform.MessageBoxResult{Response: idx}, nil
		}
		return platform.MessageBoxResult{Response: opts.CancelID}, nil
	}
	tb.mu.Unlock()
	if err := ds.CloseDocuments([]*Document[string]{docA, docB}); !errors.Is(err, ErrCanceled) {
		t.Fatalf("canceled CloseDocuments = %v, want ErrCanceled", err)
	}
	if got := ds.ForWindowAll(w); len(got) != 3 {
		t.Fatalf("docs after canceled CloseDocuments = %d, want 3", len(got))
	}

	tb.mu.Lock()
	tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
		idx := slices.Index(opts.Buttons, menuMessages().DontSave())
		return platform.MessageBoxResult{Response: idx}, nil
	}
	tb.mu.Unlock()
	if err := ds.CloseDocuments([]*Document[string]{docA, docB}); err != nil {
		t.Fatalf("CloseDocuments = %v", err)
	}
	if w.IsDestroyed() {
		t.Fatal("CloseDocuments destroyed shared window")
	}
	if got := ds.ForWindowAll(w); len(got) != 1 || got[0] != docC {
		t.Fatalf("remaining after CloseDocuments = %v, want [docC]", got)
	}

	if err := ds.CloseDocumentGroup(w); err != nil {
		t.Fatalf("CloseDocumentGroup = %v", err)
	}
	if !w.IsDestroyed() {
		t.Fatal("CloseDocumentGroup did not destroy window")
	}
	_, _, _, _, _, closeCount := nw.snapshot()
	if closeCount != 1 {
		t.Fatalf("native Close count = %d, want 1", closeCount)
	}
}

func TestDocumentOpenedAndDocumentFocusedCallbacks(t *testing.T) {
	_ = useTestDocBackend(t)
	w, nw := newTestGroupWindow(t)
	var openedIDs, focusedIDs []string
	ds := newTestDocsController(t, DocumentsOptions[string]{
		Window: func(*Document[string]) *Window { return w },
		DocumentOpened: func(d *Document[string]) {
			openedIDs = append(openedIDs, d.ID())
		},
		DocumentFocused: func(d *Document[string]) {
			focusedIDs = append(focusedIDs, d.ID())
		},
	})

	untitled := ds.New()
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	if err := os.WriteFile(path, []byte("# hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileDoc, err := ds.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ds.SetActive(untitled)

	reopened, err := ds.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened != fileDoc {
		t.Fatal("reopening existing path returned a different document")
	}
	if documentFor(w) != &fileDoc.docBase {
		t.Fatal("reopening existing path did not reactivate its tab")
	}
	wantOpened := []string{untitled.ID(), fileDoc.ID(), fileDoc.ID()}
	if !slices.Equal(openedIDs, wantOpened) {
		t.Fatalf("DocumentOpened IDs = %v, want %v", openedIDs, wantOpened)
	}
	wantFocused := []string{fileDoc.ID()}
	if !slices.Equal(focusedIDs, wantFocused) {
		t.Fatalf("DocumentFocused IDs = %v, want %v", focusedIDs, wantFocused)
	}
	_, _, _, showCount, focusCount, _ := nw.snapshot()
	if showCount == 0 || focusCount == 0 {
		t.Fatalf("reopening existing document did not show/focus window: show=%d focus=%d", showCount, focusCount)
	}
}

func TestAfterStartRunsAfterLaunchFilesAndBeforeUntitled(t *testing.T) {
	_ = useTestDocBackend(t)
	w, _ := newTestGroupWindow(t)
	dir := t.TempDir()
	launchFile := filepath.Join(dir, "launch.md")
	if err := os.WriteFile(launchFile, []byte("launched"), 0o644); err != nil {
		t.Fatal(err)
	}

	var events []string
	done := make(chan struct{})
	ds := newTestDocsController(t, DocumentsOptions[string]{
		Window: func(*Document[string]) *Window { return w },
		DocumentOpened: func(d *Document[string]) {
			if d.Path() == launchFile {
				events = append(events, "opened-launch")
			} else {
				events = append(events, "opened-untitled")
			}
		},
		AfterStart: func() {
			events = append(events, "after-start")
			close(done)
		},
	})

	docRegistry.Lock()
	prevLaunched, prevPending := docRegistry.launched, docRegistry.pending
	docRegistry.launched = false
	docRegistry.pending = []string{launchFile}
	docRegistry.Unlock()
	t.Cleanup(func() {
		docRegistry.Lock()
		docRegistry.launched, docRegistry.pending = prevLaunched, prevPending
		docRegistry.Unlock()
	})

	startDocuments()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("AfterStart did not run")
	}
	onMain(func() {})

	want := []string{"opened-launch", "after-start"}
	if !slices.Equal(events, want) {
		t.Fatalf("startup order = %v, want %v", events, want)
	}
	if len(ds.ForWindowAll(w)) != 1 {
		t.Fatalf("documents opened = %d, want 1", len(ds.ForWindowAll(w)))
	}
}

func TestRenameExplicitNameClaimsBeforeExistsCheckAndReleases(t *testing.T) {
	_ = useTestDocBackend(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "src.md")
	existing := filepath.Join(dir, "existing.md")
	if err := os.WriteFile(existing, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}

	refused := errors.New("reserved elsewhere")
	dRefused, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
		ReservePath: func(_ *Document[string], target string) (func(), error) {
			if target != existing {
				t.Errorf("ReservePath target = %q, want %q", target, existing)
			}
			return nil, refused
		},
	}, src, "mine")
	if err := dRefused.Rename("existing.md"); !errors.Is(err, refused) {
		t.Fatalf("Rename with refused ReservePath = %v, want %v", err, refused)
	}

	claims, releases, active := 0, 0, 0
	dExists, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
		ReservePath: func(_ *Document[string], _ string) (func(), error) {
			claims++
			active++
			return func() {
				releases++
				active--
			}, nil
		},
	}, src, "mine")
	if err := dExists.Rename("existing.md"); err == nil {
		t.Fatal("Rename onto existing file unexpectedly succeeded")
	}
	if claims != 1 || releases != 1 || active != 0 {
		t.Fatalf("claims=%d releases=%d active=%d, want 1/1/0", claims, releases, active)
	}
}

func TestDocumentMenuRoutingSnapshotAndPathChangeDisabling(t *testing.T) {
	_ = useTestDocBackend(t)
	w, _ := newTestGroupWindow(t)
	emptyWin, emptyNative := newTestGroupWindow(t)

	var lockPathChange bool
	var handled []struct {
		role     MenuRole
		id       string
		keyboard bool
	}
	ds := newTestDocsController(t, DocumentsOptions[string]{
		Window: func(*Document[string]) *Window { return w },
		Command: func(role MenuRole, doc *Document[string], _ *Window, keyboard bool) bool {
			handled = append(handled, struct {
				role     MenuRole
				id       string
				keyboard bool
			}{role: role, id: doc.ID(), keyboard: keyboard})
			return true
		},
		PathChange: func(*Document[string]) error {
			if lockPathChange {
				return errors.New("generating")
			}
			return nil
		},
	})

	closeItem := &MenuItem{Role: RoleClose}
	if snap := closeItem.snapshotLocked(); snap.Role != "" {
		t.Fatalf("RoleClose snapshot platform Role = %q with documents registered, want empty", snap.Role)
	}

	docA := ds.New()
	docB := ds.New()
	ds.SetActive(docA)

	for i, role := range []MenuRole{RoleClose, RoleUndo, RoleRedo} {
		performRole(role, w, i%2 == 0)
	}
	if len(handled) != 3 {
		t.Fatalf("handled roles = %v, want 3", handled)
	}
	for i, want := range []MenuRole{RoleClose, RoleUndo, RoleRedo} {
		if handled[i].role != want || handled[i].id != docA.ID() || handled[i].keyboard != (i%2 == 0) {
			t.Fatalf("handled[%d] = %+v, want role=%q docA=%q keyboard=%v (docB=%q)", i, handled[i], want, docA.ID(), i%2 == 0, docB.ID())
		}
	}

	if !(&windowHandler{w: w}).HandlesDocumentHistory() {
		t.Fatal("HandlesDocumentHistory() = false with active Command hook, want true")
	}
	if (&windowHandler{w: emptyWin}).HandlesDocumentHistory() {
		t.Fatal("HandlesDocumentHistory() = true for window with no document, want false")
	}

	documentRole(RoleClose, emptyWin, true)
	onMain(func() {})
	if _, _, _, _, _, closes := emptyNative.snapshot(); closes != 1 {
		t.Fatalf("RoleClose on window without document closed %d times, want 1", closes)
	}

	App.mu.Lock()
	prevReady, prevMenu := App.ready, App.menu
	App.ready = true
	App.mu.Unlock()
	t.Cleanup(func() {
		App.mu.Lock()
		App.ready, App.menu = prevReady, prevMenu
		App.mu.Unlock()
	})
	saveItem := &MenuItem{Role: RoleSave}
	saveAsItem := &MenuItem{Role: RoleSaveAs}
	renameItem := &MenuItem{Role: RoleRename}
	moveItem := &MenuItem{Role: RoleMoveTo}
	dupItem := &MenuItem{Role: RoleDuplicate}
	fileCloseItem := &MenuItem{Role: RoleClose}
	menu := NewMenu([]*MenuItem{{
		Label: "File",
		Submenu: []*MenuItem{
			saveItem, saveAsItem, renameItem, moveItem, dupItem, fileCloseItem,
		},
	}})
	App.SetMenu(menu)
	windows.Lock()
	windows.focused = w
	windows.Unlock()

	lockPathChange = true
	RefreshDocumentMenus()
	onMain(func() {})
	if !saveItem.IsEnabled() || !dupItem.IsEnabled() || !fileCloseItem.IsEnabled() {
		t.Fatalf("Save/Duplicate/Close disabled while PathChange locked: save=%v dup=%v close=%v", saveItem.IsEnabled(), dupItem.IsEnabled(), fileCloseItem.IsEnabled())
	}
	if saveAsItem.IsEnabled() || renameItem.IsEnabled() || moveItem.IsEnabled() {
		t.Fatalf("SaveAs/Rename/MoveTo enabled while PathChange locked: saveAs=%v rename=%v move=%v", saveAsItem.IsEnabled(), renameItem.IsEnabled(), moveItem.IsEnabled())
	}

	lockPathChange = false
	RefreshDocumentMenus()
	onMain(func() {})
	if !saveAsItem.IsEnabled() || !renameItem.IsEnabled() || !moveItem.IsEnabled() {
		t.Fatalf("SaveAs/Rename/MoveTo stayed disabled after PathChange cleared")
	}
}

func TestMenuActivationKeyboardCallbacksAndDispatchMenuActivation(t *testing.T) {
	_ = useTestDocBackend(t)
	w, _ := newTestGroupWindow(t)

	var seen []bool
	inner := &MenuItem{
		Label: "Inner",
		ClickWithKeyboard: func(_ *MenuItem, _ *Window, keyboard bool) {
			seen = append(seen, keyboard)
		},
	}
	outer := &MenuItem{
		Label: "Outer",
		ClickWithKeyboard: func(_ *MenuItem, _ *Window, keyboard bool) {
			seen = append(seen, keyboard)
			menuItemClicked(inner.uid, w, false)
			seen = append(seen, keyboard)
		},
	}
	_ = NewMenu([]*MenuItem{outer, inner})

	platform.DispatchMenuActivation(&windowHandler{w: w}, outer.uid, true)
	if !slices.Equal(seen, []bool{true, false, true}) {
		t.Fatalf("nested ClickWithKeyboard sequence = %v, want [true false true]", seen)
	}

	seen = nil
	platform.DispatchMenuActivation(appHandler{}, inner.uid, true)
	platform.DispatchMenuActivation(appHandler{}, inner.uid, false)
	if !slices.Equal(seen, []bool{true, false}) {
		t.Fatalf("appHandler DispatchMenuActivation sequence = %v, want [true false]", seen)
	}

	var closeKeyboards []bool
	w2, _ := newTestGroupWindow(t)
	ds2 := newTestDocsController(t, DocumentsOptions[string]{
		Window: func(*Document[string]) *Window { return w2 },
		BeforeWindowClose: func(win *Window, keyboard bool) bool {
			if win == w2 {
				closeKeyboards = append(closeKeyboards, keyboard)
				return true
			}
			return false
		},
	})
	doc := ds2.New()
	ds2.Detach(doc)
	closeMenu := NewMenu([]*MenuItem{{Role: RoleClose}})
	for _, kb := range []bool{true, false} {
		platform.DispatchMenuActivation(&windowHandler{w: w2}, closeMenu.Items()[0].uid, kb)
		onMain(func() {})
	}
	if !slices.Equal(closeKeyboards, []bool{true, false}) {
		t.Fatalf("BeforeWindowClose Keyboard = %v, want [true false]", closeKeyboards)
	}

	var willQuitKeyboard []bool
	offWill := App.OnWillQuit(func(e *QuitEvent) {
		willQuitKeyboard = append(willQuitKeyboard, e.Keyboard)
		e.PreventDefault()
	})
	defer offWill()
	quitMenu := NewMenu([]*MenuItem{{Role: RoleQuit}})
	for _, kb := range []bool{true, false} {
		platform.DispatchMenuActivation(appHandler{}, quitMenu.Items()[0].uid, kb)
		onMain(func() {})
	}
	if !slices.Equal(willQuitKeyboard, []bool{true, false}) {
		t.Fatalf("OnWillQuit Keyboard = %v, want [true false]", willQuitKeyboard)
	}
}

func TestWindowCanEditContentAndEditContentDispatchSurfaceCommands(t *testing.T) {
	var events []platform.SurfaceEvent
	w := &Window{
		conn: &surface.Conn{
			Event: func(ev platform.SurfaceEvent) bool {
				events = append(events, ev)
				return ev.Kind == platform.SurfaceCommandEnabled && ev.Text == "undo"
			},
		},
	}

	if !w.CanEditContent("undo") {
		t.Fatal("CanEditContent(\"undo\") = false, want true")
	}
	if w.CanEditContent("paste") {
		t.Fatal("CanEditContent(\"paste\") = true, want false")
	}
	w.EditContent("undo")

	if len(events) != 3 {
		t.Fatalf("surface events = %d, want 3", len(events))
	}
	if events[0].Kind != platform.SurfaceCommandEnabled || events[0].Text != "undo" {
		t.Fatalf("events[0] = %+v", events[0])
	}
	if events[1].Kind != platform.SurfaceCommandEnabled || events[1].Text != "paste" {
		t.Fatalf("events[1] = %+v", events[1])
	}
	if events[2].Kind != platform.SurfaceCommand || events[2].Text != "undo" {
		t.Fatalf("events[2] = %+v", events[2])
	}
}

func TestDocumentsQuitCanceledRespectsClosingStatesAndLockOrder(t *testing.T) {
	tb := useTestDocBackend(t)
	w, _ := newTestGroupWindow(t)
	ds := newTestDocsController(t, DocumentsOptions[string]{
		Window: func(*Document[string]) *Window { return w },
	})

	// 1. Single-document close in flight: documentsQuitCanceled must not clear
	// discarded while closeDocument holds b.closing=true, nor race on b.closing.
	docClosing := ds.New()
	docClosing.Set("dirty-closing")
	dialogEntered := make(chan struct{}, 1)
	dialogRelease := make(chan struct{})
	tb.mu.Lock()
	tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
		dialogEntered <- struct{}{}
		<-dialogRelease
		return platform.MessageBoxResult{Response: opts.CancelID}, nil
	}
	tb.mu.Unlock()

	closeDone := make(chan error, 1)
	go func() {
		closeDone <- docClosing.CloseDocument()
	}()
	<-dialogEntered

	docClosing.mu.Lock()
	if !docClosing.closing {
		docClosing.mu.Unlock()
		t.Fatal("docClosing.closing = false while CloseDocument awaits confirmation")
	}
	docClosing.discarded = true
	docClosing.mu.Unlock()

	documentsQuitCanceled()

	docClosing.mu.Lock()
	keptDiscarded := docClosing.discarded
	docClosing.mu.Unlock()
	if !keptDiscarded {
		t.Fatal("documentsQuitCanceled cleared discarded while single document was closing")
	}
	close(dialogRelease)
	if err := <-closeDone; !errors.Is(err, ErrCanceled) {
		t.Fatalf("CloseDocument after cancel = %v, want ErrCanceled", err)
	}
	docClosing.mu.Lock()
	stillClosing := docClosing.closing
	docClosing.mu.Unlock()
	if stillClosing {
		t.Fatal("docClosing.closing remained true after CloseDocument returned")
	}

	// 2. Idle discarded document: documentsQuitCanceled clears discarded so a
	// later close asks to save again.
	documentsQuitCanceled()
	docClosing.mu.Lock()
	clearedAfterIdle := !docClosing.discarded
	docClosing.mu.Unlock()
	if !clearedAfterIdle {
		t.Fatal("documentsQuitCanceled did not clear discarded for an idle document")
	}

	// 3. Group close in flight: documentsQuitCanceled reads group closing before
	// locking b.mu, so concurrent b.mu/docRegistry access never deadlocks and
	// discarded stays intact while the group is closing.
	docGroup := ds.New()
	docGroup.Set("dirty-group")
	groupEntered := make(chan struct{}, 1)
	groupRelease := make(chan struct{})
	tb.mu.Lock()
	tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
		groupEntered <- struct{}{}
		<-groupRelease
		return platform.MessageBoxResult{Response: opts.CancelID}, nil
	}
	tb.mu.Unlock()

	groupDone := make(chan error, 1)
	go func() {
		groupDone <- ds.CloseDocumentGroup(w)
	}()
	<-groupEntered

	docGroup.mu.Lock()
	docGroup.discarded = true
	docGroup.mu.Unlock()

	stressDone := make(chan struct{})
	go func() {
		defer close(stressDone)
		for range 64 {
			docGroup.mu.Lock()
			_ = docGroup.discarded
			docGroup.mu.Unlock()
			documentsQuitCanceled()
		}
	}()
	for range 64 {
		documentsQuitCanceled()
	}
	<-stressDone

	docGroup.mu.Lock()
	groupDiscarded := docGroup.discarded
	docGroup.mu.Unlock()
	if !groupDiscarded {
		t.Fatal("documentsQuitCanceled cleared discarded while document group was closing")
	}
	close(groupRelease)
	if err := <-groupDone; !errors.Is(err, ErrCanceled) {
		t.Fatalf("CloseDocumentGroup after cancel = %v, want ErrCanceled", err)
	}

	// 4. Closed document: documentsQuitCanceled leaves discarded untouched.
	docClosed := ds.New()
	docClosed.mu.Lock()
	docClosed.closed = true
	docClosed.discarded = true
	docClosed.mu.Unlock()
	documentsQuitCanceled()
	docClosed.mu.Lock()
	closedDiscarded := docClosed.discarded
	docClosed.mu.Unlock()
	if !closedDiscarded {
		t.Fatal("documentsQuitCanceled cleared discarded on an already closed document")
	}
}
