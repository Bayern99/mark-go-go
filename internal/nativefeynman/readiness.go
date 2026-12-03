package nativefeynman

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/agent/feynman"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/readiness"
	"github.com/egoist/mygo/ui"
)

const asyncCheckReadiness = "check-readiness"

func (p *panel) refreshReadiness() readiness.Readiness {
	check := p.readinessFn
	if check == nil {
		check = feynman.CheckReadiness
	}
	p.readiness = check()
	if p.readiness.State == readiness.NotInstalled && p.state != nil {
		p.state.status = statusOffline
	}
	if p.window != nil && p.window.Native() != nil {
		p.window.Native().Invalidate()
	}
	return p.readiness
}

func (p *panel) checkReadinessAgain() {
	result := p.refreshReadiness()
	message := "Feynman CLI found"
	if result.State == readiness.NotInstalled {
		message = "Feynman CLI is still not installed"
	}
	p.finishAsync(asyncCheckReadiness, message, nil)
}

func (p *panel) setupCard(c *ui.Context, compact bool) {
	if p.readiness.State != readiness.NotInstalled {
		return
	}
	key := "feynman-cli-setup"
	if compact {
		key += "-compact"
	}
	card := portrait.RaisedCard(c.Key(key)).Role(ui.RoleGroup).Label("Feynman CLI setup").FillWidth().Gap(portrait.Form.Gap).Padding(portrait.Form.PadX).Radius(portrait.Radii.L)
	card.Children(func() {
		text(c, portrait.Type.UI, "Feynman CLI is not installed").FontWeight(600).TextColor(portrait.Colors.Ink).Wrap()
		if !compact {
			text(c, portrait.Type.Meta, p.readiness.Detail).TextColor(portrait.Colors.Ink2).Wrap()
			if len(p.readiness.SearchedDirs) > 0 {
				text(c, portrait.Type.Meta, "Searched: "+strings.Join(p.readiness.SearchedDirs, ", ")).TextColor(portrait.Colors.Ink2).Wrap()
			}
			ui.Row(c).Wrap().Gap(portrait.Form.Gap).Children(func() {
				portrait.AsyncButton(c, "research-control-Check again", "Check again", "Check Feynman CLI again", portrait.AsyncButtonSpec{
					Button:       portrait.ButtonSpec{Look: portrait.ActionPrimary},
					PendingTitle: "Checking…",
					State:        p.asyncOperation(asyncCheckReadiness),
					OnPress:      p.checkReadinessAgain,
				})
				if p.readiness.Action != nil && p.readiness.Action.URL != "" {
					address := p.readiness.Action.URL
					if portrait.ButtonWith(c.Key("feynman-install-guide"), "Installation guide", "Open the Feynman installation guide", portrait.ButtonSpec{Look: portrait.ActionSecondary}).Clicked() {
						c.OpenURL(address)
					}
				}
			})
			portrait.AsyncResult(c, "research-check-readiness-result", p.asyncOperation(asyncCheckReadiness))
			return
		}
		if draft := strings.TrimSpace(p.state.draft); draft != "" {
			text(c, portrait.Type.Meta, "Draft kept · “"+draft+"”").TextColor(portrait.Colors.Ink2).MaxLines(2).Ellipsis("…").Wrap()
		}
		if portrait.ButtonWith(c.Key("feynman-open-settings"), "Open Feynman settings", "Open Feynman settings", portrait.ButtonSpec{Look: portrait.Link, Size: portrait.Sizes.Compact}).AlignSelf(ui.Start).Clicked() {
			p.openSettings("models", c.KeyboardInput())
		}
	})
}
