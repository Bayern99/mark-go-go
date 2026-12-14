package portrait

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func ScrollEdgeMaskX(tok *Tokens, scroll *ui.ScrollState, left bool) (ui.LinearGradient, bool) {
	if scroll == nil {
		return ui.LinearGradient{}, false
	}
	visible := scroll.MaxX()-scroll.X() > Hairline
	if left {
		visible = scroll.X() > Hairline
	}
	if !visible {
		return ui.LinearGradient{}, false
	}
	if tok == nil {
		tok = defaultTokens(false)
	}
	mask := ui.LinearGradient{Angle: 90, From: s.Transparent, To: tok.Colors.Paper}
	if left {
		mask.From, mask.To = mask.To, mask.From
	}
	return mask, true
}
