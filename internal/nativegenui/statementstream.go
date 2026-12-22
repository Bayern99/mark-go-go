package nativegenui

import (
	"slices"
	"strings"

	"github.com/Bayern99/mark-go-go/internal/genui"
	"github.com/Bayern99/mark-go-go/internal/genuikit"
	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

type statementStream struct {
	library    *openuilang.Library
	stream     *openuilang.Stream
	session    *openuilang.Session
	text       string
	statements []string
}

func newStatementStream() (*statementStream, error) {
	library, err := genuikit.Library()
	if err != nil {
		return nil, err
	}
	return &statementStream{library: library, stream: library.NewStream(), session: openuilang.NewSession()}, nil
}

func hasStatementPrefix(full, prefix []string) bool {
	return len(full) >= len(prefix) && slices.Equal(full[:len(prefix)], prefix)
}

func (s *statementStream) Push(preview genui.StatementPreview) (*Surface, bool) {
	text := strings.Join(preview.Statements, "\n")
	if text != "" {
		text += "\n"
	}
	appendOnly := hasStatementPrefix(preview.Statements, s.statements)
	chunk := text
	if appendOnly {
		chunk, appendOnly = strings.CutPrefix(text, s.text)
	}
	if !appendOnly {
		s.stream = s.library.NewStream()
		s.session = openuilang.NewSession()
		chunk = text
	}
	program := s.stream.Push(chunk)
	s.text = text
	s.statements = slices.Clone(preview.Statements)
	return newStatementSurface(program, preview.Sources, "", slices.Clone(preview.Statements), s.session), appendOnly
}
