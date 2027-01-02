package genui

import (
	"strings"
)

type canonicalTokKind uint8

const (
	cTokEOF canonicalTokKind = iota
	cTokNewline
	cTokLParen
	cTokRParen
	cTokLBrack
	cTokRBrack
	cTokLBrace
	cTokRBrace
	cTokComma
	cTokColon
	cTokDot
	cTokQuestion
	cTokEquals
	cTokOp
	cTokMinus
	cTokBang
	cTokStr
	cTokNum
	cTokKeyword
	cTokIdent
	cTokType
	cTokStateVar
	cTokBuiltinCall
	cTokOther
)

type canonicalToken struct {
	kind         canonicalTokKind
	text         string
	start        int
	end          int
	line         int
	unterminated bool
}

func isCanonDigit(c byte) bool { return c >= '0' && c <= '9' }
func isCanonAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }
func isCanonWord(c byte) bool  { return isCanonAlpha(c) || isCanonDigit(c) }

func lexCanonical(src string) []canonicalToken {
	tokens := make([]canonicalToken, 0, len(src)/4+4)
	i, n, line := 0, len(src), 1
	at := func(j int) byte {
		if j < n {
			return src[j]
		}
		return 0
	}
	for i < n {
		for i < n && (src[i] == ' ' || src[i] == '\t' || src[i] == '\r') {
			i++
		}
		if i >= n {
			break
		}
		c := src[i]
		start := i
		switch c {
		case '\n':
			tokens = append(tokens, canonicalToken{kind: cTokNewline, text: "\n", start: start, end: start + 1, line: line})
			line++
			i++
			continue
		case '(':
			tokens = append(tokens, canonicalToken{kind: cTokLParen, text: "(", start: start, end: start + 1, line: line})
			i++
			continue
		case ')':
			tokens = append(tokens, canonicalToken{kind: cTokRParen, text: ")", start: start, end: start + 1, line: line})
			i++
			continue
		case '[':
			tokens = append(tokens, canonicalToken{kind: cTokLBrack, text: "[", start: start, end: start + 1, line: line})
			i++
			continue
		case ']':
			tokens = append(tokens, canonicalToken{kind: cTokRBrack, text: "]", start: start, end: start + 1, line: line})
			i++
			continue
		case '{':
			tokens = append(tokens, canonicalToken{kind: cTokLBrace, text: "{", start: start, end: start + 1, line: line})
			i++
			continue
		case '}':
			tokens = append(tokens, canonicalToken{kind: cTokRBrace, text: "}", start: start, end: start + 1, line: line})
			i++
			continue
		case ',':
			tokens = append(tokens, canonicalToken{kind: cTokComma, text: ",", start: start, end: start + 1, line: line})
			i++
			continue
		case ':':
			tokens = append(tokens, canonicalToken{kind: cTokColon, text: ":", start: start, end: start + 1, line: line})
			i++
			continue
		case '.':
			tokens = append(tokens, canonicalToken{kind: cTokDot, text: ".", start: start, end: start + 1, line: line})
			i++
			continue
		case '?':
			tokens = append(tokens, canonicalToken{kind: cTokQuestion, text: "?", start: start, end: start + 1, line: line})
			i++
			continue
		case '+', '*', '%':
			tokens = append(tokens, canonicalToken{kind: cTokOp, text: string(c), start: start, end: start + 1, line: line})
			i++
			continue
		case '-':
			tokens = append(tokens, canonicalToken{kind: cTokMinus, text: "-", start: start, end: start + 1, line: line})
			i++
			continue
		case '=':
			if at(i+1) == '=' {
				tokens = append(tokens, canonicalToken{kind: cTokOp, text: "==", start: start, end: start + 2, line: line})
				i += 2
			} else {
				tokens = append(tokens, canonicalToken{kind: cTokEquals, text: "=", start: start, end: start + 1, line: line})
				i++
			}
			continue
		case '!':
			if at(i+1) == '=' {
				tokens = append(tokens, canonicalToken{kind: cTokOp, text: "!=", start: start, end: start + 2, line: line})
				i += 2
			} else {
				tokens = append(tokens, canonicalToken{kind: cTokBang, text: "!", start: start, end: start + 1, line: line})
				i++
			}
			continue
		case '>', '<':
			if at(i+1) == '=' {
				tokens = append(tokens, canonicalToken{kind: cTokOp, text: src[start : start+2], start: start, end: start + 2, line: line})
				i += 2
			} else {
				tokens = append(tokens, canonicalToken{kind: cTokOp, text: string(c), start: start, end: start + 1, line: line})
				i++
			}
			continue
		case '&', '|':
			end := start + 1
			if at(i+1) == c {
				end = start + 2
			}
			tokens = append(tokens, canonicalToken{kind: cTokOp, text: src[start:end], start: start, end: end, line: line})
			i = end
			continue
		case '#':
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		case '/':
			if at(i+1) == '/' {
				for i < n && src[i] != '\n' {
					i++
				}
				continue
			}
			tokens = append(tokens, canonicalToken{kind: cTokOp, text: "/", start: start, end: start + 1, line: line})
			i++
			continue
		case '"', '\'':
			quote := c
			startLine := line
			i++
			closed := false
			for i < n {
				if src[i] == '\\' {
					if i+1 < n && src[i+1] == '\n' {
						line++
					}
					i += 2
					continue
				}
				if src[i] == '\n' {
					line++
				}
				if src[i] == quote {
					i++
					closed = true
					break
				}
				i++
			}
			end := min(i, n)
			i = end
			tokens = append(tokens, canonicalToken{
				kind:         cTokStr,
				text:         src[start:end],
				start:        start,
				end:          end,
				line:         startLine,
				unterminated: !closed,
			})
			continue
		}
		if isCanonDigit(c) {
			for i < n && isCanonDigit(src[i]) {
				i++
			}
			if at(i) == '.' && isCanonDigit(at(i+1)) {
				i++
				for i < n && isCanonDigit(src[i]) {
					i++
				}
			}
			if at(i) == 'e' || at(i) == 'E' {
				j := i + 1
				if at(j) == '+' || at(j) == '-' {
					j++
				}
				if isCanonDigit(at(j)) {
					i = j
					for i < n && isCanonDigit(src[i]) {
						i++
					}
				}
			}
			tokens = append(tokens, canonicalToken{kind: cTokNum, text: src[start:i], start: start, end: i, line: line})
			continue
		}
		if (c == '$' || c == '@') && isCanonAlpha(at(i+1)) {
			i++
			for i < n && isCanonWord(src[i]) {
				i++
			}
			if c == '$' {
				tokens = append(tokens, canonicalToken{kind: cTokStateVar, text: src[start:i], start: start, end: i, line: line})
			} else {
				tokens = append(tokens, canonicalToken{kind: cTokBuiltinCall, text: src[start+1 : i], start: start, end: i, line: line})
			}
			continue
		}
		if isCanonAlpha(c) {
			for i < n && isCanonWord(src[i]) {
				i++
			}
			word := src[start:i]
			kind := cTokIdent
			switch word {
			case "true", "false", "null":
				kind = cTokKeyword
			default:
				if c >= 'A' && c <= 'Z' {
					kind = cTokType
				}
			}
			tokens = append(tokens, canonicalToken{kind: kind, text: word, start: start, end: i, line: line})
			continue
		}
		tokens = append(tokens, canonicalToken{kind: cTokOther, text: src[start : start+1], start: start, end: start + 1, line: line})
		i++
	}
	tokens = append(tokens, canonicalToken{kind: cTokEOF, start: n, end: n, line: line})
	return tokens
}

type canonicalLine struct {
	num   int
	start int
	end   int
	text  string
}

func splitCanonicalLines(src string) []canonicalLine {
	var lines []canonicalLine
	lineNum := 1
	start := 0
	for i := 0; i <= len(src); i++ {
		if i == len(src) || src[i] == '\n' {
			end := i
			if end > start && src[end-1] == '\r' {
				end--
			}
			lines = append(lines, canonicalLine{
				num:   lineNum,
				start: start,
				end:   end,
				text:  src[start:end],
			})
			lineNum++
			start = i + 1
		}
	}
	return lines
}

func firstNonSpaceInLine(s string) (int, byte) {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\r' {
			return i, s[i]
		}
	}
	return len(s), 0
}

func isCanonBlankOrComment(s string) bool {
	i, c := firstNonSpaceInLine(s)
	if i >= len(s) {
		return true
	}
	return c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/')
}

type canonAssignHead struct {
	id         string
	isState    bool
	isTemplate bool
	headRaw    string
	params     []string
	idStart    int
	eqIdx      int
}

func parseCanonAssignHead(line string) (canonAssignHead, bool) {
	i, c := firstNonSpaceInLine(line)
	if i >= len(line) {
		return canonAssignHead{}, false
	}
	idStart := i
	isState := false
	if c == '$' {
		isState = true
		i++
		if i >= len(line) || !isCanonAlpha(line[i]) {
			return canonAssignHead{}, false
		}
	} else if !isCanonAlpha(c) {
		return canonAssignHead{}, false
	}
	i++
	for i < len(line) && isCanonWord(line[i]) {
		i++
	}
	id := line[idStart:i]
	if !isState && (id == "true" || id == "false" || id == "null") {
		return canonAssignHead{}, false
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	isTemplate := false
	var params []string
	if !isState && i < len(line) && line[i] == '(' {
		j := i + 1
		for j < len(line) && line[j] != ')' {
			j++
		}
		if j >= len(line) {
			return canonAssignHead{}, false
		}
		isTemplate = true
		paramsText := strings.TrimSpace(line[i+1 : j])
		if paramsText != "" {
			for _, part := range strings.Split(paramsText, ",") {
				p := strings.TrimSpace(part)
				if p == "" || !isCanonAlpha(p[0]) || p == "true" || p == "false" || p == "null" {
					return canonAssignHead{}, false
				}
				for k := 1; k < len(p); k++ {
					if !isCanonWord(p[k]) {
						return canonAssignHead{}, false
					}
				}
				params = append(params, p)
			}
		}
		i = j + 1
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
	}
	if i >= len(line) || line[i] != '=' {
		return canonAssignHead{}, false
	}
	if i+1 < len(line) && line[i+1] == '=' {
		return canonAssignHead{}, false
	}
	return canonAssignHead{
		id:         id,
		isState:    isState,
		isTemplate: isTemplate,
		headRaw:    strings.TrimSpace(line[idStart:i]),
		params:     params,
		idStart:    idStart,
		eqIdx:      i,
	}, true
}

func canonNextStartsWithQuestion(lines []canonicalLine, fromIdx int) bool {
	for j := fromIdx; j < len(lines); j++ {
		if isCanonBlankOrComment(lines[j].text) {
			continue
		}
		_, c := firstNonSpaceInLine(lines[j].text)
		return c == '?'
	}
	return false
}

type canonicalStmtSpan struct {
	id          string
	isState     bool
	isTemplate  bool
	headRaw     string
	params      []string
	startLine   int
	endLine     int
	lastCodeLn  int
	lastCodeAt  int
	exprStart   int
	exprEnd     int
	unclosed    []byte
	inStr       bool
	hadMismatch bool
}

func matchingOpener(c byte) byte {
	switch c {
	case ')':
		return '('
	case ']':
		return '['
	case '}':
		return '{'
	}
	return 0
}

func matchingCloser(c byte) byte {
	switch c {
	case '(':
		return ')'
	case '[':
		return ']'
	case '{':
		return '}'
	}
	return 0
}

func canonStateAssignClosesStack(lines []canonicalLine, fromIdx int, initStack []byte, srcLen int) bool {
	simStack := append([]byte(nil), initStack...)
	var simInStr byte
	simEsc := false
	for j := fromIdx; j < len(lines); j++ {
		ln := lines[j]
		if j > fromIdx && simInStr == 0 && len(simStack) > 0 && !isCanonBlankOrComment(ln.text) {
			if head, isAssign := parseCanonAssignHead(ln.text); isAssign && !head.isState {
				return false
			}
		}
		s := ln.text
		for i := 0; i < len(s); i++ {
			c := s[i]
			if simEsc {
				simEsc = false
				continue
			}
			if simInStr != 0 {
				if c == '\\' {
					simEsc = true
				} else if c == simInStr {
					simInStr = 0
				}
				continue
			}
			if c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/') {
				break
			}
			switch c {
			case '"', '\'':
				simInStr = c
			case '(', '[', '{':
				simStack = append(simStack, c)
			case ')', ']', '}':
				want := matchingOpener(c)
				if len(simStack) == 0 || simStack[len(simStack)-1] != want {
					return false
				}
				simStack = simStack[:len(simStack)-1]
			}
		}
		if simEsc && ln.end < srcLen {
			simEsc = false
		}
		if simInStr == 0 && len(simStack) == 0 {
			return true
		}
	}
	return false
}

func isolateCanonicalStatements(src string) []canonicalStmtSpan {
	spans, _, _, _ := isolateCanonicalStatementsWithFlags(src)
	return spans
}

func isolateCanonicalStatementsWithFlags(src string) ([]canonicalStmtSpan, bool, bool, bool) {
	lines := splitCanonicalLines(src)
	var out []canonicalStmtSpan

	var stack []byte
	var inStr byte
	esc := false
	ternary := 0
	anyUnclosed := false
	anyMismatch := false
	anyInStr := false

	inStmt := false
	var cur canonicalStmtSpan
	curLead := 0

	closeStmt := func(endByte int, endLine int, keepStack bool) {
		if !inStmt {
			return
		}
		if endByte < cur.exprStart {
			endByte = cur.exprStart
		}
		cur.exprEnd = endByte
		cur.endLine = endLine
		cur.inStr = inStr != 0
		if cur.inStr {
			anyInStr = true
		}
		if cur.hadMismatch {
			anyMismatch = true
		}
		if keepStack && len(stack) > 0 {
			cur.unclosed = append([]byte(nil), stack...)
			anyUnclosed = true
		}
		out = append(out, cur)
		inStmt = false
	}

	scanLine := func(ln canonicalLine, fromIdx int) {
		s := ln.text
		lastCode := -1
		for i := fromIdx; i < len(s); i++ {
			c := s[i]
			if esc {
				esc = false
				lastCode = i + 1
				continue
			}
			if inStr != 0 {
				lastCode = i + 1
				if c == '\\' {
					esc = true
				} else if c == inStr {
					inStr = 0
				}
				continue
			}
			if c == '#' || (c == '/' && i+1 < len(s) && s[i+1] == '/') {
				break
			}
			if c != ' ' && c != '\t' && c != '\r' {
				lastCode = i + 1
			}
			switch c {
			case '"', '\'':
				inStr = c
			case '(', '[', '{':
				stack = append(stack, c)
			case ')', ']', '}':
				want := matchingOpener(c)
				if len(stack) == 0 {
					anyMismatch = true
					cur.hadMismatch = true
					continue
				}
				if stack[len(stack)-1] == want {
					stack = stack[:len(stack)-1]
					continue
				}
				anyMismatch = true
				cur.hadMismatch = true
				matchIdx := -1
				for k := len(stack) - 2; k >= 0; k-- {
					if stack[k] == want {
						matchIdx = k
						break
					}
				}
				if matchIdx >= 0 {
					stack = stack[:matchIdx]
				}
			case '?':
				if len(stack) == 0 {
					ternary++
				}
			case ':':
				if len(stack) == 0 && ternary > 0 {
					ternary--
				}
			}
		}
		if esc && ln.end < len(src) {
			esc = false
		}
		if lastCode > fromIdx {
			cur.lastCodeLn = ln.num
			cur.lastCodeAt = ln.start + lastCode
		}
	}

	for idx, ln := range lines {
		if inStr != 0 {
			scanLine(ln, 0)
			if inStmt && inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
				closeStmt(ln.end, ln.num, false)
			}
			continue
		}
		if isCanonBlankOrComment(ln.text) {
			continue
		}
		if len(stack) > 0 {
			head, isAssign := parseCanonAssignHead(ln.text)
			swallowed := false
			if isAssign {
				if !head.isState {
					swallowed = true
				} else if head.idStart <= curLead && !canonStateAssignClosesStack(lines, idx, stack, len(src)) {
					swallowed = true
				}
			}
			if swallowed {
				prevEnd := ln.start
				if prevEnd > 0 && src[prevEnd-1] == '\n' {
					prevEnd--
					if prevEnd > 0 && src[prevEnd-1] == '\r' {
						prevEnd--
					}
				}
				closeStmt(prevEnd, cur.lastCodeLn, true)
				stack = nil
				ternary = 0

				inStmt = true
				curLead = head.idStart
				cur = canonicalStmtSpan{
					id:         head.id,
					isState:    head.isState,
					isTemplate: head.isTemplate,
					headRaw:    head.headRaw,
					params:     head.params,
					startLine:  ln.num,
					lastCodeLn: ln.num,
					lastCodeAt: ln.start + head.eqIdx + 1,
					exprStart:  ln.start + head.eqIdx + 1,
				}
				scanLine(ln, head.eqIdx+1)
				if inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
					closeStmt(ln.end, ln.num, false)
				}
				continue
			}
			scanLine(ln, 0)
			if inStmt && inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
				closeStmt(ln.end, ln.num, false)
			}
			continue
		}

		if inStmt {
			if ternary > 0 {
				scanLine(ln, 0)
				if inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
					closeStmt(ln.end, ln.num, false)
				}
				continue
			}
			_, first := firstNonSpaceInLine(ln.text)
			if first == '?' {
				scanLine(ln, 0)
				if inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
					closeStmt(ln.end, ln.num, false)
				}
				continue
			}
			prevEnd := ln.start
			if prevEnd > 0 && src[prevEnd-1] == '\n' {
				prevEnd--
			}
			closeStmt(prevEnd, cur.lastCodeLn, false)
		}

		head, isAssign := parseCanonAssignHead(ln.text)
		if isAssign {
			inStmt = true
			curLead = head.idStart
			cur = canonicalStmtSpan{
				id:         head.id,
				isState:    head.isState,
				isTemplate: head.isTemplate,
				headRaw:    head.headRaw,
				params:     head.params,
				startLine:  ln.num,
				lastCodeLn: ln.num,
				lastCodeAt: ln.start + head.eqIdx + 1,
				exprStart:  ln.start + head.eqIdx + 1,
			}
			scanLine(ln, head.eqIdx+1)
			if inStr == 0 && len(stack) == 0 && ternary == 0 && !canonNextStartsWithQuestion(lines, idx+1) {
				closeStmt(ln.end, ln.num, false)
			}
			continue
		}
		scanLine(ln, 0)
	}
	if inStmt {
		endLine := cur.lastCodeLn
		if endLine == 0 && len(lines) > 0 {
			endLine = lines[len(lines)-1].num
		}
		closeStmt(len(src), endLine, true)
	}
	if len(stack) > 0 {
		anyUnclosed = true
	}
	if inStr != 0 {
		anyInStr = true
	}
	return out, anyUnclosed, anyMismatch, anyInStr
}

func extractCallArgTokens(tokens []canonicalToken, lparenIdx int, named string, posIdx int) ([]canonicalToken, bool) {
	args := splitCallArgsTokens(tokens, lparenIdx)
	for _, a := range args {
		if a.name == named {
			return a.val, true
		}
	}
	for _, a := range args {
		if a.name == "" && a.index == posIdx {
			return a.val, true
		}
	}
	return nil, false
}

func matchingRParenIndex(tokens []canonicalToken, lparenIdx int) int {
	depth := 0
	for i := lparenIdx; i < len(tokens); i++ {
		switch tokens[i].kind {
		case cTokLParen, cTokLBrack, cTokLBrace:
			depth++
		case cTokRParen, cTokRBrack, cTokRBrace:
			depth--
			if depth == 0 && tokens[i].kind == cTokRParen {
				return i
			}
			if depth < 0 {
				return -1
			}
		}
	}
	return -1
}
