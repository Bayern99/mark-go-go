package pigenui

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/genui"
)

func TestRunGenerationForwardsPreviewObservations(t *testing.T) {
	const sourceText = "# 私密标题\n\n秘密原文内容不应进入观察事件。\n"
	const promptText = "读者的私密生成请求"
	const candidate = `{"sources":{},"a2ui":[{"version":"1.0","createSurface":{"surfaceId":"view","catalogId":"markgogo.dev:genui/v3","components":["root = Text(\"秘密视图内容\")"]}}]}`
	logPath := filepath.Join(t.TempDir(), "fixture.log")
	cfg := testConfig(t, logPath)
	cfg.Env = append(cfg.Env, "MGO_FIXTURE_OUT="+candidate)
	cfg.Validate = func(context.Context, []byte) error { return nil }
	type observation struct {
		event   string
		payload any
	}
	var mu sync.Mutex
	var observed []observation
	cfg.Observe = func(event string, payload any) {
		mu.Lock()
		observed = append(observed, observation{event: event, payload: payload})
		mu.Unlock()
	}
	viewPath := filepath.Join(t.TempDir(), "private.md.genui.json")
	err := RunGeneration(t.Context(), cfg, genui.GenerateRequest{
		Text: sourceText, Request: promptText, Mode: "full", Language: genui.StatementLanguage,
	}, viewPath, nil)
	if err != nil {
		t.Fatalf("RunGeneration: %v", err)
	}
	mu.Lock()
	events := append([]observation(nil), observed...)
	mu.Unlock()
	var names []string
	for _, event := range events {
		names = append(names, event.event)
	}
	for _, want := range []string{"preview.file", "preview.chunk", "validation.start", "validation.result"} {
		if !slices.Contains(names, want) {
			t.Errorf("observed events = %v, want %s", names, want)
		}
	}
	for _, event := range events {
		encoded, err := json.Marshal(event.payload)
		if err != nil {
			t.Fatalf("marshal %s payload: %v", event.event, err)
		}
		for _, forbidden := range []string{sourceText, "秘密原文内容", promptText, "秘密视图内容", viewPath, filepath.Dir(viewPath)} {
			if strings.Contains(string(encoded), forbidden) {
				t.Errorf("%s payload leaked %q: %s", event.event, forbidden, encoded)
			}
		}
		var key string
		switch event.event {
		case "preview.file":
			key = "bytes"
		case "preview.chunk":
			key = "statements"
		default:
			continue
		}
		fields, ok := event.payload.(map[string]any)
		if !ok || len(fields) != 1 {
			t.Errorf("%s payload = %#v, want one numeric field", event.event, event.payload)
			continue
		}
		value, ok := fields[key].(int)
		if !ok || value <= 0 {
			t.Errorf("%s payload = %#v, want positive %s count", event.event, event.payload, key)
		}
	}
}
