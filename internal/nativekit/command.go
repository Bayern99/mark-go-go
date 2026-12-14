package nativekit

import "github.com/egoist/mygo/ui"

type CommandSelection struct {
	Index int
	Moved bool
}

func (s *CommandSelection) Reset() {
	s.Index = 0
	s.Moved = false
}

func (s *CommandSelection) Clamp(count int) {
	s.Index = max(0, min(s.Index, count-1))
}

func (s *CommandSelection) Move(key ui.Key, count int) bool {
	if count == 0 {
		return false
	}
	switch key {
	case ui.KeyDown:
		s.Index, s.Moved = (s.Index+1)%count, true
	case ui.KeyUp:
		s.Index, s.Moved = (s.Index+count-1)%count, true
	default:
		return false
	}
	return true
}

func (s *CommandSelection) Bind(input *ui.TextInputElement, count func() int, onMove func(index int), onSubmit func(index int)) {
	if input == nil {
		return
	}
	input.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 || (ev.Key != ui.KeyDown && ev.Key != ui.KeyUp) || input.Composing() {
			return false
		}
		n := 0
		if count != nil {
			n = count()
		}
		s.Clamp(n)
		if n == 0 {
			return false
		}
		if !s.Move(ev.Key, n) {
			return false
		}
		if onMove != nil {
			onMove(s.Index)
		}
		return true
	})
	input.OnSubmit(func() {
		n := 0
		if count != nil {
			n = count()
		}
		s.Clamp(n)
		if n == 0 {
			return
		}
		if onSubmit != nil {
			onSubmit(s.Index)
		}
	})
}
