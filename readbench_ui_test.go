//go:build readbench

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/acp"
	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

func TestConfigureReadBenchContinuesRecordingUIEventsAfterRunEnd(t *testing.T) {
	root := t.TempDir()
	t.Setenv("MARKGOGO_READBENCH_DIR", root)
	active := `{"runId":"rb-a2-001","testId":"a2","condition":"candidate"}`
	if err := os.WriteFile(filepath.Join(root, "active.json"), []byte(active), 0o600); err != nil {
		t.Fatal(err)
	}
	host := workspace.NewService()
	t.Cleanup(host.CloseAgentCache)
	prepare, _ := configureReadBenchHooks(host)
	if prepare == nil {
		t.Fatal("expected ReadBench hooks when MARKGOGO_READBENCH_DIR is set")
	}

	docDir := t.TempDir()
	docPath := filepath.Join(docDir, "sample.md")
	job := acp.GenerationJob{
		Req: genui.GenerateRequest{
			Text:     "# 汇总\n\n秘密原文内容不应出现在界面事件中。\n",
			Mode:     "full",
			Request:  "用户的私密提问草稿",
			Language: genui.StatementLanguage,
		},
		Backend:      genui.BackendCodex,
		AgentCommand: os.Args[0],
		ViewPath:     genui.ViewPath(docPath),
		Now:          time.Now,
		Validate:     func(context.Context, []byte) error { return nil },
		Env:          append(os.Environ(), readBenchFakeAgentEnv+"=1"),
	}
	prepare("doc-1", &job)
	if err := acp.RunGeneration(t.Context(), job, nil); err != nil {
		t.Fatalf("RunGeneration with fake agent: %v", err)
	}

	host.ObserveGenUI("doc-1", genui.UIEvent{Event: "commit", Verdict: "ok"})
	host.ObserveGenUI("doc-1", genui.UIEvent{Event: "retained", Verdict: "retained"})
	host.ObserveGenUI("doc-1", genui.UIEvent{Event: "action", Verdict: "committed"})
	host.ObserveGenUI("doc-1", genui.UIEvent{Event: "verified", Verdict: "pass"})

	appRaw, err := os.ReadFile(filepath.Join(root, "runs", "rb-a2-001", "app.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(appRaw), `"event":"run.end"`) {
		t.Fatalf("app.jsonl missing run.end:\n%s", string(appRaw))
	}
	if strings.Contains(string(appRaw), `"event":"verified"`) {
		t.Fatalf("app.jsonl remained open after run.end:\n%s", string(appRaw))
	}

	uiRaw, err := os.ReadFile(filepath.Join(root, "runs", "rb-a2-001", "ui.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	uiText := string(uiRaw)
	for _, forbidden := range []string{"秘密原文内容", "用户的私密提问草稿", "秘密视图内容", "out.json", docPath, docDir} {
		if strings.Contains(uiText, forbidden) {
			t.Fatalf("ui.jsonl leaked %q:\n%s", forbidden, uiText)
		}
	}
	lines := strings.Split(strings.TrimSpace(uiText), "\n")
	if len(lines) != 7 {
		t.Fatalf("expected request + preview + 4 post-run.end UI events, got %d:\n%s", len(lines), uiText)
	}
	var gotEvents []string
	for _, line := range lines {
		var rec genui.UITraceRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		if rec.RunID != "rb-a2-001" || rec.TestID != "a2" {
			t.Fatalf("unexpected run metadata in %+v", rec)
		}
		gotEvents = append(gotEvents, rec.Event)
	}
	want := []string{"request", "file", "chunk", "commit", "retained", "action", "verified"}
	if strings.Join(gotEvents, ",") != strings.Join(want, ",") {
		t.Fatalf("UI events = %v, want %v", gotEvents, want)
	}

	if err := os.Remove(filepath.Join(root, "active.json")); err != nil {
		t.Fatal(err)
	}
	untracedJob := job
	prepare("doc-1", &untracedJob)
	host.ObserveGenUI("doc-1", genui.UIEvent{Event: "abandon", Verdict: "cancelled"})

	afterRaw, err := os.ReadFile(filepath.Join(root, "runs", "rb-a2-001", "ui.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterRaw) != uiText {
		t.Fatalf("untraced follow-up generation polluted previous run ui.jsonl:\n%s", string(afterRaw))
	}
}

const readBenchFakeAgentEnv = "MARKGOGO_READBENCH_FAKE_AGENT"

const readBenchFakeCandidate = `{"sources":{},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":["root = Text(\"秘密视图内容\")"]}}]}`

func TestMain(m *testing.M) {
	if os.Getenv(readBenchFakeAgentEnv) == "1" {
		runReadBenchFakeAgent()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runReadBenchFakeAgent() {
	cwd := ""
	encoder := json.NewEncoder(os.Stdout)
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var request struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &request) != nil || request.ID == nil {
			continue
		}
		result := map[string]any{}
		switch request.Method {
		case "initialize":
			result["protocolVersion"] = 1
			result["agentCapabilities"] = map[string]any{}
			result["authMethods"] = []any{}
		case "session/new":
			var params struct {
				CWD string `json:"cwd"`
			}
			_ = json.Unmarshal(request.Params, &params)
			cwd = params.CWD
			result["sessionId"] = "readbench-ui"
			result["modes"] = []any{}
			result["models"] = []any{}
			result["configOptions"] = []any{}
		case "session/prompt":
			if err := os.WriteFile(filepath.Join(cwd, "out.json"), []byte(readBenchFakeCandidate), 0o600); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			result["stopReason"] = "end_turn"
			result["usage"] = map[string]any{}
		}
		if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": *request.ID, "result": result}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
