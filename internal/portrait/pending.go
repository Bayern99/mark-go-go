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
}

func (p *Pending) Visible(c *ui.Context, waiting bool) bool {
	now := c.Now()
	if !waiting {
		if p.shown.IsZero() {
			p.since = time.Time{}
			return false
		}
		left := MinVisible - now.Sub(p.shown)
		if left > 0 {
			c.After(left)
			return true
		}
		*p = Pending{}
		return false
	}
	if p.since.IsZero() {
		p.since = now
	}
	if p.shown.IsZero() {
		left := ShowAfter - now.Sub(p.since)
		if left > 0 {
			c.After(left)
			return false
		}
		p.shown = now
	}
	return true
}
