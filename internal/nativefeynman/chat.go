package nativefeynman

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/Bayern99/mark-go-go/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

var errRemoteImagePreviewsUnavailable = errors.New("remote image previews are unavailable")

func hasDataImagePrefix(value string) bool {
	const prefix = "data:image/"
	return len(value) >= len(prefix) && strings.EqualFold(value[:len(prefix)], prefix)
}

func formatResearchStatus(status string) string {
	switch status {
	case "in_progress":
		return "in progress"
	case "completed", "pending", "failed", "error", "cancelled", "canceled", "interrupted", "":
		return status
	default:
		return strings.ReplaceAll(status, "_", " ")
	}
}

func (p *panel) loadMarkdownImage(address string) (ui.ImageSource, error) {
	if hasDataImagePrefix(address) {
		return p.loadDataImage(address)
	}
	return nil, errRemoteImagePreviewsUnavailable
}

type chatScrollSnapshot struct {
	y, maxY float32
	latest  chatMark
}

func (p *panel) chat() {
	c := ui.Current()
	p.bindContext(c)
	s := p.state
	statusesSig := s.statusesSignal()
	progressSig := s.progressSignal()
	statusSig := s.statusSignal()
	widgetsSig := s.widgetsSignal()
	msgListSig := s.msgListSignal()
	msgMarkSig := s.msgMarkSignal()
	readinessSig := p.readinessSignal()
	permissionSig := s.permissionSignal()
	scroll := p.chatScrollState()
	followSig := p.chatFollowSignal()
	seenSig := p.chatSeenSignal()

	ui.Show(func() bool { return len(statusesSig.Get()) > 0 }, func() {
		ui.Row().Style(style.Wrap(true), style.Gap(4)).Children(func() {
			ui.For(statusesSig, func(e statusEntry) string { return e.key + "\x00" + e.value }, func(e statusEntry) {
				ui.Dynamic(func() {
					portrait.Badge(e.key+": "+e.value, portrait.TokensOf(c).Tones.Neutral)
				})
			})
		})
	})
	ui.Show(func() bool { return progressSig.Get() != "" }, func() {
		ui.Row().Key("research-progress").Role(ui.RoleStatus).Label(progressSig).Style(style.Gap(6), style.Padding(3, 8), style.Align(style.Center)).Children(func() {
			ui.Show(func() bool { return statusSig.Get() == statusWorking }, func() {
				portrait.Spinner("Research in progress")
			})
			ui.Text(progressSig).Style(portrait.Type.Meta.Attr(), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0))
		})
	})
	ui.Show(func() bool { return len(widgetsSig.Get()) > 0 }, func() {
		card().Style(style.Gap(3), style.Padding(7, 9)).Children(func() {
			ui.Dynamic(func() {
				for _, widget := range widgetsSig.Get() {
					for _, line := range widget.lines {
						text(portrait.Type.Meta, line).Style(portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 })).Label(widget.key)
					}
				}
			})
		})
	})

	ui.Watch(func() chatScrollSnapshot {
		return chatScrollSnapshot{y: scroll.Y(), maxY: scroll.MaxY(), latest: msgMarkSig.Get()}
	}, func(cur, _ chatScrollSnapshot) {
		wasReady, wasFollowing := p.chatReady, p.chatFollow
		follow := wasFollowing || !wasReady
		if wasReady && cur.y < p.chatLastY-portrait.Hairline {
			follow = false
		}
		if cur.maxY == 0 || cur.y >= cur.maxY-portrait.Hairline {
			follow = true
		}
		shouldScroll := follow && (!wasReady || !wasFollowing || cur.maxY > p.chatLastMaxY+portrait.Hairline)
		p.chatReady = true
		p.chatLastY, p.chatLastMaxY = cur.y, cur.maxY
		p.setChatFollow(follow)
		if follow {
			p.setChatSeen(cur.latest)
		}
		if shouldScroll {
			scroll.ScrollTo(0, math.MaxFloat32)
		}
	})

	if !p.chatReady {
		scroll.ScrollTo(0, math.MaxFloat32)
	}

	ui.ScrollView().Key("feynman-chat-scroll").Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Label("Feynman conversation").TrackScroll(scroll).Children(func() {
		ui.Show(func() bool {
			return len(msgListSig.Get()) == 0 && statusSig.Get() == statusReady && readinessSig.Get().State == readiness.Ready
		}, func() {
			text(portrait.Type.UI, "Ask Feynman to research this workspace.").Style(style.TextColor(style.Palette.TextMuted), style.Padding(12, 8))
		})
		ui.For(msgListSig, func(m *chatMsg) uint64 { return m.id }, func(m *chatMsg) {
			p.message(m)
		})
	})
	ui.Show(func() bool { return !followSig.Get() && msgMarkSig.Get() != seenSig.Get() }, func() {
		ui.Row().Key("feynman-jump-latest").Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(4, 0)).Children(func() {
			portrait.ButtonWith("Jump to latest", "Jump to the latest message", portrait.ButtonSpec{
				Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, Leading: portrait.IconCaretDown,
			}).OnClick(func() {
				p.jumpToLatest()
			})
		})
	})
	ui.Show(func() bool { return permissionSig.Get() != nil }, func() {
		ui.Dynamic(func() {
			if q := permissionSig.Get(); q != nil {
				p.question(*q)
			}
		})
	})
	p.composer()
}

type chatMark struct {
	count, tail int
}

func chatMarkOf(messages []message) chatMark {
	if len(messages) == 0 {
		return chatMark{}
	}
	return chatMark{count: len(messages), tail: len(messages[len(messages)-1].text)}
}

func (p *panel) jumpToLatest() {
	p.setChatFollow(true)
	if p.state != nil {
		p.setChatSeen(p.state.msgMarkSignal().Peek())
	}
	p.chatScrollState().ScrollTo(0, math.MaxFloat32)
}

func (p *panel) message(item *chatMsg) {
	c := ui.Current()
	key := "message-" + itoa(item.index)
	switch item.kind {
	case "user":
		ui.Column().Key(key).Style(style.Width(style.Fill), style.Align(style.End), style.Padding(3, 6)).Children(func() {
			ui.Column().Style(
				style.MaxWidth(portrait.Form.BubbleRatio*portrait.Form.BubbleMax),
				style.Padding(8, 12),
				style.Radius(portrait.Radii.L),
				portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Colors.AccentSoft }),
			).Children(func() {
				ui.Text(item.text).Style(portrait.Type.UI.Attr(), style.Wrap(true), style.TextColor(style.Palette.Text))
			})
			p.imageSignal(item.image)
		})
	case "assistant":
		p.ensureMarkdownCache()
		hovered := ui.NewSignal(false)
		reply := ui.Column().Key(key).Style(style.Gap(3), style.Padding(4, 8))
		reply.OnHover(func(in bool) { hovered.Set(in) })
		reply.Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				portrait.Glyph(portrait.IconAtom, portrait.IconSizes.M, style.Palette.Accent)
				text(portrait.Type.Meta, "Feynman").Style(style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
			})
			md := markdown.Stream(item.text, item.done, p.assistantMDOptions)
			md.Key(key + "-markdown").Style(style.Width(style.Fill))
			p.imageSignal(item.image)
			ui.Show(func() bool {
				return item.text.Get() != "" && item.done.Get() && md.Revealed().Get()
			}, func() {
				copyBtn := toolButton("Copy", "Copy Feynman response", true, false).Style(style.AlignSelf(style.Start))
				portrait.RevealFor(copyBtn, func() bool { return hovered.Get() || reply.FocusWithin() })
				copyBtn.OnClick(func() {
					if err := mygo.Clipboard.Write(transfer.TextData(item.text.Peek())); err == nil {
						tok := portrait.TokensOf(c)
						portrait.Notify(portrait.ToastSpec{ID: "copy", Tone: tok.Tones.Success, Title: "Copied"})
					}
				})
			})
		})
	case "thought":
		thoughtKey := item.messageID
		if thoughtKey == "" {
			thoughtKey = key
		}
		open := p.collapsibleState(thoughtKey + "-thought")
		p.ensureMarkdownCache()
		ui.Dynamic(func() {
			title := "Thought"
			if !item.done.Get() {
				title = "Thinking…"
			}
			portrait.Disclosure(title, open, portrait.DisclosureSpec{}, func() {
				markdown.Stream(item.text, item.done, p.thoughtMDOptions).Key(thoughtKey + "-body").Style(style.Width(style.Fill))
			}).Key(thoughtKey + "-thought")
		})
	case "notice":
		ui.Dynamic(func() {
			tok := portrait.TokensOf(c)
			tone := tok.Tones.Neutral
			if item.notify == "error" {
				tone = tok.Tones.Danger
			} else if item.notify == "warning" {
				tone = tok.Tones.Warning
			}
			portrait.Alert(tone, "", item.text.Get()).Key(key)
		})
	case "plan":
		card().Key(key).Style(style.Gap(4), style.Padding(7, 9)).Children(func() {
			text(portrait.Type.Meta, "Research plan").Style(style.FontWeight(600), portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }))
			ui.Dynamic(func() {
				tok := portrait.TokensOf(c)
				for _, step := range item.steps.Get() {
					icon, ink := portrait.IconCircle, style.Palette.TextMuted
					tone := tok.Tones.Neutral
					if step.Status == "completed" {
						icon, ink, tone = portrait.IconCheckCircle, tok.Colors.Success, tok.Tones.Success
					}
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						portrait.Glyph(icon, portrait.IconSizes.S, ink).Style(style.Margin(1, 0, 0, 0))
						text(portrait.Type.Meta, step.Content).Style(portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }), style.Grow(1), style.MinWidth(0), style.Wrap(true))
						portrait.Badge(formatResearchStatus(step.Status), tone)
					})
				}
			})
		})
	case "tool":
		ui.Dynamic(func() {
			tok := portrait.TokensOf(c)
			tool := item.tool.Get()
			open := p.collapsibleState("tool-" + tool.ToolCallID)
			title := tool.Title
			if title == "" {
				title = tool.Kind
			}
			if title == "" {
				title = "Research tool"
			}
			if len(tool.Locations) > 0 {
				title += " · " + filepath.Base(tool.Locations[0].Path)
			}
			tone := tok.Tones.Neutral
			switch tool.Status {
			case "completed":
				tone = tok.Tones.Success
			case "failed", "error":
				tone = tok.Tones.Danger
			case "pending", "in_progress":
				tone = tok.Tones.Warning
			}
			status := formatResearchStatus(tool.Status)
			portrait.Disclosure(title, open, portrait.DisclosureSpec{Status: status, Label: title + " · " + status, Tone: tone}, func() {
				p.toolBody(tool)
			}).Key(key + "-tool")
		})
	}
}

func (p *panel) toolBody(tool feynman.ResearchTool) {
	ui.Column().Style(style.Gap(3), style.Padding(5, 8), style.Width(style.Fill)).Children(func() {
		if tool.Input != "" {
			resultText("Input", "", tool.Input, "")
		}
		if tool.Output != "" {
			resultText("Result", "", tool.Output, "")
		}
		if tool.TerminalDelta != "" {
			resultText("Command output", "", tool.TerminalDelta, "")
		}
		if tool.ExitCode != nil {
			text(portrait.Type.Meta, fmt.Sprintf("Exit %d · %d ms", *tool.ExitCode, tool.DurationMs)).Style(style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
		}
		for _, location := range tool.Locations {
			path := location.Path
			if strings.Contains(path, "/research/") {
				if i := strings.Index(path, "/work/"); i >= 0 {
					path = path[i+len("/work/"):]
				}
			}
			matched := findArtifact(p.state.artifacts, path, location.Path)
			if matched != nil {
				artifact := *matched
				smallButton(path, "Open research file "+path).Style(style.AlignSelf(style.Start)).OnClick(func() {
					p.openArtifact(artifact)
				})
			} else {
				text(portrait.Type.CodeSmall, path+lineSuffix(location.Line)).Style(style.TextColor(style.Palette.TextMuted), style.Width(style.Fill))
			}
		}
		for _, diff := range tool.Diffs {
			text(portrait.Type.CodeSmall, diff.Path).Style(style.FontWeight(600), portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }))
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(portrait.Form.HelpGap, portrait.Form.PadX),
				portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Colors.DangerSoft }),
			).Children(func() {
				text(portrait.Type.CodeSmall, "− "+diff.OldText).Style(style.Width(style.Fill), style.Wrap(true), style.TextColor(style.Palette.Danger))
			})
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(portrait.Form.HelpGap, portrait.Form.PadX),
				portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Diff.Insert }),
			).Children(func() {
				text(portrait.Type.CodeSmall, "+ "+diff.NewText).Style(
					style.Width(style.Fill),
					style.Wrap(true),
					portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Success }),
				)
			})
		}
		for _, image := range tool.Images {
			p.image(image)
		}
	})
}

func lineSuffix(line int) string {
	if line < 1 {
		return ""
	}
	return fmt.Sprintf(" · %d", line)
}

func (p *panel) imageSignal(source *ui.Signal[string]) {
	ui.Show(func() bool { return source.Get() != "" }, func() {
		ui.Dynamic(func() {
			p.image(source.Get())
		})
	})
}

func (p *panel) image(source string) {
	if source == "" {
		return
	}
	image, err := p.loadDataImage(source)
	if err != nil {
		mutedText("Image preview unavailable")
		return
	}
	var el *ui.ImageElement
	switch img := image.(type) {
	case *ui.Bitmap:
		el = ui.Image(img)
	case *ui.SVG:
		el = ui.Image(img)
	default:
		mutedText("Image preview unavailable")
		return
	}
	el.Fit(ui.Contain).Style(style.Width(style.Fill), style.MaxHeight(portrait.Form.ListMax), style.Radius(portrait.Radii.M))
}

type decodedDataImage struct {
	source ui.ImageSource
	err    error
}

func (p *panel) loadDataImage(source string) (ui.ImageSource, error) {
	if p.decodedImages == nil {
		p.decodedImages = map[string]decodedDataImage{}
	}
	if cached, ok := p.decodedImages[source]; ok {
		return cached.source, cached.err
	}
	image, err := decodeDataImage(source)
	p.decodedImages[source] = decodedDataImage{source: image, err: err}
	return image, err
}

func decodeDataImage(source string) (ui.ImageSource, error) {
	comma := strings.IndexByte(source, ',')
	if comma < 0 || !hasDataImagePrefix(source[:comma]) || !strings.Contains(source[:comma], ";base64") {
		return nil, fmt.Errorf("unsupported image data")
	}
	data, err := base64.StdEncoding.DecodeString(source[comma+1:])
	if err != nil || len(data) > 1<<20 {
		return nil, fmt.Errorf("invalid image data")
	}
	return ui.DecodeImage(data)
}

func (p *panel) composer() {
	c := ui.Current()
	compactResearchLayout := func() bool { return c.Size().Get().Height < 6*portrait.Form.AreaMin }
	s := p.state
	readinessSig := p.readinessSignal()
	statusSig := s.statusSignal()
	errorSig := s.errorSignal()
	queueSig := s.queueSignal()
	failedDraftSig := s.failedDraftSignal()
	failedSourcesSig := s.failedSourcesSignal()
	suggestedSig := s.suggestedSignal()
	draftSig := s.draftSignal()
	sourcesSig := s.sourcesSignal()
	includeDocSig := s.includeDocSignal()
	submissionHintSig := s.submissionHintSignal()
	permissionSig := s.permissionSignal()

	ui.OnCleanup(p.dismissComposerMenus)

	ui.Show(func() bool {
		return p.composerReadinessReactive().needsSetup()
	}, func() {
		p.setupCard(true)
	}, func() {
		ui.Show(func() bool {
			return p.composerReadinessReactive().reason != ""
		}, func() {
			reasonText := func() string {
				avail := p.composerReadinessReactive()
				reason := strings.TrimSuffix(avail.reason, ".")
				if statusSig.Get() == statusOffline && errorSig.Get() != "" {
					reason += " · " + errorSig.Get()
				}
				return reason
			}
			ui.Row().Key("research-composer-status").Role(ui.RoleStatus).Label(reasonText).Style(style.Padding(4, 6), style.Gap(5), style.Align(style.Center)).Children(func() {
				ui.Text(reasonText).Style(
					portrait.Type.Meta.Attr(),
					portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }),
					style.Wrap(true),
					style.Grow(1),
					style.MinWidth(0),
				)
				ui.Show(func() bool { return p.composerReadinessReactive().offersReconnect() }, func() {
					portrait.AsyncButton("research-control-Reconnect", "Reconnect", "Reconnect to Feynman", portrait.AsyncButtonSpec{
						Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary},
						PendingTitle: "Reconnecting…",
						State:        p.asyncOperation(asyncReconnect),
						OnPress:      p.reconnect,
					})
				})
			})
		})
		portrait.AsyncResult("research-reconnect-result", p.asyncOperation(asyncReconnect))

		ui.Show(func() bool {
			q := queueSig.Get()
			return len(q.Steering)+len(q.FollowUp) > 0
		}, func() {
			card().Key("research-queue").Style(style.Gap(2), style.Padding(4, 8)).Children(func() {
				ui.Dynamic(func() {
					q := queueSig.Get()
					text(portrait.Type.Meta, fmt.Sprintf("Queue · %d steering · %d follow-up", len(q.Steering), len(q.FollowUp))).Style(style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
					for i, item := range q.Steering {
						p.queueItem("steer", i, item)
					}
					for i, item := range q.FollowUp {
						p.queueItem("follow-up", i, item)
					}
					portrait.ButtonWith("Clear queue", "Clear queued research messages", portrait.ButtonSpec{
						Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, DangerText: true,
					}).Key("research-small-Clear queue").Style(style.AlignSelf(style.Start)).OnClick(func() {
						p.runUpdate(func() (func(), error) {
							_, err := p.host.ClearQueue(p.window.Context(), s.root)
							return func() { s.setQueue(feynman.ResearchQueueState{}) }, err
						})
					})
				})
			})
		})

		ui.Show(func() bool {
			return failedDraftSig.Get() != "" || len(failedSourcesSig.Get()) > 0
		}, func() {
			card().Key("research-failed-draft").Style(style.Gap(4), style.Padding(4, 8)).Children(func() {
				text(portrait.Type.Meta, "Held draft:").Style(portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }))
				ui.Text(func() string {
					summary := failedDraftSig.Get()
					if summary == "" {
						summary = fmt.Sprintf("%d attached source(s)", len(failedSourcesSig.Get()))
					}
					return summary
				}).Style(portrait.Type.Meta.Attr(), style.MaxLines(2), style.Ellipsis("…"), style.TextColor(style.Palette.Text))
				ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
					ui.Dynamic(func() {
						composerHasInput := draftSig.Get() != "" || len(sourcesSig.Get()) > 0
						actionTitle := "Restore failed draft"
						if composerHasInput {
							actionTitle = "Swap with failed draft"
						}
						smallButton(actionTitle, "Restore unsent prompt and sources").OnClick(func() {
							if composerHasInput {
								draft, failedDraft := s.draft, s.failedDraft
								sources, failedSources := s.sources, s.failedSources
								s.setDraft(failedDraft)
								s.setFailedDraft(draft)
								s.setSources(failedSources)
								s.setFailedSources(sources)
							} else {
								s.setDraft(s.failedDraft)
								s.setSources(s.failedSources)
								s.setFailedDraft("")
								s.setFailedSources(nil)
							}
						})
					})
					portrait.QuietIconButton(portrait.IconX, "Dismiss failed draft").OnClick(func() {
						s.setFailedDraft("")
						s.setFailedSources(nil)
					})
				})
			})
		})

		ui.Show(func() bool { return suggestedSig.Get() != "" }, func() {
			ui.Row().Key("research-suggestion").Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.Text(suggestedSig).Style(
					portrait.Type.Meta.Attr(),
					style.MaxLines(2),
					style.Ellipsis("…"),
					style.Grow(1),
					style.MinWidth(0),
					portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }),
				)
				smallButton("Insert", "Insert suggested prompt").OnClick(func() {
					sug := s.suggested
					if s.draft == "" {
						s.setDraft(sug)
					} else {
						s.setDraft(s.draft + "\n" + sug)
					}
					s.setSuggested("")
				})
				portrait.QuietIconButton(portrait.IconX, "Dismiss suggested prompt").OnClick(func() {
					s.setSuggested("")
				})
			})
		})

		compose := ui.Column().Key("feynman-compose").Style(style.Width(style.Fill), style.Dynamic(func() style.Attr {
			gap := float32(5)
			if compactResearchLayout() {
				gap = 3
			}
			return style.Gap(gap)
		}))
		refs := &composerToolbarRefs{
			actions:  new(ui.Element),
			triggers: make(map[string]*ui.Element),
		}
		var draftEditor *ui.TextAreaElement
		compose.Children(func() {
			p.composerToolbar(compose, refs)
			composer := ui.Column().Key("feynman-composer").Style(
				style.Radius(portrait.Radii.L),
				style.BorderWidth(1),
				portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr {
					paddingY, gap := float32(6), float32(5)
					if compactResearchLayout() {
						paddingY, gap = 3, 3
					}
					return style.Of(
						style.Padding(paddingY, researchComposerPadX),
						style.Gap(gap),
						style.Background(tok.Colors.Paper),
						style.BorderColor(tok.Colors.LineStrong),
						style.FocusWithin(tok.Rings.Editing.Attr()),
					)
				}),
			)
			composer.Children(func() {
				documentEligible := func() bool {
					return researchDocumentEligible(p.activeResearchDocument(), s.root)
				}
				ui.Show(func() bool {
					return len(sourcesSig.Get()) > 0 || (includeDocSig.Get() && documentEligible())
				}, func() {
					ui.ScrollView().Key("research-attachments").Style(style.Width(style.Fill), style.MaxHeight(portrait.Sizes.Regular+portrait.Sizes.Regular)).Label("Attached research sources").Children(func() {
						ui.Row().Style(style.Wrap(true), style.Gap(4)).Children(func() {
							ui.Dynamic(func() {
								compact := compactResearchLayout()
								doc := p.activeResearchDocument()
								if includeDocSig.Get() && researchDocumentEligible(doc, s.root) {
									label := doc.Name
									if label == "" {
										label = "Current document"
									}
									chip("research-document", portrait.Icon{}, "Document · "+label, "Remove active document from the research prompt", compact).OnClick(func() {
										s.setIncludeDoc(false)
									})
								}
								sources := sourcesSig.Get()
								labels := sourceChipLabels(sources)
								for _, source := range sources {
									source := source
									chip("research-source-"+source, portrait.IconPaperclip, labels[source], "Remove attached source "+source, compact).OnClick(func() {
										s.setSources(without(s.sources, source))
									})
								}
							})
						})
					})
				})

				initialHeight := researchPromptHeight(s.draft, ui.Untrack(compactResearchLayout))
				draftEditor = bareArea("research-draft", "Research prompt", draftSig, promptPlaceholder(s.status), initialHeight, func(editor *ui.TextAreaElement) {
					editor.Placeholder(func() string { return promptPlaceholder(statusSig.Get()) })
					editor.OnChange(func() {
						s.draft = draftSig.Peek()
						s.setSubmissionHint("")
						p.updateSlashActions(s.draft)
					})
					editor.OnTextKey(func(key ui.TextKey) bool {
						if key.Mods != 0 {
							return false
						}
						if s.actionsOrigin == actionsFromSlash {
							commands := p.filteredCommands(p.commandQuery)
							switch key.Key {
							case ui.KeyDown, ui.KeyUp:
								p.commandSelection.Move(key.Key, len(commands))
								p.syncCommandIndex()
								return true
							case ui.KeyEnter:
								if len(commands) > 0 {
									p.commandSelection.Clamp(len(commands))
									p.chooseResearchCommand(commands[p.commandSelection.Index])
								}
								return true
							}
						}
						if key.Key != ui.KeyEnter {
							return false
						}
						avail := p.composerReadiness()
						accepted := false
						if s.status == statusWorking {
							accepted = p.followUp()
						} else if avail.reason != "" {
							s.setSubmissionHint(avail.reason + " Your draft is kept.")
						} else {
							accepted = p.send()
						}
						if accepted {
							key.SetText("")
						}
						return true
					})
				})
				p.activeComposerEdit = draftEditor
				ui.OnCleanup(func() {
					if p.activeComposerEdit == draftEditor {
						p.activeComposerEdit = nil
					}
				})
				ui.Watch(func() string { return p.composerReadinessReactive().reason }, func(reason, _ string) {
					if reason == "" {
						s.setSubmissionHint("")
					} else if hint := s.submissionHint; hint != "" && !strings.HasPrefix(hint, reason+" ") {
						s.setSubmissionHint("")
					}
				})
				ui.Show(func() bool {
					hint := submissionHintSig.Get()
					reason := p.composerReadinessReactive().reason
					return hint != "" && reason != "" && strings.HasPrefix(hint, reason+" ")
				}, func() {
					ui.Text(submissionHintSig).Role(ui.RoleStatus).Label(submissionHintSig).Style(
						portrait.Type.Meta.Attr(),
						portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }),
						style.Width(style.Fill),
						style.Wrap(true),
					)
				})

				ui.Row().Style(style.Wrap(true), style.Gap(researchComposerGap), style.Align(style.Center)).Children(func() {
					ui.Dynamic(func() {
						st := statusSig.Get()
						portrait.ButtonWith("", "Attach source files", portrait.ButtonSpec{
							Look: portrait.Quiet, Size: portrait.Sizes.Regular, Leading: portrait.IconPaperclip,
							Disabled: st == statusOffline || st.connecting(),
						}).OnClick(func() {
							p.attachSources()
						})
					})
					ui.Show(documentEligible, func() {
						ui.Dynamic(func() {
							narrow := composerContentWidth(c, composer) < researchComposerNarrow
							documentButton := includeDocumentButton(s, includeDocSig)
							if narrow {
								documentButton.Style(style.Padding(0, 7), style.Gap(4))
							}
						})
					})
					ui.Row().Style(style.Grow(1), style.Justify(style.End), style.Gap(4)).Children(func() {
						ui.Dynamic(func() {
							_ = readinessSig.Get()
							st := statusSig.Get()
							draft := draftSig.Get()
							perm := permissionSig.Get()
							avail := p.composerReadinessReactive()
							narrow := composerContentWidth(c, composer) < researchComposerNarrow
							submitLook := portrait.ActionPrimary
							if perm != nil {
								submitLook = portrait.ActionSecondary
							}
							if st == statusWorking {
								emptyDraft := strings.TrimSpace(draft) == ""
								portrait.ButtonWith("Steer", "Send a steering message", portrait.ButtonSpec{
									Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular, Disabled: emptyDraft,
								}).OnClick(func() { p.steer() })
								portrait.ButtonWith("Follow up", "Queue a follow-up message", portrait.ButtonSpec{
									Look: submitLook, Size: portrait.Sizes.Regular, Disabled: emptyDraft,
								}).OnClick(func() { p.followUp() })
								portrait.ButtonWith("Stop", "Stop the current research action", portrait.ButtonSpec{
									Look: portrait.ActionSecondary, DangerText: true, Size: portrait.Sizes.Regular, Leading: portrait.IconStop,
								}).OnClick(func() {
									p.run(func() error { return p.host.Abort(p.window.Context(), s.root) })
								})
							} else {
								title := "Send"
								if avail.connecting() {
									title = "Connecting…"
								} else if narrow {
									title = ""
								}
								portrait.ButtonWith(title, "Send research prompt", portrait.ButtonSpec{
									Look: submitLook, Size: portrait.Sizes.Regular, Leading: portrait.IconPaperPlaneRight,
									Hint: avail.reason, Disabled: avail.reason != "" || strings.TrimSpace(draft) == "",
								}).OnClick(func() { p.send() })
							}
						})
					})
				})
				p.composerChooser(compose, refs, &draftEditor)
			})
		})
	})
}

func (p *panel) queueItem(kind string, index int, item string) {
	label := kind + " · " + item
	if len(item) <= 80 && !strings.Contains(item, "\n") {
		text(portrait.Type.Meta, label).Style(
			portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }),
			style.Width(style.Fill),
			style.Wrap(true),
		)
		return
	}
	key := fmt.Sprintf("research-queue-%s-%d", kind, index)
	portrait.Disclosure(label, p.collapsibleState(key), portrait.DisclosureSpec{Label: "Inspect queued " + kind + " message"}, func() {
		text(portrait.Type.Meta, item).Style(
			portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }),
			style.Width(style.Fill),
			style.Wrap(true),
		)
	}).Key(key)
}

func researchPromptHeight(draft string, compact bool) float32 {
	lines := min(float32(strings.Count(draft, "\n")+1), 6)
	if compact && lines == 1 {
		return portrait.Form.AreaCompact
	}
	contentHeight := lines*portrait.Type.UI.Leading + 2*portrait.Form.AreaPadY
	if compact {
		return max(portrait.Form.AreaCompact, contentHeight)
	}
	return max(portrait.Form.AreaMin, contentHeight)
}

func sourceChipLabels(sources []string) map[string]string {
	basenames := make(map[string]int, len(sources))
	for _, source := range sources {
		basenames[filepath.Base(source)]++
	}
	labels := make(map[string]string, len(sources))
	for _, source := range sources {
		base := filepath.Base(source)
		labels[source] = base
		if basenames[base] > 1 {
			labels[source] = filepath.Join(filepath.Base(filepath.Dir(source)), base)
		}
	}
	return labels
}

func draftCommand(draft string) (name, body string, slash bool) {
	command, slash := strings.CutPrefix(draft, "/")
	if !slash {
		return "", draft, false
	}
	command = strings.TrimLeftFunc(command, unicode.IsSpace)
	if separator := strings.IndexFunc(command, unicode.IsSpace); separator >= 0 {
		_, spaceWidth := utf8.DecodeRuneInString(command[separator:])
		return command[:separator], command[separator+spaceWidth:], true
	}
	return command, "", true
}

func includeDocumentButton(s *paneState, include *ui.Signal[bool]) ui.Element {
	selected := include.Get()
	button := portrait.ButtonWith("Include doc", "Include doc", portrait.ButtonSpec{
		Look: portrait.Quiet, Size: portrait.Sizes.Regular, Leading: portrait.IconFileText, Selected: selected,
	}).Key("research-include-document").Checked(selected)
	button.OnClick(func() {
		s.setIncludeDoc(!include.Peek())
	})
	return button
}

func promptPlaceholder(status connectionStatus) string {
	if status == statusWorking {
		return "Steer or queue a follow-up…"
	}
	return "Ask Feynman…"
}

func without(items []string, target string) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		if item != target {
			result = append(result, item)
		}
	}
	return result
}

func (p *panel) commandList(listHeight float32) {
	querySig := p.commandQuerySignal()
	indexSig := p.commandIndexSignal()
	var filterInputEditor *ui.TextInputElement
	filterInput("research-actions-filter", "Filter research actions", querySig, "Search workflows and skills…", func(editor *ui.TextInputElement) {
		filterInputEditor = editor
		if p.actionsFocusFilter {
			editor.AutoFocus()
			p.actionsFocusFilter = false
		}
		editor.OnChange(func() {
			p.commandQuery = querySig.Peek()
			p.commandSelection.Reset()
			p.syncCommandIndex()
			p.filterActions()
		})
		p.commandSelection.Bind(editor, func() int {
			return len(p.filteredCommands(querySig.Peek()))
		}, func(_ int) {
			p.syncCommandIndex()
		}, func(index int) {
			commands := p.filteredCommands(querySig.Peek())
			if index >= 0 && index < len(commands) {
				p.chooseResearchCommand(commands[index])
			}
		})
	})
	_ = filterInputEditor
	height := float32(0)
	for _, command := range p.state.commands {
		height += optionHeight(command.Description)
		if height >= listHeight {
			break
		}
	}
	ui.ScrollView().Key("research-actions-list").Style(style.Height(min(listHeight, max(height, portrait.Sizes.Regular))), style.Width(style.Fill)).Role(ui.RoleListBox).Label("Research actions").Children(func() {
		ui.Dynamic(func() {
			commands := p.filteredCommands(querySig.Get())
			if len(commands) == 0 {
				mutedText("No matching workflows, skills or extensions.")
				return
			}
			for i, command := range commands {
				i, command := i, command
				isSelected := func() bool { return i == indexSig.Get() }
				row := menuOption("research-action-"+command.Name, "Choose research action "+command.Name, "/"+command.Name, command.Description, command.Source, false, isSelected).
					Role(ui.RoleOption).AccessSelected(isSelected).TabStop(false)
				ui.Watch(indexSig.Get, func(cur, _ int) {
					if cur == i && p.commandSelection.Moved {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
					}
				})
				row.OnClick(func() {
					p.chooseResearchCommand(command)
				})
			}
		})
	})
}

func (p *panel) filteredCommands(query string) []feynman.ResearchCommand {
	needle := strings.ToLower(strings.TrimSpace(query))
	var commands []feynman.ResearchCommand
	for _, command := range p.state.commands {
		search := strings.ToLower(command.Name + " " + command.Description + " " + command.Source)
		if needle == "" || strings.Contains(search, needle) {
			commands = append(commands, command)
		}
	}
	return commands
}

func (p *panel) chooseResearchCommand(command feynman.ResearchCommand) {
	draft := p.state.draft
	name, body, slash := draftCommand(draft)
	if known := p.matchingCommand(name); slash && known != nil && strings.EqualFold(known.Name, name) {
		draft = body
	} else if p.state.actionsOrigin != actionsFromButton {
		draft = ""
	}
	prevLen := len([]rune(p.state.draft))
	nextDraft := "/" + command.Name + " " + draft
	p.state.setDraft(nextDraft)
	caret := len([]rune(nextDraft))
	p.commandCaret = caret
	p.actionsFocusDraft = true
	if editor := p.activeComposerEdit; editor != nil && editor.Valid() {
		editor.Focus(ui.FocusOptions{PreventScroll: true})
		editor.ReplaceText(0, prevLen, nextDraft)
		editor.SetTextSelection(caret, caret)
		p.actionsFocusDraft = false
		p.commandCaret = 0
	}
	p.closeActions()
}

func (p *panel) matchingCommand(query string) *feynman.ResearchCommand {
	var first *feynman.ResearchCommand
	query = strings.ToLower(query)
	for i := range p.state.commands {
		command := &p.state.commands[i]
		if strings.EqualFold(command.Name, query) {
			return command
		}
		if first == nil && strings.HasPrefix(strings.ToLower(command.Name), query) {
			first = command
		}
	}
	return first
}

func (p *panel) messageLink(address string) {
	if strings.HasPrefix(address, "#") {
		return
	}
	u, err := url.Parse(address)
	if err == nil && (u.Scheme == "https" || u.Scheme == "http") {
		p.run(func() error { return p.host.OpenCitation(p.window.Context(), p.state.root, address) })
		return
	}
	path := strings.SplitN(address, "#", 2)[0]
	path = strings.TrimPrefix(path, "./")
	if file := findArtifact(p.state.artifacts, filepath.Clean(path), path); file != nil {
		p.openArtifact(*file)
		return
	}
	p.state.setError("This link does not point to a published research file or web source.")
}

func (p *panel) followLink(address string) { p.messageLink(address) }

func findArtifact(files []review.ResearchArtifact, candidates ...string) *review.ResearchArtifact {
	for i := range files {
		for _, candidate := range candidates {
			if candidate != "" && (files[i].Path == candidate || filepath.Clean(files[i].Path) == filepath.Clean(candidate) || files[i].Target == candidate) {
				return &files[i]
			}
		}
	}
	return nil
}

func (p *panel) question(question feynman.ResearchUpdate) {
	c := ui.Current()
	if p.permissionID != question.RequestID {
		p.permissionID = question.RequestID
		p.questionText, p.questionPick, p.questionFind = question.Prefill, "", ""
		p.questionTextSig = ui.NewSignal(p.questionText)
		p.questionPickSig = ui.NewSignal(p.questionPick)
		p.questionFindSig = ui.NewSignal(p.questionFind)
	}
	textSig := p.questionTextSignal()
	pickSig := p.questionPickSignal()
	findSig := p.questionFindSignal()
	pendingSig := p.questionPendingSignal()

	ui.Watch(textSig.Get, func(v, _ string) { p.questionText = v })
	ui.Watch(pickSig.Get, func(v, _ string) { p.questionPick = v })
	ui.Watch(findSig.Get, func(v, _ string) { p.questionFind = v })

	title := question.Text
	if title == "" {
		title = question.Title
	}
	if title == "" {
		title = "Choose how Feynman should proceed."
	}
	textEntry := question.Kind == "input" || question.Kind == "editor"
	confirm := question.Kind == "confirm"
	hostConfirm := confirm && len(question.Options) == 2 && question.Options[0].ID == "yes" && question.Options[0].Kind == "confirm" && question.Options[1].ID == "no" && question.Options[1].Kind == "cancel"
	toolList := title == "Tools" && len(question.Options) > 0
	for _, option := range question.Options {
		toolList = toolList && strings.Contains(option.Name, " — ")
	}
	icon := portrait.IconInfo
	if confirm {
		icon = portrait.IconWarning
	}
	portrait.RaisedCard().Key("research-question").Role(ui.RoleGroup).Label("Feynman confirmation").Style(
		style.Padding(portrait.Form.AreaPadY, portrait.Form.PadX),
		style.Margin(0, 0, portrait.Form.Gap, 0),
		style.Gap(portrait.Form.Gap),
		style.Radius(portrait.Radii.L),
		style.BorderWidth(portrait.Hairline),
		portrait.BorderColorStyle(func(t *portrait.Tokens) style.Color { return t.Tones.Neutral.Border }),
	).Children(func() {
		ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
			portrait.Glyph(icon, portrait.IconSizes.M, style.Color{}).Style(
				style.NoShrink(true),
				portrait.ColorStyle(func(t *portrait.Tokens) style.Color {
					if confirm {
						return t.Tones.Warning.Ink
					}
					return t.Tones.Accent.Ink
				}),
			)
			text(portrait.Type.UI, title).Style(style.FontWeight(600), style.TextColor(style.Palette.Text), style.Width(style.Fill), style.Wrap(true))
		})
		if question.Message != "" && question.Message != title && !strings.Contains(title, question.Message) {
			text(portrait.Type.Meta, question.Message).Style(
				portrait.ColorStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Ink2 }),
				style.Width(style.Fill),
				style.Wrap(true),
			)
		}
		if textEntry {
			if question.Kind == "editor" {
				area("research-question-answer", title, textSig, question.Placeholder, 78)
			} else {
				input("research-question-answer", title, textSig, question.Placeholder)
			}
			ui.Row().Style(style.Justify(style.End), style.Gap(4)).Children(func() {
				portrait.ButtonWith("Cancel", "Cancel this Feynman request", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular}).
					Disabled(pendingSig).OnClick(func() { p.answerQuestion("", true) })
				portrait.ButtonWith("Submit", "Submit answer to Feynman", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Regular}).
					Disabled(pendingSig).OnClick(func() { p.answerQuestion(textSig.Peek(), false) })
			})
			return
		}
		options := question.Options
		filterable := len(options) > 6
		if filterable {
			filterInput("research-question-filter", "Filter choices", findSig, "Find a choice…")
		}
		if confirm {
			ui.Row().Style(style.Justify(style.End), style.Gap(4)).Children(func() {
				if hostConfirm {
					decline, accept := options[1], options[0]
					portrait.ButtonWith(decline.Name, "Answer "+decline.Name, portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular}).
						OnShortcut(0, ui.KeyEscape, func() { p.answerQuestion(decline.ID, false) }).
						Disabled(pendingSig).OnClick(func() { p.answerQuestion(decline.ID, false) })
					portrait.ButtonWith(accept.Name, "Answer "+accept.Name, portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Regular}).
						Disabled(pendingSig).OnClick(func() { p.answerQuestion(accept.ID, false) })
					return
				}
				portrait.ButtonWith("Cancel", "Cancel confirmation", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular}).
					Disabled(pendingSig).OnClick(func() { p.answerQuestion("", true) })
				for i, option := range options {
					option := option
					look := portrait.ActionSecondary
					if i == len(options)-1 {
						look = portrait.ActionPrimary
					}
					portrait.ButtonWith(option.Name, "Answer "+option.Name, portrait.ButtonSpec{Look: look, Size: portrait.Sizes.Regular}).
						Disabled(pendingSig).OnClick(func() { p.answerQuestion(option.ID, false) })
				}
			})
			return
		}
		filteredOptions := func() ([]feynman.ResearchOption, bool) {
			needle := strings.ToLower(strings.TrimSpace(findSig.Get()))
			pick := pickSig.Get()
			visible := make([]feynman.ResearchOption, 0, len(options))
			selectedVisible := false
			for _, option := range options {
				if filterable && !strings.Contains(strings.ToLower(option.Name), needle) {
					continue
				}
				visible = append(visible, option)
				selectedVisible = selectedVisible || option.ID == pick
			}
			return visible, selectedVisible
		}
		ui.ScrollView().Key("research-question-options").Style(style.MaxHeight(portrait.Form.ListMax)).Label("Feynman choices").Children(func() {
			ui.Column().Style(style.Gap(portrait.Form.PopoverGap)).Children(func() {
				ui.Dynamic(func() {
					visible, _ := filteredOptions()
					for _, option := range visible {
						portrait.CompactRadio(pickSig, option.ID, option.Name).Key("research-question-" + option.ID).Disabled(pendingSig).Style(style.Width(style.Fill))
					}
				})
			})
		})
		ui.Show(func() bool {
			visible, _ := filteredOptions()
			return len(visible) == 0
		}, func() {
			mutedText("No matching options")
		})
		ui.Row().Style(style.Justify(style.End), style.Gap(4)).Children(func() {
			portrait.ButtonWith("Cancel", "Cancel this Feynman request", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular}).
				Disabled(pendingSig).OnClick(func() { p.answerQuestion("", true) })
			if toolList {
				portrait.ButtonWith("Use in question", "Insert the selected tool into the Feynman prompt", portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular}).
					Disabled(func() bool {
						_, selectedVisible := filteredOptions()
						return !selectedVisible || pendingSig.Get()
					}).OnClick(func() { p.answerQuestion(pickSig.Peek(), false, true) })
			}
			portrait.ButtonWith("Confirm", "Confirm selected choice", portrait.ButtonSpec{Look: portrait.ActionPrimary, Size: portrait.Sizes.Regular}).
				Disabled(func() bool {
					_, selectedVisible := filteredOptions()
					return !selectedVisible || pendingSig.Get()
				}).OnClick(func() { p.answerQuestion(pickSig.Peek(), false) })
		})
	})
	_ = c
}

func (p *panel) sessions() {
	s := p.state
	viewSig := p.sessionViewSignal()
	menuSig := p.sessionMenuSignal()
	sessionRev := p.sessionRevSignal()
	rowsSig := s.sessionRowsSignal()
	filterSig := s.sessionFilterSignal()
	renameSig := s.renameDraftSignal()
	statusSig := s.statusSignal()
	draftSig := s.draftSignal()
	sourcesSig := s.sourcesSignal()

	ui.Watch(filterSig.Get, func(v, _ string) { s.sessionFilter = v })
	ui.Watch(renameSig.Get, func(v, _ string) { s.renameDraft = v })
	ui.Watch(menuSig.Get, func(v, _ bool) { p.sessionMenu = v })

	ui.Column().Key("feynman-session-history").Style(style.Width(style.Fill), style.Gap(portrait.Form.Gap)).Children(func() {
		ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
			ui.Show(func() bool { return viewSig.Get() != "" }, func() {
				portrait.ButtonWith("Back", "Return to conversation history", portrait.ButtonSpec{
					Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, Leading: portrait.IconCaretLeft,
				}).OnClick(func() {
					p.setSessionView("")
				})
			})
			ui.Text(func() string {
				switch viewSig.Get() {
				case "fork":
					return "Fork from a message"
				case "tree":
					return "Conversation tree"
				case "rename":
					return "Rename conversation"
				default:
					return "Conversations"
				}
			}).Style(portrait.Type.Small.Attr(), style.FontWeight(600), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))

			trigger := portrait.Menu(menuSig, func(menu *portrait.MenuBuilder) {
				st := statusSig.Peek()
				draft := draftSig.Peek()
				menu.Item(portrait.MenuItemSpec{Label: "New", Icon: portrait.IconPlus, Disabled: st != statusReady}).OnClick(func() {
					p.newSession()
				})
				menu.Item(portrait.MenuItemSpec{Label: "Rename", Icon: portrait.IconPencil}).OnClick(func() {
					p.setSessionView("rename")
				})
				menu.Item(portrait.MenuItemSpec{Label: "Clone", Disabled: st != statusReady || draft != ""}).OnClick(func() {
					p.cloneSession()
				})
				menu.Item(portrait.MenuItemSpec{Label: "Compact", Disabled: st != statusReady}).OnClick(func() {
					p.compactSession("")
				})
				menu.Item(portrait.MenuItemSpec{Label: "Fork", Disabled: st != statusReady || draft != ""}).OnClick(func() {
					p.loadForkMessages()
				})
				menu.Item(portrait.MenuItemSpec{Label: "Tree"}).OnClick(func() {
					p.loadConversationTree()
				})
			})
			trigger.Key("conversation-actions").Label("Conversation actions").Style(
				style.Width(portrait.Sizes.Regular),
				style.Height(portrait.Sizes.Regular),
				style.Radius(portrait.Radii.M),
				style.Align(style.Center),
				style.Justify(style.Center),
			)
			ink := portrait.Press(trigger, portrait.Quiet)
			trigger.Children(func() {
				portrait.Glyph(portrait.IconDotsThree, portrait.IconSizes.S, ink).Style(style.NoShrink(true))
			})
		})

		ui.Dynamic(func() {
			view := viewSig.Get()
			if view == "" || view == "rename" {
				if view == "rename" {
					ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
						input("feynman-session-name", "Conversation name", renameSig, "Rename conversation").Style(style.Grow(1))
						portrait.PrimaryButton("Save name", "Rename this conversation").Disabled(func() bool {
							return strings.TrimSpace(renameSig.Get()) == ""
						}).OnClick(func() {
							p.renameSession()
							p.setSessionView("")
						})
					})
				}
				filterInput("feynman-session-filter", "Filter conversations", filterSig, "Find a conversation…")
				portrait.RaisedCard().Key("feynman-sessions-list").Style(style.Width(style.Fill), style.Padding(portrait.Form.PopoverGap)).Label("Workspace conversations").Children(func() {
					ui.Dynamic(func() {
						rows := rowsSig.Get()
						needle := strings.ToLower(filterSig.Get())
						first := true
						for _, row := range rows {
							row := row
							title := row.Title
							if title == "" {
								title = "Untitled conversation"
							}
							if !strings.Contains(strings.ToLower(title), needle) {
								continue
							}
							if !first {
								ui.Box().Style(
									style.Width(style.Fill),
									style.Height(portrait.Hairline),
									portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Line }),
								).AccessHidden(true)
							}
							first = false
							var mark portrait.Icon
							if row.Current {
								mark = portrait.IconCheck
							}
							hovered := ui.NewSignal(false)
							container := ui.Row().Style(style.Width(style.Fill), style.Gap(portrait.Form.PopoverGap), style.Align(style.Center))
							container.OnHover(func(in bool) { hovered.Set(in) })
							container.Children(func() {
								choice := discreteButton(title, row.Preview, mark, row.Current).Checked(row.Current).Style(style.Grow(1)).Disabled(func() bool {
									return statusSig.Get() != statusReady || draftSig.Get() != "" || len(sourcesSig.Get()) > 0
								})
								choice.OnClick(func() {
									p.selectSession(row.ID)
								})
								if !row.Current {
									trigger := portrait.ButtonWith("", "Delete conversation "+title, portrait.ButtonSpec{
										Look: portrait.Quiet, Size: portrait.Sizes.Compact, Leading: portrait.IconTrash,
									})
									portrait.RevealFor(trigger, func() bool { return hovered.Get() || trigger.FocusVisible() })
									p.confirmOnClick("delete-conversation:"+row.ID, trigger, portrait.ConfirmSpec{
										Title: "Delete conversation?", Body: "Delete “" + title + "”? This action cannot be undone.", ConfirmLabel: "Delete",
										OnConfirm: func() { p.deleteSession(row.ID) },
									})
								}
							})
						}
						if len(rows) == 0 {
							portrait.Empty(portrait.EmptySpec{Title: "No saved conversations"})
						}
					})
				})
			} else if view == "fork" {
				ui.Column().Key("feynman-fork-messages").Style(style.Width(style.Fill)).Label("Messages available for a conversation fork").Children(func() {
					ui.Dynamic(func() {
						_ = sessionRev.Get()
						for _, item := range p.forkMessages {
							item := item
							label := item.Text
							if len(label) > 180 {
								label = label[:180] + "…"
							}
							discreteButton(label, "Fork conversation from this message", portrait.Icon{}, false).Disabled(func() bool {
								return statusSig.Get() != statusReady || draftSig.Get() != ""
							}).OnClick(func() {
								p.forkFrom(item.EntryID)
							})
						}
						if len(p.forkMessages) == 0 {
							mutedText("No messages are available for forking.")
						}
					})
				})
			} else {
				ui.Column().Key("feynman-session-tree").Style(style.Width(style.Fill)).Label("Conversation tree").Children(func() {
					ui.Dynamic(func() {
						_ = sessionRev.Get()
						if p.researchTree == nil {
							mutedText("Loading conversation tree…")
						} else {
							for _, node := range p.researchTree.Tree {
								p.treeNode(node, 0)
							}
						}
					})
				})
			}
		})
	})
}

func (p *panel) loadForkMessages() {
	root := p.state.root
	p.runUpdate(func() (func(), error) {
		rows, err := p.host.ForkMessages(p.window.Context(), root)
		return func() {
			p.forkMessages = rows
			p.setSessionView("fork")
			p.bumpSessionRev()
		}, err
	})
}

func (p *panel) loadConversationTree() {
	root := p.state.root
	p.setSessionView("tree")
	p.researchTree = nil
	p.bumpSessionRev()
	p.runUpdate(func() (func(), error) {
		tree, err := p.host.Tree(p.window.Context(), root)
		return func() {
			p.researchTree = &tree
			p.bumpSessionRev()
		}, err
	})
}

func (p *panel) forkFrom(entryID string) {
	root := p.state.root
	p.runUpdate(func() (func(), error) {
		result, err := p.host.Fork(p.window.Context(), root, entryID)
		return func() {
			if !result.Cancelled && result.Text != "" && strings.TrimSpace(p.state.draft) == "" {
				p.state.setDraft(result.Text)
			}
			p.setSessionView("")
			p.loadSessions(root)
		}, err
	})
}

func (p *panel) treeNode(node feynman.ResearchTreeNode, depth int) {
	label := node.Entry.Role
	if node.Label != "" {
		label = node.Label
	}
	if node.Entry.Text != "" {
		label = node.Entry.Text
	}
	if len(label) > 100 {
		label = label[:100] + "…"
	}
	current := node.Entry.ID == p.researchTree.LeafID
	row := ui.Row().Style(
		style.Gap(portrait.Form.Gap),
		style.Padding(portrait.Form.HelpGap, portrait.Form.Gap),
		style.Margin(0, 0, 0, float32(depth)*portrait.IconSizes.XS),
		style.Radius(portrait.Radii.M),
		style.Align(style.Center),
		style.Width(style.Fill),
	)
	if current {
		row.Style(portrait.SurfaceStyle(func(tok *portrait.Tokens) portrait.Surface { return tok.Materials.GlassCapsule }))
	}
	row.Children(func() {
		if current {
			portrait.Glyph(portrait.IconCheck, portrait.IconSizes.XS, style.Palette.Accent)
		}
		text(portrait.Type.Meta, label).Style(style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0), style.Wrap(true))
	})
	for _, child := range node.Children {
		p.treeNode(child, depth+1)
	}
}

var _ = workspace.Snapshot{}
