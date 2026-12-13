package nativefeynman

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

func (p *panel) confirmationReturn(key string) *ui.Element {
	if p.confirmationReturns == nil {
		p.confirmationReturns = make(map[string]*ui.Element)
	}
	if p.confirmationReturns[key] == nil {
		p.confirmationReturns[key] = new(ui.Element)
	}
	return p.confirmationReturns[key]
}

func (p *panel) confirmOnClick(key string, trigger ui.Element, spec portrait.ConfirmSpec) {
	returnFocus := p.confirmationReturn(key)
	trigger.Ref(returnFocus)
	trigger.OnClick(func() {
		spec.Return = returnFocus
		p.confirmationSpec = spec
		p.confirmationSpecSignal().Set(spec)
		p.confirmationOpen = true
		p.confirmationOpenSignal().Set(true)
	})
}

func (p *panel) drawConfirmation() {
	openSig := p.confirmationOpenSignal()
	specSig := p.confirmationSpecSignal()
	ui.Watch(openSig.Get, func(v, _ bool) {
		p.confirmationOpen = v
	})
	ui.Dynamic(func() {
		spec := specSig.Get()
		spec.OnConfirm = func() {
			if p.confirmationSpec.OnConfirm != nil {
				p.confirmationSpec.OnConfirm()
			}
		}
		portrait.Confirm(openSig, spec)
	})
}
