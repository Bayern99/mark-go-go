package nativeeditor

import (
	"strings"
	"testing"
)

func TestLinkLookupUsesTheNextLinkAtASharedBoundary(t *testing.T) {
	const source = "[A](https://example.com/a)[B](https://example.com/b)"
	for _, tail := range []string{"", "\n", "."} {
		doc := New(source + tail)
		doc.prepareView(nil)
		at := strings.Index(source, "[B]")
		first, ok := doc.linkAt(at - 1)
		if !ok || first.destination != "https://example.com/a" {
			t.Fatalf("the last byte of the first link matched %+v", first)
		}
		second, ok := doc.linkAt(at)
		if !ok || second.destination != "https://example.com/b" {
			t.Fatalf("the shared boundary matched %+v", second)
		}
		last, ok := doc.linkAt(len(source))
		if (tail == "") != ok || ok && last.destination != second.destination {
			t.Fatalf("link-end caret before %q matched %+v, %v", tail, last, ok)
		}
	}
}
