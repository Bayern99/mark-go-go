package nativegenui

import (
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

type statementStream struct {
	library *openuilang.Library
	stream  *openuilang.Stream
	session *openuilang.Session
	text    string
}

func newStatementStream() (*statementStream, error) {
	library, err := genuikit.Library()
	if err != nil {
		return nil, err
	}
	return &statementStream{library: library, stream: library.NewStream(), session: openuilang.NewSession()}, nil
}

func (s *statementStream) Push(preview genui.StatementPreview) *Surface {
	text := strings.Join(preview.Statements, "\n")
	if text != "" {
		text += "\n"
	}
	chunk, appendOnly := strings.CutPrefix(text, s.text)
	if !appendOnly {
		s.stream = s.library.NewStream()
		s.session = openuilang.NewSession()
	}
	program := s.stream.Push(chunk)
	s.text = text
	return newStatementSurface(program, preview.Sources, "", nil, s.session)
}
