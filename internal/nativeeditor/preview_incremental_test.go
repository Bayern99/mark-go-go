package nativeeditor

import (
	"slices"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/uitest"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func assertPreviewEquivalentToFresh(t *testing.T, doc *Document) {
	t.Helper()
	fresh := New(doc.Source())
	if len(doc.folded) > 0 {
		fresh.folded = make(map[string]bool, len(doc.folded))
		for k, v := range doc.folded {
			fresh.folded[k] = v
		}
	}
	doc.prepareView()
	fresh.prepareView()

	got, want := &doc.preview, &fresh.preview
	got.ensureDisplay()
	want.ensureDisplay()

	if got.display != want.display {
		t.Fatalf("display mismatch:\ngot:  %q\nwant: %q", got.display, want.display)
	}
	if !slices.Equal(got.segments, want.segments) {
		t.Fatalf("segments mismatch:\ngot:  %v\nwant: %v", got.segments, want.segments)
	}
	if len(got.replacements) != len(want.replacements) {
		t.Fatalf("replacements len = %d, want %d", len(got.replacements), len(want.replacements))
	}
	for i := range want.replacements {
		a, b := got.replacements[i], want.replacements[i]
		if a.Start != b.Start || a.End != b.End || a.Text != b.Text || a.Width != b.Width || a.Interactive != b.Interactive || a.Label != b.Label || (a.Content != nil) != (b.Content != nil) {
			t.Fatalf("replacement[%d] mismatch: got %+v, want %+v", i, a, b)
		}
	}
	if !slices.Equal(got.styles, want.styles) {
		t.Fatalf("styles mismatch:\ngot:  %+v\nwant: %+v", got.styles, want.styles)
	}
	if !slices.Equal(got.backgrounds, want.backgrounds) {
		t.Fatalf("backgrounds mismatch:\ngot:  %+v\nwant: %+v", got.backgrounds, want.backgrounds)
	}
	if len(got.blocks) != len(want.blocks) {
		t.Fatalf("blocks len = %d, want %d", len(got.blocks), len(want.blocks))
	}
	for i := range want.blocks {
		a, b := got.blocks[i], want.blocks[i]
		if a.Line != b.Line || a.Above != b.Above || a.Interactive != b.Interactive || a.Label != b.Label {
			t.Fatalf("block[%d] mismatch: got %+v, want %+v", i, a, b)
		}
	}
	if !slices.Equal(got.sections, want.sections) {
		t.Fatalf("sections mismatch:\ngot:  %+v\nwant: %+v", got.sections, want.sections)
	}
	if !slices.Equal(got.visibleSections, want.visibleSections) {
		t.Fatalf("visibleSections mismatch:\ngot:  %+v\nwant: %+v", got.visibleSections, want.visibleSections)
	}
	if !slices.Equal(got.hiddenRanges, want.hiddenRanges) {
		t.Fatalf("hiddenRanges mismatch:\ngot:  %v\nwant: %v", got.hiddenRanges, want.hiddenRanges)
	}
	if len(got.refs) != len(want.refs) {
		t.Fatalf("refs len = %d, want %d", len(got.refs), len(want.refs))
	}
	for k, wantOffs := range want.refs {
		if !slices.Equal(got.refs[k], wantOffs) {
			t.Fatalf("refs[%q] = %v, want %v", k, got.refs[k], wantOffs)
		}
	}
}

func TestPreviewIncrementalEquivalenceAcrossEdits(t *testing.T) {
	const base = "# Intro\n\n" +
		"这是一次用于研究方法课的样本记录。对**排练速度**和主观节奏做区分。\n" +
		"Second line with `frameTime` value.\n\n" +
		"- [ ] Follow up task\n\n" +
		"| Name | Value |\n| --- | --- |\n| Alpha | 42 |\n\n" +
		"$$\nE = mc^2\n$$\n\n" +
		"See [Guide](https://example.com) and note[^a].\n\n" +
		"[^a]: Footnote body.\n\n" +
		"## Tail\n\n" +
		"Final paragraph text.\n"

	cases := []struct {
		name            string
		needle          string
		replace         string
		wantIncremental bool
	}{
		{name: "same-length CJK replace", needle: "样", replace: "様", wantIncremental: true},
		{name: "ASCII insertion before bold", needle: "记录", replace: "记录 extra", wantIncremental: true},
		{name: "CJK insertion inside bold", needle: "排练", replace: "同步排练", wantIncremental: true},
		{name: "deletion inside paragraph", needle: "方法课", replace: "", wantIncremental: true},
		{name: "toggle inline emphasis", needle: "value", replace: "**value**", wantIncremental: true},
		{name: "bullet marker at line start falls back", needle: "Second", replace: "* Second", wantIncremental: false},
		{name: "edit inline code body", needle: "frameTime", replace: "frameBudgetMs", wantIncremental: true},
		{name: "newline falls back to full build", needle: "记录", replace: "记录\n", wantIncremental: false},
		{name: "heading marker falls back", needle: "Final", replace: "# Final", wantIncremental: false},
		{name: "quote marker falls back", needle: "Final", replace: "> Final", wantIncremental: false},
		{name: "setext underline falls back", needle: "Second line with `frameTime` value.", replace: "---", wantIncremental: false},
		{name: "link syntax falls back", needle: "Final", replace: "[Final](https://example.org)", wantIncremental: false},
		{name: "math syntax falls back", needle: "Final", replace: "$x$ Final", wantIncremental: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := New(base)
			doc.prepareView()
			at := strings.Index(base, tc.needle)
			if at < 0 {
				t.Fatalf("missing needle %q", tc.needle)
			}
			doc.state.Buffer.Edit(editor.Edit{Start: at, End: at + len(tc.needle), Text: tc.replace})
			doc.prepareView()
			if doc.preview.documentStale != tc.wantIncremental {
				t.Fatalf("documentStale = %v, want incremental=%v", doc.preview.documentStale, tc.wantIncremental)
			}
			assertPreviewEquivalentToFresh(t, doc)
		})
	}
}

func TestPreviewIncrementalKeepsDownstreamControlsWorking(t *testing.T) {
	const src = "# Heading\n\nFirst paragraph line.\n\n- [ ] Check me\n\n| A | B |\n| --- | --- |\n| x | y |\n\n$$\nx^2\n$$\n"
	doc := New(src)
	tt := ui.NewTester(func() { doc.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 820, 760)
	tt.Frame()

	at := strings.Index(src, "First")
	doc.state.Select(at, at)
	tt.Type("Inserted prefix ")
	tt.Frame()
	if !doc.preview.documentStale {
		t.Fatal("expected incremental paragraph update for prefix insertion")
	}
	assertPreviewEquivalentToFresh(t, doc)

	if err := tt.Click("Task: Check me"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(doc.Source(), "- [x] Check me") {
		t.Fatalf("task checkbox did not update after incremental edit above it: %q", doc.Source())
	}

	if err := tt.Click("Table row 2 column 1"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Z")
	tt.Frame()
	if !strings.Contains(doc.Source(), "| Zx | y |") && !strings.Contains(doc.Source(), "| xZ | y |") {
		t.Fatalf("table cell edit failed after incremental edit above it: %q", doc.Source())
	}

	if err := tt.Click("Edit math"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessNamed("Markdown block editor"); !ok {
		t.Fatal("Edit math did not open block editor after incremental edit above it")
	}
	uitest.AssertReactiveClean(t, tt)
}
