package nativeui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Bayern99/mark-go-go/internal/nativeeditor"
	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

const (
	openingThumbWidth = 64
	openingFullWidth  = 256
)

type gatedPlates struct {
	files   fstest.MapFS
	gate    chan struct{}
	release func()
	opened  chan string
}

func (g *gatedPlates) Open(name string) (fs.File, error) {
	if !strings.HasSuffix(name, "_thumb.jpg") {
		g.opened <- name
		<-g.gate
	}
	return g.files.Open(name)
}

func plateJPEG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func newGatedPlates(t *testing.T) (*gatedPlates, *plates.Store) {
	t.Helper()
	files := fstest.MapFS{}
	for i, space := range portrait.Spaces {
		for j, appearance := range []string{"light", "dark"} {
			shade := uint8(4*i + 2*j)
			files[space.PlateBase+"_"+appearance+".jpg"] = &fstest.MapFile{Data: plateJPEG(t, openingFullWidth, 144, color.NRGBA{R: 200, G: 40 + shade, B: 150, A: 255})}
			files[space.PlateBase+"_"+appearance+"_thumb.jpg"] = &fstest.MapFile{Data: plateJPEG(t, openingThumbWidth, 36, color.NRGBA{R: 40, G: 150, B: 60 + shade, A: 255})}
		}
	}
	g := &gatedPlates{files: files, gate: make(chan struct{}), opened: make(chan string, 16)}
	g.release = sync.OnceFunc(func() { close(g.gate) })
	store := plates.New(g)
	t.Cleanup(func() {
		g.release()
		store.Wait()
	})
	return g, store
}

func (g *gatedPlates) waitOpened(t *testing.T) {
	t.Helper()
	select {
	case <-g.opened:
	case <-time.After(2 * time.Second):
		t.Fatal("the high-resolution opening decode did not start")
	}
}

func openingWidth(b *ui.Bitmap) int {
	if b == nil {
		return 0
	}
	w, _ := b.Size()
	return w
}

func waitClosed(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("artwork request did not finish")
	}
}

func openingTestWindow(t *testing.T, store *plates.Store) (*Window, map[string]*nativeeditor.Document) {
	t.Helper()
	w := newTestWindow()
	w.ctx = context.Background()
	w.shell.WindowID = "opening-art"
	w.shell.Plates = store
	w.preferences = &preferenceStore{values: map[string]string{
		artPreference: "title", appearancePreference: string(portrait.Light),
	}}
	w.applyShellPreferences()
	w.snapshot = workspace.WorkspaceSnapshot{
		ID: "library", Page: workspace.WindowPageWorkspace, Kind: "folder", Root: "/library", Name: "Library",
		ActiveID: "a", Documents: []workspace.DocumentInfo{
			{ID: "a", Name: "A.md", ViewMode: "preview"},
			{ID: "b", Name: "B.md", ViewMode: "preview"},
		},
	}
	docs := map[string]*nativeeditor.Document{
		"a": nativeeditor.New("# Alpha\n\nFirst paragraph.\n"),
		"b": nativeeditor.New("# Beta\n\nSecond paragraph.\n"),
	}
	w.documents = map[string]*openDocument{}
	for id, doc := range docs {
		w.documents[id] = &openDocument{source: doc, published: doc.Version(), scrollYPublished: true}
	}
	w.syncSignals()
	t.Cleanup(func() { store.ReleaseWindow(w.shell.WindowID) })
	return w, docs
}

func TestOpeningArtUpgradesTheActiveDocumentAndReleasesInactiveOnes(t *testing.T) {
	g, store := newGatedPlates(t)
	w, docs := openingTestWindow(t, store)
	app := ui.NewTester(w.View, 1280, 820)
	app.Frame()
	g.waitOpened(t)
	load := w.shell.artLoad
	waitClosed(t, load.Done())
	app.Frame()
	if got := openingWidth(docs["a"].OpeningImage()); got != openingThumbWidth {
		t.Fatalf("before the full image the title shows a %dpx image, want the %dpx thumbnail", got, openingThumbWidth)
	}
	page, _ := app.AccessByRole(ui.RoleMain, "Document")
	probe := ui.Point{X: page.Bounds.X + page.Bounds.W - 60, Y: page.Bounds.Y + 60}
	thumbPixel := app.Image().RGBAAt(int(probe.X), int(probe.Y))

	g.release()
	waitClosed(t, load.OpeningDone())
	store.Wait()
	app.Frame()
	if got := openingWidth(docs["a"].OpeningImage()); got != openingFullWidth {
		t.Fatalf("after the full image the title shows a %dpx image, want %dpx", got, openingFullWidth)
	}
	if got := openingWidth(w.shell.openingPlate.Peek()); got != openingThumbWidth {
		t.Fatalf("the landing fallback changed to a %dpx image", got)
	}
	if got := app.Image().RGBAAt(int(probe.X), int(probe.Y)); got == thumbPixel {
		t.Fatalf("the title kept the thumbnail pixels %v after the upgrade", got)
	}

	w.snapshot.ActiveID = "b"
	w.syncSignals()
	app.Frame()
	if docs["a"].OpeningImage() != nil {
		t.Fatal("the inactive document kept its high-resolution image")
	}
	if got := openingWidth(docs["b"].OpeningImage()); got != openingFullWidth {
		t.Fatalf("the newly active document shows a %dpx image", got)
	}
	if store.OpeningCount() != 1 || store.FullCount() != 0 {
		t.Fatalf("openings cached %d, welcome fulls %d", store.OpeningCount(), store.FullCount())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestOpeningArtIgnoresACompletionFromAReplacedRequest(t *testing.T) {
	g, store := newGatedPlates(t)
	w, docs := openingTestWindow(t, store)
	app := ui.NewTester(w.View, 1280, 820)
	app.Frame()
	g.waitOpened(t)
	stale := w.shell.artLoad
	waitClosed(t, stale.Done())
	app.Frame()

	s := &w.shell
	other := portrait.Spaces[0]
	if other.Name == s.artRequest.space {
		other = portrait.Spaces[1]
	}
	var current *plates.WorkspaceLoad
	s.mount.post(func() {
		doc := activeDocument(s.state.Workspace.Peek())
		s.syncWorkspaceArt(s.state.Page.Peek(), other, doc, false, s.state.Preferences.Peek())
		current = s.artLoad
	})
	g.release()
	waitClosed(t, stale.OpeningDone())
	store.Wait()
	if stale.Opening() == nil {
		t.Fatal("the request finished before it was replaced, so the test cannot check a late completion")
	}
	app.Frame()
	if current == nil || current == stale {
		t.Fatal("changing the space did not replace the request")
	}
	if got := s.openingArt.Peek(); got != nil && got == stale.Opening() {
		t.Fatal("the replaced request published its image over the current space")
	}
	if got := docs["a"].OpeningImage(); got != nil && got == stale.Opening() {
		t.Fatal("the document shows the replaced request's image")
	}
}

func TestOpeningArtUnmountCancelsTheRequestAndReleasesTheImage(t *testing.T) {
	g, store := newGatedPlates(t)
	w, docs := openingTestWindow(t, store)
	mounted := ui.NewSignal(true)
	app := ui.NewTester(func() {
		ui.Show(mounted, w.View)
	}, 1280, 820)
	app.Frame()
	g.waitOpened(t)
	load := w.shell.artLoad
	waitClosed(t, load.Done())
	app.Frame()

	mounted.Set(false)
	app.Frame()
	waitClosed(t, load.OpeningDone())
	if status := load.OpeningStatus(); status.Phase != plates.ArtworkCanceled {
		t.Fatalf("unmounting left the high-resolution request %+v", status)
	}
	g.release()
	store.Wait()
	app.Frame()
	if store.OpeningCount() != 0 {
		t.Fatalf("the canceled decode left %d cached opening images", store.OpeningCount())
	}
	if load.Opening() != nil || w.shell.openingArt.Peek() != nil || docs["a"].OpeningImage() != nil {
		t.Fatal("an unmounted window still holds opening art")
	}

	mounted.Set(true)
	app.Frame()
	if store.Wait(); w.shell.artLoad == nil || w.shell.artLoad == load {
		t.Fatal("remounting did not request the artwork again")
	}
	waitClosed(t, w.shell.artLoad.OpeningDone())
	app.Frame()
	if got := openingWidth(docs["a"].OpeningImage()); got != openingFullWidth {
		t.Fatalf("after remounting the title shows a %dpx image", got)
	}
}

func TestOpeningArtDisablingReleasesTheLeaseForWaitingWindows(t *testing.T) {
	g, store := newGatedPlates(t)
	w, docs := openingTestWindow(t, store)
	app := ui.NewTester(w.View, 1280, 820)
	app.Frame()
	g.waitOpened(t)
	s := &w.shell
	load := s.artLoad
	waitClosed(t, load.Done())

	spaceB := portrait.Spaces[0]
	for _, candidate := range portrait.Spaces {
		if candidate.Name != s.currentSpacePeek().Name {
			spaceB = candidate
			break
		}
	}
	waiting := store.PrefetchWorkspace("waiting-window", spaceB, false, plates.WorkspaceImages{Title: true, Opening: true}, nil)
	waitClosed(t, waiting.Done())
	app.Frame()
	if waiting.Opening() != nil {
		t.Fatal("the waiting window got a full image while the budget was busy")
	}
	if got := openingWidth(docs["a"].OpeningImage()); got != openingThumbWidth {
		t.Fatalf("before cancellation the document shows a %dpx image", got)
	}

	prefs := map[string]string{}
	for k, v := range s.state.Preferences.Peek() {
		prefs[k] = v
	}
	prefs[artPreference] = "off"
	s.state.Preferences.Set(prefs)
	s.mount.post(func() {
		s.syncWorkspaceArt(s.state.Page.Peek(), s.currentSpacePeek(), activeDocument(s.state.Workspace.Peek()), false, prefs)
	})
	app.Frame()
	if status := load.OpeningStatus(); status.Phase != plates.ArtworkCanceled {
		t.Fatalf("switching artwork off left the decode %+v", status)
	}

	g.release()
	store.Wait()
	waitClosed(t, waiting.OpeningDone())
	app.Frame()
	if got := openingWidth(waiting.Opening()); got != openingFullWidth {
		t.Fatalf("after releasing the lease the waiting window shows a %dpx image", got)
	}
	if s.openingArt.Peek() != nil || docs["a"].OpeningImage() != nil {
		t.Fatal("a window with artwork off still shows opening art")
	}
}
