package nativefeynman

import (
	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p *panel) statusSettings() {
	c := ui.Current()
	p.bindContext(c)
	s := p.state
	cliRev := s.cliRevSignal()
	readinessSig := p.readinessSignal()
	settingsSection("Feynman CLI", "Status & diagnostics", "Feynman CLI status, doctor and setup output.", func() {
		ui.Show(func() bool {
			return feynmanDependencyReadiness(readinessSig.Get().State).needsSetup()
		}, func() {
			ui.Dynamic(func() {
				portrait.SettingsStatus("Diagnostics run once the Setup card above is resolved.", portrait.TokensOf(c).Tones.Neutral)
			})
		}, func() {
			doctorOp := p.asyncOperation(asyncRunDoctor)
			previewOp := p.asyncOperation(asyncVerifyPreview)
			refreshOp := p.asyncOperation(asyncDiagnosticsRefresh)
			ui.Row().Style(style.Wrap(true), style.Gap(4)).Children(func() {
				portrait.AsyncButton("research-control-Run Doctor", "Run Doctor", "Run feynman doctor", portrait.AsyncButtonSpec{
					Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary},
					PendingTitle: "Running Doctor…",
					State:        doctorOp,
					OnPress:      p.runDoctor,
				}).Disabled(func() bool {
					_ = cliRev.Get()
					return s.cliBusy && !doctorOp.Running()
				})
				portrait.AsyncButton("research-control-Verify Preview", "Verify Preview", "Run feynman setup preview", portrait.AsyncButtonSpec{
					Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary},
					PendingTitle: "Verifying Preview…",
					State:        previewOp,
					OnPress:      p.verifyPreview,
				}).Style(style.MinWidth(0)).Disabled(func() bool {
					_ = cliRev.Get()
					return s.cliBusy && !previewOp.Running()
				})
				portrait.ButtonWith("Run Setup in Terminal", "Launch the Feynman setup wizard in Terminal", portrait.ButtonSpec{
					Look: portrait.ActionSecondary,
				}).Key("research-control-Run Setup in Terminal").Style(style.MinWidth(0)).Disabled(func() bool {
					_ = cliRev.Get()
					return s.cliBusy
				}).OnClick(func() {
					p.launchWizard("setup", "")
				})
				portrait.AsyncButton("research-control-Refresh", "Refresh", "Refresh Feynman CLI settings", portrait.AsyncButtonSpec{
					Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary},
					PendingTitle: "Refreshing…",
					State:        refreshOp,
					OnPress:      p.refreshDiagnostics,
				}).Style(style.MinWidth(0)).Disabled(func() bool {
					_ = cliRev.Get()
					return s.cliBusy && !refreshOp.Running()
				})
			})
			portrait.AsyncResult("research-diagnostics-refresh-result", refreshOp)
			portrait.AsyncResult("research-run-doctor-result", doctorOp)
			portrait.AsyncResult("research-verify-preview-result", previewOp)
			ui.Dynamic(func() {
				tok := portrait.TokensOf(c)
				_ = cliRev.Get()
				if s.cliStatus == nil {
					portrait.SettingsStatus("Feynman CLI status has not loaded.", tok.Tones.Neutral)
				} else if s.cliStatus.Parsed {
					for _, section := range s.cliStatus.Sections {
						section := section
						portrait.Disclosure(section.Title, p.collapsibleState("cli-status-"+section.Title), portrait.DisclosureSpec{}, func() {
							for _, entry := range section.Entries {
								ui.Row().Style(style.Gap(portrait.Form.Gap)).Children(func() {
									portrait.Caption(entry.Key).Style(style.Grow(1))
									text(portrait.Type.Meta, entry.Value).Style(style.TextColor(style.Palette.Text), style.Width(style.Fill))
								})
							}
						}).Key("cli-status-" + section.Title)
					}
				} else {
					resultText("Feynman CLI status", s.cliStatus.Command, s.cliStatus.RawOutput, s.cliStatus.Error)
				}
				if s.doctorResult != nil {
					if s.doctorResult.Parsed {
						status, tone := "Needs attention", tok.Tones.Warning
						if s.doctorResult.Healthy {
							status, tone = "Healthy", tok.Tones.Success
						}
						portrait.SettingsStatus("Doctor · "+status, tone)
						for _, issue := range s.doctorResult.Issues {
							portrait.Alert(tok.Tones.Warning, "Doctor issue", issue)
						}
					} else {
						resultText("Doctor", s.doctorResult.Command, s.doctorResult.RawOutput, s.doctorResult.Error)
					}
				}
				if s.setupPreview != nil {
					resultText("Setup preview", s.setupPreview.Command, s.setupPreview.RawOutput, s.setupPreview.Error)
				}
			})
		})
	})
}

func (p *panel) refreshDiagnostics() {
	if p.state.cliBusy {
		p.finishAsync(asyncDiagnosticsRefresh, "", errFeynmanBusy)
		return
	}
	done := func(err error) { p.finishAsync(asyncDiagnosticsRefresh, "Settings refreshed", err) }
	p.settingsRoot = ""
	p.invalidateSettingsCache()
	p.loadSettings(p.state.root, done)
}

func (p *panel) runDoctor() {
	s, ctx, doctor := p.state, p.window.Context(), p.doctorFn
	if doctor == nil {
		doctor = func() (feynman.CLIDoctorResult, error) { return p.host.CLIDoctor(ctx, s.root) }
	}
	p.runSettingsFeedback(asyncRunDoctor, func() (string, func(), error) {
		result, err := doctor()
		message := "Needs attention"
		if result.Healthy {
			message = "Healthy"
		}
		return message, func() { s.doctorResult = &result }, err
	})
}

func (p *panel) verifyPreview() {
	s, ctx, preview := p.state, p.window.Context(), p.previewFn
	if preview == nil {
		preview = func() (feynman.CLICommandResult, error) { return p.host.CLISetupPreview(ctx, s.root) }
	}
	p.runSettingsFeedback(asyncVerifyPreview, func() (string, func(), error) {
		result, err := preview()
		message := firstNonEmpty(result.Summary, "Preview verified")
		return message, func() { s.setupPreview = &result }, err
	})
}
