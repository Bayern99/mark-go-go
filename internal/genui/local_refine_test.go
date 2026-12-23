package genui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeStatementBase(t *testing.T, request string, statements []string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "doc.md.genui.json")
	raw, err := json.Marshal(map[string]any{
		"version":  3,
		"language": StatementLanguage,
		"request":  request,
		"sources":  map[string]any{"overview": map[string]any{"heading": "Overview", "occurrence": 1}},
		"a2ui": []map[string]any{{
			"version": "1.0",
			"createSurface": map[string]any{
				"surfaceId":  "view",
				"catalogId":  StatementCatalogID,
				"components": statements,
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func refineUpdateJSON(statements ...string) string {
	raw, _ := json.Marshal(map[string]any{
		"sources": map[string]any{"overview": map[string]any{"heading": "Overview", "occurrence": 1}},
		"a2ui": []map[string]any{{
			"version": "1.0",
			"updateComponents": map[string]any{
				"surfaceId":  "view",
				"components": statements,
			},
		}},
	})
	return string(raw)
}

func TestRefinePromptAsksForALocalAdjustmentRatherThanAChangedDocument(t *testing.T) {
	path := writeStatementBase(t, "Compare the options", []string{`root = Col([lead])`, `lead = Source(["overview"], [Text("Old")])`})
	base, err := ReadBaseView(path, []string{"lead"})
	if err != nil {
		t.Fatal(err)
	}
	refine := GenerationPrompt(GenerateRequest{
		Text: "# Overview\n", Mode: "update", Language: StatementLanguage, Format: "FORMAT",
		Reason: UpdateRefine, Request: "Compare the options", Instruction: "Split the construction fees",
		Conditions: `$budget=17000`, ReplaceIDs: []string{"lead"},
	}, base, "/tmp/x")
	for _, want := range []string{"The reader asked to adjust part of this view", "Split the construction fees", "<instruction>", "<conditions>", "$budget=17000", "Compare the options"} {
		if !strings.Contains(refine, want) {
			t.Errorf("refine prompt lacks %q", want)
		}
	}
	if strings.Contains(refine, "The document changed since its view was made") {
		t.Error("refine prompt still says the document changed")
	}
	refresh := GenerationPrompt(GenerateRequest{
		Text: "# Overview\n", Mode: "update", Language: StatementLanguage, Format: "FORMAT",
		Reason: UpdateRefresh, Request: "Compare the options", ReplaceIDs: []string{"lead"},
	}, base, "/tmp/x")
	if !strings.Contains(refresh, "The document changed since its view was made") {
		t.Error("refresh prompt lost the changed-document wording")
	}
	if strings.Contains(refresh, "<instruction>") {
		t.Error("refresh prompt treated the page request as a one-shot instruction")
	}
}

func TestALocalRefineKeepsTheSavedPageRequest(t *testing.T) {
	path := writeStatementBase(t, "Compare the options", []string{`root = Col([lead, tail])`, `lead = Source(["overview"], [Text("Old")])`, `tail = Text("Stays")`})
	runner := &fakeRunner{write: true, out: refineUpdateJSON(`lead = Source(["overview"], [Text("Split fees")])`), result: TurnResult{Model: "fake-model"}}
	orch := orchestratorFor(t, runner, GenerateRequest{
		Text: "# Overview\n\nBody.\n", Mode: "update", Language: StatementLanguage,
		Reason: UpdateRefine, Request: "Compare the options", Instruction: "Split the fees", ReplaceIDs: []string{"lead"},
	}, path, nil)
	if err := orch.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Request string `json:"request"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if view.Request != "Compare the options" {
		t.Fatalf("saved request = %q, want the original page request", view.Request)
	}
	if strings.Contains(string(raw), "Split the fees") {
		t.Fatal("the one-shot instruction was written into the view file")
	}
	if !strings.Contains(string(raw), "Split fees") || !strings.Contains(string(raw), `tail = Text(\"Stays\")`) {
		t.Fatalf("merged view = %s", raw)
	}
}

func TestALocalPatchRejectsUnchangedTargetsTamperingAndUnusedAdditions(t *testing.T) {
	statements := []string{`root = Col([lead, tail])`, `lead = Source(["overview"], [Text("Old")])`, `tail = Text("Stays")`}
	cases := []struct {
		name, out, want string
	}{
		{"unchanged target", refineUpdateJSON(`lead = Source(["overview"], [Text("Old")])`), "did not change the selected block"},
		{"missing target", refineUpdateJSON(`extra = Text("Nope")`), "did not change the selected block"},
		{"tampered neighbour", refineUpdateJSON(`lead = Source(["overview"], [Text("New")])`, `tail = Text("Changed")`), "was not asked to replace"},
		{"unused addition", refineUpdateJSON(`lead = Source(["overview"], [Text("New")])`, `orphan = Text("Loose")`), "does not use"},
		{"changed source heading", `{"sources":{"overview":{"heading":"Other","occurrence":1}},"a2ui":[{"version":"1.0","updateComponents":{"surfaceId":"view","components":["lead = Source([\"overview\"], [Text(\"New\")])"]}}]}`, "differs from the view's"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeStatementBase(t, "Compare the options", statements)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			runner := &fakeRunner{write: true, out: tc.out, result: TurnResult{Model: "fake-model"}}
			orch := orchestratorFor(t, runner, GenerateRequest{
				Text: "# Overview\n", Mode: "update", Language: StatementLanguage,
				Reason: UpdateRefine, Request: "Compare the options", Instruction: "Adjust", ReplaceIDs: []string{"lead"},
			}, path, nil)
			err = orch.Run(context.Background(), nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(before) {
				t.Fatal("a rejected patch replaced the view file")
			}
		})
	}
}

func TestARefreshMayRewriteOnlyTheStatementsItNeeds(t *testing.T) {
	path := writeStatementBase(t, "Compare the options", []string{`root = Col([lead, tail])`, `lead = Source(["overview"], [Text("Old")])`, `tail = Source(["overview"], [Text("Also old")])`})
	runner := &fakeRunner{write: true, out: refineUpdateJSON(`lead = Source(["overview"], [Text("New")])`), result: TurnResult{Model: "fake-model"}}
	orch := orchestratorFor(t, runner, GenerateRequest{
		Text: "# Overview\n", Mode: "update", Language: StatementLanguage,
		Reason: UpdateRefresh, Request: "Keep this draft", ReplaceIDs: []string{"lead", "tail"},
	}, path, nil)
	if err := orch.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `Text(\"New\")`) || !strings.Contains(string(raw), `tail = Source([\"overview\"], [Text(\"Also old\")])`) {
		t.Fatalf("refresh did not keep the unwritten statement: %s", raw)
	}
}

func TestARefreshKeepsTheSavedPageRequest(t *testing.T) {
	path := writeStatementBase(t, "Compare the options", []string{`root = Col([lead, tail])`, `lead = Source(["overview"], [Text("Old")])`, `tail = Text("Stays")`})
	runner := &fakeRunner{write: true, out: refineUpdateJSON(`lead = Source(["overview"], [Text("New")])`), result: TurnResult{Model: "fake-model"}}
	orch := orchestratorFor(t, runner, GenerateRequest{
		Text: "# Overview\n", Mode: "update", Language: StatementLanguage,
		Reason: UpdateRefresh, Request: "Keep this draft", ReplaceIDs: []string{"lead"},
	}, path, nil)
	if err := orch.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Request string `json:"request"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if view.Request != "Compare the options" {
		t.Fatalf("saved request = %q, want the original page request", view.Request)
	}
}
