package portrait

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type asyncPhase uint8

const (
	asyncIdle asyncPhase = iota
	asyncRunning
	asyncSucceeded
	asyncFailed
)

func (p asyncPhase) shown() bool {
	return p == asyncSucceeded || p == asyncFailed
}

type AsyncOperation struct {
	phase       asyncPhase
	result      string
	repeat      bool
	last        string
	lastFailed  bool
	settled     bool
	completedAt time.Time
	ver         uint64
	sig         *ui.Signal[uint64]
}

func NewAsyncOperation() *AsyncOperation {
	return &AsyncOperation{sig: ui.NewSignal(uint64(0))}
}

func (o *AsyncOperation) notify() {
	o.ver++
	if o.sig != nil {
		o.sig.Set(o.ver)
	}
}

func (o *AsyncOperation) bind() *ui.Signal[uint64] {
	if o == nil {
		return nil
	}
	if o.sig == nil {
		o.sig = ui.NewSignal(o.ver)
	}
	return o.sig
}

func (o *AsyncOperation) Start() bool {
	if o == nil || o.phase == asyncRunning {
		return false
	}
	o.phase = asyncRunning
	o.result = ""
	o.repeat = false
	o.completedAt = time.Time{}
	o.notify()
	return true
}

func (o *AsyncOperation) Finish(result string, err error, completedAt time.Time) {
	if o == nil {
		return
	}
	if err != nil {
		result = err.Error()
		o.phase = asyncFailed
	} else {
		o.phase = asyncSucceeded
	}
	if result == "" {
		result = "Completed"
	}
	o.repeat = o.settled && o.last == result && o.lastFailed == (err != nil)
	o.result = result
	o.last, o.lastFailed, o.settled = result, err != nil, true
	o.completedAt = completedAt
	o.notify()
}

func (o *AsyncOperation) Reset() {
	if o == nil {
		return
	}
	o.phase = asyncIdle
	o.result = ""
	o.repeat = false
	o.last, o.lastFailed, o.settled = "", false, false
	o.completedAt = time.Time{}
	o.notify()
}

func (o *AsyncOperation) Running() bool {
	return o != nil && o.phase == asyncRunning
}

func (o *AsyncOperation) Shown() bool {
	return o != nil && o.phase.shown()
}

func (o *AsyncOperation) line() string {
	line := o.result
	if o.repeat {
		line += " · " + o.completedAt.Format("15:04:05")
	}
	return line
}

func (o *AsyncOperation) ink(tok *Tokens) s.Color {
	if o.phase == asyncFailed {
		return tok.Tones.Danger.Ink
	}
	return tok.Colors.Ink2
}

type AsyncButtonSpec struct {
	Button       ButtonSpec
	PendingTitle string
	State        *AsyncOperation
	OnPress      func()
}

func AsyncButton(key, title, label string, spec AsyncButtonSpec) ui.Element {
	sig := spec.State.bind()
	isRunning := func() bool {
		if sig != nil {
			sig.Get()
		}
		return spec.State.Running()
	}
	isLoading := func() bool { return spec.Button.Loading || isRunning() }
	sizeAttr, textAttr := buttonLayoutAttrs(spec.Button.Size, title == "" && spec.PendingTitle == "")
	b := ui.ButtonBase().Key(BoxKey(key)).Label(label).Style(sizeAttr)
	hint := spec.Button.Hint
	if hint == "" {
		hint = label
	}
	if hint != title {
		if spec.Button.NoTooltip {
			b.Description(hint)
		} else {
			Tooltip(b, hint)
		}
	}
	b.Checked(spec.Button.Selected).Busy(isLoading)
	if spec.Button.Disabled {
		b.Disabled(true)
	} else {
		b.AccessDisabled(isRunning)
	}
	look := spec.Button.Look
	if spec.Button.Disabled {
		b.DimDisabled(false)
		switch look {
		case ActionPrimary, Accent, Danger:
			look = ActionSecondary
		}
	}
	ink := pressLook(b, look, spec.Button.Selected, spec.Button.Disabled)
	if !spec.Button.Disabled && spec.Button.DangerText {
		c := ui.Current()
		b.Style(s.Dynamic(func() s.Attr {
			danger := TokensOf(c).Tones.Danger.Ink
			return s.Of(s.TextColor(danger), s.Hover(s.TextColor(danger)), s.Pressed(s.TextColor(danger)))
		}))
		ink = s.Palette.Danger
	} else if !spec.Button.Disabled && spec.Button.Ink.IsSet() {
		c := ui.Current()
		customInk := spec.Button.Ink
		b.Style(s.Dynamic(func() s.Attr {
			hi := TokensOf(c).looks[look].hoverInk
			return s.Of(s.TextColor(customInk), s.Hover(s.TextColor(hi)), s.Pressed(s.TextColor(hi)), s.FocusVisible(s.TextColor(hi)))
		}))
		ink = customInk
	}
	b.OnClick(func() {
		if spec.OnPress != nil && (spec.State == nil || spec.State.Start()) {
			spec.OnPress()
		}
	})
	b.Children(func() {
		ui.Show(isLoading, func() {
			Spinner("Loading " + label)
		}, func() {
			if spec.Button.Leading.Glyph != "" {
				GlyphWith(spec.Button.Leading, IconSizes.S, GlyphSpec{Color: ink, Disabled: spec.Button.Disabled}).Style(s.NoShrink(true))
			}
		})
		if title != "" || spec.PendingTitle != "" {
			ui.Text(func() string {
				if isRunning() && spec.PendingTitle != "" {
					return spec.PendingTitle
				}
				return title
			}).Style(textAttr)
		}
		if spec.Button.Trailing.Glyph != "" {
			GlyphWith(spec.Button.Trailing, IconSizes.S, GlyphSpec{Color: ink, Disabled: spec.Button.Disabled}).Style(s.NoShrink(true))
		}
	})
	return b
}

var (
	asyncResultBlockText  = s.Of(Type.Meta.Attr(), s.Wrap(true), s.Width(s.Fill), s.MinWidth(0))
	asyncResultInlineText = s.Of(Type.Meta.Attr(), s.MaxLines(1), s.Ellipsis("…"))
)

func AsyncResult(key string, operation *AsyncOperation) {
	asyncResult(key, operation, false)
}

func asyncResultInline(key string, operation *AsyncOperation) {
	asyncResult(key, operation, true)
}

func asyncResult(key string, operation *AsyncOperation, inline bool) {
	sig := operation.bind()
	shown := func() bool {
		if sig != nil {
			sig.Get()
		}
		return operation.Shown()
	}
	ui.Show(shown, func() {
		line := func() string {
			if sig != nil {
				sig.Get()
			}
			return operation.line()
		}
		row := ui.Row().Key(key).Role(ui.RoleStatus).Label(line).Style(s.Radius(Radii.S))
		if inline {
			row.Style(s.NoShrink(true))
		}
		var completedAt time.Time
		ui.Effect(func() {
			if sig != nil {
				sig.Get()
			}
			completedAt = operation.completedAt
			row.Repaint()
		})
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			if p.Preferences().ReduceMotion || completedAt.IsZero() {
				return
			}
			tok := TokensIn(p)
			elapsed := max(p.Now().Sub(completedAt), 0)
			if elapsed >= tok.Highlights.Jump.Duration {
				return
			}
			p.Fill(r, tok.Highlights.Jump.At(elapsed), Radii.S)
			p.RepaintNext()
		})
		textStyle := asyncResultBlockText
		if inline {
			textStyle = asyncResultInlineText
		}
		c := ui.Current()
		row.Children(func() {
			ui.Text(line).Style(textStyle, s.TextColor(func() s.Color {
				if sig != nil {
					sig.Get()
				}
				return operation.ink(TokensOf(c))
			}))
		})
	})
}
