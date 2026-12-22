package genui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUITracerRecordsPostCommitReaderActionsAndRejectsRawTextOrPaths(t *testing.T) {
	root := t.TempDir()
	base := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	offset := time.Duration(0)
	tracer, err := NewUITracer(root, func() time.Time { return base.Add(offset) })
	if err != nil {
		t.Fatal(err)
	}

	if _, err := tracer.StartRun("doc-1", "run-a2", "/Users/secret/report.md", base); err == nil {
		t.Fatal("expected file path in testId to be rejected")
	}
	if _, err := tracer.StartRun("doc-1", "run-a2", "原文内容泄露", base); err == nil {
		t.Fatal("expected raw non-token text in testId to be rejected")
	}

	run, err := tracer.StartRun("doc-1", "run-a2-01", "a2", base)
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Record(UIEvent{Event: "request"}); err != nil {
		t.Fatal(err)
	}
	offset = 180 * time.Millisecond
	if err := run.Record(UIEvent{Event: "file"}); err != nil {
		t.Fatal(err)
	}
	offset = 210 * time.Millisecond
	if err := tracer.Record("doc-1", UIEvent{Event: "answer", Verdict: "preview"}); err != nil {
		t.Fatal(err)
	}
	offset = 340 * time.Millisecond
	if err := tracer.Record("doc-1", UIEvent{Event: "action", Verdict: "preview"}); err != nil {
		t.Fatal(err)
	}
	offset = 620 * time.Millisecond
	if err := tracer.Record("doc-1", UIEvent{Event: "commit", Verdict: "ok"}); err != nil {
		t.Fatal(err)
	}
	if err := tracer.Record("doc-1", UIEvent{Event: "retained", Verdict: "retained"}); err != nil {
		t.Fatal(err)
	}
	offset = 1450 * time.Millisecond
	if err := tracer.Record("doc-1", UIEvent{Event: "action", Verdict: "committed"}); err != nil {
		t.Fatal(err)
	}
	offset = 1900 * time.Millisecond
	if err := tracer.Record("doc-1", UIEvent{Event: "verified", Verdict: "pass"}); err != nil {
		t.Fatal(err)
	}

	tracePath := filepath.Join(root, "runs", "run-a2-01", "ui.jsonl")
	beforeRejected, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range []UIEvent{
		{Event: "preview.unknown"},
		{Event: "action", Verdict: "/tmp/path.md"},
		{Event: "action", Verdict: "秘密原文内容"},
		{Event: "user typed prompt", Verdict: "ok"},
		{Event: "commit", Verdict: "pass"},
	} {
		if err := tracer.Record("doc-1", ev); err == nil {
			t.Fatalf("expected unsafe or unknown event %+v to be rejected", ev)
		}
	}

	raw, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(beforeRejected) {
		t.Fatalf("rejected events changed ui.jsonl:\nbefore:\n%s\nafter:\n%s", beforeRejected, raw)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 8 {
		t.Fatalf("got %d trace lines, want 8:\n%s", len(lines), string(raw))
	}
	wantEvents := []string{"request", "file", "answer", "action", "commit", "retained", "action", "verified"}
	wantElapsed := []float64{0, 180, 210, 340, 620, 620, 1450, 1900}
	for i, line := range lines {
		var fields map[string]any
		if err := json.Unmarshal([]byte(line), &fields); err != nil {
			t.Fatal(err)
		}
		for key := range fields {
			switch key {
			case "runId", "testId", "event", "elapsedMs", "verdict":
			default:
				t.Fatalf("unexpected field %q in UI trace record: %s", key, line)
			}
		}
		var rec UITraceRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		if rec.RunID != "run-a2-01" || rec.TestID != "a2" || rec.Event != wantEvents[i] || rec.ElapsedMs != wantElapsed[i] {
			t.Fatalf("line %d = %+v, want event=%s elapsedMs=%v", i, rec, wantEvents[i], wantElapsed[i])
		}
	}
}

func TestUITracerRejectsUnsafeRunAndTestIDs(t *testing.T) {
	tracer, err := NewUITracer(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	for _, id := range []string{"secret.md", "folder/secret", `folder\secret`, "secret id", "secret\tid", "原文内容泄露"} {
		if ValidUITraceID(id) {
			t.Errorf("ValidUITraceID(%q) = true", id)
		}
		if _, err := tracer.StartRun("doc-1", id, "a2", started); err == nil {
			t.Errorf("expected unsafe runId %q to be rejected", id)
		}
		if _, err := tracer.StartRun("doc-1", "run-a2", id, started); err == nil {
			t.Errorf("expected unsafe testId %q to be rejected", id)
		}
	}
	for _, id := range []string{"a2", "run-a2-01", "A_2"} {
		if !ValidUITraceID(id) {
			t.Errorf("ValidUITraceID(%q) = false", id)
		}
	}
}

func TestUITracerUnbindsDocumentOnNilAndRefusesDuplicateRunID(t *testing.T) {
	root := t.TempDir()
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	tracer, err := NewUITracer(root, func() time.Time { return base })
	if err != nil {
		t.Fatal(err)
	}
	run, err := tracer.StartRun("doc-1", "run-exclusive", "a2", base)
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Record(UIEvent{Event: "request"}); err != nil {
		t.Fatal(err)
	}
	if _, err := tracer.StartRun("doc-2", "run-exclusive", "b2", base); err == nil {
		t.Fatal("expected duplicate runId to be rejected")
	}
	tracer.BindDocument("doc-1", nil)
	if err := tracer.Record("doc-1", UIEvent{Event: "abandon", Verdict: "cancelled"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "runs", "run-exclusive", "ui.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected unbound document events to be ignored, got %d lines:\n%s", len(lines), string(raw))
	}
}
