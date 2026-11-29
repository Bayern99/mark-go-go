package nativeeditor

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func documentTheme(t *ui.Theme, mode Mode) *editor.Theme {
	th := *portrait.CodeTheme(t)
	th.Background, th.Text, th.Cursor, th.Selection = t.Background, t.Text, t.Accent, t.Selection
	colorTokens(&th, t.Accent, editor.TokenKeyword, editor.TokenString, editor.TokenCode, editor.TokenTag)
	colorTokens(&th, t.Warning, editor.TokenNumber, editor.TokenConstant)
	th.Tokens[editor.TokenDeleted].Color = t.TextMuted
	if mode == Preview {
		th.Tokens[editor.TokenCode].Family = portrait.FontMono
	}
	if mode == Markdown {
		colorTokens(&th, portrait.Colors.Ink3, editor.TokenMeta, editor.TokenPunctuation, editor.TokenOperator)
		th.Tokens[editor.TokenInvalid].Color = t.Danger
	}
	return &th
}

func colorTokens(th *editor.Theme, color ui.Color, kinds ...editor.TokenKind) {
	for _, kind := range kinds {
		th.Tokens[kind].Color = color
	}
}
