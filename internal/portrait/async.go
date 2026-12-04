package portrait

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type AsyncOperation struct {
	running     bool
	result      string
	failed      bool
	hasResult   bool
	repeat      bool
	last        string
	lastFailed  bool
	settled     bool
	completedAt time.Time
}

func (o *AsyncOperation) Start() bool {
	if o == nil || o.running {
		return false
	}
	o.running = true
	o.result = ""
	o.failed = false
	o.hasResult = false
	o.repeat = false
	o.completedAt = time.Time{}
	return true
}

func (o *AsyncOperation) Finish(result string, err error, completedAt time.Time) {
	if o == nil {
		return
	}
	o.running = false
	o.failed = err != nil
	if err != nil {
		result = err.Error()
	}
	if result == "" {
		result = "Completed"
	}
	o.repeat = o.settled && o.last == result && o.lastFailed == (err != nil)
	o.result = result
	o.hasResult = true
	o.last, o.lastFailed, o.settled = result, err != nil, true
	o.completedAt = completedAt
}

func (o *AsyncOperation) Reset() {
	if o == nil {
		return
	}
	o.running = false
	o.result = ""
	o.failed = false
	o.hasResult = false
	o.repeat = false
	o.last, o.lastFailed, o.settled = "", false, false
	o.completedAt = time.Time{}
}

func (o *AsyncOperation) Running() bool {
	return o != nil && o.running
}

func (o *AsyncOperation) Shown() bool {
	return o != nil && o.hasResult
}

func (o *AsyncOperation) line() string {
	line := o.result
	if o.repeat {
		line += " · " + o.completedAt.Format("15:04:05")
	}
	return line
}

func (o *AsyncOperation) ink() ui.Color {
	if o.failed {
		return Tones.Danger.Ink
	}
	return Colors.Ink2
}

func (o *AsyncOperation) highlight(c *ui.Context) ui.Color {
	elapsed := max(c.Now().Sub(o.completedAt), 0)
	if !Animates(c, false) || elapsed >= Highlights.Jump.Duration {
		return ui.Transparent
	}
	c.AnimationFrame()
	return Highlights.Jump.At(elapsed)
}

type AsyncButtonSpec struct {
	Button       ButtonSpec
	PendingTitle string
	State        *AsyncOperation
	OnPress      func()
}

func AsyncButton(c *ui.Context, key, title, label string, spec AsyncButtonSpec) ui.Element {
	running := spec.State.Running()
	buttonSpec := spec.Button
	buttonSpec.Loading = buttonSpec.Loading || running
	buttonSpec.Disabled = buttonSpec.Disabled || running
	if running && spec.PendingTitle != "" {
		title = spec.PendingTitle
	}
	button := ButtonWith(c.Key(key), title, label, buttonSpec)
	if button.Clicked() && spec.OnPress != nil && (spec.State == nil || spec.State.Start()) {
		spec.OnPress()
	}
	return button
}

func AsyncResult(c *ui.Context, key string, operation *AsyncOperation) {
	if !operation.Shown() {
		return
	}
	line := operation.line()
	highlight := operation.highlight(c)
	ui.Row(c.Key(key)).Role(ui.RoleStatus).Label(line).Radius(Radii.S).Background(highlight).Children(func() {
		Type.Meta.Apply(ui.Text(c, line)).TextColor(operation.ink()).Wrap().FillWidth().MinWidth(0)
	})
}

func asyncResultInline(c *ui.Context, key string, operation *AsyncOperation) {
	if !operation.Shown() {
		return
	}
	line := operation.line()
	highlight := operation.highlight(c)
	ui.Row(c.Key(key)).Role(ui.RoleStatus).Label(line).Radius(Radii.S).Background(highlight).Shrink(0).Children(func() {
		Type.Meta.Apply(ui.Text(c, line)).TextColor(operation.ink()).MaxLines(1).Ellipsis("…")
	})
}
