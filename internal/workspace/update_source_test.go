package workspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
)

const updateSourceDoc = "# Overview\n\nOriginal overview.\n\n# Other\n\nKeep this.\n"

func writeUpdateSourceView(t *testing.T, docPath string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"version":  3,
		"language": genui.StatementLanguage,
		"request":  "Compare the sections",
		"sources": map[string]any{
			"overview": map[string]any{"heading": "Overview", "occurrence": 1},
			"other":    map[string]any{"heading": "Other", "occurrence": 1},
		},
		"a2ui": []map[string]any{{
			"version": "1.0",
			"createSurface": map[string]any{
				"surfaceId": "view",
				"catalogId": genui.StatementCatalogID,
				"components": []string{
					`root = Col([lead, tail])`,
					`lead = Source(["overview"], [Text("Old")])`,
					`tail = Source(["other"], [Text("Stay")])`,
				},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(genui.ViewPath(docPath), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestUpdateSourceCheckIgnoresNotesAndUnrelatedSections(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(docPath, []byte(updateSourceDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	writeUpdateSourceView(t, docPath)
	req := genui.GenerateRequest{
		Text: updateSourceDoc, Mode: "update", ReplaceIDs: []string{"lead"},
		Sections: GenerationSections(updateSourceDoc),
	}
	session := &docSession{textFn: func() string { return updateSourceDoc }}
	if updateSourcesChanged(session, req, genui.ViewPath(docPath)) {
		t.Fatal("an unchanged document was treated as a source conflict")
	}
	session.textFn = func() string {
		return strings.Replace(updateSourceDoc, "Original overview.", "Original overview.\n\n<!-- note: a reader note -->", 1)
	}
	if updateSourcesChanged(session, req, genui.ViewPath(docPath)) {
		t.Fatal("adding a reader note was treated as a source conflict")
	}
	session.textFn = func() string {
		return strings.Replace(updateSourceDoc, "Keep this.", "Keep this, edited.", 1)
	}
	if updateSourcesChanged(session, req, genui.ViewPath(docPath)) {
		t.Fatal("editing an unrelated section was treated as a source conflict")
	}
	session.textFn = func() string {
		return strings.Replace(updateSourceDoc, "Original overview.", "Changed overview.", 1)
	}
	if !updateSourcesChanged(session, req, genui.ViewPath(docPath)) {
		t.Fatal("editing the replaced source section was not treated as a conflict")
	}
	empty := &docSession{}
	if updateSourcesChanged(empty, req, genui.ViewPath(docPath)) {
		t.Fatal("a session without document text reported a source conflict")
	}
}

const piUpdateRPCScript = `#!/bin/sh
printf '{"type":"extension_ui_request","id":"status","method":"setStatus","statusKey":"mgo-guard","statusText":"ready:%s:%s"}\n' "$MGO_GUARD_VERSION" "$MGO_GUARD_TOKEN"
while IFS= read -r line; do
  id=$(printf '%s' "$line" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
  case "$line" in
    *'"type":"set_model"'*)
      printf '{"type":"response","id":"%s","command":"set_model","success":true,"data":{"id":"claude-sonnet-4-5"}}\n' "$id" ;;
    *'"type":"get_available_thinking_levels"'*)
      printf '{"type":"response","id":"%s","command":"get_available_thinking_levels","success":true,"data":{"levels":["off","low","high"]}}\n' "$id" ;;
    *'"type":"set_thinking_level"'*)
      printf '{"type":"response","id":"%s","command":"set_thinking_level","success":true}\n' "$id" ;;
    *'"type":"prompt"'*)
      printf '{"type":"response","id":"%s","command":"prompt","success":true,"data":{"disposition":"started"}}\n' "$id"
      cat > out.json <<'JSON'
{"sources":{"overview":{"heading":"Overview","occurrence":1}},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["lead = Source([\"overview\"], [Text(\"New\")])"]}}]}
JSON
      printf '{"type":"tool_execution_start","toolCallId":"c1","toolName":"read","args":{"path":"source.md"}}\n'
      printf '{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"Wrote it."}],"stopReason":"stop"}}\n'
      printf '{"type":"agent_settled","aborted":false}\n' ;;
  esac
done
`

func runUpdateAgainstCurrentText(t *testing.T, current string) (error, []byte, []byte) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
	bin := t.TempDir()
	writePiScript(t, bin, piUpdateRPCScript)
	putPiOnPath(t, bin)
	dir := t.TempDir()
	docPath := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(docPath, []byte(updateSourceDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	before := writeUpdateSourceView(t, docPath)
	h := &Service{settings: piSettings(t, "pi")}
	session := hostSession(t, h, "doc-1", docPath)
	session.textFn = func() string { return current }
	done := <-h.StartGeneration(context.Background(), session.id, genui.GenerateRequest{
		Text: updateSourceDoc, Mode: "update", Language: genui.StatementLanguage, Format: "a2ui",
		Reason: genui.UpdateRefine, Instruction: "Rewrite the overview", ReplaceIDs: []string{"lead"},
		Sections: GenerationSections(updateSourceDoc),
	}, func(genui.GenerateProgress) error { return nil })
	after, err := os.ReadFile(genui.ViewPath(docPath))
	if err != nil {
		t.Fatal(err)
	}
	return done, before, after
}

func TestUpdateWriteRejectsAChangedSourceSectionAndKeepsTheSidecar(t *testing.T) {
	err, before, after := runUpdateAgainstCurrentText(t, strings.Replace(updateSourceDoc, "Original overview.", "Changed overview.", 1))
	if err == nil {
		t.Fatal("an update wrote the sidecar after the source section changed")
	}
	failure := genui.FailureOf(err)
	if failure.Kind != genui.FailAgentError || !strings.Contains(failure.Message, "document changed") {
		t.Fatalf("failure = %+v, want an agent-error source conflict", failure)
	}
	if string(after) != string(before) {
		t.Fatal("a rejected update replaced the sidecar")
	}
}

func TestUpdateWriteAllowsANoteOrAnUnrelatedSectionEdit(t *testing.T) {
	for _, current := range []string{
		strings.Replace(updateSourceDoc, "Original overview.", "Original overview.\n\n<!-- note: a reader note -->", 1),
		strings.Replace(updateSourceDoc, "Keep this.", "Keep this, edited.", 1),
	} {
		err, before, after := runUpdateAgainstCurrentText(t, current)
		if err != nil {
			t.Fatalf("update failed after a safe edit: %v", err)
		}
		if string(after) == string(before) || !strings.Contains(string(after), "New") {
			t.Fatalf("safe edit did not write the sidecar: %s", after)
		}
	}
}
