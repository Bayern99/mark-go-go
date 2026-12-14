package mygo

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/appbackend"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/unsupported"
)

func recoveredDocument(t *testing.T, id string) (*docBase, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, id)
	if err := os.WriteFile(path, []byte("unsaved document"), 0o600); err != nil {
		t.Fatal(err)
	}
	recovery := &recoveryStore{
		dir:     dir,
		entries: map[string]recoveryEntry{id: {ID: id}},
	}
	doc := &docBase{
		id:       id,
		kind:     &docKind{recovery: recovery},
		edited:   true,
		backedUp: 1,
	}
	return doc, path
}

func TestGroupCloseDiscardsOnlyAfterEveryDocumentConfirms(t *testing.T) {
	a, recoveryA := recoveredDocument(t, "a")
	b, _ := recoveredDocument(t, "b")
	aAsks := 0
	confirm := func(doc *docBase) (bool, error) {
		if doc == a {
			aAsks++
			return true, nil
		}
		return false, ErrCanceled
	}

	discarded, err := confirmCloseGroup([]*docBase{a, b}, confirm)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("first group close = %v, want cancellation", err)
	}
	if len(discarded) != 0 {
		t.Fatalf("discard decisions after cancellation = %v, want none", discarded)
	}
	if a.discarded || !a.edited || a.backedUp != 1 {
		t.Fatalf("A changed after the group canceled: discarded=%v edited=%v backedUp=%d", a.discarded, a.edited, a.backedUp)
	}
	if _, err := os.Stat(recoveryA); err != nil {
		t.Fatalf("A's recovery copy after cancellation: %v", err)
	}

	discarded, err = confirmCloseGroup([]*docBase{a, b}, func(doc *docBase) (bool, error) {
		if doc == a {
			aAsks++
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		t.Fatalf("second group close = %v", err)
	}
	if aAsks != 2 {
		t.Fatalf("A was confirmed %d times, want it asked again after cancellation", aAsks)
	}
	if len(discarded) != 1 || discarded[0] != a {
		t.Fatalf("second close discard decisions = %v, want A", discarded)
	}
	if a.discarded {
		t.Fatal("the group must leave decisions provisional until it commits the close")
	}
	if _, err := os.Stat(recoveryA); err != nil {
		t.Fatalf("A's recovery copy before committed close: %v", err)
	}
	a.discard()
	if _, err := os.Stat(recoveryA); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("A's recovery copy after committed discard: stat error = %v, want not-exist", err)
	}
}

func TestGroupCloseConfirmationDoesNotBlockPreparedQuit(t *testing.T) {
	g := &docGroup{closing: true}
	closeWindow := &CloseEvent{}
	g.windowClosing(closeWindow)
	if !closeWindow.DefaultPrevented() {
		t.Fatal("a duplicate window close must wait for its confirmation")
	}

	App.quitting = true
	t.Cleanup(func() { App.quitting = false })
	quitClose := &CloseEvent{}
	g.windowClosing(quitClose)
	if quitClose.DefaultPrevented() {
		t.Fatal("an already prepared application quit must be able to close the window")
	}
}

func TestClearedDocumentSelectionBlocksNativeCommands(t *testing.T) {
	empty, other := &Window{}, &Window{}
	var called []MenuRole
	kind := &docKind{command: func(role MenuRole, _ *docBase, _ *Window, _ bool) bool {
		called = append(called, role)
		return true
	}}
	hidden, active := &docBase{kind: kind}, &docBase{kind: kind}
	docRegistry.Lock()
	oldKinds, oldGroups := docRegistry.kinds, docRegistry.byWindow
	docRegistry.kinds = []*docKind{kind}
	docRegistry.byWindow = map[*Window]*docGroup{
		empty: {docs: []*docBase{hidden}, selectionCleared: true},
		other: {docs: []*docBase{active}, active: active},
	}
	docRegistry.Unlock()
	windows.Lock()
	oldFocus := windows.focused
	windows.focused = other
	windows.Unlock()
	t.Cleanup(func() {
		docRegistry.Lock()
		docRegistry.kinds, docRegistry.byWindow = oldKinds, oldGroups
		docRegistry.Unlock()
		windows.Lock()
		windows.focused = oldFocus
		windows.Unlock()
	})

	documentRole(RoleClose, empty, false)
	documentRole(RoleSave, empty, false)
	if len(called) != 0 {
		t.Fatalf("commands leaked from empty selection to the focused window: %v", called)
	}
	documentRole(RoleSave, other, true)
	if len(called) != 1 || called[0] != RoleSave {
		t.Fatalf("active document commands = %v, want Save", called)
	}
}

type testDocBackend struct {
	*unsupported.Backend
	mainID atomic.Uint64
	signal chan struct{}
	stop   chan struct{}
	done   chan struct{}

	mu           sync.Mutex
	onSaveDialog func(*platform.SaveDialogOptions) (string, error)
	onMessageBox func(*platform.MessageBoxOptions) (platform.MessageBoxResult, error)
	recent       []string
}

type testDocApp struct {
	unsupported.App
	b *testDocBackend
}

func (a testDocApp) AddRecentDocument(path string) error {
	a.b.mu.Lock()
	a.b.recent = append(a.b.recent, path)
	a.b.mu.Unlock()
	return nil
}

func (b *testDocBackend) App() platform.AppController {
	return testDocApp{b: b}
}

type testDocDialogs struct {
	b *testDocBackend
}

func testGoroutineID() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	b := bytes.TrimPrefix(buf[:n], []byte("goroutine "))
	if i := bytes.IndexByte(b, ' '); i >= 0 {
		b = b[:i]
	}
	id, _ := strconv.ParseUint(string(b), 10, 64)
	return id
}

func (b *testDocBackend) IsMainThread() bool {
	return testGoroutineID() == b.mainID.Load()
}

func (b *testDocBackend) Signal() {
	select {
	case b.signal <- struct{}{}:
	default:
	}
}

func (b *testDocBackend) Step() {
	loop.drain()
}

func (b *testDocBackend) Wake() {}

func (b *testDocBackend) ReplaceFile(target, replacement string) error {
	return os.Rename(replacement, target)
}

func (b *testDocBackend) Dialogs() platform.Dialogs {
	return testDocDialogs{b: b}
}

func (d testDocDialogs) ShowOpenDialog(_ platform.Window, _ *platform.OpenDialogOptions, cb func([]string, error)) {
	cb(nil, platform.ErrUnsupported)
}

func (d testDocDialogs) ShowSaveDialog(_ platform.Window, opts *platform.SaveDialogOptions, cb func(string, error)) {
	d.b.mu.Lock()
	fn := d.b.onSaveDialog
	d.b.mu.Unlock()
	if fn == nil {
		cb("", nil)
		return
	}
	cb(fn(opts))
}

func (d testDocDialogs) ShowMessageBox(_ platform.Window, opts *platform.MessageBoxOptions, cb func(platform.MessageBoxResult, error)) {
	d.b.mu.Lock()
	fn := d.b.onMessageBox
	d.b.mu.Unlock()
	if fn == nil {
		cb(platform.MessageBoxResult{Response: opts.CancelID}, nil)
		return
	}
	cb(fn(opts))
}

func useTestDocBackend(t *testing.T) *testDocBackend {
	t.Helper()
	_ = backend()
	tb := &testDocBackend{
		Backend: unsupported.New(),
		signal:  make(chan struct{}, 1),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	prevBackend := appbackend.Backend
	prevInit := App.initialized
	App.mu.Lock()
	prevUserData := App.paths[PathUserData]
	App.mu.Unlock()
	App.SetPath(PathUserData, t.TempDir())
	recentDocs.Lock()
	prevRecentLoaded, prevRecentPaths := recentDocs.loaded, slices.Clone(recentDocs.paths)
	recentDocs.loaded, recentDocs.paths = false, nil
	recentDocs.Unlock()
	docRegistry.Lock()
	prevKinds := docRegistry.kinds
	prevGroups := docRegistry.byWindow
	docRegistry.kinds = nil
	docRegistry.byWindow = map[*Window]*docGroup{}
	docRegistry.Unlock()

	appbackend.Backend = tb
	App.initialized = true

	ready := make(chan struct{})
	go func() {
		tb.mainID.Store(testGoroutineID())
		close(ready)
		defer close(tb.done)
		for {
			select {
			case <-tb.stop:
				loop.drain()
				return
			case <-tb.signal:
				loop.drain()
			}
		}
	}()
	<-ready

	t.Cleanup(func() {
		onMain(func() {
			for _, b := range allDocuments() {
				b.finishClose(false)
			}
		})
		docWork.Wait()
		onMain(func() {})
		close(tb.stop)
		<-tb.done
		docRegistry.Lock()
		docRegistry.kinds = prevKinds
		docRegistry.byWindow = prevGroups
		docRegistry.Unlock()
		recentDocs.Lock()
		recentDocs.loaded, recentDocs.paths = prevRecentLoaded, prevRecentPaths
		recentDocs.Unlock()
		App.SetPath(PathUserData, prevUserData)
		App.initialized = prevInit
		appbackend.Backend = prevBackend
	})
	return tb
}

func newTestMarkdownDoc(t *testing.T, opts DocumentsOptions[string], path, content string) (*Document[string], *docKind) {
	t.Helper()
	writeFn := opts.Write
	if writeFn == nil {
		writeFn = func(w io.Writer, s string) error {
			_, err := io.WriteString(w, s)
			return err
		}
	}
	ds := &Documents[string]{opts: DocumentsOptions[string]{
		Types:       []DocumentType{{Name: "Markdown", Extensions: []string{"md"}}},
		Write:       writeFn,
		Autosave:    AutosaveOff,
		PathChange:  opts.PathChange,
		ReservePath: opts.ReservePath,
	}}
	k := &docKind{
		docKindConfig: docKindConfig{
			types:    ds.opts.Types,
			autosave: AutosaveOff,
			pathChange: func(b *docBase) error {
				if ds.opts.PathChange == nil {
					return nil
				}
				return ds.opts.PathChange(b.ops.(*Document[string]))
			},
			reservePath: func(b *docBase, target string) (func(), error) {
				if ds.opts.ReservePath == nil {
					return nil, nil
				}
				return ds.opts.ReservePath(b.ops.(*Document[string]), target)
			},
		},
	}
	recDir := t.TempDir()
	k.recovery = &recoveryStore{
		k:       k,
		dir:     recDir,
		entries: map[string]recoveryEntry{},
	}
	ds.kind = k
	docRegistry.Lock()
	docRegistry.kinds = append(docRegistry.kinds, k)
	docRegistry.Unlock()

	d := ds.newDocument(content, "Untitled")
	d.id = randomText()
	if path != "" {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		stamp, _, err := statStamp(path)
		if err != nil {
			t.Fatal(err)
		}
		d.path = path
		d.stamp = stamp
	}
	k.mu.Lock()
	k.docs = append(k.docs, &d.docBase)
	k.mu.Unlock()
	t.Cleanup(func() {
		onMain(func() { d.finishClose(false) })
		docWork.Wait()
	})
	return d, k
}

func TestDocumentWriteHoldingIOExplicitClaimedAndSaveDuringSaveAs(t *testing.T) {
	t.Run("explicit claimed skips second claimPath when ReservePath is nil", func(t *testing.T) {
		tb := useTestDocBackend(t)
		dir := t.TempDir()
		target := filepath.Join(dir, "saved.md")
		pathChangeCalls := 0
		d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
			PathChange: func(*Document[string]) error {
				pathChangeCalls++
				return nil
			},
		}, "", "hello")
		d.Set("hello world")
		tb.mu.Lock()
		tb.onSaveDialog = func(*platform.SaveDialogOptions) (string, error) { return target, nil }
		tb.mu.Unlock()

		if err := d.Save(); err != nil {
			t.Fatalf("Save() = %v", err)
		}
		if pathChangeCalls != 1 {
			t.Fatalf("PathChange called %d times, want 1", pathChangeCalls)
		}
		got, err := os.ReadFile(target)
		if err != nil || string(got) != "hello world" {
			t.Fatalf("written file = %q (err %v), want %q", got, err, "hello world")
		}
		if d.Path() != target {
			t.Fatalf("Path() = %q, want %q", d.Path(), target)
		}
	})

	t.Run("claimPath refusal returns three values and does not touch disk", func(t *testing.T) {
		_ = useTestDocBackend(t)
		dir := t.TempDir()
		target := filepath.Join(dir, "blocked.md")
		refused := errors.New("busy")
		d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
			PathChange: func(*Document[string]) error { return refused },
		}, "", "mine")

		err := d.SaveAs(target)
		if !errors.Is(err, refused) {
			t.Fatalf("SaveAs() = %v, want %v", err, refused)
		}
		if _, statErr := os.Stat(target); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("blocked target stat = %v, want not-exist", statErr)
		}
		if d.Path() != "" {
			t.Fatalf("Path() = %q, want empty", d.Path())
		}
	})

	t.Run("main thread Save does not deadlock during SaveAs", func(t *testing.T) {
		tb := useTestDocBackend(t)
		dir := t.TempDir()
		src := filepath.Join(dir, "a.md")
		dst := filepath.Join(dir, "b.md")
		writing := make(chan struct{})
		release := make(chan struct{})
		var once sync.Once
		d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
			Write: func(w io.Writer, s string) error {
				once.Do(func() {
					close(writing)
					<-release
				})
				_, err := io.WriteString(w, s)
				return err
			},
		}, src, "one")
		d.Set("two")

		savedAs := make(chan error, 1)
		go func() { savedAs <- d.SaveAs(dst) }()
		<-writing

		saving := make(chan struct{})
		saved := make(chan error, 1)
		postMain(func() {
			close(saving)
			saved <- d.SaveAnyway()
		})
		<-saving
		close(release)

		select {
		case err := <-saved:
			if err != nil {
				t.Fatalf("main thread SaveAnyway() = %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("main thread SaveAnyway() deadlocked during SaveAs")
		}
		if err := <-savedAs; err != nil {
			t.Fatalf("SaveAs() = %v", err)
		}
		got, err := os.ReadFile(dst)
		if err != nil || string(got) != "two" {
			t.Fatalf("b.md = %q (err %v), want %q", got, err, "two")
		}
		tb.mu.Lock()
		recent := slices.Clone(tb.recent)
		tb.mu.Unlock()
		if !slices.Contains(recent, dst) {
			t.Fatalf("AddRecentDocument = %v, want %q", recent, dst)
		}
	})
}

func TestAskPathAndRenameClaimBeforeConfirmReplaceAndReleaseOnCancel(t *testing.T) {
	t.Run("SaveAs refused by ReservePath skips confirmReplace", func(t *testing.T) {
		tb := useTestDocBackend(t)
		dir := t.TempDir()
		existing := filepath.Join(dir, "notes.md")
		if err := os.WriteFile(existing, []byte("theirs"), 0o644); err != nil {
			t.Fatal(err)
		}
		refused := errors.New("already open")
		prompts := 0
		d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
			ReservePath: func(_ *Document[string], target string) (func(), error) {
				if target != existing {
					t.Errorf("ReservePath target = %q, want %q", target, existing)
				}
				return nil, refused
			},
		}, "", "mine")
		tb.mu.Lock()
		tb.onSaveDialog = func(*platform.SaveDialogOptions) (string, error) {
			return filepath.Join(dir, "notes"), nil
		}
		tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
			prompts++
			return platform.MessageBoxResult{Response: opts.CancelID}, nil
		}
		tb.mu.Unlock()

		if err := d.Save(); !errors.Is(err, refused) {
			t.Fatalf("Save() = %v, want %v", err, refused)
		}
		if prompts != 0 {
			t.Fatalf("confirmReplace shown %d times after ReservePath refusal, want 0", prompts)
		}
		got, _ := os.ReadFile(existing)
		if string(got) != "theirs" {
			t.Fatalf("existing file = %q, want theirs", got)
		}
	})

	t.Run("SaveAs confirmReplace cancel releases claim immediately", func(t *testing.T) {
		tb := useTestDocBackend(t)
		dir := t.TempDir()
		existing := filepath.Join(dir, "notes.md")
		if err := os.WriteFile(existing, []byte("theirs"), 0o644); err != nil {
			t.Fatal(err)
		}
		var activeClaims, claimCalls, releaseCalls int
		d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
			ReservePath: func(_ *Document[string], _ string) (func(), error) {
				claimCalls++
				activeClaims++
				return func() {
					releaseCalls++
					activeClaims--
				}, nil
			},
		}, "", "mine")
		tb.mu.Lock()
		tb.onSaveDialog = func(*platform.SaveDialogOptions) (string, error) {
			return filepath.Join(dir, "notes"), nil
		}
		tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
			if activeClaims != 1 {
				t.Errorf("activeClaims during confirmReplace = %d, want 1", activeClaims)
			}
			return platform.MessageBoxResult{Response: opts.CancelID}, nil
		}
		tb.mu.Unlock()

		if err := d.Save(); !errors.Is(err, ErrCanceled) {
			t.Fatalf("Save() = %v, want ErrCanceled", err)
		}
		if claimCalls != 1 || releaseCalls != 1 || activeClaims != 0 {
			t.Fatalf("claims=%d releases=%d active=%d, want 1/1/0", claimCalls, releaseCalls, activeClaims)
		}
	})

	t.Run("Rename empty claims once and releases on both cancel and replace", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			dialog  string
			replace bool
		}{
			{name: "added ext cancel", dialog: "target", replace: false},
			{name: "added ext replace", dialog: "target", replace: true},
			{name: "explicit ext replace", dialog: "target.md", replace: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tb := useTestDocBackend(t)
				dir := t.TempDir()
				src := filepath.Join(dir, "source.md")
				dst := filepath.Join(dir, "target.md")
				if err := os.WriteFile(dst, []byte("theirs"), 0o644); err != nil {
					t.Fatal(err)
				}
				var activeClaims, claimCalls, releaseCalls, prompts int
				d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
					ReservePath: func(_ *Document[string], target string) (func(), error) {
						if target != dst {
							t.Errorf("ReservePath target = %q, want %q", target, dst)
						}
						claimCalls++
						if activeClaims > 0 {
							return nil, errors.New("double claim")
						}
						activeClaims++
						return func() {
							releaseCalls++
							activeClaims--
						}, nil
					},
				}, src, "mine")
				tb.mu.Lock()
				tb.onSaveDialog = func(*platform.SaveDialogOptions) (string, error) {
					return filepath.Join(dir, tc.dialog), nil
				}
				tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
					prompts++
					if activeClaims != 1 {
						t.Errorf("activeClaims during confirmReplace = %d, want 1", activeClaims)
					}
					if tc.replace {
						return platform.MessageBoxResult{Response: 0}, nil
					}
					return platform.MessageBoxResult{Response: opts.CancelID}, nil
				}
				tb.mu.Unlock()

				err := d.Rename("")
				if !tc.replace {
					if !errors.Is(err, ErrCanceled) {
						t.Fatalf("Rename(\"\") = %v, want ErrCanceled", err)
					}
					if d.Path() != src {
						t.Fatalf("Path() = %q, want %q", d.Path(), src)
					}
					if got, _ := os.ReadFile(dst); string(got) != "theirs" {
						t.Fatalf("dst = %q, want theirs", got)
					}
				} else {
					if err != nil {
						t.Fatalf("Rename(\"\") = %v", err)
					}
					if d.Path() != dst {
						t.Fatalf("Path() = %q, want %q", d.Path(), dst)
					}
					if got, _ := os.ReadFile(dst); string(got) != "mine" {
						t.Fatalf("dst = %q, want mine", got)
					}
				}
				if claimCalls != 1 || releaseCalls != 1 || activeClaims != 0 {
					t.Fatalf("claims=%d releases=%d active=%d, want 1/1/0", claimCalls, releaseCalls, activeClaims)
				}
				wantPrompts := 0
				if filepath.Ext(tc.dialog) == "" {
					wantPrompts = 1
				}
				if prompts != wantPrompts {
					t.Fatalf("confirmReplace prompts = %d, want %d", prompts, wantPrompts)
				}
			})
		}
	})
}

func TestMoveToClaimsBeforeConfirmReplaceAndReleasesOnCancel(t *testing.T) {
	for _, untitled := range []bool{true, false} {
		mode := "saved"
		if untitled {
			mode = "untitled"
		}
		t.Run(mode+" refused skips confirmReplace", func(t *testing.T) {
			tb := useTestDocBackend(t)
			srcDir, dstDir := t.TempDir(), t.TempDir()
			src := ""
			dst := filepath.Join(dstDir, "Untitled.md")
			if !untitled {
				src = filepath.Join(srcDir, "doc.md")
				dst = filepath.Join(dstDir, "doc.md")
			}
			if err := os.WriteFile(dst, []byte("theirs"), 0o644); err != nil {
				t.Fatal(err)
			}
			refused := errors.New("already open")
			prompts := 0
			d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
				ReservePath: func(_ *Document[string], target string) (func(), error) {
					if target != dst {
						t.Errorf("ReservePath target = %q, want %q", target, dst)
					}
					return nil, refused
				},
			}, src, "mine")
			tb.mu.Lock()
			tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
				prompts++
				return platform.MessageBoxResult{Response: opts.CancelID}, nil
			}
			tb.mu.Unlock()

			if err := d.MoveTo(dstDir); !errors.Is(err, refused) {
				t.Fatalf("MoveTo() = %v, want %v", err, refused)
			}
			if prompts != 0 {
				t.Fatalf("confirmReplace prompts = %d, want 0", prompts)
			}
		})

		t.Run(mode+" cancel releases claim", func(t *testing.T) {
			tb := useTestDocBackend(t)
			srcDir, dstDir := t.TempDir(), t.TempDir()
			src := ""
			dst := filepath.Join(dstDir, "Untitled.md")
			if !untitled {
				src = filepath.Join(srcDir, "doc.md")
				dst = filepath.Join(dstDir, "doc.md")
			}
			if err := os.WriteFile(dst, []byte("theirs"), 0o644); err != nil {
				t.Fatal(err)
			}
			var activeClaims, claimCalls, releaseCalls int
			d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
				ReservePath: func(_ *Document[string], _ string) (func(), error) {
					claimCalls++
					activeClaims++
					return func() {
						releaseCalls++
						activeClaims--
					}, nil
				},
			}, src, "mine")
			tb.mu.Lock()
			tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
				if activeClaims != 1 {
					t.Errorf("activeClaims during confirmReplace = %d, want 1", activeClaims)
				}
				return platform.MessageBoxResult{Response: opts.CancelID}, nil
			}
			tb.mu.Unlock()

			if err := d.MoveTo(dstDir); !errors.Is(err, ErrCanceled) {
				t.Fatalf("MoveTo() = %v, want ErrCanceled", err)
			}
			if claimCalls != 1 || releaseCalls != 1 || activeClaims != 0 {
				t.Fatalf("claims=%d releases=%d active=%d, want 1/1/0", claimCalls, releaseCalls, activeClaims)
			}
			if got, _ := os.ReadFile(dst); string(got) != "theirs" {
				t.Fatalf("dst = %q, want theirs", got)
			}
		})

		t.Run(mode+" replace claims once even with nil ReservePath", func(t *testing.T) {
			tb := useTestDocBackend(t)
			srcDir, dstDir := t.TempDir(), t.TempDir()
			src := ""
			dst := filepath.Join(dstDir, "Untitled.md")
			if !untitled {
				src = filepath.Join(srcDir, "doc.md")
				dst = filepath.Join(dstDir, "doc.md")
			}
			if err := os.WriteFile(dst, []byte("theirs"), 0o644); err != nil {
				t.Fatal(err)
			}
			pathChangeCalls := 0
			d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{
				PathChange: func(*Document[string]) error {
					pathChangeCalls++
					return nil
				},
			}, src, "mine")
			tb.mu.Lock()
			tb.onMessageBox = func(*platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
				return platform.MessageBoxResult{Response: 0}, nil
			}
			tb.mu.Unlock()

			if err := d.MoveTo(dstDir); err != nil {
				t.Fatalf("MoveTo() = %v", err)
			}
			if pathChangeCalls != 1 {
				t.Fatalf("PathChange called %d times, want 1", pathChangeCalls)
			}
			if d.Path() != dst {
				t.Fatalf("Path() = %q, want %q", d.Path(), dst)
			}
			if got, _ := os.ReadFile(dst); string(got) != "mine" {
				t.Fatalf("dst = %q, want mine", got)
			}
		})
	}
}

func TestDocumentsQuitCanceledRespectsClosingAndGroupClosing(t *testing.T) {
	hasRecovery := func(d *Document[string]) bool {
		r := d.kind.recovery
		r.mu.Lock()
		defer r.mu.Unlock()
		_, ok := r.entries[d.id]
		return ok
	}

	t.Run("revives open discarded document when quit is canceled", func(t *testing.T) {
		_ = useTestDocBackend(t)
		d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{}, "", "")
		d.Set("unsaved")
		d.discard()
		if hasRecovery(d) {
			t.Fatal("discard must remove recovery copy")
		}
		onMain(documentsQuitCanceled)
		docWork.Wait()

		d.mu.Lock()
		discarded := d.discarded
		d.mu.Unlock()
		if discarded {
			t.Fatal("canceled quit must clear discarded on an open document")
		}
		if !hasRecovery(d) {
			t.Fatal("canceled quit must rewrite recovery copy for an open document")
		}
	})

	t.Run("group closing does not revive discarded document or invert locks", func(t *testing.T) {
		_ = useTestDocBackend(t)
		d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{}, "", "")
		d.Set("unsaved")
		w := &Window{}
		d.mu.Lock()
		d.window = w
		d.mu.Unlock()
		docRegistry.Lock()
		docRegistry.byWindow[w] = &docGroup{win: w, docs: []*docBase{&d.docBase}, active: &d.docBase, closing: true}
		docRegistry.Unlock()
		d.discard()

		// Exercise concurrent b.mu and docRegistry traffic alongside documentsQuitCanceled
		// to verify there is no lock-order inversion or self-deadlock.
		stop := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = d.Window()
					_ = groupOf(w)
				}
			}
		}()
		for range 50 {
			onMain(documentsQuitCanceled)
		}
		close(stop)
		wg.Wait()
		docWork.Wait()

		d.mu.Lock()
		discarded := d.discarded
		d.mu.Unlock()
		if !discarded {
			t.Fatal("documentsQuitCanceled cleared discarded while group was closing")
		}
		if hasRecovery(d) {
			t.Fatal("documentsQuitCanceled wrote recovery copy while group was closing")
		}
	})

	t.Run("single document closeDocument keeps closing set across OnQuitCanceled", func(t *testing.T) {
		tb := useTestDocBackend(t)
		d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{}, "", "")
		d.Set("unsaved")
		if !d.backup() {
			t.Fatal("initial backup failed")
		}
		dialogReached := make(chan struct{})
		allowReply := make(chan struct{})
		tb.mu.Lock()
		tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
			close(dialogReached)
			<-allowReply
			discardIdx := slices.Index(opts.Buttons, menuMessages().DontSave())
			if discardIdx < 0 {
				t.Errorf("DontSave button missing from %v", opts.Buttons)
				return platform.MessageBoxResult{Response: opts.CancelID}, nil
			}
			return platform.MessageBoxResult{Response: discardIdx}, nil
		}
		tb.mu.Unlock()

		// Hold the main loop after dialog returns so we can run documentsQuitCanceled
		// in the exact window between b.discard() and b.finishClose(false).
		holdMain := make(chan struct{})
		mainHeld := make(chan struct{})
		closedErr := make(chan error, 1)
		go func() {
			closedErr <- d.CloseDocument()
		}()
		<-dialogReached
		d.mu.Lock()
		closingDuringConfirm := d.closing
		d.mu.Unlock()
		if !closingDuringConfirm {
			t.Fatal("b.closing must be true while closeDocument is confirming")
		}
		postMain(func() {
			close(mainHeld)
			<-holdMain
			documentsQuitCanceled()
		})
		close(allowReply)
		<-mainHeld
		// Wait until b.discard() has run on the closing goroutine before releasing main.
		deadline := time.Now().Add(3 * time.Second)
		for {
			d.mu.Lock()
			disc := d.discarded
			d.mu.Unlock()
			if disc {
				break
			}
			if time.Now().After(deadline) {
				close(holdMain)
				t.Fatal("timed out waiting for closeDocument to discard")
			}
			time.Sleep(time.Millisecond)
		}
		close(holdMain)
		if err := <-closedErr; err != nil {
			t.Fatalf("CloseDocument() = %v", err)
		}
		docWork.Wait()

		d.mu.Lock()
		closed, closing, discarded := d.closed, d.closing, d.discarded
		d.mu.Unlock()
		if !closed || closing || !discarded {
			t.Fatalf("post-close state: closed=%v closing=%v discarded=%v, want true/false/true", closed, closing, discarded)
		}
		if hasRecovery(d) {
			t.Fatal("orphan recovery copy revived after CloseDocument discard + OnQuitCanceled")
		}
	})

	t.Run("canceled closeDocument clears closing so later canceled quit revives", func(t *testing.T) {
		tb := useTestDocBackend(t)
		d, _ := newTestMarkdownDoc(t, DocumentsOptions[string]{}, "", "")
		d.Set("unsaved")
		tb.mu.Lock()
		tb.onMessageBox = func(opts *platform.MessageBoxOptions) (platform.MessageBoxResult, error) {
			return platform.MessageBoxResult{Response: opts.CancelID}, nil
		}
		tb.mu.Unlock()

		if err := d.CloseDocument(); !errors.Is(err, ErrCanceled) {
			t.Fatalf("CloseDocument() = %v, want ErrCanceled", err)
		}
		d.mu.Lock()
		closing := d.closing
		d.mu.Unlock()
		if closing {
			t.Fatal("b.closing must be cleared when confirmClose cancels")
		}
		d.discard()
		onMain(documentsQuitCanceled)
		docWork.Wait()

		d.mu.Lock()
		discarded := d.discarded
		d.mu.Unlock()
		if discarded || !hasRecovery(d) {
			t.Fatalf("after canceled close, canceled quit did not revive: discarded=%v hasRecovery=%v", discarded, hasRecovery(d))
		}
	})
}
