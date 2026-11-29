package nativefeynman

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func (p *panel) packageSettings(c *ui.Context) {
	s := p.state
	portrait.SettingsCardGroup(c, "Packages", func(rows *portrait.Rows) {
		rows.Row(portrait.RowSpec{Title: "Workflows, skills and extensions", Description: "Install and update Feynman packages."}, nil)
		if s.packages != nil {
			if !s.packages.Parsed {
				rows.Row(portrait.RowSpec{Title: s.packages.Command, Stacked: true}, func() {
					resultText(c, "", s.packages.RawOutput, s.packages.Error)
				})
			} else {
				for _, item := range s.packages.Packages {
					rows.Row(portrait.RowSpec{Title: item.Name, Description: item.Kind + " · " + item.Description}, func() {
						ui.Row(c).Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
							action := "install"
							label := "Install"
							if item.Installed {
								action, label = "remove", "Remove"
							}
							if portrait.ButtonWith(c, label, label+" "+item.Name, portrait.ButtonSpec{Look: portrait.ActionSecondary, DangerText: item.Installed, Size: portrait.Sizes.Regular, Disabled: s.cliBusy}).Clicked() {
								p.packageAction(action, item.Name)
							}
							if item.Installed && portrait.ButtonWith(c.Key("research-control-Update"), "Update", "Update "+item.Name, portrait.ButtonSpec{Look: portrait.ActionSecondary, Disabled: s.cliBusy}).MinWidth(0).Clicked() {
								p.packageAction("update", item.Name)
							}
						})
					})
				}
			}
		}
		rows.Row(portrait.RowSpec{Stacked: true}, func() {
			ui.Row(c).Gap(portrait.Form.Gap).AlignItems(ui.Center).Children(func() {
				input(c, "feynman-package-name", "Package name", &p.packageTarget, "Optional target")
				if portrait.ButtonWith(c, "Update all", "Update all installed Feynman packages", portrait.ButtonSpec{Look: portrait.ActionPrimary, Disabled: s.cliBusy}).Clicked() {
					p.packageAction("update", strings.TrimSpace(p.packageTarget))
				}
			})
		})
	})
}

func (p *panel) packageAction(action, target string) {
	root := p.state.root
	p.runSettingsUpdate(func() (func(), error) {
		result, err := p.host.CLIPackageAction(p.window.Context(), root, action, target)
		rows, rowsErr := p.host.CLIPackagesList(p.window.Context(), root)
		return func() { p.state.cliResult = firstNonEmpty(result.Summary, result.RawOutput); p.state.packages = &rows }, errorsJoin(err, rowsErr)
	})
}
