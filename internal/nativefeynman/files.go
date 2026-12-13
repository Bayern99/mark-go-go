package nativefeynman

import (
	"path/filepath"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/review"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p *panel) files() {
	c := ui.Current()
	p.bindContext(c)
	stateSig := p.stateSignal()
	ui.Dynamic(func() {
		s := stateSig.Get()
		loadingSig := s.filesLoadingSignal()
		errorSig := s.filesErrorSignal()
		artifactsSig := s.artifactsSignal()
		statusSig := s.statusSignal()

		ui.Row().Key("research-files-heading").Style(style.Gap(portrait.Form.Gap), style.Margin(0, 0, portrait.Form.Gap, 0), style.Align(style.Center)).Children(func() {
			sectionTitle("Research files")
			ui.Row().Style(style.Grow(1))
			filesOp := p.asyncOperation(asyncFilesRefresh)
			portrait.AsyncButton("research-files-Refresh", "Refresh", "Refresh research artifacts", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary},
				PendingTitle: "Refreshing…",
				State:        filesOp,
				OnPress:      p.refreshFilesFeedback,
			}).Disabled(func() bool {
				return (loadingSig.Get() || statusSig.Get() == statusWorking) && !filesOp.Running()
			})
			panelButton("Open folder", "Reveal the research output folder").OnClick(func() {
				p.run(func() error { return p.host.RevealOutputs(p.window.Context(), s.root) })
			})
		})
		portrait.AsyncResult("research-files-refresh-result", p.asyncOperation(asyncFilesRefresh))
		ui.Show(func() bool { return errorSig.Get() != "" }, func() {
			ui.Dynamic(func() {
				portrait.Alert(portrait.TokensOf(c).Tones.Danger, "Research files", errorSig.Get())
			})
		})
		ui.ScrollView().Key("research-artifacts").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).TrackScroll(p.filesScrollState()).Label("Research files and recovery").Children(func() {
			ui.Show(func() bool { return loadingSig.Get() && len(artifactsSig.Get()) == 0 }, func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(portrait.Form.DialogPad)).Children(func() {
					portrait.Empty(portrait.EmptySpec{Icon: portrait.IconFolderOpen, Title: "Loading research files…"})
				})
			})
			ui.Show(func() bool { return len(artifactsSig.Get()) == 0 && !loadingSig.Get() && errorSig.Get() == "" }, func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(portrait.Form.DialogPad)).Children(func() {
					portrait.Empty(portrait.EmptySpec{Icon: portrait.IconFileText, Title: "No research files yet", Description: "Completed research files appear here."})
				})
			})
			ui.Show(func() bool { return len(artifactsSig.Get()) > 0 }, func() {
				list := portrait.RaisedCard().Style(style.Width(style.Fill), style.Padding(0), style.Radius(portrait.Radii.L), style.Overflow(style.Clip))
				list.Children(func() {
					ui.Dynamic(func() {
						for i, file := range artifactsSig.Get() {
							if i > 0 {
								ui.Box().Style(
									style.Width(style.Fill),
									style.Height(portrait.Hairline),
									portrait.BackgroundStyle(func(t *portrait.Tokens) style.Color { return t.Colors.Line }),
								)
							}
							p.fileRow(file)
						}
					})
				})
			})
		})
	})
}

func (p *panel) fileRow(file review.ResearchArtifact) {
	c := ui.Current()
	statusSig := p.state.statusSignal()
	action, hint := "Open", "Open the published research file."
	icon := portrait.IconFileText
	if file.Missing {
		action, hint, icon = "Restore", "The published workspace file was removed. Restore copies the saved artifact back into its original path.", portrait.IconArrowCounterClockwise
	} else if file.Proposal {
		action, hint, icon = "Review", "A Feynman edit is available. Review submits it to the shared document review panel.", portrait.IconSparkle
	}
	row := ui.Column().Key("research-file-"+file.Path).Style(style.Width(style.Fill), style.Gap(portrait.Form.HelpGap), style.Padding(portrait.Form.AreaPadY, portrait.Form.PadX))
	row.Children(func() {
		ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
			portrait.Glyph(icon, portrait.IconSizes.M, style.Palette.Accent).Style(style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				portrait.Tooltip(text(portrait.Type.UI, filepath.Base(file.Path)).Style(style.FontWeight(500), style.TextColor(style.Palette.Text), style.MaxLines(1), style.Ellipsis("…")), file.Path+" · "+hint)
				if strings.Contains(file.Path, "/") {
					portrait.Caption(file.Path[:strings.LastIndex(file.Path, "/")]).Style(style.MaxLines(1), style.Ellipsis("…"))
				}
			})
			if file.Error == "" && (file.Missing || file.Target != "") {
				description := "Open the workspace target and prepare its review proposal"
				if file.Missing {
					description = "Restore the deleted research artifact"
				}
				portrait.ButtonWith(action, description, portrait.ButtonSpec{Look: portrait.ActionSecondary, Size: portrait.Sizes.Regular}).
					Disabled(func() bool { return statusSig.Get() == statusWorking && (file.Proposal || file.Missing) }).
					OnClick(func() { p.openArtifact(file) })
			}
		})
		if file.Error != "" {
			ui.Dynamic(func() {
				portrait.Alert(portrait.TokensOf(c).Tones.Danger, file.Path, file.Error)
			})
		}
	})
}
