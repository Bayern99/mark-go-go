package nativefeynman

import (
	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/egoist/mygo/ui"
)

func (p *panel) statusSettings(c *ui.Context) {
	s := p.state
	settingsSection(c, "Feynman CLI", "Status & diagnostics", "Feynman CLI status, doctor and setup output.", func() {
		switch p.readiness.State {
		case readiness.NotInstalled:
			portrait.SettingsStatus(c, "Diagnostics run once the Feynman CLI is installed.", portrait.Tones.Neutral)
			return
		case readiness.NeedsLogin:
			portrait.SettingsStatus(c, "Diagnostics run once Feynman has a model available.", portrait.Tones.Neutral)
			return
		}
		ui.Row(c).Wrap().Gap(4).Children(func() {
			portrait.AsyncButton(c, "research-control-Run Doctor", "Run Doctor", "Run feynman doctor", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: s.cliBusy},
				PendingTitle: "Running Doctor…",
				State:        p.asyncOperation(asyncRunDoctor),
				OnPress:      p.runDoctor,
			})
			portrait.AsyncButton(c, "research-control-Verify Preview", "Verify Preview", "Run feynman setup preview", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: s.cliBusy},
				PendingTitle: "Verifying Preview…",
				State:        p.asyncOperation(asyncVerifyPreview),
				OnPress:      p.verifyPreview,
			}).MinWidth(0)
			if portrait.ButtonWith(c.Key("research-control-Run Setup in Terminal"), "Run Setup in Terminal", "Launch the Feynman setup wizard in Terminal", portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: s.cliBusy}).MinWidth(0).Clicked() {
				p.launchWizard("setup", "")
			}
			portrait.AsyncButton(c, "research-control-Refresh", "Refresh", "Refresh Feynman CLI settings", portrait.AsyncButtonSpec{
				Button:       portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: s.cliBusy},
				PendingTitle: "Refreshing…",
				State:        p.asyncOperation(asyncDiagnosticsRefresh),
				OnPress:      p.refreshDiagnostics,
			}).MinWidth(0)
		})
		portrait.AsyncResult(c, "research-diagnostics-refresh-result", p.asyncOperation(asyncDiagnosticsRefresh))
		portrait.AsyncResult(c, "research-run-doctor-result", p.asyncOperation(asyncRunDoctor))
		portrait.AsyncResult(c, "research-verify-preview-result", p.asyncOperation(asyncVerifyPreview))
		if s.cliStatus == nil {
			portrait.SettingsStatus(c, "Feynman CLI status has not loaded.", portrait.Tones.Neutral)
		} else if s.cliStatus.Parsed {
			for _, section := range s.cliStatus.Sections {
				portrait.Disclosure(c.Key("cli-status-"+section.Title), section.Title, p.collapsibleState("cli-status-"+section.Title), portrait.DisclosureSpec{}, func() {
					for _, entry := range section.Entries {
						ui.Row(c).Gap(portrait.Form.Gap).Children(func() {
							portrait.Caption(c, entry.Key).Grow(1)
							text(c, portrait.Type.Meta, entry.Value).TextColor(portrait.Colors.Ink).FillWidth()
						})
					}
				})
			}
		} else {
			resultText(c, s.cliStatus.Command, s.cliStatus.RawOutput, s.cliStatus.Error)
		}
		if s.doctorResult != nil {
			if s.doctorResult.Parsed {
				status, tone := "Needs attention", portrait.Tones.Warning
				if s.doctorResult.Healthy {
					status, tone = "Healthy", portrait.Tones.Success
				}
				portrait.SettingsStatus(c, "Doctor · "+status, tone)
				for _, issue := range s.doctorResult.Issues {
					portrait.Alert(c, portrait.Tones.Warning, "Doctor issue", issue)
				}
			} else {
				resultText(c, s.doctorResult.Command, s.doctorResult.RawOutput, s.doctorResult.Error)
			}
		}
		if s.setupPreview != nil {
			resultText(c, s.setupPreview.Command, s.setupPreview.RawOutput, s.setupPreview.Error)
		}
	})
}

func (p *panel) refreshDiagnostics() {
	if p.state.cliBusy {
		p.finishAsync(asyncDiagnosticsRefresh, "", errFeynmanBusy)
		return
	}
	done := func(err error) { p.finishAsync(asyncDiagnosticsRefresh, "Settings refreshed", err) }
	if p.settingsRefreshFn != nil {
		p.settingsRefreshFn(done)
		return
	}
	p.settingsRoot = ""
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
