package nativefeynman

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

var alphaModes = []string{"semantic", "keyword", "both", "agentic", "all"}

func (p *panel) alphaSectionState(key string) *ui.Signal[bool] {
	if p.collapsed == nil {
		p.collapsed = make(map[string]*ui.Signal[bool])
	}
	if p.collapsed[key] == nil {
		p.collapsed[key] = ui.NewSignal(true)
	}
	return p.collapsed[key]
}

func (p *panel) alphaXiv() {
	c := ui.Current()
	p.bindContext(c)
	s := p.state
	cliRev := s.cliRevSignal()
	alphaRev := p.alphaRevSignal()
	querySig := p.alphaQuerySignal()
	modeSig := p.alphaModeSignal()
	paperIDSig := p.alphaPaperIDSignal()
	questionSig := p.alphaQuestionSignal()
	repoURLSig := p.alphaRepoURLSignal()
	filePathSig := p.alphaFilePathSignal()
	noteInputSig := p.alphaNoteInputSignal()
	fullTextSig := p.alphaFullTextSignal()

	ui.Watch(querySig.Get, func(v, _ string) { p.alphaQuery = v })
	ui.Watch(modeSig.Get, func(v, _ string) { p.alphaMode = v })
	ui.Watch(paperIDSig.Get, func(v, _ string) { p.alphaPaperID = v })
	ui.Watch(questionSig.Get, func(v, _ string) { p.alphaQuestion = v })
	ui.Watch(repoURLSig.Get, func(v, _ string) { p.alphaRepoURL = v })
	ui.Watch(filePathSig.Get, func(v, _ string) { p.alphaFilePath = v })
	ui.Watch(noteInputSig.Get, func(v, _ string) { p.alphaNoteInput = v })
	ui.Watch(fullTextSig.Get, func(v, _ bool) { p.alphaFullText = v })

	modeIndex := ui.NewSignal(max(0, slices.Index(alphaModes, modeSig.Peek())))
	ui.Watch(modeIndex.Get, func(idx, _ int) {
		if idx >= 0 && idx < len(alphaModes) {
			modeSig.Set(alphaModes[idx])
		}
	})

	ui.Row().Key("alpha-header").Style(style.Gap(portrait.Form.Gap), style.Margin(0, 0, portrait.Form.Gap, 0), style.Align(style.Center)).Children(func() {
		sectionTitle("alphaXiv research")
		ui.Row().Style(style.Grow(1))
		portrait.ButtonWith("Account…", "alphaXiv account settings", portrait.ButtonSpec{
			Look: portrait.ActionSecondary, Size: portrait.Sizes.Compact, Leading: portrait.IconGear,
		}).OnClick(func() {
			p.openSettings("search", c.KeyboardInput())
		})
	})
	ui.ScrollView().Key("alpha-scroll").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).TrackScroll(p.alphaScrollState()).Label("alphaXiv search and paper tools").Children(func() {
		portrait.RaisedCard().Key("alpha-controls").Style(
			style.Gap(portrait.Form.Gap),
			portrait.DynamicStyle(func(tok *portrait.Tokens) style.Attr { return style.Padding(tok.GenUI.CardPadding) }),
			style.Radius(portrait.Radii.L),
		).Children(func() {
			modeLabels := make([]string, len(alphaModes))
			for i, mode := range alphaModes {
				modeLabels[i] = titleWord(mode)
			}
			portrait.Segmented(modeIndex, modeLabels, "alphaXiv search modes").Key("alpha-search-modes")
			ui.Row().Style(style.Wrap(true), style.Gap(portrait.Form.Gap)).Children(func() {
				search := portrait.SearchField(querySig, portrait.SearchSpec{Label: "Search papers", Placeholder: "Search alphaXiv papers…"})
				search.Frame().Style(style.Basis(160), style.Grow(1), style.MinWidth(0))
				search.Input().OnSubmit(func() {
					if strings.TrimSpace(querySig.Peek()) != "" && !s.cliBusy {
						p.alphaSearch()
					}
				})
				portrait.PrimaryButton("Search", "Search alphaXiv").Disabled(func() bool {
					_ = cliRev.Get()
					return s.cliBusy || strings.TrimSpace(querySig.Get()) == ""
				}).OnClick(func() {
					p.alphaSearch()
				})
			})
		})
		ui.Dynamic(func() {
			_ = cliRev.Get()
			if s.searchResult != nil {
				p.alphaResults(*s.searchResult)
			}
		})
		portrait.Disclosure("Paper tools", p.alphaSectionState("alpha-paper-tools-open"), portrait.DisclosureSpec{}, func() {
			ui.Row().Style(style.Wrap(true), style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
				input("alpha-paper-id", "Paper ID", paperIDSig, "arXiv ID or alphaXiv ID").Style(style.Basis(200), style.Grow(1))
				ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
					portrait.CompactCheckbox(fullTextSig, "Full text").Key("alpha-full-text")
					panelButton("Inspect", "Get alphaXiv paper details").Disabled(func() bool {
						_ = cliRev.Get()
						return s.cliBusy || strings.TrimSpace(paperIDSig.Get()) == ""
					}).OnClick(func() {
						p.alphaInspect()
					})
				})
			})
			ui.Dynamic(func() {
				_ = cliRev.Get()
				if s.paperResult != nil {
					p.alphaPaper(*s.paperResult)
				}
			})
			ui.Row().Style(style.Wrap(true), style.Gap(portrait.Form.Gap)).Children(func() {
				input("alpha-ask", "Ask about paper", questionSig, "Question about this paper").Style(style.Basis(160), style.Grow(1))
				panelButton("Ask", "Ask alphaXiv about this paper").Disabled(func() bool {
					_ = cliRev.Get()
					return s.cliBusy || paperIDSig.Get() == "" || questionSig.Get() == ""
				}).OnClick(func() {
					p.alphaAskAction()
				})
			})
			ui.Dynamic(func() {
				_ = alphaRev.Get()
				if p.alphaAskResult != nil {
					resultText("alphaXiv answer", p.alphaAskResult.Command, p.alphaAskResult.RawOutput, p.alphaAskResult.Error)
				}
			})
			ui.Row().Style(style.Wrap(true), style.Gap(portrait.Form.Gap)).Children(func() {
				input("alpha-repo", "Repository URL", repoURLSig, "https://github.com/…").Style(style.Basis(150), style.Grow(1))
				input("alpha-file", "Repository file", filePathSig, "Optional file path").Style(style.Basis(150), style.Grow(1))
				panelButton("Inspect code", "Inspect repository code for this paper").Disabled(func() bool {
					_ = cliRev.Get()
					return s.cliBusy || repoURLSig.Get() == ""
				}).OnClick(func() {
					p.alphaCodeAction()
				})
			})
			ui.Dynamic(func() {
				_ = alphaRev.Get()
				if p.alphaCodeResult != nil {
					resultText("alphaXiv code review", p.alphaCodeResult.Command, p.alphaCodeResult.RawOutput, p.alphaCodeResult.Error)
				}
			})
		}).Key("alpha-paper-tools")
		portrait.Disclosure("Annotations", p.alphaSectionState("alpha-annotations-open"), portrait.DisclosureSpec{}, func() {
			input("alpha-note", "Paper note", noteInputSig, "Private paper annotation")
			ui.Row().Style(style.Wrap(true), style.Gap(portrait.Form.Gap)).Children(func() {
				for _, action := range []string{"list", "get", "set", "clear"} {
					action := action
					if action == "list" {
						listOp := p.asyncOperation(asyncAlphaXivList)
						portrait.AsyncButton("research-control-alphaXiv-list", "List", "alphaXiv annotation list", portrait.AsyncButtonSpec{
							Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary},
							PendingTitle: "Listing…",
							State:        listOp,
							OnPress:      func() { p.alphaAnnotate("list") },
						}).Disabled(func() bool {
							_ = cliRev.Get()
							return s.cliBusy && !listOp.Running()
						})
					} else {
						panelButton(titleWord(action), "alphaXiv annotation "+action).Disabled(func() bool {
							_ = cliRev.Get()
							return s.cliBusy || paperIDSig.Get() == ""
						}).OnClick(func() {
							p.alphaAnnotate(action)
						})
					}
				}
			})
			portrait.AsyncResult("research-alphaxiv-list-result", p.asyncOperation(asyncAlphaXivList))
			ui.Dynamic(func() {
				_ = alphaRev.Get()
				if p.alphaAnnotation != nil {
					if p.alphaAnnotation.Parsed {
						if len(p.alphaAnnotation.Annotations) == 0 && p.alphaAnnotation.Note == "" {
							mutedText("No annotations yet.")
						}
						for _, annotation := range p.alphaAnnotation.Annotations {
							text(portrait.Type.Meta, annotation.PaperID+" · "+annotation.Note).Style(style.TextColor(style.Palette.Text), style.Width(style.Fill), style.Wrap(true))
						}
						if p.alphaAnnotation.Note != "" {
							text(portrait.Type.Meta, p.alphaAnnotation.Note).Style(style.TextColor(style.Palette.Text), style.Width(style.Fill), style.Wrap(true))
						}
					} else {
						resultText("alphaXiv annotation", p.alphaAnnotation.Command, p.alphaAnnotation.RawOutput, p.alphaAnnotation.Error)
					}
				}
			})
		}).Key("alpha-annotations")
		ui.Dynamic(func() {
			_ = cliRev.Get()
			if s.alphaOutput != "" {
				resultText("alphaXiv", "", s.alphaOutput, s.cliError)
			}
		})
	})
}

func titleWord(value string) string {
	if value == "" {
		return ""
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func (p *panel) alphaSearch() {
	root, query, mode := p.state.root, strings.TrimSpace(p.alphaQuery), p.alphaMode
	if mode == "" {
		mode = "semantic"
	}
	p.runUpdate(func() (func(), error) {
		result, err := p.host.CLIAlphaSearch(p.window.Context(), root, query, mode)
		return func() {
			p.state.searchResult = &result
			if first := firstAlphaPaper(result); first != nil && p.alphaPaperID == "" {
				p.setAlphaPaperID(first.ID)
			}
		}, err
	})
}

func firstAlphaPaper(result feynman.CLIAlphaSearchResult) *feynman.CLIAlphaPaper {
	for _, group := range result.Groups {
		if len(group.Papers) > 0 {
			return &group.Papers[0]
		}
	}
	if len(result.Papers) > 0 {
		return &result.Papers[0]
	}
	return nil
}

func (p *panel) alphaResults(result feynman.CLIAlphaSearchResult) {
	c := ui.Current()
	if !result.Parsed {
		resultText("alphaXiv search", result.Command, result.RawOutput, result.Error)
		return
	}
	cardPad := portrait.TokensOf(c).GenUI.CardPadding
	groups := result.Groups
	if len(groups) == 0 {
		groups = []feynman.CLIAlphaSearchGroup{{Mode: result.Mode, Papers: result.Papers}}
	}
	for i, group := range groups {
		ui.Column().Key(fmt.Sprintf("alpha-group-%d", i)).Style(style.Gap(4), style.Padding(6, 0)).Children(func() {
			if group.Mode != "" && len(groups) > 1 {
				text(portrait.Type.Meta, group.Mode).Style(style.FontWeight(600), style.TextColor(style.Palette.Accent))
			}
			if len(group.Papers) == 0 {
				mutedText("No matching alphaXiv papers.")
			}
			for _, paper := range group.Papers {
				paper := paper
				portrait.RaisedCard().Key("alpha-paper-"+paper.ID).Style(style.Gap(3), style.Padding(cardPad)).Children(func() {
					text(portrait.Type.UI, paper.Title).Style(style.FontWeight(600), style.TextColor(style.Palette.Text), style.Width(style.Fill), style.Wrap(true))
					meta := strings.Join(nonEmpty(paper.Authors, paper.Published, paper.ID), " · ")
					mutedText(meta)
					if paper.Summary != "" {
						markdown.View(paper.Summary, markdownOptions(&markdown.Options{})).Key("alpha-summary-" + paper.ID).Style(style.Width(style.Fill))
					}
					ui.Row().Style(style.Wrap(true), style.Gap(4)).Children(func() {
						portrait.SecondaryButton("Inspect", "Inspect paper "+paper.ID).Disabled(func() bool {
							_ = p.state.cliRevSignal().Get()
							return paper.ID == "" || p.state.cliBusy
						}).OnClick(func() {
							p.setAlphaPaperID(paper.ID)
							p.alphaInspect()
						})
						portrait.SecondaryButton("Cite in Chat", "Insert paper citation into Feynman chat").OnClick(func() {
							p.state.setDraft(strings.TrimSpace(p.state.draft + "\n\n" + paperCitation(paper)))
							p.state.setSelectedTab("chat")
						})
					})
				})
			}
		})
	}
}

func nonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func (p *panel) alphaInspect() {
	root, id, full := p.state.root, strings.TrimSpace(p.alphaPaperID), p.alphaFullText
	p.runUpdate(func() (func(), error) {
		result, err := p.host.CLIAlphaGet(p.window.Context(), root, id, full)
		return func() {
			p.state.paperResult = &result
			if result.Annotation != "" {
				p.setAlphaNoteInput(result.Annotation)
			}
		}, err
	})
}

func (p *panel) alphaPaper(result feynman.CLIAlphaPaperResult) {
	c := ui.Current()
	if !result.Parsed {
		resultText("alphaXiv paper", result.Command, result.RawOutput, result.Error)
		return
	}
	cardPad := portrait.TokensOf(c).GenUI.CardPadding
	portrait.RaisedCard().Key("alpha-paper-result").Style(style.Gap(portrait.Form.HelpGap), style.Padding(cardPad)).Children(func() {
		text(portrait.Type.UI, result.Title).Style(style.FontWeight(600), style.TextColor(style.Palette.Text), style.Width(style.Fill), style.Wrap(true))
		mutedText(result.PaperID + map[bool]string{true: " · full text", false: " · abstract"}[result.FullText])
		if result.Content != "" {
			markdown.View(result.Content, markdownOptions(&markdown.Options{WrapCode: true})).Key("alpha-paper-content").Style(style.Width(style.Fill))
		}
		cite := panelButton("Cite in Chat", "Insert paper details into the Feynman prompt").Style(style.AlignSelf(style.Start))
		cite.OnClick(func() {
			p.state.setDraft(strings.TrimSpace(p.state.draft + "\n\nalphaXiv paper " + result.PaperID + ": " + result.Title + "\n" + result.Content))
			p.state.setSelectedTab("chat")
		})
	})
}

func paperCitation(paper feynman.CLIAlphaPaper) string {
	parts := []string{"alphaXiv paper " + paper.ID + ": " + paper.Title}
	if paper.Authors != "" {
		parts = append(parts, "Authors: "+paper.Authors)
	}
	if paper.URL != "" {
		parts = append(parts, "URL: "+paper.URL)
	}
	if paper.Summary != "" {
		parts = append(parts, paper.Summary)
	}
	return strings.Join(parts, "\n")
}

func (p *panel) alphaAskAction() {
	root, id, question := p.state.root, strings.TrimSpace(p.alphaPaperID), strings.TrimSpace(p.alphaQuestion)
	p.runUpdate(func() (func(), error) {
		result, err := p.host.CLIAlphaAsk(p.window.Context(), root, id, question)
		return func() {
			p.alphaAskResult = &result
			p.bumpAlpha()
		}, err
	})
}

func (p *panel) alphaCodeAction() {
	root, repo, path := p.state.root, strings.TrimSpace(p.alphaRepoURL), strings.TrimSpace(p.alphaFilePath)
	p.runUpdate(func() (func(), error) {
		result, err := p.host.CLIAlphaCode(p.window.Context(), root, repo, path)
		return func() {
			p.alphaCodeResult = &result
			p.bumpAlpha()
		}, err
	})
}

func (p *panel) alphaAnnotate(action string) {
	root, id := p.state.root, strings.TrimSpace(p.alphaPaperID)
	note := ""
	if action == "set" {
		note = strings.TrimSpace(p.alphaNoteInput)
	}
	run := func() (string, func(), error) {
		var result feynman.CLIAlphaAnnotateResult
		var err error
		if p.alphaAnnotateFn != nil {
			result, err = p.alphaAnnotateFn(action, id, note)
		} else {
			result, err = p.host.CLIAlphaAnnotate(p.window.Context(), root, action, id, note)
		}
		apply := func() {
			p.alphaAnnotation = &result
			if action == "get" && result.Note != "" {
				p.setAlphaNoteInput(result.Note)
			}
			if action == "clear" {
				p.setAlphaNoteInput("")
			}
			p.bumpAlpha()
		}
		return alphaAnnotationsResult(len(result.Annotations)), apply, err
	}
	if action == "list" {
		p.runUpdateFeedback(asyncAlphaXivList, run)
		return
	}
	p.runUpdate(func() (func(), error) {
		_, apply, err := run()
		return apply, err
	})
}
