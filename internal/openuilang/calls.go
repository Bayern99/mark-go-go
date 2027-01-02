package openuilang

import "strings"

func HasCall(input, name string) bool {
	if name == "" || !strings.Contains(input, name) {
		return false
	}
	trimmed := preprocessWith(input, true)
	if trimmed == "" || !strings.Contains(trimmed, name) {
		return false
	}
	text, _ := autoClose(trimmed)
	for _, stmt := range splitStatements(tokenize(text)) {
		tokens := stmt.tokens
		for i := 0; i+1 < len(tokens); i++ {
			if tokens[i+1].t != tLParen {
				continue
			}
			if i > 0 && tokens[i-1].t == tDot {
				continue
			}
			tok := tokens[i]
			if tok.s != name {
				continue
			}
			if tok.t == tBuiltinCall || (tok.t == tType && (!isBuiltin(tok.s) || tok.s == "Action")) {
				return true
			}
		}
	}
	return false
}
