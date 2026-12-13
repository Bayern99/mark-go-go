package nativefeynman

import (
	"testing"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
)

func TestConnectionTransitions(t *testing.T) {
	for _, tc := range []struct {
		from connectionStatus
		want [7]connectionStatus
	}{
		{statusOffline, [7]connectionStatus{statusQueued, statusOffline, statusOffline, statusOffline, statusOffline, statusOffline, statusOffline}},
		{statusQueued, [7]connectionStatus{statusQueued, statusConnecting, statusQueued, statusQueued, statusQueued, statusQueued, statusOffline}},
		{statusConnecting, [7]connectionStatus{statusConnecting, statusConnecting, statusReady, statusConnecting, statusWorking, statusConnecting, statusOffline}},
		{statusReady, [7]connectionStatus{statusReady, statusReady, statusReady, statusConnecting, statusWorking, statusReady, statusOffline}},
		{statusWorking, [7]connectionStatus{statusWorking, statusWorking, statusWorking, statusWorking, statusWorking, statusReady, statusOffline}},
	} {
		t.Run(string(tc.from), func(t *testing.T) {
			for column, event := range []connectionEvent{connectionRequested, connectionStarted, connectionEstablished, conversationSelected, turnStarted, turnFinished, connectionLost} {
				pane := newPaneState("/workspace")
				pane.status = tc.from
				pane.transition(event)
				if got := pane.status; got != tc.want[column] {
					t.Errorf("event %d produced %s, want %s", event, got, tc.want[column])
				}
			}
		})
	}
}

func TestAssistantUpdatesStreamIntoOneMessageAndSettleTheTurn(t *testing.T) {
	state := newPaneState("/workspace")
	state.status = statusReady
	state.receive(feynman.ResearchUpdate{Root: "/workspace", Kind: "progress", EventType: "agent_start", Text: "Working…"})
	state.receive(feynman.ResearchUpdate{Root: "/workspace", Kind: "assistant", MessageID: "response-1", Text: "A stream "})
	state.receive(feynman.ResearchUpdate{Root: "/workspace", Kind: "assistant", MessageID: "response-1", Text: "continues."})
	state.receive(feynman.ResearchUpdate{Root: "/workspace", Kind: "agentSettled"})

	if state.status != statusReady {
		t.Fatalf("status = %q, want ready", state.status)
	}
	if len(state.messages) != 1 || state.messages[0].text != "A stream continues." {
		t.Fatalf("messages = %#v", state.messages)
	}
}

func TestPaneStateIgnoresUpdatesForAnotherWorkspace(t *testing.T) {
	state := newPaneState("/workspace/one")
	state.receive(feynman.ResearchUpdate{Root: "/workspace/two", Kind: "assistant", MessageID: "other", Text: "private"})
	if len(state.messages) != 0 {
		t.Fatalf("other workspace update reached the pane: %#v", state.messages)
	}
}

func TestFailedPromptRestoresOldPromptOnlyWhenNothingNewWasTyped(t *testing.T) {
	state := newPaneState("/workspace")
	state.draft = "a newer question"
	state.sources = []string{"/workspace/new.md"}

	state.restoreDraft("the failed prompt", []string{"/workspace/old.md"})

	if state.draft != "a newer question" {
		t.Fatalf("draft = %q, want the newer typed input preserved", state.draft)
	}
	if len(state.sources) != 1 || state.sources[0] != "/workspace/new.md" {
		t.Fatalf("sources = %#v, want intervening draft sources kept clean", state.sources)
	}
	if state.failedDraft != "the failed prompt" || !containsSource(state.failedSources, "/workspace/old.md") {
		t.Fatalf("failed submission = %q %#v, want failed prompt and old source preserved separately", state.failedDraft, state.failedSources)
	}

	state.draft = ""
	state.sources = nil
	state.restoreDraft("the failed prompt", []string{"/workspace/old.md"})
	if state.draft != "the failed prompt" {
		t.Fatalf("draft = %q, want the failed prompt restored into an empty composer", state.draft)
	}
	if !containsSource(state.sources, "/workspace/old.md") {
		t.Fatalf("sources = %#v, want failed attachments restored", state.sources)
	}
}

func TestSettledAndDisconnectedSessionsReconcilePendingSteps(t *testing.T) {
	for _, tc := range []struct {
		name   string
		update feynman.ResearchUpdate
		want   string
	}{
		{name: "abort", update: feynman.ResearchUpdate{Root: "/workspace", Kind: "agentSettled", Aborted: true}, want: "cancelled"},
		{name: "settled", update: feynman.ResearchUpdate{Root: "/workspace", Kind: "agentSettled"}, want: "interrupted"},
		{name: "disconnect", update: feynman.ResearchUpdate{Root: "/workspace", Kind: "error", Text: "disconnected"}, want: "interrupted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := newPaneState("/workspace")
			state.messages = []message{
				{kind: "tool", tool: feynman.ResearchTool{ToolCallID: "pending", Status: "in_progress"}},
				{kind: "tool", tool: feynman.ResearchTool{ToolCallID: "done", Status: "completed"}},
				{kind: "plan", steps: []feynman.ResearchPlanEntry{{Content: "Wait", Status: "pending"}, {Content: "Done", Status: "completed"}}},
			}
			state.receive(tc.update)
			if got := state.messages[0].tool.Status; got != tc.want {
				t.Fatalf("pending tool status = %q, want %q", got, tc.want)
			}
			if got := state.messages[1].tool.Status; got != "completed" {
				t.Fatalf("completed tool changed to %q", got)
			}
			if got := state.messages[2].steps[0].Status; got != tc.want {
				t.Fatalf("pending plan status = %q, want %q", got, tc.want)
			}
			if got := state.messages[2].steps[1].Status; got != "completed" {
				t.Fatalf("completed plan step changed to %q", got)
			}
		})
	}
}

func containsSource(sources []string, target string) bool {
	for _, source := range sources {
		if source == target {
			return true
		}
	}
	return false
}

func TestResetConversationPreservesDraftAndClearsSources(t *testing.T) {
	state := newPaneState("/workspace")
	state.messages = []message{{kind: "assistant", messageID: "m1", text: "prior"}}
	state.sources = []string{"/workspace/attached.md"}
	state.draft = "unsent prompt across reconnect"
	state.permission = &feynman.ResearchUpdate{Root: "/workspace", RequestID: "req-1"}

	state.receive(feynman.ResearchUpdate{Root: "/workspace", Kind: "reset"})

	if state.draft != "unsent prompt across reconnect" {
		t.Fatalf("draft = %q, want unsent draft preserved across reset", state.draft)
	}
	if len(state.sources) != 0 {
		t.Fatalf("sources = %#v, want cleared after reset", state.sources)
	}
	if len(state.messages) != 0 || state.permission != nil {
		t.Fatalf("messages=%#v permission=%#v, want cleared after reset", state.messages, state.permission)
	}
}
