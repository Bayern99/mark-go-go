package nativegenui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestStreamingPreviewTypeChangeResetsReaderEditBeforeCommit(t *testing.T) {
	traceRoot := t.TempDir()
	base := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	tracer, err := genui.NewUITracer(traceRoot, func() time.Time { return base })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tracer.StartRun("typed-stream", "typed-stream", "preview-session", base); err != nil {
		t.Fatal(err)
	}

	v := &documentView{loaded: true}
	v.index(a2Document)
	p := &panel{
		win:   testWindow(),
		views: map[string]*documentView{"typed-stream": v},
		observeGenUI: func(docID string, ev genui.UIEvent) {
			if err := tracer.Record(docID, ev); err != nil {
				t.Fatalf("recording UI event %+v: %v", ev, err)
			}
		},
	}
	doc := workspace.DocumentInfo{ID: "typed-stream", Name: "typed-stream.md", Path: "typed-stream.md"}
	app := ui.NewTester(func() {
		p.drawReader(v, doc, a2Document, v.run.active())
	}, 640, 480)
	app.Frame()
	v.run.start(func() {})

	first := []string{
		`root = Col([choice, current])`,
		`$x = 3`,
		`choice = Card([SegmentedControl($x, [{value:3,label:"Three"},{value:5,label:"Five"}], true)])`,
		`current = Text("Value " + $x)`,
	}
	preview := genui.StatementPreview{Sources: a2Sources, Statements: first}
	v.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Preview: &preview})
	app.Frame()
	app.Frame()
	if err := app.Click("Five"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	if got, _ := v.reader().session.Get("$x"); got != float64(5) {
		t.Fatalf("reader edit = %#v, want 5", got)
	}

	second := slices.Concat(first, []string{`$x = "fresh"`})
	preview = genui.StatementPreview{Sources: a2Sources, Statements: second}
	v.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Preview: &preview})
	app.Frame()
	app.Frame()

	if got, _ := v.reader().session.Get("$x"); got != "fresh" {
		t.Fatalf("value after streamed number-to-string declaration = %#v, want fresh", got)
	}
	notice := "This value was reset because its type changed."
	texts := app.Texts()
	optionAt, noticeAt, valueAt := -1, -1, -1
	for i, text := range texts {
		switch text {
		case "Five":
			optionAt = i
		case notice:
			noticeAt = i
		case "Value fresh":
			valueAt = i
		}
	}
	if optionAt < 0 || noticeAt < 0 || valueAt < 0 || !(optionAt < noticeAt && noticeAt < valueAt) {
		t.Fatalf("type reset did not render next to the control: option=%d notice=%d value=%d texts=%v", optionAt, noticeAt, valueAt, texts)
	}

	if err := app.Click("Five"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	committed := slices.Concat(second, []string{`$x = 7`})
	commitPreviewHandoff(t, v, p, app, "typed-stream", a2Document, a2Sources, committed)
	if got, _ := v.reader().session.Get("$x"); got != float64(7) {
		t.Fatalf("value after final numeric declaration = %#v, want 7", got)
	}
	rawTrace, err := os.ReadFile(filepath.Join(traceRoot, "runs", "typed-stream", "ui.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var retained []string
	for _, line := range strings.Split(strings.TrimSpace(string(rawTrace)), "\n") {
		var rec genui.UITraceRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		if rec.Event == "retained" {
			retained = append(retained, rec.Event+":"+rec.Verdict)
		}
	}
	if !slices.Contains(retained, "retained:reset") && !slices.Contains(retained, "retained:partial") {
		t.Fatalf("retained events = %v, want reset or partial; trace:\n%s", retained, rawTrace)
	}
}

func TestStreamingPreviewEmptyTreeDoesNotMutateReaderSession(t *testing.T) {
	first := []string{
		`root = Col([choice, current])`,
		`$x = 3`,
		`$untouched = "before"`,
		`choice = SegmentedControl($x, [{value:3,label:"Three"},{value:5,label:"Five"}], true)`,
		`current = Text("Value " + $x + "; default " + $untouched)`,
	}
	v, _, app := startPreviewHandoff(t, "empty-tree", a2Document, a2Sources, first)
	if err := app.Click("Five"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	app.Frame()
	readerSession := v.reader().session

	second := slices.Concat(first, []string{`$x = "after"`, `$untouched = "after"`, `root = $x`})
	preview := genui.StatementPreview{Sources: a2Sources, Statements: second}
	v.progressed(genui.GenerateProgress{Phase: genui.PhaseWriting, Preview: &preview})
	app.Frame()
	app.Frame()

	if got, _ := readerSession.Get("$x"); got != float64(5) {
		t.Fatalf("empty-tree frame changed reader edit to %#v, want 5", got)
	}
	if got, _ := readerSession.Get("$untouched"); got != "before" {
		t.Fatalf("empty-tree frame changed existing session default to %#v, want before", got)
	}
	if v.preview != nil {
		t.Fatal("empty-tree frame left a preview mounted")
	}
}
