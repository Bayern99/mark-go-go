package usererror

import (
	"errors"
	"fmt"
)

type Message struct {
	error
}

func New(text string) error { return &Message{errors.New(text)} }

func Errorf(format string, args ...any) error {
	return &Message{fmt.Errorf(format, args...)}
}

func (m *Message) Unwrap() error { return m.error }
