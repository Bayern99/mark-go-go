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
	o.result = result
	o.hasResult = true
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
	o.completedAt = time.Time{}
}

func (o *AsyncOperation) Running() bool {
	return o != nil && o.running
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
	if operation == nil || !operation.hasResult {
		return
	}
	line := operation.result + " · " + operation.completedAt.Format("15:04:05")
	ink := Colors.Ink2
	if operation.failed {
		ink = Tones.Danger.Ink
	}
	highlight := ui.Transparent
	if elapsed := max(c.Now().Sub(operation.completedAt), 0); Animates(c, false) && elapsed < Highlights.Jump.Duration {
		highlight = Highlights.Jump.At(elapsed)
		c.AnimationFrame()
	}
	ui.Row(c.Key(key)).Role(ui.RoleStatus).Label(line).Radius(Radii.S).Background(highlight).Children(func() {
		Type.Meta.Apply(ui.Text(c, line)).TextColor(ink).Wrap().FillWidth().MinWidth(0)
	})
}
