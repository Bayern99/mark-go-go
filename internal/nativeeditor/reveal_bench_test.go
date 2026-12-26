package nativeeditor

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func BenchmarkRevealScrollFrame(b *testing.B) {
	src := strings.Repeat("Paragraph text for reveal benchmark.\n\n", 1500)
	d := New(src)
	app := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 960, 800)
	app.Frame()
	mid := len(src) / 2
	at := mid + strings.Index(src[mid:], "Paragraph text for reveal benchmark.")
	if err := d.Reveal(at); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		if i%16 == 0 {
			if err := d.Reveal(at); err != nil {
				b.Fatal(err)
			}
		}
		app.Frame()
	}
}
