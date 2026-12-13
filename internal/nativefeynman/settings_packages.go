package nativefeynman

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p *panel) packageSettings() {
	s := p.state
	cliRev := s.cliRevSignal()
	targetSig := p.packageTargetSignal()
	ui.Watch(targetSig.Get, func(v, _ string) { p.packageTarget = v })

	portrait.SettingsCardGroup("Packages", func(rows *portrait.Rows) {
		rows.Row(portrait.RowSpec{Title: "Workflows, skills and extensions"}, nil)
		ui.Dynamic(func() {
			_ = cliRev.Get()
			if s.packages != nil {
				if !s.packages.Parsed {
					rows.Row(portrait.RowSpec{Title: s.packages.Command, Stacked: true}, func() {
						resultText("Package list", s.packages.Command, s.packages.RawOutput, s.packages.Error)
					})
				} else {
					for _, item := range s.packages.Packages {
						item := item
						rows.Row(portrait.RowSpec{Title: item.Name, Description: item.Kind + " · " + item.Description}, func() {
							ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
								action := "install"
								label := "Install"
								if item.Installed {
									action, label = "remove", "Remove"
								}
								portrait.ButtonWith(label, label+" "+item.Name, portrait.ButtonSpec{
									Look: portrait.ActionSecondary, DangerText: item.Installed, Size: portrait.Sizes.Regular, Disabled: s.cliBusy,
								}).OnClick(func() {
									p.packageAction(action, item.Name)
								})
								if item.Installed {
									portrait.ButtonWith("Update", "Update "+item.Name, portrait.ButtonSpec{
										Look: portrait.ActionSecondary, Disabled: s.cliBusy,
									}).Key("research-control-Update").Style(style.MinWidth(0)).OnClick(func() {
										p.packageAction("update", item.Name)
									})
								}
							})
						})
					}
				}
			}
		})
		rows.Row(portrait.RowSpec{Stacked: true}, func() {
			ui.Row().Style(style.Gap(portrait.Form.Gap), style.Align(style.Center)).Children(func() {
				input("feynman-package-name", "Package name", targetSig, "Optional target").Style(style.MinWidth(portrait.Form.PopupMenuMin))
				portrait.ButtonWith("Update all", "Update all installed Feynman packages", portrait.ButtonSpec{
					Look: portrait.ActionPrimary,
					DisabledFunc: func() bool {
						_ = cliRev.Get()
						return s.cliBusy
					},
				}).OnClick(func() {
					p.packageAction("update", strings.TrimSpace(targetSig.Peek()))
				})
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
