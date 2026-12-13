package nativefeynman

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/nativeui"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/uitest"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestComposerEnterClearsDraftOnlyAfterAcceptedSubmission(t *testing.T) {
	readyCalled := make(chan struct{})
	tests := []struct {
		name       string
		status     connectionStatus
		prepare    func(*panel)
		wantDraft  string
		wantAccept bool
	}{
		{name: "connecting", status: statusConnecting, wantDraft: "draft before Enter"},
		{name: "offline", status: statusOffline, wantDraft: "draft before Enter"},
		{name: "document load fails", status: statusReady, wantDraft: "draft before Enter", prepare: func(p *panel) {
			p.state.includeDoc = true
			p.activeDocument = func() workspace.DocumentInfo {
				return workspace.DocumentInfo{ID: "doc", Name: "Notes.md", Path: "/workspace/notes/Notes.md", WorkspaceRoot: "/workspace/notes"}
			}
			p.loadResearchDocument = func(string) (workspace.Snapshot, error) { return workspace.Snapshot{}, errors.New("load failed") }
		}},
		{name: "ready", status: statusReady, wantAccept: true, prepare: func(p *panel) {
			p.submitPrompt = func(_, _, _, _ string, _ []string) (string, error) {
				close(readyCalled)
				return "", nil
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := fixtureReadyPanel()
			p.state.status = tc.status
			p.state.draft = "draft before Enter"
			if tc.prepare != nil {
				tc.prepare(p)
			}
			app := ui.NewTester(func() { p.composer() }, 640, 600)
			app.Frame()
			if err := app.Click("Research prompt"); err != nil {
				t.Fatal(err)
			}
			app.Key(0, ui.KeyEnter)
			app.Frame()
			want := tc.wantDraft
			if want == "" && !tc.wantAccept {
				want = "draft before Enter"
			}
			if tc.wantAccept {
				want = ""
			}
			if p.state.draft != want {
				t.Fatalf("draft = %q, want %q", p.state.draft, want)
			}
			editor, ok := app.AccessByRole(ui.RoleTextField, "Research prompt")
			if !ok || editor.Value != want {
				t.Fatalf("editor = %+v, present=%t; want value %q", editor, ok, want)
			}
			if tc.wantAccept {
				select {
				case <-readyCalled:
				case <-time.After(time.Second):
					t.Fatal("accepted prompt did not reach the submission hook")
				}
			}
		})
	}
}

func TestWhitespaceOnlyEnterPreservesDraft(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = "  \n  "
	if p.send() {
		t.Fatal("whitespace-only prompt was accepted")
	}
	if p.state.draft != "  \n  " {
		t.Fatalf("whitespace draft = %q, want unchanged input", p.state.draft)
	}
}

func TestManyAttachmentChipsStayBoundedAndHideIneligibleDocument(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.includeDoc = true
	p.state.sources = []string{"/workspace/one/shared.md", "/workspace/two/shared.md"}
	for i := 0; i < 18; i++ {
		p.state.sources = append(p.state.sources, fmt.Sprintf("/workspace/sources/source-%02d.pdf", i))
	}
	app := ui.NewTester(func() { drawFixturePane(p, 376, 272) }, 480, 360)
	app.Frame()
	for _, target := range []struct {
		role ui.AccessRole
		name string
	}{{ui.RoleTextField, "Research prompt"}, {ui.RoleButton, "Send research prompt"}} {
		info, ok := app.AccessByRole(target.role, target.name)
		if !ok || info.Offscreen || info.Bounds.Y < 48 || info.Bounds.Y+info.Bounds.H > 320 {
			t.Fatalf("%s is not on screen in the narrow drawer: %+v, present=%t", target.name, info, ok)
		}
	}
	attachments, ok := app.AccessByRole(ui.RoleScroll, "Attached research sources")
	if !ok || attachments.Bounds.H > 2*portrait.Sizes.Regular+portrait.Hairline {
		t.Fatalf("attachment area = %+v, present=%t; want at most two rows", attachments, ok)
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Remove active document from the research prompt"); ok {
		t.Fatal("ineligible active document still claims it will be attached")
	}
	if !app.HasText("one/shared.md") || !app.HasText("two/shared.md") {
		t.Fatalf("colliding source basenames are not disambiguated: %v", app.Texts())
	}
}

func TestStreamingChatFollowsOnlyWhileReaderIsAtBottom(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = ""
	p.state.status = statusWorking
	p.state.messages = nil
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p.chat() })
	}, 480, 360)
	app.Frame()
	paragraph := func(i int) string {
		return fmt.Sprintf("Paragraph %d: streamed research content with enough words to occupy a full line.", i)
	}
	for i := 1; i <= 30; i++ {
		p.state.appendMessage(message{kind: "assistant", messageID: fmt.Sprintf("stream-%d", i), text: paragraph(i)})
	}
	for range 30 {
		app.Advance(time.Second)
		app.Frame()
	}
	app.Frame()
	if !p.chatFollow || p.chatScrollState().Y() < p.chatScrollState().MaxY()-portrait.Hairline {
		t.Fatalf("stream did not follow the bottom: Y=%v MaxY=%v follow=%t", p.chatScrollState().Y(), p.chatScrollState().MaxY(), p.chatFollow)
	}
	if !app.HasText("Paragraph 30") {
		t.Fatalf("last streamed paragraph was not rendered at the followed bottom (Y=%v MaxY=%v): %v", p.chatScrollState().Y(), p.chatScrollState().MaxY(), app.Texts())
	}
	scroll, ok := app.AccessByRole(ui.RoleScroll, "Feynman conversation")
	if !ok {
		t.Fatal("conversation scroll is missing")
	}
	app.Scroll(ui.Point{X: scroll.Bounds.X + scroll.Bounds.W/2, Y: scroll.Bounds.Y + scroll.Bounds.H/2}, 0, -240)
	app.Advance(time.Second)
	app.Frame()
	if p.chatFollow {
		t.Fatalf("wheel-up did not release streaming auto-follow: Y=%v lastY=%v MaxY=%v", p.chatScrollState().Y(), p.chatLastY, p.chatScrollState().MaxY())
	}
	for i := 31; i <= 35; i++ {
		p.state.appendMessage(message{kind: "assistant", messageID: fmt.Sprintf("stream-%d", i), text: paragraph(i)})
	}
	app.Frame()
	if p.chatFollow {
		t.Fatal("new content resumed follow while the reader was above the bottom")
	}
	app.Scroll(ui.Point{X: scroll.Bounds.X + scroll.Bounds.W/2, Y: scroll.Bounds.Y + scroll.Bounds.H/2}, 0, 4000)
	app.Advance(time.Second)
	app.Frame()
	app.Frame()
	if !p.chatFollow || p.chatScrollState().Y() < p.chatScrollState().MaxY()-portrait.Hairline {
		t.Fatalf("scrolling back to the bottom did not resume follow: Y=%v MaxY=%v", p.chatScrollState().Y(), p.chatScrollState().MaxY())
	}
	uitest.AssertReactiveClean(t, app)
}

func TestJumpToLatestAppearsOnlyForUnseenContentAndResumesFollow(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = ""
	p.state.status = statusWorking
	p.state.messages = nil
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p.chat() })
	}, 480, 360)
	app.Frame()
	paragraph := func(i int) string {
		return fmt.Sprintf("Paragraph %d: streamed research content with enough words to occupy a full line.", i)
	}
	for i := 1; i <= 30; i++ {
		p.state.appendMessage(message{kind: "assistant", messageID: fmt.Sprintf("jump-%d", i), text: paragraph(i)})
	}
	for range 30 {
		app.Advance(time.Second)
		app.Frame()
	}
	jump := func() (ui.AccessInfo, bool) { return app.AccessByRole(ui.RoleButton, "Jump to the latest message") }
	if _, ok := jump(); ok {
		t.Fatal("Jump to latest is shown while the conversation follows the bottom")
	}
	scroll, ok := app.AccessByRole(ui.RoleScroll, "Feynman conversation")
	if !ok {
		t.Fatal("conversation scroll is missing")
	}
	app.Scroll(ui.Point{X: scroll.Bounds.X + scroll.Bounds.W/2, Y: scroll.Bounds.Y + scroll.Bounds.H/2}, 0, -240)
	app.Advance(time.Second)
	app.Frame()
	if p.chatFollow {
		t.Fatal("wheel-up did not release follow")
	}
	if _, ok := jump(); ok {
		t.Fatal("Jump to latest is shown after scrolling up with no new content")
	}
	p.state.appendMessage(message{kind: "assistant", messageID: "jump-31", text: paragraph(31)})
	app.Frame()
	button, ok := jump()
	if !ok {
		t.Fatal("Jump to latest is missing after new content arrived above the bottom")
	}
	if p.chatFollow {
		t.Fatal("new content resumed follow before the reader asked")
	}
	app.ClickAt(ui.Point{X: button.Bounds.X + button.Bounds.W/2, Y: button.Bounds.Y + button.Bounds.H/2})
	for range 5 {
		app.Advance(time.Second)
		app.Frame()
	}
	if !p.chatFollow || p.chatScrollState().Y() < p.chatScrollState().MaxY()-portrait.Hairline {
		t.Fatalf("Jump to latest did not return to the bottom: Y=%v MaxY=%v follow=%t", p.chatScrollState().Y(), p.chatScrollState().MaxY(), p.chatFollow)
	}
	if !app.HasText("Paragraph 31") {
		t.Fatal("the latest paragraph is not visible after jumping")
	}
	if _, ok := jump(); ok {
		t.Fatal("Jump to latest stays after returning to the bottom")
	}
	app.Scroll(ui.Point{X: scroll.Bounds.X + scroll.Bounds.W/2, Y: scroll.Bounds.Y + scroll.Bounds.H/2}, 0, -240)
	app.Advance(time.Second)
	app.Frame()
	p.state.appendToLastText(" More streamed words.")
	app.Frame()
	if _, ok := jump(); !ok {
		t.Fatal("Jump to latest is missing after the streamed reply grew above the bottom")
	}
	for range 40 {
		if app.Focused("Jump to the latest message") {
			break
		}
		app.Key(0, ui.KeyTab)
		app.Frame()
	}
	if !app.Focused("Jump to the latest message") {
		t.Fatal("Tab never reaches Jump to latest")
	}
	app.Key(0, ui.KeyEnter)
	app.Frame()
	app.Frame()
	if !p.chatFollow || p.chatScrollState().Y() < p.chatScrollState().MaxY()-portrait.Hairline {
		t.Fatalf("Enter on Jump to latest did not return to the bottom: Y=%v MaxY=%v follow=%t", p.chatScrollState().Y(), p.chatScrollState().MaxY(), p.chatFollow)
	}
	uitest.AssertReactiveClean(t, app)
}

func TestFilterableQuestionCannotConfirmInvisibleSelection(t *testing.T) {
	p := fixtureReadyPanel()
	question := feynman.ResearchUpdate{Kind: "select", RequestID: "filtered", Text: "Choose a source"}
	for i := 0; i < 7; i++ {
		question.Options = append(question.Options, feynman.ResearchOption{ID: fmt.Sprintf("option-%d", i), Name: fmt.Sprintf("Option %d", i)})
	}
	p.permissionID = question.RequestID
	p.questionPick = "option-0"
	p.questionFind = "does-not-match"
	app := ui.NewTester(func() { p.question(question) }, 420, 500)
	app.Frame()
	confirm, ok := app.AccessByRole(ui.RoleButton, "Confirm selected choice")
	if !ok || !confirm.Disabled {
		t.Fatalf("Confirm = %+v, present=%t; want disabled for an invisible selection", confirm, ok)
	}
	if !app.HasText("No matching options") {
		t.Fatal("zero-match question does not explain its empty list")
	}
}

func TestHostConfirmationHasTwoDistinctActionsAndNoDuplicateMessage(t *testing.T) {
	p := fixtureReadyPanel()
	question := feynman.ResearchUpdate{
		Kind: "confirm", RequestID: "host-confirm", Title: "Apply changes?", Text: "Apply changes?", Message: "Apply changes?",
		Options: []feynman.ResearchOption{{ID: "yes", Name: "Confirm", Kind: "confirm"}, {ID: "no", Name: "Cancel", Kind: "cancel"}},
	}
	app := ui.NewTester(func() { p.question(question) }, 420, 360)
	app.Frame()
	if _, ok := app.AccessByRole(ui.RoleButton, "Answer Confirm"); !ok {
		t.Fatal("host confirmation has no affirmative action")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Answer Cancel"); !ok {
		t.Fatal("host confirmation has no decline action")
	}
	if _, ok := app.AccessByRole(ui.RoleButton, "Cancel confirmation"); ok {
		t.Fatal("host confirmation renders a redundant third Cancel action")
	}
	count := 0
	for _, value := range app.Texts() {
		if value == question.Message {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("confirmation message rendered %d times, want once: %v", count, app.Texts())
	}
}

func TestSuggestedPromptPreservesExistingDraftWhitespace(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = "  indented  \ntrailing spaces  "
	p.state.suggested = "Next prompt"
	app := ui.NewTester(func() { p.composer() }, 640, 600)
	app.Frame()
	if err := app.Click("Insert suggested prompt"); err != nil {
		t.Fatal(err)
	}
	want := "  indented  \ntrailing spaces  \nNext prompt"
	if p.state.draft != want {
		t.Fatalf("draft = %q, want %q", p.state.draft, want)
	}
}

func TestThoughtDisclosureUsesStableMessageIdentity(t *testing.T) {
	p := fixtureReadyPanel()
	app := ui.NewTester(func() {
		p.message(p.state.newChatMsg(0, message{kind: "thought", messageID: "stable-message", text: "reasoning"}, true))
	}, 420, 200)
	app.Frame()
	if !app.HasText("Thinking…") {
		t.Fatal("active reasoning is not labelled Thinking")
	}
	if _, ok := p.collapsed["stable-message-thought"]; !ok {
		t.Fatalf("thought keys = %v, want stable message ID", p.collapsed)
	}
	p.state.status = statusReady
	app = ui.NewTester(func() {
		p.message(p.state.newChatMsg(0, message{kind: "thought", messageID: "stable-message", text: "reasoning"}, false))
	}, 420, 200)
	app.Frame()
	if !app.HasText("Thought") || app.HasText("Thinking…") {
		t.Fatal("settled reasoning keeps the streaming title")
	}
}

func TestSlashPopoverStaysAboveComposerAndRemembersEscape(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = "/"
	p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() { p.composer() })
	}, 640, 600)
	app.Frame()
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Type("rev")
	app.Frame()
	popover, ok := app.AccessByRole(ui.RolePopup, "Research actions")
	if !ok {
		t.Fatal("slash command did not open Research actions")
	}
	prompt, _ := app.AccessByRole(ui.RoleTextField, "Research prompt")
	if popover.Bounds.Y+popover.Bounds.H > prompt.Bounds.Y {
		t.Fatalf("actions popover %+v covers the composer prompt %+v", popover.Bounds, prompt.Bounds)
	}
	app.Key(0, ui.KeyEscape)
	app.Frame()
	if p.state.actionsOpen() || p.state.actionsOrigin != actionsSuppressed {
		t.Fatal("Escape did not dismiss and remember the slash popover")
	}
	app.Type("iew")
	app.Frame()
	if p.state.actionsOpen() {
		t.Fatal("continuing the dismissed slash draft reopened the popover")
	}
	app.Type("/x")
	app.Frame()
	if p.state.actionsOpen() {
		t.Fatal("a path-like slash draft reopened the popover")
	}
	app.Key(0, ui.KeyBackspace)
	app.Key(0, ui.KeyBackspace)
	app.Frame()
	if p.state.draft != "/review" {
		t.Fatalf("draft after editing back = %q, want /review", p.state.draft)
	}
	if p.state.actionsOpen() || p.state.actionsOrigin != actionsSuppressed {
		t.Fatalf("matching slash draft reopened or reset suppression: open %v origin %v", p.state.actionsOpen(), p.state.actionsOrigin)
	}
	if err := app.Click("Browse workflows, skills and extensions"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if !p.state.actionsOpen() || p.state.actionsOrigin == actionsSuppressed {
		t.Fatal("manual Actions click did not reopen the dismissed popover")
	}
	if err := app.Click("Filter research actions"); err != nil {
		t.Fatal(err)
	}
	if p.commandQuery != "" {
		t.Fatalf("manual Actions retained the dismissed slash filter %q", p.commandQuery)
	}
	app.Type("review")
	app.Frame()
	p.state.draft = "/summarize"
	app.Frame()
	if p.commandQuery != "review" {
		t.Fatalf("explicit action filter = %q, want review", p.commandQuery)
	}
	if _, ok := app.AccessByRole(ui.RoleListItem, "Choose research action review"); !ok {
		t.Fatal("redraw discarded the explicitly filtered review action")
	}
	if _, ok := app.AccessByRole(ui.RoleListItem, "Choose research action summarize"); ok {
		t.Fatal("redraw replaced the explicit action filter with the draft")
	}
	uitest.AssertReactiveClean(t, app)
}

func TestSlashCommandsRejectPathsAndMissingCommands(t *testing.T) {
	for _, tc := range []struct {
		draft string
		open  bool
	}{
		{draft: "/Users/ada/notes.md"}, {draft: "/tmp/input.md"}, {draft: "/unknown"},
		{draft: "/", open: true}, {draft: "/rev", open: true},
	} {
		t.Run(tc.draft, func(t *testing.T) {
			p := fixtureReadyPanel()
			p.state.draft = ""
			p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
			app := ui.NewTester(func() { p.composer() }, 640, 600)
			if err := app.Click("Research prompt"); err != nil {
				t.Fatal(err)
			}
			app.Type(tc.draft)
			_, open := app.AccessByRole(ui.RolePopup, "Research actions")
			if open != tc.open {
				t.Fatalf("draft %q opened actions = %t, want %t", tc.draft, open, tc.open)
			}
		})
	}
}

func TestSlashPopoverShowsEmptyStateWhenDraftStopsMatching(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = "/"
	p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() { p.composer() })
	}, 640, 600)
	app.Frame()
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Type("rev")
	app.Frame()
	if !p.state.actionsOpen() {
		t.Fatal("expected /rev to open Research actions")
	}
	app.Type("zzz")
	app.Frame()
	if !p.state.actionsOpen() || !app.HasText("No matching workflows, skills or extensions.") {
		t.Fatal("slash popover did not show its empty state after typing /revzzz")
	}
	if p.commandQuery != "revzzz" {
		t.Fatalf("slash popover query = %q, want revzzz", p.commandQuery)
	}
}

func TestAsyncSendFailurePreservesRawIndentationAndSeparatesInterveningDraft(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = ""
	p.state.restoreDraft("    code with indentation\n", []string{"/workspace/notes/a.md"})
	if got := p.state.draft; got != "    code with indentation\n" {
		t.Fatalf("empty composer restored %q, want raw indented draft", got)
	}

	pSpace := fixtureReadyPanel()
	pSpace.state.draft = "    "
	pSpace.state.sources = []string{"/workspace/notes/indent.md"}
	pSpace.state.restoreDraft("failed A", []string{"/workspace/notes/a.md"})
	if pSpace.state.draft != "    " || len(pSpace.state.sources) != 1 || pSpace.state.sources[0] != "/workspace/notes/indent.md" {
		t.Fatalf("whitespace composer overwritten: draft=%q sources=%v", pSpace.state.draft, pSpace.state.sources)
	}
	if pSpace.state.failedDraft != "failed A" || len(pSpace.state.failedSources) != 1 {
		t.Fatalf("failed submission lost: %q %v", pSpace.state.failedDraft, pSpace.state.failedSources)
	}

	p2 := fixtureReadyPanel()
	p2.state.draft = "new draft typed while waiting"
	p2.state.sources = []string{"/workspace/notes/new.md"}
	p2.state.restoreDraft("    old failed prompt\n", []string{"/workspace/notes/old.md"})
	if p2.state.draft != "new draft typed while waiting" {
		t.Fatalf("intervening draft overwritten: %q", p2.state.draft)
	}
	if len(p2.state.sources) != 1 || p2.state.sources[0] != "/workspace/notes/new.md" {
		t.Fatalf("old sources polluted intervening draft: %v", p2.state.sources)
	}
	if p2.state.failedDraft != "    old failed prompt\n" || len(p2.state.failedSources) != 1 {
		t.Fatalf("failed submission not preserved: %q %v", p2.state.failedDraft, p2.state.failedSources)
	}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { p2.composer() })
	}, 520, 480)
	app.Frame()
	if err := app.Click("Restore unsent prompt and sources"); err != nil {
		t.Fatalf("missing swap failed draft control: %v", err)
	}
	app.Frame()
	if p2.state.draft != "    old failed prompt\n" || len(p2.state.sources) != 1 || p2.state.sources[0] != "/workspace/notes/old.md" {
		t.Fatalf("swap did not restore exact failed draft and sources: %q %v", p2.state.draft, p2.state.sources)
	}
	if p2.state.failedDraft != "new draft typed while waiting" || len(p2.state.failedSources) != 1 || p2.state.failedSources[0] != "/workspace/notes/new.md" {
		t.Fatalf("swap lost intervening draft or sources: %q %v", p2.state.failedDraft, p2.state.failedSources)
	}
	sent := make(chan struct{}, 1)
	p2.submitPrompt = func(string, string, string, string, []string) (string, error) {
		sent <- struct{}{}
		return "", nil
	}
	if !p2.send() {
		t.Fatal("send() did not accept active draft")
	}
	<-sent
	if p2.state.failedDraft != "new draft typed while waiting" || len(p2.state.failedSources) != 1 {
		t.Fatalf("send() discarded held failed draft: %q %v", p2.state.failedDraft, p2.state.failedSources)
	}

	pSrcOnly := fixtureReadyPanel()
	pSrcOnly.state.draft = ""
	pSrcOnly.state.sources = []string{"/workspace/notes/B.md"}
	pSrcOnly.state.restoreDraft("failed A", []string{"/workspace/notes/A.md"})
	appSrc := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { pSrcOnly.composer() })
	}, 520, 480)
	appSrc.Frame()
	if err := appSrc.Click("Restore unsent prompt and sources"); err != nil {
		t.Fatalf("sources-only swap button missing: %v", err)
	}
	appSrc.Frame()
	if pSrcOnly.state.draft != "failed A" || len(pSrcOnly.state.failedSources) != 1 || pSrcOnly.state.failedSources[0] != "/workspace/notes/B.md" {
		t.Fatalf("sources-only swap state = draft:%q failedSources:%v", pSrcOnly.state.draft, pSrcOnly.state.failedSources)
	}
	if err := appSrc.Click("Restore unsent prompt and sources"); err != nil {
		t.Fatalf("held sources-only banner vanished after swap: %v", err)
	}
	appSrc.Frame()
	if pSrcOnly.state.draft != "" || len(pSrcOnly.state.sources) != 1 || pSrcOnly.state.sources[0] != "/workspace/notes/B.md" {
		t.Fatalf("swap back did not recover B.md: draft=%q sources=%v", pSrcOnly.state.draft, pSrcOnly.state.sources)
	}
}

func TestFeynmanSettingsErrorRendersDuringSearchAndRejectsEmptyHostnameURL(t *testing.T) {
	if err := mcpTransportValidation("http", "https://:443/mcp", ""); err == "" {
		t.Fatal("https://:443/mcp with empty hostname should be rejected")
	}
	if err := mcpTransportValidation("http", "https://mcp.example.com:443/mcp", ""); err != "" {
		t.Fatalf("valid https URL rejected: %q", err)
	}
	for _, queryText := range []string{"remove", "and", "tool install"} {
		t.Run(queryText, func(t *testing.T) {
			p := fixtureReadyPanel()
			p.settingsRoot = p.state.root
			p.state.cliError = "MCP server failed to add"
			pages := p.settingsPages()
			app := ui.NewTester(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					q := nativeui.SettingsQuery{Text: queryText}
					for _, page := range pages {
						if !q.PageMatch(page) {
							continue
						}
						pg := page
						ui.Column().Key("search-page-" + pg.ID).Style(s.Width(s.Fill)).Children(func() {
							pg.Draw(q)
						})
					}
				})
			}, 720, 1200)
			app.Frame()
			notices := 0
			for _, txt := range app.Texts() {
				if txt == feynmanCLIErrorNotice {
					notices++
				}
			}
			if notices != 1 {
				t.Fatalf("query %q rendered the CLI error notice %d times, want exactly 1; texts: %v", queryText, notices, app.Texts())
			}
			uitest.HiddenBehindDisclosure(t, app, ui.Rect{}, "Feynman CLI details", portrait.Motion.Expand, "MCP server failed to add")
		})
	}
}

func TestSlashAndButtonActionsOpenInPlace(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.draft = ""
	p.state.commands = []feynman.ResearchCommand{{Name: "review"}, {Name: "summarize"}}
	app := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.End)).Children(func() { p.composer() })
	}, 640, 600)
	app.Frame()
	if err := app.Click("Research prompt"); err != nil {
		t.Fatal(err)
	}
	app.Type("/")
	app.Frame()
	first, ok := app.AccessByRole(ui.RolePopup, "Research actions")
	if !ok {
		t.Fatalf("typing / did not open Research actions: draft=%q open=%v origin=%v", p.state.draft, p.state.actionsOpen(), p.state.actionsOrigin)
	}
	app.Advance(300 * time.Millisecond)
	settled, ok := app.AccessByRole(ui.RolePopup, "Research actions")
	if !ok {
		t.Fatal("Research actions closed unexpectedly")
	}
	if first.Bounds != settled.Bounds {
		t.Fatalf("slash-triggered popover animated from %v to %v, want instant settle", first.Bounds, settled.Bounds)
	}
	app.Key(0, ui.KeyBackspace)
	app.Frame()
	if app.Animating() {
		t.Fatal("backspacing / scheduled an exit transition instead of closing at once")
	}
	if err := app.Click("Browse workflows, skills and extensions"); err != nil {
		t.Fatal(err)
	}
	btnFirst, ok := app.AccessByRole(ui.RolePopup, "Research actions")
	if !ok {
		t.Fatal("Actions button click did not open Research actions")
	}
	app.Advance(300 * time.Millisecond)
	btnSettled, ok := app.AccessByRole(ui.RolePopup, "Research actions")
	if !ok {
		t.Fatal("Actions popover disappeared after settling")
	}
	if btnFirst.Bounds != btnSettled.Bounds || btnFirst.Bounds != first.Bounds {
		t.Fatalf("pointer-opened Actions popover bounds start=%v settled=%v, want the same stable position as slash input", btnFirst.Bounds, btnSettled.Bounds)
	}
}

func TestConversationActionsMenuUsesCrispPopSurfaceWithPopupTransition(t *testing.T) {
	p := fixtureReadyPanel()
	p.state.sessionsOpen = true
	app := ui.NewTester(func() {
		portrait.SetTheme(portrait.DefaultSpace, false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), portrait.BackgroundStyle(func(t *portrait.Tokens) s.Color { return t.Colors.Chrome }), s.Padding(16)).Children(func() { p.sessions() })
	}, 420, 480)
	app.Frame()
	if err := app.Click("Conversation actions"); err != nil {
		t.Fatal(err)
	}
	first, ok := app.AccessByRole(ui.RoleMenu, "")
	if !ok {
		t.Fatal("conversation actions menu did not open")
	}
	app.Advance(300 * time.Millisecond)
	settled, ok := app.AccessByRole(ui.RoleMenu, "")
	if !ok {
		t.Fatal("conversation actions menu disappeared")
	}
	if first.Bounds.Y == settled.Bounds.Y || first.Bounds.W != settled.Bounds.W {
		t.Fatalf("conversation actions menu bounds start=%v settled=%v, want movement at a fixed width", first.Bounds, settled.Bounds)
	}
	want := portrait.Resolve(portrait.DefaultSpace, false).Materials.Pop.From
	got := app.Image().RGBAAt(int(settled.Bounds.X+settled.Bounds.W-14), int(settled.Bounds.Y+settled.Bounds.H-14))
	closeEnough := func(a, b uint8) bool {
		d := int(a) - int(b)
		return d >= -4 && d <= 4
	}
	if !closeEnough(got.R, want.R) || !closeEnough(got.G, want.G) || !closeEnough(got.B, want.B) {
		t.Fatalf("conversation actions menu interior rgb(%d,%d,%d), want crisp Pop fill rgb(%d,%d,%d)", got.R, got.G, got.B, want.R, want.G, want.B)
	}
}
