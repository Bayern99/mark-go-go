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
	block   map[string]bool
}

func (g *gatedPlates) Open(name string) (fs.File, error) {
	if !strings.HasSuffix(name, "_thumb.jpg") && (g.block == nil || g.block[name]) {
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
	s := &w.shell
	spaceA := portrait.ResolveSpace(w.snapshot.Root, w.preferences.values[spacePreference+w.snapshot.Root])
	spaceB := portrait.Spaces[0]
	for _, candidate := range portrait.Spaces {
		if candidate.Name != spaceA.Name {
			spaceB = candidate
			break
		}
	}
	spaceC := portrait.Spaces[len(portrait.Spaces)-1]
	for _, candidate := range portrait.Spaces {
		if candidate.Name != spaceA.Name && candidate.Name != spaceB.Name {
			spaceC = candidate
			break
		}
	}
	appearance := "light"
	if s.dark {
		appearance = "dark"
	}
	g.block = map[string]bool{spaceA.PlateBase + "_" + appearance + ".jpg": true}
	holder := store.PrefetchWorkspace("holder-window", spaceC, false, plates.WorkspaceImages{Opening: true}, nil)
	waitClosed(t, holder.OpeningDone())
	if holder.Opening() == nil {
		t.Fatal("the holder window did not cache its full image")
	}
	t.Cleanup(func() { store.ReleaseWindow("holder-window") })

	app := ui.NewTester(w.View, 1280, 820)
	app.Frame()
	g.waitOpened(t)
	load := s.artLoad
	waitClosed(t, load.Done())

	waiting := store.PrefetchWorkspace("waiting-window", spaceB, false, plates.WorkspaceImages{Title: true, Opening: true}, nil)
	waitClosed(t, waiting.Done())
	app.Frame()
	if waiting.Opening() != nil {
		t.Fatal("the waiting window got a full image while the budget was busy")
	}

	g.release()
	store.Wait()
	app.Frame()
	if store.OpeningCount() != 2 {
		t.Fatalf("cached %d opening images before disabling, want both slots full", store.OpeningCount())
	}
	if waiting.Opening() != nil {
		t.Fatal("the waiting window bypassed the two leased slots once no decode was in flight")
	}
	if got := openingWidth(docs["a"].OpeningImage()); got != openingFullWidth {
		t.Fatalf("the active window shows a %dpx image before disabling", got)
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
	if s.artRequest.store != nil || s.artLoad == load {
		t.Fatal("switching artwork off kept the high-resolution request active")
	}

	store.Wait()
	waitClosed(t, waiting.OpeningDone())
	app.Frame()
	if got := openingWidth(waiting.Opening()); got != openingFullWidth {
		t.Fatalf("after releasing the lease the waiting window shows a %dpx image", got)
	}
	if store.OpeningCount() != 2 || holder.Opening() == nil {
		t.Fatalf("cached %d openings after the handoff, holder opening %v", store.OpeningCount(), holder.Opening() != nil)
	}
	if s.openingArt.Peek() != nil || docs["a"].OpeningImage() != nil {
		t.Fatal("a window with artwork off still shows opening art")
	}
}

func openingArtWindow(t *testing.T, store *plates.Store, id, root string, space portrait.Space, source string) (*Window, *nativeeditor.Document) {
	t.Helper()
	w := newTestWindow()
	w.ctx = context.Background()
	w.shell.WindowID = id
	w.shell.Plates = store
	w.preferences = &preferenceStore{values: map[string]string{
		artPreference: "title", appearancePreference: string(portrait.Light),
		spacePreference + root: space.Name,
	}}
	w.applyShellPreferences()
	doc := nativeeditor.New(source)
	w.snapshot = workspace.WorkspaceSnapshot{
		ID: id, Page: workspace.WindowPageWorkspace, Kind: "folder", Root: root, Name: "Library",
		ActiveID: "a", Documents: []workspace.DocumentInfo{{ID: "a", Name: "A.md", ViewMode: "preview"}},
	}
	w.documents = map[string]*openDocument{"a": {source: doc, published: doc.Version(), scrollYPublished: true}}
	w.syncSignals()
	t.Cleanup(func() { store.ReleaseWindow(id) })
	return w, doc
}

func TestOpeningArtSkipsDocumentsWithoutAnOpeningHeading(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
	}{
		{"yaml frontmatter", "---\ntitle: Note\n---\n\n# Inner Title\n\nBody.\n"},
		{"h2 first", "## Subtitle\n\nBody.\n"},
		{"empty", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, store := newGatedPlates(t)
			w, doc := openingArtWindow(t, store, "reader", "/library-a", portrait.Spaces[0], tc.source)
			app := ui.NewTester(w.View, 1280, 820)
			app.Frame()
			app.Frame()
			load := w.shell.artLoad
			if load == nil {
				t.Fatal("the title thumbnail was not requested")
			}
			waitClosed(t, load.Done())
			app.Frame()
			if w.shell.artRequest.images.Opening || w.shell.artRequest.images != (plates.WorkspaceImages{Title: true}) {
				t.Fatalf("art request images = %+v, want title thumbnail only", w.shell.artRequest.images)
			}
			if status := load.OpeningStatus(); status.Phase != plates.ArtworkCanceled {
				t.Fatalf("high-resolution status = %+v, want canceled without a request", status)
			}
			if doc.HasOpeningHeading() || len(g.opened) != 0 {
				t.Fatalf("HasOpeningHeading=%v, full decodes started=%d", doc.HasOpeningHeading(), len(g.opened))
			}
			uitest.AssertReactiveClean(t, app)
		})
	}
}

func TestOpeningArtFollowsTypingAndRemovingAnOpeningHeading(t *testing.T) {
	g, store := newGatedPlates(t)
	w, doc := openingArtWindow(t, store, "reader", "/library-b", portrait.Spaces[0], "")
	app := ui.NewTester(w.View, 1280, 820)
	app.Frame()
	app.Frame()
	initial := w.shell.artLoad
	if initial == nil {
		t.Fatal("empty document did not request its title thumbnail")
	}
	waitClosed(t, initial.Done())
	app.Frame()
	if w.shell.artRequest.images.Opening || doc.HasOpeningHeading() {
		t.Fatal("empty document requested a high-resolution opening")
	}

	w.requestSourceFocus()
	app.Frame()
	app.Type("# 标题")
	app.Frame()
	app.Frame()
	if doc.Source() != "# 标题" {
		t.Fatalf("typing did not reach the document: %q", doc.Source())
	}
	if !doc.HasOpeningHeading() {
		t.Fatal("typing an H1 did not update HasOpeningHeading")
	}
	if !w.shell.artRequest.images.Opening || w.shell.artLoad == initial {
		t.Fatalf("typing an H1 did not request high-resolution art: images=%+v", w.shell.artRequest.images)
	}
	hires := w.shell.artLoad
	g.waitOpened(t)
	waitClosed(t, hires.Done())
	app.Frame()

	src := doc.Source()
	if err := doc.Apply(doc.Version(), 0, len(src), src, ""); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if doc.HasOpeningHeading() || w.shell.artRequest.images.Opening {
		t.Fatalf("removing the H1 kept heading state or high-resolution request: images=%+v", w.shell.artRequest.images)
	}
	if status := hires.OpeningStatus(); status.Phase != plates.ArtworkCanceled {
		t.Fatalf("removing the H1 did not release the high-resolution lease: %+v", status)
	}
	g.release()
	store.Wait()
	app.Frame()
	if got := openingWidth(doc.OpeningImage()); got == openingFullWidth {
		t.Fatalf("a document whose H1 was removed upgraded to the %dpx image", got)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestOpeningArtWithoutHeadingWindowsDoNotTakeOpeningSlots(t *testing.T) {
	g, store := newGatedPlates(t)
	w1, _ := openingArtWindow(t, store, "win-frontmatter", "/lib-1", portrait.Spaces[0], "---\ntitle: One\n---\n\n# One\n")
	w2, _ := openingArtWindow(t, store, "win-h2", "/lib-2", portrait.Spaces[1], "## Two\n\nBody.\n")
	w3, doc3 := openingArtWindow(t, store, "win-h1", "/lib-3", portrait.Spaces[2], "# Three\n\nBody.\n")

	app1 := ui.NewTester(w1.View, 1280, 820)
	app2 := ui.NewTester(w2.View, 1280, 820)
	app3 := ui.NewTester(w3.View, 1280, 820)
	app1.Frame()
	app2.Frame()
	app3.Frame()

	if w1.shell.artRequest.images.Opening || w2.shell.artRequest.images.Opening {
		t.Fatalf("untitled windows requested openings: %v, %v", w1.shell.artRequest.images, w2.shell.artRequest.images)
	}
	if !w3.shell.artRequest.images.Opening {
		t.Fatal("the window with an opening title did not request a high-resolution opening")
	}
	for _, app := range []*ui.Tester{app1, app2, app3} {
		for range 3 {
			app.Frame()
		}
	}
	if w3.shell.artLoad == nil {
		t.Fatal("missing art load for the titled window")
	}
	waitClosed(t, w3.shell.artLoad.Done())

	select {
	case name := <-g.opened:
		want := portrait.Spaces[2].PlateBase + "_light.jpg"
		if name != want {
			t.Fatalf("first full image decoded %q, want %q from the titled window", name, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the titled window never started decoding its high-resolution opening")
	}

	g.release()
	store.Wait()
	for _, app := range []*ui.Tester{app1, app2, app3} {
		app.Frame()
	}
	if got := openingWidth(doc3.OpeningImage()); got != openingFullWidth {
		t.Fatalf("the titled window ended with a %dpx image instead of the %dpx full image", got, openingFullWidth)
	}
	if store.OpeningCount() != 1 {
		t.Fatalf("cached %d opening images, want only the titled window's image", store.OpeningCount())
	}
	uitest.AssertReactiveClean(t, app1)
	uitest.AssertReactiveClean(t, app2)
	uitest.AssertReactiveClean(t, app3)
}

func openingSlotSpaces(w *Window) (spaceA, spaceB, spaceC portrait.Space) {
	spaceA = portrait.ResolveSpace(w.snapshot.Root, w.preferences.values[spacePreference+w.snapshot.Root])
	for _, candidate := range portrait.Spaces {
		if candidate.Name != spaceA.Name {
			spaceB = candidate
			break
		}
	}
	for _, candidate := range portrait.Spaces {
		if candidate.Name != spaceA.Name && candidate.Name != spaceB.Name {
			spaceC = candidate
			break
		}
	}
	return spaceA, spaceB, spaceC
}

func TestOpeningArtTabSwitchKeepsInFlightOpeningDecode(t *testing.T) {
	g, store := newGatedPlates(t)
	w, docs := openingTestWindow(t, store)
	if !docs["b"].HasOpeningHeading() {
		t.Fatal("unmounted tab b with an H1 reported HasOpeningHeading false before mount")
	}
	app := ui.NewTester(w.View, 1280, 820)
	app.Frame()
	g.waitOpened(t)
	load := w.shell.artLoad
	if load == nil || !w.shell.artRequest.images.Opening {
		t.Fatal("initial H1 document did not request its opening image")
	}
	if len(g.opened) != 0 {
		t.Fatalf("opening with an H1 started %d extra full decodes", len(g.opened))
	}

	w.snapshot.ActiveID = "b"
	w.syncSignals()
	app.Frame()
	app.Frame()

	if w.shell.artLoad != load {
		t.Fatal("switching between same-space H1 tabs replaced the in-flight WorkspaceLoad")
	}
	if status := load.OpeningStatus(); status.Phase != plates.ArtworkLoading {
		t.Fatalf("switching between H1 tabs disturbed the in-flight decode: %+v", status)
	}
	if !w.shell.artRequest.images.Opening {
		t.Fatal("switching between H1 tabs left Opening false")
	}
	if len(g.opened) != 0 {
		t.Fatalf("switching tabs started a second full decode (pending=%d)", len(g.opened))
	}

	g.release()
	store.Wait()
	waitClosed(t, load.OpeningDone())
	app.Frame()
	if got := openingWidth(docs["b"].OpeningImage()); got != openingFullWidth {
		t.Fatalf("tab b shows a %dpx image after the shared decode finished, want %dpx", got, openingFullWidth)
	}
	if store.OpeningCount() != 1 {
		t.Fatalf("shared workspace cached %d opening images, want 1", store.OpeningCount())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestOpeningArtTabSwitchKeepsFullLeaseWhenSlotsAreFull(t *testing.T) {
	g, store := newGatedPlates(t)
	w, docs := openingTestWindow(t, store)
	s := &w.shell
	spaceA, spaceB, spaceC := openingSlotSpaces(w)
	appearance := "light"
	if s.dark {
		appearance = "dark"
	}
	g.block = map[string]bool{spaceA.PlateBase + "_" + appearance + ".jpg": true}
	holder := store.PrefetchWorkspace("holder-window", spaceC, false, plates.WorkspaceImages{Opening: true}, nil)
	waitClosed(t, holder.OpeningDone())
	t.Cleanup(func() { store.ReleaseWindow("holder-window") })
	t.Cleanup(func() { store.ReleaseWindow("waiting-window") })

	app := ui.NewTester(w.View, 1280, 820)
	app.Frame()
	g.waitOpened(t)
	load := s.artLoad
	waiting := store.PrefetchWorkspace("waiting-window", spaceB, false, plates.WorkspaceImages{Title: true, Opening: true}, nil)
	waitClosed(t, waiting.Done())

	g.release()
	store.Wait()
	waitClosed(t, load.OpeningDone())
	app.Frame()
	if store.OpeningCount() != 2 || openingWidth(docs["a"].OpeningImage()) != openingFullWidth {
		t.Fatalf("setup did not fill both slots: count=%d width=%d", store.OpeningCount(), openingWidth(docs["a"].OpeningImage()))
	}
	if waiting.Opening() != nil {
		t.Fatal("waiting window got a full image before the tab switch")
	}

	w.snapshot.ActiveID = "b"
	w.syncSignals()
	app.Frame()
	app.Frame()

	if s.artLoad != load {
		t.Fatal("switching tabs replaced the WorkspaceLoad while both slots were full")
	}
	if got := openingWidth(docs["b"].OpeningImage()); got != openingFullWidth {
		t.Fatalf("after switching to tab b it shows a %dpx image, want %dpx", got, openingFullWidth)
	}
	if got := openingWidth(s.openingArt.Peek()); got != openingFullWidth {
		t.Fatalf("shell opening art dropped to %dpx after tab switch", got)
	}
	if waiting.Opening() != nil {
		t.Fatal("tab switch handed the active window's lease to the waiting window")
	}
	if store.OpeningCount() != 2 || holder.Opening() == nil {
		t.Fatalf("cached openings = %d after tab switch, want 2", store.OpeningCount())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestOpeningArtTabSwitchBetweenHeadingAndPlainDocuments(t *testing.T) {
	g, store := newGatedPlates(t)
	w, _ := openingTestWindow(t, store)
	s := &w.shell
	plain := nativeeditor.New("## Beta\n\nPlain body.\n")
	w.documents["b"] = &openDocument{source: plain, published: plain.Version(), scrollYPublished: true}
	w.syncSignals()
	spaceA, spaceB, spaceC := openingSlotSpaces(w)
	appearance := "light"
	if s.dark {
		appearance = "dark"
	}
	g.block = map[string]bool{spaceA.PlateBase + "_" + appearance + ".jpg": true}
	holder := store.PrefetchWorkspace("holder-window", spaceC, false, plates.WorkspaceImages{Opening: true}, nil)
	waitClosed(t, holder.OpeningDone())
	t.Cleanup(func() { store.ReleaseWindow("holder-window") })
	t.Cleanup(func() { store.ReleaseWindow("waiting-window") })

	app := ui.NewTester(w.View, 1280, 820)
	app.Frame()
	g.waitOpened(t)
	g.release()
	store.Wait()
	waitClosed(t, s.artLoad.OpeningDone())
	app.Frame()

	waiting := store.PrefetchWorkspace("waiting-window", spaceB, false, plates.WorkspaceImages{Title: true, Opening: true}, nil)
	waitClosed(t, waiting.Done())
	if store.OpeningCount() != 2 || waiting.Opening() != nil {
		t.Fatal("setup did not fill both opening slots with a third window waiting")
	}

	w.snapshot.ActiveID = "b"
	w.syncSignals()
	app.Frame()
	app.Frame()
	if w.shell.artRequest.images != (plates.WorkspaceImages{Title: true}) || plain.HasOpeningHeading() {
		t.Fatalf("H2 tab kept an opening request: %+v", w.shell.artRequest.images)
	}
	store.Wait()
	waitClosed(t, waiting.OpeningDone())
	app.Frame()
	if got := openingWidth(waiting.Opening()); got != openingFullWidth {
		t.Fatalf("switching to an H2 tab did not hand the lease to the waiting window (width %d)", got)
	}
	if got := openingWidth(plain.OpeningImage()); got == openingFullWidth {
		t.Fatal("an H2 document kept the high-resolution opening image after switching away from the H1 tab")
	}

	w.snapshot.ActiveID = "a"
	w.syncSignals()
	app.Frame()
	app.Frame()
	if !w.shell.artRequest.images.Opening || w.shell.artLoad == nil || w.shell.artLoad.OpeningStatus().Phase != plates.ArtworkLoading {
		t.Fatalf("switching back to the H1 tab did not request an opening: %+v", w.shell.artRequest.images)
	}
	uitest.AssertReactiveClean(t, app)
}
