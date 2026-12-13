package nativeeditor

import (
	"strings"
	"sync/atomic"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func newContinuationDoc(t *testing.T, mode Mode, src string) (*Document, *ui.Tester) {
	t.Helper()
	d := New(src)
	d.SetMode(mode)
	tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 900, 600)
	tt.Frame()
	return d, tt
}

func TestMarkdownContinuationModesMatch(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		caret     int
		want      string
		wantCaret int
	}{
		{name: "bullet end", source: "- alpha", caret: len("- alpha"), want: "- alpha\n- ", wantCaret: len("- alpha\n- ")},
		{name: "bullet middle", source: "- alpha", caret: len("- al"), want: "- al\n- pha", wantCaret: len("- al\n- ")},
		{name: "bullet visible start", source: "- alpha", caret: len("- "), want: "- \n- alpha", wantCaret: len("- \n- ")},
		{name: "bullet before marker", source: "- alpha", caret: 0, want: "\n- alpha", wantCaret: 1},
		{name: "bullet empty", source: "- ", caret: len("- "), want: "", wantCaret: 0},
		{name: "ordered end", source: "1. alpha", caret: len("1. alpha"), want: "1. alpha\n2. ", wantCaret: len("1. alpha\n2. ")},
		{name: "ordered middle", source: "1. alpha", caret: len("1. al"), want: "1. al\n2. pha", wantCaret: len("1. al\n2. ")},
		{name: "ordered visible start", source: "1. alpha", caret: len("1. "), want: "1. \n2. alpha", wantCaret: len("1. \n2. ")},
		{name: "ordered before marker", source: "1. alpha", caret: 0, want: "\n1. alpha", wantCaret: 1},
		{name: "ordered empty", source: "1. ", caret: len("1. "), want: "", wantCaret: 0},
		{name: "task end", source: "- [ ] alpha", caret: len("- [ ] alpha"), want: "- [ ] alpha\n- [ ] ", wantCaret: len("- [ ] alpha\n- [ ] ")},
		{name: "task middle", source: "- [ ] alpha", caret: len("- [ ] al"), want: "- [ ] al\n- [ ] pha", wantCaret: len("- [ ] al\n- [ ] ")},
		{name: "task visible start", source: "- [ ] alpha", caret: len("- [ ] "), want: "- [ ] \n- [ ] alpha", wantCaret: len("- [ ] \n- [ ] ")},
		{name: "task before marker", source: "- [ ] alpha", caret: 0, want: "\n- [ ] alpha", wantCaret: 1},
		{name: "task empty", source: "- [ ] ", caret: len("- [ ] "), want: "", wantCaret: 0},
		{name: "quote end", source: "> alpha", caret: len("> alpha"), want: "> alpha\n> ", wantCaret: len("> alpha\n> ")},
		{name: "quote middle", source: "> alpha", caret: len("> al"), want: "> al\n> pha", wantCaret: len("> al\n> ")},
		{name: "quote visible start", source: "> alpha", caret: len("> "), want: "> \n> alpha", wantCaret: len("> \n> ")},
		{name: "quote before marker", source: "> alpha", caret: 0, want: "\n> alpha", wantCaret: 1},
		{name: "quote empty", source: "> ", caret: len("> "), want: "", wantCaret: 0},
	}

	for _, mode := range []Mode{Markdown, Preview} {
		t.Run(string(mode), func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					d, tt := newContinuationDoc(t, mode, tc.source)
					if err := d.SelectUTF16(tc.caret, tc.caret); err != nil {
						t.Fatal(err)
					}
					tt.Frame()
					tt.Key(0, ui.KeyEnter)
					tt.Frame()
					if got := d.Source(); got != tc.want {
						t.Fatalf("mode=%s source=%q caret=%d -> %q, want %q", mode, tc.source, tc.caret, got, tc.want)
					}
					anchor, head := d.SelectionUTF16()
					if anchor != tc.wantCaret || head != tc.wantCaret {
						t.Fatalf("mode=%s caret = (%d,%d), want %d", mode, anchor, head, tc.wantCaret)
					}
				})
			}
		})
	}
}

func TestPreviewVisibleTextStartClickAndHomeMatchSourceMode(t *testing.T) {
	lines := []struct {
		name   string
		source string
		prefix string
	}{
		{name: "bullet", source: "- alpha", prefix: "- "},
		{name: "ordered", source: "1. alpha", prefix: "1. "},
		{name: "task", source: "- [ ] alpha", prefix: "- [ ] "},
		{name: "quote", source: "> alpha", prefix: "> "},
	}

	for _, tc := range lines {
		t.Run(tc.name+" click visible start", func(t *testing.T) {
			pd, ptt := newContinuationDoc(t, Preview, tc.source)
			rect, ok := pd.RectUTF16(len(tc.prefix))
			if !ok {
				t.Fatalf("missing rect at visible text start %d for %q", len(tc.prefix), tc.source)
			}
			ptt.ClickAt(ui.Point{X: rect.X + 0.1, Y: rect.Y + rect.H/2})
			ptt.Frame()
			_, clicked := pd.SelectionUTF16()
			if clicked != len(tc.prefix) {
				t.Fatalf("Preview click at visible start selected %d, want %d", clicked, len(tc.prefix))
			}
			ptt.Key(0, ui.KeyEnter)
			ptt.Frame()

			sd, stt := newContinuationDoc(t, Markdown, tc.source)
			if err := sd.SelectUTF16(len(tc.prefix), len(tc.prefix)); err != nil {
				t.Fatal(err)
			}
			stt.Frame()
			stt.Key(0, ui.KeyEnter)
			stt.Frame()

			if pd.Source() != sd.Source() {
				t.Fatalf("Preview=%q != Markdown=%q", pd.Source(), sd.Source())
			}
		})

		t.Run(tc.name+" Home puts caret before marker", func(t *testing.T) {
			pd, ptt := newContinuationDoc(t, Preview, tc.source)
			if err := pd.SelectUTF16(len(tc.source), len(tc.source)); err != nil {
				t.Fatal(err)
			}
			ptt.Frame()
			ptt.Key(0, ui.KeyHome)
			ptt.Frame()
			ptt.Key(0, ui.KeyEnter)
			ptt.Frame()

			sd, stt := newContinuationDoc(t, Markdown, tc.source)
			if err := sd.SelectUTF16(len(tc.source), len(tc.source)); err != nil {
				t.Fatal(err)
			}
			stt.Frame()
			stt.Key(0, ui.KeyHome)
			stt.Frame()
			stt.Key(0, ui.KeyEnter)
			stt.Frame()

			if pd.Source() != sd.Source() {
				t.Fatalf("Home+Enter Preview=%q != Markdown=%q", pd.Source(), sd.Source())
			}
			if pd.Source() != "\n"+tc.source {
				t.Fatalf("Home+Enter source = %q, want %q", pd.Source(), "\n"+tc.source)
			}
		})
	}
}

func TestTableCellDoesNotContinueMarkdownMarkers(t *testing.T) {
	for _, cellText := range []string{"- item", "1. item", "- [ ] item", "> quote", "- "} {
		t.Run("inline "+cellText, func(t *testing.T) {
			cell := newTableCell(cellText)
			tt := ui.NewTester(func() { cell.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 400, 120)
			tt.Frame()
			if err := cell.SelectUTF16(len(cellText), len(cellText)); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			want := cellText + "\n"
			if got := cell.Source(); got != want {
				t.Fatalf("table cell Enter on %q = %q, want %q", cellText, got, want)
			}
		})
	}

	t.Run("rendered Preview table cell", func(t *testing.T) {
		const src = "| Note |\n| --- |\n| - item |\n"
		d := New(src)
		tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 760, 320)
		tt.Frame()
		if err := tt.Click("Table row 2 column 1"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Key(0, ui.KeyEnd)
		tt.Key(0, ui.KeyEnter)
		tt.Type("next")
		tt.Frame()
		want := "| Note |\n| --- |\n| - item<br>next |\n"
		if got := d.Source(); got != want {
			t.Fatalf("rendered table Enter = %q, want %q", got, want)
		}
	})
}

func TestMarkdownContinuationUsesCachedHighlighterStateWithoutFullRetokenize(t *testing.T) {
	for _, tc := range []struct {
		name         string
		body         string
		wantContinue bool
	}{
		{
			name:         "outside fence at bottom of long document",
			body:         "```go\nfunc main() {}\n```\n" + strings.Repeat("plain paragraph line\n", 400) + "- item",
			wantContinue: true,
		},
		{
			name:         "inside fence at bottom of long document",
			body:         strings.Repeat("plain paragraph line\n", 400) + "```markdown\n- item",
			wantContinue: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := New(tc.body)
			base := editor.LanguageNamed("Markdown").Tokenizer
			var tokenizeCalls atomic.Int64
			lang := *editor.LanguageNamed("Markdown")
			counting := editor.TokenizerFunc(func(line string, state uint64, dst []editor.Token) ([]editor.Token, uint64) {
				tokenizeCalls.Add(1)
				return base.Tokenize(line, state, dst)
			})
			lang.Tokenizer = editor.HighlighterFunc(func(text editor.Snapshot, _ func()) editor.Highlighter {
				h := &markdownHighlighter{
					Highlighter: editor.NewTokenHighlighter(counting, text),
					cacheEpoch:  1,
					dirtyAfter:  1,
				}
				h.rebuild(text)
				return h
			})
			d.state.Buffer.SetLanguage(&lang)

			tt := ui.NewTester(func() { d.View(false).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 900, 600)
			if err := d.SelectUTF16(len(tc.body), len(tc.body)); err != nil {
				t.Fatal(err)
			}
			for range 5 {
				tt.Frame()
			}
			tokenizeCalls.Store(0)

			tt.Key(0, ui.KeyEnter)
			tt.Frame()

			if got := tokenizeCalls.Load(); got > 50 {
				t.Fatalf("markdownFenced fell back to scanning from line 0 (%d Tokenize calls), want <= 50", got)
			}
			want := tc.body + "\n"
			if tc.wantContinue {
				want = tc.body + "\n- "
			}
			if got := d.Source(); got != want {
				t.Fatalf("Enter result suffix = %q, want %q", got[len(tc.body):], want[len(tc.body):])
			}
		})
	}
}
