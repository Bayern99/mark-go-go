package nativefeynman

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/usererror"
	"github.com/Bayern99/mark-go-go/internal/workspace"
)

func (p *panel) run(run func() error) {
	s := p.state
	p.spawn(func() {
		err := run()
		p.update(s, func() {
			if err != nil {
				p.state.setError(err.Error())
			}
		})
	})
}

func (p *panel) loadSessions(root string) {
	s := p.state
	p.spawn(func() {
		rows, err := p.host.Sessions(p.window.Context(), root)
		p.update(s, func() {
			if err != nil {
				p.state.setError(err.Error())
				return
			}
			p.state.setSessionRows(rows)
		})
	})
}

func (p *panel) send() bool {
	s := p.state
	if p.composerReadiness().reason != "" || s.status != statusReady || strings.TrimSpace(s.draft) == "" {
		return false
	}
	root := s.root
	rawDraft := s.draft
	prompt := strings.TrimSpace(rawDraft)
	sources := append([]string(nil), s.sources...)
	document := p.activeResearchDocument()
	var base workspace.Snapshot
	var documentID string
	if s.includeDoc && researchDocumentEligible(document, root) {
		loadDocument := p.loadResearchDocument
		if loadDocument == nil {
			loadDocument = p.window.LoadResearchDocument
		}
		snapshot, err := loadDocument(document.ID)
		if err != nil {
			s.setError(err.Error())
			return false
		}
		if snapshot.ID != document.ID || snapshot.State.Path != document.Path || snapshot.State.WorkspaceRoot != root {
			s.setError("The active document changed before research started. Try again.")
			return false
		}
		base, documentID = snapshot, document.ID
	}
	if p.submitPrompt == nil && p.host == nil {
		s.setError("Feynman is unavailable.")
		return false
	}
	s.setDraft("")
	s.setSources(nil)
	s.setSubmissionHint("")
	s.transition(turnStarted)
	s.setProgress("Working…")
	s.setError("")
	p.setChatFollow(true)
	update := p.sessionUpdater()
	p.spawn(func() {
		var proposed string
		var err error
		if p.submitPrompt != nil {
			proposed, err = p.submitPrompt(root, prompt, documentID, base.Text, sources)
		} else if len(sources) > 0 {
			proposed, err = p.host.PromptWithSources(p.window.Context(), root, prompt, documentID, base.Text, sources)
		} else {
			proposed, err = p.host.Prompt(p.window.Context(), root, prompt, documentID, base.Text)
		}
		if err == nil && documentID != "" && proposed != base.Text {
			if p.review == nil {
				err = usererror.New("Document review is unavailable.")
			} else {
				err = submitProposal(p.review, root, document, base, proposed)
			}
		}
		update(func() {
			if err != nil {
				p.state.setError(err.Error())
				p.state.restoreDraft(rawDraft, sources)
			}
			p.state.transition(turnFinished)
			p.refreshFiles(root)
		})
	})
	return true
}

func (p *panel) steer() bool {
	return p.queueMessage(true)
}

func (p *panel) followUp() bool {
	return p.queueMessage(false)
}

func (p *panel) queueMessage(steer bool) bool {
	s := p.state
	if s.status != statusWorking || strings.TrimSpace(s.draft) == "" || p.host == nil {
		return false
	}
	root := s.root
	rawDraft := s.draft
	text := strings.TrimSpace(rawDraft)
	sources := append([]string(nil), s.sources...)
	s.setDraft("")
	s.setSources(nil)
	s.setError("")
	p.setChatFollow(true)
	update := p.sessionUpdater()
	p.spawn(func() {
		var err error
		if steer {
			err = p.host.Steer(p.window.Context(), root, text, sources)
		} else {
			err = p.host.FollowUp(p.window.Context(), root, text, sources)
		}
		update(func() {
			if err != nil {
				p.state.setError(err.Error())
				p.state.restoreDraft(rawDraft, sources)
			}
		})
	})
	return true
}

func researchDocumentEligible(document workspace.DocumentInfo, root string) bool {
	return document.ID != "" && document.Path != "" && !document.ReadOnly && document.WorkspaceRoot == root
}

func (p *panel) activeResearchDocument() workspace.DocumentInfo {
	if p.activeDocument != nil {
		return p.activeDocument()
	}
	if p.window == nil {
		return workspace.DocumentInfo{}
	}
	return p.window.Active()
}

func mergeSources(first, second []string) []string {
	seen := make(map[string]bool, len(first)+len(second))
	result := make([]string, 0, len(first)+len(second))
	for _, source := range append(append([]string(nil), first...), second...) {
		if !seen[source] {
			seen[source] = true
			result = append(result, source)
		}
	}
	return result
}

func (p *panel) attachSources() {
	s := p.state
	if s.root == "" || s.status == statusOffline || s.status.connecting() {
		return
	}
	root := s.root
	p.runUpdate(func() (func(), error) {
		paths, err := p.host.PickSources(p.window.Context(), root)
		if err != nil {
			return nil, err
		}
		return func() { p.state.setSources(mergeSources(p.state.sources, paths)) }, nil
	})
}

func (p *panel) runUpdateFeedback(id string, run func() (string, func(), error)) {
	if p.state.cliBusy {
		p.finishAsync(id, "", errFeynmanBusy)
		return
	}
	message := ""
	p.runUpdate(func() (func(), error) {
		var apply func()
		var err error
		message, apply, err = run()
		return apply, err
	}, func(err error) { p.finishAsync(id, message, err) })
}

func (p *panel) runUpdate(run func() (func(), error), done ...func(error)) {
	if p.state.cliBusy {
		return
	}
	s := p.state
	p.state.cliBusy = true
	p.state.bumpCLI()
	p.spawn(func() {
		apply, err := run()
		p.update(s, func() {
			p.state.cliBusy = false
			if err != nil {
				p.state.setError(err.Error())
			} else if apply != nil {
				apply()
			}
			p.state.bumpCLI()
			finishDone(done, err)
		})
	})
}

func (p *panel) answerQuestion(value string, cancelled bool, useTool ...bool) {
	question := p.state.permission
	if question == nil || question.RequestID == "" || p.questionPending {
		return
	}
	s := p.state
	root, requestID, kind := s.root, question.RequestID, question.Kind
	toolPrompt := ""
	if len(useTool) > 0 && useTool[0] {
		for _, option := range question.Options {
			if option.ID == value {
				name, _, _ := strings.Cut(option.Name, " — ")
				if name != option.Name {
					toolPrompt = "Use the " + name + " tool to "
				}
				break
			}
		}
	}
	p.setQuestionPending(true)
	update := p.sessionUpdater()
	p.spawn(func() {
		var err error
		switch kind {
		case "input", "editor":
			err = p.host.AnswerText(p.window.Context(), root, requestID, value, cancelled)
		case "confirm":
			err = p.host.AnswerConfirm(p.window.Context(), root, requestID, value == "yes", cancelled)
		default:
			if cancelled {
				value = ""
			}
			err = p.host.Answer(p.window.Context(), root, requestID, value)
		}
		update(func() {
			p.setQuestionPending(false)
			if err != nil {
				p.state.setError(err.Error())
				return
			}
			if p.state.permission != nil && p.state.permission.RequestID == requestID {
				p.state.setPermission(nil)
			}
			if toolPrompt != "" {
				p.state.setDraft(strings.TrimSpace(p.state.draft + " " + toolPrompt))
				p.state.setSelectedTab("chat")
			}
		})
	})
}

func (p *panel) openArtifact(file review.ResearchArtifact) {
	if file.Error != "" {
		p.state.setError(file.Error)
		return
	}
	root := p.state.root
	if file.Missing {
		p.runUpdate(func() (func(), error) {
			path, err := p.host.RecoverArtifact(p.window.Context(), root, file.Path)
			if err != nil {
				return nil, err
			}
			return func() {
				p.refreshFiles(root)
				p.openDocumentPath(path, false, "")
			}, nil
		})
		return
	}
	if file.Target == "" {
		p.state.setError("This research artifact has no published workspace file.")
		return
	}
	if !file.Proposal {
		p.openDocumentPath(file.Target, false, "")
		return
	}
	p.runUpdate(func() (func(), error) {
		proposed, err := p.host.ReadArtifact(p.window.Context(), root, file.Path)
		if err != nil {
			return nil, err
		}
		if p.review == nil {
			return nil, usererror.New("Document review is unavailable.")
		}
		return func() { p.openDocumentPath(file.Target, true, proposed) }, nil
	})
}

func (p *panel) openDocumentPath(path string, proposal bool, proposed string) {
	root := p.state.root
	p.window.OpenResearchDocument(path, func(snapshot workspace.Snapshot, err error) {
		if err != nil {
			p.state.setError(err.Error())
			return
		}
		if !proposal {
			return
		}
		if snapshot.State.WorkspaceRoot != root || snapshot.ID == "" || snapshot.State.Path == "" {
			p.state.setError("The artifact opened outside its research workspace.")
			return
		}
		if snapshot.Text == proposed {
			return
		}
		if err := submitProposal(p.review, root, snapshot.State, snapshot, proposed); err != nil {
			p.state.setError(err.Error())
		}
	})
}

func (p *panel) selectSession(id string) {
	if p.state.status != statusReady || p.state.draft != "" || len(p.state.sources) > 0 {
		p.state.setError("Finish the current draft and remove attached sources before switching conversations.")
		return
	}
	if p.state.cliBusy {
		p.state.setError("Feynman is busy. Try again when the current action finishes.")
		return
	}
	root := p.state.root
	p.state.transition(conversationSelected)
	p.runUpdate(func() (func(), error) {
		err := p.host.SelectSession(p.window.Context(), root, id)
		if err != nil {
			return func() { p.finishSessionSwitch(feynman.ResearchSessionState{}, nil, err) }, nil
		}
		state, stateErr := p.host.State(p.window.Context(), root)
		rows, rowsErr := p.host.Sessions(p.window.Context(), root)
		if stateErr != nil {
			return func() { p.finishSessionSwitch(feynman.ResearchSessionState{}, nil, stateErr) }, nil
		}
		if rowsErr != nil {
			return func() { p.finishSessionSwitch(feynman.ResearchSessionState{}, nil, rowsErr) }, nil
		}
		return func() { p.finishSessionSwitch(state, rows, nil) }, nil
	})
}

func (p *panel) finishSessionSwitch(state feynman.ResearchSessionState, rows []feynman.ResearchConversation, err error) {
	p.state.transition(connectionEstablished)
	if err != nil {
		p.state.setError(err.Error())
		return
	}
	p.state.session = state
	p.state.setTitle(state.SessionName)
	p.state.setSessionRows(rows)
	p.state.setSessionsOpen(false)
	p.state.bumpConfig()
}

func (p *panel) newSession() {
	if p.state.status != statusReady {
		return
	}
	root := p.state.root
	p.run(func() error { return p.host.NewSession(p.window.Context(), root, "") })
}

func (p *panel) deleteSession(id string) {
	root := p.state.root
	p.runUpdate(func() (func(), error) {
		if err := p.host.DeleteSession(p.window.Context(), root, id); err != nil {
			return nil, err
		}
		rows, err := p.host.Sessions(p.window.Context(), root)
		return func() { p.state.setSessionRows(rows) }, err
	})
}

func (p *panel) renameSession() {
	root, name := p.state.root, strings.TrimSpace(p.state.renameDraft)
	if name == "" {
		return
	}
	p.runUpdate(func() (func(), error) {
		if err := p.host.SetSessionName(p.window.Context(), root, name); err != nil {
			return nil, err
		}
		return func() {
			p.state.setTitle(name)
			p.state.session.SessionName = name
			p.state.setRenameDraft("")
		}, nil
	})
}

func (p *panel) cloneSession() {
	root := p.state.root
	p.runUpdate(func() (func(), error) {
		cloned, err := p.host.Clone(p.window.Context(), root)
		if err != nil || !cloned {
			if err == nil {
				err = usererror.New("Feynman could not clone this conversation.")
			}
			return nil, err
		}
		rows, err := p.host.Sessions(p.window.Context(), root)
		return func() { p.state.setSessionRows(rows) }, err
	})
}

func (p *panel) compactSession(instructions string) {
	root := p.state.root
	p.runUpdate(func() (func(), error) {
		result, err := p.host.Compact(p.window.Context(), root, instructions)
		return func() {
			if result.Summary != "" {
				p.state.appendMessage(message{kind: "notice", text: "Conversation compacted: " + result.Summary})
			}
		}, err
	})
}
