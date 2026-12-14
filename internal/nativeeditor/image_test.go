package nativeeditor

import (
	"context"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func WaitForPreviewImages(t *testing.T, d *Document) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	d.images.entries.Range(func(url, value any) bool {
		select {
		case <-value.(*inlineImageEntry).ready:
		case <-ctx.Done():
			t.Fatalf("image %q did not finish loading: %v", url, ctx.Err())
		}
		return true
	})
}

func TestPreviewLoadsHTTPSImagesFromLocalTestServer(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80" viewBox="0 0 120 80"><rect width="120" height="80" fill="#2563eb"/></svg>`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(svg))
	}))
	defer server.Close()
	previousTransport := remoteImageClient.Transport
	remoteImageClient.Transport = server.Client().Transport
	defer func() { remoteImageClient.Transport = previousTransport }()

	d := New("![Secure figure](" + server.URL + "/image.svg)")
	d.SetImageDirectory(t.TempDir())
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 820, 420)
	WaitForPreviewImages(t, d)
	tt.Frame()
	if r, ok := tt.Find("Secure figure"); ok && r.W > 0 && r.H > 0 {
		if imageIsBlue(tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))) {
			return
		}
	}
	t.Fatal("HTTPS image from the local test server did not render")
}

func TestAbsoluteLocalImageLoadsWithoutDocumentFolder(t *testing.T) {
	dir := t.TempDir()
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32"><rect width="32" height="32" fill="#16a34a"/></svg>`
	path := filepath.Join(dir, "figure.svg")
	if err := os.WriteFile(path, []byte(svg), 0600); err != nil {
		t.Fatal(err)
	}
	d := New("![Local figure](" + filepath.ToSlash(path) + ")")
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 820, 420)
	WaitForPreviewImages(t, d)
	tt.Frame()
	if r, ok := tt.Find("Local figure"); ok && r.W > 0 && r.H > 0 {
		pixel := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
		if pixel.G > 150 && pixel.R < 80 {
			return
		}
	}
	t.Fatal("absolute local image without a document folder did not render")
}

func TestPreviewPrunesImageCacheAfterSourceReload(t *testing.T) {
	d := New("![Keep](keep.svg)\n\n![Drop](drop.svg)\n")
	d.images.entries.Store("keep.svg", &inlineImageEntry{})
	d.images.entries.Store("drop.svg", &inlineImageEntry{})
	d.Reload("![Keep](keep.svg)\n")
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 680, 360)
	tt.Frame()
	if _, ok := d.images.entries.Load("keep.svg"); !ok {
		t.Fatal("source rebuild pruned an image that is still referenced")
	}
	if _, ok := d.images.entries.Load("drop.svg"); ok {
		t.Fatal("source rebuild retained an image URL that was removed")
	}
}

func TestFailedImageLoadRetriesAfterDocumentReload(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32"><rect width="32" height="32" fill="#16a34a"/></svg>`
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			http.Error(w, "temporary failure", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(svg))
	}))
	defer server.Close()
	previousTransport := remoteImageClient.Transport
	remoteImageClient.Transport = server.Client().Transport
	defer func() { remoteImageClient.Transport = previousTransport }()

	source := "![Retry](" + server.URL + "/image.svg)"
	d := New(source)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 680, 360)
	WaitForPreviewImages(t, d)
	value, ok := d.images.entries.Load(server.URL + "/image.svg")
	failed := ok && value.(*inlineImageEntry).src == nil
	if !failed || requests.Load() != 1 {
		t.Fatalf("first request did not settle as a cached failure: requests=%d failed=%v", requests.Load(), failed)
	}

	d.Reload(source)
	tt.Frame()
	WaitForPreviewImages(t, d)
	tt.Frame()
	loaded := false
	if r, ok := tt.Find("Retry"); ok && r.W > 0 && r.H > 0 {
		pixel := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
		loaded = pixel.G > 150 && pixel.R < 80
	}
	if !loaded || requests.Load() != 2 {
		t.Fatalf("reload did not retry and render the image: requests=%d visible=%v source=%q", requests.Load(), loaded, d.Source())
	}
}

func imageIsBlue(px color.RGBA) bool { return px.B > 200 && px.R < 100 }

func TestInlineImageStartedWithNilContextStillRendersWhenMounted(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80" viewBox="0 0 120 80"><rect width="120" height="80" fill="#2563eb"/></svg>`
	release := make(chan struct{})
	started := make(chan struct{}, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow.svg" {
			started <- struct{}{}
			<-release
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(svg))
	}))
	defer server.Close()
	previousTransport := remoteImageClient.Transport
	remoteImageClient.Transport = server.Client().Transport
	defer func() { remoteImageClient.Transport = previousTransport }()

	t.Run("finished before mount", func(t *testing.T) {
		imgURL := server.URL + "/fast.svg"
		d := New("![Fast figure](" + imgURL + ")")
		_ = d.inlineImageSignal(nil, imgURL)
		WaitForPreviewImages(t, d)
		tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 820, 420)
		tt.Frame()
		r, ok := tt.Find("Fast figure")
		if !ok || r.W <= 0 || r.H <= 0 || !imageIsBlue(tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))) {
			t.Fatal("image preloaded with nil context did not render after mount")
		}
	})

	t.Run("finished after mount", func(t *testing.T) {
		imgURL := server.URL + "/slow.svg"
		d := New("![Slow figure](" + imgURL + ")")
		_ = d.inlineImageSignal(nil, imgURL)
		<-started
		tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 820, 420)
		tt.Frame()
		close(release)
		WaitForPreviewImages(t, d)
		tt.Frame()
		r, ok := tt.Find("Slow figure")
		if !ok || r.W <= 0 || r.H <= 0 || !imageIsBlue(tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))) {
			t.Fatal("image started with nil context did not render when load completed after mount")
		}
	})
}

func TestInlineImageCancelsUnmountedContextAndDeliversToNewView(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80" viewBox="0 0 120 80"><rect width="120" height="80" fill="#2563eb"/></svg>`
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		started <- struct{}{}
		<-release
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(svg))
	}))
	defer server.Close()
	previousTransport := remoteImageClient.Transport
	remoteImageClient.Transport = server.Client().Transport
	defer func() { remoteImageClient.Transport = previousTransport }()

	imgURL := server.URL + "/handoff.svg"
	d := New("![Handoff figure](" + imgURL + ")")
	showFirst := ui.NewSignal(true)
	first := ui.NewTester(func() {
		ui.Show(showFirst.Get, func() {
			d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	}, 820, 420)
	first.Frame()
	<-started

	showFirst.Set(false)
	first.Frame()

	rawEntry, ok := d.images.entries.Load(imgURL)
	if !ok {
		t.Fatal("missing image entry after first mount")
	}
	entry := rawEntry.(*inlineImageEntry)
	entry.mu.Lock()
	activeCount := 0
	for _, w := range entry.waiters {
		w.mu.Lock()
		if w.active {
			activeCount++
		}
		w.mu.Unlock()
	}
	entry.mu.Unlock()
	if activeCount != 0 {
		t.Fatalf("unmounted view still had %d active image waiters", activeCount)
	}

	second := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 820, 420)
	second.Frame()
	close(release)
	WaitForPreviewImages(t, d)
	second.Frame()
	r, ok := second.Find("Handoff figure")
	var px color.RGBA
	if ok {
		px = second.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
	}
	if !ok || r.W <= 0 || r.H <= 0 || !imageIsBlue(px) {
		t.Fatalf("second view did not receive image after first view unmounted: ok=%v rect=%+v px=%+v texts=%v", ok, r, px, second.Texts())
	}
}
