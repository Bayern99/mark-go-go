package nativefeynman

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func (p *panel) statusSettings(c *ui.Context) {
	s := p.state
	settingsSection(c, "Feynman CLI", "Status & diagnostics", "Feynman CLI status, doctor and setup output.", func() {
		ui.Row(c).Wrap().Gap(4).Children(func() {
			if portrait.ButtonWith(c, "Run Doctor", "Run feynman doctor", portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: s.cliBusy}).Clicked() {
				p.runSettingsUpdate(func() (func(), error) {
					result, err := p.host.CLIDoctor(p.window.Context(), s.root)
					return func() { s.doctorResult = &result }, err
				})
			}
			if portrait.ButtonWith(c.Key("research-control-Verify Preview"), "Verify Preview", "Run feynman setup preview", portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: s.cliBusy}).MinWidth(0).Clicked() {
				p.runSettingsUpdate(func() (func(), error) {
					result, err := p.host.CLISetupPreview(p.window.Context(), s.root)
					return func() { s.setupPreview = &result }, err
				})
			}
			if portrait.ButtonWith(c.Key("research-control-Run Setup in Terminal"), "Run Setup in Terminal", "Launch the Feynman setup wizard in Terminal", portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: s.cliBusy}).MinWidth(0).Clicked() {
				p.launchWizard("setup", "")
			}
			if portrait.ButtonWith(c.Key("research-control-Refresh"), "Refresh", "Refresh Feynman CLI settings", portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: s.cliBusy}).MinWidth(0).Clicked() {
				p.settingsRoot = ""
				p.loadSettings(s.root)
			}
		})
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
