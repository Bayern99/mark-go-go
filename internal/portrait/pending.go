package portrait

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	ShowAfter  = 300 * time.Millisecond
	MinVisible = 500 * time.Millisecond
)

type Pending struct {
	since, shown time.Time
	visible      *ui.Signal[bool]
	cancel       func()
}

func (p *Pending) Track(waiting func() bool) ui.Reader[bool] {
	c := ui.Current()
	if p.visible == nil {
		p.visible = ui.NewSignal(false)
	}
	clearTimer := func() {
		if p.cancel != nil {
			p.cancel()
			p.cancel = nil
		}
	}
	ui.OnCleanup(clearTimer)
	sync := func(w bool, initial bool) {
		clearTimer()
		now := c.Now()
		if !w {
			if p.shown.IsZero() {
				p.since = time.Time{}
				if !initial {
					p.visible.Set(false)
				}
				return
			}
			left := MinVisible - now.Sub(p.shown)
			if left > 0 {
				p.cancel = c.After(left, func() {
					p.cancel = nil
					if !ui.Untrack(waiting) {
						p.since = time.Time{}
						p.shown = time.Time{}
						p.visible.Set(false)
					}
				})
				if !initial {
					p.visible.Set(true)
				}
				return
			}
			p.since = time.Time{}
			p.shown = time.Time{}
			if !initial {
				p.visible.Set(false)
			}
			return
		}
		if p.since.IsZero() {
			p.since = now
		}
		if p.shown.IsZero() {
			left := ShowAfter - now.Sub(p.since)
			if left > 0 {
				p.cancel = c.After(left, func() {
					p.cancel = nil
					if ui.Untrack(waiting) {
						p.shown = c.Now()
						p.visible.Set(true)
					}
				})
				if !initial {
					p.visible.Set(false)
				}
				return
			}
			p.shown = now
		}
		if !initial {
			p.visible.Set(true)
		}
	}
	sync(ui.Untrack(waiting), true)
	ui.Watch(waiting, func(w, _ bool) {
		sync(w, false)
	})
	return p.visible
}
